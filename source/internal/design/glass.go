package design

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/icons"
)

// The glass materials shared by WinBox's windows. Every pane of the interface
// is painted by MyGo's glass plugin over the light the window backdrop draws:
// cards frost what is behind them, controls respond to hover and press, and
// tinted glass carries the accent for primary actions and chosen rows.

// PaneGlass is the large, clearer pane of the settings sidebar.
func PaneGlass() glass.Glass { return glass.Glass{Clarity: 0.55} }

// CardGlass is the frosty glass of a card grouping settings.
func CardGlass() glass.Glass { return glass.Glass{Clarity: 0.15} }

// ChipGlass is the small frost of keycaps, badges and icon tiles.
func ChipGlass() glass.Glass { return glass.Glass{Clarity: 0.2} }

// ControlGlass is the interactive glass of buttons and selectable rows.
func ControlGlass() glass.Glass { return glass.Glass{Interactive: true} }

// GhostGlass is clear interactive glass: barely toned at rest, it lights its
// rim when the pointer comes over it.
func GhostGlass() glass.Glass { return glass.Glass{Style: glass.Clear, Interactive: true} }

// FloatingGlass is the glass of a floating glance pane, such as the capture
// toolbar, over the two-tone backdrop FloatingRoot paints.
func FloatingGlass() glass.Glass { return glass.Glass{Clarity: 0.1} }

// AccentGlass is an interactive glass tinted with the accent.
func AccentGlass(strength float32) glass.Glass {
	return glass.Glass{Tint: s.Palette.Accent.Alpha(strength), Interactive: true}
}

// TintGlass is an interactive glass tinted with color.
func TintGlass(color s.Color) glass.Glass {
	return glass.Glass{Tint: color, Interactive: true}
}

// FieldGlass is the glass well of a text input.
func FieldGlass() glass.Glass { return glass.Glass{Clarity: 0.2} }

// Ambient paints the window's aurora: soft accent light over the base colour
// that the glass surfaces above frost and bend. Place it first, as the first
// child of a full-window container, before any content.
func Ambient() ui.Element {
	ambient := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0))
	ambient.Children(func() {
		glow(s.Palette.Accent.Alpha(0.22), s.Left(-180), s.Top(-230), s.Width(620), s.Height(620))
		glow(s.Palette.Accent.Alpha(0.14), s.Right(-150), s.Top(-80), s.Width(520), s.Height(520))
		glow(s.Palette.Accent.Alpha(0.10), s.Left(-100), s.Bottom(-320), s.Width(720), s.Height(640))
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

// Input gives a text field the glass well: frosted glass in place of the flat
// surface, with a hairline that lights in the accent while it has the focus.
func Input(t *ui.TextInputElement) *ui.TextInputElement {
	t.Element.Style(s.Radius(RadiusControl), s.BorderWidth(1), s.BorderColor(s.Palette.Text.Alpha(0.10)))
	t.Element.Material(FieldGlass())
	return t
}

// Checkbox is a check box whose box is a chip of glass, filled with accent
// tinted glass and a check mark when checked.
func Checkbox(checked *ui.Signal[bool], label string) ui.Element {
	row := ui.CheckboxBase(checked).
		Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Cursor(s.CursorDefault), s.NoShrink(true)).
		Label(label)
	row.Children(func() {
		box := ui.Box().Style(s.Width(18), s.Height(18), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(6))
		box.MaterialFunc(func() ui.Material {
			if checked.Get() {
				return glass.Glass{Tint: s.Palette.Accent}
			}
			return ChipGlass()
		})
		box.Children(func() {
			ui.Icon(icons.Check()).Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.AccentText),
				s.Invisible(func() bool { return !checked.Get() }))
		})
		if label != "" {
			ui.Text(label)
		}
	})
	return row
}

// Segmented is a glass segmented control: a chip of glass holding the choices,
// the chosen one lit with accent tinted glass.
func Segmented(selected *ui.Signal[int], labels ...string) *ui.ChoiceElement {
	seg := ui.Segmented(selected, labels...)
	seg.Style(s.Padding(2), s.Radius(RadiusControl))
	seg.Material(ChipGlass())
	for i := range labels {
		index := i
		seg.Choice(index).Style(s.Radius(RadiusControl - 2)).MaterialFunc(func() ui.Material {
			if selected.Get() == index {
				return AccentGlass(0.34)
			}
			return GhostGlass()
		})
	}
	return seg
}

// Progress is a glass progress bar: a frosted track with an accent fill.
func Progress(value float64) ui.Element {
	track := ui.Box().Style(s.Width(s.Fill), s.Padding(3), s.Radius(6))
	track.Material(ChipGlass())
	track.Children(func() {
		ui.ProgressBar(value).Style(s.Width(s.Fill), s.Background(s.Transparent), s.TextColor(s.Palette.Accent))
	})
	return track
}