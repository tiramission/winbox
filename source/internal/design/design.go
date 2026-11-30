// Package design holds the spacing, type and component rules shared by every
// WinBox window.
package design

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"github.com/oneo-me/onevra/source/theme"
)

const (
	SpaceXS = 4
	SpaceS  = 8
	SpaceM  = 12
	SpaceL  = 16
	SpaceXL = 24

	RadiusKeycap  = 4
	RadiusControl = 6
	RadiusCard    = 10
	RadiusWindow  = 12

	FontKeycap = 11
	FontHint   = 11
	FontButton = 12
	FontBody   = 13
	FontCard   = 15
	FontTitle  = 20

	// KeycapHeight and KeycapMinWidth keep every shortcut badge on the same
	// baseline, whatever the label's length.
	KeycapHeight   = 20
	KeycapMinWidth = 24
	KeycapPadding  = 6
	// KeycapWideWidth fits the two-glyph arrow label.
	KeycapWideWidth = 30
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

// Keycap is a short keyboard shortcut shown as a physical key. Every keycap is
// the same height and has a minimum width, so a row of hints lines up.
func Keycap(c *ui.Context, label string) ui.Element {
	t := c.Theme()
	width := float32(KeycapMinWidth)
	if label == "↑↓" {
		width = float32(KeycapWideWidth)
	}
	cap := ui.Box(c).Height(KeycapHeight).MinWidth(width).Radius(RadiusKeycap).Center()
	cap.Padding(0, KeycapPadding)
	cap.Background(t.Text.Alpha(0.06)).BorderWidth(1).BorderColor(t.Border)
	cap.Children(func() {
		components.Text(c, label).FontSize(FontKeycap).TextColor(t.TextMuted).SingleLine()
	})
	return cap
}

// Hint is one shortcut and what it does, used in the launcher footer.
func Hint(c *ui.Context, key, label string) ui.Element {
	t := c.Theme()
	return ui.Row(c).Gap(SpaceXS).Children(func() {
		Keycap(c, key)
		components.Text(c, label).FontSize(FontHint).TextColor(t.TextMuted)
	})
}

type TagTone uint8

const (
	TagSource TagTone = iota
	TagKind
)

// Tag is a small rounded label drawn from the live theme. Source and kind
// labels use separate theme colors to make their roles easy to tell apart.
func Tag(c *ui.Context, text string, tone TagTone) ui.Element {
	t := c.Theme()
	color := t.Accent
	if tone == TagKind {
		color = t.Success
	}
	tag := ui.Box(c).Shrink(0).Padding(2, 6).Radius(RadiusKeycap).Center()
	tag.Background(color.Alpha(0.10)).BorderWidth(1).BorderColor(color.Alpha(0.25))
	tag.Children(func() {
		components.Text(c, text).FontSize(FontHint).TextColor(color).SingleLine()
	})
	return tag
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

// ShadowCard lifts a surface a little off the window.
func ShadowCard(c *ui.Context, e ui.Element) ui.Element {
	return e.Shadow(0, 1, 3, 0, c.Theme().Text.Alpha(0.06))
}

// ShadowOverlay lifts a floating panel above the content it covers.
func ShadowOverlay(c *ui.Context, e ui.Element) ui.Element {
	return e.Shadow(0, 2, 10, 0, c.Theme().Text.Alpha(0.12))
}

// ShadowToolbar is the strongest lift, for the screenshot toolbar that sits on
// top of an arbitrary desktop image.
func ShadowToolbar(c *ui.Context, e ui.Element) ui.Element {
	return e.Shadow(0, 6, 18, 0, c.Theme().Text.Alpha(0.18))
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

// ApplyVibrant applies the theme over a window material: the root turns
// transparent and surfaces turn translucent, so Mica or Acrylic shows through.
// Windows without a material keep the opaque theme.
func ApplyVibrant(c *ui.Context) {
	theme.Apply(c)
	if !c.Vibrancy() {
		return
	}
	th := *c.Theme()
	th.Background = th.Background.Alpha(0.78)
	th.Surface = th.Surface.Alpha(0.92)
	th.SurfaceHover = th.SurfaceHover.Alpha(0.96)
	th.SurfacePressed = th.SurfacePressed.Alpha(1)
	c.SetTheme(&th)
	c.Root().Background(th.Background)
}

// WindowHeader draws the title row of a frameless window: a draggable title
// and a close button.
func WindowHeader(c *ui.Context, title string, onClose func()) ui.Element {
	header := ui.Row(c).FillWidth().Gap(SpaceM).Padding(0, 4, 0, 4).AlignItems(ui.Center)
	header.Children(func() {
		components.Text(c, title).FontSize(FontCard).Bold()
		ui.Spacer(c)
		components.IconButton(c, lucide.X(), "关闭", components.IconButtonCompact).OnClick(onClose)
	})
	return header.DragWindow()
}
