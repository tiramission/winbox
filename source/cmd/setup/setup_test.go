package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestUninstallDataOptionStartsUnchecked(t *testing.T) {
	configDirectory := t.TempDir()
	request := setupRequest{uninstall: true, directory: filepath.Join(t.TempDir(), "Program")}
	phase := ui.NewSignal(setupReady)
	tester := ui.NewTester(func() {
		setupView(func() *mygo.Window { return nil }, request, "卸载", configDirectory, phase)
	}, setupWidth, setupUninstallHeight)
	for _, text := range []string{"安装路径", request.directory, "数据路径", filepath.Join(configDirectory, "WinBox")} {
		if !tester.HasText(text) {
			t.Errorf("uninstall view does not show %q", text)
		}
	}
	for _, path := range []string{request.directory, filepath.Join(configDirectory, "WinBox")} {
		bounds, found := tester.Find(path)
		if !found {
			t.Fatalf("path not found: %q", path)
		}
		tester.ClickAt(ui.Point{X: bounds.X + 12, Y: bounds.Y + 12})
		tester.Key(ui.Ctrl, ui.KeyA)
		tester.Key(ui.Ctrl, ui.KeyC)
		if copied := tester.Clipboard(); copied != path {
			t.Errorf("copied %q, want %q", copied, path)
		}
	}
	if _, found := tester.Find("卸载并清除数据"); found {
		t.Fatal("cleaning data is selected by default")
	}
	if err := tester.Click("同时清除用户数据"); err != nil {
		t.Fatal(err)
	}
	if _, found := tester.Find("卸载并清除数据"); !found {
		t.Fatal("confirm button does not show the selected cleanup")
	}
	if err := tester.Click("同时清除用户数据"); err != nil {
		t.Fatal(err)
	}
	if _, found := tester.Find("卸载并清除数据"); found {
		t.Fatal("confirm button still shows cleanup after unchecking")
	}
}

func TestRemoveUserDataOnlyRemovesWinBoxDirectory(t *testing.T) {
	configDirectory := t.TempDir()
	winboxDirectory := filepath.Join(configDirectory, "WinBox")
	sibling := filepath.Join(configDirectory, "keep.txt")
	if err := os.MkdirAll(filepath.Join(winboxDirectory, "everything"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{sibling, filepath.Join(winboxDirectory, "everything", "Everything.db")} {
		if err := os.WriteFile(path, []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := removeUserData(configDirectory); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(winboxDirectory); !os.IsNotExist(err) {
		t.Fatalf("WinBox directory remains: %v", err)
	}
	if _, err := os.Stat(sibling); err != nil {
		t.Fatalf("sibling was not preserved: %v", err)
	}
	if err := removeUserData(configDirectory); err != nil {
		t.Fatalf("missing directory should be harmless: %v", err)
	}
}
