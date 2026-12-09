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
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"

	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/everything"
	"github.com/tiramission/winbox/source/internal/winapi"
)

//go:embed assets/tray.png
var trayImage []byte

//go:embed assets/icon.png
var appIcon []byte

const appVersion = "0.10.6"

// trayItems holds the menu entries whose state follows the application.
type trayItems struct {
	startup *mygo.MenuItem
	check   *mygo.MenuItem
}

type application struct {
	preferences      config.Preferences
	path             string
	runtimeKeys      [2]string
	commandKeys      map[string]string
	commandProblems  map[string]string
	problems         [2]string
	startupProblem   string
	recording        int
	recordingHotkey  string
	editingHotkey    *config.CommandHotkey
	editingNewHotkey bool
	tray             *mygo.Tray
	trayMenu         trayItems
	settings         *mygo.Window
	settingsState    settingsState
	settingsRevision ui.Signal[uint64]
	updateRevision   ui.Signal[uint64]
	guide            *mygo.Window
	toastMessage     string
	toastKind        string
	shortcutHint     shortcutHint
	launcher         launcher
	screen           capture
	update           updateState
	pending          *mygo.Update
	updateWindow     *mygo.Window
	updateCancel     context.CancelFunc
	refreshCancel    context.CancelFunc
	fileSearch       *everything.Manager
	fileState        fileSearchState
	trayState        trayEntryState
	trayIcons        map[string]*ui.Bitmap
	appListState     appListState
	appIcons         map[string]*ui.Bitmap
}

func main() {
	// A console-subsystem development build would otherwise show a console
	// window for the app, and another one for the elevated helper. A console
	// shared with a terminal is left alone.
	winapi.HideOwnConsole()
	// The elevated file search helper starts here and does nothing else: it
	// must not take the single-instance lock, create a tray icon or register a
	// shortcut.
	if pid, program, hostDir, ok := everythingHostArgs(os.Args[1:]); ok {
		if err := everything.RunHost(pid, program, hostDir); err != nil {
			log.Print(err)
		}
		return
	}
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
	design.SetAccent(a.preferences.AccentColor)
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
	stopIconRefresh := mygo.Theme.OnUpdated(a.refreshNativeIcons)
	defer stopIconRefresh()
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
		a.shortcutHint.clear()
		if a.refreshCancel != nil {
			a.refreshCancel()
		}
		a.stopFileSearch()
		a.screen.closeSelection()
		for _, key := range a.runtimeKeys {
			if key != "" {
				mygo.GlobalShortcut.Unregister(key)
			}
		}
		for _, key := range a.commandKeys {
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

// everythingHostArgs reads the helper arguments. They are parsed before any
// user interface exists, so a missing or malformed value simply means this
// launch is the normal application. program and dir may be empty, which selects
// the copy and directory of this process.
func everythingHostArgs(args []string) (uint32, string, string, bool) {
	var pid uint32
	var program, dir string
	found := false
	for i := 0; i < len(args); i++ {
		switch {
		case strings.EqualFold(args[i], "--everything-host") && i+1 < len(args):
			if value, err := strconv.ParseUint(args[i+1], 10, 32); err == nil && value > 0 {
				pid = uint32(value)
				found = true
			}
			i++
		case strings.EqualFold(args[i], "--everything-program") && i+1 < len(args):
			program = args[i+1]
			i++
		case strings.EqualFold(args[i], "--everything-dir") && i+1 < len(args):
			dir = args[i+1]
			i++
		}
	}
	return pid, program, dir, found
}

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

func (a *application) newTrayMenu() *mygo.Menu {
	menu := mygo.NewMenu([]*mygo.MenuItem{
		// 开机启动用普通项 + 右侧徽标表示勾选状态，而不是系统复选框——Windows
		// 把复选标记画在标签左侧，与其他项的文字不对齐。
		{ID: "startup", Label: "开机启动", BadgeAlign: mygo.BadgeAlignRight, Click: func(*mygo.MenuItem, *mygo.Window) { a.updateStartup(!a.preferences.Startup) }},
		{Type: "separator"},
		{ID: "settings", Label: "设置", Click: func(*mygo.MenuItem, *mygo.Window) { a.showSettings() }},
		a.screen.pinsMenu(),
		{ID: "about", Label: "关于", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.openCategory(categoryAbout)
			a.showSettings()
		}},
		{Type: "separator"},
		{ID: "check", Label: "检查更新", Click: func(*mygo.MenuItem, *mygo.Window) { a.checkUpdates(true) }},
		{ID: "quit", Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	})
	a.trayMenu = trayItems{startup: menu.ItemByID("startup"), check: menu.ItemByID("check")}
	return menu
}

func (a *application) refreshNativeIcons() {
	if a.tray == nil {
		return
	}
	icon := design.NativeIcon()
	if icon == nil {
		return
	}
	if err := a.tray.SetIcon(icon, false); err != nil {
		log.Printf("set WinBox tray icon: %v", err)
	}
	for _, window := range mygo.Windows() {
		if err := window.SetIcon(icon); err != nil {
			log.Printf("set WinBox window icon: %v", err)
		}
	}
}

func (a *application) start() error {
	icon := design.NativeIcon()
	if icon == nil {
		icon = trayImage
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "winbox", Icon: icon, ToolTip: a.trayTip(), Menu: a.newTrayMenu()})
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
	a.commandKeys = make(map[string]string)
	a.commandProblems = make(map[string]string)
	for _, entry := range a.preferences.CommandHotkeys {
		if !entry.Enabled {
			continue
		}
		if err := a.registerCommandHotkey(entry.ID, entry.Key); err != nil {
			a.commandProblems[entry.ID] = "快捷键不可用，请修改或检查冲突。"
			continue
		}
		a.commandKeys[entry.ID] = entry.Key
	}
	a.screen.magnifier = a.preferences.Magnifier
	a.screen.disableSmartSelection = a.preferences.DisableSmartSelection
	a.screen.changed = func() {
		a.tray.SetMenu(a.newTrayMenu())
		a.syncTray()
	}
	a.screen.feedback = func(message string) { a.shortcutHint.show("", message) }
	a.screen.annotateColor = a.preferences.AnnotateColor
	a.screen.annotateStroke = a.preferences.AnnotateStroke
	a.screen.pinKeepZoom = a.preferences.PinKeepZoom
	a.screen.pinKey = a.commandKeys[config.PinImageHotkeyID]
	dir := filepath.Dir(a.path)
	a.launcher.historyPath = filepath.Join(dir, "usage.json")
	a.launcher.cachePath = filepath.Join(dir, startAppsFile)
	a.launcher.preferences = &a.preferences
	a.launcher.onSettings = a.showSettings
	a.launcher.onToggleDetails = a.updateResultDetails
	a.launcher.onFileSettings = func() {
		a.openCategory(categoryFiles)
		a.showSettings()
	}
	a.startFileSearch()
	a.launcher.refresh(false)
	a.scheduleAppRefresh()
	a.syncTray()
	return nil
}

// startFileSearch connects the launcher to WinBox's own Everything copy. It
// only reads the install state; nothing is downloaded or started here.
func (a *application) startFileSearch() {
	dir, err := everything.Dir()
	if err != nil {
		return
	}
	a.fileSearch = everything.New(dir)
	a.fileSearch.SetChanged(func() {
		mygo.RunOnMain(func() {
			if a.settings != nil {
				a.refreshSettingsView()
			}
		})
	})
	a.launcher.fileSearch = a.fileSearch
}

// stopFileSearch makes sure the helper finishes with WinBox. The helper also
// notices the exit itself, so this only has to leave the request behind.
func (a *application) stopFileSearch() {
	if a.fileSearch == nil || !a.preferences.Everything.Enabled || !everything.HostActive(a.fileSearch.Dir()) {
		return
	}
	_ = everything.StopHost(a.fileSearch.Dir())
}

// scheduleAppRefresh periodically rebuilds the launcher index in the background.
func (a *application) scheduleAppRefresh() {
	if a.refreshCancel != nil {
		a.refreshCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.refreshCancel = cancel
	interval := time.Duration(config.NormalizeAppRefreshSeconds(a.preferences.AppRefreshSeconds)) * time.Second
	go func() {
		timer := time.NewTimer(interval)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				mygo.RunOnMain(func() {
					if ctx.Err() == nil && !a.launcher.loading {
						a.launcher.refresh(true)
					}
				})
				timer.Reset(interval)
			}
		}
	}()
}

// syncTray keeps the menu's check mark and update availability in step with
// the current application state.
func (a *application) syncTray() {
	if a.tray == nil {
		return
	}
	a.tray.SetToolTip(a.trayTip())
	items := a.trayMenu
	if items.startup != nil {
		if a.preferences.Startup {
			items.startup.SetBadge("✓")
			items.startup.SetBadgeShape(mygo.BadgeShapeRounded)
		} else {
			items.startup.SetBadge("")
		}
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

func (a *application) trayTip() string {
	tip := "WinBox"
	if a.preferences.Features[0].Enabled && a.preferences.Features[0].Key != "" {
		tip += " · " + a.preferences.Features[0].Key
	}
	return tip
}

func (a *application) register(i int, key string) error {
	return mygo.GlobalShortcut.Register(key, func() {
		if a.settings != nil && a.settings.IsFocused() && a.acceptRecordedShortcut(key) {
			return
		}
		if i == 0 {
			a.launcher.toggle()
			a.showShortcutHint(key, "快速运行")
			return
		}
		if a.shortcutHint.window != nil {
			a.shortcutHint.clear()
			winapi.FlushDesktopComposition()
		}
		if s := a.screen.active; s != nil {
			if s.delay != nil {
				a.screen.cancelDelay(s)
			} else if !s.dialogOpen {
				a.screen.finishCapture(s)
			}
			return
		}
		if err := a.screen.begin(); err != nil {
			a.reportCaptureError(err)
			return
		}
		a.showShortcutHint(key, "截图")
	})
}

func (a *application) registerCommandHotkey(id, key string) error {
	return mygo.GlobalShortcut.Register(key, func() {
		if a.settings != nil && a.settings.IsFocused() && a.acceptRecordedShortcut(key) {
			return
		}
		a.executeCommandHotkey(id)
	})
}

func (a *application) executeCommandHotkey(id string) {
	for _, entry := range a.preferences.CommandHotkeys {
		if entry.ID == id && entry.Enabled {
			switch id {
			case config.CloseWindowHotkeyID:
				winapi.CloseForegroundWindow()
				a.showShortcutHint(entry.Key, entry.Name)
				return
			case config.PinImageHotkeyID:
				if err := a.screen.pinFromShortcut(); err != nil {
					a.shortcutHint.show(entry.Key, err.Error())
				} else {
					a.showShortcutHint(entry.Key, entry.Name)
				}
				return
			}
			a.showShortcutHint(entry.Key, entry.Name)
			command, name := entry.Command, entry.Name
			go a.runCommand(command, name)
			return
		}
	}
}

func (a *application) runCommand(command, name string) {
	process := exec.Command("cmd.exe")
	// cmd.exe strips the outer quotes with /s. Its shell syntax must reach
	// it verbatim, including quotes around executable paths and arguments.
	process.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:       `cmd.exe /d /s /c "` + command + `"`,
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
	if err := process.Start(); err != nil {
		a.commandError(name, err)
		return
	}
	if err := process.Wait(); err != nil {
		a.commandError(name, err)
	}
}

func (a *application) commandError(name string, err error) {
	mygo.RunOnMain(func() {
		a.toastMessage, a.toastKind = fmt.Sprintf("无法执行「%s」：%v", name, err), "danger"
		if a.settings != nil {
			a.refreshSettingsView()
		}
	})
}

func (a *application) reportCaptureError(err error) {
	var win *mygo.Window
	win = design.NewWindow(mygo.WindowOptions{Title: "截图失败", Width: 420, Height: 180, Frameless: true, Content: design.View(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(design.SpaceL), s.Gap(design.SpaceM)).Children(func() {
			design.WindowHeader("截图失败", func() { win.Close() })
			ui.Text("无法捕获桌面。"+err.Error()).Style(s.FontSize(design.FontHint), s.NoWrap(false))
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
