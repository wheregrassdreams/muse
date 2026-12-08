package editor

import (
	"github.com/egoist/mygo/ui"

	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
	render "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/render"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/dragghost"
)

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
// after this point. The band rides the same raster factory as a block's ghost,
// so the bitmap never inherits the table slot's clip.
func (e *Editor) tableGhostSnapshot(p *ui.Painter, ox, oy float32) {
	drag := e.tableHandleDrag
	if drag == nil || drag.ghost != nil {
		return
	}
	band, ok := e.tableBandArea(drag)
	if !ok || band.W <= 0 || band.H <= 0 {
		return
	}
	// The frame is in the painter's coordinates; the band is in the
	// document's, so the page's origin moves with it.
	area := band
	area.X, area.Y = ox+band.X, oy+band.Y
	s := &e.renderScratch
	frame := render.Frame{
		Revision: e.Session.Revision(),
		Style:    e.renderStyle(),
		Behind:   s.behind,
		Blocks:   s.blocks,
		InFront:  s.inFront,
	}
	drag.ghost = &dragghost.Carried{
		Box:    band,
		Raster: dragghost.Snap(p, frame, s.resources.ports(), area, band.W, band.H),
	}
}
