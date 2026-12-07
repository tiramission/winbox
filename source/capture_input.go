package main

import "github.com/egoist/mygo/ui"

type captureInputKind uint8

const (
	capturePress captureInputKind = iota + 1
	captureMove
	captureRelease
	captureScroll
)

type captureInput struct {
	Kind           captureInputKind
	X, Y, DY       float32
	Button, Clicks int
	Mods           ui.Modifiers
	Canceled       bool
}

func bindCapturePointer(element ui.Element, handle func(captureInput) bool) {
	context := ui.Current()
	element.OnPointer(func(event ui.PointerEvent) {
		input := captureInput{X: event.Window.X, Y: event.Window.Y, Button: event.Button, Clicks: event.Clicks, Mods: event.Mods}
		switch event.Kind {
		case ui.PointerPress:
			input.Kind = capturePress
		case ui.PointerMove:
			input.Kind = captureMove
		case ui.PointerRelease, ui.PointerCancel:
			input.Kind = captureRelease
			input.Canceled = event.Kind == ui.PointerCancel
		default:
			return
		}
		handle(input)
	}).OnPointerMove(func(x, y float32) {
		r := element.Bounds()
		handle(captureInput{Kind: captureMove, X: r.X + x, Y: r.Y + y, Mods: context.Modifiers()})
	}).OnScroll(func(event ui.ScrollEvent) bool {
		r := element.Bounds()
		return handle(captureInput{Kind: captureScroll, X: r.X + event.X, Y: r.Y + event.Y, DY: event.DY, Mods: event.Mods})
	})
}
