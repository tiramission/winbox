package main

import (
	"github.com/egoist/mygo"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/winapi"
)

func (a *application) settingsUninstallRow() {
	_, err := winapi.InstalledUninstaller()
	description := "打开卸载确认页，可选择是否清除用户数据。"
	if err != nil {
		description = "当前运行位置没有可用的 WinBox 卸载程序。"
	}
	a.settingsItem(settingsItem{
		Title:       "卸载 WinBox",
		Description: description,
		Build: func() {
			design.Button("卸载…", design.ButtonSecondary).Disabled(err != nil).OnClick(a.openUninstaller)
		},
	})
}

func (a *application) openUninstaller() {
	path, err := winapi.InstalledUninstaller()
	if err == nil {
		err = mygo.Shell.OpenPath(path)
	}
	if err != nil {
		a.commandError("打开 WinBox 卸载程序", err)
	}
}
