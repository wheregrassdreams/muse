package editor

import (
	"github.com/egoist/mygo/ui"
	render "github.com/wheregrassdreams/tarn/internal/editor/render"
)

// The tab preview shows the page, not a second miniature of it. The editor
// already builds a detached render.Frame of its visible blocks for the live
// page (and for drag ghosts); a preview paints that same frame once into a
// ui.Canvas, through a scale, and shows the canvas as a bitmap. Nothing about a
// block is re-composed: tables, pictures, code, callouts, math and diagrams
// keep the page's own layout.
//
// PreviewWidth is the page column the preview will draw, in DIPs. It is the
// live pane's column, or the standard column of a tab whose pane was never
// built.
func (e *Editor) PreviewWidth() float32 {
	if e == nil {
		return 0
	}
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	if e.colW > 0 {
		return e.colW
	}
	if e.opts.MaxWidth > 0 {
		return e.opts.MaxWidth
	}
	return 720
}

// DrawPreview paints the page's visible frame at scroll into canvas, scaled to
// the canvas's pixels, and returns whether it drew. width is the page column to
// lay out at; zero keeps the editor's own live column. The canvas's pixel size
// is the card's size at the display's scale, so the frame's text rasterizes at
// the size it shows (ui/rasterscale.go).
//
// The editor's own layout is put back afterwards when the preview had to change
// its width or viewport: the live page then lays itself out again in its own
// pass. Everything here runs on the UI thread, inside paint, only on a preview
// cache miss.
func (e *Editor) DrawPreview(p *ui.Painter, theme *ui.Theme, scroll float32, width float32, canvas *ui.Canvas) bool {
	if e == nil || p == nil || canvas == nil {
		return false
	}
	cw, ch := canvas.Size()
	if cw <= 0 || ch <= 0 {
		return false
	}
	e.paintMu.Lock()
	defer e.paintMu.Unlock()

	if theme != nil {
		e.setLook(theme)
	}

	savedW, savedX, savedH, savedScroll := e.colW, e.colX, e.viewH, e.scroll.Y()
	changed := false
	if e.scroll.Y() != scroll {
		// A virtual layout shapes the band around the editor's own scroll;
		// the preview's band is the tab's scroll, which a detached page has
		// not been scrolled to yet.
		e.scroll.ScrollTo(e.scroll.X(), scroll)
		changed = true
	}
	if width > 0 && (e.colW != width || e.colX != 0) {
		e.colW, e.colX = width, 0
		changed = true
	}
	if e.colW <= 0 {
		e.colW = 720
		changed = true
	}
	pageW := e.colW
	scale := float32(cw) / pageW
	if scale <= 0 {
		return false
	}
	pageH := float32(ch) / scale
	if e.viewH < pageH {
		// The layout band has to cover what the snapshot shows, or leaves
		// below the pane's own viewport would still be estimated.
		e.viewH = pageH
		changed = true
	}
	if changed {
		e.leavesLaid = false
	}
	e.layoutIfNeeded()

	// The column is drawn from its own left edge: r.X is the negated column
	// offset, so the frame's block coordinates start at 0. r.Y is the negated
	// scroll, so document y becomes the snapshot's y.
	r := ui.Rect{X: -e.colX, Y: -scroll, W: pageW, H: pageH}
	viewport := ui.Rect{W: pageW, H: pageH}
	frame, resources := e.buildPageFrame(p, r, scroll, scroll+pageH, viewport, true)
	canvas.Draw(p, func(cp *ui.Painter) {
		cp.Transform(ui.Scaling(scale, scale).Around(0, 0), func() {
			render.Paint(cp, frame, resources)
		})
	})

	if changed {
		e.colW, e.colX, e.viewH = savedW, savedX, savedH
		e.scroll.ScrollTo(e.scroll.X(), savedScroll)
		e.leavesLaid = false
		e.laidKey = laid{}
	}
	return true
}
