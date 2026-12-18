package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/icons"
)

func commandIcon(phase commandPhase, running bool) func() *ui.SVG {
	switch phase {
	case commandStarting, commandStopping:
		return icons.RefreshCw
	}
	if running {
		return icons.CircleStop
	}
	return icons.Play
}

func (l *launcher) itemIcon(item target) ui.Element {
	if item.Kind == kindAction {
		color := s.Palette.TextMuted
		switch {
		case l.commandPhase != commandIdle:
			color = s.Palette.Accent
		case l.commandRunning:
			color = s.Palette.Success
		}
		return ui.Icon(commandIcon(l.commandPhase, l.commandRunning)).Style(s.Width(16), s.Height(16), s.TextColor(color))
	}
	if item.Icon != nil {
		if l.icons == nil {
			l.icons = map[string]*ui.Bitmap{}
		}
		bitmap := l.icons[item.Path]
		if bitmap == nil {
			bitmap = ui.NewBitmap(item.Icon)
			l.icons[item.Path] = bitmap
		}
		return ui.Image(bitmap).Element.Style(s.Width(18), s.Height(18))
	}
	return ui.Icon(iconFor(item.Kind)).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
}

func iconFor(kind string) func() *ui.SVG {
	switch kind {
	case kindURL:
		return icons.Globe
	case kindPath, kindFolder:
		return icons.Folder
	case kindFile:
		return icons.FileText
	case kindAction:
		return icons.Power
	}
	return icons.AppWindow
}

func sourceIcon(source string) func() *ui.SVG {
	switch source {
	case sourceStartMenu:
		return icons.PanelsTopLeft
	case sourceDesktop:
		return icons.Monitor
	case sourceAppsFolder:
		return icons.Boxes
	case sourceDirect:
		return icons.Keyboard
	case sourceEverything:
		return icons.FileSearch
	case sourceCommand:
		return icons.Zap
	default:
		return icons.CircleQuestionMark
	}
}

func kindIcon(kind string) func() *ui.SVG {
	switch kind {
	case kindApp:
		return icons.AppWindow
	case kindURL:
		return icons.Globe
	case kindPath, kindFolder:
		return icons.Folder
	case kindFile:
		return icons.FileText
	case kindUWP:
		return icons.Package
	case kindAction:
		return icons.Power
	default:
		return icons.AppWindow
	}
}

func kindLabel(kind string) string {
	switch kind {
	case kindApp:
		return "传统应用"
	case kindURL:
		return "网址"
	case kindPath:
		return "路径"
	case kindUWP:
		return "打包应用"
	case kindFile:
		return "文件"
	case kindFolder:
		return "文件夹"
	case kindAction:
		return "操作"
	}
	return "传统应用"
}

func sourceLabel(source string) string {
	switch source {
	case sourceStartMenu:
		return "开始菜单"
	case sourceDesktop:
		return "桌面"
	case sourceAppsFolder:
		return "应用列表"
	case sourceDirect:
		return "直接输入"
	case sourceEverything:
		return "Everything"
	case sourceCommand:
		return "快捷操作"
	default:
		return "其他来源"
	}
}

func sourceDescription(source string) string {
	switch source {
	case sourceStartMenu:
		return "此结果来自 Windows 开始菜单中的快捷方式。"
	case sourceDesktop:
		return "此结果来自个人或公共桌面上的快捷方式。"
	case sourceAppsFolder:
		return "此结果来自 Windows 已安装的打包应用列表。"
	case sourceDirect:
		return "此结果由搜索框中直接输入的网址或路径生成。"
	case sourceEverything:
		return "此结果由 WinBox 自己的 Everything 索引搜索得到。"
	case sourceCommand:
		return "此结果由 WinBox 提供，用于快速启停文件搜索。"
	default:
		return "此标签说明搜索结果的来源。"
	}
}

func kindDescription(kind string) string {
	switch kind {
	case kindApp:
		return "传统应用：通过普通 Windows 桌面程序启动，Shift+Enter 在资源管理器中打开应用所在位置。"
	case kindUWP:
		return "打包应用：通过 Windows 应用包注册和启动，Shift+Enter 在资源管理器中打开应用所在位置。"
	case kindURL:
		return "网址：将在默认浏览器中打开。"
	case kindPath:
		return "本地路径：将在 Windows 中打开。"
	case kindFile:
		return "文件：用默认程序打开，Shift+Enter 在资源管理器中定位。"
	case kindFolder:
		return "文件夹：在资源管理器中打开，Shift+Enter 定位到上一级。"
	case kindAction:
		return "操作：按 Enter 执行，不会打开文件；执行期间窗口保持打开。"
	default:
		return "此标签说明结果的应用类型。"
	}
}

func resultDetailTooltip(item target, visibleDetail string) string {
	if (item.Source != sourceStartMenu && item.Source != sourceDesktop) || item.TargetPath == "" {
		return visibleDetail
	}
	tooltip := "快捷方式目标位置：" + item.TargetPath
	if item.Kind == kindUWP && visibleDetail != "" {
		tooltip += "\n应用包位置：" + visibleDetail
	}
	return tooltip
}

func (l *launcher) refreshView() {
	l.resultsRevision.Update(func(n uint64) uint64 { return n + 1 })
}

func (l *launcher) view() {
	root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(launcherPadding), s.Gap(launcherGap), design.WindowBackground())
	root.Children(func() {
		field := ui.Box().Style(s.Width(s.Fill), s.Height(launcherInput))
		field.Children(func() {
			input := ui.TextInput(&l.queryInput).Search().Placeholder(func() string {
				l.resultsRevision.Get()
				if l.preferences.Everything.Enabled {
					return "搜索应用、文件，或输入网址、本地路径"
				}
				return "搜索应用，或输入网址、本地路径"
			})
			input.Element.Ref(&l.input).AutoFocus().Label("快速运行搜索").Style(s.Width(s.Fill))
			input.OnChange(func() {
				l.query = l.queryInput.Peek()
				l.problem, l.pendingPower = "", ""
				l.filter()
				l.fit()
				l.refreshView()
			}).OnTextKey(func(key ui.TextKey) bool {
				switch {
				case key.Key == ui.KeyEnter && key.Mods&ui.Ctrl != 0:
					l.open(l.selected, openCopy)
				case key.Key == ui.KeyEnter && key.Mods&ui.Shift != 0:
					l.open(l.selected, openReveal)
				case key.Key == ui.KeyEnter:
					l.activate(l.selected)
				case key.Key == ui.KeyDown:
					l.move(1)
				case key.Key == ui.KeyUp:
					l.move(-1)
				case key.Key == ui.KeyD && key.Mods == ui.Ctrl:
					l.toggleDetails()
				case key.Key == ui.KeyE && key.Mods == ui.Ctrl:
					l.openFileSettings()
				case key.Key == ui.KeyEscape:
					if l.query != "" {
						l.clear()
					} else {
						l.dismiss()
					}
				default:
					return false
				}
				return true
			})
			ui.Show(func() bool { return l.queryInput.Get() != "" }, func() {
				ui.Box().Style(s.Position(s.Absolute), s.Right(6), s.Top(7)).Children(func() {
					design.IconButton(icons.X(), "清除搜索", design.IconButtonCompact).OnClick(func() { l.clear(); l.input.Focus() })
				})
			})
		})
		ui.DynamicOn(l.resultsRevision.Get, func(_ uint64) {
			if l.problem != "" {
				ui.Text(l.problem).Style(s.FontSize(design.FontButton), s.TextColor(s.Palette.Danger), s.NoWrap(false))
			}
			if len(l.results) == 0 {
				l.emptyState()
			} else {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					for i, item := range l.results {
						row := ui.ButtonBase().Label(item.Name).OnClick(func() { l.activate(i) })
						row.ContextMenu(func(m *ui.Menu) {
							m.Item("打开").OnClick(func() { l.activate(i) })
							if _, ok := launcherRevealAction(item); ok {
								m.Item(resultRevealLabel(item)).OnClick(func() { l.open(i, openReveal) })
							}
						})
						row.Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill), s.MinWidth(0), s.Height(launcherRow), s.Gap(design.SpaceM), s.Padding(design.SpaceS, design.SpaceS), s.Radius(design.RadiusControl), s.Overflow(s.Clip))
						if i == l.selected {
							row.Style(s.Background(s.Palette.Accent.Alpha(0.10)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.28)))
						} else {
							row.Style(s.Hover(s.Background(s.Palette.Text.Alpha(0.05))))
						}
						row.Children(func() {
							if i == l.selected {
								design.SelectionMark()
							}
							tile := ui.Box().Style(s.Width(26), s.Height(26), s.Radius(design.RadiusControl), s.Align(s.Center), s.Justify(s.Center))
							switch {
							case item.Kind == kindAction && l.commandPhase != commandIdle:
								tile.Style(s.Background(s.Palette.Accent.Alpha(0.10)))
							case item.Kind == kindAction && l.commandRunning:
								tile.Style(s.Background(s.Palette.Success.Alpha(0.12)))
							case i == l.selected:
								tile.Style(s.Background(s.Palette.Accent.Alpha(0.14)))
							default:
								tile.Style(s.Background(s.Palette.Text.Alpha(0.06)))
							}
							tile.Children(func() {
								l.itemIcon(item)
							})
							ui.Column().Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0), s.Gap(1), s.Overflow(s.Clip)).Children(func() {
								ui.Text(item.Name).Style(s.FontSize(design.FontBody), s.Width(s.Fill), s.MinWidth(0), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"))
								if !l.preferences.HideResultDetails {
									detail := item.Path
									if item.Kind == kindUWP || item.Kind == kindAction {
										detail = item.DetailPath
									}
									if detail != "" {
										path := ui.Text(detail).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill), s.MinWidth(0), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"))
										path.Tooltip(resultDetailTooltip(item, detail))
									}
								}
							})
							ui.Row().Style(s.NoShrink(true), s.Gap(design.SpaceXS), s.Align(s.Center)).Children(func() {
								l.resultMarker(sourceIcon(item.Source), "来源："+sourceLabel(item.Source), sourceDescription(item.Source), s.Palette.Accent.Alpha(0.09))
								l.resultMarker(kindIcon(item.Kind), "类型："+kindLabel(item.Kind), kindDescription(item.Kind), s.Palette.Text.Alpha(0.055))
							})
						})
					}
				})
			}
			ui.Row().Style(s.Width(s.Fill), s.Height(launcherFooter), s.Gap(design.SpaceL), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.NoShrink(true), s.Gap(design.SpaceS), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.Accent))
					ui.Text("WinBox").Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
					if l.preferences.Everything.Enabled {
						l.everythingStatus()
					}
				})
				ui.Spacer()
				l.hint("↑↓", "选择")
				l.hint("Enter", "打开")
				if l.query != "" {
					l.hint("Esc", "清空")
				} else {
					l.hint("Esc", "关闭")
				}
				// When the selected result can be located, Shift+Enter is more
				// useful than the details toggle, which still works.
				if l.selectedRevealable() {
					l.hint("Shift+Enter", "定位")
				} else {
					detailState := "开"
					if l.preferences.HideResultDetails {
						detailState = "关"
					}
					l.hint("Ctrl+D", "详情 "+detailState)
				}
			})
		})
	})
}

// everythingStatus is the footer chip beside the WinBox mark: a colored dot
// and the file search state, kept left of the shortcut hints so neither hides
// the other.
func (l *launcher) everythingStatus() {
	label := "Everything 已停止"
	color := s.Palette.TextMuted
	switch l.commandPhase {
	case commandStarting:
		label, color = "Everything 正在启动…", s.Palette.Accent
	case commandStopping:
		label, color = "Everything 正在停止…", s.Palette.Accent
	default:
		if l.commandRunning {
			label, color = "Everything 运行中", s.Palette.Success
		}
	}
	chip := ui.Row().Style(s.NoShrink(true), s.Gap(design.SpaceXS), s.Align(s.Center)).Label(label)
	chip.Children(func() {
		ui.Box().Style(s.Width(7), s.Height(7), s.Radius(3.5), s.NoShrink(true), s.Background(color))
		ui.Text(label).Style(s.FontSize(design.FontHint), s.TextColor(color), s.NoWrap(true), s.MaxLines(1))
	})
	chip.Tooltip("文件搜索状态；Ctrl+E 打开文件搜索设置")
}

func resultRevealLabel(item target) string {
	if item.Kind == kindApp || item.Kind == kindUWP {
		return "打开应用所在位置"
	}
	return "打开所在位置"
}

func (l *launcher) resultMarker(icon func() *ui.SVG, label, description string, background s.Color) {
	badge := ui.Box().Style(s.Width(25), s.Height(25), s.NoShrink(true), s.Radius(design.RadiusControl), s.Align(s.Center), s.Justify(s.Center), s.Background(background))
	badge.Children(func() {
		glyph := ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted)).Label(label)
		glyph.Tooltip(description)
	})
}

func (l *launcher) hint(key, label string) {
	ui.Row().Style(s.Gap(design.SpaceXS)).Children(func() {
		design.Keycap(key)
		ui.Text(label).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
	})
}

func (l *launcher) emptyState() {
	if !l.preferences.SearchEnabled() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(design.SpaceS)).Children(func() {
			ui.Icon(icons.SearchX).Style(s.Width(22), s.Height(22), s.TextColor(s.Palette.TextMuted))
			ui.Text("所有搜索源已关闭").Style(s.FontSize(design.FontBody))
			ui.Text("在设置里重新打开内置操作、开始菜单、打包应用、网址或路径").Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
		})
		return
	}
	message, hint := "输入应用名称开始搜索", "也可以粘贴网址或本地路径"
	switch {
	case l.loading:
		message, hint = "正在读取开始菜单…", "很快就好"
	case l.query != "":
		message, hint = "没有找到「"+l.query+"」", "换个关键词，或直接输入完整路径"
	}
	design.StateBlock(icons.Search, message, hint)
}
