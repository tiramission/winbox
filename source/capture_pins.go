package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/icons"
	"github.com/tiramission/winbox/source/internal/winapi"
)

// pinHintDuration is how long a pin shows its scale after the wheel moves.
const pinHintDuration = 600 * time.Millisecond

type pinWindow struct {
	id             int
	size           image.Point
	through        ui.Signal[bool]
	window         *mygo.Window
	restoreOpacity float64
}

func (pin *pinWindow) setClickThrough(enabled bool) {
	window := pin.window
	if window.IgnoresMouseEvents() == enabled {
		return
	}
	if enabled {
		pin.restoreOpacity = window.Opacity()
		window.SetOpacity(pin.restoreOpacity * 0.7)
	} else {
		window.SetOpacity(pin.restoreOpacity)
	}
	window.SetIgnoreMouseEvents(enabled)
	pin.through.Set(enabled)
}

func centeredRect(centre, size image.Point) image.Rectangle {
	return image.Rectangle{
		Min: image.Pt(centre.X-size.X/2, centre.Y-size.Y/2),
		Max: image.Pt(centre.X+(size.X-size.X/2), centre.Y+(size.Y-size.Y/2)),
	}
}

func (c *capture) pin(s *selection) {
	if c.active != s || s.delay != nil || s.dialogOpen || s.region.Empty() {
		return
	}
	c.commitText(s)
	region := s.region
	pixels := s.outputImage()
	transparent := s.windowPixels != nil
	c.closeSelection()
	c.showPin(pixels, region, transparent)
}

func (c *capture) pinFromShortcut() error {
	if s := c.active; s != nil {
		if s.delay != nil || s.windowBusy || s.dragging || s.draftFlat != nil || s.dialogOpen {
			return fmt.Errorf("截图正在处理中，请稍后再贴图")
		}
		if s.toolbar != nil && !s.region.Empty() {
			c.pin(s)
			return nil
		}
	}
	data := mygo.Clipboard.ReadImage()
	if len(data) == 0 {
		return fmt.Errorf("剪贴板中没有图片")
	}
	pixels, err := png.Decode(bytes.NewReader(data))
	if err != nil || pixels.Bounds().Empty() {
		return fmt.Errorf("无法读取剪贴板图片")
	}
	area := winapi.MonitorWorkArea(winapi.CursorPosition())
	if area.Empty() {
		return fmt.Errorf("无法确定贴图所在的屏幕")
	}
	c.closeSelection()
	centre := area.Min.Add(area.Size().Div(2))
	c.showPin(pixels, centeredRect(centre, pixels.Bounds().Size()), true)
	return nil
}

func (c *capture) showPin(pixels image.Image, region image.Rectangle, transparent bool) {
	bitmap := ui.NewBitmap(pixels)
	original := region
	c.nextPinID++
	pin := &pinWindow{id: c.nextPinID, size: pixels.Bounds().Size()}
	var w *mygo.Window
	var start image.Point
	var initial image.Rectangle
	dragging := false
	opacity := 1.0
	var zoomLabel ui.Signal[string]
	var hovered ui.Signal[bool]
	var zoomHintTimer *time.Timer
	var zoomHintGeneration uint64
	// centre tracks the pin's current location so zoom and reset keep it there.
	centre := image.Pt(region.Min.X+region.Dx()/2, region.Min.Y+region.Dy()/2)
	scale := 1.0
	// savedScale holds the zoom the pin had before the last reset, so the
	// "上次缩放" basis can bring it back.
	savedScale := 1.0
	var zoomMu sync.Mutex
	pendingScale := scale
	zoomScheduled := false
	pinClosed := false
	scheduleZoom := func(next float64) {
		zoomMu.Lock()
		pendingScale = next
		if zoomScheduled {
			zoomMu.Unlock()
			return
		}
		zoomScheduled = true
		zoomMu.Unlock()

		// Wheel events often arrive in a burst. Apply only the latest target
		// size once per short interval so the window and bitmap are not resized
		// and rendered for every individual event.
		time.AfterFunc(12*time.Millisecond, func() {
			mygo.RunOnMain(func() {
				zoomMu.Lock()
				if pinClosed {
					zoomScheduled = false
					zoomMu.Unlock()
					return
				}
				target := pendingScale
				zoomScheduled = false
				zoomMu.Unlock()

				scale = target
				width := int(math.Round(float64(original.Dx()) * target))
				height := int(math.Round(float64(original.Dy()) * target))
				winapi.MoveResizePixels(w.NativeHandle(), centeredRect(centre, image.Pt(max(1, width), max(1, height))))
			})
		})
	}
	w = design.NewWindow(mygo.WindowOptions{Title: "WinBox 贴图", Width: 200, Height: 160, Frameless: true, Hidden: true, AlwaysOnTop: true, SkipTaskbar: true, Transparent: transparent, Content: design.FloatingView(func() {
		frame := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
		if transparent {
			ui.Current().Root().Style(style.Background(style.Transparent))
		}
		frame.OnHover(hovered.Set)
		frame.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if r.W < 4 || r.H < 4 {
				return
			}
			// A hairline of accent colour with a one-pixel highlight inside it:
			// enough to lift the pin off the desktop without eating into the
			// picture. The pin never takes the focus, so the accent comes from
			// design rather than the window's dimmed palette.
			accent := design.Accent()
			p.Border(r, accent.Alpha(0.95), 1, 4)
			if r.W > 6 && r.H > 6 {
				p.Border(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, accent.Mix(style.RGB(255, 255, 255), 0.55).Alpha(0.4), 1, 3)
			}
		})
		frame.Children(func() {
			bindCapturePointer(ui.Image(bitmap).Element.Style(style.Width(style.Fill), style.Height(style.Fill), style.Cursor(style.CursorGrab)), func(ev captureInput) bool {
				hwnd := w.NativeHandle()
				switch ev.Kind {
				case capturePress:
					if ev.Button != 0 {
						return false
					}
					if ev.Clicks >= 2 {
						zoomMu.Lock()
						if c.pinKeepZoom {
							// Toggle between the two most recent zoom levels, so an
							// accidental double-click is undoable.
							if scale != 1 {
								savedScale = scale
								pendingScale = 1
							} else if savedScale != 1 {
								pendingScale = savedScale
							}
							scale = pendingScale
						} else {
							savedScale = scale
							pendingScale = 1
							scale = 1
						}
						zoomMu.Unlock()
						size := image.Pt(max(1, int(math.Round(float64(original.Dx())*scale))), max(1, int(math.Round(float64(original.Dy())*scale))))
						winapi.MoveResizePixels(hwnd, centeredRect(centre, size))
						zoomLabel.Set("")
						return true
					}
					start, initial, dragging = winapi.PointerPixels(hwnd, ev.X, ev.Y), winapi.WindowPixels(hwnd), true
				case captureMove:
					if !dragging {
						return false
					}
					rect := initial.Add(winapi.CursorPosition().Sub(start))
					winapi.MoveResizePixels(hwnd, rect)
					centre = image.Pt(rect.Min.X+rect.Dx()/2, rect.Min.Y+rect.Dy()/2)
				case captureRelease:
					if ev.Button == 1 && !ev.Canceled {
						mygo.NewMenu(c.pinActions(pin, false)).Popup(w)
						return true
					}
					if !dragging {
						return false
					}
					dragging = false
					if !ev.Canceled {
						rect := initial.Add(winapi.CursorPosition().Sub(start))
						winapi.MoveResizePixels(hwnd, rect)
						centre = image.Pt(rect.Min.X+rect.Dx()/2, rect.Min.Y+rect.Dy()/2)
					}
				case captureScroll:
					if ev.DY == 0 {
						return false
					}
					if ev.Mods&ui.Alt != 0 {
						opacity = min(1, max(0.25, opacity+math.Copysign(0.1, float64(-ev.DY))))
						w.SetOpacity(opacity)
						return true
					}
					zoomMu.Lock()
					next := pendingScale * math.Pow(1.18, math.Copysign(1, float64(-ev.DY)))
					zoomMu.Unlock()
					width := int(math.Round(float64(original.Dx()) * next))
					height := int(math.Round(float64(original.Dy()) * next))
					if max(width, height) > 8192 || max(width, height) < 32 {
						return true
					}
					scheduleZoom(next)

					zoomLabel.Set(fmt.Sprintf("%d%%", int(math.Round(next*100))))
					if zoomHintTimer != nil {
						zoomHintTimer.Stop()
					}
					zoomHintGeneration++
					generation := zoomHintGeneration
					zoomHintTimer = time.AfterFunc(pinHintDuration, func() {
						mygo.RunOnMain(func() {
							if !w.IsDestroyed() && generation == zoomHintGeneration {
								zoomLabel.Set("")
							}
						})
					})
					return true
				default:
					return false
				}
				return true
			})
			ui.Show(&pin.through, func() {
				ui.Row().Style(style.Position(style.Absolute), style.Top(4), style.Right(4), style.Align(style.Center), style.Justify(style.Center), style.Gap(4), style.Padding(0, 5), style.Radius(design.RadiusKeycap), style.Height(22)).Material(glass.Glass{Tint: style.Palette.Surface.Alpha(0.8)}).Children(func() {
					ui.Icon(icons.EyeOff()).Style(style.Width(14), style.Height(14), style.TextColor(style.Palette.Accent))
					ui.Textf("%d", pin.id).Style(style.FontSize(design.FontKeycap))
				})
			}, func() {
				ui.Show(func() bool { return hovered.Get() || zoomLabel.Get() != "" }, func() {
					ui.Row().Style(style.Position(style.Absolute), style.Top(4), style.Right(4), style.Gap(design.SpaceXS)).Children(func() {
						ui.Show(func() bool { return zoomLabel.Get() != "" }, func() {
							box := ui.Box().Style(style.Padding(5, 2), style.Radius(design.RadiusKeycap)).Material(glass.Glass{Tint: style.RGBA(26, 24, 21, 0.82)})
							box.Children(func() {
								ui.Text(&zoomLabel).Style(style.FontSize(design.FontKeycap), style.TextColor(style.RGB(255, 255, 255)))
							})
						})
						design.IconButton(icons.EyeOff(), "鼠标穿透：点击落到下层窗口，用托盘「贴图」找回", design.IconButtonCompact).OnClick(func() {
							pin.setClickThrough(true)
							if c.changed != nil {
								c.changed()
							}
						})
						design.IconButton(icons.X(), "关闭贴图", design.IconButtonCompact).OnClick(func() { w.Destroy() })
					})
				})
			})
		})
	})})
	winapi.HideSystemChrome(w.NativeHandle())
	winapi.DisableActivation(w.NativeHandle())
	pin.window = w
	c.pins = append(c.pins, pin)
	w.OnClosed(func() {
		if zoomHintTimer != nil {
			zoomHintTimer.Stop()
		}
		zoomMu.Lock()
		pinClosed = true
		zoomMu.Unlock()
		c.forgetPin(w)
	})
	winapi.PlacePixels(w.NativeHandle(), region)
	w.ShowInactive()
	winapi.PlacePixels(w.NativeHandle(), region)

	if c.changed != nil {
		c.changed()
	}
}

func (c *capture) forgetPin(target *mygo.Window) {
	kept := c.pins[:0]
	for _, pin := range c.pins {
		if pin.window != target {
			kept = append(kept, pin)
		}
	}
	c.pins = kept
	if c.changed != nil {
		c.changed()
	}
}

func (c *capture) closePins() {
	for _, pin := range append([]*pinWindow(nil), c.pins...) {
		pin.window.Destroy()
	}
	c.pins = nil
	if c.changed != nil {
		c.changed()
	}
}

// showPins brings every pin above the desktop and clears the mouse-transparent
// mode, so the pins answer input again and can be managed.
func (c *capture) showPins() {
	for _, pin := range c.pins {
		c.showPinWindow(pin)
	}
	if c.changed != nil {
		c.changed()
	}
}
