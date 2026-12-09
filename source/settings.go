package main

import (
	"fmt"
	"image"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/icons"

	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/winapi"
)

// Settings category IDs stay stable so the selected page survives rebuilds.
const (
	categoryGeneral  = "general"
	categoryLauncher = "launcher"
	categoryFiles    = "files"
	categoryCapture  = "capture"
	categoryHotkeys  = "hotkeys"
	categoryTray     = "tray"
	categoryApps     = "apps"
	categoryAbout    = "about"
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
		a.settingsSidebar()
		// One hairline runs the height of the window between navigation and
		// page. A bar laid across both columns is what made the old header
		// look detached from the sidebar under it.
		ui.Box().Style(s.Width(1), s.Height(s.Fill), s.NoShrink(true), s.Background(s.Palette.Border))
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
	{"系统内容", []string{categoryFiles, categoryTray, categoryApps}},
	{"应用配置", []string{categoryGeneral, categoryHotkeys}},
	{"关于", []string{categoryAbout}},
}

// settingsSidebar is the navigation column. The application mark lives here
// rather than in a bar across the window, so the page beside it can start at
// the top edge and the two columns stay distinct surfaces.
func (a *application) settingsSidebar() {
	side := ui.Column().Style(s.Width(settingsSidebarWidth), s.Height(s.Fill), s.NoShrink(true), s.Background(s.Palette.Text.Alpha(0.035)))
	side.Children(func() {
		bar := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(design.SpaceS))
		bar.Style(s.Padding(design.SpaceXL, design.SpaceL, design.SpaceM, design.SpaceL))
		bar.Children(func() {
			ui.Box().Style(s.Width(20), s.Height(20), s.NoShrink(true), s.Radius(5),
				s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent)).Children(func() {
				ui.Icon(icons.WinBoxMark()).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.AccentText))
			})
			ui.Text("WinBox").Style(s.FontSize(design.FontBody), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
		})
		bar.DragWindow()
		ui.Column().Style(s.Width(s.Fill), s.Padding(0, design.SpaceM, design.SpaceS, design.SpaceM)).Children(func() {
			ui.TextInput(&a.settingsState.Query).Search().Placeholder("搜索设置").Element.Label("搜索设置").Style(s.Width(s.Fill), s.MinWidth(0))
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

// settingsContent is the page beside the navigation: a title row with the
// close button, a hairline under it, and the rows of the selected category or
// the matches of the search in a scrolling body.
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
	header := ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Height(56), s.Align(s.Center), s.Gap(design.SpaceS))
	header.Style(s.Padding(0, design.SpaceL, 0, design.SpaceXL))
	header.Children(func() {
		ui.Box().Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(design.RadiusCard),
			s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent.Alpha(0.13))).Children(func() {
			ui.Icon(icon).Style(s.Width(17), s.Height(17), s.TextColor(s.Palette.Accent))
		})
		ui.Text(title).Style(s.FontSize(design.FontTitle), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
		ui.Spacer()
		design.IconButton(icons.X(), "关闭设置", design.IconButtonCompact).OnClick(func() { a.settings.Close() })
	})
	header.DragWindow()
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(s.Palette.Border))
	if query == "" {
		switch selected {
		case categoryTray:
			a.trayEntriesView()
			return
		case categoryApps:
			a.appListView()
			return
		}
	}
	ui.ScrollView().Style(s.Grow(1), s.Shrink(1), s.MinHeight(0)).Children(func() {
		ui.Column().Key(query+"|"+selected).Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(design.SpaceXL, design.SpaceXL, design.SpaceXL, design.SpaceXL), s.Gap(design.SpaceXL)).Children(func() {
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
	return ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Radius(design.RadiusCard), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 3, Spread: 0, Color: s.Palette.Text.Alpha(0.05)}), s.Padding(0, design.SpaceL))
}

func settingsRowDivider() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(s.Palette.Border.Alpha(0.7)))
}

func settingsRecords(category string, toolbar, rows func()) {
	ui.Column().Key(category).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(design.SpaceS), s.Padding(design.SpaceXL, design.SpaceXL, design.SpaceM)).Children(toolbar)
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
		ui.Box().Style(s.Width(30), s.Height(30), s.NoShrink(true), s.Radius(design.RadiusControl), s.Background(s.Palette.Text.Alpha(0.05)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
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
			badge := ui.Box().Style(s.Width(30), s.Height(30), s.NoShrink(true), s.Radius(design.RadiusControl), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent.Alpha(0.08)))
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

func (a *application) commandHotkeysView() {
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(design.SpaceS), s.Padding(design.SpaceS, 0)).Children(func() {
			ui.Text("全局快捷键").Style(s.FontSize(design.FontBody), s.FontWeight(s.Bold), s.Grow(1))
			button := design.Button("", design.ButtonSecondary).Label("添加快捷键").Style(s.NoShrink(true))
			button.Disabled(a.editingHotkey != nil).OnClick(a.addCommandHotkey)
			button.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(design.SpaceXS)).Children(func() {
					ui.Icon(icons.Plus).Style(s.Width(14), s.Height(14))
					ui.Text("添加快捷键").Style(s.NoWrap(true), s.MaxLines(1))
				})
			})
		})
		if a.editingHotkey != nil && a.editingNewHotkey {
			a.commandHotkeyEditor(a.editingHotkey)
		}
		for _, entry := range a.preferences.CommandHotkeys {
			if entry.ID == config.PinImageHotkeyID {
				continue
			}
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border.Alpha(0.7)))
			if a.editingHotkey != nil && a.editingHotkey.ID == entry.ID {
				a.commandHotkeyEditor(a.editingHotkey)
			} else {
				a.commandHotkeyRow(entry)
			}
		}
	})
}

func (a *application) commandHotkeyRow(entry config.CommandHotkey) {
	builtIn := entry.ID == config.WindowsTerminalHotkeyID || config.IsNativeCommandHotkey(entry.ID)
	icon := icons.Command
	detail := entry.Command
	switch entry.ID {
	case config.WindowsTerminalHotkeyID:
		icon = icons.Terminal
	case config.CloseWindowHotkeyID:
		icon = icons.X
		detail = "向当前前台窗口发送关闭请求"
	case config.PinImageHotkeyID:
		icon = icons.Pin
		detail = "贴出当前截图选区或剪贴板中的图片"
	}
	ui.Column().Key(entry.ID).Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(design.SpaceM, 0), s.Gap(design.SpaceXS)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(design.SpaceS), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(30), s.Height(30), s.NoShrink(true), s.Margin(0, design.SpaceS, 0, 0), s.Radius(design.RadiusControl), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent.Alpha(0.08))).Children(func() {
				ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
			})
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(design.SpaceXS), s.Align(s.Center)).Children(func() {
					ui.Text(entry.Name).Style(s.FontSize(design.FontBody), s.FontWeight(s.Bold), s.Shrink(1), s.MinWidth(0), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"))
					if builtIn {
						ui.Text("内置").Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
					}
				})
				line := ui.Text(detail).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill), s.MinWidth(0), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"))
				line.Tooltip(detail)
			})
			design.Keycap(entry.Key).Style(s.NoShrink(true))
			design.Switch(entry.Enabled, "启用「"+entry.Name+"」", func(bool) { a.toggleCommandHotkey(entry.ID) })
			more := design.IconButton(icons.Ellipsis(), entry.Name+"的操作", design.IconButtonPlain).Style(s.NoShrink(true))
			more.Menu(func(m *ui.Menu) {
				m.Item("编辑").Disabled(a.editingHotkey != nil).OnClick(func() { a.editCommandHotkey(entry.ID) })
				if builtIn {
					m.Item("恢复默认").OnClick(func() { a.resetBuiltInHotkey(entry.ID) })
				} else {
					m.Item("删除").OnClick(func() { a.deleteCommandHotkey(entry.ID) })
				}
			})
		})
		if problem := a.commandProblems[entry.ID]; problem != "" {
			ui.Text(problem).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.Danger), s.NoWrap(false))
		}
	})
}

func (a *application) commandHotkeyEditor(draft *config.CommandHotkey) {
	ui.Column().Key(draft.ID+"-editor").Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(design.SpaceM, 0)).Children(func() {
		title := "编辑快捷键"
		if a.editingNewHotkey {
			title = "新建快捷键"
		}
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(design.SpaceM), s.Gap(design.SpaceM), s.Radius(design.RadiusControl), s.Background(s.Palette.Accent.Alpha(0.04)), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
			ui.Text(title).Style(s.FontSize(design.FontBody), s.FontWeight(s.Bold))
			ui.Column().Style(s.Width(s.Fill), s.Gap(design.SpaceXS)).Children(func() {
				ui.Text("名称").Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
				commandEditorInput(&draft.Name, "名称", "例如：Windows 终端")
			})
			if !config.IsNativeCommandHotkey(draft.ID) {
				ui.Column().Style(s.Width(s.Fill), s.Gap(design.SpaceXS)).Children(func() {
					ui.Text("程序或命令").Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
					commandEditorInput(&draft.Command, "程序或命令", "例如：wt -w 0 -F")
				})
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(design.SpaceS)).Children(func() {
				ui.Text("快捷键").Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted), s.Grow(1))
				shortcutEditButton(draft.Key, a.recordingHotkey == draft.ID).OnClick(func() {
					a.recording = 0
					a.recordingHotkey = draft.ID
					a.refreshSettingsView()
				})
			})
			if problem := a.commandProblems[draft.ID]; problem != "" {
				ui.Text(problem).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.Danger), s.NoWrap(false))
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(design.SpaceS)).Children(func() {
				ui.Spacer()
				design.Button("取消", design.ButtonGhost).OnClick(a.cancelCommandHotkeyEdit)
				design.Button("保存", design.ButtonPrimary).OnClick(a.saveCommandHotkeyDraft)
			})
		})
	})
}

func (a *application) addCommandHotkey() {
	a.editingHotkey = &config.CommandHotkey{ID: fmt.Sprintf("custom-%d", time.Now().UnixNano()), Name: "新快捷键", Enabled: true}
	a.editingNewHotkey = true
	a.refreshSettingsView()
}

func (a *application) editCommandHotkey(id string) {
	for _, entry := range a.preferences.CommandHotkeys {
		if entry.ID == id {
			draft := entry
			a.editingHotkey = &draft
			a.editingNewHotkey = false
			a.recordingHotkey = ""
			if a.settings != nil {
				a.refreshSettingsView()
			}
			return
		}
	}
}

func (a *application) cancelCommandHotkeyEdit() {
	a.recordingHotkey = ""
	a.editingHotkey = nil
	a.editingNewHotkey = false
	a.refreshSettingsView()
}

func (a *application) recordCommandShortcut(key string) {
	if a.editingHotkey == nil {
		return
	}
	a.editingHotkey.Key = key
	a.recordingHotkey = ""
	if config.IsNativeCommandHotkey(a.editingHotkey.ID) {
		a.saveCommandHotkeyDraft()
		return
	}
	a.refreshSettingsView()
}

func (a *application) saveCommandHotkeyDraft() {
	if a.editingHotkey == nil {
		return
	}
	entry := *a.editingHotkey
	entry.Name = strings.TrimSpace(entry.Name)
	entry.Command = strings.TrimSpace(entry.Command)
	if entry.Name == "" || entry.Key == "" || (entry.Command == "" && !config.IsNativeCommandHotkey(entry.ID)) {
		message := "请填写名称、程序或命令，并录入快捷键。"
		if config.IsNativeCommandHotkey(entry.ID) {
			message = "请填写名称并录入快捷键。"
		}
		a.commandProblems[entry.ID] = message
		if a.settings != nil {
			a.refreshSettingsView()
		}
		return
	}
	if entry.Enabled && a.shortcutConflict(entry.Key, -1, entry.ID) {
		a.commandProblems[entry.ID] = "此快捷键已用于其他功能或命令。"
		if a.settings != nil {
			a.refreshSettingsView()
		}
		return
	}
	if err := a.applyCommandHotkey(entry); err != nil {
		a.commandProblems[entry.ID] = "无法应用快捷键：" + err.Error()
		if a.settings != nil {
			a.refreshSettingsView()
		}
		return
	}
	delete(a.commandProblems, entry.ID)
	a.editingHotkey = nil
	a.editingNewHotkey = false
	a.recordingHotkey = ""
	a.toastMessage, a.toastKind = "快捷键已保存", "success"
	a.refreshSettingsView()
}

func (a *application) applyCommandHotkey(entry config.CommandHotkey) error {
	next := a.preferences
	next.CommandHotkeys = append([]config.CommandHotkey(nil), a.preferences.CommandHotkeys...)
	found := false
	for i := range next.CommandHotkeys {
		if next.CommandHotkeys[i].ID == entry.ID {
			next.CommandHotkeys[i] = entry
			found = true
			break
		}
	}
	if !found {
		next.CommandHotkeys = append(next.CommandHotkeys, entry)
	}
	oldKey := a.commandKeys[entry.ID]
	newKey := ""
	if entry.Enabled {
		newKey = entry.Key
	}
	if err := config.ChangeRegistration(oldKey, newKey,
		func(key string) error { return a.registerCommandHotkey(entry.ID, key) },
		mygo.GlobalShortcut.Unregister,
		func() error { return config.Save(a.path, next) }); err != nil {
		return err
	}
	a.preferences = next
	if a.commandKeys == nil {
		a.commandKeys = make(map[string]string)
	}
	if newKey == "" {
		delete(a.commandKeys, entry.ID)
	} else {
		a.commandKeys[entry.ID] = newKey
	}
	a.screen.pinKey = a.commandKeys[config.PinImageHotkeyID]
	if session := a.screen.active; session != nil && session.toolbar != nil {
		session.toolbarChanges.Update(func(n uint64) uint64 { return n + 1 })
	}
	return nil
}

func (a *application) toggleCommandHotkey(id string) {
	for _, entry := range a.preferences.CommandHotkeys {
		if entry.ID == id {
			entry.Enabled = !entry.Enabled
			if entry.Enabled && a.shortcutConflict(entry.Key, -1, id) {
				a.commandProblems[id] = "此快捷键已用于其他功能或命令。"
				return
			}
			if err := a.applyCommandHotkey(entry); err != nil {
				a.commandProblems[id] = "无法应用快捷键：" + err.Error()
			} else {
				delete(a.commandProblems, id)
				a.toastMessage, a.toastKind = "快捷键已更新", "success"
			}
			if a.settings != nil {
				a.refreshSettingsView()
			}
			return
		}
	}
}

func (a *application) deleteCommandHotkey(id string) {
	if id == config.WindowsTerminalHotkeyID || config.IsNativeCommandHotkey(id) {
		return
	}
	next := a.preferences
	next.CommandHotkeys = make([]config.CommandHotkey, 0, len(a.preferences.CommandHotkeys))
	for _, entry := range a.preferences.CommandHotkeys {
		if entry.ID != id {
			next.CommandHotkeys = append(next.CommandHotkeys, entry)
		}
	}
	if len(next.CommandHotkeys) == len(a.preferences.CommandHotkeys) {
		return
	}
	if err := config.Save(a.path, next); err != nil {
		a.commandProblems[id] = "无法删除快捷键：" + err.Error()
		return
	}
	if key := a.commandKeys[id]; key != "" {
		mygo.GlobalShortcut.Unregister(key)
	}
	delete(a.commandKeys, id)
	delete(a.commandProblems, id)
	a.preferences = next
	a.toastMessage, a.toastKind = "快捷键已删除", "success"
	a.refreshSettingsView()
}

func (a *application) resetBuiltInHotkey(id string) {
	for _, entry := range config.DefaultCommandHotkeys() {
		if entry.ID == id {
			a.restoreDefaultHotkey(entry)
			return
		}
	}
}

func (a *application) restoreDefaultHotkey(entry config.CommandHotkey) {
	if a.shortcutConflict(entry.Key, -1, entry.ID) {
		a.commandProblems[entry.ID] = entry.Key + " 已用于其他功能或命令。"
		return
	}
	if err := a.applyCommandHotkey(entry); err != nil {
		a.commandProblems[entry.ID] = "无法恢复默认：" + err.Error()
	} else {
		delete(a.commandProblems, entry.ID)
		a.toastMessage, a.toastKind = entry.Name+"快捷键已恢复默认", "success"
	}
	a.refreshSettingsView()
}

func (a *application) shortcutConflict(key string, featureIndex int, hotkeyID string) bool {
	for i, entry := range a.preferences.Features {
		if i != featureIndex && strings.EqualFold(entry.Key, key) {
			return true
		}
	}
	for _, entry := range a.preferences.CommandHotkeys {
		if entry.ID != hotkeyID && entry.Enabled && strings.EqualFold(entry.Key, key) {
			return true
		}
	}
	return false
}

func (a *application) settingsCategories() []settingsCategory {
	return []settingsCategory{
		{ID: categoryGeneral, Title: "常规", Icon: icons.Settings(), Groups: []settingsGroup{
			{ID: "appearance", Title: "外观", Items: []settingsItem{
				{ID: "accent-color", Title: "强调色", Description: "应用于选中状态、按钮和浮层", Keywords: []string{"外观", "主题", "颜色"}, Build: a.accentColorPicker},
			}},
			{ID: "startup", Title: "启动", Items: []settingsItem{
				{ID: "startup", Title: "开机启动", Description: "登录 Windows 后自动启动", Keywords: []string{"启动", "startup", "自启"},
					Build: func() { a.settingSwitch(a.preferences.Startup, "开机启动", a.updateStartup) }},
			}},
			{ID: "shortcuts", Title: "快捷键", Items: []settingsItem{
				{ID: "shortcut-launcher", Title: "快速运行", Description: "唤起搜索窗口", Keywords: []string{"快捷键", "热键", "搜索"},
					Build: func() {
						ui.Row().Style(s.NoShrink(true), s.Gap(design.SpaceS), s.Align(s.Center)).Children(func() {
							design.Keycap(a.preferences.Features[0].Key)
							design.Button("管理", design.ButtonGhost).Label("管理快捷键").OnClick(func() { a.openCategory(categoryHotkeys) })
						})
					}},
				{ID: "shortcut-capture", Title: "截图贴图", Description: "框选屏幕", Keywords: []string{"快捷键", "热键", "截图"},
					Build: func() {
						ui.Row().Style(s.NoShrink(true), s.Gap(design.SpaceS), s.Align(s.Center)).Children(func() {
							design.Keycap(a.preferences.Features[1].Key)
							design.Button("管理", design.ButtonGhost).Label("管理快捷键").OnClick(func() { a.openCategory(categoryHotkeys) })
						})
					}},
				{ID: "shortcut-pin", Title: "贴图", Description: "贴出截图选区或剪贴板中的图片", Keywords: []string{"快捷键", "热键", "贴图", "pin"},
					Build: func() {
						ui.Row().Style(s.NoShrink(true), s.Gap(design.SpaceS), s.Align(s.Center)).Children(func() {
							key := "F2"
							if entry, ok := a.commandHotkeyEntry(config.PinImageHotkeyID); ok {
								key = entry.Key
							}
							design.Keycap(key)
							design.Button("管理", design.ButtonGhost).Label("管理快捷键").OnClick(func() { a.openCategory(categoryHotkeys) })
						})
					}},
			}},
			{ID: "application", Title: "应用", Items: []settingsItem{
				{ID: "quit", Title: "退出 WinBox", Description: "关闭窗口并退出托盘程序", Keywords: []string{"退出", "关闭程序", "quit", "exit"},
					Build: func() {
						design.Button("退出程序", design.ButtonSecondary).OnClick(func() { mygo.App.Quit() })
					}},
			}},
		}},
		{ID: categoryLauncher, Title: "快速运行", Icon: icons.Search(), Groups: []settingsGroup{
			{ID: "launcher", Title: "", Items: []settingsItem{
				{ID: "enabled", Title: "启用", Description: "按快捷键搜索应用、网址或本地路径", Keywords: []string{"启用", "开关"},
					Build: func() { a.featureSwitch(0) }},
			}},
			{ID: "sources", Title: "搜索源", Items: []settingsItem{
				{ID: "builtin", Title: "内置操作", Description: "输入 winbox、设置、everything 或 es 时的快捷操作", Keywords: []string{"搜索源", "内置", "操作", "winbox", "设置", "everything", "es"}, Leading: settingLeadingIcon(icons.Zap),
					Build: func() {
						ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(design.SpaceXS)).Children(func() {
							design.IconButton(icons.Info(), "查看全部内置操作", design.IconButtonCompact).OnClick(func() {
								if a.settings != nil {
									mygo.NewMenu(builtinOperationItems()).Popup(a.settings)
								}
							})
							a.settingSwitch(a.preferences.Search.Builtin, "内置操作", func(v bool) {
								next := a.preferences
								next.Search.Builtin = v
								a.applySearch(next)
							})
						})
					}},
				{ID: "start-menu", Title: "开始菜单应用", Description: "开始菜单里的 .lnk 快捷方式", Keywords: []string{"搜索源", "开始菜单", "应用", "start"}, Leading: settingLeadingIcon(icons.PanelsTopLeft),
					Build: func() {
						a.settingSwitch(a.preferences.Search.StartMenu, "开始菜单应用", func(v bool) {
							next := a.preferences
							next.Search.StartMenu = v
							a.applySearch(next)
						})
					}},
				{ID: "desktop", Title: "桌面快捷方式", Description: "个人和公共桌面顶层的 .lnk 快捷方式", Keywords: []string{"搜索源", "桌面", "desktop", "快捷方式"}, Leading: settingLeadingIcon(icons.Monitor),
					Build: func() {
						a.settingSwitch(a.preferences.Search.Desktop, "桌面快捷方式", func(v bool) {
							next := a.preferences
							next.Search.Desktop = v
							a.applySearch(next)
						})
					}},
				{ID: "uwp", Title: "打包应用", Description: "索引 Windows 中已注册的打包应用", Keywords: []string{"搜索源", "uwp", "商店", "packaged", "打包应用"}, Leading: settingLeadingIcon(icons.Boxes),
					Build: func() {
						a.settingSwitch(a.preferences.Search.UWP, "打包应用", func(v bool) {
							next := a.preferences
							next.Search.UWP = v
							a.applySearch(next)
						})
					}},
				{ID: "url", Title: "网址", Description: "输入完整网址时直接打开", Keywords: []string{"搜索源", "网址", "url", "http"}, Leading: settingLeadingIcon(icons.Globe),
					Build: func() {
						a.settingSwitch(a.preferences.Search.URL, "网址", func(v bool) {
							next := a.preferences
							next.Search.URL = v
							a.applySearch(next)
						})
					}},
				{ID: "path", Title: "本地路径", Description: "输入绝对路径时直接打开", Keywords: []string{"搜索源", "路径", "path", "文件夹"}, Leading: settingLeadingIcon(icons.Folder),
					Build: func() {
						a.settingSwitch(a.preferences.Search.Path, "本地路径", func(v bool) {
							next := a.preferences
							next.Search.Path = v
							a.applySearch(next)
						})
					}},
				{ID: "history", Title: "最近使用排序", Description: "同分结果按最近打开的时间排序", Keywords: []string{"搜索源", "最近", "历史", "排序"}, Leading: settingLeadingIcon(icons.Clock3),
					Build: func() {
						a.settingSwitch(a.preferences.Search.History, "最近使用排序", func(v bool) {
							next := a.preferences
							next.Search.History = v
							a.applySearch(next)
						})
					}},
				{ID: "everything-source", Title: "Everything 文件", Description: "在全盘文件中搜索；需先在「文件搜索」页下载并启动", Keywords: []string{"搜索源", "everything", "文件", "全盘", "es"}, Leading: settingLeadingIcon(icons.FileSearch),
					Build: func() {
						a.settingSwitch(a.preferences.Everything.Enabled, "Everything 文件", func(v bool) {
							a.updateFileOptions(func(o *config.EverythingOptions) { o.Enabled = v })
						})
					}},
			}},
			{ID: "results", Title: "结果", Items: []settingsItem{
				{ID: "limit", Title: "结果数量", Description: "搜索窗口最多显示几条", Keywords: []string{"结果", "数量", "条数"},
					Build: func() { a.limitSelect() }},
				{ID: "refresh-period", Title: "自动刷新周期", Description: "应用列表每 " + config.AppRefreshLabel(a.preferences.AppRefreshSeconds) + " 自动更新", Keywords: []string{"刷新", "周期", "自动", "应用列表", "缓存", "秒", "分钟"},
					Build: func() { a.refreshPeriodSelect() }},
				{ID: "details", Title: "结果详情", Description: "在每条搜索结果下方显示其所在路径", Keywords: []string{"详情", "副标题", "路径", "位置"},
					Build: func() {
						a.settingSwitch(!a.preferences.HideResultDetails, "显示结果详情", a.updateResultDetails)
					}},
				{ID: "refresh", Title: "应用列表", Description: a.cacheLabel(), Keywords: []string{"刷新", "索引", "应用列表", "缓存"},
					Build: func() {
						design.Button("刷新", design.ButtonSecondary).Label("刷新应用列表").OnClick(func() {
							a.launcher.refresh(true)
							a.toastMessage, a.toastKind = "正在刷新应用列表", "success"
							a.refreshSettingsView()
						})
					}},
			}},
		}},
		{ID: categoryFiles, Title: "文件搜索", Icon: icons.FileSearch(), Groups: a.fileSettingsGroups()},
		{ID: categoryTray, Title: "托盘菜单", Icon: icons.LayoutGrid(), Groups: a.traySettingsGroups()},
		{ID: categoryApps, Title: "应用列表", Icon: icons.Package(), Groups: a.appListSettingsGroups()},
		{ID: categoryCapture, Title: "截图贴图", Icon: icons.Crop(), Groups: []settingsGroup{
			{ID: "capture", Title: "", Items: []settingsItem{
				{ID: "enabled", Title: "启用", Description: "按快捷键框选屏幕，复制或贴到窗口上方", Keywords: []string{"启用", "开关"},
					Build: func() { a.featureSwitch(1) }},
				{ID: "magnifier", Title: "放大镜", Description: "框选时在光标旁显示放大视图", Keywords: []string{"放大镜", "magnifier"},
					Build: func() { a.settingSwitch(a.preferences.Magnifier, "放大镜", a.updateMagnifier) }},
				{ID: "smart-selection", Title: "智能选中元素", Description: "区域截图时高亮光标下的窗口或原生控件，单击选取", Keywords: []string{"智能", "窗口", "元素", "区域截图"},
					Build: func() {
						a.settingSwitch(!a.preferences.DisableSmartSelection, "智能选中元素", a.updateSmartSelection)
					}},
			}},
			{ID: "annotate", Title: "标注", Items: []settingsItem{
				{ID: "annotate-color", Title: "默认颜色", Description: "标注工具的初始颜色", Keywords: []string{"标注", "颜色", "默认", "红", "黄", "蓝", "白"},
					Build: func() { a.annotateColorSelect() }},
				{ID: "annotate-stroke", Title: "默认粗细", Description: "标注工具的初始粗细", Keywords: []string{"标注", "粗细", "默认", "细", "中", "粗"},
					Build: func() { a.annotateStrokeSelect() }},
			}},
			{ID: "pin", Title: "贴图", Items: []settingsItem{
				{ID: "pin-reset", Title: "双击还原基准", Description: "双击贴图时把缩放还原到哪个基准", Keywords: []string{"贴图", "双击", "还原", "缩放", "基准"},
					Build: func() { a.pinResetSelect() }},
			}},
		}},
		{ID: categoryHotkeys, Title: "快捷键管理", Icon: icons.Keyboard(), Groups: []settingsGroup{
			{ID: "hints", Items: []settingsItem{
				{ID: "shortcut-hints", Title: "快捷键提示", Description: "触发 WinBox 全局快捷键时，在屏幕底部显示按键和动作名称", Keywords: []string{"快捷键", "热键", "提示", "键帽"}, Leading: settingLeadingIcon(icons.Keyboard),
					Build: func() {
						a.settingSwitch(!a.preferences.HideShortcutHints, "快捷键提示", a.updateShortcutHints)
					}},
			}},
			{ID: "features", Title: "WinBox 功能", Items: []settingsItem{
				{ID: "launcher", Title: "快速运行", Description: "唤起应用搜索窗口", Keywords: []string{"快捷键", "热键", "快速运行", "launcher"}, Leading: settingLeadingIcon(icons.Search), Build: func() { a.featureShortcut(0) }},
				{ID: "capture", Title: "截图贴图", Description: "开始屏幕框选", Keywords: []string{"快捷键", "热键", "截图", "capture"}, Leading: settingLeadingIcon(icons.Scan), Build: func() { a.featureShortcut(1) }},
				{ID: "pin", Title: "贴图", Description: "贴出截图选区或剪贴板中的图片", Keywords: []string{"快捷键", "热键", "贴图", "pin"}, Leading: settingLeadingIcon(icons.Pin), Build: func() { a.pinShortcut() }},
			}},
			{ID: "commands", Title: "程序与命令", Items: []settingsItem{
				{ID: "command-hotkeys", Title: "快捷键列表", Description: "使用全局快捷键启动程序或命令", Keywords: []string{"命令", "程序", "终端", "自定义快捷键", "wt"}, Content: func() { a.commandHotkeysView() }},
			}},
		}},
		{ID: categoryAbout, Title: "关于与更新", Icon: icons.Info(), Groups: []settingsGroup{
			{ID: "about", Title: "", Items: []settingsItem{
				{ID: "version", Title: "WinBox " + appVersion, Description: "纯 Go 与 MyGo 原生界面", Keywords: []string{"版本", "关于"},
					Build: func() {
						design.Button("检查更新…", design.ButtonSecondary).OnClick(func() { a.checkUpdates(true) })
					}},
				{ID: "auto-update", Title: "自动检查更新", Description: lastCheckLabel(a.preferences.LastCheck), Keywords: []string{"更新", "自动", "版本"},
					Build: func() {
						a.settingSwitch(a.preferences.AutoUpdate, "自动检查更新", a.updateAutoUpdate)
					}},
			}},
		}},
	}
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

func (a *application) featureSwitch(index int) {
	entry := a.preferences.Features[index]
	a.settingSwitch(entry.Enabled, "启用", func(value bool) {
		entry.Enabled = value
		a.updateFeature(index, entry)
	})
}

func (a *application) featureShortcut(index int) {
	entry := a.preferences.Features[index]
	ui.Column().Style(s.NoShrink(true), s.MaxWidth(180), s.Align(s.End), s.Gap(design.SpaceXS)).Children(func() {
		ui.Row().Style(s.Gap(design.SpaceXS), s.Align(s.Center)).Children(func() {
			shortcutEditButton(entry.Key, a.recording == index+1).OnClick(func() {
				a.recordingHotkey = ""
				a.recording = index + 1
				a.refreshSettingsView()
			})
			design.IconButton(icons.RotateCcw(), "恢复默认快捷键", design.IconButtonPlain).OnClick(func() { a.resetFeature(index) })
		})
		if problem := a.problems[index]; problem != "" {
			ui.Text(problem).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.Danger), s.NoWrap(false))
		}
	})
}

func (a *application) pinShortcut() {
	entry, ok := a.commandHotkeyEntry(config.PinImageHotkeyID)
	if !ok {
		return
	}
	ui.Column().Style(s.NoShrink(true), s.MaxWidth(180), s.Align(s.End), s.Gap(design.SpaceXS)).Children(func() {
		ui.Row().Style(s.Gap(design.SpaceXS), s.Align(s.Center)).Children(func() {
			shortcutEditButton(entry.Key, a.recordingHotkey == entry.ID).OnClick(func() {
				draft := entry
				a.editingHotkey = &draft
				a.editingNewHotkey = false
				a.recording = 0
				a.recordingHotkey = entry.ID
				if a.settings != nil {
					a.refreshSettingsView()
				}
			})
			design.IconButton(icons.RotateCcw(), "恢复默认快捷键", design.IconButtonPlain).OnClick(func() { a.resetBuiltInHotkey(entry.ID) })
		})
		if problem := a.commandProblems[entry.ID]; problem != "" {
			ui.Text(problem).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.Danger), s.NoWrap(false))
		}
	})
}

func (a *application) commandHotkeyEntry(id string) (config.CommandHotkey, bool) {
	for _, entry := range a.preferences.CommandHotkeys {
		if entry.ID == id {
			return entry, true
		}
	}
	return config.CommandHotkey{}, false
}

func shortcutEditButton(key string, recording bool) ui.Element {
	label, accessibleName := key, "修改快捷键，当前为 "+key
	switch {
	case recording:
		label, accessibleName = "请按键…", "等待录入快捷键，按 Esc 取消"
	case key == "":
		label, accessibleName = "录入…", "录入快捷键"
	}
	button := design.Button("", design.ButtonOutline).Label(accessibleName).
		Style(s.MinHeight(design.KeycapHeight+design.SpaceS), s.MinWidth(design.KeycapMinWidth+design.SpaceS)).
		Style(s.Padding(0, design.SpaceS), s.Radius(design.RadiusControl), s.Align(s.Center), s.Justify(s.Center))
	if recording {
		button.AutoFocus().Style(s.Background(s.Palette.Accent.Alpha(0.08)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent))
	}
	button.Children(func() {
		ui.Text(label).Style(s.FontSize(design.FontKeycap), s.NoWrap(true), s.MaxLines(1))
	})
	return button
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

func (a *application) updateShortcutHints(show bool) {
	next := a.preferences
	next.HideShortcutHints = !show
	if err := config.Save(a.path, next); err != nil {
		a.toastMessage, a.toastKind = "无法保存设置："+err.Error(), "danger"
	} else {
		a.preferences = next
		if !show {
			a.shortcutHint.clear()
		}
		a.toastMessage, a.toastKind = "设置已保存", "success"
	}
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

func featureHint(index int) string {
	if index == 0 {
		return "按快捷键搜索应用、网址或本地路径"
	}
	return "按快捷键框选屏幕，复制或贴到窗口上方"
}

func (a *application) acceptRecordedShortcut(key string) bool {
	if a.recording != 0 {
		a.recordShortcut(key)
		return true
	}
	if a.recordingHotkey != "" {
		a.recordCommandShortcut(key)
		return true
	}
	return false
}

func (a *application) recordShortcut(key string) {
	i := a.recording - 1
	a.recording = 0
	entry := a.preferences.Features[i]
	entry.Key = key
	a.updateFeature(i, entry)
	a.refreshSettingsView()
}

func shortcutText(key ui.Key, mods ui.Modifiers) string {
	var parts []string
	if mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	if mods&ui.Super != 0 {
		parts = append(parts, "Super")
	}
	if len(parts) == 0 && (key < ui.KeyF1 || key > ui.KeyF12) {
		return ""
	}
	var name string
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		name = string('A' + rune(key-ui.KeyA))
	case key >= ui.Key0 && key <= ui.Key9:
		name = string('0' + rune(key-ui.Key0))
	case key >= ui.KeyF1 && key <= ui.KeyF12:
		name = fmt.Sprintf("F%d", key-ui.KeyF1+1)
	case key == ui.KeySpace:
		name = "Space"
	default:
		return ""
	}
	return strings.Join(append(parts, name), "+")
}

func (a *application) resetFeature(i int) {
	entry := config.DefaultFeatures[i]
	entry.Enabled = true
	a.updateFeature(i, entry)
}

func (a *application) resetAll() {
	for i := range config.DefaultFeatures {
		a.resetFeature(i)
	}
	a.updateStartup(false)
}

func (a *application) updateFeature(i int, entry config.Feature) {
	if entry.Enabled {
		if strings.EqualFold(entry.Key, a.preferences.Features[1-i].Key) {
			a.problems[i] = "此快捷键已用于另一个功能。"
			return
		}
		if a.shortcutConflict(entry.Key, i, "") {
			a.problems[i] = "此快捷键已用于其他命令。"
			return
		}
	}
	next := a.preferences
	next.Features[i] = entry
	key := ""
	if entry.Enabled {
		key = entry.Key
	}
	err := config.ChangeRegistration(a.runtimeKeys[i], key, func(k string) error { return a.register(i, k) }, mygo.GlobalShortcut.Unregister, func() error { return config.Save(a.path, next) })
	if err != nil {
		a.problems[i] = "无法应用设置：" + err.Error()
		return
	}
	if !entry.Enabled && key != "" {
		mygo.GlobalShortcut.Unregister(key)
		key = ""
	}
	a.preferences = next
	a.launcher.preferences = &a.preferences
	a.runtimeKeys[i] = key
	a.problems[i] = ""
	a.toastMessage, a.toastKind = "设置已保存", "success"
	if !entry.Enabled {
		if i == 0 {
			if a.launcher.window != nil && a.launcher.window.IsVisible() {
				a.launcher.dismiss()
			}
		} else {
			a.screen.closeSelection()
		}
	}
	a.syncTray()
	a.refreshSettingsView()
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

func commandEditorInput(value *string, label, placeholder string) {
	text := ui.NewSignal(*value)
	input := ui.TextInput(text).Placeholder(placeholder).OnChange(func() { *value = text.Peek() })
	input.Element.Label(label).Style(s.Width(s.Fill), s.MinWidth(0))
}
