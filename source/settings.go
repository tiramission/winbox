package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/theme"

	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/winapi"
)

func (a *application) showSettings() {
	if a.settings == nil {
		a.settings = mygo.NewWindow(mygo.WindowOptions{Title: "WinBox 设置", Width: 560, Height: 660, MinWidth: 520, MinHeight: 560, Content: ui.View(a.settingsView)})
		design.FadeIn(a.settings)
		a.settings.OnClosed(func() { a.settings = nil; a.recording = 0 })
		a.settings.OnBlur(func() { a.recording = 0 })
	}
	a.settings.Show()
	a.settings.Focus()
}

func (a *application) settingsView(c *ui.Context) {
	theme.Apply(c)
	t := c.Theme()
	root := ui.Column(c).Fill().Padding(20).Gap(14)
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
		ui.Row(c).Gap(10).Children(func() {
			design.PageTitle(c, "设置")
			ui.Spacer(c)
			components.Button(c, "恢复全部默认", components.ButtonGhost).OnClick(a.resetAll)
		})
		components.ScrollView(c, components.ScrollViewOptions{}).Fill().Children(func() {
			ui.Column(c).FillWidth().Gap(14).Padding(0, 0, 6, 0).Children(func() {
				design.Card(c, "常规", "登录 Windows 后自动启动。", func() {
					settingSwitch(c, a.preferences.Startup, "开机启动", a.updateStartup)
				})
				for i, title := range []string{"快速运行", "截图贴图"} {
					index := i
					design.Card(c, title, featureHint(i), func() {
						entry := a.preferences.Features[index]
						ui.Row(c).Gap(10).Children(func() {
							settingSwitch(c, entry.Enabled, "启用", func(enabled bool) {
								entry.Enabled = enabled
								a.updateFeature(index, entry)
							})
							ui.Spacer(c)
							label := entry.Key
							if a.recording == index+1 {
								label = "按下组合键…"
							}
							components.Button(c, label, components.ButtonSecondary).Label("快捷键，点击后按下新组合").OnClick(func() { a.recording = index + 1 })
							components.Button(c, "恢复默认", components.ButtonGhost).OnClick(func() { a.resetFeature(index) })
						})
						if index == 1 {
							settingSwitch(c, a.preferences.Magnifier, "显示放大镜", a.updateMagnifier)
						}
						if a.problems[index] != "" {
							components.Text(c, a.problems[index]).FontSize(11).TextColor(t.Danger).Wrap()
						}
					})
				}
				design.Card(c, "关于", "WinBox "+appVersion+" · 纯 Go 与 Onevra", func() {
					ui.Row(c).Gap(design.SpaceM).Children(func() {
						settingSwitch(c, a.preferences.AutoUpdate, "自动检查更新", a.updateAutoUpdate)
						ui.Spacer(c)
						components.Button(c, "检查更新…", components.ButtonSecondary).OnClick(func() { a.checkUpdates(true) })
					})
					components.Text(c, lastCheckLabel(a.preferences.LastCheck)).FontSize(design.FontHint).TextColor(t.TextMuted)
					for i, title := range []string{"快速运行", "截图贴图"} {
						ui.Row(c).Gap(8).Children(func() {
							components.Text(c, title).FontSize(12).TextColor(t.TextMuted)
							ui.Spacer(c)
							components.Text(c, a.preferences.Features[i].Key).FontSize(12)
						})
					}
				})
				if a.startupProblem != "" {
					components.Text(c, a.startupProblem).FontSize(11).TextColor(t.Danger).Wrap()
				}
			})
		})
	})
	if a.toastMessage != "" {
		c.AddToast(ui.Toast{Title: a.toastMessage, Type: a.toastKind})
		a.toastMessage, a.toastKind = "", ""
	}
	components.Toasts(c)
}

func featureHint(index int) string {
	if index == 0 {
		return "按快捷键搜索应用、网址或本地路径。"
	}
	return "按快捷键框选屏幕，复制或贴到窗口上方。"
}

func settingSwitch(c *ui.Context, enabled bool, label string, update func(bool)) {
	value := enabled
	row := components.Switch(c, &value, label)
	if value != enabled {
		// Onevra returns the labeled row, while its child handles the toggle.
		row.SetChanged().OnChange(func() { update(value) })
	}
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
