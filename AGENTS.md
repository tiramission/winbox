# WinBox 项目约定

- 开始功能开发前阅读 [PRD.md](PRD.md)。功能范围、交互流程和验收标准以 PRD 为准。
- 使用纯 Go 和 MyGo 原生界面。优先使用 MyGo 自带的控件和主题，默认跟随 Windows 的浅色或深色外观。界面的视觉体系是 MyGo `plugins/glass` 的 Liquid Glass 液态玻璃设计：常规窗口先铺 `design.Ambient()` 极光底衬（铺满整窗的渐变色洗加多色光晕，浅色下不留纯白底色），浮动窗口用 `design.FloatingRoot`/`design.FloatingPane` 提供自己的底衬与圆角裁切，玻璃只用于窗口底衬、侧栏、卡片和浮动栏等表面层；轮廓交给玻璃材质自身的边沿，不在玻璃表面、卡片或键帽上再叠加额外描边和投影；这些表面上的按钮、输入框、下拉、开关、复选框、分段控件和进度条在 `internal/design`（`glass.go`、`controls.go`、`design.go`）里用半透明色调填充实现，不用会露出不透明白底的原生表面样式，避免玻璃叠玻璃和小块玻璃彼此紧贴；新界面沿用这套材质、圆角和间距，不要回退到纯色背景的描边卡片。应用内的共用样式集中在 `internal/design`，系统集成由 MyGo 及 Go 封装的 Windows API 负责。发布构建使用 `CGO_ENABLED=0` 和 `mygo_nowebview`。
- MyGo 相关技能统一通过 `go tool mygo install-skills ..` 管理（在 `source` 目录运行），不手写或单独复制官方指南副本；每当 `source/go.mod` 中的 MyGo 版本发生变更，都必须重新运行该命令安装或更新技能，使技能与所用 MyGo 版本保持一致。具体指南用 `go tool mygo skills get <name>` 从项目固定的 CLI 读取。
- 快速运行和截图贴图各自管理快捷键、窗口和状态。两者共用托盘、设置面板和应用生命周期。
- 涉及全局热键、中文输入法、贴图置顶与焦点或混合 DPI 的改动，按 PRD 在 Windows 实机验证。跨屏截图覆盖不同缩放比例，以及副屏位于主屏左侧的布局。交付时注明尚未实测的场景。
- 未经用户明确指定，不得擅自发版。发版包括创建或推送版本 tag、触发 Release 工作流，以及发布或编辑 GitHub Release。用户要求提交、推送代码或构建产物时，不代表授权发版。
- 每完成一项用户可见的功能、修复或设置变更，及时在 [CHANGELOG.md](CHANGELOG.md) 的 `[Unreleased]` 段落补一条；发版时再把该段落整理为对应版本。不要等到发版前才补记。
- 修改功能范围、交互流程、设置项或验收标准时，同步更新 [PRD.md](PRD.md) 对应章节，避免文档与实际实现出现明显差异。发现 PRD 与实现不一致时，以实际实现为准修正文档，不要保留过时描述。
- [README.md](README.md) 是面向使用者的功能概览。新增或移除用户可见的功能入口或页面、安装或构建方式变化、已知限制变化时，检查并更新 README 对应章节；纯内部或细节调整以 CHANGELOG 和 PRD 为准，不必逐条改写 README。
