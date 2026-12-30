package main

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/icons"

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
	a.guide = design.NewWindow(mygo.WindowOptions{
		Title: "欢迎使用 WinBox", Width: 500, Height: 580, MinWidth: 460, MinHeight: 560,
		Frameless: true, Transparent: true, Vibrancy: mygo.VibrancyGlass,
		Content: design.View(func() { a.guideView(a.dismissGuide) }),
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
func (a *application) guideView(close func()) {
	root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), design.WindowBackground(), s.Padding(design.SpaceL, design.SpaceL, design.SpaceL, design.SpaceL), s.Gap(design.SpaceM))
	root.Style(s.Overflow(s.Clip), s.Radius(design.RadiusWindow))
	root.Children(func() {
		design.Ambient()
		a.guideTitleBar(close)
		ui.Column().Style(s.Width(s.Fill), s.Padding(0, design.SpaceXS, 0, 0), s.Gap(design.SpaceS)).Children(func() {
			design.PageTitle("欢迎使用 WinBox")
			ui.Text("两个快捷键，覆盖两件事：找东西，和把屏幕上的东西留下来。").Style(s.FontSize(design.FontBody), s.TextColor(s.Palette.TextMuted), s.NoWrap(false))
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(design.SpaceM)).Children(func() {
			design.Card("快捷键", "随时可以在设置里修改", func() {
				a.guideShortcut(0, "快速运行", "唤起搜索窗口，输入名称、网址或路径")
				a.guideShortcut(1, "截图贴图", "框选屏幕，复制或贴在窗口上方对照")
			})
			design.Card("几个好用的键", "", func() {
				a.guideKey("↑↓", "在结果之间移动")
				a.guideKey("Enter", "打开选中的结果")
				a.guideKey("Esc", "截图时复制选区并退出；搜索时先清空再收起")
				a.guideKey("F2", "截图后直接贴图")
				a.guideKey("Ctrl+C", "截图后复制到剪贴板")
			})
		})
		ui.Spacer()
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Text.Alpha(0.08)))
		ui.Row().Style(s.Width(s.Fill), s.Gap(design.SpaceS), s.Align(s.Center), s.Padding(0, design.SpaceXS, 0, 0)).Children(func() {
			ui.Text("WinBox 常驻托盘，右键图标可以打开菜单").Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"))
			ui.Spacer()
			design.Button("去设置修改", design.ButtonSecondary).OnClick(func() {
				close()
				a.showSettings()
			})
			design.Button("知道了", design.ButtonPrimary).OnClick(close)
		})
	})
}

// guideTitleBar is the window's own row: the mark, the product name and a
// close button, all of which drag the window.
func (a *application) guideTitleBar(close func()) {
	bar := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(design.SpaceS))
	bar.Children(func() {
		design.AppMark(20)
		ui.Text("WinBox").Style(s.FontSize(design.FontBody), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
		ui.Spacer()
		design.IconButton(icons.X(), "关闭", design.IconButtonCompact).OnClick(close)
	})
	bar.DragWindow()
}

// guideShortcut is one row of the shortcut card: a keycap in a fixed column,
// then the feature and what it does.
func (a *application) guideShortcut(index int, title, hint string) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(design.SpaceM), s.Align(s.Center), s.Padding(0, design.SpaceXS, 0, design.SpaceXS)).Children(func() {
		ui.Row().Style(s.Width(guideKeyColumn), s.NoShrink(true), s.Align(s.Center)).Children(func() {
			design.Keycap(a.preferences.Features[index].Key)
		})
		ui.Column().Style(s.Gap(1), s.MinWidth(0)).Children(func() {
			ui.Text(title).Style(s.FontSize(design.FontBody))
			ui.Text(hint).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted), s.NoWrap(false))
		})
	})
}

// guideKey is one row of the key-reference card, aligned like guideShortcut.
func (a *application) guideKey(key, text string) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(design.SpaceM), s.Align(s.Center), s.Padding(0, design.SpaceXS, 0, design.SpaceXS)).Children(func() {
		ui.Row().Style(s.Width(guideKeyColumn), s.NoShrink(true), s.Align(s.Center)).Children(func() {
			design.Keycap(key)
		})
		ui.Text(text).Style(s.FontSize(design.FontHint), s.TextColor(s.Palette.TextMuted), s.NoWrap(false))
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
