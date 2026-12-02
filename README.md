# WinBox

WinBox 是一款 Windows 11 x64 托盘应用，提供独立的快速运行和截图贴图。界面采用 MyGo 与 Onevra，默认跟随系统外观。

## 使用

- **快速运行**：按 Alt+Space 唤起。搜索开始菜单应用、打包应用（如计算器），或输入网址、本地绝对路径。支持词首缩写（`vsc`）和中文拼音首字母（`jsq` 找计算器），也支持中英文混合查询（如“微信Dev”“weixin工具”）。方向键选择，Enter 打开，Esc 先清空输入再收起。
- **搜索源**：设置 → 快速运行里可分别关闭开始菜单、打包应用、网址、本地路径与最近使用排序，结果条数可选 5、8 或 12。输入为空时显示最近打开的应用。
- **文件搜索**：设置 → 文件搜索里下载 WinBox 自己的便携 Everything 与 ES 命令行，首次启动在 UAC 里确认一次即可。之后可直接搜全盘文件，结果排在应用之后：Enter 打开、Shift+Enter 定位、Ctrl+Enter 复制路径，Ctrl+E 打开设置。输入 `everything` 或 `es` 可直接启停：未运行时显示「启动 Everything」（缺组件会先自动下载），运行中显示「停止 Everything」。Everything 随 WinBox 退出一起停止，不显示自己的托盘图标。
- **快捷键管理**：Ctrl+T 打开 Windows 终端（`wt -w 0 -F`）；也可添加快捷键来执行自己的程序或命令。
- **截图贴图**：按 F1 框选。光标下的窗口自动高亮，单击整窗选中；`F` 全屏、`D` 延时 3 秒。选区内可标注：矩形、椭圆、箭头、画笔、文字、马赛克（快捷键 R/E/A/P/T/M），四色三档粗细，Ctrl+Z 撤销。完成后按 F2 贴图、Ctrl+C 复制，或按 Esc 取消。
- **贴图**：左键拖动，滚轮缩放，Alt+滚轮调透明度，双击还原，悬停可关闭或开启鼠标穿透（穿透后用托盘「贴图 → 显示全部」找回）。
- **设置**：托盘图标或 `WinBox.exe --settings` 打开，左侧分类导航并支持搜索。开机启动在两处都可切换：设置的常规页与托盘菜单的勾选项。
- **更新**：设置里的「检查更新…」或托盘菜单进入自绘更新窗口，显示版本、发行说明与下载进度；支持自动检查与跳过版本。
- **首次启动**会显示快捷键引导，之后不再出现。

截图与贴图像素只保留在内存中，复制时写入系统剪贴板。桌面保护内容取决于 Windows 提供的访问范围；打包应用通过 Windows AppsFolder 和 AppModel API 索引，列表按设置周期自动刷新，个别未登记的应用可能搜不到。

## 构建

在 PowerShell 中从仓库根目录运行：

    Set-Location source
    $env:CGO_ENABLED = '0'
    $env:GOFLAGS = '-tags=mygo_nowebview'
    go test ./...
    go tool mygo vet .
    go tool mygo build -platform windows/amd64

构建产物位于 dist/windows-amd64，包括便携版 WinBox.exe 和安装程序。应用图标源在 source/assets/icon.png，托盘图标为 assets/tray.png，由 `go run tools/icon/main.go` 生成。

设置 `WINBOX_SCREENS` 指向一个目录，再运行 `go test -run TestCaptureScreens`，可以把各界面在浅色与深色下的渲染结果导出为 PNG，便于检查排版。

## 结构

- `source/main.go`：托盘、生命周期与启动参数（`--settings`、`--quick`、`--capture`）。
- `source/launcher.go`、`capture.go`、`settings.go`、`update.go`、`guide.go`：界面。
- `source/internal/apps`：开始菜单与打包应用索引、缓存、拼音与匹配排序。
- `source/internal/everything`：便携 Everything 的下载校验、ES 查询与提权宿主。
- `source/internal/design`：间距、字号、键帽、阴影与材质。
- `source/internal/winapi`：截屏、窗口圆角、图标提取与开机启动等 Win32 封装。
- `source/internal/config`：设置类型、默认值与原子读写。
