package main

import (
	"fmt"
	"image"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/icons"
	"github.com/tiramission/winbox/source/internal/winapi"
)

// Settings category IDs stay stable so the selected page survives rebuilds.
const (
	categoryGeneral     = "general"
	categoryLauncher    = "launcher"
	categoryFiles       = "files"
	categoryCapture     = "capture"
	categoryHotkeys     = "hotkeys"
	categoryTray        = "tray"
	categoryApps        = "apps"
	categoryContextMenu = "contextmenu"
	categoryAbout       = "about"
)

func (a *application) showSettings() {
	if a.settings == nil {
		a.settings = design.NewWindow(mygo.WindowOptions{
			Title: "WinBox", Width: 780, Height: 660, MinWidth: 680, MinHeight: 540,
			Frameless: true, Transparent: true, Vibrancy: mygo.VibrancySidebar,
			Content: design.View(a.settingsView),
		})
		winapi.RoundWindow(a.settings.NativeHandle())
		winapi.TrimCaption(a.settings.NativeHandle())
		design.FadeIn(a.settings)
		a.settings.OnClosed(func() {
			a.trayState.confirmFiltered.Set(false)
			a.trayState.pendingFiltered = nil
			a.settings = nil
			a.recording = 0
			a.recordingHotkey = ""
			a.editingHotkey = nil
			a.editingNewHotkey = false
		})
		a.settings.OnBlur(func() { a.recording = 0; a.recordingHotkey = ""; a.refreshSettingsView() })
	}
	a.settings.Show()
	a.settings.Focus()
	a.loadSettingsRecords(a.settingsState.Category)
	a.refreshFileSearchIfOpen()
}

// refreshFileSearchIfOpen updates the cached Everything state when the page
// that shows it becomes visible. Drawing never starts that work itself.
func (a *application) refreshFileSearchIfOpen() {
	if a.settingsState.Category == categoryFiles {
		a.refreshFileSearchStatus()
	}
}

func (a *application) refreshSettingsView() {
	a.settingsRevision.Update(func(n uint64) uint64 { return n + 1 })
}

func (a *application) flushSettingsToast(c *ui.Context) {
	if a.toastMessage != "" {
		c.AddToast(ui.Toast{Title: a.toastMessage, Type: a.toastKind})
		a.toastMessage, a.toastKind = "", ""
	}
}

func (a *application) settingsView() {
	c := ui.Current()

	root := ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), design.WindowBackground())
	root.OnKey(func(ev ui.KeyEvent) bool {
		if a.recording == 0 && a.recordingHotkey == "" {
			return false
		}
		if ev.Repeat {
			return true
		}
		if ev.Key == ui.KeyEscape {
			a.recording = 0
			a.recordingHotkey = ""
			if a.editingHotkey != nil && config.IsNativeCommandHotkey(a.editingHotkey.ID) {
				a.editingHotkey = nil
				a.editingNewHotkey = false
			}
			a.refreshSettingsView()
			return true
		}
		key := shortcutText(ev.Key, ev.Mods)
		if key != "" {
			a.acceptRecordedShortcut(key)
		}
		return true
	})
	root.Children(func() {
		design.Ambient()
		a.settingsSidebar()
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
			ui.DynamicOn(func() string {
				a.settingsRevision.Get()
				return a.settingsState.Query.Get() + "|" + a.settingsState.Category
			}, func(_ string) { a.settingsContent() })
		})
	})
	design.Toasts()
	ui.Watch(a.settingsRevision.Get, func(_, _ uint64) { a.flushSettingsToast(c) })
}

// settingsSidebarWidth is the navigation column: room for a category name and
// its icon, while the page beside it keeps the larger share of the window.
const settingsSidebarWidth = 216

var settingsSections = []struct {
	Title string
	IDs   []string
}{
	{"启动与截图", []string{categoryLauncher, categoryCapture}},
	{"系统内容", []string{categoryFiles, categoryTray, categoryApps, categoryContextMenu}},
	{"应用配置", []string{categoryGeneral, categoryHotkeys}},
	{"关于", []string{categoryAbout}},
}

// settingsSidebar is the navigation column. The application mark lives here
// rather than in a bar across the window, so the page beside it can start at
// the top edge and the two columns stay distinct surfaces.
func (a *application) settingsSidebar() {
	side := ui.Column().Style(s.Width(settingsSidebarWidth), s.Height(s.Fill), s.NoShrink(true),
		s.Radius(0, design.RadiusWindow, design.RadiusWindow, 0))
	side.Material(design.PaneGlass())
	side.Children(func() {
		bar := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(design.SpaceS))
		bar.Style(s.Padding(design.SpaceXL, design.SpaceL, design.SpaceM, design.SpaceL))
		bar.Children(func() {
			design.AppMark(20)
			ui.Text("WinBox").Style(s.FontSize(design.FontBody), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
		})
		bar.DragWindow()
		ui.Column().Style(s.Width(s.Fill), s.Padding(0, design.SpaceM, design.SpaceS, design.SpaceM)).Children(func() {
			search := design.Input(ui.TextInput(&a.settingsState.Query).Search().Placeholder("搜索设置"))
			search.Element.Label("搜索设置").Style(s.Width(s.Fill), s.MinWidth(0))
		})
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Padding(0, design.SpaceS, design.SpaceM, design.SpaceS), s.Gap(2)).Children(func() {
			// A search spans every category, so none of them is the open page.
			type navigationState struct {
				category  string
				searching bool
			}
			ui.DynamicOn(func() navigationState {
				a.settingsRevision.Get()
				return navigationState{a.settingsState.Category, strings.TrimSpace(a.settingsState.Query.Get()) != ""}
			}, func(nav navigationState) {
				selected := ""
				if !nav.searching {
					selected = a.settingsCategory(a.settingsCategories())
				}
				categories := map[string]settingsCategory{}
				for _, category := range a.settingsCategories() {
					categories[category.ID] = category
				}
				for _, section := range settingsSections {
					if !nav.searching {
						ui.Text(section.Title).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted)).
							Style(s.Padding(design.SpaceM, design.SpaceS, design.SpaceXS, design.SpaceS))
					}
					for _, id := range section.IDs {
						category, ok := categories[id]
						if !ok {
							continue
						}
						item := design.SidebarItem(category.Title, category.Icon, category.ID == selected).Key(category.ID)
						item.OnClick(func() { a.openCategory(category.ID) })
					}
				}
			})
		})
	})
}

// settingsCategory returns the selected category ID, falling back to the first
// one when the saved state names a page this build does not have.
func (a *application) settingsCategory(categories []settingsCategory) string {
	for _, category := range categories {
		if category.ID == a.settingsState.Category {
			return category.ID
		}
	}
	if len(categories) > 0 {
		return categories[0].ID
	}
	return ""
}

// settingsContent is the page beside the navigation: a floating glass title bar
// over the content, a scroll edge under it, and the rows of the selected
// category or the matches of the search scrolling beneath.
func (a *application) settingsContent() {
	categories := a.settingsCategories()
	query := strings.TrimSpace(a.settingsState.Query.Peek())
	selected := a.settingsCategory(categories)
	title := "搜索结果"
	icon := icons.Search()
	if query == "" {
		for _, category := range categories {
			if category.ID == selected {
				title = category.Title
				icon = category.Icon
			}
		}
	}
	ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
		switch {
		case query == "" && selected == categoryTray:
			a.trayEntriesView()
		case query == "" && selected == categoryApps:
			a.appListView()
		case query == "" && selected == categoryContextMenu:
			a.contextMenuView()
		default:
			ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0)).Children(func() {
				ui.Column().Key(query+"|"+selected).Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(80, design.SpaceXL, design.SpaceXL, design.SpaceXL), s.Gap(design.SpaceXL)).Children(func() {
					if query != "" {
						ui.DynamicOn(a.settingsRevision.Get, func(_ uint64) { a.settingsResults(a.settingsCategories(), query) })
						return
					}
					for categoryIndex, category := range categories {
						if category.ID == selected {
							ui.DynamicOn(a.settingsRevision.Get, func(_ uint64) { a.settingsGroups(a.settingsCategories()[categoryIndex].Groups) })
						}
					}
				})
			})
		}
		// Content scrolls under the glass title bar, softening into the backdrop
		// as it reaches the edge.
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(76)).Material(glass.ScrollEdge{})
		header := ui.Row().Style(s.Position(s.Absolute), s.Top(12), s.Left(16), s.Right(16), s.Height(48),
			s.Align(s.Center), s.Gap(design.SpaceS), s.Padding(0, design.SpaceM), s.Radius(design.RadiusFloating))
		header.Material(glass.Glass{Clarity: 0.3})
		header.Children(func() {
			tile := ui.Box().Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(design.RadiusControl), s.Align(s.Center), s.Justify(s.Center))
			tile.Material(glass.Glass{Tint: s.Palette.Accent.Alpha(0.34)})
			tile.Children(func() {
				ui.Icon(icon).Style(s.Width(17), s.Height(17), s.TextColor(s.Palette.Accent))
			})
			ui.Text(title).Style(s.FontSize(design.FontTitle), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
			ui.Spacer()
			design.IconButton(icons.X(), "关闭设置", design.IconButtonCompact).OnClick(func() { a.settings.Close() })
		})
		header.DragWindow()
	})
}

// settingsResults lists the matches of a search under the category each one
// belongs to, so a hit away from the open page still says where it lives.
func (a *application) settingsResults(categories []settingsCategory, query string) {
	results := searchSettings(categories, query)
	if len(results) == 0 {
		design.StateBlock(icons.SearchX, "没有匹配的设置", "换个关键词试试")
		return
	}
	for i := 0; i < len(results); {
		category := categories[results[i].Category]
		end := i
		for end < len(results) && results[end].Category == results[i].Category {
			end++
		}
		a.settingsSection(category.Title, func() {
			for j := i; j < end; {
				group := category.Groups[results[j].Group]
				groupEnd := j
				for groupEnd < end && results[groupEnd].Group == results[j].Group {
					groupEnd++
				}
				items := make([]settingsItem, 0, groupEnd-j)
				for k := j; k < groupEnd; k++ {
					items = append(items, group.Items[results[k].Item])
				}
				a.settingsCard(group.Title, items)
				j = groupEnd
			}
		})
		i = end
	}
}

// settingsGroups renders one category: a heading per group and its rows.
func (a *application) settingsGroups(groups []settingsGroup) {
	for _, group := range groups {
		a.settingsCard(group.Title, group.Items)
	}
}

// settingsSection labels a run of cards, used to tell the categories of a
// search result apart.
func (a *application) settingsSection(title string, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(design.SpaceM)).Children(func() {
		ui.Text(title).Style(s.FontSize(design.FontBody), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
		body()
	})
}

// settingsCard groups related rows on one surface: an optional heading, then
// the rows with a hairline between each pair.
func (a *application) settingsCard(title string, items []settingsItem) {
	if len(items) == 0 {
		return
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(design.SpaceS)).Children(func() {
		if title != "" {
			ui.Text(title).Style(s.FontSize(design.FontHint), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.Padding(0, 2, 0, 2))
		}
		settingsRowsCard().Children(func() {
			for i, item := range items {
				if i > 0 {
					settingsRowDivider()
				}
				a.settingsItem(item)
			}
		})
	})
}

func settingsRowsCard() ui.Element {
	rows := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Radius(design.RadiusCard), s.Padding(0, design.SpaceL))
	rows.Material(design.CardGlass())
	rows.Style(s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: s.Palette.Text.Alpha(0.05)}))
	return rows
}

func settingsRowDivider() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(s.Palette.Border.Alpha(0.7)))
}

func settingsRecords(category string, toolbar, rows func()) {
	ui.Column().Key(category).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(design.SpaceS), s.Padding(78, design.SpaceXL, design.SpaceM)).Children(toolbar)
		ui.ScrollView().Style(s.Grow(1), s.Shrink(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(0, design.SpaceXL, design.SpaceXL)).Children(rows)
		})
	})
}

func settingsRecordRow(name, detail, status, hint string, icon *ui.Bitmap, fallback func() *ui.SVG, statusColor s.Color, muted, selectableDetail bool, action func()) {
	nameColor := s.Palette.Text
	if muted {
		nameColor = s.Palette.TextMuted
	}
	row := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.MinHeight(54), s.Padding(design.SpaceS, 0), s.Align(s.Center), s.Gap(design.SpaceM))
	row.Children(func() {
		tile := ui.Box().Style(s.Width(30), s.Height(30), s.NoShrink(true), s.Radius(design.RadiusControl), s.Align(s.Center), s.Justify(s.Center))
		tile.Material(design.ChipGlass())
		tile.Children(func() {
			if icon != nil {
				ui.Image(icon).Style(s.Width(20), s.Height(20))
			} else {
				ui.Icon(fallback).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
			}
		})
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0), s.Gap(2), s.Overflow(s.Clip)).Children(func() {
			ui.Text(name).Style(s.FontSize(design.FontBody), s.TextColor(nameColor), s.Width(s.Fill), s.MinWidth(0), s.SingleLine(true))
			if detail != "" {
				subtitle := ui.Text(detail).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill), s.MinWidth(0))
				if selectableDetail {
					subtitle.Style(s.NoWrap(false)).Selectable()
				} else {
					subtitle.Style(s.SingleLine(true))
				}
			}
		})
		design.Badge(status, statusColor)
		if action != nil {
			action()
		}
	})
	row.Tooltip(name + "\n" + hint)
}

// settingsItem is one row: what the setting does on the left, its control on
// the right.
func (a *application) settingsItem(item settingsItem) {
	if item.Content != nil {
		item.Content()
		return
	}

	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(design.SpaceL), s.Padding(design.SpaceM, 0)).Children(func() {
		if item.Leading != nil {
			badge := ui.Box().Style(s.Width(30), s.Height(30), s.NoShrink(true), s.Radius(design.RadiusControl), s.Align(s.Center), s.Justify(s.Center))
			badge.Material(glass.Glass{Tint: s.Palette.Accent.Alpha(0.30)})
			badge.Children(func() { item.Leading() })
		}
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(item.Title).Style(s.FontSize(design.FontBody), s.TextColor(s.Palette.Text), s.NoWrap(false))
			if item.DescriptionContent != nil {
				item.DescriptionContent()
			} else if item.Description != "" {
				ui.Text(item.Description).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted), s.NoWrap(false))
			}
		})
		if item.Build != nil {
			item.Build()
		}
	})
}

// openCategory jumps to another page, so a summary row can point at the place
// its control lives.
func (a *application) openCategory(id string) {
	a.settingsState.Category = id
	a.settingsState.Query.Set("")
	a.loadSettingsRecords(id)
	a.refreshSettingsView()
	if id == categoryFiles {
		a.refreshFileSearchStatus()
	}
}

func (a *application) loadSettingsRecords(category string) {
	switch category {
	case categoryApps:
		a.ensureApps()
	case categoryContextMenu:
		a.ensureContextMenu()
	case categoryTray:
		if !a.trayState.loaded {
			a.refreshTrayEntries()
			a.refreshSettingsView()
		}
	}
}

func (a *application) settingSwitch(enabled bool, label string, update func(bool)) {
	design.Switch(enabled, label, func(value bool) { update(value); a.refreshSettingsView() })
}

func settingLeadingIcon(icon func() *ui.SVG) func() {
	return func() {
		ui.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent))
	}
}

func (a *application) accentColorPicker() {
	selected := ui.NewSignal(a.preferences.AccentColor)
	ui.Row().Style(s.Gap(design.SpaceXS), s.NoShrink(true), s.Align(s.Center)).Children(func() {
		for _, choice := range config.AccentColors {
			active := func() bool { return selected.Get() == choice.Value }
			color, _ := s.ParseHex(choice.Value)
			design.ColorSwatch("强调色："+choice.Label, color, active, 28, func() {
				if selected.Peek() == choice.Value {
					return
				}
				next := a.preferences
				next.AccentColor = choice.Value
				if err := config.Save(a.path, next); err != nil {
					a.toastMessage, a.toastKind = "无法保存强调色："+err.Error(), "danger"
					a.refreshSettingsView()
					return
				}
				a.preferences = next
				selected.Set(choice.Value)
				design.SetAccent(choice.Value)
				a.refreshNativeIcons()
			}).Tooltip(choice.Label)
		}
	})
}

func (a *application) limitSelect() {
	design.Select(a.preferences.Search.Limit, config.LimitChoices[:], "结果数量", countLabel, func(limit int) {
		next := a.preferences
		next.Search.Limit = limit
		a.applySearch(next)
	})
}

func (a *application) refreshPeriodSelect() {
	design.Select(config.NormalizeAppRefreshSeconds(a.preferences.AppRefreshSeconds), config.AppRefreshChoices[:], "自动刷新周期",
		func(seconds int) string { return "每 " + config.AppRefreshLabel(seconds) },
		func(seconds int) {
			next := a.preferences
			next.AppRefreshSeconds = seconds
			a.updateAppRefreshSeconds(next)
		})
}

func countLabel(count int) string { return fmt.Sprintf("%d 条", count) }

func (a *application) updateAppRefreshSeconds(next config.Preferences) {
	next.AppRefreshSeconds = config.NormalizeAppRefreshSeconds(next.AppRefreshSeconds)
	if err := config.Save(a.path, next); err != nil {
		a.toastMessage, a.toastKind = "无法保存设置："+err.Error(), "danger"
		return
	}
	a.preferences = next
	a.launcher.preferences = &a.preferences
	a.scheduleAppRefresh()
	a.toastMessage, a.toastKind = "应用列表刷新周期已保存", "success"
	a.refreshSettingsView()
}

func (a *application) applySearch(next config.Preferences) {
	if err := config.Save(a.path, next); err != nil {
		a.toastMessage, a.toastKind = "无法保存设置："+err.Error(), "danger"
		return
	}
	a.preferences = next
	a.launcher.preferences = &a.preferences
	a.launcher.refresh(false)
	a.toastMessage, a.toastKind = "设置已保存", "success"
	a.refreshSettingsView()
}

func (a *application) updateResultDetails(show bool) {
	if show == !a.preferences.HideResultDetails {
		return
	}
	next := a.preferences
	next.HideResultDetails = !show
	if err := config.Save(a.path, next); err != nil {
		a.toastMessage, a.toastKind = "无法保存设置："+err.Error(), "danger"
		return
	}
	a.preferences = next
	a.launcher.preferences = &a.preferences
	a.toastMessage, a.toastKind = "设置已保存", "success"
	a.refreshSettingsView()
	if a.launcher.window != nil {
		a.launcher.refreshView()
	}
}

func (a *application) cacheLabel() string {
	refresh := config.AppRefreshLabel(a.preferences.AppRefreshSeconds)
	at := cacheFetchedAt(a.launcher.cachePath)
	if at.IsZero() || at.Unix() <= 0 {
		return "后台每 " + refresh + " 刷新；尚未生成打包应用缓存"
	}
	return fmt.Sprintf("后台每 %s 刷新；缓存更新于 %s", refresh, at.Format("01-02 15:04"))
}

func (a *application) updateSmartSelection(enabled bool) {
	next := a.preferences
	next.DisableSmartSelection = !enabled
	if err := config.Save(a.path, next); err != nil {
		a.toastMessage, a.toastKind = "无法保存设置："+err.Error(), "danger"
	} else {
		a.preferences = next
		a.screen.disableSmartSelection = !enabled
		if session := a.screen.active; session != nil && !session.pickWindow && !enabled {
			session.windowRect = image.Rectangle{}
			a.screen.invalidateSelection(session)
		}
		a.toastMessage, a.toastKind = "设置已保存", "success"
	}
	a.refreshSettingsView()
}

func (a *application) updateMagnifier(enabled bool) {
	if a.preferences.Magnifier == enabled {
		return
	}
	next := a.preferences
	next.Magnifier = enabled
	if err := config.Save(a.path, next); err != nil {
		a.problems[1] = "无法保存设置：" + err.Error()
		return
	}
	a.preferences = next
	a.screen.magnifier = enabled
	a.problems[1] = ""
	a.toastMessage, a.toastKind = "设置已保存", "success"
	a.refreshSettingsView()
}

func (a *application) updateStartup(enabled bool) {
	if a.preferences.Startup == enabled {
		return
	}
	if err := winapi.SetStartup(enabled); err != nil {
		a.startupProblem = "无法更改开机启动：" + err.Error()
		return
	}
	next := a.preferences
	next.Startup = enabled
	if err := config.Save(a.path, next); err != nil {
		a.startupProblem = "无法保存设置：" + err.Error()
		if rollback := winapi.SetStartup(a.preferences.Startup); rollback != nil {
			a.startupProblem += "。无法恢复开机启动：" + rollback.Error()
		}
		return
	}
	a.preferences = next
	a.startupProblem = ""
	a.toastMessage, a.toastKind = "设置已保存", "success"
	a.syncTray()
	a.refreshSettingsView()
}
