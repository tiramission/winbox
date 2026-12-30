package design

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/icons"
)

// The glass materials shared by WinBox's windows. Glass is used for the
// surfaces that sit over the aurora backdrop — panes, cards, floating bars —
// so the light behind them shows through their frost. Controls inside those
// surfaces use quiet tonal fills instead: glass on glass turns into a pile of
// faint white chips, while a recessed tone reads clearly in both themes.

// PaneGlass is the large, clearer pane of the settings sidebar.
func PaneGlass() glass.Glass { return glass.Glass{Clarity: 0.45} }

// CardGlass is the frosted glass of a card grouping settings.
func CardGlass() glass.Glass { return glass.Glass{Style: glass.Clear, Clarity: 0.2} }

// ChipGlass is the frost of a small icon tile or progress track that sits
// directly on the backdrop rather than inside a card.
func ChipGlass() glass.Glass { return glass.Glass{} }

// FloatingGlass is the glass of a self-contained floating card, such as the
// shortcut hint over its own aurora backdrop.
func FloatingGlass() glass.Glass { return glass.Glass{Clarity: 0.1} }

// The aurora's secondary hues: they widen the light under the glass beyond
// the accent so panes pick up a soft multi-colour tint instead of flat white.
var (
	auroraCyan   = s.LightDark(s.Hex("#38bdf8"), s.Hex("#0ea5e9"))
	auroraViolet = s.LightDark(s.Hex("#818cf8"), s.Hex("#6366f1"))
	auroraPink   = s.LightDark(s.Hex("#f472b6"), s.Hex("#ec4899"))
)

// Ambient paints the window's aurora: a tinted wash across the whole window
// with soft pools of accent light over it that the glass surfaces above frost
// and bend. The wash keeps every corner coloured, so light mode never falls
// back to bare white behind its glass. Place it first, as the first child of a
// full-window container, before any content.
func Ambient() ui.Element {
	ambient := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0))
	ambient.Children(func() {
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
			ui.GradientFill(ui.LinearGradient{
				From:  s.LightDark(s.Hex("#a9c9fb"), s.Hex("#0d1727")),
				To:    s.LightDark(s.Hex("#c9b6f4"), s.Hex("#1b1124")),
				Angle: 135,
			}),
		)
		glow(s.Palette.Accent.Alpha(0.34), s.Left(-220), s.Top(-260), s.Width(820), s.Height(780))
		glow(auroraCyan.Alpha(0.32), s.Right(-220), s.Top(-180), s.Width(760), s.Height(720))
		glow(auroraViolet.Alpha(0.30), s.Left(-180), s.Bottom(-320), s.Width(900), s.Height(820))
		glow(auroraPink.Alpha(0.22), s.Right(-180), s.Bottom(-260), s.Width(760), s.Height(720))
	})
	return ambient
}

func glow(color s.Color, attrs ...s.Attr) {
	// The halo fades to nothing well before the box's farthest corner so the
	// box's own bounds never cut the gradient into a visible rectangle.
	fill := ui.GradientFill(ui.RadialGradient{Stops: []ui.GradientStop{
		{Color: color, At: 0},
		{Color: color.Alpha(0), At: 0.62},
		{Color: color.Alpha(0), At: 1},
	}})
	ui.Box().Style(append([]s.Attr{s.Position(s.Absolute), fill}, attrs...)...)
}

// FloatingPane is one self-contained pane of a floating window that stays
// transparent around several separate panes, such as the capture toolbar: a
// rounded surface with the same aurora clipped to the corners, and the glass
// face laid over it inside content. paneStyle shapes the pane, faceStyle lays
// out the face; content builds the face's children.
func FloatingPane(radius float32, paneStyle, faceStyle s.Attr, content func()) ui.Element {
	pane := ui.Box().Style(s.Background(s.Palette.Surface), s.Radius(radius), s.Overflow(s.Clip), paneStyle)
	pane.Children(func() {
		Ambient()
		GlassFace(s.Of(s.Width(s.Fill), faceStyle), content)
	})
	return pane
}

// GlassFace is a glass face laid out with attrs over the backdrop its parent
// already painted, such as FloatingRoot's surface and aurora.
func GlassFace(attrs s.Attr, content func()) ui.Element {
	face := ui.Box().Style(attrs)
	face.Material(FloatingGlass())
	face.Children(content)
	return face
}

// FloatingRoot prepares the root of a floating glass window sized to its pane:
// a frosted surface clipped to the window's rounded corners with the same
// aurora as the larger windows behind it, so the glass on top has light to
// frost while the desktop still shows around the corners.
func FloatingRoot(radius float32) {
	root := ui.Current().Root()
	root.Style(s.Background(s.Palette.Surface), s.Radius(radius), s.Overflow(s.Clip))
	root.Children(func() { Ambient() })
}

// Input gives a text field a recessed, translucent well without a resting
// outline; only keyboard focus draws a quiet accent hairline. The fill reads
// on glass cards and on the aurora alike.
func Input(t *ui.TextInputElement) *ui.TextInputElement {
	t.Element.Style(
		s.Background(s.Palette.Text.Alpha(0.05)), s.Radius(RadiusControl),
		s.BorderWidth(1), s.BorderColor(s.Transparent),
		s.Hover(s.Background(s.Palette.Text.Alpha(0.075))),
		s.Focused(s.Background(s.Palette.Text.Alpha(0.035)),
			s.BorderColor(s.Palette.Accent.Alpha(0.55))),
		s.Invalid(s.BorderColor(s.Palette.Danger.Alpha(0.65))),
	)
	return t
}

// Checkbox is a check box whose box is a translucent well that fills with the
// accent when checked, matching the rest of the controls on glass rather than
// the theme's opaque white box.
func Checkbox(checked *ui.Signal[bool], label string) ui.Element {
	box := ui.CheckboxBase(checked).Label(label).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(SpaceS), s.NoShrink(true),
		s.Cursor(s.CursorDefault),
	)
	box.Children(func() {
		square := ui.Box().Style(
			s.Width(16), s.Height(16), s.Radius(4), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Palette.Text.Alpha(0.07)),
			s.BorderWidth(1), s.BorderColor(s.Palette.Text.Alpha(0.14)),
			s.Hover(s.Background(s.Palette.Text.Alpha(0.10))),
			s.When(checked, s.Background(s.Palette.Accent), s.BorderColor(s.Transparent)),
		)
		square.Children(func() {
			ui.Icon(icons.Check()).Style(s.Width(11), s.Height(11),
				s.TextColor(s.Palette.AccentText),
				s.Invisible(func() bool { return !checked.Get() }))
		})
		if label != "" {
			ui.Text(label).Style(s.FontSize(FontBody), s.TextColor(s.Palette.Text))
		}
	})
	return box
}

// Segmented is a quiet translucent track with a soft raised thumb for the
// chosen segment. Its fills are derived from the text ink rather than the
// opaque theme surface, so the glass shows through instead of turning into a
// white slab on a light pane.
func Segmented(selected *ui.Signal[int], labels ...string) *ui.ChoiceElement {
	seg := ui.Segmented(selected, labels...)
	seg.Style(
		s.Radius(RadiusControl), s.Padding(2), s.Gap(2),
		s.Background(s.Palette.Text.Alpha(0.05)), s.BorderWidth(0),
	)
	checkedFill := s.LightDark(s.Palette.Surface.Alpha(0.72), s.Palette.Text.Alpha(0.14))
	for i := range labels {
		seg.Choice(i).Style(
			s.Radius(RadiusControl-2), s.Padding(4, 10), s.FontSize(FontButton),
			s.TextColor(s.Palette.Text),
			s.Hover(s.Background(s.Palette.Text.Alpha(0.06))),
			s.Pressed(s.Background(s.Palette.Text.Alpha(0.10))),
			s.Checked(
				s.Background(checkedFill),
				s.TextColor(s.Palette.Text),
				s.FontWeight(s.Semibold),
				s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: s.Palette.Text.Alpha(0.10)}),
			),
		)
	}
	return seg
}

// Progress is a progress bar with a recessed track and an accent fill.
func Progress(value float64) ui.Element {
	track := ui.Box().Style(s.Width(s.Fill), s.Padding(2), s.Radius(5), s.Background(s.Palette.Text.Alpha(0.08)))
	track.Children(func() {
		ui.ProgressBar(value).Style(s.Width(s.Fill), s.Background(s.Transparent), s.TextColor(s.Palette.Accent))
	})
	return track
}