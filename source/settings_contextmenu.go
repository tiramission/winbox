package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/contextmenu"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/icons"
)

// contextMenuState caches the packaged apps that register Windows 11 context
// menu commands. The packages are read on demand — opening the page, the
// refresh button — never while drawing.
type contextMenuState struct {
	loaded   bool
	loading  bool
	packages []contextmenu.Package
	query    ui.Signal[string]
	previews map[string]*contextMenuPreview
}

const contextMenuPreviewTimeout = 5 * time.Second

type contextMenuPreview struct {
	open    bool
	loading bool
	loaded  bool
	items   []contextMenuPreviewItem
	problem string
}

type contextMenuPreviewItem struct {
	verb    string
	sample  string
	title   string
	problem string
	icon    *ui.Bitmap
}

func (a *application) loadContextMenu() {
	if a.contextMenuState.loading {
		return
	}
	a.contextMenuState.loading = true
	if a.settings != nil {
		a.refreshSettingsView()
	}
	go func() {
		packages, _ := contextmenu.Scan()
		mygo.RunOnMain(func() {
			a.contextMenuState.loading = false
			a.contextMenuState.loaded = true
			a.contextMenuState.packages = packages
			a.contextMenuState.previews = map[string]*contextMenuPreview{}
			a.contextMenuIcons = map[string]*ui.Bitmap{}
			if a.settings != nil {
				a.refreshSettingsView()
			}
		})
	}()
}

func (a *application) ensureContextMenu() {
	if !a.contextMenuState.loaded && !a.contextMenuState.loading {
		a.loadContextMenu()
	}
}

func (a *application) filteredContextMenuPackages() []contextmenu.Package {
	terms := strings.Fields(strings.ToLower(strings.TrimSpace(a.contextMenuState.query.Get())))
	if len(terms) == 0 {
		return a.contextMenuState.packages
	}
	var visible []contextmenu.Package
	for _, pkg := range a.contextMenuState.packages {
		haystack := strings.ToLower(contextMenuSearchText(pkg))
		matches := true
		for _, term := range terms {
			if !strings.Contains(haystack, term) {
				matches = false
				break
			}
		}
		if matches {
			visible = append(visible, pkg)
		}
	}
	return visible
}

func contextMenuSearchText(pkg contextmenu.Package) string {
	parts := []string{pkg.Name, pkg.PackageID, pkg.FamilyName, pkg.Publisher, pkg.Version, pkg.InstallLocation}
	for _, item := range pkg.Items {
		parts = append(parts, item.Verb, item.CLSID)
		for _, kind := range item.Types {
			parts = append(parts, kind, contextMenuTypeName(kind))
		}
	}
	return strings.Join(parts, " ")
}

func (a *application) contextMenuSettingsGroups() []settingsGroup {
	return []settingsGroup{{ID: "context-menu", Items: []settingsItem{{
		ID: "context-menu-apps", Title: "打包应用右键菜单",
		Description: "只读查看 Windows 11 新版右键菜单中的 AppX / MSIX 打包应用。",
		Keywords:    []string{"右键", "右键菜单", "上下文菜单", "快捷菜单", "appx", "msix", "打包应用", "资源管理器", "contextmenu", "context menu", "explorer"},
		Build: func() {
			design.IconButton(icons.ChevronRight(), "打开右键菜单", design.IconButtonPlain).OnClick(func() { a.openCategory(categoryContextMenu) })
		},
	}}}}
}

func (a *application) contextMenuView() {
	state := &a.contextMenuState
	packages := ui.NewMemoFunc(func() []contextmenu.Package {
		a.settingsRevision.Get()
		return a.filteredContextMenuPackages()
	}, nil)
	settingsRecords(categoryContextMenu, func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(design.SpaceS)).Children(func() {
			ui.TextInput(&state.query).Search().Placeholder("搜索名称、发布者或菜单项").Element.Label("搜索右键菜单打包应用").Style(s.Grow(1), s.MinWidth(0))
			design.IconButton(icons.RefreshCw(), "刷新右键菜单应用", design.IconButtonPlain).Style(s.NoShrink(true)).
				Disabled(func() bool { a.settingsRevision.Get(); return state.loading }).OnClick(a.loadContextMenu)
		})
		ui.Text(func() string {
			visible := len(packages.Get())
			if state.loading {
				return "正在读取打包应用…"
			}
			if len(state.packages) == 0 {
				return "0 个打包应用 · 只读查看"
			}
			if strings.TrimSpace(state.query.Get()) != "" {
				return fmt.Sprintf("%d / %d 个打包应用 · 只读查看", visible, len(state.packages))
			}
			return fmt.Sprintf("%d 个打包应用 · 只读查看", visible)
		}).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
	}, func() {
		ui.Dynamic(func() {
			visible := packages.Get()
			if len(visible) == 0 {
				if state.loading {
					return
				}
				if strings.TrimSpace(state.query.Get()) == "" {
					design.StateBlock(icons.ContextMenu, "没有找到右键菜单打包应用", "Windows 11 新版右键菜单中尚未注册 AppX / MSIX 打包应用")
				} else {
					design.StateBlock(icons.SearchX, "没有匹配的打包应用", "试试其他关键词")
				}
				return
			}
			settingsRowsCard().Children(func() {
				for i, pkg := range visible {
					if i > 0 {
						settingsRowDivider()
					}
					ui.Box().Key(pkg.PackageID).Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
						a.contextMenuRow(pkg)
						if preview := state.previews[pkg.PackageID]; preview != nil && preview.open {
							ui.Box().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(0, 0, design.SpaceS, 0)).Children(func() {
								a.contextMenuPreviewPanel(preview)
							})
						}
					})
				}
			})
		})
	})
}

func (a *application) contextMenuRow(pkg contextmenu.Package) {
	icon := icons.ChevronRight()
	actionLabel := "预览 " + pkg.Name + " 的菜单项"
	if preview := a.contextMenuState.previews[pkg.PackageID]; preview != nil && preview.open {
		icon = icons.ChevronDown()
		actionLabel = "收起 " + pkg.Name + " 的菜单项"
	}
	settingsRecordRow(pkg.Name, contextMenuDetail(pkg), fmt.Sprintf("%d 项", len(pkg.Items)),
		contextMenuHint(pkg), a.contextMenuIcon(pkg), icons.ContextMenu, s.Palette.Accent, false, false, func() {
			design.IconButton(icon, actionLabel, design.IconButtonCompact).OnClick(func() { a.toggleContextMenuPreview(pkg) })
		})
}

func (a *application) toggleContextMenuPreview(pkg contextmenu.Package) {
	state := &a.contextMenuState
	if state.previews == nil {
		state.previews = map[string]*contextMenuPreview{}
	}
	preview := state.previews[pkg.PackageID]
	if preview == nil {
		preview = &contextMenuPreview{}
		state.previews[pkg.PackageID] = preview
	}
	if preview.open {
		preview.open = false
		a.refreshSettingsView()
		return
	}
	preview.open = true
	if preview.loaded || preview.loading {
		a.refreshSettingsView()
		return
	}
	preview.loading = true
	a.refreshSettingsView()
	go func() {
		type outcome struct {
			items []contextmenu.PreviewItem
			err   error
		}
		done := make(chan outcome, 1)
		go func() {
			items, err := contextmenu.Preview(pkg)
			done <- outcome{items: items, err: err}
		}()
		var result outcome
		select {
		case result = <-done:
		case <-time.After(contextMenuPreviewTimeout):
			result.err = errors.New("读取超时，请稍后重试")
		}
		mygo.RunOnMain(func() {
			preview.loading = false
			preview.loaded = true
			preview.problem = ""
			preview.items = nil
			if result.err != nil {
				preview.problem = result.err.Error()
			} else {
				items := make([]contextMenuPreviewItem, 0, len(result.items))
				for _, item := range result.items {
					rendered := contextMenuPreviewItem{
						verb: item.Verb, sample: item.SampleType, title: item.Title, problem: item.Problem,
					}
					if item.Icon != nil {
						rendered.icon = ui.NewBitmap(item.Icon)
					}
					items = append(items, rendered)
				}
				preview.items = items
			}
			if a.settings != nil {
				a.refreshSettingsView()
			}
		})
	}()
}

func (a *application) contextMenuPreviewPanel(preview *contextMenuPreview) {
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(design.SpaceS),
		s.Padding(design.SpaceS, design.SpaceM, design.SpaceM, design.SpaceM),
		s.Background(s.Palette.Background), s.Radius(design.RadiusControl),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.7))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(design.SpaceS)).Children(func() {
			ui.Text("菜单项预览").Style(s.FontSize(design.FontHint), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
			ui.Spacer()
			ui.Text("按示例项目读取，不会执行命令").Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
		})
		if preview.loading && !preview.loaded {
			ui.Text("正在读取菜单预览…").Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
			return
		}
		if preview.problem != "" {
			ui.Text("无法读取菜单预览："+preview.problem).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted), s.NoWrap(false))
			return
		}
		if len(preview.items) == 0 {
			ui.Text("没有可预览的菜单命令").Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
			return
		}
		for _, item := range preview.items {
			contextMenuPreviewRow(item)
		}
	})
}

func contextMenuPreviewRow(item contextMenuPreviewItem) {
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(design.SpaceS)).Children(func() {
		ui.Box().Style(s.Width(20), s.Height(20), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			if item.icon != nil {
				ui.Image(item.icon).Style(s.Width(16), s.Height(16))
			} else {
				ui.Icon(icons.Command).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
			}
		})
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			if item.title != "" {
				ui.Text(item.title).Style(s.FontSize(design.FontBody), s.TextColor(s.Palette.Text), s.NoWrap(false))
				details := make([]string, 0, 2)
				if verb := strings.TrimSpace(item.verb); verb != "" {
					details = append(details, verb)
				}
				if sample := contextMenuSampleLabel(item.sample); sample != "" {
					details = append(details, "示例："+sample)
				}
				if len(details) > 0 {
					ui.Text(strings.Join(details, " · ")).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted), s.NoWrap(false))
				}
				return
			}
			verb := strings.TrimSpace(item.verb)
			if verb == "" {
				verb = "菜单命令"
			}
			ui.Text(verb).Style(s.FontSize(design.FontBody), s.TextColor(s.Palette.TextMuted), s.NoWrap(false))
			problem := strings.TrimSpace(item.problem)
			if problem == "" {
				problem = "未返回菜单文字"
			}
			ui.Text(problem).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted), s.NoWrap(false))
		})
	})
}

func contextMenuSampleLabel(sample string) string {
	sample = strings.TrimSpace(sample)
	if sample == "" {
		return ""
	}
	if strings.HasPrefix(sample, ".") {
		return sample + " 文件"
	}
	return contextMenuTypeName(sample)
}

func (a *application) contextMenuIcon(pkg contextmenu.Package) *ui.Bitmap {
	if pkg.Icon == nil {
		return nil
	}
	if a.contextMenuIcons == nil {
		a.contextMenuIcons = map[string]*ui.Bitmap{}
	}
	if bitmap, ok := a.contextMenuIcons[pkg.PackageID]; ok {
		return bitmap
	}
	bitmap := ui.NewBitmap(pkg.Icon)
	a.contextMenuIcons[pkg.PackageID] = bitmap
	return bitmap
}

func contextMenuDetail(pkg contextmenu.Package) string {
	var parts []string
	if scope := contextMenuScope(pkg); scope != "" {
		parts = append(parts, scope)
	}
	if publisher := strings.TrimSpace(pkg.Publisher); publisher != "" {
		parts = append(parts, publisher)
	}
	if len(parts) == 0 && strings.TrimSpace(pkg.Version) != "" {
		parts = append(parts, strings.TrimSpace(pkg.Version))
	}
	return strings.Join(parts, " · ")
}

func contextMenuScope(pkg contextmenu.Package) string {
	var names, extensions []string
	seen := map[string]bool{}
	for _, item := range pkg.Items {
		for _, raw := range item.Types {
			key := strings.ToLower(strings.TrimSpace(raw))
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			if strings.HasPrefix(raw, ".") {
				extensions = append(extensions, raw)
				continue
			}
			names = append(names, contextMenuTypeName(raw))
		}
	}
	if len(extensions) > 3 {
		names = append(names, fmt.Sprintf("%d 个文件类型", len(extensions)))
	} else {
		names = append(names, extensions...)
	}
	return strings.Join(names, "、")
}

func contextMenuTypeName(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "*":
		return "所有文件"
	case "directory":
		return "文件夹"
	case "directory\\background":
		return "文件夹背景"
	case "drive":
		return "驱动器"
	case "network":
		return "网络位置"
	case "computer":
		return "此电脑"
	case "library":
		return "库"
	}
	return raw
}

func contextMenuItemTypeLabel(raw string) string {
	name := contextMenuTypeName(raw)
	if name == raw {
		return raw
	}
	return name + "（" + raw + "）"
}

func contextMenuHint(pkg contextmenu.Package) string {
	var lines []string
	if pkg.PackageID != "" {
		lines = append(lines, "包标识："+pkg.PackageID)
	}
	if publisher := strings.TrimSpace(pkg.Publisher); publisher != "" {
		lines = append(lines, "发布者："+publisher)
	}
	version := strings.TrimSpace(pkg.Version)
	if architecture := strings.TrimSpace(pkg.Architecture); architecture != "" {
		if version != "" {
			version += "（" + architecture + "）"
		} else {
			version = architecture
		}
	}
	if version != "" {
		lines = append(lines, "版本："+version)
	}
	if pkg.InstallLocation != "" {
		lines = append(lines, "安装位置："+pkg.InstallLocation)
	}
	lines = append(lines, "菜单项：")
	for _, item := range pkg.Items {
		verb := strings.TrimSpace(item.Verb)
		if verb == "" {
			verb = "未命名命令"
		}
		line := "· " + verb
		if item.CLSID != "" {
			line += "（CLSID " + item.CLSID + "）"
		}
		lines = append(lines, line)
		if len(item.Types) > 0 {
			labels := make([]string, 0, len(item.Types))
			for _, kind := range item.Types {
				labels = append(labels, contextMenuItemTypeLabel(kind))
			}
			lines = append(lines, "  范围："+strings.Join(labels, "、"))
		}
	}
	return strings.Join(lines, "\n")
}
