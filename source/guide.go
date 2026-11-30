package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/theme"

	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/winapi"
)

func (a *application) showGuide() {
	if a.guide != nil {
		a.guide.Show()
		return
	}
	a.guide = mygo.NewWindow(mygo.WindowOptions{Title: "欢迎使用 WinBox", Width: 480, Height: 440, MinWidth: 440, MinHeight: 400, Frameless: true, Content: ui.View(func(c *ui.Context) {
		theme.Apply(c)
		t := c.Theme()
		ui.Column(c).Fill().Padding(design.SpaceXL).Gap(design.SpaceL).Children(func() {
			design.WindowHeader(c, "", a.dismissGuide)
			ui.Row(c).Gap(design.SpaceM).Children(func() {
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
					ui.Row(c).Gap(design.SpaceM).Padding(0, 2, 0, 2).Children(func() {
						design.Keycap(c, a.preferences.Features[i].Key)
						components.Text(c, title).FontSize(design.FontBody)
					})
				}
			})
			ui.Spacer(c)
			ui.Row(c).Gap(design.SpaceS).Children(func() {
				ui.Spacer(c)
				components.Button(c, "去设置修改", components.ButtonSecondary).OnClick(func() {
					a.dismissGuide()
					a.showSettings()
				})
				components.Button(c, "知道了", components.ButtonPrimary).OnClick(a.dismissGuide)
			})
		})
	})})
	winapi.RoundWindow(a.guide.NativeHandle())
	winapi.TrimCaption(a.guide.NativeHandle())
	design.FadeIn(a.guide)
	a.guide.OnClosed(func() { a.guide = nil })
	a.guide.Show()
	a.guide.Focus()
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
