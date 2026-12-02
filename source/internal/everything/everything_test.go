package everything

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"reflect"
	"testing"
)

func TestQueryTermsTreatInputAsText(t *testing.T) {
	cases := map[string][]string{
		"报告 2024":    {"报告", "2024"},
		"a*b":        {"a", "b"},
		"ext:exe | x": {"ext:exe", "x"},
		`"quoted"`:   {"quoted"},
		"-starts":    {"starts"},
		"  spaced  ": {"spaced"},
	}
	for input, want := range cases {
		if got := QueryTerms(input, false); !reflect.DeepEqual(got, want) {
			t.Errorf("QueryTerms(%q) = %q, want %q", input, got, want)
		}
	}
	if got := QueryTerms("report *", true); !reflect.DeepEqual(got, []string{"report", "*"}) {
		t.Errorf("syntax mode changed the query: %q", got)
	}
	if got := QueryTerms("-name", true); !reflect.DeepEqual(got, []string{"-name"}) {
		t.Errorf("syntax mode should keep a leading dash: %q", got)
	}
	if got := QueryTerms("   ", false); len(got) != 0 {
		t.Errorf("blank query should stay empty: %q", got)
	}
}

func TestFetchRejectsMismatchedContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("tampered"))
	}))
	defer server.Close()

	dir := t.TempDir()
	manager := New(dir)
	part := filepath.Join(dir, "part.zip")
	want := sha256.Sum256([]byte("expected"))
	err := manager.fetch(context.Background(), server.URL, want[:], 1, part, nil)
	var target *installError
	if !errors.As(err, &target) || target.Failure() != FailureChecksum {
		t.Fatalf("want checksum failure, got %v", err)
	}
	if failure, ok := FailureOf(err); !ok || failure != FailureChecksum {
		t.Fatal("failure category was lost")
	}
}

func TestFetchAcceptsPinnedContent(t *testing.T) {
	body := []byte("official bytes")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	defer server.Close()

	dir := t.TempDir()
	manager := New(dir)
	part := filepath.Join(dir, "part.zip")
	sum := sha256.Sum256(body)
	var last int64
	if err := manager.fetch(context.Background(), server.URL, sum[:], int64(len(body)), part, func(downloaded, total int64) {
		last = downloaded
	}); err != nil {
		t.Fatal(err)
	}
	if last != int64(len(body)) {
		t.Fatalf("progress reported %d of %d bytes", last, len(body))
	}
	if data, err := os.ReadFile(part); err != nil || string(data) != string(body) {
		t.Fatalf("downloaded file: %q, %v", data, err)
	}
}

func TestExtractArchiveIgnoresPathsOutsideTheComponent(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "test.zip")
	file, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for _, name := range []string{"everything.exe", "Everything.lng", "extra.txt", "../escape.exe"} {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = entry.Write([]byte("x"))
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(dir, "out")
	names, err := extractArchive(archive, Components[0], out)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 {
		t.Fatalf("extracted %v, want only the two expected files", names)
	}
	if _, err := os.Stat(filepath.Join(dir, "escape.exe")); err == nil {
		t.Fatal("an archive member escaped the target directory")
	}
	if _, err := os.Stat(filepath.Join(out, "Everything.lng")); err != nil {
		t.Fatalf("expected member missing: %v", err)
	}
}

func TestExtractArchiveRejectsIncompleteDownload(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "test.zip")
	file, _ := os.Create(archive)
	writer := zip.NewWriter(file)
	entry, _ := writer.Create("everything.exe")
	_, _ = entry.Write([]byte("x"))
	_ = writer.Close()
	_ = file.Close()
	if _, err := extractArchive(archive, Components[0], filepath.Join(dir, "out")); err == nil {
		t.Fatal("a missing Everything.lng must fail the install")
	}
}

func TestManagerTracksInstalledStateAndRemove(t *testing.T) {
	dir := t.TempDir()
	manager := New(dir)
	if snap := manager.Snapshot(); snap.Everything.State != StateMissing || snap.ES.State != StateMissing {
		t.Fatalf("fresh directory should be empty: %#v", snap)
	}
	if manager.Ready() {
		t.Fatal("nothing is installed yet")
	}
	for _, component := range Components {
		for _, name := range component.Entries {
			if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "Everything.ini"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	manager.refresh()
	if snap := manager.Snapshot(); snap.Everything.State != StateInstalled || snap.ES.State != StateInstalled {
		t.Fatalf("files present should be installed: %#v", snap)
	}
	if !manager.Ready() {
		t.Fatal("both components installed should be ready")
	}
	if err := manager.Remove(0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "everything.exe")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("everything.exe was not removed")
	}
	if _, err := os.Stat(filepath.Join(dir, "Everything.ini")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the portable settings should go with the program")
	}
	if snap := manager.Snapshot(); snap.ES.State != StateInstalled {
		t.Fatal("removing Everything must keep the ES command line")
	}
}

func TestManagerCleanupRemovesInterruptedDownload(t *testing.T) {
	dir := t.TempDir()
	stale := filepath.Join(dir, ".download", "everything")
	if err := os.MkdirAll(stale, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stale, "everything.zip.part"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	New(dir)
	if _, err := os.Stat(filepath.Join(dir, ".download")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a stale download directory survived startup")
	}
}

func TestExternalProgramReplacesTheManagedCopy(t *testing.T) {
	dir := t.TempDir()
	external := filepath.Join(dir, "other", "Everything.exe")
	if err := os.MkdirAll(filepath.Dir(external), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(external, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	original := verifySigner
	originalVersion := windowsVersion
	verifySigner = func(string) (string, error) { return everythingSigner, nil }
	windowsVersion = func(string) string { return "9.9.9" }
	defer func() { verifySigner = original; windowsVersion = originalVersion }()

	manager := New(dir)
	if err := manager.SetExternal(external); err != nil {
		t.Fatal(err)
	}
	snap := manager.Snapshot()
	if snap.Everything.State != StateExternal || snap.Everything.Version != "9.9.9" {
		t.Fatalf("external program state: %#v", snap.Everything)
	}
	if manager.ProgramPath() != external {
		t.Fatalf("ProgramPath = %q, want %q", manager.ProgramPath(), external)
	}
}

func TestExternalProgramRejectsAnotherSigner(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Everything.exe")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	original := verifySigner
	verifySigner = func(string) (string, error) { return "Somebody Else", nil }
	defer func() { verifySigner = original }()
	if err := New(dir).SetExternal(path); err == nil {
		t.Fatal("a program signed by another publisher must be rejected")
	}
}

func TestHideTrayIconKeepsTheRestOfTheFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Everything.ini")
	content := "[Everything]\r\nrun_as_admin=0\r\nshow_tray_icon=1\r\ncheck_for_updates_on_startup=0\r\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := hideTrayIcon(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "[Everything]\r\nrun_as_admin=0\r\nshow_tray_icon=0\r\ncheck_for_updates_on_startup=0\r\n"
	if string(data) != want {
		t.Fatalf("ini rewritten as %q", data)
	}
	// A file already hiding the icon is not rewritten.
	before, _ := os.ReadFile(path)
	if err := hideTrayIcon(path); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("a file that already hides the icon was rewritten")
	}
}

func TestHideTrayIconAddsTheKeyWhenMissing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Everything.ini")
	if err := os.WriteFile(path, []byte("[Everything]\r\nrun_as_admin=0\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := hideTrayIcon(path); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "show_tray_icon=0") {
		t.Fatalf("key missing after rewrite: %q", data)
	}
	if !strings.HasPrefix(string(data), "[Everything]") {
		t.Fatalf("section header lost: %q", data)
	}
}

func TestPresetConfigHidesTheTrayIcon(t *testing.T) {
	dir := t.TempDir()
	if err := prepareConfig(dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "Everything.ini"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "show_tray_icon=0") {
		t.Fatalf("preset does not hide the tray icon: %q", data)
	}
	if !strings.Contains(string(data), "check_for_updates_on_startup=0") {
		t.Fatalf("preset lost its other settings: %q", data)
	}
}
