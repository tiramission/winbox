package main

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/theme"

	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/winapi"
)

//go:embed assets/tray.png
var trayImage []byte

//go:embed assets/icon.png
var appIcon []byte

const appVersion = "0.5.0"

// trayItems holds the menu entries whose state follows the application.
type trayItems struct {
	quick, capture      *mygo.MenuItem
	showPins, closePins *mygo.MenuItem
	startup             *mygo.MenuItem
	check               *mygo.MenuItem
}

type application struct {
	preferences      config.Preferences
	path             string
	runtimeKeys      [2]string
	problems         [2]string
	startupProblem   string
	recording        int
	tray             *mygo.Tray
	trayMenu         trayItems
	settings         *mygo.Window
	settingsState    components.SettingsState
	guide            *mygo.Window
	toastMessage     string
	toastKind        string
	launcher         launcher
	screen           capture
	update           updateState
	pending          *mygo.Update
	updateWindow     *mygo.Window
	updateCancel     context.CancelFunc
}

func main() {
	mygo.App.SetName("WinBox")
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	a := &application{path: filepath.Join(dir, "WinBox", "settings.json")}
	a.preferences, err = config.Load(a.path)
	if err != nil {
		a.startupProblem = "无法读取设置：" + err.Error()
	}
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		mygo.RunOnMain(func() {
			action := launchAction(args)
			if action == actionNone {
				action = actionSettings
			}
			a.runAction(action)
		})
	})
	var startupErr error
	mygo.App.WhenReady(func() {
		startupErr = a.start()
		if startupErr != nil {
			mygo.App.Quit()
			return
		}
		action := launchAction(os.Args[1:])
		a.runAction(action)
		if action == actionNone && !a.preferences.Welcome {
			a.showGuide()
		}
		if shouldAutoCheck(a.preferences, time.Now()) {
			go func() {
				time.Sleep(3 * time.Second)
				mygo.RunOnMain(func() { a.checkUpdates(false) })
			}()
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

const (
	actionNone     = ""
	actionSettings = "settings"
	actionQuick    = "quick"
	actionCapture  = "capture"
)

// launchAction reads the flags a launch was given, in order of priority.
func launchAction(args []string) string {
	for _, arg := range args {
		switch strings.ToLower(strings.TrimSpace(arg)) {
		case "--quick":
			return actionQuick
		case "--settings":
			return actionSettings
		case "--capture":
			return actionCapture
		}
	}
	return actionNone
}

func (a *application) runAction(action string) {
	switch action {
	case actionSettings:
		a.showSettings()
	case actionQuick:
		a.launcher.show()
	case actionCapture:
		if a.screen.active == nil {
			if err := a.screen.begin(); err != nil {
				a.reportCaptureError(err)
			}
		}
	}
}

func (a *application) start() error {
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{ID: "quick", Label: "快速运行", Click: func(*mygo.MenuItem, *mygo.Window) { a.launcher.toggle() }},
		{ID: "capture", Label: "截图", Click: func(*mygo.MenuItem, *mygo.Window) {
			if err := a.screen.begin(); err != nil {
				a.reportCaptureError(err)
			}
		}},
		{Type: "separator"},
		{ID: "show-pins", Label: "显示全部贴图", Click: func(*mygo.MenuItem, *mygo.Window) { a.screen.showPins() }},
		{ID: "close-pins", Label: "关闭全部贴图", Click: func(*mygo.MenuItem, *mygo.Window) { a.screen.closePins(); a.syncTray() }},
		{Type: "separator"},
		{ID: "startup", Type: "checkbox", Label: "开机启动", Click: func(*mygo.MenuItem, *mygo.Window) { a.updateStartup(!a.preferences.Startup) }},
		{Type: "separator"},
		{ID: "settings", Label: "设置…", Click: func(*mygo.MenuItem, *mygo.Window) { a.showSettings() }},
		{ID: "about", Label: "关于 WinBox", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.openCategory(categoryAbout)
			a.showSettings()
		}},
		{Type: "separator"},
		{ID: "check", Label: "检查更新…", Click: func(*mygo.MenuItem, *mygo.Window) { a.checkUpdates(true) }},
		{ID: "quit", Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	})
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "winbox", Icon: trayImage, ToolTip: a.trayTip(), Menu: menu})
	if err != nil {
		return err
	}
	a.tray = tray
	a.trayMenu = trayItems{
		quick:     menu.ItemByID("quick"),
		capture:   menu.ItemByID("capture"),
		showPins:  menu.ItemByID("show-pins"),
		closePins: menu.ItemByID("close-pins"),
		startup:   menu.ItemByID("startup"),
		check:     menu.ItemByID("check"),
	}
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
	a.screen.changed = a.syncTray
	dir := filepath.Dir(a.path)
	a.launcher.historyPath = filepath.Join(dir, "usage.json")
	a.launcher.cachePath = filepath.Join(dir, startAppsFile)
	a.launcher.preferences = &a.preferences
	a.launcher.refresh(false)
	a.syncTray()
	return nil
}

// syncTray keeps the menu's check marks, disabled items and tooltip in step
// with the current settings and open pins.
func (a *application) syncTray() {
	if a.tray == nil {
		return
	}
	a.tray.SetToolTip(a.trayTip())
	items := a.trayMenu
	if items.startup != nil {
		items.startup.SetChecked(a.preferences.Startup)
	}
	pins := len(a.screen.pins)
	if items.showPins != nil {
		items.showPins.SetEnabled(pins > 0)
	}
	if items.closePins != nil {
		items.closePins.SetEnabled(pins > 0)
	}
	if items.quick != nil {
		enabled := a.preferences.Features[0].Enabled
		items.quick.SetEnabled(enabled)
		items.quick.SetSubtitle(disabledHint(enabled))
	}
	if items.capture != nil {
		enabled := a.preferences.Features[1].Enabled
		items.capture.SetEnabled(enabled)
		items.capture.SetSubtitle(disabledHint(enabled))
	}
	if items.check != nil {
		busy := a.update.phase == updateChecking || a.update.phase == updateDownloading
		items.check.SetEnabled(!busy)
		if busy {
			items.check.SetSubtitle("正在检查")
		} else {
			items.check.SetSubtitle("")
		}
	}
}

func disabledHint(enabled bool) string {
	if enabled {
		return ""
	}
	return "已在设置中关闭"
}

func (a *application) trayTip() string {
	tip := "WinBox"
	if a.preferences.Features[0].Enabled && a.preferences.Features[0].Key != "" {
		tip += " · " + a.preferences.Features[0].Key
	}
	return tip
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
	var win *mygo.Window
	win = mygo.NewWindow(mygo.WindowOptions{Title: "截图失败", Width: 420, Height: 180, Frameless: true, Content: ui.View(func(c *ui.Context) {
		theme.Apply(c)
		ui.Column(c).Fill().Padding(design.SpaceL).Gap(design.SpaceM).Children(func() {
			design.WindowHeader(c, "截图失败", func() { win.Close() })
			components.Text(c, "无法捕获桌面。"+err.Error()).FontSize(design.FontHint).Wrap()
		})
	})})
	winapi.RoundWindow(win.NativeHandle())
	winapi.TrimCaption(win.NativeHandle())
}

var appIconOnce sync.Once
var appIconValue *ui.Bitmap

// appIconBitmap decodes the embedded application icon once.
func appIconBitmap() *ui.Bitmap {
	appIconOnce.Do(func() {
		img, err := png.Decode(bytes.NewReader(appIcon))
		if err == nil {
			appIconValue = ui.NewBitmap(img)
		}
	})
	return appIconValue
}

var _ = fmt.Sprintf
