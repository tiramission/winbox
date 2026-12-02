package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"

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
	window                    *mygo.Window
	width, height             int
	input                     ui.Handle
	focus                     bool
	previous                  uintptr
	query, lastQuery, problem string
	entries, results, recent  []target
	selected                  int
	list                      components.ListState
	historyPath, cachePath    string
	history                   map[string]int64
	loading                   bool
	built                     bool
	builtOptions              config.SearchOptions
	generation                int
	icons                     map[string]*ui.Bitmap
	preferences               *config.Preferences
	onSettings                func()
	onToggleDetails           func(show bool)
	onFileSettings            func()
	fileSearch                *everything.Manager
	files                     []target
	fileQuery                 string
	fileGeneration            int
	fileTimer                 *time.Timer
	fileSearchDown            bool
	submitMods                ui.Modifiers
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
		if options.StartMenu || options.UWP {
			entries = prepareEntries(mergeStartApps(installedApps(options.StartMenu), options.UWP, cache))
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
				l.window.Invalidate()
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
		if at := history[entry.Path]; at != 0 {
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
	l.window = mygo.NewWindow(mygo.WindowOptions{
		Title: "WinBox 快速运行", Hidden: true,
		Width: l.width, Height: l.height,
		MinWidth: l.width, MinHeight: launcherMinH, MaxWidth: l.width, MaxHeight: launcherMaxH,
		Frameless: true, SkipTaskbar: true, AlwaysOnTop: true, Transparent: true, Vibrancy: mygo.VibrancyGlass,
		Content: ui.View(l.view),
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
		l.list.Selected = &l.selected
		l.list.OnSubmit = l.activate
	}
	l.query, l.lastQuery, l.problem = "", "", ""
	l.files, l.fileQuery, l.fileSearchDown = nil, "", false
	l.filter()
	l.focus = true
	l.fit()
	l.place()
	l.window.Show()
	l.window.Focus()
	l.window.Invalidate()
	if !l.loading {
		l.refresh(false)
	}
	l.checkFileSearch()
}

// checkFileSearch asks whether the file search instance answers, so the footer
// can say it is not running before the first query. The check is a single ES
// call and never starts or elevates Everything.
func (l *launcher) checkFileSearch() {
	if l.fileSearch == nil || !l.preferences.Everything.Enabled {
		l.fileSearchDown = false
		return
	}
	if !l.fileSearch.Ready() {
		l.fileSearchDown = true
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_, err := l.fileSearch.Version(ctx)
		mygo.RunOnMain(func() {
			l.fileSearchDown = err != nil
			if l.window != nil {
				l.window.Invalidate()
			}
		})
	}()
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
	l.query, l.lastQuery, l.problem = "", "", ""
	l.filter()
	l.focus = true
	l.fit()
	if l.window != nil {
		l.window.Invalidate()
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
	}
	if len(results) > options.Limit {
		results = results[:options.Limit]
	}
	if query != "" && l.fileQuery == query && len(l.files) > 0 {
		results = mergeFiles(results, l.files, options.Limit)
	}
	l.results = results
	l.selected = 0
	l.list.ScrollTo(0, ui.Start)
}

// scheduleFiles starts one file query after the typing pause. A newer query
// supersedes the timer and any query already running, so results for a stale
// query never appear.
func (l *launcher) scheduleFiles() {
	if l.fileTimer != nil {
		l.fileTimer.Stop()
		l.fileTimer = nil
	}
	l.fileGeneration++
	query := strings.TrimSpace(l.query)
	if l.fileSearch == nil || !l.preferences.Everything.Enabled {
		l.files, l.fileQuery, l.fileSearchDown = nil, "", false
		return
	}
	if !l.fileSearch.Ready() {
		// Installed files are missing: there is nothing to ask. A previous
		// "not running" note stays until a query answers again.
		l.files, l.fileQuery, l.fileSearchDown = nil, "", true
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
		l.fileSearchDown = err != nil
		l.applyFilter()
		l.fit()
		if l.window != nil {
			l.window.Invalidate()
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

func (l *launcher) itemIcon(c *ui.Context, item target) ui.Element {
	if item.Icon != nil {
		if l.icons == nil {
			l.icons = map[string]*ui.Bitmap{}
		}
		bitmap := l.icons[item.Path]
		if bitmap == nil {
			bitmap = ui.NewBitmap(item.Icon)
			l.icons[item.Path] = bitmap
		}
		return components.Image(c, bitmap).Size(18, 18)
	}
	return components.Icon(c, iconFor(item.Kind)).Size(16, 16).TextColor(c.Theme().TextMuted)
}

func iconFor(kind string) func() *ui.SVG {
	switch kind {
	case kindURL:
		return lucide.Globe
	case kindPath, kindFolder:
		return lucide.Folder
	case kindFile:
		return lucide.FileText
	}
	return lucide.AppWindow
}

func sourceIcon(source string) func() *ui.SVG {
	switch source {
	case sourceStartMenu:
		return lucide.PanelsTopLeft
	case sourceAppsFolder:
		return lucide.Boxes
	case sourceDirect:
		return lucide.Keyboard
	case sourceEverything:
		return lucide.FileSearch
	default:
		return lucide.CircleQuestionMark
	}
}

func kindIcon(kind string) func() *ui.SVG {
	switch kind {
	case kindApp:
		return lucide.AppWindow
	case kindURL:
		return lucide.Globe
	case kindPath, kindFolder:
		return lucide.Folder
	case kindFile:
		return lucide.FileText
	case kindUWP:
		return lucide.Package
	default:
		return lucide.AppWindow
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
	}
	return "传统应用"
}

func sourceLabel(source string) string {
	switch source {
	case sourceStartMenu:
		return "开始菜单"
	case sourceAppsFolder:
		return "应用列表"
	case sourceDirect:
		return "直接输入"
	case sourceEverything:
		return "Everything"
	default:
		return "其他来源"
	}
}

func sourceDescription(source string) string {
	switch source {
	case sourceStartMenu:
		return "此结果来自 Windows 开始菜单中的快捷方式。"
	case sourceAppsFolder:
		return "此结果来自 Windows 已安装的打包应用列表。"
	case sourceDirect:
		return "此结果由搜索框中直接输入的网址或路径生成。"
	case sourceEverything:
		return "此结果由 WinBox 自己的 Everything 索引搜索得到。"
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
	default:
		return "此标签说明结果的应用类型。"
	}
}

func resultDetailTooltip(item target, visibleDetail string) string {
	if item.Source != sourceStartMenu || item.TargetPath == "" {
		return visibleDetail
	}
	tooltip := "快捷方式目标位置：" + item.TargetPath
	if item.Kind == kindUWP && visibleDetail != "" {
		tooltip += "\n应用包位置：" + visibleDetail
	}
	return tooltip
}

func (l *launcher) view(c *ui.Context) {
	design.ApplyVibrant(c)
	t := c.Theme()
	root := ui.Column(c).Fill().Padding(launcherPadding).Gap(launcherGap)
	// The text box takes Enter for its submission gesture together with any
	// modifier, so the modifiers are recorded as the key arrives and the
	// submission decides what to do from them.
	root.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind != ui.InputKeyDown || ev.Key != ui.KeyEnter {
			return
		}
		// A text box submits on Enter and on Shift+Enter but ignores
		// Ctrl+Enter, so the copy gesture is taken here while the other two
		// are read from the submission that follows.
		if ev.Mods&ui.Ctrl != 0 {
			if !ev.Repeat {
				l.open(l.selected, openCopy)
			}
			return
		}
		l.submitMods = ev.Mods
	})
	root.Children(func() {
		field := ui.Box(c).FillWidth().Height(launcherInput)
		field.Children(func() {
			label, placeholder := "搜索应用", "搜索应用，或输入网址、本地路径"
			if l.preferences.Everything.Enabled {
				label, placeholder = "搜索应用或文件", "搜索应用、文件，或输入网址、本地路径"
			}
			input := components.TextBox(c, &l.query, components.TextBoxOptions{LeadingIcon: lucide.Search()}).Label(label).Placeholder(placeholder).FillWidth().Bind(&l.input)
			if l.focus {
				l.focus = false
				l.input.Focus(c)
			}
			input.OnSubmit(func() {
				mods := l.submitMods
				l.submitMods = 0
				switch {
				case mods&ui.Shift != 0:
					l.open(l.selected, openReveal)
				case mods&ui.Ctrl != 0:
					l.open(l.selected, openCopy)
				default:
					l.activate(l.selected)
				}
			})
			if !input.Composing() {
				l.input.OnShortcut(c, 0, ui.KeyDown, func() { l.move(1) })
				l.input.OnShortcut(c, 0, ui.KeyUp, func() { l.move(-1) })
				l.input.OnShortcut(c, ui.Ctrl, ui.KeyD, l.toggleDetails)
				l.input.OnShortcut(c, ui.Ctrl, ui.KeyE, l.openFileSettings)
				l.input.OnShortcut(c, ui.Ctrl, ui.KeyE, l.openFileSettings)
				c.OnShortcut(0, ui.KeyEscape, func() {
					if l.query != "" {
						l.clear()
						return
					}
					l.dismiss()
				})
			}
			if l.query != "" {
				ui.Box(c).Absolute().Right(6).Top(7).Children(func() {
					components.IconButton(c, lucide.X(), "清除搜索", components.IconButtonCompact).OnClick(l.clear)
				})
			}
		})
		if l.query != l.lastQuery {
			l.lastQuery = l.query
			l.problem = ""
			l.filter()
			l.fit()
		}
		if l.problem != "" {
			components.Text(c, l.problem).FontSize(design.FontButton).TextColor(t.Danger).Wrap()
		}
		if len(l.results) == 0 {
			l.emptyState(c)
		} else {
			components.List(c, &l.list, len(l.results), func(i int) {
				item := l.results[i]
				row := ui.Row(c).FillWidth().Height(launcherRow).Gap(design.SpaceM).Padding(design.SpaceS, design.SpaceS).Radius(design.RadiusControl)
				if i == l.selected {
					row.Background(t.Accent.Alpha(0.10)).BorderWidth(1).BorderColor(t.Accent.Alpha(0.28))
				} else if row.Hovered() {
					row.Background(t.Text.Alpha(0.05))
				}
				row.Children(func() {
					tile := ui.Box(c).Size(26, 26).Radius(design.RadiusControl).Center().Background(t.Text.Alpha(0.06))
					tile.Children(func() {
						l.itemIcon(c, item)
					})
					ui.Column(c).Gap(1).MinWidth(0).Children(func() {
						components.Text(c, item.Name).FontSize(design.FontBody).SingleLine().Ellipsis("…")
						if !l.preferences.HideResultDetails {
							detail := item.Path
							if item.Kind == kindUWP {
								detail = item.DetailPath
							}
							if detail != "" {
								path := components.Text(c, detail).FontSize(design.FontHint).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
								components.Tooltip(c, path, resultDetailTooltip(item, detail))
							}
						}
					})
					ui.Spacer(c)
					ui.Row(c).Gap(design.SpaceXS).Children(func() {
						l.resultMarker(c, sourceIcon(item.Source), "来源："+sourceLabel(item.Source), sourceDescription(item.Source), t.Accent.Alpha(0.09))
						l.resultMarker(c, kindIcon(item.Kind), "类型："+kindLabel(item.Kind), kindDescription(item.Kind), t.Text.Alpha(0.055))
					})
				})
			}).Fill()
		}
		ui.Row(c).FillWidth().Height(launcherFooter).Gap(design.SpaceL).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Gap(design.SpaceS).AlignItems(ui.Center).Children(func() {
				components.Text(c, "WinBox").FontSize(design.FontHint).TextColor(t.TextMuted)
				components.IconButton(c, lucide.Settings(), "打开 WinBox 设置", components.IconButtonCompact).OnClick(l.openSettings)
			})
			ui.Spacer(c)
			l.hint(c, "↑↓", "选择")
			l.hint(c, "Enter", "打开")
			// With a file result on screen Shift+Enter explains itself better
			// than the details toggle, which still works.
			fileResult := l.hasFileResult()
			if fileResult {
				l.hint(c, "Shift+Enter", "定位")
			}
			if l.query != "" {
				l.hint(c, "Esc", "清空")
			} else {
				l.hint(c, "Esc", "关闭")
			}
			switch {
			case l.fileSearchDown:
				l.hint(c, "Ctrl+E", "Everything 未运行")
			case fileResult:
			default:
				detailState := "开"
				if l.preferences.HideResultDetails {
					detailState = "关"
				}
				l.hint(c, "Ctrl+D", "详情 "+detailState)
			}
		})
	})
}

func (l *launcher) resultMarker(c *ui.Context, icon func() *ui.SVG, label, description string, background ui.Color) {
	t := c.Theme()
	badge := ui.Box(c).Size(25, 25).Shrink(0).Radius(design.RadiusControl).Center().Background(background)
	badge.Children(func() {
		glyph := components.Icon(c, icon).Size(15, 15).TextColor(t.TextMuted).Label(label)
		components.Tooltip(c, glyph, description)
	})
}

func (l *launcher) hint(c *ui.Context, key, label string) {
	t := c.Theme()
	ui.Row(c).Gap(design.SpaceXS).Children(func() {
		design.Keycap(c, key)
		components.Text(c, label).FontSize(design.FontHint).TextColor(t.TextMuted)
	})
}

func (l *launcher) emptyState(c *ui.Context) {
	if !l.preferences.SearchEnabled() {
		ui.Column(c).Fill().Center().Gap(design.SpaceS).Children(func() {
			components.Icon(c, lucide.SearchX).Size(22, 22).TextColor(c.Theme().TextMuted)
			components.Text(c, "所有搜索源已关闭").FontSize(design.FontBody)
			components.Text(c, "在设置里重新打开开始菜单、打包应用、网址或路径").FontSize(design.FontHint).TextColor(c.Theme().TextMuted)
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
	design.StateBlock(c, lucide.Search, message, hint)
}

func (l *launcher) move(delta int) {
	if len(l.results) == 0 {
		return
	}
	l.selected = max(0, min(len(l.results)-1, l.selected+delta))
	l.list.ScrollIntoView(l.selected)
}
