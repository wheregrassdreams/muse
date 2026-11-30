package mermaidpreview

import (
	"github.com/egoist/mygo/ui"
	"muse/nativeui/workbench/framework/overflowfade"
)

// Zoom bounds: a diagram smaller than a quarter of its box is unreadable, and
// past 4x the node labels turn into pixels.
const (
	mermaidMinZoom float32 = 0.25
	mermaidMaxZoom float32 = 4
)

// mermaidview is the diagram's view transform: a zoom, and the pan that
// follows the pointer. The host owns it, so the view survives frames and is
// discarded with the preview; it persists nowhere.
type mermaidview struct {
	Zoom   float32
	TX, TY float32

	dragX, dragY float32
	dragging     bool
}

func newMermaidview() mermaidview { return mermaidview{Zoom: 1} }

func mermaidZoom(z float32) float32 { return min(max(z, mermaidMinZoom), mermaidMaxZoom) }

// canvas is where the diagram lands in box: centred, scaled, then panned.
func (v mermaidview) canvas(box ui.Rect, w, h float32) ui.Rect {
	zoom := mermaidZoom(v.Zoom)
	w, h = w*zoom, h*zoom
	return ui.Rect{
		X: box.X + (box.W-w)/2 + v.TX,
		Y: box.Y + (box.H-h)/2 + v.TY,
		W: w,
		H: h,
	}
}

// edges reports the sides the diagram continues past. It is the same rule the
// scroll fades use, read off the content's box instead of an offset.
func (v mermaidview) edges(box ui.Rect, w, h float32) overflowfade.Edges {
	c := v.canvas(box, w, h)
	return overflowfade.Edges{
		Top:    c.Y < box.Y-0.5,
		Bottom: c.Y+c.H > box.Y+box.H+0.5,
		Left:   c.X < box.X-0.5,
		Right:  c.X+c.W > box.X+box.W+0.5,
	}
}

// zoomAt scales about the pointer, so the point under it stays under it.
func (v *mermaidview) zoomAt(px, py float32, box ui.Rect, scale float32) {
	if scale <= 0 {
		return
	}
	cx, cy := box.X+box.W/2+v.TX, box.Y+box.H/2+v.TY
	ux, uy := (px-cx)/mermaidZoom(v.Zoom), (py-cy)/mermaidZoom(v.Zoom)
	v.Zoom = mermaidZoom(mermaidZoom(v.Zoom) * scale)
	v.TX = px - (box.X + box.W/2) - ux*v.Zoom
	v.TY = py - (box.Y + box.H/2) - uy*v.Zoom
}

// zoomBy scales about the box's centre, for the buttons and the keyboard.
func (v *mermaidview) zoomBy(scale float32, box ui.Rect) {
	v.zoomAt(box.X+box.W/2, box.Y+box.H/2, box, scale)
}

func (v *mermaidview) panBy(dx, dy float32) { v.TX, v.TY = v.TX+dx, v.TY+dy }

func (v *mermaidview) beginDrag(x, y float32) {
	v.dragging, v.dragX, v.dragY = true, x, y
}

func (v *mermaidview) dragTo(x, y float32) (dx, dy float32, ok bool) {
	if !v.dragging {
		return 0, 0, false
	}
	dx, dy = x-v.dragX, y-v.dragY
	v.panBy(dx, dy)
	v.dragX, v.dragY = x, y
	return dx, dy, true
}

func (v *mermaidview) endDrag() { v.dragging = false }

func (v *mermaidview) reset() { v.Zoom, v.TX, v.TY = 1, 0, 0 }
