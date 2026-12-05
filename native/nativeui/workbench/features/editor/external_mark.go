package editor

import (
	"math"

	"github.com/egoist/mygo/ui"
	"muse/nativeui/workbench/features/editor/render"
)

// The external mark is Solar's square-top-down, line set: a box with an arrow
// leaving its top-right corner. The set draws it in a 24-unit box with a 1.5
// stroke; the path's own ink reaches from 2 to 22, plus half the stroke, so
// 21.5 units. At the page's 15 DIP that is a little under 9 DIP tall.
//
// The type sets the proportions, not a glyph: 0.58 em tall, 0.15 em after the
// label, centred on the x-height rather than the caps, so the mark sits with
// the lowercase body instead of riding above it.
const (
	externalMarkEm       = 0.58
	externalMarkGapEm    = 0.15
	externalMarkXHeight  = 0.53
	externalMarkViewSpan = 21.5
	externalMarkStroke   = 1.5
)

// ExternalMarkBox returns the room the mark takes after a link label: the gap
// plus the mark, its height, and how far its box reaches below the baseline so
// that the mark is centred on the x-height.
func ExternalMarkBox(size float32) (width, height, descent float32) {
	mark := size * externalMarkEm
	return size*externalMarkGapEm + mark, mark, (externalMarkEm - externalMarkXHeight) / 2 * size
}

// ExternalMarkStroke is the Solar 1.5-unit stroke at this type size.
func ExternalMarkStroke(size float32) float32 {
	return size * externalMarkEm / externalMarkViewSpan * externalMarkStroke
}

// externalMarkPoints maps Solar's square-top-down paths into r, which already
// includes the gap before the mark. The box is the circle's bottom-left arc
// from the right side round to the top, then the short tangent to the opening;
// the arrow is its diagonal and its corner. A NaN pair separates strokes, as
// StrokePolyline expects.
func externalMarkPoints(r ui.Rect) [][2]float32 {
	mark := min(r.H, r.W)
	if mark <= 0 {
		return nil
	}
	gap := max(r.W-mark, 0)
	scale := mark / externalMarkViewSpan
	// The path's outer ink begins 1.25 units in from the 24-unit viewBox
	// origin: the first point is at 2, less the 0.75 half stroke.
	ox := r.X + gap - 1.25*scale
	oy := r.Y - 1.25*scale
	at := func(x, y float32) [2]float32 {
		return [2]float32{ox + x*scale, oy + y*scale}
	}

	// The box: a circle of radius 10 around (12,12), from east (22,12)
	// clockwise through south and west to north (12,2), then the short
	// horizontal run to (13.5,2) where the arrow leaves.
	const segments = 24
	points := make([][2]float32, 0, segments+5)
	for i := 0; i <= segments; i++ {
		angle := 1.5 * math.Pi * float64(i) / segments
		points = append(points, at(
			12+10*float32(math.Cos(angle)),
			12+10*float32(math.Sin(angle)),
		))
	}
	points = append(points, at(13.5, 2), [2]float32{float32(math.NaN()), float32(math.NaN())})

	// The arrow: a diagonal to the tip and the two sides of its corner.
	points = append(points, at(13, 11), at(22, 2),
		[2]float32{float32(math.NaN()), float32(math.NaN())},
		at(22, 7.34375), at(22, 2), at(16.6562, 2))
	return points
}

// paintExternalLinkMark draws the mark in the link's ink at 60%: a whisper of
// "leaves the app", lifted with the label on hover.
func (e *Editor) paintExternalLinkMark(o *object, r ui.Rect) {
	if o == nil {
		return
	}
	ink := e.linkInkAt(o.linkRange).Alpha(externalMarkInkAlpha)
	width := ExternalMarkStroke(e.lk.size)
	e.addRenderOverlay(render.Overlay{
		Kind: render.PolylineOverlay, Points: externalMarkPoints(r), Width: width, Color: ink,
	}, true)
}
