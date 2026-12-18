package main

import (
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/icons"
)

type settingsState struct {
	Category string
	Query    ui.Signal[string]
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
	ID, Title, Description                      string
	Keywords                                    []string
	Build, Leading, Content, DescriptionContent func()
}

type settingsMatch struct{ Category, Group, Item int }

func searchSettings(categories []settingsCategory, query string) []settingsMatch {
	terms := strings.Fields(strings.ToLower(query))
	var results []settingsMatch
	for ci, category := range categories {
		for gi, group := range category.Groups {
			for ii, item := range group.Items {
				text := strings.ToLower(strings.Join([]string{
					category.Title, group.Title, item.Title, item.Description, strings.Join(item.Keywords, " "),
				}, " "))
				matches := true
				for _, term := range terms {
					if !strings.Contains(text, term) {
						matches = false
						break
					}
				}
				if matches {
					results = append(results, settingsMatch{ci, gi, ii})
				}
			}
		}
	}
	return results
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
							design.IconButton(icons.Pencil(), "管理快速运行快捷键", design.IconButtonCompact).OnClick(func() { a.openCategory(categoryHotkeys) })
						})
					}},
				{ID: "shortcut-capture", Title: "截图贴图", Description: "框选屏幕", Keywords: []string{"快捷键", "热键", "截图"},
					Build: func() {
						ui.Row().Style(s.NoShrink(true), s.Gap(design.SpaceS), s.Align(s.Center)).Children(func() {
							design.Keycap(a.preferences.Features[1].Key)
							design.IconButton(icons.Pencil(), "管理截图贴图快捷键", design.IconButtonCompact).OnClick(func() { a.openCategory(categoryHotkeys) })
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
							design.IconButton(icons.Pencil(), "管理贴图快捷键", design.IconButtonCompact).OnClick(func() { a.openCategory(categoryHotkeys) })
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
				{ID: "refresh-period", Title: "自动刷新周期", Description: "应用列表每 " + config.AppRefreshLabel(a.preferences.AppRefreshSeconds) + " 自动更新", Keywords: []string{"刷新", "周期", "自动", "应用列表", "缓存", "秒"},
					Build: func() { a.refreshPeriodSelect() }},
				{ID: "details", Title: "结果详情", Description: "在每条搜索结果下方显示其所在路径", Keywords: []string{"详情", "副标题", "路径", "位置"},
					Build: func() {
						a.settingSwitch(!a.preferences.HideResultDetails, "显示结果详情", a.updateResultDetails)
					}},
				{ID: "refresh", Title: "应用列表", Description: a.cacheLabel(), Keywords: []string{"刷新", "索引", "应用列表", "缓存"},
					Build: func() {
						design.IconButton(icons.RefreshCw(), "刷新应用列表", design.IconButtonPlain).OnClick(func() {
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
		{ID: categoryContextMenu, Title: "右键菜单", Icon: icons.ContextMenu(), Groups: a.contextMenuSettingsGroups()},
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
				{ID: "uninstall", Title: "卸载 WinBox", Keywords: []string{"卸载", "移除", "清除数据", "uninstall"}, Content: a.settingsUninstallRow},
			}},
		}},
	}
}
