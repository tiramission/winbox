package main

import (
	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/Cyenoch/mygoui"
	"github.com/Cyenoch/mygoui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/winapi"
)

// guideKeyColumn is the width every keycap column in the guide shares, so the
// labels beside them line up however long a shortcut is.
const guideKeyColumn = 96

func (a *application) showGuide() {
	if a.guide != nil {
		a.guide.Show()
		return
	}
	a.guide = mygo.NewWindow(mygo.WindowOptions{
		Title: "欢迎使用 WinBox", Width: 500, Height: 580, MinWidth: 460, MinHeight: 560,
		Frameless: true, Transparent: true, Vibrancy: mygo.VibrancyGlass,
		Content: ui.View(func(c *ui.Context) { a.guideView(c, a.dismissGuide) }),
	})
	winapi.RoundWindow(a.guide.NativeHandle())
	winapi.TrimCaption(a.guide.NativeHandle())
	design.FadeIn(a.guide)
	a.guide.OnClosed(func() { a.guide = nil })
	a.guide.Show()
	a.guide.Focus()
}

// guideView is the first-run window: what WinBox does, the two shortcuts, the
// keys worth knowing, and a way into the settings page.
func (a *application) guideView(c *ui.Context, close func()) {
	design.ApplyVibrant(c)
	t := theme.Colors(c)
	ui.Column(c).Fill().Padding(design.SpaceL, design.SpaceL, design.SpaceL, design.SpaceL).Gap(design.SpaceM).Children(func() {
		a.guideTitleBar(c, close)
		ui.Column(c).FillWidth().Padding(0, design.SpaceXS, 0, 0).Gap(design.SpaceS).Children(func() {
			design.PageTitle(c, "欢迎使用 WinBox")
			mygoui.Typography(c, "两个快捷键，覆盖两件事：找东西，和把屏幕上的东西留下来。", mygoui.TypographyOptions{Type: theme.TypeBody, Muted: true})
		})
		ui.Column(c).FillWidth().Gap(design.SpaceM).Children(func() {
			design.Card(c, "快捷键", "随时可以在设置里修改", func() {
				a.guideShortcut(c, 0, "快速运行", "唤起搜索窗口，输入名称、网址或路径")
				a.guideShortcut(c, 1, "截图贴图", "框选屏幕，复制或贴在窗口上方对照")
			})
			design.Card(c, "几个好用的键", "", func() {
				a.guideKey(c, "↑↓", "在结果之间移动")
				a.guideKey(c, "Enter", "打开选中的结果")
				a.guideKey(c, "Esc", "取消框选；搜索时先清空再收起")
				a.guideKey(c, "F2", "截图后直接贴图")
				a.guideKey(c, "Ctrl+C", "截图后复制到剪贴板")
			})
		})
		ui.Spacer(c)
		ui.Box(c).FillWidth().Height(1).Background(t.Border)
		ui.Row(c).FillWidth().Gap(design.SpaceS).AlignItems(ui.Center).Padding(0, design.SpaceXS, 0, 0).Children(func() {
			mygoui.Typography(c, "WinBox 常驻托盘，右键图标可以打开菜单", mygoui.TypographyOptions{Type: theme.TypeBodySM, Muted: true, Truncate: true})
			ui.Spacer(c)
			mygoui.Button(c, mygoui.ButtonOptions{Label: "去设置修改", Variant: mygoui.ButtonSecondary, OnClick: func() {
				close()
				a.showSettings()
			}})
			mygoui.Button(c, mygoui.ButtonOptions{Label: "知道了", OnClick: close})
		})
	})
}

// guideTitleBar is the window's own row: the mark, the product name and a
// close button, all of which drag the window.
func (a *application) guideTitleBar(c *ui.Context, close func()) {
	bar := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceS)
	bar.Children(func() {
		if icon := appIconBitmap(); icon != nil {
			mygoui.Image(c, mygoui.ImageOptions{Source: icon, Label: "WinBox", Width: 20, Height: 20, Radius: 5})
		}
		mygoui.Typography(c, "WinBox", mygoui.TypographyOptions{Type: theme.TypeBody, Weight: theme.WeightSemibold})
		ui.Spacer(c)
		design.IconButton(c, lucide.X(), "关闭", close)
	})
	bar.DragWindow()
}

// guideShortcut is one row of the shortcut card: a keycap in a fixed column,
// then the feature and what it does.
func (a *application) guideShortcut(c *ui.Context, index int, title, hint string) {
	ui.Row(c).FillWidth().Gap(design.SpaceM).AlignItems(ui.Center).Padding(0, design.SpaceXS, 0, design.SpaceXS).Children(func() {
		ui.Row(c).Width(guideKeyColumn).Shrink(0).AlignItems(ui.Center).Children(func() {
			design.Keycap(c, a.preferences.Features[index].Key)
		})
		ui.Column(c).Gap(1).MinWidth(0).Children(func() {
			mygoui.Typography(c, title, mygoui.TypographyOptions{Type: theme.TypeBody})
			mygoui.Typography(c, hint, mygoui.TypographyOptions{Type: theme.TypeBodySM, Muted: true})
		})
	})
}

// guideKey is one row of the key-reference card, aligned like guideShortcut.
func (a *application) guideKey(c *ui.Context, key, text string) {
	ui.Row(c).FillWidth().Gap(design.SpaceM).AlignItems(ui.Center).Padding(0, design.SpaceXS, 0, design.SpaceXS).Children(func() {
		ui.Row(c).Width(guideKeyColumn).Shrink(0).AlignItems(ui.Center).Children(func() {
			design.Keycap(c, key)
		})
		mygoui.Typography(c, text, mygoui.TypographyOptions{Type: theme.TypeBodySM, Muted: true})
	})
}

func (a *application) dismissGuide() {
	if a.guide != nil {
		a.guide.Close()
	}
	if !a.preferences.Welcome {
		next := a.preferences
		next.Welcome = true
		if err := config.Save(a.path, next); err == nil {
			a.preferences = next
		}
	}
}
