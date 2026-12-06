# WinBox

[![CI](https://github.com/tiramission/winbox/actions/workflows/ci.yml/badge.svg)](https://github.com/tiramission/winbox/actions/workflows/ci.yml)
[![Release](https://github.com/tiramission/winbox/actions/workflows/release.yml/badge.svg)](https://github.com/tiramission/winbox/actions/workflows/release.yml)
[![Version](https://img.shields.io/github/v/release/tiramission/winbox?label=version)](https://github.com/tiramission/winbox/releases)
![Platform](https://img.shields.io/badge/platform-Windows%2011%20x64-0078D4)
![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go)
![License](https://img.shields.io/github/license/tiramission/winbox)

WinBox 是一款面向 Windows 11 x64 的托盘工具，提供快速运行、文件搜索和截图贴图。界面使用纯 Go 与 MyGo 原生绘制，主题和控件统一采用 Onevra，默认跟随 Windows 浅色或深色外观。

## 功能

### 快速运行

- 默认按 `Alt+Space` 唤起，窗口出现在鼠标所在显示器。
- 搜索开始菜单快捷方式、桌面快捷方式和 Windows 已注册的打包应用，也可直接输入网址或本地绝对路径。
- 支持英文、中文、全拼和拼音首字母，以及“微信Dev”这类中英文混合查询。
- 每个搜索源可单独关闭。桌面快捷方式默认关闭，开启后只索引个人和公共桌面顶层的 `.lnk`。
- 相同启动目标的应用合并为一条结果，各来源的不同名称仍可搜索；启动参数不同的快捷方式分别保留。
- 输入为空时显示最近打开，失效路径自动隐藏。

### 文件搜索

- 可选搜索源，默认关闭。在设置中下载 WinBox 专用的便携 Everything 与 ES 命令行。
- Everything 由一次 UAC 请求拉起，随 WinBox 退出而停止，不显示自己的托盘图标。
- `Enter` 打开，`Shift+Enter` 在资源管理器中定位，`Ctrl+Enter` 复制完整路径。
- 输入 `everything` 或 `es` 可直接启停，未安装时先自动下载。

### 截图贴图

- 按 `F1` 进入或退出截图，顶部提供区域截图、全屏截图和窗口截图。
- 区域截图支持跨屏框选、十字辅助线、像素尺寸、放大镜和智能选区，可高亮光标下的窗口或原生控件。
- 窗口截图提供可滚动的窗口列表，被完全遮挡的窗口也能按标题选择；输出保留 Windows 原生窗口的圆角和透明边缘。
- 标注支持矩形、椭圆、箭头、画笔、文字和马赛克，四种颜色、三档粗细，支持撤销与重做。
- 复制写入 PNG；贴图保留透明像素，可拖动、缩放、调整透明度、双击还原和鼠标穿透。
- 全局 `F2` 在截图选区内贴出选区，否则贴出剪贴板中的图片。

### 设置与更新

- 设置即应用主页面，左侧按「启动与截图」「系统内容」「应用配置」「关于」分组，支持跨分类搜索。
- 托盘图标或 `WinBox.exe --settings` 打开设置。
- 支持开机启动、快捷键管理、自动检查更新和跳过版本。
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

- `winbox-setup-*-amd64.exe`：安装包，支持自动更新。
- `winbox-*-windows-amd64.tar.gz`：便携包，解压后直接运行。
- 增量补丁：供已安装的旧版本自动更新使用。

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
- `source/launcher.go`：快速运行窗口与搜索交互。
- `source/capture.go`、`capture_modes.go`、`capture_annotate.go`：截图模式、选区、标注与贴图。
- `source/settings*.go`：设置各页面。
- `source/update.go`、`guide.go`：更新窗口与首次启动引导。
- `source/internal/apps`：开始菜单、桌面快捷方式与打包应用索引。
- `source/internal/everything`：便携 Everything 的下载校验、ES 查询与提权宿主。
- `source/internal/design`：间距、字号、键帽、阴影与材质。
- `source/internal/winapi`：截屏、窗口捕获、图标提取、托盘记录与开机启动等 Win32 封装。
- `source/internal/config`：设置类型、默认值与原子读写。

## 已知限制

- 仅在 Windows 11 x64 验证；混合缩放双屏和重新登录后的开机启动仍需实机确认。
- 打包应用覆盖率取决于 Windows AppsFolder 中登记的入口，个别应用可能搜不到。
- 文件搜索需要用户主动下载并手动启动，每次启动都要经过 UAC。
- 贴图不跨重启恢复，不保留截图历史。

## 许可证

[MIT](LICENSE)
