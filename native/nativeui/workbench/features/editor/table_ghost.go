package editor

import (
	"math"

	"github.com/egoist/mygo/ui"

	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
	"muse/nativeui/workbench/features/editor/render"
)

// tableGhost is the rows or columns a handle drag carries: the band's own
// pixels, taken once, so what follows the pointer is the band and not a second
// drawing of it. It is the block drag's ghost at a table's scale.
type tableGhost struct {
	canvas *ui.Canvas
	w, h   float32
}

// tableBandArea is the rows or columns a drag carries, in document
// coordinates: the band's own box, from the table's first column to its last
// visible one.
func (e *Editor) tableBandArea(drag *tableHandleDrag) (ui.Rect, bool) {
	leaf := e.tableByLineStart(drag.lineStart)
	if leaf == nil || leaf.geom == nil || drag.first < 0 || drag.last < drag.first {
		return ui.Rect{}, false
	}
	switch drag.axis {
	case tablemodel.Rows:
		if drag.last+1 >= len(leaf.geom.rowY) {
			return ui.Rect{}, false
		}
		y0 := leaf.y + leaf.geom.rowY[drag.first]
		y1 := leaf.y + leaf.geom.rowY[drag.last+1]
		return ui.Rect{X: leaf.x, Y: y0, W: tableViewportWidth(leaf), H: y1 - y0}, true
	case tablemodel.Columns:
		if drag.last+1 >= len(leaf.geom.colX) {
			return ui.Rect{}, false
		}
		x0 := leaf.x + leaf.geom.colX[drag.first] - leaf.horizontal.Offset
		x1 := leaf.x + leaf.geom.colX[drag.last+1] - leaf.horizontal.Offset
		return ui.Rect{X: x0, Y: leaf.y, W: x1 - x0, H: leaf.h}, true
	}
	return ui.Rect{}, false
}

// tableGhostSnapshot takes the carried band into a bitmap, once for the drag:
// the frame this paint pass built holds exactly what the band paints, so the
// ghost is a copy of it rather than a second drawing of its source. The drag's
// own chrome and the landing bar are not in it, because the pass adds them
// after this point.
func (e *Editor) tableGhostSnapshot(p *ui.Painter, ox, oy float32) {
	drag := e.tableHandleDrag
	if drag == nil || drag.ghost != nil {
		return
	}
	area, ok := e.tableBandArea(drag)
	if !ok || area.W <= 0 || area.H <= 0 {
		return
	}
	area.X, area.Y = ox+area.X, oy+area.Y
	s := &e.renderScratch
	frame := render.Frame{
		Revision: e.Session.Revision(),
		Viewport: ui.Rect{W: area.W, H: area.H},
		Style:    e.renderStyle(),
		Behind:   blockGhostOverlays(s.behind, area),
		Blocks:   blockGhostBlocks(s.blocks, area),
		InFront:  blockGhostOverlays(s.inFront, area),
	}
	cv := ui.NewCanvas(int(math.Ceil(float64(area.W))), int(math.Ceil(float64(area.H))))
	cv.Draw(p, func(cp *ui.Painter) {
		render.Paint(cp, frame, s.resources.ports())
	})
	drag.ghost = &tableGhost{canvas: cv, w: area.W, h: area.H}
}
