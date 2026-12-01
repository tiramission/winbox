package main

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/Cyenoch/mygoui"
	"github.com/Cyenoch/mygoui/form"
	"github.com/Cyenoch/mygoui/list"
	"github.com/Cyenoch/mygoui/overlay"
	"github.com/Cyenoch/mygoui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/design"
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
	startAppsMaxAge = 24 * time.Hour
	startAppsFile   = "start-apps.json"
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
	list                      list.ListBoxState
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
	cache := appCache{Path: l.cachePath, MaxAge: startAppsMaxAge, Refresh: force}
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
	}
	l.query, l.lastQuery, l.problem = "", "", ""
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
	l.window.Hide()
	winapi.RestoreForeground(l.previous)
	l.previous = 0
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
	options := l.preferences.Search
	var results []target
	if strings.TrimSpace(l.query) == "" {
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
	l.results = results
	l.selected = 0
	l.list.Highlight = 0
	l.list.SelectedKey = ""
	l.list.List.ScrollTo(0, ui.Start)
	if len(results) > 0 {
		l.list.SelectedKey = results[0].Path
	}
}

func (l *launcher) activate(index int) {
	if index < 0 || index >= len(l.results) {
		return
	}
	item := l.results[index]
	path, err := windows.UTF16PtrFromString(item.Path)
	if err == nil {
		err = windows.ShellExecute(windows.Handle(l.window.NativeHandle()), nil, path, nil, nil, 1)
	}
	if err != nil {
		l.problem = "无法打开「" + item.Name + "」。请检查路径或应用是否可用。"
		return
	}
	if item.Kind == kindApp || item.Kind == kindUWP {
		if l.history == nil {
			l.history = make(map[string]int64)
		}
		l.history[item.Path] = time.Now().UnixNano()
		_ = config.Save(l.historyPath, l.history)
	}
	l.window.Hide()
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
		return mygoui.Image(c, mygoui.ImageOptions{Source: bitmap, Label: item.Name, Width: 18, Height: 18, Radius: 5})
	}
	return ui.Icon(c, iconFor(item.Kind)()).Size(16, 16).TextColor(theme.Colors(c).MutedForeground)
}

func iconFor(kind string) func() *ui.SVG {
	switch kind {
	case kindURL:
		return lucide.Globe
	case kindPath:
		return lucide.Folder
	}
	return lucide.AppWindow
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
	root := ui.Column(c).Fill().Padding(launcherPadding).Gap(launcherGap)
	root.Children(func() {
		field := ui.Row(c).FillWidth().Height(launcherInput).Gap(theme.Space(3)).Padding(0, theme.Space(3)).
			AlignItems(ui.Center).Radius(theme.RadiusScale().LG).Background(theme.Colors(c).Card).
			Border(theme.Hairline, theme.Colors(c).Border)
		field.Children(func() {
			ui.Icon(c, lucide.Search()).Size(theme.Scale(c, theme.IconMD), theme.Scale(c, theme.IconMD)).Shrink(0).TextColor(theme.Colors(c).MutedForeground)
			input := form.Input(c, &l.query, form.InputOptions{
				AriaLabel: "搜索应用", Placeholder: "搜索应用，或输入网址、本地路径", FullWidth: true,
			}).FillWidth().MinWidth(0).Bind(&l.input)
			if l.focus {
				l.focus = false
				l.input.Focus(c)
			}
			input.OnSubmit(func() {
				if !input.Composing() {
					l.activate(l.highlightedIndex())
				}
			})
			l.input.OnShortcut(c, 0, ui.KeyDown, func() {
				if !input.Composing() {
					l.move(1)
				}
			})
			l.input.OnShortcut(c, 0, ui.KeyUp, func() {
				if !input.Composing() {
					l.move(-1)
				}
			})
			l.input.OnShortcut(c, ui.Ctrl, ui.KeyD, func() {
				if !input.Composing() {
					l.toggleDetails()
				}
			})
			l.input.OnShortcut(c, 0, ui.KeyEscape, func() {
				if input.Composing() {
					return
				}
				if l.query != "" {
					l.clear()
					return
				}
				l.dismiss()
			})
			if l.query != "" {
				design.IconButton(c, lucide.X(), "清除搜索", l.clear)
			}
		})
		if l.query != l.lastQuery {
			l.lastQuery = l.query
			l.problem = ""
			l.filter()
			l.fit()
		}
		if l.problem != "" {
			mygoui.Alert(c, mygoui.AlertOptions{Title: "无法打开", Description: l.problem, Status: mygoui.ColorDanger, ShowIcon: true})
		}
		if len(l.results) == 0 {
			l.emptyState(c)
		} else {
			listHeight := l.height
			if listHeight <= 0 {
				listHeight = l.preferredHeight()
			}
			listHeight = max(launcherEmpty, listHeight-launcherPadding*2-launcherInput-launcherFooter-launcherGap*2)
			l.list.SelectedKey = l.results[min(l.selected, len(l.results)-1)].Path
			l.list.Highlight = min(l.selected, len(l.results)-1)
			list.ListBox(c, list.ListBoxOptions{
				Label: "搜索结果", Items: l.listItems(c), Selection: list.SelectionSingle,
				State: &l.list, Height: float32(listHeight), NoFocusOnClick: true,
				KeyboardHighlight: true, Editor: &l.input,
				OnSelectionChange: func(keys []string) {
					if len(keys) == 0 {
						return
					}
					for i, item := range l.results {
						if item.Path == keys[0] {
							l.selected = i
							l.list.Highlight = i
							return
						}
					}
				},
			}).FillWidth().Grow(1).MinHeight(0)
		}
		ui.Row(c).FillWidth().Height(launcherFooter).Gap(design.SpaceL).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Gap(design.SpaceS).AlignItems(ui.Center).Children(func() {
				mygoui.Typography(c, "WinBox", mygoui.TypographyOptions{Type: theme.TypeBodySM, Muted: true})
				design.IconButton(c, lucide.Settings(), "打开 WinBox 设置", l.openSettings)
			})
			ui.Spacer(c)
			design.Hint(c, "↑↓", "选择")
			design.Hint(c, "Enter", "打开")
			if l.query != "" {
				design.Hint(c, "Esc", "清空")
			} else {
				design.Hint(c, "Esc", "关闭")
			}
			detailState := "开"
			if l.preferences.HideResultDetails {
				detailState = "关"
			}
			design.Hint(c, "Ctrl+D", "详情 "+detailState)
		})
	})
}

func (l *launcher) listItems(c *ui.Context) []list.ListBoxItem {
	items := make([]list.ListBoxItem, 0, len(l.results))
	for _, entry := range l.results {
		item := entry
		detail := ""
		if !l.preferences.HideResultDetails {
			detail = item.Path
			if item.Kind == kindUWP {
				detail = item.DetailPath
			}
		}
		items = append(items, list.ListBoxItem{
			Key: item.Path, Label: item.Name, Description: detail,
			Options: list.ListBoxItemOptions{Height: launcherRow},
			Start:   func() { l.itemIcon(c, item) },
			End: func() {
				ui.Row(c).Gap(theme.Space(1)).AlignItems(ui.Center).Children(func() {
					sourceTag := design.Tag(c, sourceLabel(item.Source), design.TagSource)
					overlay.Tooltip(c, sourceTag, overlay.TooltipOptions{Text: sourceDescription(item.Source)})
					kindTag := design.Tag(c, kindLabel(item.Kind), design.TagKind)
					overlay.Tooltip(c, kindTag, overlay.TooltipOptions{Text: kindDescription(item.Kind)})
					if detail != "" {
						location := design.Tag(c, "位置", design.TagKind)
						overlay.Tooltip(c, location, overlay.TooltipOptions{Text: resultDetailTooltip(item, detail)})
					}
				})
			},
		})
	}
	return items
}

func (l *launcher) emptyState(c *ui.Context) {
	if !l.preferences.SearchEnabled() {
		design.StateBlock(c, lucide.SearchX, "所有搜索源已关闭", "在设置里重新打开开始菜单、打包应用、网址或路径")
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
	key := l.list.MoveHighlight(delta)
	for i, item := range l.results {
		if item.Path == key {
			l.selected, l.list.SelectedKey = i, key
			return
		}
	}
}

func (l *launcher) highlightedIndex() int {
	if key := l.list.HighlightKey(); key != "" {
		for i, item := range l.results {
			if item.Path == key {
				return i
			}
		}
	}
	return l.selected
}
