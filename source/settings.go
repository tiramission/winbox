package main

import (
	"fmt"
	"image"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"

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
		a.settings = mygo.NewWindow(mygo.WindowOptions{
			Title: "WinBox", Width: 780, Height: 660, MinWidth: 680, MinHeight: 540,
			Frameless: true, Transparent: true, Vibrancy: mygo.VibrancySidebar,
			Content: ui.View(a.settingsView),
		})
		winapi.RoundWindow(a.settings.NativeHandle())
		winapi.TrimCaption(a.settings.NativeHandle())
		design.FadeIn(a.settings)
		a.settings.OnClosed(func() {
			a.trayState.confirmFiltered = false
			a.trayState.pendingFiltered = nil
			a.settings = nil
			a.recording = 0
			a.recordingHotkey = ""
			a.editingHotkey = nil
			a.editingNewHotkey = false
		})
		a.settings.OnBlur(func() { a.recording = 0; a.recordingHotkey = "" })
	}
	a.settings.Show()
	a.settings.Focus()
	a.refreshFileSearchIfOpen()
}

// refreshFileSearchIfOpen updates the cached Everything state when the page
// that shows it becomes visible. Drawing never starts that work itself.
func (a *application) refreshFileSearchIfOpen() {
	if a.settingsState.Category == categoryFiles {
		a.refreshFileSearchStatus()
	}
}

func (a *application) settingsView(c *ui.Context) {
	design.ApplyVibrant(c)
	root := ui.Row(c).Fill()
	root.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind != ui.InputKeyDown || a.recording == 0 && a.recordingHotkey == "" {
			return
		}
		if ev.Key == ui.KeyEscape {
			a.recording = 0
			a.recordingHotkey = ""
			if a.editingHotkey != nil && config.IsNativeCommandHotkey(a.editingHotkey.ID) {
				a.editingHotkey = nil
				a.editingNewHotkey = false
			}
			return
		}
		key := shortcutText(ev.Key, ev.Mods)
		if key == "" {
			return
		}
		if a.recording != 0 {
			a.recordShortcut(key)
		} else {
			a.recordCommandShortcut(key)
		}
	})
	root.Children(func() {
		a.settingsSidebar(c)
		// One hairline runs the height of the window between navigation and
		// page. A bar laid across both columns is what made the old header
		// look detached from the sidebar under it.
		ui.Box(c).Width(1).FillHeight().Shrink(0).Background(c.Theme().Border)
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
			a.settingsContent(c)
		})
	})
	if a.toastMessage != "" {
		c.AddToast(ui.Toast{Title: a.toastMessage, Type: a.toastKind})
		a.toastMessage, a.toastKind = "", ""
	}
	components.Toasts(c)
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
func (a *application) settingsSidebar(c *ui.Context) {
	t := c.Theme()
	side := ui.Column(c).Width(settingsSidebarWidth).FillHeight().Shrink(0).Background(t.Text.Alpha(0.035))
	side.Children(func() {
		bar := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceS)
		bar.Padding(design.SpaceXL, design.SpaceL, design.SpaceM, design.SpaceL)
		bar.Children(func() {
			if icon := appIconBitmap(); icon != nil {
				components.Image(c, icon).Size(20, 20).Radius(5)
			}
			components.Text(c, "WinBox").FontSize(design.FontBody).Bold().TextColor(t.Text)
		})
		bar.DragWindow()
		ui.Column(c).FillWidth().Padding(0, design.SpaceM, design.SpaceS, design.SpaceM).Children(func() {
			components.TextBox(c, &a.settingsState.Query, components.TextBoxOptions{LeadingIcon: lucide.Search()}).
				Label("搜索设置").Placeholder("搜索设置").FillWidth().MinWidth(0)
		})
		ui.Column(c).FillWidth().Grow(1).Shrink(1).MinHeight(0).
			Padding(0, design.SpaceS, design.SpaceM, design.SpaceS).Gap(2).Children(func() {
			// A search spans every category, so none of them is the open page.
			selected := ""
			query := strings.TrimSpace(a.settingsState.Query)
			if query == "" {
				selected = a.settingsCategory(a.settingsCategories(c))
			}
			categories := map[string]components.SettingsCategory{}
			for _, category := range a.settingsCategories(c) {
				categories[category.ID] = category
			}
			for _, section := range settingsSections {
				if query == "" {
					components.Text(c, section.Title).FontSize(design.FontHint).TextColor(t.TextMuted).
						Padding(design.SpaceM, design.SpaceS, design.SpaceXS, design.SpaceS)
				}
				for _, id := range section.IDs {
					category, ok := categories[id]
					if !ok {
						continue
					}
					item := components.SidebarItem(c, category.Title, category.Icon, category.ID == selected).Key(category.ID)
					if item.Clicked() {
						a.openCategory(category.ID)
					}
				}
			}
		})
	})
}

// settingsCategory returns the selected category ID, falling back to the first
// one when the saved state names a page this build does not have.
func (a *application) settingsCategory(categories []components.SettingsCategory) string {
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
func (a *application) settingsContent(c *ui.Context) {
	t := c.Theme()
	categories := a.settingsCategories(c)
	query := strings.TrimSpace(a.settingsState.Query)
	selected := a.settingsCategory(categories)
	title := "搜索结果"
	if query == "" {
		for _, category := range categories {
			if category.ID == selected {
				title = category.Title
			}
		}
	}
	header := ui.Row(c).FillWidth().Shrink(0).Height(56).AlignItems(ui.Center).Gap(design.SpaceS)
	header.Padding(0, design.SpaceL, 0, design.SpaceXL)
	header.Children(func() {
		components.Text(c, title).FontSize(design.FontTitle).Bold().TextColor(t.Text)
		ui.Spacer(c)
		components.IconButton(c, lucide.X(), "关闭设置", components.IconButtonCompact).OnClick(func() { a.settings.Close() })
	})
	header.DragWindow()
	ui.Box(c).FillWidth().Height(1).Shrink(0).Background(t.Border)
	if query == "" {
		switch selected {
		case categoryTray:
			a.trayEntriesView(c)
			return
		case categoryApps:
			a.appListView(c)
			return
		}
	}
	components.ScrollView(c, components.ScrollViewOptions{}).Grow(1).Shrink(1).MinHeight(0).Children(func() {
		ui.Column(c).Key(query+"|"+selected).FillWidth().MinWidth(0).
			Padding(design.SpaceXL, design.SpaceXL, design.SpaceXL, design.SpaceXL).Gap(design.SpaceXL).Children(func() {
			if query != "" {
				a.settingsResults(c, categories, query)
				return
			}
			for _, category := range categories {
				if category.ID == selected {
					a.settingsGroups(c, category.Groups)
				}
			}
		})
	})
}

// settingsResults lists the matches of a search under the category each one
// belongs to, so a hit away from the open page still says where it lives.
func (a *application) settingsResults(c *ui.Context, categories []components.SettingsCategory, query string) {
	results := components.SearchSettings(categories, query)
	if len(results) == 0 {
		design.StateBlock(c, lucide.SearchX, "没有匹配的设置", "换个关键词试试")
		return
	}
	for i := 0; i < len(results); {
		category := categories[results[i].Category]
		end := i
		for end < len(results) && results[end].Category == results[i].Category {
			end++
		}
		a.settingsSection(c, category.Title, func() {
			for j := i; j < end; {
				group := category.Groups[results[j].Group]
				groupEnd := j
				for groupEnd < end && results[groupEnd].Group == results[j].Group {
					groupEnd++
				}
				items := make([]components.SettingsItem, 0, groupEnd-j)
				for k := j; k < groupEnd; k++ {
					items = append(items, group.Items[results[k].Item])
				}
				a.settingsCard(c, group.Title, items)
				j = groupEnd
			}
		})
		i = end
	}
}

// settingsGroups renders one category: a heading per group and its rows.
func (a *application) settingsGroups(c *ui.Context, groups []components.SettingsGroup) {
	for _, group := range groups {
		a.settingsCard(c, group.Title, group.Items)
	}
}

// settingsSection labels a run of cards, used to tell the categories of a
// search result apart.
func (a *application) settingsSection(c *ui.Context, title string, body func()) {
	ui.Column(c).FillWidth().Gap(design.SpaceM).Children(func() {
		components.Text(c, title).FontSize(design.FontBody).Bold().TextColor(c.Theme().Text)
		body()
	})
}

// settingsCard groups related rows on one surface: an optional heading, then
// the rows with a hairline between each pair.
func (a *application) settingsCard(c *ui.Context, title string, items []components.SettingsItem) {
	if len(items) == 0 {
		return
	}
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(design.SpaceS).Children(func() {
		if title != "" {
			components.Text(c, title).FontSize(design.FontHint).Bold().TextColor(t.TextMuted).Padding(0, 2, 0, 2)
		}
		settingsRowsCard(c).Children(func() {
			for i, item := range items {
				if i > 0 {
					settingsRowDivider(c)
				}
				a.settingsItem(c, item)
			}
		})
	})
}

func settingsRowsCard(c *ui.Context) ui.Element {
	t := c.Theme()
	return ui.Column(c).FillWidth().MinWidth(0).Radius(design.RadiusCard).
		Background(t.Surface).BorderWidth(1).BorderColor(t.Border).
		Shadow(0, 1, 3, 0, t.Text.Alpha(0.05)).Padding(0, design.SpaceL)
}

func settingsRowDivider(c *ui.Context) {
	ui.Box(c).FillWidth().Height(1).Shrink(0).Background(c.Theme().Border.Alpha(0.7))
}

func settingsRecords(c *ui.Context, category string, toolbar, rows func()) {
	ui.Column(c).Key(category).FillWidth().Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Shrink(0).Padding(design.SpaceXL, design.SpaceXL, design.SpaceM).Gap(design.SpaceS).Children(toolbar)
		components.ScrollView(c, components.ScrollViewOptions{}).Grow(1).Shrink(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().MinWidth(0).Padding(0, design.SpaceXL, design.SpaceXL).Children(rows)
		})
	})
}

func settingsRecordRow(c *ui.Context, name, detail, status, hint string, icon *ui.Bitmap, fallback func() *ui.SVG, statusColor ui.Color, muted, selectableDetail bool, action func()) {
	t := c.Theme()
	nameColor := t.Text
	if muted {
		nameColor = t.TextMuted
	}
	row := ui.Row(c).FillWidth().MinWidth(0).MinHeight(54).Padding(design.SpaceS, 0).AlignItems(ui.Center).Gap(design.SpaceM)
	row.Children(func() {
		ui.Box(c).Size(30, 30).Shrink(0).Radius(design.RadiusControl).Background(t.Text.Alpha(0.05)).Center().Children(func() {
			if icon != nil {
				components.Image(c, icon).Size(20, 20)
			} else {
				components.Icon(c, fallback).Size(16, 16).TextColor(t.TextMuted)
			}
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			components.Text(c, name).FontSize(design.FontBody).TextColor(nameColor).FillWidth().SingleLine().Ellipsis("…")
			if detail != "" {
				subtitle := components.Text(c, detail).FontSize(design.FontHint).TextColor(t.TextMuted).FillWidth().MinWidth(0)
				if selectableDetail {
					subtitle.Wrap().Selectable()
				} else {
					subtitle.SingleLine().Ellipsis("…")
				}
			}
		})
		components.Badge(c, status).AlignSelf(ui.Center).
			Background(statusColor.Alpha(0.10)).BorderColor(statusColor.Alpha(0.25)).TextColor(statusColor)
		if action != nil {
			action()
		}
	})
	components.Tooltip(c, row, name+"\n"+hint)
}

// settingsItem is one row: what the setting does on the left, its control on
// the right.
func (a *application) settingsItem(c *ui.Context, item components.SettingsItem) {
	if item.Content != nil {
		item.Content(c)
		return
	}
	t := c.Theme()
	ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(design.SpaceL).
		Padding(design.SpaceM, 0).Children(func() {
		if item.Leading != nil {
			badge := ui.Box(c).Size(30, 30).Shrink(0).Radius(design.RadiusControl).Center().Background(t.Accent.Alpha(0.08))
			badge.Children(func() { item.Leading(c) })
		}
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			components.Text(c, item.Title).FontSize(design.FontBody).TextColor(t.Text).Wrap()
			if item.Description != "" {
				components.Text(c, item.Description).FontSize(design.FontHint).TextColor(t.TextMuted).Wrap()
			}
		})
		if item.Build != nil {
			item.Build(c)
		}
	})
}

func (a *application) commandHotkeysView(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).FillWidth().MinWidth(0).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceS).Padding(design.SpaceS, 0).Children(func() {
			components.Text(c, "全局快捷键").FontSize(design.FontBody).Bold().Grow(1)
			button := components.Button(c, "", components.ButtonSecondary).Label("添加快捷键").Shrink(0)
			button.Disabled(a.editingHotkey != nil).OnClick(a.addCommandHotkey)
			button.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(design.SpaceXS).Children(func() {
					components.Icon(c, lucide.Plus).Size(14, 14)
					components.Text(c, "添加快捷键").SingleLine()
				})
			})
		})
		if a.editingHotkey != nil && a.editingNewHotkey {
			a.commandHotkeyEditor(c, a.editingHotkey)
		}
		for _, entry := range a.preferences.CommandHotkeys {
			if entry.ID == config.PinImageHotkeyID {
				continue
			}
			ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.7))
			if a.editingHotkey != nil && a.editingHotkey.ID == entry.ID {
				a.commandHotkeyEditor(c, a.editingHotkey)
			} else {
				a.commandHotkeyRow(c, entry)
			}
		}
	})
}

func (a *application) commandHotkeyRow(c *ui.Context, entry config.CommandHotkey) {
	t := c.Theme()
	builtIn := entry.ID == config.WindowsTerminalHotkeyID || config.IsNativeCommandHotkey(entry.ID)
	icon := lucide.Command
	detail := entry.Command
	switch entry.ID {
	case config.WindowsTerminalHotkeyID:
		icon = lucide.Terminal
	case config.CloseWindowHotkeyID:
		icon = lucide.X
		detail = "向当前前台窗口发送关闭请求"
	case config.PinImageHotkeyID:
		icon = lucide.Pin
		detail = "贴出当前截图选区或剪贴板中的图片"
	}
	ui.Column(c).Key(entry.ID).FillWidth().MinWidth(0).Padding(design.SpaceM, 0).Gap(design.SpaceXS).Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).Gap(design.SpaceS).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(30, 30).Shrink(0).Margin(0, design.SpaceS, 0, 0).Radius(design.RadiusControl).Center().Background(t.Accent.Alpha(0.08)).Children(func() {
				components.Icon(c, icon).Size(16, 16).TextColor(t.Accent)
			})
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				ui.Row(c).FillWidth().MinWidth(0).Gap(design.SpaceXS).AlignItems(ui.Center).Children(func() {
					components.Text(c, entry.Name).FontSize(design.FontBody).Bold().Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
					if builtIn {
						components.Text(c, "内置").FontSize(design.FontHint).TextColor(t.TextMuted).Shrink(0)
					}
				})
				line := components.Text(c, detail).FontSize(design.FontHint).TextColor(t.TextMuted).FillWidth().MinWidth(0).SingleLine().Ellipsis("…")
				components.Tooltip(c, line, detail)
			})
			design.Keycap(c, entry.Key).Shrink(0)
			enabled := entry.Enabled
			switchRow := components.Switch(c, &enabled, "启用「"+entry.Name+"」", components.SwitchOptions{HideLabel: true, Compact: true}).Shrink(0)
			if enabled != entry.Enabled {
				switchRow.SetChanged().OnChange(func() { a.toggleCommandHotkey(entry.ID) })
			}
			more := components.IconButton(c, lucide.Ellipsis(), entry.Name+"的操作", components.IconButtonPlain).Shrink(0)
			components.MenuButton(c, more, func(m *components.Menu) {
				if m.Item("编辑").Disabled(a.editingHotkey != nil).Chosen() {
					a.editCommandHotkey(entry.ID)
				}
				if builtIn {
					if m.Item("恢复默认").Chosen() {
						a.resetBuiltInHotkey(entry.ID)
					}
				} else if m.Item("删除").Chosen() {
					a.deleteCommandHotkey(entry.ID)
				}
			})
		})
		if problem := a.commandProblems[entry.ID]; problem != "" {
			components.Text(c, problem).FontSize(design.FontHint).TextColor(t.Danger).Wrap()
		}
	})
}

func (a *application) commandHotkeyEditor(c *ui.Context, draft *config.CommandHotkey) {
	t := c.Theme()
	ui.Column(c).Key(draft.ID+"-editor").FillWidth().MinWidth(0).Padding(design.SpaceM, 0).Children(func() {
		title := "编辑快捷键"
		if a.editingNewHotkey {
			title = "新建快捷键"
		}
		ui.Column(c).FillWidth().MinWidth(0).Padding(design.SpaceM).Gap(design.SpaceM).Radius(design.RadiusControl).
			Background(t.Accent.Alpha(0.04)).Border(1, t.Border).Children(func() {
			components.Text(c, title).FontSize(design.FontBody).Bold()
			ui.Column(c).FillWidth().Gap(design.SpaceXS).Children(func() {
				components.Text(c, "名称").FontSize(design.FontHint).TextColor(t.TextMuted)
				components.TextBox(c, &draft.Name, components.TextBoxOptions{}).Label("名称").Placeholder("例如：Windows 终端").FillWidth().MinWidth(0)
			})
			if !config.IsNativeCommandHotkey(draft.ID) {
				ui.Column(c).FillWidth().Gap(design.SpaceXS).Children(func() {
					components.Text(c, "程序或命令").FontSize(design.FontHint).TextColor(t.TextMuted)
					components.TextBox(c, &draft.Command, components.TextBoxOptions{}).Label("程序或命令").Placeholder("例如：wt -w 0 -F").FillWidth().MinWidth(0)
				})
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceS).Children(func() {
				components.Text(c, "快捷键").FontSize(design.FontHint).TextColor(t.TextMuted).Grow(1)
				shortcutEditButton(c, draft.Key, a.recordingHotkey == draft.ID).OnClick(func() {
					a.recording = 0
					a.recordingHotkey = draft.ID
				})
			})
			if problem := a.commandProblems[draft.ID]; problem != "" {
				components.Text(c, problem).FontSize(design.FontHint).TextColor(t.Danger).Wrap()
			}
			ui.Row(c).FillWidth().Gap(design.SpaceS).Children(func() {
				ui.Spacer(c)
				components.Button(c, "取消", components.ButtonGhost).OnClick(a.cancelCommandHotkeyEdit)
				components.Button(c, "保存", components.ButtonPrimary).OnClick(a.saveCommandHotkeyDraft)
			})
		})
	})
}

func (a *application) addCommandHotkey() {
	a.editingHotkey = &config.CommandHotkey{ID: fmt.Sprintf("custom-%d", time.Now().UnixNano()), Name: "新快捷键", Enabled: true}
	a.editingNewHotkey = true
	if a.settings != nil {
		a.settings.Invalidate()
	}
}

func (a *application) editCommandHotkey(id string) {
	for _, entry := range a.preferences.CommandHotkeys {
		if entry.ID == id {
			draft := entry
			a.editingHotkey = &draft
			a.editingNewHotkey = false
			a.recordingHotkey = ""
			if a.settings != nil {
				a.settings.Invalidate()
			}
			return
		}
	}
}

func (a *application) cancelCommandHotkeyEdit() {
	a.recordingHotkey = ""
	a.editingHotkey = nil
	a.editingNewHotkey = false
	if a.settings != nil {
		a.settings.Invalidate()
	}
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
	if a.settings != nil {
		a.settings.Invalidate()
	}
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
			a.settings.Invalidate()
		}
		return
	}
	if entry.Enabled && a.shortcutConflict(entry.Key, -1, entry.ID) {
		a.commandProblems[entry.ID] = "此快捷键已用于其他功能或命令。"
		if a.settings != nil {
			a.settings.Invalidate()
		}
		return
	}
	if err := a.applyCommandHotkey(entry); err != nil {
		a.commandProblems[entry.ID] = "无法应用快捷键：" + err.Error()
		if a.settings != nil {
			a.settings.Invalidate()
		}
		return
	}
	delete(a.commandProblems, entry.ID)
	a.editingHotkey = nil
	a.editingNewHotkey = false
	a.recordingHotkey = ""
	a.toastMessage, a.toastKind = "快捷键已保存", "success"
	if a.settings != nil {
		a.settings.Invalidate()
	}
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
		session.toolbar.Invalidate()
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
				a.settings.Invalidate()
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
	if a.settings != nil {
		a.settings.Invalidate()
	}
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
	if a.settings != nil {
		a.settings.Invalidate()
	}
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

func (a *application) settingsCategories(c *ui.Context) []components.SettingsCategory {
	return []components.SettingsCategory{
		{ID: categoryGeneral, Title: "常规", Icon: lucide.Settings(), Groups: []components.SettingsGroup{
			{ID: "startup", Title: "启动", Items: []components.SettingsItem{
				{ID: "startup", Title: "开机启动", Description: "登录 Windows 后自动启动", Keywords: []string{"启动", "startup", "自启"},
					Build: func(c *ui.Context) { a.settingSwitch(c, a.preferences.Startup, "开机启动", a.updateStartup) }},
			}},
			{ID: "shortcuts", Title: "快捷键", Items: []components.SettingsItem{
				{ID: "shortcut-launcher", Title: "快速运行", Description: "唤起搜索窗口", Keywords: []string{"快捷键", "热键", "搜索"},
					Build: func(c *ui.Context) {
						ui.Row(c).Shrink(0).Gap(design.SpaceS).AlignItems(ui.Center).Children(func() {
							design.Keycap(c, a.preferences.Features[0].Key)
							components.Button(c, "管理", components.ButtonGhost).Label("管理快捷键").OnClick(func() { a.openCategory(categoryHotkeys) })
						})
					}},
				{ID: "shortcut-capture", Title: "截图贴图", Description: "框选屏幕", Keywords: []string{"快捷键", "热键", "截图"},
					Build: func(c *ui.Context) {
						ui.Row(c).Shrink(0).Gap(design.SpaceS).AlignItems(ui.Center).Children(func() {
							design.Keycap(c, a.preferences.Features[1].Key)
							components.Button(c, "管理", components.ButtonGhost).Label("管理快捷键").OnClick(func() { a.openCategory(categoryHotkeys) })
						})
					}},
				{ID: "shortcut-pin", Title: "贴图", Description: "贴出截图选区或剪贴板中的图片", Keywords: []string{"快捷键", "热键", "贴图", "pin"},
					Build: func(c *ui.Context) {
						ui.Row(c).Shrink(0).Gap(design.SpaceS).AlignItems(ui.Center).Children(func() {
							key := "F2"
							if entry, ok := a.commandHotkeyEntry(config.PinImageHotkeyID); ok {
								key = entry.Key
							}
							design.Keycap(c, key)
							components.Button(c, "管理", components.ButtonGhost).Label("管理快捷键").OnClick(func() { a.openCategory(categoryHotkeys) })
						})
					}},
			}},
			{ID: "application", Title: "应用", Items: []components.SettingsItem{
				{ID: "quit", Title: "退出 WinBox", Description: "关闭窗口并退出托盘程序", Keywords: []string{"退出", "关闭程序", "quit", "exit"},
					Build: func(c *ui.Context) {
						components.Button(c, "退出程序", components.ButtonSecondary).OnClick(func() { mygo.App.Quit() })
					}},
			}},
		}},
		{ID: categoryLauncher, Title: "快速运行", Icon: lucide.Search(), Groups: []components.SettingsGroup{
			{ID: "launcher", Title: "", Items: []components.SettingsItem{
				{ID: "enabled", Title: "启用", Description: "按快捷键搜索应用、网址或本地路径", Keywords: []string{"启用", "开关"},
					Build: func(c *ui.Context) { a.featureSwitch(c, 0) }},
			}},
			{ID: "sources", Title: "搜索源", Items: []components.SettingsItem{
				{ID: "start-menu", Title: "开始菜单应用", Description: "开始菜单里的 .lnk 快捷方式", Keywords: []string{"搜索源", "开始菜单", "应用", "start"}, Leading: settingLeadingIcon(lucide.PanelsTopLeft),
					Build: func(c *ui.Context) {
						a.settingSwitch(c, a.preferences.Search.StartMenu, "开始菜单应用", func(v bool) {
							next := a.preferences
							next.Search.StartMenu = v
							a.applySearch(next)
						})
					}},
				{ID: "desktop", Title: "桌面快捷方式", Description: "个人和公共桌面顶层的 .lnk 快捷方式", Keywords: []string{"搜索源", "桌面", "desktop", "快捷方式"}, Leading: settingLeadingIcon(lucide.Monitor),
					Build: func(c *ui.Context) {
						a.settingSwitch(c, a.preferences.Search.Desktop, "桌面快捷方式", func(v bool) {
							next := a.preferences
							next.Search.Desktop = v
							a.applySearch(next)
						})
					}},
				{ID: "uwp", Title: "打包应用", Description: "索引 Windows 中已注册的打包应用", Keywords: []string{"搜索源", "uwp", "商店", "packaged", "打包应用"}, Leading: settingLeadingIcon(lucide.Boxes),
					Build: func(c *ui.Context) {
						a.settingSwitch(c, a.preferences.Search.UWP, "打包应用", func(v bool) {
							next := a.preferences
							next.Search.UWP = v
							a.applySearch(next)
						})
					}},
				{ID: "url", Title: "网址", Description: "输入完整网址时直接打开", Keywords: []string{"搜索源", "网址", "url", "http"}, Leading: settingLeadingIcon(lucide.Globe),
					Build: func(c *ui.Context) {
						a.settingSwitch(c, a.preferences.Search.URL, "网址", func(v bool) {
							next := a.preferences
							next.Search.URL = v
							a.applySearch(next)
						})
					}},
				{ID: "path", Title: "本地路径", Description: "输入绝对路径时直接打开", Keywords: []string{"搜索源", "路径", "path", "文件夹"}, Leading: settingLeadingIcon(lucide.Folder),
					Build: func(c *ui.Context) {
						a.settingSwitch(c, a.preferences.Search.Path, "本地路径", func(v bool) {
							next := a.preferences
							next.Search.Path = v
							a.applySearch(next)
						})
					}},
				{ID: "history", Title: "最近使用排序", Description: "同分结果按最近打开的时间排序", Keywords: []string{"搜索源", "最近", "历史", "排序"}, Leading: settingLeadingIcon(lucide.Clock3),
					Build: func(c *ui.Context) {
						a.settingSwitch(c, a.preferences.Search.History, "最近使用排序", func(v bool) {
							next := a.preferences
							next.Search.History = v
							a.applySearch(next)
						})
					}},
				{ID: "everything-source", Title: "Everything 文件", Description: "在全盘文件中搜索；需先在「文件搜索」页下载并启动", Keywords: []string{"搜索源", "everything", "文件", "全盘", "es"}, Leading: settingLeadingIcon(lucide.FileSearch),
					Build: func(c *ui.Context) {
						a.settingSwitch(c, a.preferences.Everything.Enabled, "Everything 文件", func(v bool) {
							a.updateFileOptions(func(o *config.EverythingOptions) { o.Enabled = v })
						})
					}},
			}},
			{ID: "results", Title: "结果", Items: []components.SettingsItem{
				{ID: "limit", Title: "结果数量", Description: "搜索窗口最多显示几条", Keywords: []string{"结果", "数量", "条数"},
					Build: func(c *ui.Context) { a.limitSelect(c) }},
				{ID: "refresh-period", Title: "自动刷新周期", Description: "应用列表每 " + config.AppRefreshLabel(a.preferences.AppRefreshSeconds) + " 自动更新", Keywords: []string{"刷新", "周期", "自动", "应用列表", "缓存", "秒", "分钟"},
					Build: func(c *ui.Context) { a.refreshPeriodSelect(c) }},
				{ID: "details", Title: "结果详情", Description: "在每条搜索结果下方显示其所在路径", Keywords: []string{"详情", "副标题", "路径", "位置"},
					Build: func(c *ui.Context) {
						a.settingSwitch(c, !a.preferences.HideResultDetails, "显示结果详情", a.updateResultDetails)
					}},
				{ID: "refresh", Title: "应用列表", Description: a.cacheLabel(), Keywords: []string{"刷新", "索引", "应用列表", "缓存"},
					Build: func(c *ui.Context) {
						components.Button(c, "刷新", components.ButtonSecondary).Label("刷新应用列表").OnClick(func() {
							a.launcher.refresh(true)
							a.toastMessage, a.toastKind = "正在刷新应用列表", "success"
							a.settings.Invalidate()
						})
					}},
			}},
		}},
		{ID: categoryFiles, Title: "文件搜索", Icon: lucide.FileSearch(), Groups: a.fileSettingsGroups(c)},
		{ID: categoryTray, Title: "托盘菜单", Icon: lucide.LayoutGrid(), Groups: a.traySettingsGroups()},
		{ID: categoryApps, Title: "应用列表", Icon: lucide.Package(), Groups: a.appListSettingsGroups()},
		{ID: categoryCapture, Title: "截图贴图", Icon: lucide.Crop(), Groups: []components.SettingsGroup{
			{ID: "capture", Title: "", Items: []components.SettingsItem{
				{ID: "enabled", Title: "启用", Description: "按快捷键框选屏幕，复制或贴到窗口上方", Keywords: []string{"启用", "开关"},
					Build: func(c *ui.Context) { a.featureSwitch(c, 1) }},
				{ID: "magnifier", Title: "放大镜", Description: "框选时在光标旁显示放大视图", Keywords: []string{"放大镜", "magnifier"},
					Build: func(c *ui.Context) { a.settingSwitch(c, a.preferences.Magnifier, "放大镜", a.updateMagnifier) }},
				{ID: "smart-selection", Title: "智能选中元素", Description: "区域截图时高亮光标下的窗口或原生控件，单击选取", Keywords: []string{"智能", "窗口", "元素", "区域截图"},
					Build: func(c *ui.Context) {
						a.settingSwitch(c, !a.preferences.DisableSmartSelection, "智能选中元素", a.updateSmartSelection)
					}},
			}},
			{ID: "annotate", Title: "标注", Items: []components.SettingsItem{
				{ID: "annotate-color", Title: "默认颜色", Description: "标注工具的初始颜色", Keywords: []string{"标注", "颜色", "默认", "红", "黄", "蓝", "白"},
					Build: func(c *ui.Context) { a.annotateColorSelect(c) }},
				{ID: "annotate-stroke", Title: "默认粗细", Description: "标注工具的初始粗细", Keywords: []string{"标注", "粗细", "默认", "细", "中", "粗"},
					Build: func(c *ui.Context) { a.annotateStrokeSelect(c) }},
			}},
			{ID: "pin", Title: "贴图", Items: []components.SettingsItem{
				{ID: "pin-reset", Title: "双击还原基准", Description: "双击贴图时把缩放还原到哪个基准", Keywords: []string{"贴图", "双击", "还原", "缩放", "基准"},
					Build: func(c *ui.Context) { a.pinResetSelect(c) }},
			}},
		}},
		{ID: categoryHotkeys, Title: "快捷键管理", Icon: lucide.Keyboard(), Groups: []components.SettingsGroup{
			{ID: "hints", Items: []components.SettingsItem{
				{ID: "shortcut-hints", Title: "快捷键提示", Description: "触发 WinBox 全局快捷键时，在屏幕底部显示按键和动作名称", Keywords: []string{"快捷键", "热键", "提示", "键帽"}, Leading: settingLeadingIcon(lucide.Keyboard),
					Build: func(c *ui.Context) {
						a.settingSwitch(c, !a.preferences.HideShortcutHints, "快捷键提示", a.updateShortcutHints)
					}},
			}},
			{ID: "features", Title: "WinBox 功能", Items: []components.SettingsItem{
				{ID: "launcher", Title: "快速运行", Description: "唤起应用搜索窗口", Keywords: []string{"快捷键", "热键", "快速运行", "launcher"}, Leading: settingLeadingIcon(lucide.Search), Build: func(c *ui.Context) { a.featureShortcut(c, 0) }},
				{ID: "capture", Title: "截图贴图", Description: "开始屏幕框选", Keywords: []string{"快捷键", "热键", "截图", "capture"}, Leading: settingLeadingIcon(lucide.Scan), Build: func(c *ui.Context) { a.featureShortcut(c, 1) }},
				{ID: "pin", Title: "贴图", Description: "贴出截图选区或剪贴板中的图片", Keywords: []string{"快捷键", "热键", "贴图", "pin"}, Leading: settingLeadingIcon(lucide.Pin), Build: func(c *ui.Context) { a.pinShortcut(c) }},
			}},
			{ID: "commands", Title: "程序与命令", Items: []components.SettingsItem{
				{ID: "command-hotkeys", Title: "快捷键列表", Description: "使用全局快捷键启动程序或命令", Keywords: []string{"命令", "程序", "终端", "自定义快捷键", "wt"}, Content: func(c *ui.Context) { a.commandHotkeysView(c) }},
			}},
		}},
		{ID: categoryAbout, Title: "关于与更新", Icon: lucide.Info(), Groups: []components.SettingsGroup{
			{ID: "about", Title: "", Items: []components.SettingsItem{
				{ID: "version", Title: "WinBox " + appVersion, Description: "纯 Go 与 Onevra", Keywords: []string{"版本", "关于"},
					Build: func(c *ui.Context) {
						components.Button(c, "检查更新…", components.ButtonSecondary).OnClick(func() { a.checkUpdates(true) })
					}},
				{ID: "auto-update", Title: "自动检查更新", Description: lastCheckLabel(a.preferences.LastCheck), Keywords: []string{"更新", "自动", "版本"},
					Build: func(c *ui.Context) {
						a.settingSwitch(c, a.preferences.AutoUpdate, "自动检查更新", a.updateAutoUpdate)
					}},
			}},
		}},
	}
}

// openCategory jumps to another page, so a summary row can point at the place
// its control lives.
func (a *application) openCategory(id string) {
	a.settingsState.Category = id
	a.settingsState.Query = ""
	if a.settings != nil {
		a.settings.Invalidate()
	}
	if id == categoryFiles {
		a.refreshFileSearchStatus()
	}
}

func (a *application) settingSwitch(c *ui.Context, enabled bool, label string, update func(bool)) {
	value := enabled
	row := components.Switch(c, &value, label, components.SwitchOptions{HideLabel: true})
	if value != enabled {
		row.SetChanged().OnChange(func() { update(value) })
	}
}

func settingLeadingIcon(icon func() *ui.SVG) func(*ui.Context) {
	return func(c *ui.Context) {
		components.Icon(c, icon).Size(18, 18).TextColor(c.Theme().Accent)
	}
}

func (a *application) featureSwitch(c *ui.Context, index int) {
	entry := a.preferences.Features[index]
	value := entry.Enabled
	row := components.Switch(c, &value, "启用", components.SwitchOptions{HideLabel: true})
	if value != entry.Enabled {
		row.SetChanged().OnChange(func() {
			entry.Enabled = value
			a.updateFeature(index, entry)
		})
	}
}

func (a *application) featureShortcut(c *ui.Context, index int) {
	entry := a.preferences.Features[index]
	ui.Column(c).Shrink(0).MaxWidth(180).AlignItems(ui.End).Gap(design.SpaceXS).Children(func() {
		ui.Row(c).Gap(design.SpaceXS).AlignItems(ui.Center).Children(func() {
			shortcutEditButton(c, entry.Key, a.recording == index+1).OnClick(func() {
				a.recordingHotkey = ""
				a.recording = index + 1
			})
			components.IconButton(c, lucide.RotateCcw(), "恢复默认快捷键", components.IconButtonPlain).OnClick(func() { a.resetFeature(index) })
		})
		if problem := a.problems[index]; problem != "" {
			components.Text(c, problem).FontSize(design.FontHint).TextColor(c.Theme().Danger).Wrap()
		}
	})
}

func (a *application) pinShortcut(c *ui.Context) {
	entry, ok := a.commandHotkeyEntry(config.PinImageHotkeyID)
	if !ok {
		return
	}
	ui.Column(c).Shrink(0).MaxWidth(180).AlignItems(ui.End).Gap(design.SpaceXS).Children(func() {
		ui.Row(c).Gap(design.SpaceXS).AlignItems(ui.Center).Children(func() {
			shortcutEditButton(c, entry.Key, a.recordingHotkey == entry.ID).OnClick(func() {
				draft := entry
				a.editingHotkey = &draft
				a.editingNewHotkey = false
				a.recording = 0
				a.recordingHotkey = entry.ID
				if a.settings != nil {
					a.settings.Invalidate()
				}
			})
			components.IconButton(c, lucide.RotateCcw(), "恢复默认快捷键", components.IconButtonPlain).OnClick(func() { a.resetBuiltInHotkey(entry.ID) })
		})
		if problem := a.commandProblems[entry.ID]; problem != "" {
			components.Text(c, problem).FontSize(design.FontHint).TextColor(c.Theme().Danger).Wrap()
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

func shortcutEditButton(c *ui.Context, key string, recording bool) ui.Element {
	label, accessibleName := key, "修改快捷键，当前为 "+key
	switch {
	case recording:
		label, accessibleName = "请按键…", "等待录入快捷键，按 Esc 取消"
	case key == "":
		label, accessibleName = "录入…", "录入快捷键"
	}
	button := components.Button(c, "", components.ButtonOutline).Label(accessibleName).
		MinHeight(design.KeycapHeight+design.SpaceS).MinWidth(design.KeycapMinWidth+design.SpaceS).
		Padding(0, design.SpaceS).Radius(design.RadiusControl).Center()
	if recording {
		t := c.Theme()
		button.Background(t.Accent.Alpha(0.08)).Border(1, t.Accent)
	}
	button.Children(func() {
		components.Text(c, label).FontSize(design.FontKeycap).SingleLine()
	})
	return button
}

func (a *application) limitSelect(c *ui.Context) {
	limit := a.preferences.Search.Limit
	sel := components.Select(c, &limit)
	sel.Trigger.Label("结果数量").Children(func() {
		components.Text(c, fmt.Sprintf("%d 条", limit)).SingleLine()
	})
	sel.Popup(func(panel ui.Element) {
		for _, choice := range config.LimitChoices {
			item := sel.Item(choice)
			item.Children(func() {
				components.Text(c, fmt.Sprintf("%d 条", choice)).SingleLine()
			})
		}
	})
	if sel.Trigger.Changed() && limit != a.preferences.Search.Limit {
		next := a.preferences
		next.Search.Limit = limit
		a.applySearch(next)
	}
}

func (a *application) refreshPeriodSelect(c *ui.Context) {
	seconds := config.NormalizeAppRefreshSeconds(a.preferences.AppRefreshSeconds)
	sel := components.Select(c, &seconds)
	sel.Trigger.Label("自动刷新周期").Children(func() {
		components.Text(c, "每 "+config.AppRefreshLabel(seconds)).SingleLine()
	})
	sel.Popup(func(panel ui.Element) {
		for _, choice := range config.AppRefreshChoices {
			item := sel.Item(choice)
			item.Children(func() {
				components.Text(c, "每 "+config.AppRefreshLabel(choice)).SingleLine()
			})
		}
	})
	if sel.Trigger.Changed() && seconds != a.preferences.AppRefreshSeconds {
		next := a.preferences
		next.AppRefreshSeconds = seconds
		a.updateAppRefreshSeconds(next)
	}
}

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
	if a.settings != nil {
		a.settings.Invalidate()
	}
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
	if a.settings != nil {
		a.settings.Invalidate()
	}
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
	if a.settings != nil {
		a.settings.Invalidate()
	}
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
	if a.settings != nil {
		a.settings.Invalidate()
	}
	if a.launcher.window != nil {
		a.launcher.window.Invalidate()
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

func (a *application) recordShortcut(key string) {
	i := a.recording - 1
	a.recording = 0
	entry := a.preferences.Features[i]
	entry.Key = key
	a.updateFeature(i, entry)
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
	if len(parts) == 0 {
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
	if a.settings != nil {
		a.settings.Invalidate()
	}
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
	if a.settings != nil {
		a.settings.Invalidate()
	}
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
	if a.settings != nil {
		a.settings.Invalidate()
	}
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
	if a.settings != nil {
		a.settings.Invalidate()
	}
}
