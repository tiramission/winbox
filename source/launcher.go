package main

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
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
	launcherGap     = 10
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

type revealAction struct {
	path       string
	openFolder bool
}

// selectedRevealable reports whether Shift+Enter can locate the selected
// result in Explorer.
func (l *launcher) selectedRevealable() bool {
	if l.selected < 0 || l.selected >= len(l.results) {
		return false
	}
	_, ok := launcherRevealAction(l.results[l.selected])
	return ok
}

// launcherRevealAction is the filesystem location Explorer should show for a
// result: the target program for a traditional app shortcut, the package
// directory for a packaged app, and the item itself for paths and files.
func launcherRevealAction(item target) (revealAction, bool) {
	switch item.Kind {
	case kindAction, kindURL:
		return revealAction{}, false
	case kindUWP:
		if path, ok := localFilesystemPath(item.DetailPath); ok {
			return revealAction{path: path, openFolder: true}, true
		}
		for _, candidate := range []string{item.TargetPath, item.Path} {
			if path, ok := localFilesystemPath(candidate); ok {
				return revealAction{path: path}, true
			}
		}
		return revealAction{}, false
	case kindApp:
		if path, ok := localFilesystemPath(item.TargetPath); ok {
			return revealAction{path: path}, true
		}
	}
	if path, ok := localFilesystemPath(item.Path); ok {
		return revealAction{path: path}, true
	}
	return revealAction{}, false
}

func localFilesystemPath(value string) (string, bool) {
	value = strings.TrimSpace(strings.Trim(value, "\""))
	if value == "" || !filepath.IsAbs(value) {
		return "", false
	}
	return value, true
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
	openLauncherFolder   = openFolderInExplorer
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
	return winapi.SelectInExplorer(path)
}

func openFolderInExplorer(path string) error {
	return openWithShell(0, path)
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
		action, ok := launcherRevealAction(item)
		if !ok {
			l.problem = "无法在资源管理器中定位「" + item.Name + "」。"
			return
		}
		if action.openFolder {
			err = openLauncherFolder(action.path)
		} else {
			err = revealLauncherTarget(action.path)
		}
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

func (l *launcher) move(delta int) {
	if len(l.results) == 0 {
		return
	}
	l.selected = max(0, min(len(l.results)-1, l.selected+delta))
	l.refreshView()
}
