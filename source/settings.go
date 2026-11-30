package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"

	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/winapi"
)

var settingsCategories = []string{"常规", "快速运行", "截图贴图", "关于与更新"}

func (a *application) showSettings() {
	if a.settings == nil {
		a.settings = mygo.NewWindow(mygo.WindowOptions{
			Title: "WinBox 设置", Width: 760, Height: 640, MinWidth: 640, MinHeight: 520,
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
	t := c.Theme()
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
		ui.Column(c).Padding(design.SpaceL, design.SpaceS, design.SpaceL, 0).Children(func() {
			design.WindowHeader(c, "设置", func() { a.settings.Close() })
		})
		ui.Row(c).Fill().Gap(design.SpaceL).Padding(design.SpaceL).AlignItems(ui.Start).Children(func() {
			a.settingsSidebar(c)
			components.ScrollView(c, components.ScrollViewOptions{}).Fill().Children(func() {
				ui.Column(c).FillWidth().Gap(design.SpaceS).Padding(0, 0, 6, 0).Children(func() {
					a.settingsContent(c)
				})
			})
		})
	})
	_ = t
	if a.toastMessage != "" {
		c.AddToast(ui.Toast{Title: a.toastMessage, Type: a.toastKind})
		a.toastMessage, a.toastKind = "", ""
	}
	components.Toasts(c)
}

func (a *application) settingsSidebar(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Width(170).FillHeight().Gap(design.SpaceXS).Children(func() {
		components.TextBox(c, &a.settingsQuery, components.TextBoxOptions{LeadingIcon: nil}).Label("搜索设置").Placeholder("搜索设置").FillWidth()
		ui.Box(c).Height(6)
		for i, title := range settingsCategories {
			index := i
			selectCategory := func() {
				a.settingsCategory = index
				a.settingsQuery = ""
			}
			row := ui.Row(c).FillWidth().Padding(design.SpaceS, 6).Radius(design.RadiusControl)
			row.Focusable().Role(ui.RoleButton).Label(title).OnClick(selectCategory)
			row.OnShortcut(0, ui.KeyEnter, selectCategory)
			row.OnShortcut(0, ui.KeySpace, selectCategory)
			if index == a.settingsCategory && a.settingsQuery == "" {
				row.Background(t.Text.Alpha(0.07))
			} else if row.Hovered() {
				row.Background(t.Text.Alpha(0.04))
			}
			row.Children(func() {
				components.Text(c, title).FontSize(design.FontBody)
			})
		}
	})
}

func (a *application) settingsContent(c *ui.Context) {
	if a.settingsQuery != "" {
		components.Text(c, "搜索结果").FontSize(design.FontCard).Bold()
		if !a.searchSettings(c) {
			components.Text(c, "没有匹配的设置").FontSize(design.FontHint).TextColor(c.Theme().TextMuted)
		}
		return
	}
	switch a.settingsCategory {
	case 0:
		design.PageTitle(c, "常规")
		settingsRow(c, "开机启动", "登录 Windows 后自动启动", func(c *ui.Context) {
			settingSwitch(c, a.preferences.Startup, "开机启动", a.updateStartup)
		})
		if a.startupProblem != "" {
			components.Text(c, a.startupProblem).FontSize(design.FontHint).TextColor(c.Theme().Danger).Wrap()
		}
	case 1:
		a.featureSettings(c, 0, "快速运行")
	case 2:
		a.featureSettings(c, 1, "截图贴图")
		settingsRow(c, "显示放大镜", "框选时在光标旁显示放大视图", func(c *ui.Context) {
			settingSwitch(c, a.preferences.Magnifier, "显示放大镜", a.updateMagnifier)
		})
	case 3:
		design.PageTitle(c, "关于与更新")
		settingsRow(c, "WinBox "+appVersion, "纯 Go 与 Onevra", func(c *ui.Context) {
			components.Button(c, "检查更新…", components.ButtonSecondary).OnClick(func() { a.checkUpdates(true) })
		})
		settingsRow(c, "自动检查更新", lastCheckLabel(a.preferences.LastCheck), func(c *ui.Context) {
			settingSwitch(c, a.preferences.AutoUpdate, "自动检查更新", a.updateAutoUpdate)
		})
		for i, title := range []string{"快速运行", "截图贴图"} {
			settingsRow(c, title, "当前快捷键", func(c *ui.Context) {
				design.Keycap(c, a.preferences.Features[i].Key)
			})
		}
	}
}

func (a *application) featureSettings(c *ui.Context, index int, title string) {
	design.PageTitle(c, title)
	entry := a.preferences.Features[index]
	settingsRow(c, "启用", featureHint(index), func(c *ui.Context) {
		settingSwitch(c, entry.Enabled, "启用", func(enabled bool) {
			entry.Enabled = enabled
			a.updateFeature(index, entry)
		})
	})
	label := entry.Key
	if a.recording == index+1 {
		label = "按下组合键…"
	}
	settingsRow(c, "快捷键", "点击后按下新组合，Esc 取消", func(c *ui.Context) {
		components.Button(c, label, components.ButtonSecondary).Label("快捷键，点击后按下新组合").OnClick(func() { a.recording = index + 1 })
		components.Button(c, "恢复默认", components.ButtonGhost).OnClick(func() { a.resetFeature(index) })
	})
	if a.problems[index] != "" {
		components.Text(c, a.problems[index]).FontSize(design.FontHint).TextColor(c.Theme().Danger).Wrap()
	}
}

func (a *application) searchSettings(c *ui.Context) bool {
	query := strings.ToLower(strings.TrimSpace(a.settingsQuery))
	found := false
	match := func(parts ...string) bool {
		for _, part := range parts {
			if strings.Contains(strings.ToLower(part), query) {
				return true
			}
		}
		return false
	}
	if match("开机启动", "启动", "startup") {
		found = true
		settingsRow(c, "开机启动", "常规", func(c *ui.Context) {
			settingSwitch(c, a.preferences.Startup, "开机启动", a.updateStartup)
		})
	}
	for i, title := range []string{"快速运行", "截图贴图"} {
		if match(title, "启用", "快捷键") {
			found = true
			entry := a.preferences.Features[i]
			settingsRow(c, title+" · 快捷键", entry.Key, func(c *ui.Context) {
				components.Button(c, entry.Key, components.ButtonSecondary).OnClick(func() { a.recording = i + 1 })
			})
		}
		if i == 1 && match("放大镜", "magnifier") {
			found = true
			settingsRow(c, "显示放大镜", "截图贴图", func(c *ui.Context) {
				settingSwitch(c, a.preferences.Magnifier, "显示放大镜", a.updateMagnifier)
			})
		}
	}
	if match("更新", "版本", "检查更新", "update", "关于") {
		found = true
		settingsRow(c, "WinBox "+appVersion, lastCheckLabel(a.preferences.LastCheck), func(c *ui.Context) {
			components.Button(c, "检查更新…", components.ButtonSecondary).OnClick(func() { a.checkUpdates(true) })
		})
		settingsRow(c, "自动检查更新", "关于与更新", func(c *ui.Context) {
			settingSwitch(c, a.preferences.AutoUpdate, "自动检查更新", a.updateAutoUpdate)
		})
	}
	return found
}

func settingsRow(c *ui.Context, title, description string, control func(c *ui.Context)) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(design.SpaceM).Padding(design.SpaceM, 10).Radius(design.RadiusCard).Background(t.Surface).BorderWidth(1).BorderColor(t.Border).Children(func() {
		ui.Column(c).Gap(2).MinWidth(0).Children(func() {
			components.Text(c, title).FontSize(design.FontBody)
			if description != "" {
				components.Text(c, description).FontSize(design.FontHint).TextColor(t.TextMuted).Wrap()
			}
		})
		ui.Spacer(c)
		control(c)
	})
}

func settingSwitch(c *ui.Context, enabled bool, label string, update func(bool)) {
	value := enabled
	row := components.Switch(c, &value, label)
	if value != enabled {
		row.SetChanged().OnChange(func() { update(value) })
	}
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
}
