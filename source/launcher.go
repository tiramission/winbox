package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/icons"

	"github.com/tiramission/winbox/source/internal/apps"
	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/everything"
	"github.com/tiramission/winbox/source/internal/winapi"
	"golang.org/x/sys/windows"
)

// Layout constants of the launcher window. The height follows the number of
// results, so an empty window stays as small as its content.
const (
	launcherPadding = 12
	launcherInput   = 40
	launcherRow     = 44
	launcherFooter  = 32
	launcherGap     = 8
	launcherEmpty   = 132
	launcherMinH    = 156
	launcherMaxH    = 480
	launcherRecent  = 5
	startAppsFile   = "start-apps.json"
	// fileSearchDelay is how long typing has to pause before a file query
	// starts, and fileSearchTimeout bounds one query so a busy index cannot
	// stall the launcher.
	fileSearchDelay   = 200 * time.Millisecond
	fileSearchTimeout = 800 * time.Millisecond
)

type launcher struct {
	window                   *mygo.Window
	width, height            int
	input                    ui.Element
	queryInput               ui.Signal[string]
	resultsRevision          ui.Signal[uint64]
	previous                 uintptr
	query, problem           string
	entries, results, recent []target
	selected                 int
	historyPath, cachePath   string
	history                  map[string]int64
	loading                  bool
	built                    bool
	builtOptions             config.SearchOptions
	generation               int
	icons                    map[string]*ui.Bitmap
	preferences              *config.Preferences
	onSettings               func()
	onToggleDetails          func(show bool)
	onFileSettings           func()
	fileSearch               *everything.Manager
	files                    []target
	fileQuery                string
	fileGeneration           int
	fileTimer                *time.Timer
	// commandRunning is whether the file search instance answers, as shown by
	// the launcher's start/stop row; commandBusy covers a download, start or
	// stop that is still in progress.
	commandRunning bool
	commandChecked time.Time
	commandBusy    bool
	commandNote    string
	pendingPower   string
	commandPhase   commandPhase
}

// refresh rebuilds the index for the current search sources. A newer request
// supersedes a running one, so a settings change cannot be overwritten by the
// results it replaced.
func (l *launcher) refresh(force bool) {
	options := l.preferences.Search
	// Rebuilding is only skippable while the index matches the sources in use.
	if !force && !l.loading && l.built && l.builtOptions == options {
		return
	}
	l.generation++
	generation := l.generation
	l.loading = true
	l.built = true
	l.builtOptions = options
	cache := appCache{Path: l.cachePath, MaxAge: time.Duration(config.NormalizeAppRefreshSeconds(l.preferences.AppRefreshSeconds)) * time.Second, Refresh: force}
	loadHistory := l.history == nil
	go func() {
		var entries []target
		if options.StartMenu || options.Desktop || options.UWP {
			entries = prepareEntries(mergeStartApps(installedApps(options.StartMenu, options.Desktop), options.UWP, cache))
		}
		history := make(map[string]int64)
		if loadHistory {
			if data, err := os.ReadFile(l.historyPath); err == nil {
				_ = json.Unmarshal(data, &history)
			}
		}
		mygo.RunOnMain(func() {
			if generation != l.generation {
				return
			}
			l.loading = false
			l.entries = entries
			if l.history == nil {
				l.history = history
			}
			l.recent = recentTargets(l.entries, l.history)
			l.filter()
			l.fit()
			if l.window != nil {
				l.refreshView()
			}
		})
	}()
}

// recentTargets lists the most recently opened applications that still exist,
// newest first.
func recentTargets(entries []target, history map[string]int64) []target {
	type used struct {
		item target
		at   int64
	}
	var list []used
	for _, entry := range entries {
		if at := entry.LastUsed(history); at != 0 {
			list = append(list, used{entry, at})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].at > list[j].at })
	var recent []target
	for _, item := range list {
		if len(recent) == launcherRecent {
			break
		}
		if _, err := os.Stat(item.item.Path); err != nil && item.item.Kind != kindUWP {
			continue
		}
		recent = append(recent, item.item)
	}
	return recent
}

func (l *launcher) preferredWidth() int {
	display := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	if display.WorkArea.Width > 0 {
		return max(560, min(720, display.WorkArea.Width-120))
	}
	return 660
}

// preferredHeight follows the number of rows the window shows.
func (l *launcher) preferredHeight() int {
	// The empty state and a short result list share one floor, so typing a
	// character that narrows the list to one row does not shrink the window.
	body := max(launcherEmpty, launcherRow*len(l.results))
	height := launcherPadding*2 + launcherInput + launcherFooter + body + launcherGap*2
	return max(launcherMinH, min(launcherMaxH, height))
}

func (l *launcher) createWindow() {
	l.width = l.preferredWidth()
	l.height = l.preferredHeight()
	l.window = design.NewWindow(mygo.WindowOptions{
		Title: "WinBox 快速运行", Hidden: true,
		Width: l.width, Height: l.height,
		MinWidth: l.width, MinHeight: launcherMinH, MaxWidth: l.width, MaxHeight: launcherMaxH,
		Frameless: true, SkipTaskbar: true, AlwaysOnTop: true, Transparent: true, Vibrancy: mygo.VibrancyGlass,
		Content: design.View(l.view),
	})
	l.window.OnClosed(func() { l.window = nil })
	winapi.RoundWindow(l.window.NativeHandle())
	design.FadeIn(l.window)
	winapi.TrimCaption(l.window.NativeHandle())
}

// fit resizes the window to the current result count while it is hidden, so
// the new layout appears in one step instead of jumping after it shows.
func (l *launcher) fit() {
	if l.window == nil {
		return
	}
	height := l.preferredHeight()
	if height == l.height {
		return
	}
	l.height = height
	l.window.SetSize(l.width, height)
	if l.window.IsVisible() {
		l.place()
	}
}

// show brings the search window forward, creating it when hidden.
func (l *launcher) show() {
	if l.window != nil && l.window.IsVisible() {
		l.window.Focus()
		return
	}
	l.toggle()
}

// commandPhase marks the transition the action row is going through, so the row
// can name the step instead of showing the state it started from.
type commandPhase int

const (
	commandIdle commandPhase = iota
	commandStarting
	commandStopping
)

func (l *launcher) toggle() {
	if l.window != nil && l.window.IsVisible() {
		l.dismiss()
		return
	}
	l.previous = winapi.ForegroundWindow()
	if l.window == nil || l.width != l.preferredWidth() {
		if l.window != nil {
			l.window.Destroy()
			l.window = nil
		}
		l.createWindow()
	}
	l.query, l.problem, l.pendingPower = "", "", ""
	l.queryInput.Set("")
	l.files, l.fileQuery = nil, ""
	l.commandChecked = time.Time{}
	l.refreshCommandState(true)
	l.filter()
	l.fit()
	l.place()
	l.window.Show()
	l.window.Focus()
	l.input.Focus()
	l.refreshView()
	if !l.loading {
		l.refresh(false)
	}
}

func (l *launcher) place() {
	display := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	work := display.WorkArea
	if work.Width <= 0 {
		l.window.Center()
		return
	}
	x := work.X + (work.Width-l.width)/2
	y := work.Y + work.Height*22/100
	l.window.SetBounds(mygo.Rectangle{X: x, Y: y, Width: l.width, Height: l.height})
}

func (l *launcher) dismiss() {
	if l.window == nil {
		return
	}
	if l.fileTimer != nil {
		l.fileTimer.Stop()
		l.fileTimer = nil
	}
	l.fileGeneration++
	l.window.Hide()
	winapi.RestoreForeground(l.previous)
	l.previous = 0
}

// openFileSettings jumps to the settings page that installs and starts file
// search. It never downloads or elevates anything by itself.
func (l *launcher) openFileSettings() {
	if l.window != nil {
		l.window.Hide()
		l.previous = 0
	}
	if l.onFileSettings != nil {
		l.onFileSettings()
	}
}

// hasFileResult reports whether the list includes an Everything hit, which is
// when Shift+Enter is worth offering.
func (l *launcher) hasFileResult() bool {
	for _, item := range l.results {
		if item.Source == sourceEverything {
			return true
		}
	}
	return false
}

// openSettings hides the launcher without restoring the previous foreground
// window, then transfers focus to the application's settings window.
func (l *launcher) openSettings() {
	if l.window != nil {
		l.window.Hide()
		l.previous = 0
	}
	if l.onSettings != nil {
		l.onSettings()
	}
}

func (l *launcher) toggleDetails() {
	if l.onToggleDetails != nil {
		l.onToggleDetails(l.preferences.HideResultDetails)
	}
}

// clear resets the query and keeps the window open, so Esc first empties the
// field and only closes on the second press.
func (l *launcher) clear() {
	l.query, l.problem = "", ""
	l.queryInput.Set("")
	l.filter()
	l.fit()
	if l.window != nil {
		l.refreshView()
	}
}

func (l *launcher) filter() {
	l.applyFilter()
	l.scheduleFiles()
}

// applyFilter ranks the application sources and appends the file results that
// already belong to the current query. File results arrive asynchronously, so
// they are merged only once their query matches what is typed now.
func (l *launcher) applyFilter() {
	options := l.preferences.Search
	query := strings.TrimSpace(l.query)
	var results []target
	if query == "" {
		results = l.recent
	} else {
		results = searchApps(l.entries, l.query, l.history, options.History, 0)
		if direct, ok := directTarget(l.query); ok && (direct.Kind != kindURL || options.URL) && (direct.Kind != kindPath || options.Path) {
			results = append([]target{direct}, results...)
		}
		if options.Builtin {
			if command, ok := l.everythingCommand(); ok {
				results = append([]target{command}, results...)
			}
			if command, ok := l.winboxCommand(); ok {
				results = append([]target{command}, results...)
			}
			if command, ok := l.powerCommand(); ok {
				results = append([]target{command}, results...)
			}
		}
	}
	if len(results) > options.Limit {
		results = results[:options.Limit]
	}
	if query != "" && l.fileQuery == query && len(l.files) > 0 {
		results = mergeFiles(results, l.files, options.Limit)
	}
	l.results = results
	l.selected = 0
}

// scheduleFiles starts one file query after the typing pause. A newer query
// supersedes the timer and any query already running, so results for a stale
// query never appear.
func (l *launcher) scheduleFiles() {
	l.refreshCommandState(false)
	if l.fileTimer != nil {
		l.fileTimer.Stop()
		l.fileTimer = nil
	}
	l.fileGeneration++
	query := strings.TrimSpace(l.query)
	if l.fileSearch == nil || !l.preferences.Everything.Enabled {
		l.files, l.fileQuery = nil, ""
		return
	}
	if !l.fileSearch.Ready() {
		// Installed files are missing: there is nothing to ask. The footer note
		// is only for a query that actually failed, so it stays off here.
		l.files, l.fileQuery = nil, ""
		return
	}
	if query == "" {
		l.files, l.fileQuery = nil, ""
		return
	}
	generation := l.fileGeneration
	limit := l.fileLimit()
	syntax := l.preferences.Everything.AllowSyntax
	l.fileTimer = time.AfterFunc(fileSearchDelay, func() {
		l.runFileQuery(generation, query, limit, syntax)
	})
}

func (l *launcher) fileLimit() int {
	limit := l.preferences.Everything.Limit
	if total := l.preferences.Search.Limit; total > 0 && limit > total {
		return total
	}
	return limit
}

// runFileQuery asks Everything for files in the background and posts the
// result to the UI thread only while the query is still current.
func (l *launcher) runFileQuery(generation int, query string, limit int, syntax bool) {
	ctx, cancel := context.WithTimeout(context.Background(), fileSearchTimeout)
	defer cancel()
	entries, err := l.fileSearch.Search(ctx, query, max(limit, 2), syntax)
	files := make([]target, 0, len(entries))
	for _, entry := range entries {
		files = append(files, fileTarget(entry.Path, entry.Dir))
	}
	mygo.RunOnMain(func() {
		if generation != l.fileGeneration {
			return
		}
		l.fileQuery = query
		l.files = files
		// A missing instance is a reliable signal the file search is off; other
		// errors, such as a timeout, say nothing about the state.
		if errors.Is(err, everything.ErrNotRunning) {
			l.commandRunning = false
		}
		l.applyFilter()
		l.fit()
		if l.window != nil {
			l.refreshView()
		}
	})
}

// fileTarget turns an Everything hit into a launcher row.
func fileTarget(path string, dir bool) target {
	kind := kindFile
	if dir {
		kind = kindFolder
	}
	return target{Name: filepath.Base(path), Path: path, Kind: kind, Source: sourceEverything, DetailPath: path, Icon: winapi.ShellIcon(path)}
}

// commandAlias is a query prefix that surfaces the file search start/stop row.
// The minimum keeps a two-letter query such as "es" from matching rows that
// merely contain those letters.
type commandAlias struct {
	text     string
	min      int
	initials []string
}

var everythingCommandAliases = []commandAlias{
	commandAliasFor("everything", 2),
	commandAliasFor("es", 2),
	commandAliasFor("文件搜索", 3),
}

var winboxCommandAliases = []commandAlias{
	commandAliasFor("winbox", 2),
	commandAliasFor("设置", 1),
}

// commandAliasFor builds an alias with the pinyin initials its Chinese text
// matches, so sz brings up 设置 just as 设 does.
func commandAliasFor(text string, min int, extra ...string) commandAlias {
	_, initials := apps.PinyinKeys(text)
	candidates := make([]string, 0, len(extra)+1)
	if initials != "" {
		candidates = append(candidates, initials)
	}
	candidates = append(candidates, extra...)
	return commandAlias{text: text, min: min, initials: candidates}
}

func matchesAlias(query string, aliases []commandAlias) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	length := len([]rune(q))
	if length == 0 {
		return false
	}
	for _, alias := range aliases {
		if length >= alias.min && strings.HasPrefix(alias.text, q) {
			return true
		}
		// Two letters are enough for initials, which never type a word.
		if length >= 2 {
			for _, initials := range alias.initials {
				if strings.HasPrefix(initials, q) {
					return true
				}
			}
		}
	}
	return false
}

func matchesEverythingCommand(query string) bool {
	return matchesAlias(query, everythingCommandAliases)
}

// everythingCommand is the row that starts or stops the file search instance.
// Its label follows the state, so one row always offers the next step.
// commandOpenSettings is the path of the row that opens WinBox settings, which
// keeps the footer free of a separate button.
const commandOpenSettings = "winbox:settings"

// commandShutdown and commandRestart are the power rows. Each is armed by one
// Enter and runs on the next, so a stray key does not power off the machine.
const (
	commandShutdown = "winbox:shutdown"
	commandRestart  = "winbox:restart"
)

// winboxCommand opens WinBox settings from the result list.
func (l *launcher) winboxCommand() (target, bool) {
	if !matchesAlias(l.query, winboxCommandAliases) {
		return target{}, false
	}
	return target{
		Name:       "打开 WinBox 设置",
		Path:       commandOpenSettings,
		Kind:       kindAction,
		Source:     sourceCommand,
		DetailPath: "搜索源、快捷键、文件搜索等都在设置里",
	}, true
}

// builtinOperationItems lists every builtin operation and the words that
// bring it up, for the settings row's information button.
func builtinOperationItems() []*mygo.MenuItem {
	lines := []struct{ label, keys string }{
		{"打开 WinBox 设置", "输入 winbox 或 设置"},
		{"启动 / 停止 Everything", "输入 everything、es 或 文件搜索"},
		{"关机", "输入 关机 或 shutdown，按两次 Enter 确认"},
		{"重启", "输入 重启 或 restart，按两次 Enter 确认"},
	}
	items := make([]*mygo.MenuItem, 0, len(lines))
	for _, line := range lines {
		items = append(items, &mygo.MenuItem{Label: line.label, Subtitle: line.keys})
	}
	return items
}

var shutdownCommandAliases = []commandAlias{
	commandAliasFor("关机", 2),
	commandAliasFor("关闭计算机", 4),
	commandAliasFor("shutdown", 6),
}

var restartCommandAliases = []commandAlias{
	// 重 reads chong here, so cq brings up 重启 although the pinyin library
	// defaults to zhong.
	commandAliasFor("重启", 2, "cq"),
	commandAliasFor("重新启动", 4, "cxqd"),
	commandAliasFor("restart", 6),
}

// powerCommand offers to shut down or restart Windows. Its label asks for a
// second Enter before anything happens.
func (l *launcher) powerCommand() (target, bool) {
	path, name, detail := "", "", ""
	switch {
	case matchesAlias(l.query, shutdownCommandAliases):
		path, name, detail = commandShutdown, "关机", "按 Enter 确认关机；Esc 取消"
	case matchesAlias(l.query, restartCommandAliases):
		path, name, detail = commandRestart, "重启", "按 Enter 确认重启；Esc 取消"
	default:
		return target{}, false
	}
	if l.pendingPower == path {
		name = "再按 Enter 确认" + name
	}
	return target{Name: name, Path: path, Kind: kindAction, Source: sourceCommand, DetailPath: detail}, true
}

func (l *launcher) everythingCommand() (target, bool) {
	if l.fileSearch == nil || !l.preferences.Everything.Enabled || !matchesEverythingCommand(l.query) {
		return target{}, false
	}
	name := "启动 Everything"
	detail := "未安装时先自动下载；启动需要在 UAC 里确认一次"
	switch l.commandPhase {
	case commandStarting:
		name, detail = "正在启动 Everything…", "正在准备文件搜索"
	case commandStopping:
		name, detail = "正在停止 Everything…", "正在关闭文件搜索"
	default:
		if l.commandRunning {
			name = "停止 Everything"
			detail = "文件搜索正在运行，按 Enter 停止"
		}
	}
	if l.commandNote != "" {
		detail = l.commandNote
	}
	return target{Name: name, Path: "winbox:everything", Kind: kindAction, Source: sourceCommand, DetailPath: detail}, true
}

func (l *launcher) everythingAnswers() bool {
	if l.fileSearch == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := l.fileSearch.Version(ctx)
	return err == nil
}

// refreshCommandState asks whether the file search instance answers, so the
// action row and the footer chip name the step that is actually possible. The
// check is a single ES call and never starts or elevates Everything. force
// skips the query and throttle guards, as when the window opens.
func (l *launcher) refreshCommandState(force bool) {
	if l.fileSearch == nil || !l.preferences.Everything.Enabled || l.commandBusy {
		return
	}
	if !force && (!matchesEverythingCommand(l.query) || time.Since(l.commandChecked) < time.Second) {
		return
	}
	l.commandChecked = time.Now()
	go func() {
		running := l.everythingAnswers()
		mygo.RunOnMain(func() {
			if l.commandRunning != running {
				l.commandRunning = running
				l.refreshCommandRow()
			}
		})
	}()
}

func (l *launcher) setCommandNote(note string) {
	l.commandNote = note
	l.refreshCommandRow()
}

// refreshCommandRow rebuilds the result list, because the action row's label
// and note are baked into the target the list was built from. Redrawing alone
// would keep showing the state from the previous frame.
func (l *launcher) refreshCommandRow() {
	l.applyFilter()
	l.fit()
	if l.window != nil {
		l.refreshView()
	}
}

// runEverythingCommand downloads what is missing, then starts the helper, or
// stops the running instance. The launcher stays open so the row can turn into
// the opposite step.
// runPowerAction shuts down or restarts Windows; tests replace it.
var runPowerAction = func(restart bool) error {
	flag := "/s"
	if restart {
		flag = "/r"
	}
	process := exec.Command("shutdown.exe", flag, "/t", "0")
	process.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return process.Run()
}

func (l *launcher) runPowerCommand(item target) {
	if l.pendingPower != item.Path {
		l.pendingPower = item.Path
		l.refreshCommandRow()
		return
	}
	l.pendingPower = ""
	restart := item.Path == commandRestart
	if l.window != nil {
		l.window.Hide()
	}
	go func() {
		if err := runPowerAction(restart); err != nil {
			mygo.RunOnMain(func() {
				l.problem = "无法执行：" + err.Error()
				if l.window != nil {
					l.window.Show()
				}
				l.refreshCommandRow()
			})
		}
	}()
}

func (l *launcher) runEverythingCommand() {
	if l.fileSearch == nil || l.commandBusy || l.commandPhase != commandIdle {
		return
	}
	l.problem = ""
	if l.commandRunning {
		l.stopEverythingFromLauncher()
		return
	}
	l.startEverythingFromLauncher()
}

func (l *launcher) stopEverythingFromLauncher() {
	dir := l.fileSearch.Dir()
	l.commandBusy = true
	l.commandPhase = commandStopping
	l.setCommandNote("正在停止 Everything…")
	go func() {
		if everything.HostActive(dir) {
			_ = everything.StopHost(dir)
		} else {
			// Nothing watches the instance, so ask it directly.
			_ = everything.StopInstance(l.fileSearch.ProgramPath(), dir)
		}
		stopped := false
		deadline := time.Now().Add(6 * time.Second)
		for time.Now().Before(deadline) {
			if !l.everythingAnswers() {
				stopped = true
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
		mygo.RunOnMain(func() {
			l.commandBusy = false
			l.commandPhase = commandIdle
			l.commandNote = ""
			l.commandChecked = time.Now()
			l.commandRunning = !stopped
			if !stopped {
				l.problem = "Everything 没有在预期时间内停止。"
			}
			l.refreshCommandRow()
		})
	}()
}

func (l *launcher) componentReady(index int) bool {
	snap := l.fileSearch.Snapshot()
	if index == 0 {
		return snap.Everything.State == everything.StateInstalled
	}
	return snap.ES.State == everything.StateInstalled
}

func downloadNote(index int, state everything.ComponentState) string {
	name := everything.Components[index].Name
	if state.State == everything.StateDownloading && state.Total > 0 {
		return fmt.Sprintf("正在下载 %s %d%%", name, state.Downloaded*100/state.Total)
	}
	return "正在下载 " + name + "…"
}

func (l *launcher) startEverythingFromLauncher() {
	dir := l.fileSearch.Dir()
	l.commandBusy = true
	l.commandPhase = commandStarting
	l.setCommandNote("正在准备 Everything…")
	go func() {
		for index, component := range everything.Components {
			if l.componentReady(index) {
				continue
			}
			mygo.RunOnMain(func() { l.setCommandNote("正在下载 " + component.Name + "…") })
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			err := l.fileSearch.Install(ctx, index, func() {
				snap := l.fileSearch.Snapshot()
				state := snap.Everything
				if index == 1 {
					state = snap.ES
				}
				mygo.RunOnMain(func() { l.setCommandNote(downloadNote(index, state)) })
			})
			cancel()
			if err != nil {
				message := "下载 " + component.Name + " 失败：" + err.Error()
				l.finishCommand(message)
				return
			}
		}
		mygo.RunOnMain(func() { l.setCommandNote("正在启动 Everything…") })
		err := everything.StartHost(dir, l.fileSearch.ProgramPath())
		if err != nil {
			if errors.Is(err, winapi.ErrElevationCancelled) {
				l.finishCommand("已取消管理员授权，Everything 未启动。")
			} else {
				l.finishCommand("无法启动 Everything：" + err.Error())
			}
			return
		}
		running := false
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			time.Sleep(250 * time.Millisecond)
			if l.everythingAnswers() {
				running = true
				break
			}
		}
		mygo.RunOnMain(func() {
			l.commandBusy = false
			l.commandPhase = commandIdle
			l.commandNote = ""
			l.commandChecked = time.Now()
			l.commandRunning = running
			if !running {
				l.problem = "Everything 没有在预期时间内启动。"
			} else {
				// The instance now answers, so file results become available.
				l.filter()
				l.fit()
			}
			if l.window != nil {
				l.refreshView()
			}
		})
	}()
}

func (l *launcher) finishCommand(message string) {
	mygo.RunOnMain(func() {
		l.commandBusy = false
		l.commandPhase = commandIdle
		l.commandNote = ""
		l.commandChecked = time.Now()
		l.problem = message
		l.refreshCommandRow()
	})
}

// openMode selects what Enter does with a result.
type openMode int

const (
	openDefault openMode = iota
	openReveal
	openCopy
)

// The effects are variables so tests can record what a key would open.
var (
	openLauncherTarget   = openWithShell
	revealLauncherTarget = revealInExplorer
	copyLauncherText     = func(text string) error { return mygo.Clipboard.Write(transfer.TextData(text)) }
)

func openWithShell(handle windows.Handle, path string) error {
	target, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.ShellExecute(handle, nil, target, nil, nil, 1)
}

func revealInExplorer(path string) error {
	cmd := exec.Command("explorer.exe", "/select,"+path)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

func (l *launcher) activate(index int) {
	l.open(index, openDefault)
}

func (l *launcher) open(index int, mode openMode) {
	if index < 0 || index >= len(l.results) {
		return
	}
	item := l.results[index]
	if item.Path != l.pendingPower {
		l.pendingPower = ""
	}
	if item.Kind == kindAction {
		// An action keeps the window open, so its label can turn into the
		// opposite step once it finishes.
		switch item.Path {
		case commandOpenSettings:
			l.openSettings()
			return
		case commandShutdown, commandRestart:
			l.runPowerCommand(item)
			return
		}
		l.runEverythingCommand()
		return
	}
	var err error
	switch mode {
	case openReveal:
		err = revealLauncherTarget(item.Path)
	case openCopy:
		err = copyLauncherText(item.Path)
	default:
		var handle windows.Handle
		if l.window != nil {
			handle = windows.Handle(l.window.NativeHandle())
		}
		err = openLauncherTarget(handle, item.Path)
	}
	if err != nil {
		switch mode {
		case openReveal:
			l.problem = "无法在资源管理器中定位「" + item.Name + "」。"
		case openCopy:
			l.problem = "无法复制「" + item.Name + "」的路径。"
		default:
			l.problem = "无法打开「" + item.Name + "」。请检查路径或应用是否可用。"
		}
		return
	}
	if mode == openDefault && (item.Kind == kindApp || item.Kind == kindUWP) {
		if l.history == nil {
			l.history = make(map[string]int64)
		}
		l.history[item.Path] = time.Now().UnixNano()
		_ = config.Save(l.historyPath, l.history)
	}
	if l.window != nil {
		l.window.Hide()
	}
	l.previous = 0
}

func commandIcon(phase commandPhase, running bool) func() *ui.SVG {
	switch phase {
	case commandStarting, commandStopping:
		return icons.RefreshCw
	}
	if running {
		return icons.CircleStop
	}
	return icons.Play
}

func (l *launcher) itemIcon(item target) ui.Element {
	if item.Kind == kindAction {
		color := s.Palette.TextMuted
		switch {
		case l.commandPhase != commandIdle:
			color = s.Palette.Accent
		case l.commandRunning:
			color = s.Palette.Success
		}
		return ui.Icon(commandIcon(l.commandPhase, l.commandRunning)).Style(s.Width(16), s.Height(16), s.TextColor(color))
	}
	if item.Icon != nil {
		if l.icons == nil {
			l.icons = map[string]*ui.Bitmap{}
		}
		bitmap := l.icons[item.Path]
		if bitmap == nil {
			bitmap = ui.NewBitmap(item.Icon)
			l.icons[item.Path] = bitmap
		}
		return ui.Image(bitmap).Element.Style(s.Width(18), s.Height(18))
	}
	return ui.Icon(iconFor(item.Kind)).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
}

func iconFor(kind string) func() *ui.SVG {
	switch kind {
	case kindURL:
		return icons.Globe
	case kindPath, kindFolder:
		return icons.Folder
	case kindFile:
		return icons.FileText
	case kindAction:
		return icons.Power
	}
	return icons.AppWindow
}

func sourceIcon(source string) func() *ui.SVG {
	switch source {
	case sourceStartMenu:
		return icons.PanelsTopLeft
	case sourceDesktop:
		return icons.Monitor
	case sourceAppsFolder:
		return icons.Boxes
	case sourceDirect:
		return icons.Keyboard
	case sourceEverything:
		return icons.FileSearch
	case sourceCommand:
		return icons.Zap
	default:
		return icons.CircleQuestionMark
	}
}

func kindIcon(kind string) func() *ui.SVG {
	switch kind {
	case kindApp:
		return icons.AppWindow
	case kindURL:
		return icons.Globe
	case kindPath, kindFolder:
		return icons.Folder
	case kindFile:
		return icons.FileText
	case kindUWP:
		return icons.Package
	case kindAction:
		return icons.Power
	default:
		return icons.AppWindow
	}
}

func kindLabel(kind string) string {
	switch kind {
	case kindApp:
		return "传统应用"
	case kindURL:
		return "网址"
	case kindPath:
		return "路径"
	case kindUWP:
		return "打包应用"
	case kindFile:
		return "文件"
	case kindFolder:
		return "文件夹"
	case kindAction:
		return "操作"
	}
	return "传统应用"
}

func sourceLabel(source string) string {
	switch source {
	case sourceStartMenu:
		return "开始菜单"
	case sourceDesktop:
		return "桌面"
	case sourceAppsFolder:
		return "应用列表"
	case sourceDirect:
		return "直接输入"
	case sourceEverything:
		return "Everything"
	case sourceCommand:
		return "快捷操作"
	default:
		return "其他来源"
	}
}

func sourceDescription(source string) string {
	switch source {
	case sourceStartMenu:
		return "此结果来自 Windows 开始菜单中的快捷方式。"
	case sourceDesktop:
		return "此结果来自个人或公共桌面上的快捷方式。"
	case sourceAppsFolder:
		return "此结果来自 Windows 已安装的打包应用列表。"
	case sourceDirect:
		return "此结果由搜索框中直接输入的网址或路径生成。"
	case sourceEverything:
		return "此结果由 WinBox 自己的 Everything 索引搜索得到。"
	case sourceCommand:
		return "此结果由 WinBox 提供，用于快速启停文件搜索。"
	default:
		return "此标签说明搜索结果的来源。"
	}
}

func kindDescription(kind string) string {
	switch kind {
	case kindApp:
		return "传统应用：通过普通 Windows 桌面程序启动。"
	case kindUWP:
		return "打包应用：通过 Windows 应用包注册和启动。"
	case kindURL:
		return "网址：将在默认浏览器中打开。"
	case kindPath:
		return "本地路径：将在 Windows 中打开。"
	case kindFile:
		return "文件：用默认程序打开，Shift+Enter 在资源管理器中定位。"
	case kindFolder:
		return "文件夹：在资源管理器中打开，Shift+Enter 定位到上一级。"
	case kindAction:
		return "操作：按 Enter 执行，不会打开文件；执行期间窗口保持打开。"
	default:
		return "此标签说明结果的应用类型。"
	}
}

func resultDetailTooltip(item target, visibleDetail string) string {
	if (item.Source != sourceStartMenu && item.Source != sourceDesktop) || item.TargetPath == "" {
		return visibleDetail
	}
	tooltip := "快捷方式目标位置：" + item.TargetPath
	if item.Kind == kindUWP && visibleDetail != "" {
		tooltip += "\n应用包位置：" + visibleDetail
	}
	return tooltip
}

func (l *launcher) refreshView() {
	l.resultsRevision.Update(func(n uint64) uint64 { return n + 1 })
}

func (l *launcher) view() {
	root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(launcherPadding), s.Gap(launcherGap), design.WindowBackground())
	root.Children(func() {
		field := ui.Box().Style(s.Width(s.Fill), s.Height(launcherInput))
		field.Children(func() {
			input := ui.TextInput(&l.queryInput).Search().Placeholder(func() string {
				l.resultsRevision.Get()
				if l.preferences.Everything.Enabled {
					return "搜索应用、文件，或输入网址、本地路径"
				}
				return "搜索应用，或输入网址、本地路径"
			})
			input.Element.Ref(&l.input).AutoFocus().Label("快速运行搜索").Style(s.Width(s.Fill))
			input.OnChange(func() {
				l.query = l.queryInput.Peek()
				l.problem, l.pendingPower = "", ""
				l.filter()
				l.fit()
				l.refreshView()
			}).OnTextKey(func(key ui.TextKey) bool {
				switch {
				case key.Key == ui.KeyEnter && key.Mods&ui.Ctrl != 0:
					l.open(l.selected, openCopy)
				case key.Key == ui.KeyEnter && key.Mods&ui.Shift != 0:
					l.open(l.selected, openReveal)
				case key.Key == ui.KeyEnter:
					l.activate(l.selected)
				case key.Key == ui.KeyDown:
					l.move(1)
				case key.Key == ui.KeyUp:
					l.move(-1)
				case key.Key == ui.KeyD && key.Mods == ui.Ctrl:
					l.toggleDetails()
				case key.Key == ui.KeyE && key.Mods == ui.Ctrl:
					l.openFileSettings()
				case key.Key == ui.KeyEscape:
					if l.query != "" {
						l.clear()
					} else {
						l.dismiss()
					}
				default:
					return false
				}
				return true
			})
			ui.Show(func() bool { return l.queryInput.Get() != "" }, func() {
				ui.Box().Style(s.Position(s.Absolute), s.Right(6), s.Top(7)).Children(func() {
					design.IconButton(icons.X(), "清除搜索", design.IconButtonCompact).OnClick(func() { l.clear(); l.input.Focus() })
				})
			})
		})
		ui.DynamicOn(l.resultsRevision.Get, func(_ uint64) {
			if l.problem != "" {
				ui.Text(l.problem).Style(s.FontSize(design.FontButton), s.TextColor(s.Palette.Danger), s.NoWrap(false))
			}
			if len(l.results) == 0 {
				l.emptyState()
			} else {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					for i, item := range l.results {
						row := ui.ButtonBase().Label(item.Name).OnClick(func() { l.activate(i) }).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill), s.Height(launcherRow), s.Gap(design.SpaceM), s.Padding(design.SpaceS, design.SpaceS), s.Radius(design.RadiusControl))
						if i == l.selected {
							row.Style(s.Background(s.Palette.Accent.Alpha(0.10)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.28)))
						} else {
							row.Style(s.Hover(s.Background(s.Palette.Text.Alpha(0.05))))
						}
						row.Children(func() {
							if i == l.selected {
								design.SelectionMark()
							}
							tile := ui.Box().Style(s.Width(26), s.Height(26), s.Radius(design.RadiusControl), s.Align(s.Center), s.Justify(s.Center))
							switch {
							case item.Kind == kindAction && l.commandPhase != commandIdle:
								tile.Style(s.Background(s.Palette.Accent.Alpha(0.10)))
							case item.Kind == kindAction && l.commandRunning:
								tile.Style(s.Background(s.Palette.Success.Alpha(0.12)))
							case i == l.selected:
								tile.Style(s.Background(s.Palette.Accent.Alpha(0.14)))
							default:
								tile.Style(s.Background(s.Palette.Text.Alpha(0.06)))
							}
							tile.Children(func() {
								l.itemIcon(item)
							})
							ui.Column().Style(s.Gap(1), s.MinWidth(0)).Children(func() {
								ui.Text(item.Name).Style(s.FontSize(design.FontBody), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"))
								if !l.preferences.HideResultDetails {
									detail := item.Path
									if item.Kind == kindUWP || item.Kind == kindAction {
										detail = item.DetailPath
									}
									if detail != "" {
										path := ui.Text(detail).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"))
										path.Tooltip(resultDetailTooltip(item, detail))
									}
								}
							})
							ui.Spacer()
							ui.Row().Style(s.Gap(design.SpaceXS)).Children(func() {
								l.resultMarker(sourceIcon(item.Source), "来源："+sourceLabel(item.Source), sourceDescription(item.Source), s.Palette.Accent.Alpha(0.09))
								l.resultMarker(kindIcon(item.Kind), "类型："+kindLabel(item.Kind), kindDescription(item.Kind), s.Palette.Text.Alpha(0.055))
							})
						})
					}
				})
			}
			ui.Row().Style(s.Width(s.Fill), s.Height(launcherFooter), s.Gap(design.SpaceL), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.NoShrink(true), s.Gap(design.SpaceS), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.Accent))
					ui.Text("WinBox").Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
					if l.preferences.Everything.Enabled {
						l.everythingStatus()
					}
				})
				ui.Spacer()
				l.hint("↑↓", "选择")
				l.hint("Enter", "打开")
				fileResult := l.hasFileResult()
				if l.query != "" {
					l.hint("Esc", "清空")
				} else {
					l.hint("Esc", "关闭")
				}
				// With a file result on screen Shift+Enter explains itself better
				// than the details toggle, which still works.
				if fileResult {
					l.hint("Shift+Enter", "定位")
				} else {
					detailState := "开"
					if l.preferences.HideResultDetails {
						detailState = "关"
					}
					l.hint("Ctrl+D", "详情 "+detailState)
				}
			})
		})
	})
}

// everythingStatus is the footer chip beside the WinBox mark: a colored dot
// and the file search state, kept left of the shortcut hints so neither hides
// the other.
func (l *launcher) everythingStatus() {
	label := "Everything 已停止"
	color := s.Palette.TextMuted
	switch l.commandPhase {
	case commandStarting:
		label, color = "Everything 正在启动…", s.Palette.Accent
	case commandStopping:
		label, color = "Everything 正在停止…", s.Palette.Accent
	default:
		if l.commandRunning {
			label, color = "Everything 运行中", s.Palette.Success
		}
	}
	chip := ui.Row().Style(s.NoShrink(true), s.Gap(design.SpaceXS), s.Align(s.Center)).Label(label)
	chip.Children(func() {
		ui.Box().Style(s.Width(7), s.Height(7), s.Radius(3.5), s.NoShrink(true), s.Background(color))
		ui.Text(label).Style(s.FontSize(design.FontHint), s.TextColor(color), s.NoWrap(true), s.MaxLines(1))
	})
	chip.Tooltip("文件搜索状态；Ctrl+E 打开文件搜索设置")
}

func (l *launcher) resultMarker(icon func() *ui.SVG, label, description string, background s.Color) {
	badge := ui.Box().Style(s.Width(25), s.Height(25), s.NoShrink(true), s.Radius(design.RadiusControl), s.Align(s.Center), s.Justify(s.Center), s.Background(background))
	badge.Children(func() {
		glyph := ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted)).Label(label)
		glyph.Tooltip(description)
	})
}

func (l *launcher) hint(key, label string) {
	ui.Row().Style(s.Gap(design.SpaceXS)).Children(func() {
		design.Keycap(key)
		ui.Text(label).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
	})
}

func (l *launcher) emptyState() {
	if !l.preferences.SearchEnabled() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(design.SpaceS)).Children(func() {
			ui.Icon(icons.SearchX).Style(s.Width(22), s.Height(22), s.TextColor(s.Palette.TextMuted))
			ui.Text("所有搜索源已关闭").Style(s.FontSize(design.FontBody))
			ui.Text("在设置里重新打开内置操作、开始菜单、打包应用、网址或路径").Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
		})
		return
	}
	message, hint := "输入应用名称开始搜索", "也可以粘贴网址或本地路径"
	switch {
	case l.loading:
		message, hint = "正在读取开始菜单…", "很快就好"
	case l.query != "":
		message, hint = "没有找到「"+l.query+"」", "换个关键词，或直接输入完整路径"
	}
	design.StateBlock(icons.Search, message, hint)
}

func (l *launcher) move(delta int) {
	if len(l.results) == 0 {
		return
	}
	l.selected = max(0, min(len(l.results)-1, l.selected+delta))
	l.refreshView()
}
