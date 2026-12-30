package main

import (
	"image"
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/icons"
	"github.com/tiramission/winbox/source/internal/winapi"
)

const (
	toolbarWidth      = 620
	toolbarHeight     = 64
	textToolbarWidth  = 320
	textToolbarHeight = 43
)

// captureToolStyle is one icon button of the action bar. The bar itself is
// the single pane of glass; its buttons stay quiet until hovered or chosen, so
// the bar reads as one surface instead of a row of tiny tiles.
var captureToolStyle = style.Of(
	style.Width(28), style.Height(28), style.NoShrink(true),
	style.Align(style.Center), style.Justify(style.Center), style.Radius(8),
	style.Background(style.Transparent), style.BorderWidth(0),
	style.Hover(style.Background(style.Palette.Text.Alpha(0.07))),
	style.Pressed(style.Background(style.Palette.Text.Alpha(0.12))),
	style.Disabled(style.Opacity(0.38)),
)

func (c *capture) showActions(s *selection, at image.Point) {
	if s.toolbar != nil {
		c.positionToolbarAt(s, at)
		s.toolbar.ShowInactive()
		s.toolbar.Focus()
		s.toolbarChanges.Update(func(n uint64) uint64 { return n + 1 })
		c.raiseSelection(s)
		return
	}
	s.toolbar = design.NewWindow(mygo.WindowOptions{Title: "截图操作", Width: toolbarWidth, Height: toolbarHeight, Frameless: true, AlwaysOnTop: true, SkipTaskbar: true, Hidden: true, Transparent: true, Content: design.FloatingView(func() { c.toolbarView(s) })})
	winapi.HideSystemChrome(s.toolbar.NativeHandle())
	toolbar := s.toolbar
	toolbar.OnClosed(func() {
		if c.active == s && s.toolbar == toolbar {
			c.closeSelection()
		}
	})
	s.toolbar.OnBlur(func() {
		if c.active != s || s.adjusting || s.dialogOpen || s.delay != nil || s.toolbar == nil {
			return
		}
		c.raiseSelection(s)
	})
	for i := range s.frames {
		winapi.DisableActivation(s.frames[i].window.NativeHandle())
	}
	c.positionToolbarAt(s, at)
	s.toolbar.ShowInactive()
	s.toolbar.Focus()
	c.raiseSelection(s)
}
func (c *capture) toolbarView(s *selection) {
	// The toolbar is a 40 DIP glass pane at the top of a 64 DIP transparent
	// window; the strip below it carries the hover hint and must stay see-through.
	ui.Current().Root().Style(style.Background(style.Transparent))
	ui.Show(&s.confirmReselect, func() {
		ui.Shortcut(0, ui.KeyEscape, func() { s.confirmReselect.Set(false) })
		design.FloatingPane(design.RadiusFloating,
			style.Of(style.Width(style.Fill), style.Height(38)),
			style.Of(style.Height(style.Fill), style.Direction(style.Horizontal), style.Align(style.Center), style.Padding(0, 12), style.Gap(8)),
			func() {
				ui.Text("重新选择会清除当前标注").Style(style.FontSize(design.FontButton))
				ui.Spacer()
				design.Button("取消", design.ButtonGhost).OnClick(func() { s.confirmReselect.Set(false) })
				design.Button("确认重选", design.ButtonPrimary).OnClick(func() { c.reselect(s) })
			})
	}, func() { c.captureTools(s) })
}

func (c *capture) captureTools(s *selection) {
	ui.Shortcut(ui.Ctrl, ui.KeyC, func() { c.copy(s) })
	ui.Show(func() bool {
		s.toolbarChanges.Get()
		return s.text == nil
	}, func() {
		ui.Shortcut(0, ui.KeyEscape, func() { c.escapeCapture(s) })
		for _, step := range []struct {
			key    ui.Key
			dx, dy int
		}{{ui.KeyLeft, -1, 0}, {ui.KeyRight, 1, 0}, {ui.KeyUp, 0, -1}, {ui.KeyDown, 0, 1}} {
			ui.Shortcut(0, step.key, func() { c.nudge(s, step.dx, step.dy, false) })
			ui.Shortcut(ui.Shift, step.key, func() { c.nudge(s, step.dx, step.dy, true) })
		}
		for _, mapping := range []struct {
			key  ui.Key
			tool annotateTool
		}{{ui.KeyR, toolRect}, {ui.KeyE, toolEllipse}, {ui.KeyA, toolArrow}, {ui.KeyP, toolPen}, {ui.KeyT, toolText}, {ui.KeyM, toolMosaic}} {
			tool := mapping.tool
			ui.Shortcut(0, mapping.key, func() { c.pickTool(s, tool) })
		}
		ui.Shortcut(0, ui.KeyTab, func() { c.cycleColor(s) })
		for _, stroke := range []struct {
			key   ui.Key
			index int
		}{{ui.Key1, 0}, {ui.Key2, 1}, {ui.Key3, 2}} {
			index := stroke.index
			ui.Shortcut(0, stroke.key, func() { c.pickStroke(s, index) })
		}
		ui.Shortcut(ui.Ctrl, ui.KeyZ, func() { c.undoAnnotation(s) })
		ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyZ, func() { c.redoAnnotation(s) })
		ui.Shortcut(0, ui.KeyD, func() { c.startDelay(s, 3) })
		ui.Shortcut(ui.Ctrl, ui.KeyS, func() { c.saveCapture(s) })
		type tooltip struct{ text func() string }
		hovered := ui.NewSignal[*tooltip](nil)
		pointerX := ui.NewSignal(float32(0))
		describe := func(element ui.Element, text func() string) {
			tip := &tooltip{text: text}
			element.OnHover(func(over bool) {
				if over {
					hovered.Set(tip)
				} else if hovered.Peek() == tip {
					hovered.Set(nil)
				}
			})
		}
		button := func(icon *ui.SVG, label string, selected func() bool, action func()) ui.Element {
			el := annotateButton(icon, label, selected, action)
			describe(el, func() string { return label })
			return el
		}
		surface := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).
			OnPointerMove(func(x, _ float32) { pointerX.Set(x) })
		surface.Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				design.FloatingPane(design.RadiusFloating,
					style.Of(style.Width(style.Fill), style.Height(40), style.NoShrink(true)),
					style.Of(style.Height(style.Fill), style.Direction(style.Horizontal),
						style.Padding(0, 10), style.Align(style.Center), style.Justify(style.Center), style.Gap(2)),
					func() {
					button(icons.Undo2(), "撤销标注 (Ctrl+Z)", nil, func() { c.undoAnnotation(s) }).Disabled(func() bool { s.toolbarChanges.Get(); return len(s.annotations) == 0 })
					button(icons.Redo2(), "重做标注 (Ctrl+Shift+Z)", nil, func() { c.redoAnnotation(s) }).Disabled(func() bool { s.toolbarChanges.Get(); return len(s.redo) == 0 })
					annotateSeparator()
					for _, mapping := range []struct {
						tool annotateTool
						icon func() *ui.SVG
					}{{toolRect, icons.Square}, {toolEllipse, icons.Circle}, {toolArrow, icons.MoveUpRight}, {toolPen, icons.Pencil}, {toolText, icons.Type}, {toolMosaic, icons.Grid3x3}} {
						m := mapping
						button(m.icon(), m.tool.label()+" ("+m.tool.hotkey()+")", func() bool { s.toolbarChanges.Get(); return s.tool == m.tool }, func() { c.pickTool(s, m.tool) })
					}
					annotateSeparator()
					ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(2)).Children(func() {
						for index, color := range annotateColors {
							label := "标注颜色：" + annotateColorNames[index]
							active := func() bool { s.toolbarChanges.Get(); return s.color == index }
							swatch := design.ColorSwatch(label, style.RGB(color.R, color.G, color.B), active, 24, func() {
								c.pickColor(s, index)
							})
							describe(swatch, func() string { return label + "（Tab 切换）" })
						}
					})
					strokeHint := func() string {
						s.toolbarChanges.Get()
						return "标注粗细 (1/2/3)：当前" + []string{"细", "中", "粗"}[s.stroke]
					}
					strokes := ui.ButtonBase().Label(strokeHint).Style(captureToolStyle)
					describe(strokes, strokeHint)
					strokes.Children(func() {
						ui.Box().Style(style.Width(14), style.Radius(3), style.Background(style.Palette.Text), style.Height(func() float32 {
							s.toolbarChanges.Get()
							return float32(2 + s.stroke)
						}))
					})
					strokes.OnClick(func() {
						if s.toolbar != nil {
							captureChoiceMenu(s.toolbar, []string{"细", "中", "粗"}, s.stroke, func(index int) { c.pickStroke(s, index) })
						}
					})
					annotateSeparator()
					const copyLabel = "复制截图 (Ctrl+C)"
					describe(captureOutputButton(icons.Copy(), copyLabel, true, func() { c.copy(s) }), func() string { return copyLabel })
					pinLabel := func() string {
						s.toolbarChanges.Get()
						if c.pinKey == "" {
							return "贴图"
						}
						return "贴图 (" + c.pinKey + ")"
					}
					pin := captureOutputButton(icons.Pin(), "", false, func() { c.pin(s) }).Label(pinLabel)
					describe(pin, pinLabel)
					const saveLabel = "保存 PNG (Ctrl+S)"
					describe(captureOutputButton(icons.Download(), saveLabel, false, func() { c.saveCapture(s) }), func() string { return saveLabel })
					annotateSeparator()
					const resetLabel = "重新选择截图范围"
					button(icons.RotateCcw(), resetLabel, nil, func() { c.requestReselect(s) })
					button(icons.Timer(), "3 秒后重新捕获当前目标 (D)", nil, func() { c.startDelay(s, 3) })
					button(icons.X(), "取消截图", nil, c.closeSelection)
				})
				status := ui.NewMemo(func() string {
					s.toolbarChanges.Get()
					return s.problem
				})
				showToolbarHint(func() string {
					if message := status.Get(); message != "" {
						return message
					}
					if tip := hovered.Get(); tip != nil {
						return tip.text()
					}
					return ""
				}, func() float32 {
					if status.Get() != "" {
						return float32(toolbarWidth) / 2
					}
					return pointerX.Get()
				})
			})
		})
	}, func() { c.annotateEditorRow(s) })
}

func captureActionButton(icon *ui.SVG, label string, action func()) {
	design.IconButton(icon, label, design.IconButtonPlain).OnClick(action)
}

func showToolbarHint(text func() string, pointerX func() float32) {
	width := ui.NewMemo(func() float32 {
		layout := ui.ShapeText(text(), style.FontSize(design.FontHint), 0)
		return min(float32(toolbarWidth-8), float32(math.Ceil(float64(layout.Width)))+20)
	})
	ui.Show(func() bool { return text() != "" }, func() {
		pill := ui.Box().Style(style.Position(style.Absolute), style.Bottom(2), style.Width(width),
			style.Left(func() float32 { return min(max(pointerX()-width.Get()/2, 4), toolbarWidth-width.Get()-4) }),
			style.Padding(3, 10), style.Radius(8))
		pill.Material(glass.Glass{Tint: style.Palette.Text.Alpha(0.86)})
		pill.Children(func() {
			ui.Text(text).Style(style.FontSize(design.FontHint), style.TextColor(style.Palette.Background),
				style.MaxLines(1), style.NoWrap(true), style.Ellipsis("…"))
		})
	})
}

func (c *capture) positionToolbar(s *selection) {
	centre := image.Pt(s.region.Min.X+s.region.Dx()/2, s.region.Min.Y+s.region.Dy()/2)
	for _, f := range s.frames {
		if centre.In(f.bounds) {
			c.positionToolbarAt(s, centre)
			return
		}
	}
	for _, f := range s.frames {
		if !s.region.Intersect(f.bounds).Empty() {
			c.positionToolbarAt(s, f.bounds.Min.Add(f.bounds.Size().Div(2)))
			return
		}
	}
}

func (c *capture) positionToolbarAt(s *selection, at image.Point) {
	for _, f := range s.frames {
		if !at.In(f.bounds) {
			continue
		}
		dpi := int(winapi.DPIForWindow(f.window.NativeHandle()))
		bounds := toolbarBounds(s.region, f.bounds, toolbarSize(s), dpi)
		winapi.PlacePixels(s.toolbar.NativeHandle(), bounds)
		return
	}
}

func toolbarBounds(region, monitor image.Rectangle, size image.Point, dpi int) image.Rectangle {
	if dpi <= 0 {
		dpi = 96
	}
	pixels := image.Pt((size.X*dpi+48)/96, (size.Y*dpi+48)/96)
	xpos := region.Min.X + (region.Dx()-pixels.X)/2
	ypos := region.Max.Y + 10
	if ypos+pixels.Y > monitor.Max.Y {
		ypos = region.Min.Y - pixels.Y - 10
	}
	at := image.Pt(
		min(max(xpos, monitor.Min.X), max(monitor.Min.X, monitor.Max.X-pixels.X)),
		min(max(ypos, monitor.Min.Y), max(monitor.Min.Y, monitor.Max.Y-pixels.Y)),
	)
	return image.Rectangle{Min: at, Max: at.Add(pixels)}
}

func toolbarSize(s *selection) image.Point {
	if s.text != nil {
		return image.Pt(textToolbarWidth, textToolbarHeight)
	}
	return image.Pt(toolbarWidth, toolbarHeight)
}

func (c *capture) raiseSelection(s *selection) {
	for i := range s.frames {
		winapi.PlacePixels(s.frames[i].window.NativeHandle(), s.frames[i].bounds)
	}
	if s.toolbar != nil {
		winapi.PlacePixels(s.toolbar.NativeHandle(), winapi.WindowPixels(s.toolbar.NativeHandle()))
	}
}

func (c *capture) keepToolbarVisible(s *selection) {
	s.toolbar.ShowInactive()
	hwnd := s.toolbar.NativeHandle()
	winapi.PlacePixels(hwnd, winapi.WindowPixels(hwnd))
}

// annotateEditorRow is the row the text tool edits in. A real text field keeps
// IME composition and Enter handling predictable.
func (c *capture) annotateEditorRow(s *selection) {
	editor := s.text
	design.FloatingPane(design.RadiusFloating,
		style.Of(style.Width(style.Fill), style.Height(style.Fill)),
		style.Of(style.Height(style.Fill), style.Direction(style.Horizontal), style.Padding(4), style.Gap(4), style.Align(style.Center)),
		func() {
		value := ui.NewSignal(editor.value)
		box := design.Input(ui.TextInput(value).Placeholder("输入标注文字"))
		box.Element.Label("标注文字").Style(style.Grow(1), style.MinWidth(0), style.Height(31), style.Padding(0, 8),
			style.Focused(style.BorderColor(style.Palette.Accent.Alpha(.55)))).
			FocusRingColor(style.Palette.Accent.Alpha(.55)).AutoFocus()
		box.OnChange(func() { editor.value = value.Peek(); c.updateTextPreview(s) })
		box.OnSubmit(func() { c.commitText(s) })
		box.OnTextKey(func(key ui.TextKey) bool {
			if key.Key == ui.KeyEscape {
				c.finishTextEdit(s)
				return true
			}
			return false
		})
		captureOutputButton(icons.Check(), "确认文字", true, func() { c.commitText(s) }).Tooltip("确认文字 (Enter)")
		design.IconButton(icons.X(), "取消文字 (Esc)", design.IconButtonCompact).OnClick(func() { c.finishTextEdit(s) })
		})
}

// annotateButton is one action-bar button; selected draws an accent fill so
// the active tool and toggles read at a glance.
func annotateButton(icon *ui.SVG, label string, selected func() bool, action func()) ui.Element {
	button := ui.ButtonBase().Label(label).OnClick(action).
		Style(captureToolStyle)
	if selected != nil {
		button.Style(style.When(selected,
			style.Background(style.Palette.Accent.Alpha(0.16)),
			style.Hover(style.Background(style.Palette.Accent.Alpha(0.20))),
			style.Pressed(style.Background(style.Palette.Accent.Alpha(0.24)))))
	}
	return button.Children(func() {
		icon := ui.Icon(icon).Style(style.Width(15), style.Height(15), style.TextColor(style.Palette.TextMuted))
		if selected != nil {
			icon.Style(style.When(selected, style.TextColor(style.Palette.Accent)))
		}
	})
}

func captureOutputButton(icon *ui.SVG, label string, primary bool, action func()) ui.Element {
	button := ui.ButtonBase().Label(label).OnClick(action).
		Style(captureToolStyle)
	tone := style.Palette.Accent
	if primary {
		tone = style.Palette.AccentText
		button.Style(style.Background(style.Palette.Accent),
			style.Hover(style.Background(style.Palette.AccentHover)),
			style.Pressed(style.Background(style.Palette.AccentPressed)))
	} else {
		button.Style(style.Background(style.Palette.Accent.Alpha(0.14)),
			style.Hover(style.Background(style.Palette.Accent.Alpha(0.20))),
			style.Pressed(style.Background(style.Palette.Accent.Alpha(0.26))))
	}
	return button.Children(func() {
		ui.Icon(icon).Style(style.Width(15), style.Height(15), style.TextColor(tone))
	})
}

func annotateSeparator() {
	ui.Box().Style(style.Width(1), style.Height(18), style.NoShrink(true), style.Margin(0, 4, 0, 4),
		style.Background(style.Palette.Text.Alpha(0.12)))
}

func captureChoiceMenu(toolbar *mygo.Window, options []string, selected int, choose func(int)) {
	items := make([]*mygo.MenuItem, 0, len(options))
	for i, label := range options {
		items = append(items, &mygo.MenuItem{Label: label, Type: mygo.MenuItemRadio, Checked: i == selected,
			Click: func(*mygo.MenuItem, *mygo.Window) { choose(i) }})
	}
	mygo.NewMenu(items).Popup(toolbar)
}

// escapeCapture is the single Esc handler: first it backs out of whatever
// annotation state is active, then it finishes the capture.
func (c *capture) escapeCapture(s *selection) {
	if c.active != s || s.dialogOpen {
		return
	}
	switch {
	case s.delay != nil:
		c.cancelDelay(s)
		return
	case s.text != nil:
		c.finishTextEdit(s)
		return
	case s.draftFlat != nil:
		s.draftFlat, s.draftPicture, s.draftPoints = nil, nil, nil
		s.tool = toolNone
		c.invalidateCapture(s)
	case s.tool != toolNone:
		s.tool = toolNone
		c.invalidateCapture(s)
	default:
		c.finishCapture(s)
		return
	}
	if s.toolbar != nil {
		s.toolbarChanges.Update(func(n uint64) uint64 { return n + 1 })
	}
}
