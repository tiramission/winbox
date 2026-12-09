package design

import (
	"bytes"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/icons"
)

var nativeIconBackground = sync.OnceValue(func() *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024"><rect x="32" y="32" width="960" height="960" rx="232" fill="currentColor"/></svg>`))
})

var nativeIconCache struct {
	accent s.Color
	png    []byte
}

func NativeIcon() []byte {
	accent := accentColor.Peek()
	if !accent.IsSet() {
		system := mygo.Theme.Preferences().Accent
		switch {
		case system.A != 0:
			accent = s.RGB(system.R, system.G, system.B)
		case mygo.Theme.IsDark():
			accent = ui.DarkTheme().Accent
		default:
			accent = ui.LightTheme().Accent
		}
	}
	if nativeIconCache.png != nil && nativeIconCache.accent == accent {
		return nativeIconCache.png
	}
	ink := ui.LightTheme().WithAccent(accent).AccentText
	const size = 64
	bitmap := nativeIconBackground().Image(size, size, color.NRGBA{R: accent.R, G: accent.G, B: accent.B, A: 255})
	mark := icons.WinBoxMark().Image(size, size, color.NRGBA{R: ink.R, G: ink.G, B: ink.B, A: 255})
	draw.Draw(bitmap, bitmap.Bounds(), mark, mark.Bounds().Min, draw.Over)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, bitmap); err != nil {
		log.Printf("encode WinBox icon: %v", err)
		return nil
	}
	nativeIconCache.accent, nativeIconCache.png = accent, encoded.Bytes()
	return nativeIconCache.png
}

func NewWindow(options mygo.WindowOptions) *mygo.Window {
	window := mygo.NewWindow(options)
	if icon := NativeIcon(); icon != nil {
		if err := window.SetIcon(icon); err != nil {
			log.Printf("set WinBox window icon: %v", err)
		}
	}
	return window
}
