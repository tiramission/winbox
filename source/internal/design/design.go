// Package design holds the spacing, type and component rules shared by every
// WinBox window.
package design

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
)

const (
	SpaceXS = 4
	SpaceS  = 8
	SpaceM  = 12
	SpaceL  = 16
	SpaceXL = 24

	RadiusControl = 6
	RadiusCard    = 10

	FontTitle  = 20
	FontCard   = 15
	FontBody   = 13
	FontButton = 12
	FontHint   = 11
)

// PageTitle is the heading of a settings-like page.
func PageTitle(c *ui.Context, text string) ui.Element {
	return components.Text(c, text).FontSize(FontTitle).Bold()
}

// Card is a bordered surface that groups related settings.
func Card(c *ui.Context, title, description string, body func()) ui.Element {
	t := c.Theme()
	card := ui.Column(c).FillWidth().Gap(SpaceS + 2).Padding(SpaceL)
	card.Background(t.Surface).BorderWidth(1).BorderColor(t.Border).Radius(RadiusCard)
	card.Shadow(0, 1, 3, 0, t.Text.Alpha(0.06))
	card.Children(func() {
		components.Text(c, title).FontSize(FontCard).Bold()
		if description != "" {
			components.Text(c, description).FontSize(FontHint).TextColor(t.TextMuted).Wrap()
		}
		body()
	})
	return card
}

// Keycap is a short keyboard shortcut shown as a physical key.
func Keycap(c *ui.Context, label string) ui.Element {
	t := c.Theme()
	cap := ui.Box(c).Padding(6, 2).Radius(SpaceXS)
	cap.Background(t.Text.Alpha(0.06)).BorderWidth(1).BorderColor(t.Border)
	cap.Children(func() {
		components.Text(c, label).FontSize(FontHint).TextColor(t.TextMuted)
	})
	return cap
}

// StateBlock fills the space with an icon, a title and a hint.
func StateBlock(c *ui.Context, icon func() *ui.SVG, title, hint string) ui.Element {
	t := c.Theme()
	return ui.Column(c).Fill().Center().Gap(SpaceS).Children(func() {
		if icon != nil {
			components.Icon(c, icon).Size(22, 22).TextColor(t.TextMuted)
		}
		components.Text(c, title).FontSize(FontBody).TextColor(t.Text)
		components.Text(c, hint).FontSize(FontHint).TextColor(t.TextMuted)
	})
}

// IconTile gives a launcher result its icon a soft plate.
func IconTile(c *ui.Context, icon func() *ui.SVG) ui.Element {
	t := c.Theme()
	tile := ui.Box(c).Size(28, 28).Radius(RadiusControl).Center()
	tile.Background(t.Text.Alpha(0.06))
	tile.Children(func() {
		components.Icon(c, icon).Size(16, 16).TextColor(t.TextMuted)
	})
	return tile
}

// FadeIn shows w by bringing its opacity from 0 to 1 over 140 ms. Call it
// while the window is hidden.
func FadeIn(w *mygo.Window) {
	if w == nil {
		return
	}
	w.SetOpacity(0)
	go func() {
		const steps = 8
		for i := 1; i <= steps; i++ {
			time.Sleep(140 * time.Millisecond / steps)
			if w.IsDestroyed() {
				return
			}
			w.SetOpacity(float64(i) / steps)
		}
	}()
}
