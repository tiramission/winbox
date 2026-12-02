package everything

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// State is the install state of one component.
type State int

const (
	StateMissing State = iota
	StateDownloading
	StateFailed
	StateInstalled
	// StateExternal marks Everything itself pointing at a program the user
	// picked outside the WinBox directory. ES is always WinBox's own copy.
	StateExternal
)

// ComponentState is what the settings page shows for one download.
type ComponentState struct {
	State      State
	Version    string
	Downloaded int64
	Total      int64
	Problem    string
}

// Snapshot is a consistent view of the managed install.
type Snapshot struct {
	Dir        string
	External   string
	Everything ComponentState
	ES         ComponentState
	HostMarked bool
}

// Failure classifies a failed download or install, so the page can say what
// went wrong and offer the right retry.
type Failure int

const (
	FailureNetwork Failure = iota
	FailureDisk
	FailureChecksum
	FailureSignature
	FailureArchive
)

func (f Failure) Label() string {
	switch f {
	case FailureDisk:
		return "磁盘空间不足或无法写入"
	case FailureChecksum:
		return "校验失败：下载的文件与官方版本不一致"
	case FailureSignature:
		return "校验失败：文件签名不是 voidtools"
	case FailureArchive:
		return "解压失败：下载的压缩包已损坏"
	}
	return "网络不可达或代理失败"
}

type installError struct {
	failure Failure
	err     error
}

func (e *installError) Error() string    { return e.failure.Label() + "：" + e.err.Error() }
func (e *installError) Unwrap() error    { return e.err }
func (e *installError) Failure() Failure { return e.failure }

// FailureOf reports the category of an install error.
func FailureOf(err error) (Failure, bool) {
	var target *installError
	if errors.As(err, &target) {
		return target.failure, true
	}
	return FailureNetwork, false
}

// verifySigner is replaced in tests so they do not depend on signed binaries.
var verifySigner = func(path string) (string, error) {
	return windowsSigner(path)
}

// downloadClient follows the system proxy and has no fixed timeout: the
// caller's context bounds a download, including a cancel from settings.
var downloadClient = &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}}

// Manager owns the portable Everything install and its downloaded parts.
type Manager struct {
	mu       sync.Mutex
	dir      string
	external string
	states   [2]ComponentState
	cancel   context.CancelFunc
	// changed is called when a download makes visible progress.
	changed func()
	last    time.Time
}

// New reads the install state under dir. An interrupted download never
// survives a restart, so its scratch directory is removed first.
func New(dir string) *Manager {
	m := &Manager{dir: dir}
	_ = os.RemoveAll(filepath.Join(dir, ".download"))
	m.refresh()
	return m
}

// SetChanged registers the callback that asks the settings page to redraw.
func (m *Manager) SetChanged(fn func()) {
	m.mu.Lock()
	m.changed = fn
	m.mu.Unlock()
}

// Snapshot returns the current state without blocking on a download.
func (m *Manager) Snapshot() Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, externalExists := externalProgram(m.external)
	if !externalExists {
		m.external = ""
		m.refreshLocked()
	}
	marked := false
	if data, err := os.ReadFile(filepath.Join(m.dir, hostMarker)); err == nil && strings.TrimSpace(string(data)) != "" {
		marked = true
	}
	return Snapshot{Dir: m.dir, External: m.external, Everything: m.states[0], ES: m.states[1], HostMarked: marked}
}

// SetExternal points Everything at a program outside the WinBox directory. The
// file must carry a valid voidtools signature; it is never copied.
func (m *Manager) SetExternal(path string) error {
	name, err := verifySigner(path)
	if err != nil {
		return fmt.Errorf("%s 的签名无法验证：%w", filepath.Base(path), err)
	}
	if !strings.Contains(strings.ToLower(name), strings.ToLower(everythingSigner)) {
		return fmt.Errorf("%s 的签名者是 %s，不是 %s", filepath.Base(path), name, everythingSigner)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.external = path
	m.refreshLocked()
	return nil
}

// ClearExternal returns Everything to the copy downloaded into the WinBox
// directory.
func (m *Manager) ClearExternal() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.external = ""
	m.refreshLocked()
}

// ProgramPath is the Everything executable in use.
func (m *Manager) ProgramPath() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.external != "" {
		return m.external
	}
	return filepath.Join(m.dir, "everything.exe")
}

// ESPath is the ES command line program.
func (m *Manager) ESPath() string {
	return filepath.Join(m.dir, "es.exe")
}

// Dir is the WinBox directory that holds the downloaded components, the
// portable settings and the helper's marker files.
func (m *Manager) Dir() string {
	return m.dir
}

// ProgramDir is the directory holding the program in use.
func (m *Manager) ProgramDir() string {
	return filepath.Dir(m.ProgramPath())
}

// Ready reports whether a query can be attempted at all.
func (m *Manager) Ready() bool {
	snap := m.Snapshot()
	program := snap.Everything.State == StateInstalled || snap.Everything.State == StateExternal
	return program && snap.ES.State == StateInstalled
}

// Cancel stops a running download.
func (m *Manager) Cancel() {
	m.mu.Lock()
	cancel := m.cancel
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Install downloads one component, verifies it and only then moves it into
// place. A failed or cancelled download leaves the previous install untouched.
func (m *Manager) Install(ctx context.Context, index int, onProgress func()) error {
	if index < 0 || index >= len(Components) {
		return fmt.Errorf("未知组件")
	}
	component := Components[index]
	m.mu.Lock()
	ctx, cancel := context.WithCancel(ctx)
	m.cancel = cancel
	m.states[index] = ComponentState{State: StateDownloading, Total: component.Size}
	m.mu.Unlock()
	succeeded := false
	defer func() {
		cancel()
		m.mu.Lock()
		if m.cancel != nil {
			m.cancel = nil
		}
		m.mu.Unlock()
		if !succeeded {
			// Leave the previous, working install in place and show its state
			// instead of a download that stopped.
			m.refresh()
		}
	}()

	work := filepath.Join(m.dir, ".download", component.ID)
	if err := os.MkdirAll(work, 0o700); err != nil {
		m.fail(index, FailureDisk, err)
		return &installError{FailureDisk, err}
	}
	// A stale part file from an interrupted attempt must not be reused.
	defer os.RemoveAll(work)
	defer os.RemoveAll(filepath.Join(m.dir, ".download"))

	archive := filepath.Join(work, component.ID+".zip.part")
	if err := m.download(ctx, component, archive, index, onProgress); err != nil {
		if !errors.Is(err, context.Canceled) {
			failure, _ := FailureOf(err)
			m.fail(index, failure, err)
		}
		return err
	}

	extracted := filepath.Join(work, "extract")
	names, err := extractArchive(archive, component, extracted)
	if err != nil {
		m.fail(index, FailureArchive, err)
		return &installError{FailureArchive, err}
	}
	for _, program := range component.Programs {
		if !containsFold(names, program) {
			err := fmt.Errorf("压缩包缺少 %s", program)
			m.fail(index, FailureArchive, err)
			return &installError{FailureArchive, err}
		}
		signer, verifyErr := verifySigner(filepath.Join(extracted, program))
		if verifyErr != nil {
			m.fail(index, FailureSignature, verifyErr)
			return &installError{FailureSignature, verifyErr}
		}
		if !strings.Contains(strings.ToLower(signer), strings.ToLower(everythingSigner)) {
			err := fmt.Errorf("%s 的签名者是 %s", program, signer)
			m.fail(index, FailureSignature, err)
			return &installError{FailureSignature, err}
		}
	}

	for _, name := range names {
		if err := os.Rename(filepath.Join(extracted, name), filepath.Join(m.dir, name)); err != nil {
			m.fail(index, FailureDisk, err)
			return &installError{FailureDisk, err}
		}
	}
	if component.ID == "everything" {
		if err := prepareConfig(m.dir); err != nil {
			m.fail(index, FailureDisk, err)
			return &installError{FailureDisk, err}
		}
	}
	succeeded = true
	m.refresh()
	return nil
}

func (m *Manager) download(ctx context.Context, component Component, path string, index int, onProgress func()) error {
	return m.fetch(ctx, component.URL, mustHex(component.SHA256), component.Size, path, func(downloaded, total int64) {
		m.progress(index, downloaded, total, onProgress)
	})
}

// fetch streams one download to path while hashing it. Only a body whose
// SHA256 matches the pinned value is left on disk.
func (m *Manager) fetch(ctx context.Context, url string, expected []byte, size int64, path string, onProgress func(downloaded, total int64)) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return &installError{FailureNetwork, err}
	}
	request.Header.Set("User-Agent", "WinBox")
	response, err := downloadClient.Do(request)
	if err != nil {
		return &installError{FailureNetwork, err}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return &installError{FailureNetwork, fmt.Errorf("服务器返回 %s", response.Status)}
	}
	total := response.ContentLength
	if total <= 0 {
		total = size
	}
	file, err := os.Create(path)
	if err != nil {
		return &installError{FailureDisk, err}
	}
	hash := sha256.New()
	reader := io.TeeReader(response.Body, hash)
	buffer := make([]byte, 64<<10)
	var downloaded int64
	for {
		n, readErr := reader.Read(buffer)
		if n > 0 {
			if _, writeErr := file.Write(buffer[:n]); writeErr != nil {
				file.Close()
				return &installError{FailureDisk, writeErr}
			}
			downloaded += int64(n)
			if onProgress != nil {
				onProgress(downloaded, total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			file.Close()
			return &installError{FailureNetwork, readErr}
		}
	}
	if err := file.Close(); err != nil {
		return &installError{FailureDisk, err}
	}
	if !bytes.Equal(hash.Sum(nil), expected) {
		return &installError{FailureChecksum, fmt.Errorf("实际 SHA256 为 %x", hash.Sum(nil))}
	}
	return nil
}

func (m *Manager) progress(index int, downloaded, total int64, onProgress func()) {
	m.mu.Lock()
	m.states[index].Downloaded = downloaded
	m.states[index].Total = total
	notify := m.changed
	now := time.Now()
	due := now.Sub(m.last) > 120*time.Millisecond
	if due {
		m.last = now
	}
	m.mu.Unlock()
	if due && notify != nil && onProgress != nil {
		onProgress()
	}
}

func (m *Manager) fail(index int, failure Failure, err error) {
	m.mu.Lock()
	m.states[index] = ComponentState{State: StateFailed, Problem: failure.Label(), Total: Components[index].Size}
	notify := m.changed
	m.mu.Unlock()
	if notify != nil {
		notify()
	}
}

// Remove deletes a component's files and returns it to the not-downloaded
// state. The Everything database and settings go with it, so a reinstall starts
// clean.
func (m *Manager) Remove(index int) error {
	if index < 0 || index >= len(Components) {
		return nil
	}
	m.Cancel()
	component := Components[index]
	var joined error
	for _, name := range component.Entries {
		if err := os.Remove(filepath.Join(m.dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			joined = errors.Join(joined, err)
		}
	}
	if component.ID == "everything" {
		for _, name := range []string{"Everything.ini", "Everything.db"} {
			if err := os.Remove(filepath.Join(m.dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
				joined = errors.Join(joined, err)
			}
		}
	}
	m.mu.Lock()
	if component.ID == "everything" {
		m.external = ""
	}
	m.mu.Unlock()
	m.refresh()
	return joined
}

func (m *Manager) refresh() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refreshLocked()
}

func (m *Manager) refreshLocked() {
	for i, component := range Components {
		state := ComponentState{State: StateMissing, Total: component.Size}
		if component.ID == "everything" && m.external != "" {
			if version := windowsVersion(m.external); version != "" {
				state.State = StateExternal
				state.Version = version
			}
			m.states[i] = state
			continue
		}
		if installed(m.dir, component) {
			state.State = StateInstalled
			state.Version = windowsVersion(filepath.Join(m.dir, component.Entries[0]))
			if state.Version == "" {
				state.Version = component.Version
			}
		}
		m.states[i] = state
	}
}

func installed(dir string, component Component) bool {
	for _, name := range component.Entries {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info.IsDir() {
			return false
		}
	}
	return true
}

func externalProgram(path string) (os.FileInfo, bool) {
	if path == "" {
		return nil, false
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return nil, false
	}
	return info, true
}

func extractArchive(archive string, component Component, dir string) ([]string, error) {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	var names []string
	for _, file := range reader.File {
		base := filepath.Base(filepath.Clean(file.Name))
		if !component.entryFold(base) || file.FileInfo().IsDir() {
			continue
		}
		if err := extractFile(file, filepath.Join(dir, base)); err != nil {
			return nil, err
		}
		names = append(names, base)
	}
	for _, entry := range component.Entries {
		if !containsFold(names, entry) {
			return nil, fmt.Errorf("压缩包缺少 %s", entry)
		}
	}
	return names, nil
}

func extractFile(file *zip.File, target string) error {
	source, err := file.Open()
	if err != nil {
		return err
	}
	defer source.Close()
	destination, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(destination, source)
	return errors.Join(copyErr, destination.Close())
}

func (c Component) entryFold(name string) bool {
	for _, entry := range c.Entries {
		if strings.EqualFold(entry, name) {
			return true
		}
	}
	return false
}

func containsFold(names []string, want string) bool {
	for _, name := range names {
		if strings.EqualFold(name, want) {
			return true
		}
	}
	return false
}

func writePresetIni(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	return os.WriteFile(path, []byte(presetIni), 0o600)
}

// presetIni keeps Everything portable, quiet and inside WinBox: no services,
// no update checks, and no tray icon of its own. WinBox shows the state in its
// own settings page instead.
const presetIni = `; WinBox 管理的 Everything 配置：独立实例、便携运行、不安装服务。
[Everything]
run_as_admin=0
allow_http_server=0
allow_etp_server=0
http_server_enabled=0
etp_server_enabled=0
check_for_updates_on_startup=0
multiple_instances=0
show_tray_icon=0
auto_include_fixed_volumes=1
auto_include_removable_volumes=0
`

// prepareConfig makes sure the portable settings exist and leave no tray entry.
// Everything rewrites this file when it exits, so the key is enforced before
// every launch rather than only at install time.
func prepareConfig(dir string) error {
	path := filepath.Join(dir, "Everything.ini")
	if err := writePresetIni(path); err != nil {
		return err
	}
	return hideTrayIcon(path)
}

// hideTrayIcon sets show_tray_icon=0 in an existing settings file, keeping the
// rest of the file and its line endings as Everything wrote them.
func hideTrayIcon(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		trimmed := strings.TrimRight(line, "\r")
		if !strings.HasPrefix(trimmed, "show_tray_icon=") {
			continue
		}
		if trimmed == "show_tray_icon=0" {
			return nil
		}
		// Keep the line ending Everything wrote.
		lines[i] = "show_tray_icon=0" + line[len(trimmed):]
		return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600)
	}
	// Older files may not carry the key at all; it belongs under [Everything].
	entry := "show_tray_icon=0\r"
	for i, line := range lines {
		if strings.EqualFold(strings.TrimRight(line, "\r"), "[Everything]") {
			lines = append(lines[:i+1], append([]string{entry}, lines[i+1:]...)...)
			return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600)
		}
	}
	return os.WriteFile(path, []byte("[Everything]\r\n"+entry+strings.Join(lines, "\n")), 0o600)
}

func mustHex(text string) []byte {
	out := make([]byte, len(text)/2)
	for i := 0; i < len(out); i++ {
		var value byte
		for _, digit := range []byte(text[i*2 : i*2+2]) {
			value <<= 4
			switch {
			case digit >= '0' && digit <= '9':
				value |= digit - '0'
			case digit >= 'a' && digit <= 'f':
				value |= digit - 'a' + 10
			case digit >= 'A' && digit <= 'F':
				value |= digit - 'A' + 10
			}
		}
		out[i] = value
	}
	return out
}

// windowsVersion reads a program's version resource; it is a variable so tests
// can avoid reading real binaries.
var windowsVersion = func(path string) string {
	return fileVersion(path)
}
