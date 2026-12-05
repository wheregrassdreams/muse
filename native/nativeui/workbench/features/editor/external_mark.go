package editor

import (
	"math"

	"github.com/egoist/mygo/ui"
	"muse/nativeui/workbench/features/editor/render"
)

// The external mark is Lucide's external-link, line set: a rounded box with an
// arrow leaving its top-right corner. Lucide draws it in a 24-unit box at 2.0
// stroke; the path's ink reaches from 3 to 21, plus one unit of half stroke, so
// 20 units. At the type's optical size (0.75 em, 11.25 DIP at 15) the stroke is
// about 1.1 DIP, which is the weight the user's crop asked for and still reads
// on a 1x display.
//
// The mark is type, not a glyph: 0.75 em tall, 0.18 em after the label, its box
// centred on the x-height's centre so the arrow's tip reaches about cap height,
// and drawn in the link ink at 85%. It is an inline object, so the following
// text keeps the gap instead of the mark overprinting it.
const (
	externalMarkEm       = 0.75
	externalMarkGapEm    = 0.18
	externalMarkXHeight  = 0.53
	externalMarkViewSpan = 20.0
	externalMarkStroke   = 2.0
)

// ExternalMarkBox returns the room the mark takes after a link label: the gap
// plus the mark, its height, and how far its box reaches below the baseline so
// that the mark is centred on the x-height.
func ExternalMarkBox(size float32) (width, height, descent float32) {
	mark := size * externalMarkEm
	return ExternalMarkGap(size) + mark, mark, (externalMarkEm - externalMarkXHeight) / 2 * size
}

// ExternalMarkGap is the space between the label's last glyph and the mark.
func ExternalMarkGap(size float32) float32 { return size * externalMarkGapEm }

// ExternalMarkStroke is the Lucide 2.0-unit stroke at this type size.
func ExternalMarkStroke(size float32) float32 {
	return size * externalMarkEm / externalMarkViewSpan * externalMarkStroke
}

// externalMarkPoints maps Lucide's external-link into r, the mark's own box.
// The box is open at its top-right: it runs from the right side down, round the
// bottom and the left, to the top edge. The arrow is the corner and the
// diagonal that leaves through the opening. A NaN pair separates the strokes,
// as StrokePolyline expects.
func externalMarkPoints(r ui.Rect) [][2]float32 {
	mark := min(r.H, r.W)
	if mark <= 0 {
		return nil
	}
	scale := mark / externalMarkViewSpan
	// The path's outer ink begins at 3 - 1 (half the 2.0 stroke) = 2.
	ox := r.X - 2*scale
	oy := r.Y - 2*scale
	at := func(x, y float32) [2]float32 {
		return [2]float32{ox + x*scale, oy + y*scale}
	}
	nan := [2]float32{float32(math.NaN()), float32(math.NaN())}
	points := make([][2]float32, 0, 24)
	points = append(points, at(18, 13), at(18, 19))
	arc := func(cx, cy, from float64) {
		const segments = 4
		for i := 1; i <= segments; i++ {
			angle := from + math.Pi/2*float64(i)/segments
			points = append(points, at(float32(cx+2*math.Cos(angle)), float32(cy+2*math.Sin(angle))))
		}
	}
	arc(16, 19, 0) // bottom-right
	points = append(points, at(5, 21))
	arc(5, 19, math.Pi/2) // bottom-left
	points = append(points, at(3, 8))
	arc(5, 8, math.Pi) // top-left
	points = append(points, at(11, 6), nan)
	points = append(points, at(15, 3), at(21, 3), at(21, 9), nan)
	points = append(points, at(10, 8), at(21, 3))
	return points
}

// paintExternalLinkMark draws the mark in the link's ink at 85%: quiet enough
// to stay beside the label, solid enough that the 2.0 stroke survives the
// scaling. It lifts with the label on hover.
func (e *Editor) paintExternalLinkMark(o *object, r ui.Rect) {
	if o == nil {
		return
	}
	mark := min(r.H, r.W)
	if mark <= 0 {
		return
	}
	gap := r.W - mark
	if gap < 0 {
		// The block ends here, so the object box is the gap alone and the mark
		// hangs past it into the margin.
		gap, mark = r.W, r.H
	}
	box := ui.Rect{X: r.X + gap, Y: r.Y, W: mark, H: mark}
	ink := e.linkInkAt(o.linkRange).Alpha(externalMarkInkAlpha)
	width := ExternalMarkStroke(e.lk.size)
	e.addRenderOverlay(render.Overlay{
		Kind: render.PolylineOverlay, Points: externalMarkPoints(box), Width: width, Color: ink,
	}, true)
}
