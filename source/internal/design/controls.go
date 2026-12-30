package design

import (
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

// Button returns a control that sits quietly on the glass system. Primary
// buttons are accent-tinted glass, the one prominent call to action; secondary
// and outline buttons are soft tonal fills; ghost buttons have no face at all
// until hovered.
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
		button.Style(style.Background(style.Transparent), style.BorderWidth(0), style.Radius(RadiusControl), style.Padding(6, 12),
			style.TextColor(style.Palette.Text),
			style.Hover(style.Background(style.Palette.Text.Alpha(0.07))),
			style.Pressed(style.Background(style.Palette.Text.Alpha(0.11))))
	case ButtonOutline:
		button = ui.Button(label)
		button.Style(style.Background(style.Palette.Accent.Alpha(0.14)), style.BorderWidth(0), style.Radius(RadiusControl), style.Padding(6, 14),
			style.TextColor(style.Palette.Accent),
			style.Hover(style.Background(style.Palette.Accent.Alpha(0.20))),
			style.Pressed(style.Background(style.Palette.Accent.Alpha(0.26))))
	default:
		button = ui.Button(label)
		button.Style(style.Background(style.Palette.Text.Alpha(0.065)), style.BorderWidth(0), style.Radius(RadiusControl), style.Padding(6, 14),
			style.TextColor(style.Palette.Text),
			style.Hover(style.Background(style.Palette.Text.Alpha(0.10))),
			style.Pressed(style.Background(style.Palette.Text.Alpha(0.14))))
	}
	button.Style(style.Disabled(style.Opacity(0.5)))
	return button
}

func AppMark(size int) ui.Element {
	return ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(float32(size)/4),
		style.Align(style.Center), style.Justify(style.Center), style.Background(style.Palette.Accent)).Children(func() {
		ui.Icon(icons.WinBoxMark()).Style(style.Width(size), style.Height(size), style.TextColor(style.Palette.AccentText))
	})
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
		Style(style.Width(extent), style.Height(extent), style.Padding(0), style.TextColor(style.Palette.TextMuted)).
		Children(func() { ui.Icon(icon).Style(style.Width(15), style.Height(15), style.TextColor(style.Palette.TextMuted)) })
}

// Switch is the theme's native switch, whose off track stays visible on light
// and dark surfaces alike.
func Switch(on bool, label string, update func(bool)) ui.Element {
	value := ui.NewSignal(on)
	return ui.Switch(value, "").Label(label).OnChange(func() { update(value.Peek()) })
}

func ColorSwatch(label string, color style.Color, selected func() bool, size int, choose func()) ui.Element {
	dot := size - 8
	// Checked marks the choice for assistive technology without Selected's
	// accent plate; the swatch draws its own hairline ring around the dot.
	return Button("", ButtonGhost).Label(label).Checked(selected).
		Style(style.Width(size), style.Height(size), style.MinWidth(size), style.MinHeight(size),
			style.NoShrink(true), style.Padding(0), style.Radius(float32(size)/2),
			style.Align(style.Center), style.Justify(style.Center),
			style.BorderWidth(1), style.BorderColor(style.Transparent),
			style.Hover(style.Background(style.Palette.Text.Alpha(0.08))),
			style.When(selected, style.BorderColor(style.Palette.Text), style.Background(style.Palette.Text.Alpha(0.06)))).
		OnClick(choose).Children(func() {
		if !color.IsSet() {
			ui.Icon(icons.RotateCcw()).Style(style.Width(15), style.Height(15), style.TextColor(style.Palette.TextMuted))
			return
		}
		ui.Box().Style(style.Width(dot), style.Height(dot), style.Radius(float32(dot)/2),
			style.Background(color), style.BorderWidth(1), style.BorderColor(style.Palette.Text.Alpha(0.16)),
			style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(icons.Check()).Style(style.Width(10), style.Height(10),
				style.TextColor(ui.LightTheme().WithAccent(color).AccentText),
				style.Invisible(func() bool { return !selected() }))
		})
	})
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
	// The select trigger starts as the theme's opaque button; replace its face
	// with the same translucent well the text fields use so it sits in the
	// glass instead of reading as a grey outlined box.
	control.Style(
		style.Radius(RadiusControl), style.MinWidth(140), style.Padding(6, 10),
		style.Background(style.Palette.Text.Alpha(0.06)), style.BorderWidth(0),
		style.TextColor(style.Palette.Text),
		style.Hover(style.Background(style.Palette.Text.Alpha(0.10))),
		style.Pressed(style.Background(style.Palette.Text.Alpha(0.14))),
		style.Focused(style.Background(style.Palette.Text.Alpha(0.06))),
	)
}

func SidebarItem(label string, icon *ui.SVG, selected bool) ui.Element {
	button := Button("", ButtonGhost).Label(label).
		Style(style.Width(style.Fill), style.Justify(style.Start), style.Padding(7, 10), style.Gap(10), style.Radius(RadiusControl))
	if selected {
		button.Style(style.Background(style.Palette.Accent.Alpha(0.16)),
			style.Hover(style.Background(style.Palette.Accent.Alpha(0.20))))
	}
	return button.Children(func() {
		glyph := ui.Icon(icon).Style(style.Width(16), style.Height(16), style.TextColor(style.Palette.TextMuted))
		text := ui.Text(label)
		if selected {
			glyph.Style(style.TextColor(style.Palette.Accent))
			text.Style(style.FontWeight(style.Semibold), style.TextColor(style.Palette.Text))
		}
	})
}

func Badge(label string, color style.Color) ui.Element {
	return ui.Box().Style(style.AlignSelf(style.Center), style.NoShrink(true), style.Padding(2, 6),
		style.Radius(RadiusKeycap), style.Background(color.Alpha(.12))).
		Children(func() {
			ui.Text(label).Style(style.TextColor(color), style.FontSize(FontHint), style.NoWrap(true))
		})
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
			style.BorderWidth(1), style.BorderColor(tone.Alpha(.35)))
		toast.Root.Material(glass.Glass{Clarity: 0.1})
		ui.Text(toast.Title).Style(style.FontSize(FontBody))
	})
}

// WindowBackground paints the opaque base behind every window's aurora. The
// windows stay transparent only around their rounded corners: they do not ask
// Windows for Vibrancy, whose backdrop/fallback color would show as a pale
// frame around the glass edge and separate it from the desktop.
func WindowBackground() style.Attr {
	return style.Background(style.Palette.Background)
}