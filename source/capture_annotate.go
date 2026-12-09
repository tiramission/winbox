package main

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// annotateTool is one drawing mode of the selection's annotation bar.
type annotateTool int

const (
	toolNone annotateTool = iota
	toolRect
	toolEllipse
	toolArrow
	toolPen
	toolText
	toolMosaic
)

// annotateColors is the fixed palette: four colors chosen to read on any
// screen content in both themes.
var annotateColors = []color.RGBA{
	{R: 0xE5, G: 0x48, B: 0x4D, A: 255}, // red
	{R: 0xFF, G: 0xC5, B: 0x3D, A: 255}, // yellow
	{R: 0x3E, G: 0x63, B: 0xDD, A: 255}, // blue
	{R: 0xFF, G: 0xFF, B: 0xFF, A: 255}, // white
}

var annotateColorNames = []string{"红色", "黄色", "蓝色", "白色"}

// annotateStrokes maps a stroke slot to a pixel width and the text size that
// keeps labels in proportion to the strokes around them.
var annotateStrokes = []struct {
	width    float32
	fontSize int
}{
	{2, 16},
	{3, 20},
	{4, 25},
}

// annotation is one committed drawing operation, stored in the screen
// coordinates the selection uses so every frame can render its share.
type annotation struct {
	tool   annotateTool
	color  color.RGBA
	width  float32
	points []image.Point
	// picture caches the UI bitmap of the annotation's artwork for the live
	// overlay.
	picture *ui.Bitmap
	// flat is the rendered artwork; flatOrigin places it on screen.
	flat       *image.RGBA
	flatOrigin image.Point
}

// textEdit is the in-progress text annotation.
type textEdit struct {
	at            image.Point
	value         string
	preview       *ui.Bitmap
	previewBounds image.Rectangle
}

func (t annotateTool) label() string {
	switch t {
	case toolRect:
		return "矩形"
	case toolEllipse:
		return "椭圆"
	case toolArrow:
		return "箭头"
	case toolPen:
		return "画笔"
	case toolText:
		return "文字"
	case toolMosaic:
		return "马赛克"
	}
	return "无"
}

// hotkey returns the keyboard shortcut that picks the tool.
func (t annotateTool) hotkey() string {
	switch t {
	case toolRect:
		return "R"
	case toolEllipse:
		return "E"
	case toolArrow:
		return "A"
	case toolPen:
		return "P"
	case toolText:
		return "T"
	case toolMosaic:
		return "M"
	}
	return ""
}

// --- text rasterization -----------------------------------------------------

var (
	textFontOnce sync.Once
	textFont     *opentype.Font
)

// loadTextFont reads a system font that covers Chinese text. Everything ships
// no font files; Windows always has one of these.
func loadTextFont() {
	textFontOnce.Do(func() {
		candidates := []string{"msyh.ttc", "msyhbd.ttc", "simhei.ttf", "segoeui.ttf", "arial.ttf"}
		for _, name := range candidates {
			data, err := os.ReadFile(filepath.Join(os.Getenv("WINDIR"), "Fonts", name))
			if err != nil {
				continue
			}
			faces, err := opentype.ParseCollection(data)
			if err != nil {
				continue
			}
			if parsed, err := faces.Font(0); err == nil {
				textFont = parsed
				return
			}
		}
	})
}

// textFace returns a face of the requested pixel size, reusing parsed fonts
// across sizes.
func textFace(size int) (font.Face, error) {
	loadTextFont()
	if textFont == nil {
		return nil, os.ErrNotExist
	}
	return opentype.NewFace(textFont, &opentype.FaceOptions{
		Size:    float64(size),
		DPI:     96,
		Hinting: font.HintingFull,
	})
}

// rasterizeText draws text onto a transparent image sized to it, so the live
// overlay and the flattened output share the exact same pixels.
func rasterizeText(text string, size int, col color.RGBA) *image.RGBA {
	if text == "" {
		return nil
	}
	face, err := textFace(size)
	if err != nil {
		return nil
	}
	defer face.Close()
	measure := &font.Drawer{Face: face}
	width := measure.MeasureString(text).Ceil()
	margin := size/3 + 2
	img := image.NewRGBA(image.Rect(0, 0, width+margin*2, size+margin*2))
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(col),
		Face: face,
		Dot:  fixed.P(margin, margin+size-size/6),
	}
	d.DrawString(text)
	return img
}

// --- drawing primitives with coverage anti-aliasing ---------------------------
//
// Strokes stamp circles whose coverage is computed per pixel, so diagonal and
// curved edges get a one-pixel feather instead of staircase steps. The same
// primitives render the live draft and the flattened output.

func fillCircle(dst *image.RGBA, cx, cy, radius float64, col color.RGBA) {
	if radius < 0.5 {
		radius = 0.5
	}
	minX := int(math.Floor(cx - radius - 1))
	maxX := int(math.Ceil(cx + radius + 1))
	minY := int(math.Floor(cy - radius - 1))
	maxY := int(math.Ceil(cy + radius + 1))
	for y := minY; y <= maxY; y++ {
		if y < dst.Rect.Min.Y || y >= dst.Rect.Max.Y {
			continue
		}
		dy := float64(y) + 0.5 - cy
		for x := minX; x <= maxX; x++ {
			if x < dst.Rect.Min.X || x >= dst.Rect.Max.X {
				continue
			}
			dx := float64(x) + 0.5 - cx
			d := math.Sqrt(dx*dx + dy*dy)
			cov := radius + 0.5 - d
			if cov <= 0 {
				continue
			}
			if cov > 1 {
				cov = 1
			}
			blendPixel(dst, x, y, col, float64(col.A)*cov)
		}
	}
}

// thickLine strokes a segment with round caps by stamping a circle at every
// pixel along it, so even a thin stroke stays continuous.
func thickLine(dst *image.RGBA, a, b image.Point, radius float64, col color.RGBA) {
	length := math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y))
	steps := int(length) + 1
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x := float64(a.X) + (float64(b.X-a.X))*t
		y := float64(a.Y) + (float64(b.Y-a.Y))*t
		fillCircle(dst, x, y, radius, col)
	}
}

func fillRectPixels(dst *image.RGBA, r image.Rectangle, col color.RGBA) {
	r = r.Intersect(dst.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			blendPixel(dst, x, y, col, float64(col.A))
		}
	}
}

// blendPixel composites col over dst with an effective alpha in [0, 255].
func blendPixel(dst *image.RGBA, x, y int, col color.RGBA, alpha float64) {
	i := dst.PixOffset(x, y)
	srcA := alpha
	if srcA <= 0 {
		return
	}
	if srcA >= 255 {
		dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = col.R, col.G, col.B, 255
		return
	}
	dstA := uint32(dst.Pix[i+3])
	a := uint32(srcA)
	outA := a + dstA*(255-a)/255
	if outA == 0 {
		dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = 0, 0, 0, 0
		return
	}
	channels := []byte{col.R, col.G, col.B}
	for c, ch := range channels {
		src := uint32(ch) * a
		back := uint32(dst.Pix[i+c]) * (255 - a)
		dst.Pix[i+c] = byte((src + back) / 255)
	}
	dst.Pix[i+3] = byte(outA)
}

// --- annotation artwork -------------------------------------------------------
//
// Every committed annotation renders its own artwork once, into a bitmap that
// covers its bounding box plus the stroke margin. The live overlay and the
// flattened output draw that same bitmap, so what you see is what you get.

func (a *annotation) bounds() image.Rectangle {
	r := image.Rectangle{Min: a.points[0], Max: a.points[0]}
	for _, p := range a.points[1:] {
		r = image.Rectangle{
			Min: image.Pt(min(r.Min.X, p.X), min(r.Min.Y, p.Y)),
			Max: image.Pt(max(r.Max.X, p.X), max(r.Max.Y, p.Y)),
		}
	}
	return r
}

func (a *annotation) margin() int {
	margin := int(a.width)*2 + 8
	if a.tool == toolMosaic {
		margin = int(mosaicBrush(a.width)) + mosaicBlock + 4
	}
	return margin
}

// artwork renders (and caches) the annotation into its own bitmap. sample
// answers the average color of a mosaic block in screen coordinates.
func (a *annotation) artwork(sample func(block image.Point) color.RGBA) *image.RGBA {
	return a.artworkInto(sample, nil)
}

func (a *annotation) artworkInto(sample func(image.Point) color.RGBA, buffer *image.RGBA) *image.RGBA {
	if a.flat != nil {
		return a.flat
	}
	bounds := a.bounds()
	margin := a.margin()
	size := bounds.Size().Add(image.Pt(margin*2, margin*2))
	rect := image.Rectangle{Max: size}
	var img *image.RGBA
	stride := size.X * 4
	if buffer != nil && cap(buffer.Pix) >= stride*size.Y {
		pixels := buffer.Pix[:stride*size.Y]
		clear(pixels)
		img = &image.RGBA{Pix: pixels, Stride: stride, Rect: rect}
	} else {
		img = image.NewRGBA(rect)
	}
	offset := bounds.Min.Sub(image.Pt(margin, margin))
	local := func(p image.Point) image.Point { return p.Sub(offset) }
	half := float64(a.width) / 2
	switch a.tool {
	case toolRect:
		r := image.Rectangle{Min: local(a.points[0]), Max: local(a.points[1])}
		normalizeRect(&r)
		w := int(a.width)
		fillRectPixels(img, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+w), a.color)
		fillRectPixels(img, image.Rect(r.Min.X, r.Max.Y-w, r.Max.X, r.Max.Y), a.color)
		fillRectPixels(img, image.Rect(r.Min.X, r.Min.Y+w, r.Min.X+w, r.Max.Y-w), a.color)
		fillRectPixels(img, image.Rect(r.Max.X-w, r.Min.Y+w, r.Max.X, r.Max.Y-w), a.color)
	case toolEllipse:
		drawEllipseOutline(img, local(a.points[0]), local(a.points[1]), a.width, a.color)
	case toolArrow:
		drawArrow(img, local(a.points[0]), local(a.points[1]), a.width, a.color)
	case toolPen:
		points := make([]image.Point, 0, len(a.points))
		for _, p := range a.points {
			points = append(points, local(p))
		}
		drawPen(img, points, half, a.color)
	case toolMosaic:
		for i := 1; i < len(a.points); i++ {
			mosaicStroke(img, a.points[i-1], a.points[i], a.width, offset, sample)
		}
	}
	a.flatOrigin = offset
	a.flat = img
	return img
}

func drawEllipseOutline(dst *image.RGBA, a, b image.Point, width float32, col color.RGBA) {
	r := image.Rectangle{Min: a, Max: b}
	normalizeRect(&r)
	rx := float64(r.Dx()) / 2
	ry := float64(r.Dy()) / 2
	if rx < 1 || ry < 1 {
		return
	}
	// Sample roughly every pixel of the perimeter so the curve stays smooth.
	perimeter := math.Pi * (3*(rx+ry) - math.Sqrt((3*rx+ry)*(rx+3*ry)))
	segments := int(perimeter) + 12
	half := float64(width) / 2
	prev := image.Pt(r.Max.X, r.Min.Y+int(ry))
	for i := 1; i <= segments; i++ {
		angle := 2 * math.Pi * float64(i) / float64(segments)
		pt := r.Min.Add(image.Pt(int(rx+rx*math.Cos(angle)), int(ry+ry*math.Sin(angle))))
		thickLine(dst, prev, pt, half, col)
		prev = pt
	}
}

func drawPen(dst *image.RGBA, points []image.Point, radius float64, col color.RGBA) {
	for i := 1; i < len(points); i++ {
		thickLine(dst, points[i-1], points[i], radius, col)
	}
	if len(points) == 1 {
		fillCircle(dst, float64(points[0].X), float64(points[0].Y), radius, col)
	}
}

func drawArrow(dst *image.RGBA, from, to image.Point, width float32, col color.RGBA) {
	half := float64(width) / 2
	thickLine(dst, from, to, half, col)
	// The head is a chevron: two segments going back from the tip.
	angle := math.Atan2(float64(to.Y-from.Y), float64(to.X-from.X))
	length := 12 + float64(width)*2
	for _, side := range []float64{-1, 1} {
		dir := angle + math.Pi + side*0.45
		back := to.Add(image.Pt(int(math.Round(length*math.Cos(dir))), int(math.Round(length*math.Sin(dir)))))
		thickLine(dst, to, back, half+1, col)
	}
}

const mosaicBlock = 10

func mosaicBrush(width float32) float64 {
	return 8 + float64(width)*3
}

func normalizeRect(r *image.Rectangle) {
	if r.Max.X < r.Min.X {
		r.Min.X, r.Max.X = r.Max.X, r.Min.X
	}
	if r.Max.Y < r.Min.Y {
		r.Min.Y, r.Max.Y = r.Max.Y, r.Min.Y
	}
}

// --- flatten ------------------------------------------------------------------

// flatten composites the captured frames with every annotation into the image
// that copy and pin hand out.
func flatten(region image.Rectangle, frames []screenFrame, annotations []annotation) *image.RGBA {
	base := cropFrames(region, frames)
	source := selection{frames: frames}
	for i := range annotations {
		a := &annotations[i]
		a.artwork(source.mosaicBlockColor)
		at := a.flatOrigin.Sub(region.Min)
		draw.Draw(base, image.Rect(at.X, at.Y, at.X+a.flat.Rect.Dx(), at.Y+a.flat.Rect.Dy()), a.flat, image.Point{}, draw.Over)
	}
	return base
}

// annotatePointer handles drawing gestures while an annotation tool is active.
func (c *capture) annotatePointer(s *selection, pointer image.Point, ev captureInput) bool {
	switch ev.Kind {
	case capturePress:
		if ev.Button != 0 {
			return true
		}
		if !pointer.In(s.region) {
			return true
		}
		if s.text != nil {
			c.commitText(s)
			return true
		}
		if s.tool == toolText {
			s.text = &textEdit{at: pointer}
			c.updateTextPreview(s)
			c.refreshTextEditor(s)
			return true
		}
		s.draftFlat = image.NewRGBA(image.Rectangle{})
		s.draftPicture = nil
		switch s.tool {
		case toolPen, toolMosaic:
			s.draftPoints = []image.Point{pointer}
		default:
			s.draftPoints = []image.Point{pointer, pointer}
		}
		c.invalidateCapture(s)
		return true
	case captureMove:
		if s.draftFlat == nil {
			return true
		}
		c.moveAnnotation(s, pointer)
		c.invalidateSelection(s)
		return true
	case captureRelease:
		if ev.Button != 0 || s.draftFlat == nil {
			return true
		}
		if ev.Canceled {
			s.draftFlat, s.draftPicture, s.draftPoints = nil, nil, nil
			c.invalidateSelection(s)
			return true
		}
		c.moveAnnotation(s, pointer)
		c.finishAnnotation(s)
		return true
	case captureScroll:
		return true
	default:
		return false
	}
}

func (c *capture) moveAnnotation(s *selection, pointer image.Point) {
	pointer.X = min(max(pointer.X, s.region.Min.X), s.region.Max.X-1)
	pointer.Y = min(max(pointer.Y, s.region.Min.Y), s.region.Max.Y-1)
	last := s.draftPoints[len(s.draftPoints)-1]
	if last == pointer {
		return
	}
	col := annotateColors[s.color]
	width := annotateStrokes[s.stroke].width
	switch s.tool {
	case toolPen, toolMosaic:
		s.draftPoints = append(s.draftPoints, pointer)
		stroke := annotation{tool: s.tool, width: width}
		part := selectionBounds(last, pointer).Inset(-stroke.margin()).Intersect(s.region)
		if !part.In(s.draftFlat.Bounds()) {
			bounds := s.draftFlat.Bounds().Union(part.Inset(-32)).Intersect(s.region)
			buffer := image.NewRGBA(bounds)
			draw.Draw(buffer, s.draftFlat.Bounds(), s.draftFlat, s.draftFlat.Bounds().Min, draw.Src)
			s.draftFlat = buffer
		}
		if s.tool == toolPen {
			thickLine(s.draftFlat, last, pointer, float64(width)/2, col)
		} else {
			mosaicStroke(s.draftFlat, last, pointer, width, image.Point{}, s.mosaicBlockColor)
		}
	default:
		s.draftPoints[1] = pointer
		shape := annotation{tool: s.tool, color: col, width: width, points: s.draftPoints}
		s.draftFlat = shape.artworkInto(s.mosaicBlockColor, s.draftFlat)
		s.draftFlat.Rect = s.draftFlat.Rect.Add(shape.flatOrigin)
	}
	if s.draftPicture == nil {
		s.draftPicture = ui.NewBitmap(s.draftFlat)
	} else {
		s.draftPicture.Update(s.draftFlat)
	}
}

func (c *capture) finishAnnotation(s *selection) {
	points := s.draftPoints
	tool := s.tool
	s.draftFlat, s.draftPicture, s.draftPoints = nil, nil, nil
	defer c.invalidateSelection(s)
	switch tool {
	case toolRect, toolEllipse:
		r := image.Rectangle{Min: points[0], Max: points[1]}
		normalizeRect(&r)
		if r.Dx() < 3 || r.Dy() < 3 {
			return
		}
		points = []image.Point{r.Min, r.Max}
	case toolArrow:
		if math.Hypot(float64(points[1].X-points[0].X), float64(points[1].Y-points[0].Y)) < 8 {
			return
		}
	case toolPen, toolMosaic:
		if len(points) < 2 {
			return
		}
	}
	s.annotations = append(s.annotations, annotation{
		tool: tool, color: annotateColors[s.color], width: annotateStrokes[s.stroke].width, points: points,
	})
	s.redo = nil
	if s.toolbar != nil {
		s.toolbarChanges.Update(func(n uint64) uint64 { return n + 1 })
	}
}

// invalidateCapture redraws every selection overlay and keeps the action bar
// above them, so it can never slip behind the full-screen shade mid-session.
func (c *capture) invalidateCapture(s *selection) {
	c.invalidateSelection(s)
	c.raiseSelection(s)
}

// commitText turns the editor's value into a text annotation.
func (c *capture) commitText(s *selection) {
	if s.text == nil {
		return
	}
	value := strings.TrimRight(s.text.value, " ")
	if pixels := rasterizeText(value, annotateStrokes[s.stroke].fontSize, annotateColors[s.color]); pixels != nil {
		s.annotations = append(s.annotations, annotation{
			flat:       pixels,
			flatOrigin: s.text.at,
		})
		s.redo = nil
	}
	c.finishTextEdit(s)
}

func (c *capture) updateTextPreview(s *selection) {
	editor := s.text
	if editor == nil {
		return
	}
	if pixels := rasterizeText(editor.value+"|", annotateStrokes[s.stroke].fontSize, annotateColors[s.color]); pixels != nil {
		editor.previewBounds = pixels.Bounds()
		if editor.preview == nil {
			editor.preview = ui.NewBitmap(pixels)
		} else {
			editor.preview.Update(pixels)
		}
	}
	c.invalidateSelection(s)
}

func (c *capture) finishTextEdit(s *selection) {
	s.text = nil
	c.invalidateSelection(s)
	c.refreshTextEditor(s)
}

func (c *capture) refreshTextEditor(s *selection) {
	if s.toolbar != nil {
		c.positionToolbar(s)
		s.toolbarChanges.Update(func(n uint64) uint64 { return n + 1 })
	}
}

// pickTool selects or toggles an annotation tool and clears any draft.
func (c *capture) pickTool(s *selection, tool annotateTool) {
	if s.text != nil {
		c.finishTextEdit(s)
	}
	if s.tool == tool {
		s.tool = toolNone
	} else {
		s.tool = tool
	}
	s.draftFlat, s.draftPicture, s.draftPoints = nil, nil, nil
	c.invalidateCapture(s)
	if s.toolbar != nil {
		s.toolbarChanges.Update(func(n uint64) uint64 { return n + 1 })
	}
}

func (c *capture) cycleColor(s *selection) {
	c.pickColor(s, (s.color+1)%len(annotateColors))
}

func (c *capture) pickColor(s *selection, index int) {
	s.color = index
	c.invalidateCapture(s)
	s.toolbarChanges.Update(func(n uint64) uint64 { return n + 1 })
}

func (c *capture) pickStroke(s *selection, index int) {
	if index < 0 || index >= len(annotateStrokes) {
		return
	}
	s.stroke = index
	c.invalidateCapture(s)
	if s.toolbar != nil {
		s.toolbarChanges.Update(func(n uint64) uint64 { return n + 1 })
	}
}

func (c *capture) undoAnnotation(s *selection) {
	if len(s.annotations) == 0 {
		return
	}
	last := s.annotations[len(s.annotations)-1]
	s.annotations = s.annotations[:len(s.annotations)-1]
	s.redo = append(s.redo, last)
	c.invalidateCapture(s)
	if s.toolbar != nil {
		s.toolbarChanges.Update(func(n uint64) uint64 { return n + 1 })
	}
}

func (c *capture) redoAnnotation(s *selection) {
	if len(s.redo) == 0 {
		return
	}
	last := s.redo[len(s.redo)-1]
	s.redo = s.redo[:len(s.redo)-1]
	s.annotations = append(s.annotations, last)
	c.invalidateCapture(s)
	if s.toolbar != nil {
		s.toolbarChanges.Update(func(n uint64) uint64 { return n + 1 })
	}
}

// mosaicStroke paints one mosaic segment into the draft buffer, averaging the
// blocks it touches over every screen frame the selection spans.
func mosaicStroke(dst *image.RGBA, from, to image.Point, width float32, origin image.Point, sample func(image.Point) color.RGBA) {
	radius := mosaicBrush(width)
	length := math.Hypot(float64(to.X-from.X), float64(to.Y-from.Y))
	steps := int(length/2) + 1
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		pt := image.Pt(int(float64(from.X)+(float64(to.X-from.X))*t), int(float64(from.Y)+(float64(to.Y-from.Y))*t))
		bx := (pt.X - (pt.X%mosaicBlock+mosaicBlock)%mosaicBlock) / mosaicBlock
		by := (pt.Y - (pt.Y%mosaicBlock+mosaicBlock)%mosaicBlock) / mosaicBlock
		r := int(math.Ceil(radius / mosaicBlock))
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				key := image.Point{X: (bx + dx) * mosaicBlock, Y: (by + dy) * mosaicBlock}
				centre := image.Pt(key.X+mosaicBlock/2, key.Y+mosaicBlock/2)
				if math.Hypot(float64(centre.X-pt.X), float64(centre.Y-pt.Y)) > radius {
					continue
				}
				at := image.Rectangle{Min: key, Max: key.Add(image.Pt(mosaicBlock, mosaicBlock))}.Sub(origin)
				if at.Overlaps(dst.Bounds()) {
					fillRectPixels(dst, at, sample(key))
				}
			}
		}
	}
}

// mosaicBlockColor answers (and remembers) the averaged color of one mosaic
// block for the current selection, sampled from every frame the block spans.
func (s *selection) mosaicBlockColor(key image.Point) color.RGBA {
	if s.mosaicColors == nil {
		s.mosaicColors = map[image.Point]color.RGBA{}
	}
	if col, ok := s.mosaicColors[key]; ok {
		return col
	}
	var sr, sg, sb, sa uint64
	n := uint64(0)
	frames := s.frames
	if s.windowPixels != nil {
		frames = []screenFrame{{bounds: s.windowPixels.Bounds(), pixels: s.windowPixels}}
	}
	for _, f := range frames {
		part := image.Rect(key.X, key.Y, key.X+mosaicBlock, key.Y+mosaicBlock).Intersect(f.bounds)
		if part.Empty() {
			continue
		}
		for y := part.Min.Y; y < part.Max.Y; y++ {
			for x := part.Min.X; x < part.Max.X; x++ {
				i := f.pixels.PixOffset(x, y)
				sr += uint64(f.pixels.Pix[i])
				sg += uint64(f.pixels.Pix[i+1])
				sb += uint64(f.pixels.Pix[i+2])
				sa += uint64(f.pixels.Pix[i+3])
			}
		}
		n += uint64(part.Dx() * part.Dy())
	}
	if n == 0 {
		return color.RGBA{}
	}
	col := color.RGBA{R: byte(sr / n), G: byte(sg / n), B: byte(sb / n), A: byte(sa / n)}
	s.mosaicColors[key] = col
	return col
}
