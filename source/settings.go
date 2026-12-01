package main

import (
	"fmt"
	"strconv"
	"strings"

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
)

// Settings category IDs stay stable so the selected page survives rebuilds.
const (
	categoryGeneral  = "general"
	categoryLauncher = "launcher"
	categoryCapture  = "capture"
	categoryAbout    = "about"
)

type settingsViewState struct {
	Category, SidebarSelected, Query string
	SidebarCollapsed                 bool
	SearchHandle                     ui.Handle
	LimitSelect                      form.SelectState
	Scroll                           ui.ScrollState
	Toast                            overlay.ToastState
	Handles                          map[string]*ui.Handle
}

type settingsCategory struct {
	ID, Title string
	Icon      *ui.SVG
	Groups    []settingsGroup
}

type settingsGroup struct {
	ID, Title string
	Items     []settingsItem
}

type settingsItem struct {
	ID, Title, Description string
	Keywords               []string
	Control                *ui.Handle
	Build                  func(*ui.Context)
}

type settingsMatch struct{ category, group, item int }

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
		a.settings.OnClosed(func() { a.settings = nil; a.recording = 0 })
		a.settings.OnBlur(func() { a.recording = 0 })
	}
	a.settings.Show()
	a.settings.Focus()
}

func (a *application) settingsView(c *ui.Context) {
	design.ApplyVibrant(c)
	categories := a.settingsCategories()
	if strings.TrimSpace(a.settingsState.Query) != "" {
		a.settingsState.SidebarSelected = ""
	} else if a.settingsState.SidebarSelected == "" {
		a.settingsState.SidebarSelected = a.settingsCategory(categories)
	}
	root := ui.Row(c).Fill()
	root.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind != ui.InputKeyDown || a.recording == 0 {
			return
		}
		if ev.Key == ui.KeyEscape {
			a.recording = 0
			return
		}
		key := shortcutText(ev.Key, ev.Mods)
		if key != "" {
			a.recordShortcut(key)
		}
	})
	root.Children(func() {
		mygoui.Sidebar(c, mygoui.SidebarOptions{
			Selected: &a.settingsState.SidebarSelected, Collapsed: &a.settingsState.SidebarCollapsed,
			Width: 216, Label: "设置导航", ToggleLabel: "折叠设置导航",
			Groups: []mygoui.SidebarGroupOptions{{Items: []mygoui.SidebarItemOptions{
				{ID: categoryGeneral, Label: "常规", Icon: lucide.Settings()},
				{ID: categoryLauncher, Label: "快速运行", Icon: lucide.Search()},
				{ID: categoryCapture, Label: "截图贴图", Icon: lucide.Crop()},
				{ID: categoryAbout, Label: "关于与更新", Icon: lucide.Info()},
			}}},
			Header: func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(theme.Space(2)).Padding(theme.Space(1)).Children(func() {
					if icon := appIconBitmap(); icon != nil {
						mygoui.Image(c, mygoui.ImageOptions{Source: icon, Label: "WinBox", Width: 20, Height: 20, Radius: 5})
					}
					mygoui.Typography(c, "WinBox", mygoui.TypographyOptions{Type: theme.TypeBody, Weight: theme.WeightSemibold})
				})
			},
			Footer: func() {
				mygoui.Typography(c, "Windows 托盘工具", mygoui.TypographyOptions{Type: theme.TypeBodySM, Muted: true})
			},
			OnSelect: func(id string) { a.openCategory(id) },
		})
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).FillHeight().Children(func() {
			a.settingsContent(c, categories)
		})
	})
	if a.toastMessage != "" {
		variant := overlay.ToastSuccess
		if a.toastKind == "danger" {
			variant = overlay.ToastDanger
		}
		overlay.Toast(c, &a.settingsState.Toast, overlay.ToastOptions{Title: a.toastMessage, Variant: variant})
		a.toastMessage, a.toastKind = "", ""
	}
	a.settingsState.Toast.View(c)
}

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

func (a *application) settingsContent(c *ui.Context, categories []settingsCategory) {
	query := strings.TrimSpace(a.settingsState.Query)
	selected := a.settingsCategory(categories)
	title := "搜索结果"
	if query == "" {
		for _, category := range categories {
			if category.ID == selected {
				title = category.Title
				break
			}
		}
	}
	header := ui.Row(c).FillWidth().Shrink(0).Height(64).AlignItems(ui.Center).
		Padding(0, theme.Space(4)).Gap(theme.Space(3))
	header.Children(func() {
		mygoui.Heading(c, 5, title)
		search := form.Input(c, &a.settingsState.Query, form.InputOptions{
			AriaLabel: "搜索设置", Placeholder: "搜索设置", FullWidth: true,
			OnChange: func() {
				if strings.TrimSpace(a.settingsState.Query) == "" {
					a.settingsState.SidebarSelected = a.settingsCategory(categories)
				} else {
					a.settingsState.SidebarSelected = ""
				}
			},
		}).FillWidth().Grow(1).MinWidth(theme.Scale(c, 100)).Bind(&a.settingsState.SearchHandle)
		_ = search
		design.IconButton(c, lucide.X(), "关闭设置", func() {
			if a.settings != nil {
				a.settings.Close()
			}
		})
	})
	header.DragWindow()
	ui.Box(c).FillWidth().Height(theme.Hairline).Shrink(0).Background(theme.Colors(c).Border)
	mygoui.ScrollArea(c, &a.settingsState.Scroll, mygoui.ScrollAreaOptions{
		Axis: mygoui.ScrollVertical, Label: "设置内容",
	}, func() {
		ui.Column(c).FillWidth().MinWidth(0).Padding(theme.Space(5)).Gap(theme.Space(5)).Children(func() {
			if query != "" {
				a.settingsResults(c, categories, query)
				return
			}
			for _, category := range categories {
				if category.ID == selected {
					a.settingsGroups(c, category.Groups)
					return
				}
			}
		})
	}).Grow(1).MinHeight(0)
}

func (a *application) settingsResults(c *ui.Context, categories []settingsCategory, query string) {
	matches := settingsSearch(categories, query)
	if len(matches) == 0 {
		design.StateBlock(c, lucide.SearchX, "没有匹配的设置", "换个关键词试试")
		return
	}
	byCategory := make(map[int]map[int][]settingsItem)
	for _, match := range matches {
		if byCategory[match.category] == nil {
			byCategory[match.category] = make(map[int][]settingsItem)
		}
		category := categories[match.category]
		byCategory[match.category][match.group] = append(byCategory[match.category][match.group], category.Groups[match.group].Items[match.item])
	}
	for ci, category := range categories {
		groups := byCategory[ci]
		if len(groups) == 0 {
			continue
		}
		a.settingsSection(c, category.Title, func() {
			for gi, group := range category.Groups {
				items := groups[gi]
				if len(items) == 0 {
					continue
				}
				a.settingsGroup(c, settingsGroup{ID: group.ID, Title: group.Title, Items: items})
			}
		})
	}
}

func settingsSearch(categories []settingsCategory, query string) []settingsMatch {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return nil
	}
	var matches []settingsMatch
	for ci, category := range categories {
		for gi, group := range category.Groups {
			for ii, item := range group.Items {
				fields := []string{category.Title, group.Title, item.Title, item.Description}
				fields = append(fields, item.Keywords...)
				for _, field := range fields {
					if strings.Contains(strings.ToLower(field), query) {
						matches = append(matches, settingsMatch{category: ci, group: gi, item: ii})
						break
					}
				}
			}
		}
	}
	return matches
}

func (a *application) settingsGroups(c *ui.Context, groups []settingsGroup) {
	for _, group := range groups {
		a.settingsGroup(c, group)
	}
}

func (a *application) settingsSection(c *ui.Context, title string, body func()) {
	ui.Column(c).FillWidth().Gap(theme.Space(3)).Children(func() {
		mygoui.Heading(c, 5, title)
		body()
	})
}

func (a *application) settingsGroup(c *ui.Context, group settingsGroup) {
	rows := make([]mygoui.SettingsRow, 0, len(group.Items))
	for _, item := range group.Items {
		current := item
		rows = append(rows, mygoui.SettingsRow{
			Title: current.Title, Subtitle: current.Description, Control: current.Control,
			Trailing: func() {
				if current.Build != nil {
					current.Build(c)
				}
			},
		})
	}
	c.Key("settings-" + group.ID)
	mygoui.SettingsGroup(c, mygoui.SettingsGroupOptions{Title: group.Title, Rows: rows}).FillWidth()
}

func (a *application) settingsCategories() []settingsCategory {
	return []settingsCategory{
		{ID: categoryGeneral, Title: "常规", Icon: lucide.Settings(), Groups: []settingsGroup{
			{ID: "startup", Title: "启动", Items: []settingsItem{
				{ID: "startup", Title: "开机启动", Description: "登录 Windows 后自动启动", Keywords: []string{"启动", "startup", "自启"}, Control: a.settingHandle("startup"),
					Build: func(c *ui.Context) {
						a.settingSwitch(c, a.preferences.Startup, a.updateStartup, a.settingHandle("startup"), a.startupProblem)
					}},
			}},
			{ID: "shortcuts", Title: "快捷键", Items: []settingsItem{
				{ID: "shortcut-launcher", Title: "快速运行", Description: "唤起搜索窗口", Keywords: []string{"快捷键", "热键", "搜索"}, Build: func(c *ui.Context) {
					ui.Row(c).Shrink(0).Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
						design.Keycap(c, a.preferences.Features[0].Key)
						mygoui.Button(c, mygoui.ButtonOptions{Label: "修改", Variant: mygoui.ButtonGhost, OnClick: func() { a.openCategory(categoryLauncher) }})
					})
				}},
				{ID: "shortcut-capture", Title: "截图贴图", Description: "框选屏幕", Keywords: []string{"快捷键", "热键", "截图"}, Build: func(c *ui.Context) {
					ui.Row(c).Shrink(0).Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
						design.Keycap(c, a.preferences.Features[1].Key)
						mygoui.Button(c, mygoui.ButtonOptions{Label: "修改", Variant: mygoui.ButtonGhost, OnClick: func() { a.openCategory(categoryCapture) }})
					})
				}},
			}},
			{ID: "application", Title: "应用", Items: []settingsItem{
				{ID: "quit", Title: "退出 WinBox", Description: "关闭窗口并退出托盘程序", Keywords: []string{"退出", "关闭程序", "quit", "exit"}, Build: func(c *ui.Context) {
					mygoui.Button(c, mygoui.ButtonOptions{Label: "退出程序", Variant: mygoui.ButtonSecondary, OnClick: func() { mygo.App.Quit() }})
				}},
			}},
		}},
		{ID: categoryLauncher, Title: "快速运行", Icon: lucide.Search(), Groups: []settingsGroup{
			{ID: "launcher", Items: []settingsItem{
				{ID: "enabled", Title: "启用", Description: "按快捷键搜索应用、网址或本地路径", Keywords: []string{"启用", "开关"}, Control: a.settingHandle("feature-0"), Build: func(c *ui.Context) { a.featureSwitch(c, 0) }},
				{ID: "shortcut", Title: "快捷键", Description: "点击后按下新组合，Esc 取消", Keywords: []string{"快捷键", "热键"}, Build: func(c *ui.Context) { a.featureShortcut(c, 0) }},
			}},
			{ID: "sources", Title: "搜索源", Items: []settingsItem{
				{ID: "start-menu", Title: "开始菜单应用", Description: "开始菜单里的 .lnk 快捷方式", Keywords: []string{"搜索源", "开始菜单", "应用", "start"}, Control: a.settingHandle("start-menu"), Build: func(c *ui.Context) {
					next := a.preferences
					a.settingSwitch(c, next.Search.StartMenu, func(v bool) { next.Search.StartMenu = v; a.applySearch(next) }, a.settingHandle("start-menu"), "")
				}},
				{ID: "uwp", Title: "打包应用", Description: "索引 Windows 中已注册的打包应用", Keywords: []string{"搜索源", "uwp", "商店", "packaged", "打包应用"}, Control: a.settingHandle("uwp"), Build: func(c *ui.Context) {
					next := a.preferences
					a.settingSwitch(c, next.Search.UWP, func(v bool) { next.Search.UWP = v; a.applySearch(next) }, a.settingHandle("uwp"), "")
				}},
				{ID: "url", Title: "网址", Description: "输入完整网址时直接打开", Keywords: []string{"搜索源", "网址", "url", "http"}, Control: a.settingHandle("url"), Build: func(c *ui.Context) {
					next := a.preferences
					a.settingSwitch(c, next.Search.URL, func(v bool) { next.Search.URL = v; a.applySearch(next) }, a.settingHandle("url"), "")
				}},
				{ID: "path", Title: "本地路径", Description: "输入绝对路径时直接打开", Keywords: []string{"搜索源", "路径", "path", "文件夹"}, Control: a.settingHandle("path"), Build: func(c *ui.Context) {
					next := a.preferences
					a.settingSwitch(c, next.Search.Path, func(v bool) { next.Search.Path = v; a.applySearch(next) }, a.settingHandle("path"), "")
				}},
				{ID: "history", Title: "最近使用排序", Description: "同分结果按最近打开的时间排序", Keywords: []string{"搜索源", "最近", "历史", "排序"}, Control: a.settingHandle("history"), Build: func(c *ui.Context) {
					next := a.preferences
					a.settingSwitch(c, next.Search.History, func(v bool) { next.Search.History = v; a.applySearch(next) }, a.settingHandle("history"), "")
				}},
			}},
			{ID: "results", Title: "结果", Items: []settingsItem{
				{ID: "limit", Title: "结果数量", Description: "搜索窗口最多显示几条", Keywords: []string{"结果", "数量", "条数"}, Control: &a.settingsState.LimitSelect.Trigger, Build: func(c *ui.Context) { a.limitSelect(c) }},
				{ID: "details", Title: "结果详情", Description: "在每条搜索结果下方显示其所在路径", Keywords: []string{"详情", "副标题", "路径", "位置"}, Control: a.settingHandle("details"), Build: func(c *ui.Context) {
					a.settingSwitch(c, !a.preferences.HideResultDetails, a.updateResultDetails, a.settingHandle("details"), "")
				}},
				{ID: "refresh", Title: "应用列表", Description: a.cacheLabel(), Keywords: []string{"刷新", "索引", "应用列表", "缓存"}, Build: func(c *ui.Context) {
					mygoui.Button(c, mygoui.ButtonOptions{Label: "刷新", Variant: mygoui.ButtonSecondary, OnClick: func() {
						a.launcher.refresh(true)
						a.toastMessage, a.toastKind = "正在刷新应用列表", "success"
						if a.settings != nil {
							a.settings.Invalidate()
						}
					}})
				}},
			}},
		}},
		{ID: categoryCapture, Title: "截图贴图", Icon: lucide.Crop(), Groups: []settingsGroup{
			{ID: "capture", Items: []settingsItem{
				{ID: "enabled", Title: "启用", Description: "按快捷键框选屏幕，复制或贴到窗口上方", Keywords: []string{"启用", "开关"}, Control: a.settingHandle("feature-1"), Build: func(c *ui.Context) { a.featureSwitch(c, 1) }},
				{ID: "shortcut", Title: "快捷键", Description: "点击后按下新组合，Esc 取消", Keywords: []string{"快捷键", "热键"}, Build: func(c *ui.Context) { a.featureShortcut(c, 1) }},
				{ID: "magnifier", Title: "放大镜", Description: "框选时在光标旁显示放大视图", Keywords: []string{"放大镜", "magnifier"}, Control: a.settingHandle("magnifier"), Build: func(c *ui.Context) {
					a.settingSwitch(c, a.preferences.Magnifier, a.updateMagnifier, a.settingHandle("magnifier"), "")
				}},
			}},
		}},
		{ID: categoryAbout, Title: "关于与更新", Icon: lucide.Info(), Groups: []settingsGroup{
			{ID: "about", Items: []settingsItem{
				{ID: "version", Title: "WinBox " + appVersion, Description: "纯 Go 与 MyGoUI", Keywords: []string{"版本", "关于"}, Build: func(c *ui.Context) {
					mygoui.Button(c, mygoui.ButtonOptions{Label: "检查更新…", Variant: mygoui.ButtonSecondary, OnClick: func() { a.checkUpdates(true) }})
				}},
				{ID: "auto-update", Title: "自动检查更新", Description: lastCheckLabel(a.preferences.LastCheck), Keywords: []string{"更新", "自动", "版本"}, Control: a.settingHandle("auto-update"), Build: func(c *ui.Context) {
					a.settingSwitch(c, a.preferences.AutoUpdate, a.updateAutoUpdate, a.settingHandle("auto-update"), "")
				}},
			}},
		}},
	}
}

func (a *application) settingHandle(id string) *ui.Handle {
	if a.settingsState.Handles == nil {
		a.settingsState.Handles = make(map[string]*ui.Handle)
	}
	handle := a.settingsState.Handles[id]
	if handle == nil {
		handle = &ui.Handle{}
		a.settingsState.Handles[id] = handle
	}
	return handle
}

func (a *application) openCategory(id string) {
	a.settingsState.Category = id
	a.settingsState.SidebarSelected = id
	a.settingsState.Query = ""
	if a.settings != nil {
		a.settings.Invalidate()
	}
}

func (a *application) settingSwitch(c *ui.Context, enabled bool, update func(bool), handle *ui.Handle, problem string) {
	value := enabled
	form.Switch(c, form.SwitchOptions{On: &value, Handle: handle, Error: problem, OnChange: update})
}

func (a *application) featureSwitch(c *ui.Context, index int) {
	entry := a.preferences.Features[index]
	value := entry.Enabled
	form.Switch(c, form.SwitchOptions{
		On: &value, Handle: a.settingHandle(fmt.Sprintf("feature-%d", index)),
		Error: a.problems[index],
		OnChange: func(enabled bool) {
			entry.Enabled = enabled
			a.updateFeature(index, entry)
		},
	})
}

func (a *application) featureShortcut(c *ui.Context, index int) {
	label := a.preferences.Features[index].Key
	if a.recording == index+1 {
		label = "按下组合键…"
	}
	ui.Row(c).Shrink(0).Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
		mygoui.Button(c, mygoui.ButtonOptions{Label: label, Variant: mygoui.ButtonSecondary, OnClick: func() { a.recording = index + 1 }})
		mygoui.Button(c, mygoui.ButtonOptions{Label: "恢复默认", Variant: mygoui.ButtonGhost, OnClick: func() { a.resetFeature(index) }})
	})
	problem := a.shortcutProblems[index]
	if problem == "" {
		problem = a.problems[index]
	}
	if problem != "" {
		mygoui.Alert(c, mygoui.AlertOptions{Title: "快捷键无法应用", Description: problem, Status: mygoui.ColorDanger, ShowIcon: true})
	}
}

func (a *application) limitSelect(c *ui.Context) {
	limit := a.preferences.Search.Limit
	selected := strconv.Itoa(limit)
	a.settingsState.LimitSelect.List.SelectedKey = selected
	items := make([]list.ListBoxItem, 0, len(config.LimitChoices))
	for _, choice := range config.LimitChoices {
		items = append(items, list.ListBoxItem{Key: strconv.Itoa(choice), Label: fmt.Sprintf("%d 条", choice)})
	}
	form.Select(c, form.SelectOptions{
		Label: "结果数量", Items: items, State: &a.settingsState.LimitSelect, FullWidth: true,
		OnChange: func(keys []string) {
			if len(keys) == 0 {
				return
			}
			value, err := strconv.Atoi(keys[0])
			if err != nil || value == a.preferences.Search.Limit {
				return
			}
			next := a.preferences
			next.Search.Limit = value
			a.applySearch(next)
		},
	})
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
	at := cacheFetchedAt(a.launcher.cachePath)
	if at.IsZero() || at.Unix() <= 0 {
		return "尚未读取，刷新后缓存 24 小时"
	}
	return "上次读取：" + at.Format("01-02 15:04")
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
	if i < 0 || i >= len(a.preferences.Features) {
		return
	}
	a.shortcutProblems[i] = ""
	if strings.EqualFold(key, a.preferences.Features[1-i].Key) {
		a.shortcutProblems[i] = "此快捷键已用于另一个功能。"
		if a.settings != nil {
			a.settings.Invalidate()
		}
		return
	}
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
	if strings.EqualFold(entry.Key, a.preferences.Features[1-i].Key) {
		a.problems[i] = "此快捷键已用于另一个功能。"
		return
	}
	next := a.preferences
	next.Features[i] = entry
	key := ""
	if entry.Enabled || entry.Key != a.preferences.Features[i].Key {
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
	a.shortcutProblems[i] = ""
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
