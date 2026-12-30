package design

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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

// Ambient paints the window's aurora: soft pools of accent light over the base
// colour that the glass surfaces above frost and bend. Place it first, as the
// first child of a full-window container, before any content.
func Ambient() ui.Element {
	ambient := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0))
	ambient.Children(func() {
		glow(s.Palette.Accent.Alpha(0.40), s.Left(-160), s.Top(-220), s.Width(640), s.Height(640))
		glow(auroraCyan.Alpha(0.30), s.Right(-140), s.Top(-140), s.Width(580), s.Height(580))
		glow(auroraViolet.Alpha(0.26), s.Left(-100), s.Bottom(-320), s.Width(680), s.Height(660))
		glow(auroraPink.Alpha(0.16), s.Right(-100), s.Bottom(-260), s.Width(520), s.Height(520))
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

// Input gives a text field a recessed, translucent well with a hairline that
// stays legible on glass cards and on the aurora alike.
func Input(t *ui.TextInputElement) *ui.TextInputElement {
	t.Element.Style(s.Background(s.Palette.Text.Alpha(0.045)), s.Radius(RadiusControl),
		s.BorderWidth(1), s.BorderColor(s.Palette.Text.Alpha(0.10)))
	return t
}

// Checkbox is the theme's native check box, which keeps its check mark and
// focus ring legible over any surface.
func Checkbox(checked *ui.Signal[bool], label string) ui.Element {
	return ui.Checkbox(checked, label)
}

// Segmented is the theme's native segmented control: a quiet track with a
// raised thumb for the chosen segment.
func Segmented(selected *ui.Signal[int], labels ...string) *ui.ChoiceElement {
	seg := ui.Segmented(selected, labels...)
	seg.Style(s.Radius(RadiusControl))
	for i := range labels {
		seg.Choice(i).Style(s.Radius(RadiusControl-2), s.Padding(4, 10), s.FontSize(FontButton))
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