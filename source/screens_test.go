package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/tiramission/winbox/source/internal/config"
)

// TestCaptureScreens writes PNGs of each surface so the layout can be looked
// at without running the app. It only runs when WINBOX_SCREENS names a folder.
func TestCaptureScreens(t *testing.T) {
	dir := os.Getenv("WINBOX_SCREENS")
	if dir == "" {
		t.Skip("set WINBOX_SCREENS to a folder to write preview images")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	entries := []target{
		{Name: "Visual Studio Code", Path: "code", Kind: kindApp},
		{Name: "计算器", Path: "calc", Kind: kindUWP},
		{Name: "文件资源管理器", Path: "explorer", Kind: kindApp},
		{Name: "记事本", Path: "notepad", Kind: kindApp},
		{Name: "终端", Path: "terminal", Kind: kindApp},
		{Name: "设置", Path: "settings", Kind: kindApp},
		{Name: "https://github.com/tiramission/winbox", Path: "https://github.com/tiramission/winbox", Kind: kindURL},
	}
	shot := func(name string, view func(*ui.Context), width, height int, dark bool) {
		tt := ui.NewTester(view, width, height)
		tt.SetDark(dark)
		tt.Frame()
		path := filepath.Join(dir, name)
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		if err := png.Encode(file, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	prefs := config.Preferences{Search: config.DefaultSearch, Features: config.DefaultFeatures, Magnifier: true, AutoUpdate: true}
	for _, dark := range []bool{false, true} {
		suffix := ""
		if dark {
			suffix = "-dark"
		}
		for _, rows := range []int{0, 3, 8} {
			l := launcher{preferences: &prefs, entries: entries, focus: true}
			l.list.Selected = &l.selected
			l.query = ""
			if rows > 0 {
				l.query = "e"
			}
			l.filter()
			height := l.preferredHeight()
			shot("launcher-"+itoa(int64(rows))+suffix+".png", l.view, 660, height, dark)
		}
		a := application{preferences: prefs}
		for _, category := range []string{categoryGeneral, categoryLauncher, categoryCapture, categoryAbout} {
			a.settingsState.Category = category
			shot("settings-"+category+suffix+".png", a.settingsView, 780, 660, dark)
		}
		guideApp := application{preferences: prefs}
		shot("guide"+suffix+".png", func(c *ui.Context) {
			guideApp.guideView(c, func() {})
		}, 480, 570, dark)
		for _, phase := range []updatePhase{updateChecking, updateLatest, updateAvailable, updateFailed, updateReady} {
			a := application{update: updateState{phase: phase, version: "0.5.0", notes: "- 启动器高度随结果收缩\n- 新增五个搜索源开关", problem: "网络连接超时"}}
			width, height := updateWindowSize(phase)
			shot("update-"+itoa(int64(phase))+suffix+".png", a.updateView, width, height, dark)
		}
	}
	_ = image.Rect
}
