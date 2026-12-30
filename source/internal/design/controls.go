package design

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/icons"
)

type ButtonVariant uint8

const (
	ButtonSecondary ButtonVariant = iota
	ButtonPrimary
	ButtonGhost
	ButtonOutline
)

// Button returns a control on the liquid glass system. Secondary buttons are
// frosted interactive glass, primary buttons tinted in the accent, ghost
// buttons clear glass that lights its rim on hover, and outline buttons
// accent-tinted clear glass.
func Button(label string, variant ButtonVariant) ui.Element {
	var button ui.Element
	switch variant {
	case ButtonPrimary:
		button = ui.PrimaryButton(label)
		button.Style(style.BorderWidth(0), style.Radius(RadiusControl), style.Padding(6, 14),
			style.TextColor(style.Palette.AccentText), style.FontWeight(style.Medium))
		button.Material(glass.Glass{Tint: style.Palette.Accent, Interactive: true})
	case ButtonGhost:
		button = ui.Button(label)
		button.Style(style.BorderWidth(0), style.Radius(RadiusControl), style.Padding(6, 14))
		button.Material(GhostGlass())
	case ButtonOutline:
		button = ui.Button(label)
		button.Style(style.BorderWidth(0), style.Radius(RadiusControl), style.Padding(6, 14),
			style.TextColor(style.Palette.Accent))
		button.Material(glass.Glass{Tint: style.Palette.Accent.Alpha(0.18), Interactive: true})
	default:
		button = ui.Button(label)
		button.Style(style.BorderWidth(0), style.Radius(RadiusControl), style.Padding(6, 14))
		button.Material(ControlGlass())
	}
	button.Style(style.Disabled(style.Opacity(0.5)))
	return button
}

func AppMark(size int) ui.Element {
	mark := ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(float32(size)/4),
		style.Align(style.Center), style.Justify(style.Center))
	mark.Material(glass.Glass{Tint: style.Palette.Accent})
	mark.Children(func() {
		ui.Icon(icons.WinBoxMark()).Style(style.Width(size), style.Height(size), style.TextColor(style.Palette.AccentText))
	})
	return mark
}

type IconButtonSize uint8

const (
	IconButtonPlain IconButtonSize = iota
	IconButtonCompact
)

func IconButton(icon *ui.SVG, label string, size IconButtonSize) ui.Element {
	extent := 30
	if size == IconButtonCompact {
		extent = 24
	}
	return Button("", ButtonGhost).
		Label(label).Tooltip(label).
		Style(style.Width(extent), style.Height(extent), style.Padding(0)).
		Children(func() { ui.Icon(icon).Style(style.Width(15), style.Height(15)) })
}

// Switch is a switch whose track is a pill of glass, washed in accent tint as
// it turns on, with a white knob sliding across.
func Switch(on bool, label string, update func(bool)) ui.Element {
	value := ui.NewSignal(on)
	row := ui.SwitchBase(value).Label(label).
		Style(style.Width(38), style.Height(22), style.NoShrink(true)).
		OnChange(func() { update(value.Peek()) })
	row.Children(func() {
		track := ui.Box().Style(style.Width(38), style.Height(22), style.NoShrink(true))
		slide := newSlide(b2f(value.Peek()))
		track.Draw(func(p *ui.Painter, r ui.Rect) {
			pos := slide.at(p, 140*time.Millisecond)
			g := ChipGlass()
			if pos > 0 {
				g.Tint = style.Palette.Accent.Alpha(0.25 + 0.6*pos)
			}
			glass.Paint(p, r, r.H/2, g)
			const in = 2.5
			d := r.H - 2*in
			knob := ui.Rect{X: r.X + in + pos*(r.W-r.H), Y: r.Y + in, W: d, H: d}
			p.Shadow(knob, d/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.25))
			p.Fill(knob, style.RGB(255, 255, 255), d/2)
		})
		ui.Effect(func() {
			slide.set(b2f(value.Get()))
			track.Repaint()
		})
	})
	return row
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// slide is a value easing from where it shows to where it goes, painted by a
// Draw function that asks for the frames it moves in.
type slide struct {
	from, to, shown float32
	start           time.Time
	turned          bool
}

func newSlide(v float32) *slide { return &slide{from: v, to: v, shown: v} }

func (k *slide) set(to float32) {
	if to == k.to {
		return
	}
	k.from, k.to, k.turned = k.shown, to, true
}

func (k *slide) at(p *ui.Painter, d time.Duration) float32 {
	if k.turned {
		k.turned, k.start = false, p.Now()
	}
	el := p.Now().Sub(k.start)
	if k.from == k.to || el >= d || p.ReduceMotion() {
		k.from, k.shown = k.to, k.to
		return k.to
	}
	f := float32(el) / float32(d)
	f = 1 - (1-f)*(1-f)*(1-f)
	p.AnimationFrame()
	k.shown = k.from + (k.to-k.from)*f
	return k.shown
}

func ColorSwatch(label string, color style.Color, selected func() bool, size int, choose func()) ui.Element {
	dot := size - 8
	swatch := Button("", ButtonGhost).Label(label).Selected(selected).
		Style(style.Width(size), style.Height(size), style.MinWidth(size), style.MinHeight(size),
			style.NoShrink(true), style.Padding(0), style.Radius(float32(size)/2),
			style.Align(style.Center), style.Justify(style.Center))
	swatch.MaterialFunc(func() ui.Material {
		if selected() {
			return glass.Glass{Tint: style.Palette.Accent.Alpha(0.38), Interactive: true}
		}
		return GhostGlass()
	})
	swatch.OnClick(choose).Children(func() {
		if !color.IsSet() {
			ui.Icon(icons.RotateCcw()).Style(style.Width(15), style.Height(15), style.TextColor(style.Palette.TextMuted))
			return
		}
		ui.Box().Style(style.Width(dot), style.Height(dot), style.Radius(float32(dot)/2),
			style.Background(color), style.BorderWidth(1), style.BorderColor(style.Palette.Text.Alpha(0.24)),
			style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(icons.Check()).Style(style.Width(10), style.Height(10),
				style.TextColor(ui.LightTheme().WithAccent(color).AccentText),
				style.Invisible(func() bool { return !selected() }))
		})
	})
	return swatch
}

func Select[T comparable](value T, choices []T, label string, format func(T) string, update func(T)) {
	names := make([]string, len(choices))
	for i, choice := range choices {
		names[i] = format(choice)
	}
	selected := ui.NewSignal(format(value))
	control := ui.Select(selected, names).Label(label).OnChange(func() {
		for i, name := range names {
			if name == selected.Peek() {
				update(choices[i])
				return
			}
		}
	})
	control.Style(style.BorderWidth(0), style.Radius(RadiusControl))
	control.Material(ControlGlass())
}

func SidebarItem(label string, icon *ui.SVG, selected bool) ui.Element {
	button := Button("", ButtonGhost).Label(label).
		Style(style.Width(style.Fill), style.Justify(style.Start), style.Padding(8, 10), style.Gap(9), style.Radius(RadiusControl))
	if selected {
		button.Material(glass.Glass{Tint: style.Palette.Accent.Alpha(0.32), Interactive: true})
	}
	return button.Children(func() {
		glyph := ui.Icon(icon).Style(style.Width(16), style.Height(16))
		text := ui.Text(label)
		if selected {
			SelectionMark()
			glyph.Style(style.TextColor(style.Palette.Accent))
			text.Style(style.FontWeight(style.Semibold))
		}
	})
}

func SelectionMark() {
	mark := ui.Box().Style(style.Position(style.Absolute), style.Left(2), style.Top(8), style.Bottom(8),
		style.Width(3), style.Radius(1.5))
	mark.Material(glass.Glass{Tint: style.Palette.Accent})
}

func Badge(label string, color style.Color) ui.Element {
	badge := ui.Box().Style(style.AlignSelf(style.Center), style.NoShrink(true), style.Padding(2, 7),
		style.Radius(RadiusKeycap))
	badge.Material(glass.Glass{Tint: color.Alpha(0.42)})
	badge.Children(func() {
		ui.Text(label).Style(style.TextColor(color), style.FontSize(FontHint), style.NoWrap(true))
	})
	return badge
}

func Toasts() {
	ui.ToastViewportBase(func(viewport ui.Element) {
		viewport.Style(style.Position(style.Absolute), style.Bottom(16), style.Right(16), style.Gap(8))
	}, func(toast ui.ToastParts) {
		tone := style.Palette.Accent
		if toast.Type == "danger" {
			tone = style.Palette.Danger
		}
		toast.Root.Style(style.MaxWidth(360), style.Padding(10, 14), style.Radius(RadiusCard),
			style.BorderWidth(1), style.BorderColor(tone.Alpha(.45)))
		toast.Root.Material(glass.Glass{Clarity: 0.1})
		ui.Text(toast.Title).Style(style.FontSize(FontBody))
	})
}

func WindowBackground() style.Attr {
	vibrancy := ui.Current().Vibrancy()
	return style.Background(func() style.Color {
		if vibrancy.Get() {
			return style.Palette.Background.Alpha(.78)
		}
		return style.Palette.Background
	})
}