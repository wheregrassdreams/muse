package preview

import (
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/overflowfade"
)

// Content is the pluggable payload of a preview. Its Size is intrinsic, in
// content-local DIPs; Render fits and scales it, then hands Draw the window
// rectangle it landed in. Draw paints through frame.Painter inside the
// canvas clip; it may run more than once a frame and must not keep state.
//
// Selectable returns the text layer a selection drag works on, or nil for
// content that cannot be selected (an image).
//
// Plate reports the opaque sheet transparent content needs behind it (a
// rendered table on the dark scrim), and how much room it keeps around the
// content. ok is false for content that paints its own background.
type Content interface {
	Size() (w, h float32)
	Draw(c *ui.Context, frame Frame)
	Selectable() *TextLayer
	Plate(rect ui.Rect) (Plate, bool)
}

// Plate is the paper sheet behind transparent content. Padding is in
// content-local DIPs, so it zooms with the content; Radius is a window DIP and
// does not.
type Plate struct {
	PadX, PadY float32
	Radius     float32
}

// Frame is where content landed this frame. Rect is the scaled content box in
// window DIPs, next to the painter clipped to Canvas.
type Frame struct {
	Canvas ui.Rect
	Rect   ui.Rect
	// Scale is how many window DIPs one content-local DIP covers.
	Scale   float32
	Painter *ui.Painter
	Theme   *ui.Theme
}

// ContentPoint maps a window point to content-local coordinates.
func (f Frame) ContentPoint(x, y float32) (float32, float32) {
	if f.Scale <= 0 {
		return x - f.Rect.X, y - f.Rect.Y
	}
	return (x - f.Rect.X) / f.Scale, (y - f.Rect.Y) / f.Scale
}

// WindowRect maps a content-local rectangle to window coordinates.
func (f Frame) WindowRect(r ui.Rect) ui.Rect {
	s := f.Scale
	if s <= 0 {
		s = 1
	}
	return ui.Rect{
		X: f.Rect.X + r.X*s,
		Y: f.Rect.Y + r.Y*s,
		W: r.W * s,
		H: r.H * s,
	}
}

// OverflowEdges reports the sides the content continues past. The image
// viewer does not fade them; the diagram viewer does.
func (f Frame) OverflowEdges() overflowfade.Edges {
	const settled float32 = 0.5
	return overflowfade.Edges{
		Top:    f.Rect.Y < f.Canvas.Y-settled,
		Bottom: f.Rect.Y+f.Rect.H > f.Canvas.Y+f.Canvas.H+settled,
		Left:   f.Rect.X < f.Canvas.X-settled,
		Right:  f.Rect.X+f.Rect.W > f.Canvas.X+f.Canvas.W+settled,
	}
}

// BitmapContent is the image adapter: one bitmap, no text, no plate.
type BitmapContent struct {
	Bitmap *ui.Bitmap
}

func NewBitmapContent(b *ui.Bitmap) *BitmapContent { return &BitmapContent{Bitmap: b} }

func (b *BitmapContent) Size() (float32, float32) {
	if b == nil || b.Bitmap == nil {
		return 0, 0
	}
	return ui.ImageSize(b.Bitmap)
}

// Draw scales the bitmap into the frame exactly as ui.Image did before the
// viewer was shared, so the image preview keeps its pixels.
func (b *BitmapContent) Draw(c *ui.Context, frame Frame) {
	if b == nil || b.Bitmap == nil || frame.Painter == nil || frame.Rect.W <= 0 || frame.Rect.H <= 0 {
		return
	}
	frame.Painter.Image(b.Bitmap, frame.Rect, ui.Contain)
}

func (b *BitmapContent) Selectable() *TextLayer { return nil }

func (b *BitmapContent) Plate(rect ui.Rect) (Plate, bool) { return Plate{}, false }

var _ Content = (*BitmapContent)(nil)
