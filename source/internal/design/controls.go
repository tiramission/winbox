package design

import (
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

func Button(label string, variant ButtonVariant) ui.Element {
	if variant == ButtonPrimary {
		return ui.PrimaryButton(label)
	}
	button := ui.Button(label)
	if variant == ButtonGhost {
		button.Style(style.Background(style.Transparent), style.BorderWidth(0))
	}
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
		Style(style.Width(extent), style.Height(extent), style.Padding(0)).
		Children(func() { ui.Icon(icon).Style(style.Width(15), style.Height(15)) })
}

func Switch(on bool, label string, update func(bool)) ui.Element {
	value := ui.NewSignal(on)
	return ui.Switch(value, "").Label(label).OnChange(func() { update(value.Peek()) })
}

func ColorSwatch(label string, color style.Color, selected func() bool, size int, choose func()) ui.Element {
	dot := size - 8
	return Button("", ButtonGhost).Label(label).Selected(selected).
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
			style.Background(color), style.BorderWidth(1), style.BorderColor(style.Palette.Text.Alpha(0.24)),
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
	ui.Select(selected, names).Label(label).OnChange(func() {
		for i, name := range names {
			if name == selected.Peek() {
				update(choices[i])
				return
			}
		}
	})
}

func SidebarItem(label string, icon *ui.SVG, selected bool) ui.Element {
	button := Button("", ButtonGhost).Label(label).
		Style(style.Width(style.Fill), style.Justify(style.Start), style.Padding(7, 9), style.Gap(8))
	if selected {
		button.Style(style.Background(style.Palette.Accent.Alpha(.13)),
			style.Hover(style.Background(style.Palette.Accent.Alpha(.19))))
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
	ui.Box().Style(style.Position(style.Absolute), style.Left(1), style.Top(7), style.Bottom(7),
		style.Width(3), style.Radius(2), style.Background(style.Palette.Accent))
}

func Badge(label string, color style.Color) ui.Element {
	return ui.Box().Style(style.AlignSelf(style.Center), style.NoShrink(true), style.Padding(2, 6),
		style.Radius(RadiusKeycap), style.Background(color.Alpha(.10)), style.BorderWidth(1), style.BorderColor(color.Alpha(.25))).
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
			style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(tone.Alpha(.4)))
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
