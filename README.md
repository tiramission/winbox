# WinBox

[![CI](https://github.com/tiramission/winbox/actions/workflows/ci.yml/badge.svg)](https://github.com/tiramission/winbox/actions/workflows/ci.yml)
[![Release](https://github.com/tiramission/winbox/actions/workflows/release.yml/badge.svg)](https://github.com/tiramission/winbox/actions/workflows/release.yml)
[![Version](https://img.shields.io/github/v/release/tiramission/winbox?label=version)](https://github.com/tiramission/winbox/releases)
![Platform](https://img.shields.io/badge/platform-Windows%2011%20x64-0078D4)
![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go)
![License](https://img.shields.io/github/license/tiramission/winbox)

WinBox 是一款面向 Windows 11 x64 的托盘工具，提供快速运行、文件搜索和截图贴图。界面使用纯 Go 与 MyGo 原生控件绘制，采用 MyGo `glass` 插件的 Liquid Glass 液态玻璃设计（玻璃表面、极光底衬与圆角浮动面板），默认跟随 Windows 浅色或深色外观。

## 功能

WinBox 常驻托盘，左键单击托盘图标打开设置，右键菜单提供开机启动、贴图、设置、关于、检查更新和退出。快速运行、文件搜索、截图贴图和贴图各自有独立窗口，共用托盘、设置与应用生命周期。

### 快速运行

- 默认按 `Alt+Space` 唤起，窗口出现在鼠标所在显示器。
- 搜索开始菜单快捷方式、桌面快捷方式和 Windows 已注册的打包应用，也可直接输入网址或本地绝对路径。
- 支持英文、中文、全拼和拼音首字母，以及“微信Dev”这类中英文混合查询。
- 每个搜索源可单独关闭。桌面快捷方式默认关闭，开启后只索引个人和公共桌面顶层的 `.lnk`。
- 相同启动目标的应用合并为一条结果，各来源的不同名称仍可搜索；启动参数不同的快捷方式分别保留。
- 输入为空时显示最近打开，失效路径自动隐藏。
- 按 `Enter` 打开；按 `Shift+Enter` 或使用右键菜单可打开应用所在位置（传统应用为快捷方式目标程序，打包应用为应用包目录）。
- 长名称与路径在文本区域内截断，右侧来源和类型徽标保持可见。

### 文件搜索

- 可选搜索源，默认关闭。在设置中下载 WinBox 专用的便携 Everything 与 ES 命令行。
- 快速运行的内置操作（`winbox`、`设置`、`everything`、`es`、`关机`、`重启`）作为一个搜索源，可在设置中关闭，中文触发词支持拼音首字母（`sz`、`wjss`、`gj`、`cq`）。
- Everything 由一次 UAC 请求拉起，随 WinBox 退出而停止，不显示自己的托盘图标。
- `Enter` 打开，`Shift+Enter` 在资源管理器中定位，`Ctrl+Enter` 复制完整路径。
- 输入 `everything` 或 `es` 可直接启停，未安装时先自动下载。

### 截图贴图

- 按 `F1` 进入或退出截图，顶部提供区域、全屏和窗口截图，多屏时可指定要截取的屏幕。
- 区域截图支持跨屏框选、十字辅助线、像素尺寸、放大镜和智能选区，可高亮光标下的窗口或原生控件。
- 窗口截图提供可滚动的窗口列表，被完全遮挡的窗口也能按标题选择；输出保留 Windows 原生窗口的圆角和透明边缘。
- 标注支持矩形、椭圆、箭头、画笔、文字和马赛克，四种颜色、三档粗细，支持撤销与重做。
- 选区可重选、复制、贴图或保存为 PNG。延时截图会让出桌面，倒计时结束后更新原截图并保留标注。
- 贴图保留透明像素，可拖动、缩放、调整透明度、双击还原和鼠标穿透。已穿透的贴图可从托盘按编号单独恢复。
- 全局 `F2` 在截图选区内贴出选区，否则贴出剪贴板中的图片。

### 托盘菜单

- 读取 Windows 记录的托盘图标设置（`HKCU\Control Panel\NotifyIconSettings`），列出每条记录的程序图标、名称和完整路径。
- 按文件名或路径搜索；有效记录可在资源管理器中打开所在位置并选中程序。
- 程序已不存在的记录灰色标记为无效，可一键清理全部无效记录，也可清理当前筛选命中的记录，删除前二次确认。
- 路径副标题支持换行、选择和复制。

### 应用列表

- 只读展示 Windows 卸载注册表：64 位系统安装、32 位（`WOW6432Node`）和当前用户安装。
- 每项显示程序图标、名称、版本、发布者、估算大小和安装来源。
- 按「全部 / 系统 / 用户」筛选，并按名称或发布者搜索；系统组件照常列出并标注。
- 悬浮显示完整名称、安装范围、安装位置和注册表键路径。

### 右键菜单

- 只读查看在 Windows 11 新版右键菜单中注册的 AppX / MSIX 打包应用，不提供卸载或停用。
- 每项显示应用图标、名称、菜单范围、发布者摘要和菜单命令数量。
- 支持按名称、发布者、包标识或菜单项搜索；悬浮显示包标识、版本、安装位置及每条命令的 CLSID 与适用范围。
- 每条应用可展开「菜单项预览」，按声明范围使用示例项目读取实际菜单文字与图标；只读取，不执行命令。

### 设置与更新

- 设置即应用主页面，包含常规、快速运行、文件搜索、托盘菜单、应用列表、右键菜单、截图贴图、快捷键管理、关于与更新九页。
- 左侧按「启动与截图」「系统内容」「应用配置」「关于」分组，支持跨分类搜索；搜索时隐藏分组标题并平铺结果。
- 托盘图标或 `WinBox.exe --settings` 打开设置。
- 支持开机启动、强调色设置、快捷键管理、快捷键提示开关、自动检查更新和跳过版本。
- 安装包未签名，首次安装可能触发 SmartScreen 提示；便携版不支持自动更新。

## 快捷键

| 快捷键 | 功能 |
| --- | --- |
| `Alt+Space` | 快速运行 |
| `F1` | 进入或退出截图 |
| `F2` | 贴出截图选区或剪贴板图片 |
| `Ctrl+C` | 复制截图 |
| `Ctrl+Z` / `Ctrl+Shift+Z` | 撤销 / 重做标注 |
| `R` `E` `A` `P` `T` `M` | 矩形、椭圆、箭头、画笔、文字、马赛克 |
| `Tab` / `1` `2` `3` | 切换标注颜色 / 粗细 |
| `Ctrl+T` | 打开 Windows 终端 |
| `Alt+Q` | 关闭当前前台窗口 |
| `Ctrl+E` | 打开文件搜索设置 |

全局快捷键可在「设置 → 快捷键管理」中修改或关闭；截图内的标注快捷键固定。

## 安装

从 [Releases](https://github.com/tiramission/winbox/releases) 下载：

- `winbox-setup-*-amd64.exe`：安装包，提供 WinBox 原生安装和卸载界面，支持自动更新。
- `winbox-*-windows-amd64.tar.gz`：便携包，解压后直接运行。
- 增量补丁：供已安装的旧版本自动更新使用。

安装版可在「关于与更新」打开卸载确认页。交互卸载默认保留用户数据。勾选「同时清除用户数据」后，会在卸载成功时删除 `%AppData%\WinBox` 中的设置、使用记录和 Everything 数据。

## 构建

在 PowerShell 中从仓库根目录运行：

```powershell
Set-Location source
$env:CGO_ENABLED = '0'
$env:GOFLAGS = '-tags=mygo_nowebview'
go test ./...
go tool mygo vet .
go tool mygo build -platform windows/amd64
```

构建产物位于 `dist/windows-amd64`，包括便携版 `WinBox.exe` 和安装程序。

界面检查：设置 `WINBOX_SCREENS` 指向一个目录，再运行 `go test -run TestCaptureScreens`，可导出各界面在浅色与深色下的 PNG。

## 项目结构

- `source/main.go`：托盘、生命周期与启动参数（`--settings`、`--quick`、`--capture`）。
- `source/cmd/setup` 提供安装与卸载界面，`source/installer.nsh` 将交互入口接入 MyGo 生成的 NSIS 安装包。打包时自动构建界面程序。
- `source/launcher.go` 管理快速运行窗口与结果打开，`source/launcher_search.go` 管理索引和查询，`source/launcher_commands.go` 处理内置操作，`source/launcher_view.go` 绘制搜索界面。
- `source/capture.go` 管理截图会话和选区，`source/capture_modes.go` 负责模式选择，`source/capture_toolbar.go` 负责选区工具栏，`source/capture_annotate.go` 管理标注，`source/capture_output.go` 负责复制与保存，`source/capture_pins.go` 管理贴图窗口。
- `source/settings.go` 管理设置窗口及公共布局，`source/settings_catalog.go` 定义设置项与搜索，`source/settings_hotkeys.go` 处理快捷键编辑和注册，其余 `source/settings*.go` 按页面组织。
- `source/update.go`、`guide.go`：更新窗口与首次启动引导。
- `source/internal/apps`：开始菜单、桌面快捷方式与打包应用索引。
- `source/internal/everything`：便携 Everything 的下载校验、ES 查询与提权宿主。
- `source/internal/design`：间距、字号、液态玻璃材质、主题与共用控件。
- `source/internal/winapi`：截屏、窗口捕获、图标提取、托盘记录与开机启动等 Win32 封装。
- `source/internal/config`：设置类型、默认值与原子读写。

## 已知限制

- 仅在 Windows 11 x64 验证；混合缩放双屏和重新登录后的开机启动仍需实机确认。
- 打包应用覆盖率取决于 Windows AppsFolder 中登记的入口，个别应用可能搜不到。
- 文件搜索需要用户主动下载并手动启动，每次启动都要经过 UAC。
- 贴图不跨重启恢复，不保留截图历史。

## 许可证

[MIT](LICENSE)
