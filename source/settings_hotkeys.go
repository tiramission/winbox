package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/icons"
)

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
			ui.Box().Style(s.Width(30), s.Height(30), s.NoShrink(true), s.Margin(0, design.SpaceS, 0, 0), s.Radius(design.RadiusControl), s.Align(s.Center), s.Justify(s.Center)).Material(glass.Glass{Tint: s.Palette.Accent.Alpha(0.30)}).Children(func() {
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
		editor := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(design.SpaceM), s.Gap(design.SpaceM), s.Radius(design.RadiusControl))
		editor.Material(glass.Glass{Tint: s.Palette.Accent.Alpha(0.16)})
		editor.Children(func() {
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
		button.AutoFocus().Material(glass.Glass{Tint: s.Palette.Accent.Alpha(0.4), Interactive: true}).
			Style(s.BorderWidth(1), s.BorderColor(s.Palette.Accent))
	}
	button.Children(func() {
		ui.Text(label).Style(s.FontSize(design.FontKeycap), s.NoWrap(true), s.MaxLines(1))
	})
	return button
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

func commandEditorInput(value *string, label, placeholder string) {
	text := ui.NewSignal(*value)
	input := design.Input(ui.TextInput(text).Placeholder(placeholder)).OnChange(func() { *value = text.Peek() })
	input.Element.Label(label).Style(s.Width(s.Fill), s.MinWidth(0))
}
