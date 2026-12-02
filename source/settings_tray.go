package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"

	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/winapi"
)

// trayEntryState caches the NotifyIconSettings records shown on the tray
// page. The registry is read on demand — opening the page, the refresh
// button and each cleanup — never while drawing.
type trayEntryState struct {
	loaded   bool
	entries  []winapi.TrayIconEntry
	cleaning bool
	note     string
}

func (a *application) trayEntries() []winapi.TrayIconEntry {
	if !a.trayState.loaded {
		a.refreshTrayEntries()
	}
	return a.trayState.entries
}

func (a *application) refreshTrayEntries() {
	entries, _ := winapi.TrayIconEntries()
	a.trayState.loaded = true
	a.trayState.entries = entries
}

func (a *application) staleTrayCount(entries []winapi.TrayIconEntry) int {
	stale := 0
	for _, entry := range entries {
		if !entry.Exists {
			stale++
		}
	}
	return stale
}

// traySettingsGroups is the "托盘菜单" page: every record Windows keeps for
// tray icons, stale ones gray, with a one-click cleanup.
func (a *application) traySettingsGroups(c *ui.Context) []components.SettingsGroup {
	return []components.SettingsGroup{
		{ID: "tray-entries", Title: "托盘图标记录", Items: []components.SettingsItem{
			{ID: "tray-list", Title: "托盘图标记录", Description: "Windows 保留的托盘图标设置（注册表 HKCU\\Control Panel\\NotifyIconSettings），程序已卸载或移动的记录标记为无效", Keywords: []string{"托盘", "菜单", "图标", "无效", "失效", "清理", "注册表", "notifyicon"},
				Content: func(c *ui.Context) { a.trayEntriesView(c) }},
		}},
	}
}

// trayEntryIcon returns a cached bitmap of the recorded executable's icon.
func (a *application) trayEntryIcon(path string) *ui.Bitmap {
	if a.trayIcons == nil {
		a.trayIcons = map[string]*ui.Bitmap{}
	}
	if bitmap, ok := a.trayIcons[path]; ok {
		return bitmap
	}
	var bitmap *ui.Bitmap
	if pixels := winapi.ShellIcon(path); pixels != nil {
		bitmap = ui.NewBitmap(pixels)
	}
	a.trayIcons[path] = bitmap
	return bitmap
}

func (a *application) trayEntriesView(c *ui.Context) {
	t := c.Theme()
	entries := a.trayEntries()
	stale := a.staleTrayCount(entries)

	ui.Column(c).FillWidth().Gap(design.SpaceS).Children(func() {
		summary := ui.Row(c).FillWidth().Shrink(0).AlignItems(ui.Center).Gap(design.SpaceS).Children(func() {
			components.Text(c, fmt.Sprintf("共 %d 条记录，%d 条无效", len(entries), stale)).FontSize(design.FontHint).TextColor(t.TextMuted)
			if a.trayState.cleaning {
				components.Text(c, "正在清理…").FontSize(design.FontHint).TextColor(t.Accent)
			} else if a.trayState.note != "" {
				components.Text(c, a.trayState.note).FontSize(design.FontHint).TextColor(t.TextMuted)
			}
		})

		if len(entries) == 0 {
			components.Text(c, "没有托盘图标记录").FontSize(design.FontHint).TextColor(t.TextMuted)
		}
		list := ui.Column(c).FillWidth().Gap(1).Shrink(1).MinHeight(0)
		list.Children(func() {
			for _, entry := range entries {
				a.trayEntryRow(c, entry)
			}
		})

		buttons := ui.Row(c).FillWidth().Shrink(0).Gap(design.SpaceS).AlignItems(ui.Center)
		buttons.Children(func() {
			components.Button(c, "刷新", components.ButtonGhost).Label("重新读取托盘图标记录").OnClick(func() {
				a.refreshTrayEntries()
				a.trayState.note = ""
				if a.settings != nil {
					a.settings.Invalidate()
				}
			})
			if stale > 0 && !a.trayState.cleaning {
				components.Button(c, fmt.Sprintf("一键清理无效记录（%d）", stale), components.ButtonPrimary).Label("删除全部无效托盘记录").OnClick(a.cleanTrayEntries)
			} else {
				label := "正在清理…"
				if stale == 0 {
					label = "没有需要清理的无效记录"
				}
				components.Button(c, "一键清理无效记录", components.ButtonSecondary).Label(label).Disabled(true).Opacity(0.45)
			}
		})
		_ = summary
	})
}

// trayEntryRow draws one record. Valid rows show the executable's real icon;
// stale rows gray out and carry a slash icon.
func (a *application) trayEntryRow(c *ui.Context, entry winapi.TrayIconEntry) {
	t := c.Theme()
	name, state := trayEntryName(entry), "无效"
	textColor := t.TextMuted
	if entry.Exists {
		state = "有效"
		textColor = t.Text
	}

	row := ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(design.SpaceS)
	row.Padding(design.SpaceXS, 0)
	row.Children(func() {
		if entry.Exists {
			if icon := a.trayEntryIcon(entry.Path); icon != nil {
				components.Image(c, icon).Size(18, 18).Shrink(0)
			} else {
				components.Icon(c, lucide.AppWindow).Size(16, 16).Shrink(0).TextColor(t.TextMuted)
			}
		} else {
			components.Icon(c, lucide.CircleSlash).Size(16, 16).Shrink(0).TextColor(t.TextMuted)
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			components.Text(c, name).FontSize(design.FontHint).SingleLine().Ellipsis("…").TextColor(textColor)
			if entry.Path != "" {
				components.Text(c, entry.Path).FontSize(design.FontKeycap).SingleLine().Ellipsis("…").TextColor(t.TextMuted)
			} else {
				components.Text(c, "未记录程序路径").FontSize(design.FontKeycap).TextColor(t.TextMuted)
			}
		})
		components.Text(c, state).FontSize(design.FontKeycap).TextColor(textColor).Shrink(0)
	})
}

func trayEntryName(entry winapi.TrayIconEntry) string {
	if entry.Path == "" {
		return "未知来源"
	}
	return strings.TrimSuffix(filepath.Base(entry.Path), filepath.Ext(entry.Path))
}

// cleanTrayEntries deletes every record whose executable is gone. Each delete
// is independent: one failure keeps the rest going, and the summary reports
// what happened. The list refreshes afterwards.
func (a *application) cleanTrayEntries() {
	if a.trayState.cleaning {
		return
	}
	a.trayState.cleaning = true
	a.trayState.note = ""
	if a.settings != nil {
		a.settings.Invalidate()
	}
	go func() {
		removed, failed := 0, 0
		for _, entry := range a.trayEntries() {
			if entry.Exists {
				continue
			}
			if err := winapi.DeleteTrayIconEntry(entry.Key); err != nil {
				failed++
			} else {
				removed++
			}
		}
		mygo.RunOnMain(func() {
			a.trayState.cleaning = false
			a.refreshTrayEntries()
			switch {
			case failed > 0:
				a.trayState.note = fmt.Sprintf("已删除 %d 条，%d 条删除失败，可重试", removed, failed)
			case removed > 0:
				a.trayState.note = fmt.Sprintf("已清理 %d 条无效记录", removed)
			default:
				a.trayState.note = "没有需要清理的记录"
			}
			a.toastMessage, a.toastKind = a.trayState.note, "success"
			if a.settings != nil {
				a.settings.Invalidate()
			}
		})
	}()
}
