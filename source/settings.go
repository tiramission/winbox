package main

import (
	"fmt"
	"strings"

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
	categoryCapture  = "capture"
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
		a.settings.OnClosed(func() { a.settings = nil; a.recording = 0 })
		a.settings.OnBlur(func() { a.recording = 0 })
	}
	a.settings.Show()
	a.settings.Focus()
}

func (a *application) settingsView(c *ui.Context) {
	design.ApplyVibrant(c)
	root := ui.Column(c).Fill()
	root.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind != ui.InputKeyDown || a.recording == 0 {
			return
		}
		if ev.Key == ui.KeyEscape {
			a.recording = 0
			return
		}
		key := shortcutText(ev.Key, ev.Mods)
		if key == "" {
			return
		}
		a.recordShortcut(key)
	})
	root.Children(func() {
		a.brandBar(c)
		// The body takes what the brand bar leaves, not the whole window: a
		// Fill() here is 100% of the window and pushes the last row of every
		// page past the bottom edge, where no scroll can reach it.
		ui.Column(c).Grow(1).Shrink(1).MinHeight(0).Children(func() {
			a.settingsBody(c)
		})
	})
	if a.toastMessage != "" {
		c.AddToast(ui.Toast{Title: a.toastMessage, Type: a.toastKind})
		a.toastMessage, a.toastKind = "", ""
	}
	components.Toasts(c)
}

// settingsBody is the Onevra settings page: the sidebar, the search field
// and the rows of the selected category.
func (a *application) settingsBody(c *ui.Context) {
	components.Settings(c, &a.settingsState, a.settingsCategories(c), components.SettingsOptions{
		// The brand bar above names the window; this heading names the page
		// inside it, so it stays short.
		Title:             "设置",
		SearchLabel:       "搜索设置",
		SearchPlaceholder: "搜索设置",
		CategoryLabel:     "设置分类",
		ResultsTitle:      "搜索结果",
		EmptyText:         "没有匹配的设置",
	}).Fill()
}

// brandBar is the title row every WinBox window shares: the application mark,
// the product name, and a close button. It drags the window.
func (a *application) brandBar(c *ui.Context) {
	t := c.Theme()
	bar := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceS)
	bar.Padding(design.SpaceL, design.SpaceM, design.SpaceM, design.SpaceM)
	bar.Children(func() {
		if icon := appIconBitmap(); icon != nil {
			components.Image(c, icon).Size(20, 20).Radius(5)
		}
		components.Text(c, "WinBox").FontSize(design.FontBody).Bold().TextColor(t.Text)
		ui.Spacer(c)
		components.IconButton(c, lucide.X(), "关闭", components.IconButtonCompact).OnClick(func() { a.settings.Close() })
	})
	bar.DragWindow()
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
						ui.Row(c).FillWidth().Gap(design.SpaceS).AlignItems(ui.Center).Children(func() {
							ui.Spacer(c)
							design.Keycap(c, a.preferences.Features[0].Key)
							components.Button(c, "修改", components.ButtonGhost).Label("修改快速运行快捷键").OnClick(func() { a.openCategory(categoryLauncher) })
						})
					}},
				{ID: "shortcut-capture", Title: "截图贴图", Description: "框选屏幕", Keywords: []string{"快捷键", "热键", "截图"},
					Build: func(c *ui.Context) {
						ui.Row(c).FillWidth().Gap(design.SpaceS).AlignItems(ui.Center).Children(func() {
							ui.Spacer(c)
							design.Keycap(c, a.preferences.Features[1].Key)
							components.Button(c, "修改", components.ButtonGhost).Label("修改截图快捷键").OnClick(func() { a.openCategory(categoryCapture) })
						})
					}},
			}},
		}},
		{ID: categoryLauncher, Title: "快速运行", Icon: lucide.Search(), Groups: []components.SettingsGroup{
			{ID: "launcher", Title: "", Items: []components.SettingsItem{
				{ID: "enabled", Title: "启用", Description: "按快捷键搜索应用、网址或本地路径", Keywords: []string{"启用", "开关"},
					Build: func(c *ui.Context) { a.featureSwitch(c, 0) }},
				{ID: "shortcut", Title: "快捷键", Description: "点击后按下新组合，Esc 取消", Keywords: []string{"快捷键", "热键"},
					Build: func(c *ui.Context) { a.featureShortcut(c, 0) }},
			}},
			{ID: "sources", Title: "搜索源", Items: []components.SettingsItem{
				{ID: "start-menu", Title: "开始菜单应用", Description: "开始菜单里的 .lnk 快捷方式", Keywords: []string{"搜索源", "开始菜单", "应用", "start"},
					Build: func(c *ui.Context) {
						a.settingSwitch(c, a.preferences.Search.StartMenu, "开始菜单应用", func(v bool) {
							next := a.preferences
							next.Search.StartMenu = v
							a.applySearch(next)
						})
					}},
				{ID: "uwp", Title: "UWP 应用", Description: "Windows 商店应用，首次读取较慢", Keywords: []string{"搜索源", "uwp", "商店", "packaged"},
					Build: func(c *ui.Context) {
						a.settingSwitch(c, a.preferences.Search.UWP, "UWP 应用", func(v bool) {
							next := a.preferences
							next.Search.UWP = v
							a.applySearch(next)
						})
					}},
				{ID: "url", Title: "网址", Description: "输入完整网址时直接打开", Keywords: []string{"搜索源", "网址", "url", "http"},
					Build: func(c *ui.Context) {
						a.settingSwitch(c, a.preferences.Search.URL, "网址", func(v bool) {
							next := a.preferences
							next.Search.URL = v
							a.applySearch(next)
						})
					}},
				{ID: "path", Title: "本地路径", Description: "输入绝对路径时直接打开", Keywords: []string{"搜索源", "路径", "path", "文件夹"},
					Build: func(c *ui.Context) {
						a.settingSwitch(c, a.preferences.Search.Path, "本地路径", func(v bool) {
							next := a.preferences
							next.Search.Path = v
							a.applySearch(next)
						})
					}},
				{ID: "history", Title: "最近使用排序", Description: "同分结果按最近打开的时间排序", Keywords: []string{"搜索源", "最近", "历史", "排序"},
					Build: func(c *ui.Context) {
						a.settingSwitch(c, a.preferences.Search.History, "最近使用排序", func(v bool) {
							next := a.preferences
							next.Search.History = v
							a.applySearch(next)
						})
					}},
			}},
			{ID: "results", Title: "结果", Items: []components.SettingsItem{
				{ID: "limit", Title: "结果数量", Description: "搜索窗口最多显示几条", Keywords: []string{"结果", "数量", "条数"},
					Build: func(c *ui.Context) { a.limitSelect(c) }},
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
		{ID: categoryCapture, Title: "截图贴图", Icon: lucide.Crop(), Groups: []components.SettingsGroup{
			{ID: "capture", Title: "", Items: []components.SettingsItem{
				{ID: "enabled", Title: "启用", Description: "按快捷键框选屏幕，复制或贴到窗口上方", Keywords: []string{"启用", "开关"},
					Build: func(c *ui.Context) { a.featureSwitch(c, 1) }},
				{ID: "shortcut", Title: "快捷键", Description: "点击后按下新组合，Esc 取消", Keywords: []string{"快捷键", "热键"},
					Build: func(c *ui.Context) { a.featureShortcut(c, 1) }},
				{ID: "magnifier", Title: "放大镜", Description: "框选时在光标旁显示放大视图", Keywords: []string{"放大镜", "magnifier"},
					Build: func(c *ui.Context) { a.settingSwitch(c, a.preferences.Magnifier, "放大镜", a.updateMagnifier) }},
			}},
		}},
		{ID: categoryAbout, Title: "关于与更新", Icon: lucide.Info(), Groups: []components.SettingsGroup{
			{ID: "about", Title: "", Items: []components.SettingsItem{
				{ID: "version", Title: "WinBox " + appVersion, Description: "纯 Go 与 Onevra", Keywords: []string{"版本", "关于"},
					Build: func(c *ui.Context) {
						components.Button(c, "检查更新…", components.ButtonSecondary).OnClick(func() { a.checkUpdates(true) })
					}},
				{ID: "auto-update", Title: "自动检查更新", Description: lastCheckLabel(a.preferences.LastCheck), Keywords: []string{"更新", "自动", "版本"},
					Build: func(c *ui.Context) { a.settingSwitch(c, a.preferences.AutoUpdate, "自动检查更新", a.updateAutoUpdate) }},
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
}

func (a *application) settingSwitch(c *ui.Context, enabled bool, label string, update func(bool)) {
	value := enabled
	row := components.Switch(c, &value, label, components.SwitchOptions{HideLabel: true})
	if value != enabled {
		row.SetChanged().OnChange(func() { update(value) })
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
	label := entry.Key
	if a.recording == index+1 {
		label = "按下组合键…"
	}
	ui.Row(c).FillWidth().Gap(design.SpaceS).AlignItems(ui.Center).Children(func() {
		ui.Spacer(c)
		components.Button(c, label, components.ButtonSecondary).Label("快捷键，点击后按下新组合").OnClick(func() { a.recording = index + 1 })
		components.Button(c, "恢复默认", components.ButtonGhost).OnClick(func() { a.resetFeature(index) })
	})
	if a.problems[index] != "" {
		components.Text(c, a.problems[index]).FontSize(design.FontHint).TextColor(c.Theme().Danger).Wrap()
	}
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
