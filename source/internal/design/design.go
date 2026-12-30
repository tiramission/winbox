// Package design holds the spacing, type and component rules shared by every
// WinBox window.
package design

import (
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/icons"
)

const (
	SpaceXS = 4
	SpaceS  = 8
	SpaceM  = 12
	SpaceL  = 16
	SpaceXL = 24

	RadiusKeycap   = 5
	RadiusControl  = 8
	RadiusCard     = 14
	RadiusWindow   = 14
	RadiusFloating = 14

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

	// KeycapHint sizes the keycaps of the floating shortcut hint, which sit
	// under the action name and are read at a glance rather than compared row
	// by row.
	KeycapHintHeight   = 19
	KeycapHintMinWidth = 21
	KeycapHintPadding  = 5
)

var defaultAccent = s.LightDark(ui.LightTheme().Accent, ui.DarkTheme().Accent)
var accentColor ui.Signal[s.Color]

func SetAccent(value string) {
	color, _ := s.ParseHex(value)
	accentColor.Set(color)
}

// Accent keeps its color in floating windows that never take focus.
func Accent() s.Color {
	if color := accentColor.Get(); color.IsSet() {
		return color
	}
	return defaultAccent
}

func View(content func()) *ui.Content {
	return themedView(content, false)
}

func FloatingView(content func()) *ui.Content {
	return themedView(content, true)
}

func themedView(content func(), floating bool) *ui.Content {
	return ui.View(func() {
		ctx := ui.Current()
		ui.Effect(func() {
			color := accentColor.Get()
			if !color.IsSet() && !floating {
				ctx.SetThemes(nil, nil)
				return
			}
			prefs := ctx.Preferences()
			if color.IsSet() {
				prefs.Accent = color
			}
			light, dark := ui.LightTheme().WithPreferences(prefs), ui.DarkTheme().WithPreferences(prefs)
			if floating {
				light.InactiveAccent, dark.InactiveAccent = s.Color{}, s.Color{}
			}
			ctx.SetThemes(light, dark)
		})
		content()
	})
}

// PageTitle is the heading of a settings-like page.
func PageTitle(text string) ui.Element {
	return ui.Text(text).Style(s.FontSize(FontTitle), s.FontWeight(s.Bold))
}

// Card is a pane of frosted glass that groups related settings.
func Card(title, description string, body func()) ui.Element {
	card := ui.Column().Style(s.Width(s.Fill), s.Gap(SpaceS+2), s.Padding(SpaceL), s.Radius(RadiusCard))
	card.Material(CardGlass())
	card.Style(s.BorderWidth(1), s.BorderColor(s.Palette.Text.Alpha(0.06)))
	card.Style(s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 10, Spread: 0, Color: s.Palette.Text.Alpha(0.05)}))
	card.Children(func() {
		ui.Text(title).Style(s.FontSize(FontCard), s.FontWeight(s.Bold))
		if description != "" {
			ui.Text(description).Style(s.FontSize(FontHint), s.TextColor(s.Palette.TextMuted), s.NoWrap(false))
		}
		body()
	})
	return card
}

// Keycap is a short keyboard shortcut shown as a physical key. Every keycap is
// the same height and has a minimum width, so a row of hints lines up.
func Keycap(label string) ui.Element {
	width := float32(KeycapMinWidth)
	if label == "↑↓" {
		width = float32(KeycapWideWidth)
	}
	cap := ui.Box().Style(s.Height(KeycapHeight), s.MinWidth(width), s.Radius(RadiusKeycap), s.Align(s.Center), s.Justify(s.Center))
	cap.Style(s.Padding(0, KeycapPadding))
	cap.Style(s.Background(s.Palette.Text.Alpha(0.06)), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	cap.Children(func() {
		ui.Text(label).Style(s.FontSize(FontKeycap), s.TextColor(s.Palette.TextMuted), s.NoWrap(true), s.MaxLines(1))
	})
	return cap
}

// KeycapHint is a small keycap under the action name of the floating shortcut
// hint. It reads as a physical key on the card's face: a fill a step away from
// the card's own colour and a crisp outline.
func KeycapHint(label string) ui.Element {
	width := float32(KeycapHintMinWidth)
	if label == "↑↓" {
		width = float32(KeycapHintMinWidth + 8)
	}
	cap := ui.Box().Style(s.Height(KeycapHintHeight), s.MinWidth(width), s.NoShrink(true), s.Radius(RadiusKeycap), s.Align(s.Center), s.Justify(s.Center))
	cap.Style(s.Padding(0, KeycapHintPadding))
	// The key sits a step away from the card's face in both themes: gray on
	// the light card, lifted gray on the dark one.
	cap.Style(
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Text.Alpha(0.16)),
	)
	cap.Children(func() {
		ui.Text(label).Style(s.FontSize(FontKeycap), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text.Alpha(0.9)), s.NoWrap(true), s.MaxLines(1))
	})
	return cap
}

// Hint is one shortcut and what it does, used in the launcher footer.
func Hint(key, label string) ui.Element {
	return ui.Row().Style(s.Gap(SpaceXS)).Children(func() {
		Keycap(key)
		ui.Text(label).Style(s.FontSize(FontHint), s.TextColor(s.Palette.TextMuted))
	})
}

type TagTone uint8

const (
	TagSource TagTone = iota
	TagKind
)

// Tag is a small rounded label drawn from the live theme. Source and kind
// labels use separate theme colors to make their roles easy to tell apart.
func Tag(text string, tone TagTone) ui.Element {
	color := s.Palette.Accent
	if tone == TagKind {
		color = s.Palette.Success
	}
	tag := ui.Box().Style(s.NoShrink(true), s.Padding(2, 6), s.Radius(RadiusKeycap), s.Align(s.Center), s.Justify(s.Center))
	tag.Style(s.Background(color.Alpha(0.10)), s.BorderWidth(1), s.BorderColor(color.Alpha(0.25)))
	tag.Children(func() {
		ui.Text(text).Style(s.FontSize(FontHint), s.TextColor(color), s.NoWrap(true), s.MaxLines(1))
	})
	return tag
}

// StateBlock fills the space with an icon in a soft round well, a title and a
// hint.
func StateBlock(icon func() *ui.SVG, title, hint string) ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(SpaceS)).Children(func() {
		if icon != nil {
			tile := ui.Box().Style(s.Width(44), s.Height(44), s.Radius(22), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Palette.Text.Alpha(0.05)), s.BorderWidth(1), s.BorderColor(s.Palette.Text.Alpha(0.07)))
			tile.Children(func() {
				ui.Icon(icon).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.TextMuted))
			})
		}
		ui.Text(title).Style(s.FontSize(FontBody), s.TextColor(s.Palette.Text))
		ui.Text(hint).Style(s.FontSize(FontHint), s.TextColor(s.Palette.TextMuted))
	})
}

// ShadowCard lifts a surface a little off the window.
func ShadowCard(e ui.Element) ui.Element {
	return e.Style(s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 3, Spread: 0, Color: s.Palette.Text.Alpha(0.06)}))
}

// ShadowOverlay lifts a floating panel above the content it covers.
func ShadowOverlay(e ui.Element) ui.Element {
	return e.Style(s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 10, Spread: 0, Color: s.Palette.Text.Alpha(0.12)}))
}

// ShadowToolbar is the strongest lift, for the screenshot toolbar that sits on
// top of an arbitrary desktop image.
func ShadowToolbar(e ui.Element) ui.Element {
	return e.Style(s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: 0, Color: s.Palette.Text.Alpha(0.18)}))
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

// WindowHeader draws the title row of a frameless window: a draggable title
// and a close button.
func WindowHeader(title string, onClose func()) ui.Element {
	header := ui.Row().Style(s.Width(s.Fill), s.Gap(SpaceM), s.Padding(0, 4, 0, 4), s.Align(s.Center))
	header.Children(func() {
		ui.Text(title).Style(s.FontSize(FontCard), s.FontWeight(s.Bold))
		ui.Spacer()
		IconButton(icons.X(), "关闭", IconButtonCompact).OnClick(onClose)
	})
	return header.DragWindow()
}
