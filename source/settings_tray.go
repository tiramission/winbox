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

func (a *application) traySettingsGroups() []components.SettingsGroup {
	return []components.SettingsGroup{{ID: "tray-entries", Items: []components.SettingsItem{{
		ID: "tray-list", Title: "托盘图标记录", Description: "查看 Windows 保存的托盘图标，清理程序已不存在的记录。",
		Keywords: []string{"托盘", "菜单", "图标", "无效", "失效", "清理", "注册表", "notifyicon"},
		Build: func(c *ui.Context) {
			components.Button(c, "打开", components.ButtonSecondary).Label("打开托盘菜单").OnClick(func() { a.openCategory(categoryTray) })
		},
	}}}}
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
	entries := a.trayEntries()
	stale := a.staleTrayCount(entries)
	settingsRecords(c, categoryTray, func() {
		ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(design.SpaceS).Children(func() {
			summary := fmt.Sprintf("%d 条记录 · %d 条无效", len(entries), stale)
			components.Text(c, summary).FontSize(design.FontBody).TextColor(c.Theme().TextMuted).Grow(1).MinWidth(0).Wrap()
			label := "清理无效记录"
			if a.trayState.cleaning {
				label = "正在清理…"
			}
			components.Button(c, label, components.ButtonSecondary).Shrink(0).
				Disabled(stale == 0 || a.trayState.cleaning).OnClick(a.cleanTrayEntries)
			components.IconButton(c, lucide.RefreshCw(), "刷新托盘记录", components.IconButtonPlain).Shrink(0).
				Disabled(a.trayState.cleaning).OnClick(func() {
				a.refreshTrayEntries()
				a.trayState.note = ""
			})
		})
		if note := a.trayState.note; note != "" {
			components.Text(c, note).FontSize(design.FontHint).TextColor(c.Theme().TextMuted).Wrap()
		}
	}, func() {
		if len(entries) == 0 {
			design.StateBlock(c, lucide.AppWindow, "没有托盘图标记录", "")
			return
		}
		settingsRowsCard(c).Children(func() {
			for i, entry := range entries {
				if i > 0 {
					settingsRowDivider(c)
				}
				ui.Box(c).Key(entry.Key).FillWidth().MinWidth(0).Children(func() { a.trayEntryRow(c, entry) })
			}
		})
	})
}

func (a *application) trayEntryRow(c *ui.Context, entry winapi.TrayIconEntry) {
	name, detail := trayEntryName(entry), entry.Path
	if detail == "" {
		detail = "未记录程序路径"
	}
	if entry.Exists {
		settingsRecordRow(c, name, detail, "有效", a.trayEntryIcon(entry.Path), lucide.AppWindow, c.Theme().Success, false)
		return
	}
	settingsRecordRow(c, name, detail, "无效", nil, lucide.CircleSlash, c.Theme().TextMuted, true)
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
	entries := a.trayEntries()
	go func() {
		removed, failed := 0, 0
		for _, entry := range entries {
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
