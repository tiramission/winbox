package main

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"

	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/winapi"
	"golang.org/x/sys/windows"
)

type launcher struct {
	window                    *mygo.Window
	width                     int
	input                     ui.Handle
	focus                     bool
	previous                  uintptr
	query, lastQuery, problem string
	entries, results          []target
	selected                  int
	list                      components.ListState
	historyPath               string
	history                   map[string]int64
	loading                   bool
	icons                     map[string]*ui.Bitmap
}

func (l *launcher) refresh() {
	if l.loading {
		return
	}
	l.loading = true
	loadHistory := l.history == nil
	go func() {
		entries := prepareEntries(mergeStartApps(installedApps()))
		history := make(map[string]int64)
		if loadHistory {
			if data, err := os.ReadFile(l.historyPath); err == nil {
				_ = json.Unmarshal(data, &history)
			}
		}
		mygo.RunOnMain(func() {
			l.loading = false
			l.entries = entries
			if l.history == nil {
				if history == nil {
					history = make(map[string]int64)
				}
				l.history = history
			}
			l.filter()
			if l.window != nil {
				l.window.Invalidate()
			}
		})
	}()
}

func (l *launcher) preferredWidth() int {
	display := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	if display.WorkArea.Width > 0 {
		return max(560, min(720, display.WorkArea.Width-120))
	}
	return 660
}

func (l *launcher) createWindow() {
	l.width = l.preferredWidth()
	const height = 420
	l.window = mygo.NewWindow(mygo.WindowOptions{
		Title: "WinBox 快速运行", Hidden: true,
		Width: l.width, Height: height,
		MinWidth: l.width, MinHeight: height, MaxWidth: l.width, MaxHeight: height,
		Frameless: true, SkipTaskbar: true, AlwaysOnTop: true, Transparent: true, Vibrancy: mygo.VibrancyGlass,
		Content: ui.View(l.view),
	})
	l.window.OnClosed(func() { l.window = nil })
	winapi.RoundWindow(l.window.NativeHandle())
	design.FadeIn(l.window)
	winapi.TrimCaption(l.window.NativeHandle())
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
	l.filter()
	l.focus = true
	l.place()
	l.window.Show()
	l.window.Focus()
	l.window.Invalidate()
	l.refresh()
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
	l.window.SetBounds(mygo.Rectangle{X: x, Y: y, Width: l.width, Height: 420})
}

func (l *launcher) dismiss() {
	if l.window == nil {
		return
	}
	l.window.Hide()
	winapi.RestoreForeground(l.previous)
	l.previous = 0
}

func (l *launcher) filter() {
	l.results = searchApps(l.entries, l.query, l.history)
	if direct, ok := directTarget(l.query); ok {
		l.results = append([]target{direct}, l.results...)
	}
	if len(l.results) > 8 {
		l.results = l.results[:8]
	}
	l.selected = 0
	l.list.ScrollTo(0, ui.Start)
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
	if item.Kind == kindApp {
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
		return components.Image(c, bitmap).Size(18, 18)
	}
	return components.Icon(c, iconFor(item.Kind)).Size(16, 16).TextColor(c.Theme().TextMuted)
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

func detailFor(item target) string {
	switch item.Kind {
	case kindURL:
		if u, err := url.Parse(item.Path); err == nil {
			return u.Host
		}
		return "网址"
	case kindPath:
		return filepath.Dir(item.Path)
	case kindUWP:
		return "应用"
	}
	folder := filepath.Base(filepath.Dir(item.Path))
	if strings.EqualFold(folder, item.Name) {
		return "应用"
	}
	return "应用 · " + folder
}

func (l *launcher) view(c *ui.Context) {
	design.ApplyVibrant(c)
	t := c.Theme()
	root := ui.Column(c).Fill().Padding(12).Gap(8)
	root.Children(func() {
		input := components.TextBox(c, &l.query, components.TextBoxOptions{LeadingIcon: lucide.Search()}).Label("搜索应用").Placeholder("搜索应用，或输入网址、本地路径").FillWidth().Bind(&l.input)
		if l.focus {
			l.focus = false
			l.input.Focus(c)
		}
		input.OnSubmit(func() { l.activate(l.selected) })
		if !input.Composing() {
			l.input.OnShortcut(c, 0, ui.KeyDown, func() { l.move(1) })
			l.input.OnShortcut(c, 0, ui.KeyUp, func() { l.move(-1) })
			c.OnShortcut(0, ui.KeyEscape, l.dismiss)
		}
		if l.query != l.lastQuery {
			l.lastQuery = l.query
			l.problem = ""
			l.filter()
		}
		if l.problem != "" {
			components.Text(c, l.problem).FontSize(12).TextColor(t.Danger).Wrap()
		}
		if len(l.results) == 0 {
			l.emptyState(c)
		} else {
			components.List(c, &l.list, len(l.results), func(i int) {
				item := l.results[i]
				row := ui.Row(c).FillWidth().Gap(design.SpaceM).Padding(design.SpaceS + 2).Radius(design.RadiusControl)
				if i != l.selected && row.Hovered() {
					row.Background(t.Text.Alpha(0.05))
				}
				row.Children(func() {
					tile := ui.Box(c).Size(28, 28).Radius(design.RadiusControl).Center().Background(t.Text.Alpha(0.06))
					tile.Children(func() {
						l.itemIcon(c, item)
					})
					ui.Column(c).Gap(1).MinWidth(0).Children(func() {
						components.Text(c, item.Name).FontSize(design.FontBody).SingleLine().Ellipsis("…")
						components.Text(c, detailFor(item)).FontSize(design.FontHint).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
					})
					ui.Spacer(c)
					if i == l.selected {
						design.Keycap(c, "↵")
					}
				})
			}).Fill()
		}
		ui.Row(c).Gap(design.SpaceL).Padding(design.SpaceXS, 2, design.SpaceXS, 2).Children(func() {
			l.hint(c, "↑↓", "选择")
			l.hint(c, "Enter", "打开")
			l.hint(c, "Esc", "关闭")
		})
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
	message, hint := "输入应用名称开始搜索", "也可以粘贴网址或本地路径"
	switch {
	case l.loading && l.query != "":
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
