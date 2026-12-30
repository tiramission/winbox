package main

import (
	"os/exec"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/icons"
)

func setupView(window func() *mygo.Window, request setupRequest, action, configDirectory string, phase *ui.Signal[setupPhase]) {
	ctx := ui.Current()
	directory := ui.NewSignal(request.directory)
	desktop := ui.NewSignal(false)
	clearData := ui.NewSignal(false)
	problem := ui.NewSignal("")
	choosing := ui.NewSignal(false)
	closeWindow := func() { window().Close() }
	start := func() {
		if phase.Peek() != setupReady || choosing.Peek() {
			return
		}
		next := request
		var err error
		next.directory, err = installDirectory(directory.Peek())
		if err != nil {
			problem.Set(err.Error())
			return
		}
		withDesktop := desktop.Peek()
		removeData := request.uninstall && clearData.Peek()
		problem.Set("")
		phase.Set(setupWorking)
		go func() {
			err := next.run(withDesktop)
			if err != nil {
				ctx.Post(func() {
					problem.Set(err.Error())
					phase.Set(setupReady)
				})
				return
			}
			var cleanupErr error
			if removeData {
				cleanupErr = removeUserData(configDirectory)
			}
			ctx.Post(func() {
				directory.Set(next.directory)
				if cleanupErr != nil {
					problem.Set(cleanupErr.Error())
					phase.Set(setupPartial)
					return
				}
				phase.Set(setupDone)
			})
		}()
	}
	browse := func() {
		path := directory.Peek()
		parent := window()
		choosing.Set(true)
		go func() {
			selected, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent: parent, Title: "选择安装位置", Directory: true, DefaultPath: path,
			})
			ctx.Post(func() {
				choosing.Set(false)
				if err == nil && len(selected) > 0 {
					directory.Set(selected[0])
				}
			})
		}()
	}
	ui.Shortcut(0, ui.KeyEscape, closeWindow)

	root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), design.WindowBackground(), s.Radius(design.RadiusWindow), s.Overflow(s.Clip))
	root.Children(func() {
		design.Ambient()
		setupHeader(action, phase, closeWindow)
		ui.ScrollView().Style(s.Grow(1), s.Shrink(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(design.SpaceXL), s.Gap(design.SpaceM)).Children(func() {
				ui.DynamicOn(phase.Get, func(current setupPhase) {
					switch current {
					case setupWorking:
						setupStatus("正在"+action+" WinBox", "请等待操作完成。", func() {
							ui.Spinner().Style(s.Width(20), s.Height(20))
						})
					case setupDone, setupPartial:
						description := directory.Peek()
						if request.uninstall {
							switch {
							case current == setupPartial:
								description = "程序已移除，用户数据未能完全清除。"
							case clearData.Peek():
								description = "WinBox 和用户数据已移除。"
							default:
								description = "WinBox 已移除，用户数据已保留。"
							}
						}
						setupResult(action+"完成", description, current == setupPartial)
					default:
						if request.uninstall {
							setupUninstallOptions(request.directory, configDirectory, clearData)
						} else {
							design.Card("安装选项", "", func() {
								ui.Text("安装位置").Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted))
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(design.SpaceS)).Children(func() {
									design.Input(ui.TextInput(directory)).Element.Label("安装位置").Style(s.Grow(1), s.MinWidth(0))
									design.Button("浏览…", design.ButtonSecondary).Disabled(choosing).OnClick(browse)
								})
								design.Checkbox(desktop, "创建桌面快捷方式")
							})
						}
					}
				})
				ui.Show(func() bool { return problem.Get() != "" }, func() {
					ui.Text(problem).Style(s.NoWrap(false), s.TextColor(s.Palette.Danger))
				})
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Text.Alpha(0.08)))
		ui.Row().Style(s.Width(s.Fill), s.Padding(design.SpaceM, design.SpaceXL), s.Align(s.Center), s.Gap(design.SpaceS)).Children(func() {
			ui.Spacer()
			ui.DynamicOn(phase.Get, func(current setupPhase) {
				switch current {
				case setupReady:
					design.Button("取消", design.ButtonGhost).OnClick(closeWindow)
					ui.Dynamic(func() {
						label := action
						if clearData.Get() {
							label = "卸载并清除数据"
						}
						button := design.Button(label, design.ButtonPrimary).Disabled(choosing).OnClick(start)
						if clearData.Get() {
							button.Material(glass.Glass{Tint: s.Palette.Danger, Interactive: true}).
								Style(s.TextColor(s.RGB(255, 255, 255)))
						}
					})
				case setupDone, setupPartial:
					if request.uninstall {
						design.Button("完成", design.ButtonPrimary).OnClick(closeWindow)
					} else {
						design.Button("完成", design.ButtonGhost).OnClick(closeWindow)
						design.Button("启动 WinBox", design.ButtonPrimary).OnClick(func() {
							process := exec.Command(filepath.Join(directory.Peek(), "WinBox.exe"))
							if err := process.Start(); err != nil {
								problem.Set("无法启动 WinBox：" + err.Error())
								return
							}
							_ = process.Process.Release()
							closeWindow()
						})
					}
				}
			})
		})
	})
}

func setupHeader(action string, phase *ui.Signal[setupPhase], closeWindow func()) {
	header := ui.Row().Style(s.Width(s.Fill), s.Padding(design.SpaceL, design.SpaceXL), s.Align(s.Center), s.Gap(design.SpaceM),
		s.Background(s.Palette.Accent.Alpha(0.08)))
	header.Children(func() {
		design.AppMark(42)
		design.PageTitle(action + " WinBox")
		ui.Spacer()
		design.IconButton(icons.X(), "关闭", design.IconButtonCompact).
			Disabled(func() bool { return phase.Get() == setupWorking }).OnClick(closeWindow)
	})
	header.DragWindow()
}

func setupUninstallOptions(directory, configDirectory string, clearData *ui.Signal[bool]) {
	design.Card("卸载范围", "", func() {
		setupPath("安装路径", directory)
		ui.Text("程序、开始菜单和桌面快捷方式将一并移除。").
			Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted), s.NoWrap(false))
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Text.Alpha(0.08)))
		if !filepath.IsAbs(configDirectory) {
			setupPath("数据路径", "无法定位用户数据目录")
			design.Checkbox(clearData, "同时清除用户数据").Disabled(true)
			return
		}
		setupPath("数据路径", filepath.Join(configDirectory, userDataFolder))
		design.Checkbox(clearData, "同时清除用户数据")
		ui.Text(func() string {
			if clearData.Get() {
				return "卸载成功后，将删除该目录中的设置、使用记录和 Everything 数据。"
			}
			return "默认保留此目录，其中包含设置、使用记录和 Everything 数据。"
		}).Style(s.FontSize(design.FontHint), s.NoWrap(false), s.TextColor(s.Palette.TextMuted),
			s.When(clearData.Get, s.TextColor(s.Palette.Danger)))
	})
}

func setupPath(label, path string) {
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(design.SpaceXS)).Children(func() {
		ui.Text(label).Style(s.FontSize(design.FontBody), s.FontWeight(s.Semibold))
		ui.Text(path).Style(s.Width(s.Fill), s.MinWidth(0), s.NoWrap(false), s.Padding(design.SpaceS),
			s.FontSize(design.FontBody), s.Radius(design.RadiusControl), s.Background(s.Palette.Text.Alpha(0.05)),
			s.BorderWidth(1), s.BorderColor(s.Palette.Text.Alpha(0.08))).Selectable()
	})
}

func setupResult(title, description string, partial bool) {
	glyph, tone := icons.Check, s.Palette.Success
	if partial {
		glyph, tone = icons.TriangleAlert, s.Palette.Warning
	}
	setupStatus(title, description, func() {
		tile := ui.Box().Style(s.Width(34), s.Height(34), s.Radius(17), s.Align(s.Center), s.Justify(s.Center),
			s.Background(tone.Alpha(0.14)))
		tile.Children(func() {
			ui.Icon(glyph()).Style(s.Width(17), s.Height(17), s.TextColor(tone))
		})
	})
}

func setupStatus(title, description string, leading func()) {
	card := ui.Row().Style(s.Width(s.Fill), s.Padding(design.SpaceL), s.Align(s.Center), s.Gap(design.SpaceM), s.Radius(design.RadiusCard),
		s.BorderWidth(1), s.BorderColor(s.Palette.Text.Alpha(0.06)))
	card.Material(design.CardGlass())
	card.Style(s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 10, Spread: 0, Color: s.Palette.Text.Alpha(0.05)}))
	card.Children(func() {
		ui.Box().Style(s.Width(34), s.Height(34), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(leading)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(design.SpaceXS)).Children(func() {
			ui.Text(title).Style(s.FontSize(design.FontCard), s.FontWeight(s.Bold))
			ui.Text(description).Style(s.FontSize(design.FontHint), s.NoWrap(false), s.TextColor(s.Palette.TextMuted))
		})
	})
}
