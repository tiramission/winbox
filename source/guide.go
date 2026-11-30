package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/theme"

	"github.com/tiramission/winbox/source/internal/config"
)

func (a *application) showGuide() {
	if a.guide != nil {
		a.guide.Show()
		return
	}
	a.guide = mygo.NewWindow(mygo.WindowOptions{Title: "欢迎使用 WinBox", Width: 480, Height: 360, MinWidth: 420, MinHeight: 320, Content: ui.View(func(c *ui.Context) {
		theme.Apply(c)
		t := c.Theme()
		ui.Column(c).Fill().Padding(24).Gap(16).Children(func() {
			components.Text(c, "欢迎使用 WinBox").FontSize(20).Bold()
			components.Text(c, "两个快捷键，两件事。").FontSize(12).TextColor(t.TextMuted)
			for i, title := range []string{"快速运行", "截图贴图"} {
				ui.Row(c).Gap(12).Children(func() {
					components.Text(c, title).FontSize(13)
					ui.Spacer(c)
					components.Text(c, a.preferences.Features[i].Key).FontSize(13).Bold()
				})
			}
			ui.Spacer(c)
			ui.Row(c).Gap(8).Children(func() {
				ui.Spacer(c)
				components.Button(c, "去设置修改", components.ButtonSecondary).OnClick(func() {
					a.dismissGuide()
					a.showSettings()
				})
				components.Button(c, "知道了", components.ButtonPrimary).OnClick(a.dismissGuide)
			})
		})
	})})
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
