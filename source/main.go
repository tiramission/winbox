package main

import (
	_ "embed"
	"errors"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/plugins/updater/native"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/theme"

	"github.com/tiramission/winbox/source/internal/config"
)

//go:embed assets/tray.png
var trayImage []byte

const appVersion = "0.2.0"

type application struct {
	preferences    config.Preferences
	path           string
	runtimeKeys    [2]string
	problems       [2]string
	startupProblem string
	recording      int
	tray           *mygo.Tray
	settings       *mygo.Window
	guide          *mygo.Window
	toastMessage   string
	toastKind      string
	launcher       launcher
	screen         capture
}

func main() {
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	a := &application{path: filepath.Join(dir, "WinBox", "settings.json")}
	a.preferences, err = config.Load(a.path)
	if err != nil {
		a.startupProblem = "无法读取设置：" + err.Error()
	}
	mygo.App.SetName("WinBox")
	mygo.Use(native.New(updater.Options{}))
	mygo.App.OnWindowAllClosed(func() {})
	var startupErr error
	mygo.App.WhenReady(func() {
		startupErr = a.start()
		if startupErr != nil {
			mygo.App.Quit()
			return
		}
		switch {
		case hasFlag("--settings"):
			a.showSettings()
		case hasFlag("--quick"):
			a.launcher.toggle()
		case hasFlag("--capture"):
			if err := a.screen.begin(); err != nil {
				a.reportCaptureError(err)
			}
		}
		if !a.preferences.Welcome && !hasFlag("--settings") && !hasFlag("--quick") && !hasFlag("--capture") {
			a.showGuide()
		}
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.screen.closeSelection()
		for _, key := range a.runtimeKeys {
			if key != "" {
				mygo.GlobalShortcut.Unregister(key)
			}
		}
	})
	if err := errors.Join(mygo.App.Run(), startupErr); err != nil {
		log.Fatal(err)
	}
}

func hasFlag(name string) bool {
	for _, arg := range os.Args[1:] {
		if arg == name {
			return true
		}
	}
	return false
}

func (a *application) start() error {
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "快速运行", Click: func(*mygo.MenuItem, *mygo.Window) { a.launcher.toggle() }},
		{Label: "截图", Click: func(*mygo.MenuItem, *mygo.Window) {
			if err := a.screen.begin(); err != nil {
				a.reportCaptureError(err)
			}
		}},
		{Type: "separator"},
		{Label: "显示全部贴图", Click: func(*mygo.MenuItem, *mygo.Window) { a.screen.showPins() }},
		{Label: "关闭全部贴图", Click: func(*mygo.MenuItem, *mygo.Window) { a.screen.closePins() }},
		{Type: "separator"},
		{Label: "设置…", Click: func(*mygo.MenuItem, *mygo.Window) { a.showSettings() }},
		{Label: "关于 WinBox", Click: func(*mygo.MenuItem, *mygo.Window) { a.showSettings() }},
		{Type: "separator"},
		updater.MenuItem(),
		{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	})
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "winbox", Icon: trayImage, ToolTip: "WinBox", Menu: menu})
	if err != nil {
		return err
	}
	a.tray = tray
	tray.OnClick(a.showSettings)
	for i, entry := range a.preferences.Features {
		if !entry.Enabled {
			continue
		}
		if err := a.register(i, entry.Key); err != nil {
			a.problems[i] = "快捷键不可用，请修改。"
			continue
		}
		a.runtimeKeys[i] = entry.Key
	}
	a.screen.magnifier = a.preferences.Magnifier
	a.launcher.historyPath = filepath.Join(filepath.Dir(a.path), "usage.json")
	a.launcher.refresh()
	return nil
}

func (a *application) register(i int, key string) error {
	return mygo.GlobalShortcut.Register(key, func() {
		if a.recording != 0 && a.settings != nil && a.settings.IsFocused() {
			a.recordShortcut(key)
			a.settings.Invalidate()
			return
		}
		if i == 0 {
			a.launcher.toggle()
			return
		}
		if err := a.screen.begin(); err != nil {
			a.reportCaptureError(err)
		}
	})
}

func (a *application) reportCaptureError(err error) {
	mygo.NewWindow(mygo.WindowOptions{Title: "截图失败", Width: 420, Height: 160, Content: ui.View(func(c *ui.Context) {
		theme.Apply(c)
		ui.Column(c).Fill().Padding(20).Children(func() { components.Text(c, "无法捕获桌面。"+err.Error()).Wrap() })
	})})
}
