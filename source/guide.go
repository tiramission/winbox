package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"

	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/winapi"
)

func (a *application) showGuide() {
	if a.guide != nil {
		a.guide.Show()
		return
	}
	a.guide = mygo.NewWindow(mygo.WindowOptions{
		Title: "欢迎使用 WinBox", Width: 480, Height: 570, MinWidth: 440, MinHeight: 530,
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

// guideView is the first-run window: the two shortcuts, the keys worth
// knowing, and a way into the settings page.
func (a *application) guideView(c *ui.Context, close func()) {
	design.ApplyVibrant(c)
	t := c.Theme()
	ui.Column(c).Fill().Padding(design.SpaceXL).Gap(design.SpaceL).Children(func() {
		design.WindowHeader(c, "", close)
		ui.Row(c).Gap(design.SpaceM).AlignItems(ui.Center).Children(func() {
			if icon := appIconBitmap(); icon != nil {
				components.Image(c, icon).Size(40, 40).Radius(8)
			}
			ui.Column(c).Gap(2).Children(func() {
				design.PageTitle(c, "欢迎使用 WinBox")
				components.Text(c, "两个快捷键，两件事。").FontSize(design.FontHint).TextColor(t.TextMuted)
			})
		})
		design.Card(c, "快捷键", "随时可以在设置里修改", func() {
			for i, title := range []string{"快速运行", "截图贴图"} {
				ui.Row(c).FillWidth().Gap(design.SpaceM).AlignItems(ui.Center).Padding(0, 2, 0, 2).Children(func() {
					design.Keycap(c, a.preferences.Features[i].Key)
					ui.Column(c).Gap(1).MinWidth(0).Children(func() {
						components.Text(c, title).FontSize(design.FontBody)
						components.Text(c, featureHint(i)).FontSize(design.FontHint).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
					})
				})
			}
		})
		design.Card(c, "几个好用的键", "", func() {
			for _, row := range []struct{ key, text string }{
				{"↑↓", "在结果之间移动"},
				{"Enter", "打开选中的结果"},
				{"Esc", "先清空输入，再收起窗口"},
				{"Ctrl+T", "截图后直接贴图"},
			} {
				ui.Row(c).FillWidth().Gap(design.SpaceM).AlignItems(ui.Center).Padding(0, 2, 0, 2).Children(func() {
					design.Keycap(c, row.key)
					components.Text(c, row.text).FontSize(design.FontHint).TextColor(t.TextMuted)
				})
			}
		})
		ui.Spacer(c)
		ui.Row(c).FillWidth().Gap(design.SpaceS).Children(func() {
			ui.Spacer(c)
			components.Button(c, "去设置修改", components.ButtonSecondary).OnClick(func() {
				close()
				a.showSettings()
			})
			components.Button(c, "知道了", components.ButtonPrimary).OnClick(close)
		})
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
