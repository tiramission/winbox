package main

import (
	"fmt"
	"os"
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
	loaded          bool
	entries         []winapi.TrayIconEntry
	cleaning        bool
	note            string
	query           string
	confirmFiltered bool
	pendingFiltered []winapi.TrayIconEntry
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
		ID: "tray-list", Title: "托盘图标记录", Description: "按文件名或路径查找托盘记录，打开程序所在位置或清理记录。",
		Keywords: []string{"托盘", "菜单", "图标", "路径", "所在位置", "无效", "失效", "清理", "注册表", "notifyicon"},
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
	query := strings.ToLower(filepath.FromSlash(strings.TrimSpace(a.trayState.query)))
	visible := entries
	if query != "" {
		visible = nil
		for _, entry := range entries {
			if strings.Contains(strings.ToLower(filepath.FromSlash(entry.Path)), query) ||
				strings.Contains(strings.ToLower(trayEntryName(entry)), query) {
				visible = append(visible, entry)
			}
		}
	}
	settingsRecords(c, categoryTray, func() {
		ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(design.SpaceS).Children(func() {
			components.TextBox(c, &a.trayState.query, components.TextBoxOptions{LeadingIcon: lucide.Search()}).
				Label("搜索托盘记录").Placeholder("搜索文件名或路径").Grow(1).MinWidth(0)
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
		summary := fmt.Sprintf("%d 条记录 · %d 条无效", len(entries), stale)
		if query != "" {
			summary = fmt.Sprintf("%d 条匹配 · 共 %s", len(visible), summary)
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceS).Children(func() {
			components.Text(c, summary).FontSize(design.FontHint).TextColor(c.Theme().TextMuted).Grow(1).MinWidth(0).Wrap()
			components.Button(c, "清理已过滤项", components.ButtonSecondary).Shrink(0).
				Disabled(query == "" || len(visible) == 0 || a.trayState.cleaning).
				OnClick(func() {
					a.trayState.pendingFiltered = append([]winapi.TrayIconEntry(nil), visible...)
					a.trayState.confirmFiltered = true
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
		if len(visible) == 0 {
			design.StateBlock(c, lucide.SearchX, "没有匹配的托盘记录", "试试其他文件名或路径")
			return
		}
		settingsRowsCard(c).Children(func() {
			for i, entry := range visible {
				if i > 0 {
					settingsRowDivider(c)
				}
				ui.Box(c).Key(entry.Key).FillWidth().MinWidth(0).Children(func() { a.trayEntryRow(c, entry) })
			}
		})
	})
	pending := a.trayState.pendingFiltered
	result := components.AlertDialog(c, &a.trayState.confirmFiltered, components.AlertDialogOptions{
		Title:        "清理已过滤项？",
		Message:      fmt.Sprintf("将删除当前筛选命中的 %d 条托盘图标记录，其中 %d 条有效。相关托盘显示偏好可能丢失，应用不会被卸载。", len(pending), len(pending)-a.staleTrayCount(pending)),
		ConfirmLabel: "确认清理", CancelLabel: "取消",
	})
	if result != components.DialogNone {
		a.trayState.pendingFiltered = nil
		if result == components.DialogConfirmed {
			a.removeTrayEntries(pending, "筛选记录")
		}
	}
}

func (a *application) trayEntryRow(c *ui.Context, entry winapi.TrayIconEntry) {
	name, detail := trayEntryName(entry), entry.Path
	if detail == "" {
		detail = "未记录程序路径"
	}
	status := "程序路径不可用，可清理此记录"
	if entry.Exists {
		status = "程序路径可用"
	} else if entry.Path == "" {
		status = "缺少程序路径，可清理此记录"
	}
	preference := "未记录"
	if entry.PromotedKnown {
		preference = "收纳区"
		if entry.Promoted {
			preference = "任务栏通知区域"
		}
	}
	hint := fmt.Sprintf("程序路径：%s\n记录状态：%s\n显示偏好：%s\n注册表路径：%s", detail, status, preference, entry.RegistryPath())
	action := func() {
		components.IconButton(c, lucide.FolderOpen(), "打开所在位置", components.IconButtonPlain).Shrink(0).
			Disabled(!entry.Exists).OnClick(func() { a.openTrayEntryLocation(entry.Path) })
	}
	if entry.Exists {
		settingsRecordRow(c, name, detail, "有效", hint, a.trayEntryIcon(entry.Path), lucide.AppWindow, c.Theme().Success, false, true, action)
		return
	}
	settingsRecordRow(c, name, detail, "无效", hint, nil, lucide.CircleSlash, c.Theme().TextMuted, true, true, action)
}

func (a *application) openTrayEntryLocation(path string) {
	window := a.settings
	go func() {
		var message string
		if _, err := os.Stat(path); err != nil {
			message = "程序路径已不可用，请刷新托盘记录"
		} else if err := winapi.SelectInExplorer(path); err != nil {
			message = "无法打开程序所在位置：" + err.Error()
		} else {
			return
		}
		window.Update(func() {
			if a.settings == window {
				a.toastMessage, a.toastKind = message, "danger"
			}
		})
	}()
}

func trayEntryName(entry winapi.TrayIconEntry) string {
	if entry.Path == "" {
		return "未知来源"
	}
	return strings.TrimSuffix(filepath.Base(entry.Path), filepath.Ext(entry.Path))
}

func (a *application) cleanTrayEntries() {
	var stale []winapi.TrayIconEntry
	for _, entry := range a.trayEntries() {
		if !entry.Exists {
			stale = append(stale, entry)
		}
	}
	a.removeTrayEntries(stale, "无效记录")
}

func (a *application) removeTrayEntries(entries []winapi.TrayIconEntry, scope string) {
	if a.trayState.cleaning || len(entries) == 0 {
		return
	}
	a.trayState.cleaning = true
	a.trayState.note = ""
	if a.settings != nil {
		a.settings.Invalidate()
	}
	go func() {
		removed, failed := 0, 0
		for _, entry := range entries {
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
				a.trayState.note = fmt.Sprintf("已清理 %d 条%s", removed, scope)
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
