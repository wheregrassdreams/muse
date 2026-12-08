package editor

import (
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/render"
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
	externalMarkEm      = 0.75
	externalMarkGapEm   = 0.18
	externalMarkXHeight = 0.53
	// externalMarkInkSpan is the part of the viewBox the stroke covers: 3..21
	// plus half the 2.0 stroke on each side. A mark that draws `mark` DIP of
	// ink is therefore a 24/20 icon.
	externalMarkInkSpan = 20.0
	externalMarkViewBox = 24.0
	externalMarkStroke  = 2.0
)

// externalMarkPath is Lucide's external-link geometry as one path, the three
// subpaths the set draws separately in its SVG: the arrow's corner, the
// diagonal that leaves the box, and the box itself, open at its top-right.
//
// The diagonal's `m-11 5` is a relative moveto from the arrow's corner (21,9),
// which puts its tail at (10,14). Tracing the path by hand once put it at
// (10,8), and the short shaft read as a tick on the box's top edge instead of
// an arrow rising out of it; keeping the path data, parsed, keeps the moveto
// honest.
const externalMarkPath = "M15 3h6v6m-11 5L21 3m-3 10v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"

// externalMarkSVG is that path as the set's own asset: a 24-unit viewBox,
// 2.0 stroke, round caps and joins, no fill.
const externalMarkSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="` + externalMarkPath + `"/></svg>`

var (
	externalMarkOnce sync.Once
	externalMarkIcon *ui.SVG
)

// externalMarkGlyph parses the mark's SVG once. The painter shows it as a
// mask in the link ink, as the rest of the app shows its icons, so every
// subpath, the relative moveto and the arcs reach the screen as the set drew
// them rather than as a trace of them.
func externalMarkGlyph() *ui.SVG {
	externalMarkOnce.Do(func() {
		externalMarkIcon = ui.MustParseSVG([]byte(externalMarkSVG))
	})
	return externalMarkIcon
}

// ExternalMarkBox returns the room the mark takes after a link label: the gap
// plus the mark, its height, and how far its box reaches below the baseline so
// that the mark is centred on the x-height.
func ExternalMarkBox(size float32) (width, height, descent float32) {
	mark := size * externalMarkEm
	return ExternalMarkGap(size) + mark, mark, (externalMarkEm - externalMarkXHeight) / 2 * size
}

// ExternalMarkGap is the space between the label's last glyph and the mark.
func ExternalMarkGap(size float32) float32 { return size * externalMarkGapEm }

// externalMarkGlyphRect is the room the 24-unit icon needs when its ink fills
// the mark's own box: the ink spans 2..22 of the viewBox, so the icon is 24/20
// of the ink box and begins two units before it.
func externalMarkGlyphRect(box ui.Rect) ui.Rect {
	unit := box.W / externalMarkInkSpan
	side := externalMarkViewBox * unit
	return ui.Rect{X: box.X - 2*unit, Y: box.Y - 2*unit, W: side, H: side}
}

// externalMarkBox is the mark's own box inside the inline object's room.
//
// The object's width is the gap before the mark and then the mark, except at
// the end of a block, where only the gap takes width and the mark hangs past
// the last word into the margin; taking the lesser side of the object would
// draw a gap-width dot exactly where a block ends, which is where most links
// that leave the app sit.
//
// Its reach is the mark plus its descent: the layout holds ObjectHeight above
// the baseline and ObjectDescent below, so the mark's box starts descent below
// the object's top and is the mark tall. Drawing the whole reach would make
// the mark 15% too large at 15 DIP and lift it off the x-height's centre.
func externalMarkBox(r ui.Rect, descent float32) (ui.Rect, bool) {
	mark := r.H - descent
	if mark <= 0 || r.W <= 0 {
		return ui.Rect{}, false
	}
	gap := r.W - mark
	if gap < 0 {
		gap = r.W
	}
	return ui.Rect{X: r.X + gap, Y: r.Y + descent, W: mark, H: mark}, true
}

// paintExternalLinkMark draws the mark in the link's ink at 85%: quiet enough
// to stay beside the label, solid enough that the 2.0 stroke survives the
// scaling. It lifts with the label on hover.
func (e *Editor) paintExternalLinkMark(o *object, r ui.Rect) {
	if o == nil {
		return
	}
	box, ok := externalMarkBox(r, o.descent)
	if !ok {
		return
	}
	ink := e.linkInkAt(o.linkRange).Alpha(externalMarkInkAlpha)
	e.addRenderOverlay(render.Overlay{
		Kind:   render.IconOverlay,
		Icon:   externalMarkGlyph(),
		Bounds: externalMarkGlyphRect(box),
		Color:  ink,
	}, true)
}
