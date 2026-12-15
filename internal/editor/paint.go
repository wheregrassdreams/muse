package editor

import (
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	syntax "github.com/wheregrassdreams/tarn/editor/core/markdown/syntax"
	helix "github.com/wheregrassdreams/tarn/editor/core/text/helix"
	media "github.com/wheregrassdreams/tarn/internal/editor/blocks/media"
	paragraphui "github.com/wheregrassdreams/tarn/internal/editor/blocks/paragraph"
	"github.com/wheregrassdreams/tarn/internal/editor/feedback"
	"github.com/wheregrassdreams/tarn/internal/editor/provider"
	render "github.com/wheregrassdreams/tarn/internal/editor/render"
	"github.com/wheregrassdreams/tarn/internal/editor/textlayout"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

// paintMutex keeps callbacks from observing or re-entering an editor while a
// paint/mutation lock is held. A callback requested during a critical section
// is delivered synchronously by Unlock, after releasing the underlying lock.
type paintMutex struct {
	sync.Mutex
	owner *Editor
}

func (m *paintMutex) Unlock() {
	var callback func()
	if m.owner != nil && m.owner.changePending.Swap(false) {
		callback = m.owner.opts.OnChange
	}
	m.Mutex.Unlock()
	if callback != nil {
		callback()
	}
}

func missingImageMessage(src string) string {
	return missingImageMessageFor(provider.Text{}, src)
}

func missingImageMessageFor(tx provider.Text, src string) string {
	src = strings.TrimSpace(src)
	if src == "" || strings.HasPrefix(strings.ToLower(src), "data:") {
		return tx.DocumentMissingImage()
	}
	return tx.DocumentMissingImageNamed(strings.ReplaceAll(src, "\\", "/"))
}

// paint draws the document: the leaves in view, the selection, what a
// search found, and the caret.
func (e *Editor) paint(p *ui.Painter, r ui.Rect) {
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	vis := p.Visible()
	e.beginPaintPass(r, vis)
	defer func() { e.inPaint = false }()
	e.preparePaint(p, r, vis)
	top, bottom := vis.Y-r.Y-40, vis.Y-r.Y+vis.H+40
	frame, resources := e.buildFrame(p, r, top, bottom, r, false)
	render.Paint(p, frame, resources)
	if e.scrollbarShown && e.viewH > 0 {
		// The bar is page chrome: it stays on the viewport while the content
		// scrolls under it. Its box is the viewport View recorded when the
		// page was laid out, not the draw-time handle or r: a paint pass that
		// only repaints a scrolled child hands the draw translated bounds,
		// and the viewport's own origin moves with them. e.viewport is the
		// same origin in either pass.
		box := ui.Rect{X: e.viewport.X, Y: e.viewport.Y, W: e.viewport.W, H: e.viewport.H}
		if box.W <= 0 || box.H <= 0 {
			box = ui.Rect{X: r.X, Y: r.Y + e.scroll.Y(), W: r.W, H: e.viewH}
		}
		// The offset is the live scroll of the pixels being painted. ScrollState
		// is written after present, so e.scroll.Y() is one frame behind on a
		// frame that only repaints; the handle and the content moved together,
		// and their difference is the offset that pass drew at.
		offset := e.scroll.Y()
		if view := e.scrollHandle.Bounds(); view.H > 0 && view.Y >= r.Y {
			offset = view.Y - r.Y
		}
		p.Scrollbar(e.visualScrollbarAt(box, offset), ui.ScrollbarState{Dragging: e.scrollbarThumb.dragging})
	}
}

// beginPaintPass records the viewport and the scroll offset of the draw pass
// that is starting. A retained View runs once, before the window has laid
// anything out: it read the scroll handle as empty, measured viewH as 0, and
// no later View pass corrects it. Draw runs after layout, so the handle is
// this frame's authority; the paint clip is the same box for a preview that
// draws without a window. The content's draw origin is the live scroll:
// ScrollState is written after present, so scroll.Y() is one frame behind the
// pixels of a pass that only scrolled a child.
func (e *Editor) beginPaintPass(r, vis ui.Rect) {
	e.inPaint = true
	if view := e.scrollHandle.Bounds(); view.H > 0 {
		e.viewH = view.H
		e.paintScrollY = max(view.Y-r.Y, 0)
		return
	}
	e.paintScrollY = e.scroll.Y()
	if vis.H > 0 {
		e.viewH = vis.H
	}
}

// contentScroll is how far the content is scrolled in the pass being laid
// out: the paint translation while a window draws, and ScrollState's own
// value everywhere else.
func (e *Editor) contentScroll() float32 {
	if e.inPaint {
		return e.paintScrollY
	}
	return e.scroll.Y()
}

// preparePaint resets the frame's scratch and makes the width and the layout
// exact before either the live page or a preview reads the leaves.
func (e *Editor) preparePaint(p *ui.Painter, r, vis ui.Rect) {
	e.elemRect = r
	e.syncFocusState()
	if e.railFlash.armed {
		// The wash starts on the first frame that shows it, not while the jump
		// is still on its way.
		e.railFlash.at, e.railFlash.armed = p.Now(), false
	}
	// The scroll handle can still report its provisional first-frame width
	// while MyGo has resolved the actual draw bounds. Recompute the centered
	// column and its layout before painting, so the first visible frame has the
	// same padding as subsequent frames without waiting for user interaction.
	provisional := e.measureOnly
	e.setElementWidth(r.W)
	// The real width is known now, so a layout the View pass only estimated
	// must be made exact before this frame draws.
	e.measureOnly = false
	if provisional {
		e.leavesLaid = false
	}
	// An app edit or the width correction above may have landed after View
	// built this element. Pair the current source/parser and geometry before
	// reading leaves retained by this draw.
	e.layoutIfNeeded()
	// View runs once in a retained window, so the asset step it used to run
	// per frame would see only the leaves of the first build: pictures that
	// enter the viewport later would never start their decode. Draw runs every
	// frame, after the layout that put those leaves in view.
	e.advanceVisibleImageAssets()
}

// buildFrame builds one detached frame of the page's visible blocks. It is
// the page's own render path: the live page paints the frame it returns, and a
// preview paints the same frame into a canvas. preview leaves out what is the
// editor's chrome rather than the page: caret, selection, search and vim marks,
// fold affordances, block grips and scrollbars.
func (e *Editor) buildFrame(p *ui.Painter, r ui.Rect, top, bottom float32, viewport ui.Rect, preview bool) (render.Frame, render.Resources) {
	scratch := &e.renderScratch
	scratch.reset()
	e.imageHits = e.imageHits[:0]
	e.elemRect = r
	e.previewFrame = preview
	defer func() { e.previewFrame = false }()
	t := p.Theme()
	visible := e.paintVisibleSpan(top, bottom)
	ox, oy := r.X, r.Y
	e.paintCallouts(p, ox, oy)

	// The containers' chrome: quotation bars from their first leaf to their
	// last.
	type bar struct{ x, y0, y1 float32 }
	bars := map[int]*bar{}
	var order []int
	for _, l := range visible {
		x := e.colX
		for _, c := range l.conts {
			if c.kind == cQuote && !isCalloutContainer(c) {
				b := bars[c.id]
				if b == nil {
					b = &bar{x: x, y0: l.y, y1: l.y + l.h}
					bars[c.id] = b
					order = append(order, c.id)
				}
				b.y1 = l.y + l.h
			}
			x += e.indentOf([]cont{c})
		}
	}
	for _, id := range order {
		b := bars[id]
		if b.y1 < top || b.y0 > bottom {
			continue
		}
		scratch.addOverlay(render.Overlay{
			Kind: render.FillOverlay, Bounds: ui.Rect{X: ox + b.x + 1, Y: oy + b.y0 - 2, W: 2, H: b.y1 - b.y0 + 4},
			Color: e.lk.quoteBar, Radius: 1,
		}, false)
	}

	for _, l := range visible {
		e.paintMarkers(p, l, ox, oy)
		drawBlock := func() {
			switch l.kind {
			case kTable:
				e.paintTable(p, l, ox, oy, t)
				for _, row := range l.tab.rows {
					for _, cell := range row {
						e.paintUnit(p, cell, ox, oy)
					}
				}
			default:
				e.paintUnit(p, l, ox, oy)
				if !preview && l.kind == kHeading {
					e.paintFoldChevron(p, l, ox, oy)
				}
			}
		}
		if blockContentWidth(l) > blockViewport(l).W {
			// Overflow belongs to the content, never to the slot: the block's
			// container paints its surface and edge first, and only what
			// scrolls is clipped, inside a box inset by the container's border
			// and rounded by the rest of its radius.
			e.paintBlockContainer(l, ox, oy)
			e.containerPainted = l
			// The container is the block's box, or the slot its content
			// scrolls inside: a picture's Markdown and a table's raw source
			// do not overflow their viewport, they overflow their slot.
			box := e.blockContainerBox(l)
			box.X, box.Y = box.X+ox, box.Y+oy
			scratch.clip, scratch.clipRadius = e.blockContainerClip(l, box)
			drawBlock()
			scratch.clip, scratch.clipRadius = ui.Rect{}, 0
			e.containerPainted = nil
		} else {
			drawBlock()
		}
		if !preview {
			e.paintBlockHorizontalBar(p, l, ox, oy)
		}
	}
	if preview {
		snapshot := scratch.snapshot(e, viewport, e.renderStyle())
		return e.renderer.Build(snapshot, scratch.resources.ports()), scratch.resources.ports()
	}
	// What the block a drag carries paints is what its ghost shows: it is
	// taken here, before the caret and the image chrome, so neither rides with
	// the block. It is taken once per drag, and only while one is in flight.
	if e.blockDrag.dragging {
		e.blockGhostSnapshot(p, ox, oy)
	}
	// A carried table band is copied the same way: from this pass's frame,
	// before the overlay chrome is painted over it.
	if e.tableHandleDrag != nil {
		e.tableGhostSnapshot(p, ox, oy)
	}
	if hit, ok := e.imageChromeHit(); ok {
		e.paintImageGrip(hit)
	}
	if e.Source() == "" && e.opts.Placeholder != "" && e.compositionText() == "" {
		// The placeholder of an empty note stands on the first line of the
		// document, where the note begins — not wherever the caret's line
		// is: it marks the empty note, and it does not move.
		x, w := e.colX, e.colW
		if len(e.leaves) > 0 {
			x, w = e.leaves[0].x, e.leaves[0].w
		}
		sp := ui.Span{Text: e.opts.Placeholder, Style: mygostyle.Of(mygostyle.TextColor(e.lk.muted.Alpha(0.6)), mygostyle.FontSize(e.lk.size))}
		e.addRenderOverlay(render.Overlay{Kind: render.TextOverlay, Bounds: ui.Rect{X: ox + x, Y: oy + e.padTop + e.lk.size*e.lk.lh/2 - e.lk.size*.7}, MaxW: w, Text: sp}, true)
	}
	if !e.smoothCursorOverlayEnabled() {
		e.paintCaretLayer(p, ox, oy)
	}
	snapshot := scratch.snapshot(e, viewport, e.renderStyle())
	return e.renderer.Build(snapshot, scratch.resources.ports()), scratch.resources.ports()
}

// paintVisibleSpan finds the laid out leaves that intersect the painter's
// viewport plus its small paint margin. layoutDoc keeps this slice ordered by
// y and excludes folded leaves, whose source-order sentinel y is not sorted.
func (e *Editor) paintVisibleSpan(top, bottom float32) []*leaf {
	leaves := e.visibleLeaves
	yAt := func(i int) float32 {
		if e.virtualIndex.Ready(len(leaves)) {
			return e.virtualY(i)
		}
		return leaves[i].y
	}
	start, end := render.VisibleRange(len(leaves), func(i int) render.VerticalBounds {
		return render.VerticalBounds{Y: yAt(i), H: leaves[i].h}
	}, top, bottom)
	if start >= end {
		return nil
	}
	if e.virtualIndex.Ready(len(leaves)) {
		for i := start; i < end; i++ {
			leaves[i].y = yAt(i)
		}
	}
	return leaves[start:end]
}

func (e *Editor) smoothCursorOverlayEnabled() bool {
	state := e.VimViewState()
	return e.opts.SmoothCursor && (state.Keymap == "vim" || state.Keymap == "helix") && state.Mode == helix.ModeNormal
}

// paintCaretLayer is a separate retained scene element when smooth cursor is
// enabled, so Painter.After redraws only this small overlay instead of every
// document leaf.
func (e *Editor) paintCaretLayer(p *ui.Painter, ox, oy float32) {
	if l := e.horizontalOwner(e.selectionFocus()); l != nil && blockContentWidth(l) > blockViewport(l).W {
		clip := blockViewport(l)
		clip.X, clip.Y, clip.W = clip.X+ox-2, clip.Y+oy, clip.W+4
		e.paintCaret(p, ox, oy, clip)
	} else {
		e.paintCaret(p, ox, oy, ui.Rect{})
	}
}

// liveDocumentOrigin returns the document's live window origin, the scroll
// offset that origin shows, and the viewport box of this paint pass. The
// document surface draws at the scroll container's live translation; when a
// retained smooth-caret overlay paints on its own (a blink or a focus move),
// ScrollState may still hold the offset of the previous presented frame, so
// the element geometry is the authority instead.
func (e *Editor) liveDocumentOrigin(fallback ui.Rect) (origin ui.Rect, scroll float32) {
	scroll = e.scroll.Y()
	if e.handle.Valid() {
		if doc := e.handle.Bounds(); doc.H > 0 {
			origin = doc
			if view := e.scrollHandle.Bounds(); view.H > 0 {
				scroll = max(view.Y-doc.Y, 0)
			}
			return origin, scroll
		}
	}
	if view := e.scrollHandle.Bounds(); view.H > 0 {
		origin = ui.Rect{X: view.X, Y: view.Y - scroll, W: view.W, H: view.H}
		return origin, scroll
	}
	return ui.Rect{X: fallback.X, Y: fallback.Y - scroll, W: fallback.W, H: fallback.H}, scroll
}

// paintCaretOverlayLayer paints the smooth cursor in its stable viewport
// overlay. The overlay is outside the scroll container, so it paints at the
// live document origin and clips to the page viewport. The caret's overlays
// are produced into the shared scratch and flushed directly here: the
// document frame already painted before this overlay ran, and the default
// document caret path keeps rendering through its own frame.
func (e *Editor) paintCaretOverlayLayer(p *ui.Painter, bounds ui.Rect) {
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	e.syncFocusState()
	if !e.smoothCursorOverlayEnabled() {
		// The document path paints the caret for this mode.
		return
	}
	origin, scroll := e.liveDocumentOrigin(bounds)
	view := e.scrollHandle.Bounds()
	if view.H > 0 {
		e.viewH = view.H
	}
	e.elemRect = origin
	previousInPaint, previousScroll := e.inPaint, e.paintScrollY
	e.inPaint = true
	e.paintScrollY = scroll
	defer func() { e.inPaint, e.paintScrollY = previousInPaint, previousScroll }()
	e.layoutIfNeeded()
	start := len(e.renderScratch.inFront)
	e.paintCaretLayer(p, origin.X, origin.Y)
	produced := e.renderScratch.inFront[start:]
	if len(produced) > 0 {
		clip := bounds
		if view.W > 0 && view.H > 0 {
			clip = view
		}
		p.Clip(clip, 0, func() {
			for _, overlay := range produced {
				render.PaintOverlay(p, overlay)
			}
		})
	}
	// The overlay's entries were painted directly; drop them from the scratch
	// so a later overlay-only frame cannot repaint a stale caret.
	e.renderScratch.inFront = e.renderScratch.inFront[:start]
}

// The container's own paint: a block's panel and a table's edge.
const (
	blockPanelRadius float32 = render.PanelRadius
	tableRadius      float32 = render.TableRadius
	tableBorder      float32 = render.TableBorder
)

// blockContainerBox is the box a block's container paints and the box its
// content scrolls inside. A code, math or HTML block's container is the
// block's own box. A slot is not: a picture's open Markdown scrolls inside a
// slot as tall as the picture, and a table's raw source inside a box padded
// around its lines. Those two own the slot's box instead of the block's.
func (e *Editor) blockContainerBox(l *leaf) ui.Rect {
	if slot, ok := e.slotContainerBox(l); ok {
		return slot
	}
	return blockViewport(l)
}

// blockContainerClip is the box the content is clipped to inside the
// container, and the radius of that clip: the container's box inset by its
// border and rounded by the rest of its radius.
func (e *Editor) blockContainerClip(l *leaf, box ui.Rect) (ui.Rect, float32) {
	if _, ok := e.slotContainerBox(l); ok {
		// The content clips inside the slot's outline, so a scrolled slot
		// keeps its edge and its corners on the cut side.
		return render.ContentClip(box, imageSlotRadius, imageSlotSelectionWidth)
	}
	if l != nil && l.kind == kTable {
		return render.ContentClip(box, tableRadius, tableBorder)
	}
	return render.ContentClip(box, blockPanelRadius, 0)
}

// slotContainerBox is the slot a block paints its chrome on and scrolls its
// content inside, when it has one.
func (e *Editor) slotContainerBox(l *leaf) (ui.Rect, bool) {
	if l == nil || l.view == nil {
		return ui.Rect{}, false
	}
	if l.view.pictureEntered {
		return e.pictureEnteredSlot(l)
	}
	if e.tableSourceOpen(l) {
		return e.tableSourceSlot(l, l.view), true
	}
	return ui.Rect{}, false
}

// paintBlockContainer paints what the block owns rather than what it holds:
// its surface and edge, at the block's box or slot, before the scroller's
// clip. The content then scrolls inside it, so the container keeps its
// background, border and radius at every offset.
func (e *Editor) paintBlockContainer(l *leaf, ox, oy float32) {
	if l == nil || l.kind == kTable {
		return
	}
	if slot, ok := e.slotContainerBox(l); ok {
		// The slot is the picture's or the raw table's container: its
		// surface, selection tint and edge stay put while its content
		// scrolls across it.
		e.paintSlot(ui.Rect{X: ox + slot.X, Y: oy + slot.Y, W: slot.W, H: slot.H}, e.blockSelected(l))
		return
	}
	if l.view == nil || !l.view.panel {
		return
	}
	e.addRenderOverlay(render.Overlay{
		Kind:   render.FillOverlay,
		Bounds: ui.Rect{X: ox + l.x, Y: oy + l.y, W: l.w, H: l.h},
		Color:  e.lk.panel, Radius: blockPanelRadius,
	}, false)
}

// paintUnit draws a leaf or a cell: its panel, what is found and selected
// in it, its text and its objects.
func (e *Editor) paintUnit(p *ui.Painter, u *leaf, ox, oy float32) {
	a, z := e.textSelectionForUnit(u)
	yankOpacity, yankActive := e.vimYankFlashOpacity(p.Now())
	if e.previewFrame {
		// A preview is the page, not this editing session: no selection,
		// search/vim marks or yank washes.
		a, z, yankOpacity, yankActive = 0, 0, 0, false
	}
	v := u.view
	if v == nil {
		if !e.previewFrame {
			e.paintBlockRowBackground(p, u, nil, ox, oy)
		}
		if yankActive && e.yankFlashTouches(u) {
			box := ui.Rect{X: ox + u.x, Y: oy + u.y, W: u.w, H: u.h}
			e.addRenderOverlay(render.Overlay{Kind: render.FillOverlay, Bounds: box, Color: e.lk.accent.Alpha(.32 * yankOpacity), Radius: 3}, false)
		}
		// A blank line has no text and no view: nothing to draw — but a
		// selection across it covers the line, and shows as covering it.
		if e.selectionCoversBlankLine(u, a, z) {
			e.addRenderOverlay(render.Overlay{Kind: render.FillOverlay, Bounds: ui.Rect{X: ox + u.x, Y: oy + u.y, W: u.w, H: u.h}, Color: e.lk.selection, Radius: 2}, false)
		}
		return
	}
	x, y := ox+u.x, oy+u.y
	contentX := x - blockScrollOffset(u)
	box := ui.Rect{X: x, Y: y, W: u.w, H: u.h}
	if v.panel && u != e.containerPainted {
		e.addRenderOverlay(render.Overlay{Kind: render.FillOverlay, Bounds: box, Color: e.lk.panel, Radius: blockPanelRadius}, false)
	}
	if !e.previewFrame {
		e.paintBlockRowBackground(p, u, v, ox, oy)
	}
	if u != e.containerPainted {
		// A slot's chrome belongs to its container, which paints it outside
		// the scroller's clip; only a slot that does not overflow paints it
		// here, with the content it holds.
		if e.tableSourceOpen(u) {
			e.paintTableSourceSlot(u, v)
		}
		if v.pictureEntered {
			// The slot is behind the Markdown line it now holds, so it is
			// painted before the text rather than with the picture below it.
			e.paintPictureEnteredSlot(u)
		}
	}
	if v.layout != nil && len(v.disp.codeBoxes) > 0 {
		var ranges []Range
		if !e.previewFrame && e.block != nil {
			ranges = e.SelectionRanges()
		} else if a != z {
			ranges = []Range{{Start: a, End: z}}
		}
		e.paintInlineCodeBoxes(p, u, v, contentX+v.tx, y+v.ty, ranges)
	}
	if u.kind == kRule && v.layout == nil {
		e.addRenderOverlay(render.Overlay{Kind: render.FillOverlay, Bounds: ui.Rect{X: x, Y: y + u.h/2 - .75, W: u.w, H: 1.5}, Color: e.lk.border}, false)
	}
	if v.layout != nil {
		lx, ly := contentX+v.tx, y+v.ty
		if ink := e.railFlash.alpha(u.start, p.Now()); ink > 0 && !e.previewFrame {
			// The landing wash: the app's accent at twelve percent, on the
			// heading's own lines, under its text like a selection.
			e.fillRange(p, u, v, u.start, u.end, lx, ly, e.lk.accent.Alpha(ink))
		}
		highlights, current := e.highlights, e.current
		if e.previewFrame {
			highlights, current = nil, -1
		}
		if e.vimHighlightsActive {
			highlights, current = e.vimHighlights, e.vimCurrent
		}
		for i, h := range highlights {
			col := mygostyle.RGBA(250, 204, 21, 0.35)
			if i == current {
				pulse, _ := e.searchMatchPulse(p.Now())
				col = mygostyle.RGBA(250, 150, 20, 0.55+0.12*pulse)
				e.fillRangePulsed(p, u, v, h.Start, h.End, lx, ly, col, pulse)
				continue
			}
			e.fillRange(p, u, v, h.Start, h.End, lx, ly, col)
		}
		structural := !e.previewFrame && e.tableSelection != nil && u.table != nil && e.tableSelection.lineStart == u.table.lineStart
		if a != z && !structural && e.block == nil {
			sel := e.lk.selection
			if !e.focused {
				sel = sel.Alpha(0.6)
			}
			e.fillRange(p, u, v, a, z, lx, ly, sel)
		}
		if v.diagramModel == nil {
			e.paintLayout(p, u, v, lx, ly)
		}
		e.paintObjects(p, u, v, lx, ly)
	} else if a != z && a <= leafLo(e, u) && z >= u.end && !(e.tableSelection != nil && u.table != nil && e.tableSelection.lineStart == u.table.lineStart) {
		e.addRenderOverlay(render.Overlay{Kind: render.FillOverlay, Bounds: box, Color: e.lk.selection, Radius: 4}, false)
	}
	if v.block != nil {
		r := ui.Rect{X: contentX + v.bx, Y: y + v.by, W: v.block.w, H: v.block.h}
		e.paintObject(p, v.block, r)
		if v.block.imagePath != "" {
			e.imageHits = append(e.imageHits, imageHit{obj: v.block, box: ui.Rect{X: r.X - e.elemRect.X, Y: r.Y - e.elemRect.Y, W: r.W, H: r.H}, leaf: u})
		}
	}
	if v.diagramModel != nil {
		e.paintDiagram(p, u, v, ox, oy)
	}
	if yankActive {
		e.paintVimYankFlash(p, u, v, contentX+v.tx, y+v.ty, box, yankOpacity)
	}
	if state, ok := e.vimImageRowState(); ok && !e.previewFrame && state.LineStart == u.lineStart && a < z {
		lineStart, lineEnd := e.sourceLineRange(u.lineStart)
		if a <= lineEnd && z > lineStart {
			if image, _, ok := e.vimImageGeometry(u); ok {
				e.addRenderOverlay(render.Overlay{Kind: render.FillOverlay, Bounds: ui.Rect{X: ox + image.X, Y: oy + image.Y, W: image.W, H: image.H}, Color: e.lk.selection.Alpha(.28), Radius: 4}, false)
			}
		}
	}
	if e.focused && !e.previewFrame {
		if r, ok := e.vimImageRowMarkerRect(u); ok {
			// A walked picture's row is marked in the gutter, quiet and short,
			// so it never reads as a caret on the picture's edge. Like the
			// caret, the mark belongs to the focused editor.
			e.addRenderOverlay(render.Overlay{Kind: render.FillOverlay, Bounds: ui.Rect{X: ox + r.X, Y: oy + r.Y, W: r.W, H: r.H}, Color: e.lk.prov.SidebarIconQuiet(e.lk.dark), Radius: 1}, false)
		}
	}
}

// paintLayout adapts the cached, already-shaped visible layout into the
// renderer's detached frame. The frame is synchronous and short-lived; the
// renderer never retains its layout or any leaf/source reference.
func (e *Editor) paintLayout(p *ui.Painter, l *leaf, v *leafView, x, y float32) {
	if v == nil || v.layout == nil {
		return
	}
	w, h := v.layout.Size()
	block := render.Block{
		Kind: render.TextBlock, Bounds: ui.Rect{X: x, Y: y, W: max(w, l.w), H: max(h, l.h)},
		Layout: v.layout, TextX: x, TextY: y,
	}
	e.renderScratch.addBlock(block)
}

func (e *Editor) yankFlashTouches(u *leaf) bool {
	lo, hi := leafLo(e, u), u.end
	for _, r := range e.feedbackState.YankRanges() {
		if r.Start < hi && r.End > lo {
			return true
		}
	}
	return false
}

func (e *Editor) paintVimYankFlash(p *ui.Painter, u *leaf, v *leafView, lx, ly float32, box ui.Rect, opacity float32) {
	col := e.lk.accent.Alpha(0.32 * opacity)
	for _, r := range e.feedbackState.YankRanges() {
		if r.Start >= u.end || r.End <= leafLo(e, u) {
			continue
		}
		if v.layout != nil {
			e.fillRangeInFront(p, u, v, r.Start, r.End, lx, ly, col)
		} else {
			e.addRenderOverlay(render.Overlay{Kind: render.FillOverlay, Bounds: box, Color: col, Radius: 3}, true)
		}
	}
}

func (e *Editor) selectionCoversBlankLine(u *leaf, a, z int) bool {
	if u == nil || a == z {
		return false
	}
	start, end := e.sourceLineRange(u.start)
	if end < len(e.Source()) {
		end++ // The linewise range owns the line break ending this blank line.
	}
	return start < end && a <= start && z >= end
}

func (e *Editor) paintBlockRowBackground(p *ui.Painter, u *leaf, v *leafView, ox, oy float32) {
	overlays := e.blockRowOverlays(u, v, ox, oy)
	if len(overlays) != 0 {
		for _, overlay := range overlays {
			e.addRenderOverlay(overlay, false)
		}
	}
}

func (e *Editor) blockRowOverlays(u *leaf, v *leafView, ox, oy float32) []render.Overlay {
	b := e.block
	if b == nil || u == nil || u.table != nil || u.kind == kTable {
		return nil
	}
	col := e.lk.selection
	if !e.focused {
		col = col.Alpha(0.6)
	}
	overlays := make([]render.Overlay, 0, 2)
	fill := func(y, h float32) {
		if y+h/2+0.1 < b.top || y+h/2-0.1 > b.bottom {
			return
		}
		overlays = append(overlays, render.Overlay{
			Kind: render.FillOverlay, Bounds: ui.Rect{X: ox + b.left, Y: oy + y, W: max(b.right-b.left, 1), H: max(h, 1)},
			Color: col, Radius: 2,
		})
	}
	if v == nil || v.layout == nil {
		fill(u.y, u.h)
		return overlays
	}
	for _, line := range v.layout.Lines() {
		fill(u.y+v.ty+line.Rect.Y, line.Rect.H)
	}
	return overlays
}

func (e *Editor) paintFoldChevron(p *ui.Painter, h *leaf, ox, oy float32) {
	if h == nil || e.foldHover != h.lineStart {
		return
	}
	stroke := e.lk.muted.Alpha(0.82)
	paragraphui.PaintFoldChevron(p, e.foldFrame(), h.lineStart, e.pointerX, e.pointerY, ox, oy, stroke, max(1.2, e.lk.size*0.075))
}

// paintInlineCodeBoxes paints one background per inline code or math range.
// Source delimiters keep their own muted text style over this shared shape,
// instead of drawing separate rounded span backgrounds.
func (e *Editor) paintInlineCodeBoxes(p *ui.Painter, u *leaf, v *leafView, x, y float32, ranges []Range) {
	lines := v.layout.Lines()
	overlays := make([]render.Overlay, 0, len(v.disp.codeBoxes))
	for _, box := range v.disp.codeBoxes {
		for _, r := range v.layout.SelectionRects(box.range_) {
			padX := e.lk.size * 0.2
			baseline := r.Y + r.H/2
			bestDistance := float32(math.MaxFloat32)
			for _, line := range lines {
				lineCenter := line.Rect.Y + line.Rect.H/2
				distance := float32(math.Abs(float64(lineCenter - (r.Y + r.H/2))))
				if distance < bestDistance {
					bestDistance = distance
					baseline = line.Baseline
				}
			}
			h := box.size*1.32 + 2*box.padY
			pill := ui.Rect{
				X: x + r.X - padX,
				Y: y + baseline - box.size*0.98 - box.padY,
				W: r.W + 2*padX,
				H: h,
			}
			radius := max(3, e.lk.size/5)
			overlays = append(overlays, render.Overlay{Kind: render.FillOverlay, Bounds: pill, Color: e.lk.codeBg, Radius: radius})
			for _, selectionRange := range ranges {
				lo, hi := u.lineStart, u.end
				if selectionRange.Start >= hi || selectionRange.End <= lo {
					continue
				}
				da := v.disp.looseDisp(max(selectionRange.Start, lo) - lo)
				dz := v.disp.looseDisp(min(selectionRange.End, hi) - lo)
				selected := ui.TextInputRange{Start: max(da, box.range_.Start), End: min(dz, box.range_.End)}
				if selected.End > selected.Start {
					selection := e.lk.selection
					if !e.focused {
						selection = selection.Alpha(0.6)
					}
					for _, sr := range v.layout.SelectionRects(selected) {
						if math.Abs(float64(sr.Y+sr.H/2-(r.Y+r.H/2))) > float64(max(sr.H, r.H)/2) {
							continue
						}
						textLeft, textRight := x+sr.X, x+sr.X+sr.W
						if e.block != nil {
							overlays = append(overlays, render.Overlay{Kind: render.FillOverlay, Bounds: ui.Rect{X: textLeft, Y: pill.Y, W: sr.W, H: pill.H}, Color: selection, Radius: radius})
						}
						if selected.Start <= box.range_.Start && textLeft > pill.X {
							overlays = append(overlays, render.Overlay{Kind: render.FillOverlay, Bounds: ui.Rect{X: pill.X, Y: pill.Y, W: textLeft - pill.X, H: pill.H}, Color: selection, Radius: radius})
						}
						if selected.End >= box.range_.End && pill.X+pill.W > textRight {
							overlays = append(overlays, render.Overlay{Kind: render.FillOverlay, Bounds: ui.Rect{X: textRight, Y: pill.Y, W: pill.X + pill.W - textRight, H: pill.H}, Color: selection, Radius: radius})
						}
					}
				}
			}
		}
	}
	if len(overlays) > 0 {
		for _, overlay := range overlays {
			e.addRenderOverlay(overlay, false)
		}
	}
}

// diagramBox returns the box a diagram leaf draws in: the leaf's box
// without the code padding, at the origin ox, oy, and the diagram's
// natural width.
func (e *Editor) diagramBox(l *leaf, v *leafView, ox, oy float32) (ui.Rect, float32) {
	pad := e.lk.size * codePadY
	box := ui.Rect{X: ox + l.x, Y: oy + l.y + pad, W: l.w, H: max(l.h-2*pad, 1)}
	if v.diagramModel == nil {
		return box, 0
	}
	return box, v.diagramModel.Width()
}

// paintDiagram draws a diagram in its leaf, clipped to the column and
// scrolled sideways when it is wider than the column, with a scroll bar
// under it.
func (e *Editor) paintDiagram(p *ui.Painter, u *leaf, v *leafView, ox, oy float32) {
	box, contentW := e.diagramBox(u, v, ox, oy)
	off := float32(0)
	if contentW > box.W {
		off = min(max(v.diagX, 0), contentW-box.W)
	}
	block := render.Block{Kind: render.DiagramBlock, Bounds: ui.Rect{X: box.X - off, Y: box.Y, W: max(contentW, box.W), H: box.H}, Clip: box, Resource: e.renderScratch.resources.addDiagram(e.diagramVisual(v.diagramModel))}
	e.renderScratch.addBlock(block)
	v.diagBarShown = v.diagIndicator.Visible(p.Now(), off, 0)
	if v.diagBarShown {
		p.RepaintAfter(v.diagIndicator.Remaining(p.Now()))
	}
	if contentW > box.W && v.diagBarShown {
		track, thumb := diagramBarRects(box, contentW, off)
		hot := track.Contains(ui.Point{X: e.pointerX, Y: e.pointerY})
		e.paintDiagramBar(p, track, thumb, hot || e.diagDrag != nil && e.diagDrag.leaf == u)
	}
}

// diagramBarRects returns the track and the thumb of a diagram's scroll
// bar under box, for a diagram contentW wide scrolled by off.
func diagramBarRects(box ui.Rect, contentW, off float32) (track, thumb ui.Rect) {
	const barH = 5
	track = ui.Rect{X: box.X + 2, Y: box.Y + box.H + 2, W: max(box.W-4, 1), H: barH}
	frac := box.W / contentW
	tw := min(max(track.W*frac, 28), track.W)
	at := float32(0)
	if maxOff := contentW - box.W; maxOff > 0 {
		at = min(max(off/maxOff, 0), 1)
	}
	thumb = ui.Rect{X: track.X + (track.W-tw)*at, Y: track.Y, W: tw, H: track.H}
	return track, thumb
}

// paintDiagramBar draws a diagram's scroll bar: a faint track, and a thumb
// showing how much of the diagram shows.
func (e *Editor) paintDiagramBar(p *ui.Painter, track, thumb ui.Rect, hot bool) {
	col := p.Theme().Scrollbar
	if hot {
		col = e.lk.accent.Alpha(0.7)
	}
	e.addRenderOverlay(render.Overlay{Kind: render.FillOverlay, Bounds: track, Color: e.lk.border.Alpha(0.16), Radius: 2.5}, true)
	e.addRenderOverlay(render.Overlay{Kind: render.FillOverlay, Bounds: thumb, Color: col, Radius: 2.5}, true)
}

// fillRange fills the part of the source range [a, z) that shows in a
// unit.
func (e *Editor) fillRange(p *ui.Painter, u *leaf, v *leafView, a, z int, lx, ly float32, col mygostyle.Color) {
	e.fillRangePulsed(p, u, v, a, z, lx, ly, col, 0)
}

func (e *Editor) fillRangePulsed(p *ui.Painter, u *leaf, v *leafView, a, z int, lx, ly float32, col mygostyle.Color, pulse float32) {
	overlays := e.rangeOverlays(u, v, a, z, lx, ly, col, pulse)
	for _, overlay := range overlays {
		e.addRenderOverlay(overlay, false)
	}
}

func (e *Editor) fillRangeInFront(p *ui.Painter, u *leaf, v *leafView, a, z int, lx, ly float32, col mygostyle.Color) {
	overlays := e.rangeOverlays(u, v, a, z, lx, ly, col, 0)
	for _, overlay := range overlays {
		e.addRenderOverlay(overlay, true)
	}
}

func (e *Editor) rangeOverlays(u *leaf, v *leafView, a, z int, lx, ly float32, col mygostyle.Color, pulse float32) []render.Overlay {
	lo, hi := u.lineStart, u.end
	// A source-open fenced-code view can draw the closing fence after the
	// parser's code leaf ends. Those source-backed pieces are still part of
	// this view and must receive the same selection paint as the code body.
	for _, pc := range v.disp.pieces {
		hi = max(hi, u.lineStart+pc.s1)
	}
	if z < lo || a > hi || v.empty {
		return nil
	}
	da := v.disp.looseDisp(max(a, lo) - u.lineStart)
	dz := v.disp.looseDisp(min(z, hi) - u.lineStart)
	if dz <= da {
		return nil
	}
	rects := v.layout.SelectionRects(ui.TextInputRange{Start: da, End: dz})
	// A picture block's slot is painted over its line, so what the line paints
	// stays inside the slot's rounded edge: the selection rectangle is a line
	// box, and it showed below and around the slot's corners.
	clip, clipped := e.pictureSlotBox(u)
	overlays := make([]render.Overlay, 0, len(rects))
	for _, r := range rects {
		r.X += lx
		r.Y += ly
		padX, padY := 2*pulse, pulse
		r.X -= padX
		r.Y -= padY
		r.W += 2 * padX
		r.H += 2 * padY
		overlay := render.Overlay{Kind: render.FillOverlay, Bounds: r, Color: col, Radius: 2 + 2*pulse}
		if clipped {
			overlay.Clip, overlay.ClipRadius = clip, imageSlotRadius
		}
		overlays = append(overlays, overlay)
	}
	return overlays
}

// looseDisp returns the display offset of any source offset (relative): of
// the piece holding it, or the edge of the next piece.
func (d *display) looseDisp(rel int) int {
	for i := range d.pieces {
		pc := &d.pieces[i]
		if rel > pc.s1 {
			continue
		}
		if rel <= pc.s0 {
			return pc.d0
		}
		if pc.kind == pText {
			return pc.d0 + ui.UTF16Len(pc.text[:min(rel-pc.s0, len(pc.text))])
		}
		return pc.d1
	}
	if len(d.pieces) == 0 {
		return 0
	}
	return d.pieces[len(d.pieces)-1].d1
}

// paintObjects draws the images and formulas inside a layout's lines.
func (e *Editor) paintObjects(p *ui.Painter, u *leaf, v *leafView, lx, ly float32) {
	if v.pictureEntered {
		// The slot is already behind the text; the picture below the line
		// is drawn at the source action's entry progress.
		e.paintPictureEnteredPicture(p, u, e.vimClock())
		return
	}
	if !v.disp.hasObjects {
		return
	}
	now := e.vimClock()
	for _, o := range v.layout.Objects() {
		for i := range v.disp.pieces {
			pc := &v.disp.pieces[i]
			if pc.obj != nil && pc.d0 == o.Index {
				if pc.obj.spacer {
					break
				}
				if pc.obj.linkMark {
					e.paintExternalLinkMark(pc.obj, ui.Rect{X: o.Rect.X + lx, Y: o.Rect.Y + ly, W: o.Rect.W, H: o.Rect.H})
					break
				}
				r := o.Rect
				r.X += lx
				r.Y += ly
				// The slot belongs to the column, so it is built from the
				// object's document box and moved into the painter once. The
				// picture and the Vim presentation draw inside that box.
				doc := ui.Rect{
					X: unitTextX(u, v) + o.Rect.X,
					Y: u.y + v.ty + o.Rect.Y,
					W: o.Rect.W,
					H: o.Rect.H,
				}
				if slot, picture, ok := e.pictureSlotFor(u, v, doc); ok {
					slot, picture = e.painterBox(slot), e.painterBox(picture)
					r = picture
					e.paintSlot(slot, e.blockSelected(u))
					if host, ok := e.vimHostForLeaf(u); ok {
						if line, t, drawn := e.vimImageAnimation(u, now); drawn {
							host.DrawIn(p, line, t)
							break
						}
					}
					// The slot is the picture block's panel: a missing or
					// loading picture leaves it visible instead of painting a
					// second panel over it. The picture keeps to the slot's
					// rounded edge, not its own squarer corner.
					e.paintPictureInSlot(p, pc.obj, r, slot)
				} else {
					e.paintObject(p, pc.obj, r)
				}
				if pc.obj.imagePath != "" {
					e.imageHits = append(e.imageHits, imageHit{obj: pc.obj, box: ui.Rect{X: r.X - e.elemRect.X, Y: r.Y - e.elemRect.Y, W: r.W, H: r.H}, leaf: u})
				}
				break
			}
		}
	}
}

// paintImageGrip draws the quiet L at a hovered image's lower-right corner. It
// is the only image chrome still painted with the document; the action row
// above it is a window overlay built in the View pass.
func (e *Editor) paintImageGrip(hit imageHit) {
	box := e.painterBox(hit.box)
	// One stroked path, because two rectangles leave a notch where their arms
	// meet and the eye reads that joint as a break in the shape.
	e.addRenderOverlay(imageResizeMark(media.GripRect(box, e.lk.size), e.lk.text.Alpha(.5)), true)
}

// imageResizeMark is the L of an image's resize grip: two arms of one length,
// joined by a rounded elbow, inset a little inside the grip's corner.
//
// The path is the stroke's centreline, half the thickness in from the mark's
// outer edge, and the elbow is a quarter circle: the outer corner curves at the
// radius a corner wants, and the inner one stays open, so the mark reads as one
// bracket and not as two ticks.
func imageResizeMark(grip ui.Rect, ink mygostyle.Color) render.Overlay {
	const (
		// arm is how far each arm reaches from the corner. Equal arms are what
		// make the mark one shape.
		arm float32 = 10
		// inset is the room between the mark and the image's corner.
		inset float32 = 6
		// bend is the elbow's radius, on the centreline.
		bend float32 = 4
		// thick is the stroke's width. The path is its centreline, so the
		// mark's outer edge lies half of it beyond.
		thick float32 = 2
	)
	x, y := grip.X+grip.W-inset-thick/2, grip.Y+grip.H-inset-thick/2
	points := make([][2]float32, 0, 9)
	points = append(points, [2]float32{x, y - arm})
	for i := 0; i <= 6; i++ {
		a := float64(i) * math.Pi / 12
		points = append(points, [2]float32{x - bend + bend*float32(math.Cos(a)), y - bend + bend*float32(math.Sin(a))})
	}
	points = append(points, [2]float32{x - arm, y})
	return render.Overlay{Kind: render.PolylineOverlay, Points: points, Width: thick, Color: ink}
}

// paintObject draws an image or a formula in r, or a placeholder for an
// image not loaded.
func (e *Editor) paintObject(p *ui.Painter, o *object, r ui.Rect) {
	e.paintObjectWithPanel(p, o, r, true)
}

// paintObjectWithPanel is paintObject with the placeholder panel optional: a
// picture block already has its slot as the surface behind it.
func (e *Editor) paintObjectWithPanel(p *ui.Painter, o *object, r ui.Rect, panel bool) {
	o.refreshAssetBitmap()
	if o.embedBlocked != "" {
		block := render.Block{Kind: render.EmbedBlock, Bounds: r, Label: o.embedBlocked}
		e.renderScratch.addBlock(block)
		return
	}
	if o.embed != nil {
		resources := &e.renderScratch.resources
		block := render.Block{Kind: render.EmbedBlock, Bounds: r, Children: o.embed.visibleRenderBlocks(resources)}
		e.renderScratch.addBlock(block)
		return
	}
	if o.footnote {
		size := e.lk.size * 0.78
		sp := ui.Span{Text: o.alt, Style: mygostyle.Of(mygostyle.FontSize(size), mygostyle.TextColor(e.lk.accent))}
		ascent := ui.Font{Family: e.lk.font, Size: size}.Metrics().Ascent
		e.addRenderOverlay(render.Overlay{Kind: render.TextOverlay, Bounds: ui.Rect{X: r.X, Y: r.Y - ascent - e.lk.size*.4}, MaxW: r.W, Text: sp}, true)
		return
	}
	if o.math != nil {
		style := e.renderStyle()
		block := render.Block{Kind: render.MathBlock, Bounds: r, Resource: e.renderScratch.resources.addMath(o.math, style.Dark, style.Font, e.mathRenderer)}
		e.renderScratch.addBlock(block)
		return
	}
	if o.bmp != nil {
		under, opacity := e.imageFade(p, o)
		if under != nil {
			e.addPictureBlock(o, under, r, ui.Rect{}, 0, 1, false)
		}
		e.addPictureBlock(o, o.bmp, r, ui.Rect{}, 0, opacity, under != nil)
		return
	}
	// A block whose asset is being re-decoded at a new width or scale keeps
	// its last pixels, stretched to the box it already has. The skeleton is
	// reserved for a picture that has never painted anything.
	if last := imageFallback(o); last != nil {
		e.addPictureBlock(o, last, r, ui.Rect{}, 0, 1, false)
		return
	}
	if panel {
		e.addRenderOverlay(render.Overlay{Kind: render.FillOverlay, Bounds: r, Color: e.lk.panel, Radius: 6}, false)
	}
	if o.asset != nil && !o.asset.Loaded() {
		// The box is already the picture's room. Fill it with the quiet
		// skeleton previews use, so a slow decode reads as a picture on its
		// way instead of an empty page that later jumps.
		e.addRenderOverlay(render.Overlay{Kind: render.FillOverlay, Bounds: r, Color: e.lk.border.Alpha(.35), Radius: 6}, false)
		label := o.alt
		if label == "" {
			label = e.opts.Text.EditorImageLoading()
		}
		sp := ui.Span{Text: label, Style: mygostyle.Of(mygostyle.FontSize(e.lk.size*0.8), mygostyle.TextColor(e.lk.muted))}
		pad := e.lk.size * 0.8
		textW := max(r.W-2*pad, 0)
		h := p.ShapeText(sp.Text, sp.Style, textW).Height
		e.addRenderOverlay(render.Overlay{Kind: render.TextOverlay, Bounds: ui.Rect{X: r.X + pad, Y: r.Y + (r.H-h)/2}, Clip: r, ClipRadius: 6, MaxW: textW, Text: sp}, true)
		return
	}
	// A source the decode budget refused is not a missing file: say it is too
	// large, which is the truth the reader can act on (the thumbnail and the
	// preview may still open it).
	message := ""
	if o.asset != nil && o.asset.TooLarge() {
		message = e.opts.Text.ImageTooLarge()
	} else {
		source := o.imageDest
		if source == "" {
			source = o.imagePath
		}
		message = missingImageMessageFor(e.opts.Text, source)
	}
	sp := ui.Span{Text: message, Style: mygostyle.Of(mygostyle.FontSize(e.lk.size*0.8), mygostyle.TextColor(e.lk.muted))}
	pad := e.lk.size * 0.8
	textW := max(r.W-2*pad, 0)
	h := p.ShapeText(sp.Text, sp.Style, textW).Height
	e.addRenderOverlay(render.Overlay{Kind: render.TextOverlay, Bounds: ui.Rect{X: r.X + pad, Y: r.Y + (r.H-h)/2}, Clip: r, ClipRadius: 6, MaxW: textW, Text: sp}, true)
}

// paintMarkers draws the markers of the items a leaf opens: bullets,
// numbers, check boxes, and a footnote's label.
func (e *Editor) paintMarkers(p *ui.Painter, l *leaf, ox, oy float32) {
	if len(l.firstOf) == 0 {
		return
	}
	baseline := l.y + e.lk.size*1.1
	if v := l.view; v != nil && v.layout != nil {
		if lines := v.layout.Lines(); len(lines) > 0 {
			baseline = l.y + v.ty + lines[0].Baseline
		}
	}
	overlays := make([]render.Overlay, 0, len(l.firstOf))
	for _, k := range l.firstOf {
		c := l.conts[k]
		if (c.kind == cItem || c.kind == cFootnote) && e.containerPrefixOpen(l) {
			continue
		}
		x0 := e.colX + e.indentOf(l.conts[:k])
		w := e.indentOf(l.conts[k : k+1])
		switch c.kind {
		case cItem:
			overlays = append(overlays, e.itemMarkerOverlays(p, c, ox+x0, oy+baseline, w)...)
		case cFootnote:
			sp := ui.Span{Text: c.label + ":", Style: mygostyle.Of(mygostyle.FontSize(e.lk.size), mygostyle.TextColor(e.lk.accent))}
			fm := ui.Font{Family: e.lk.font, Size: e.lk.size}.Metrics()
			overlays = append(overlays, render.Overlay{Kind: render.TextOverlay, Bounds: ui.Rect{X: ox + x0, Y: oy + baseline - fm.Ascent}, MaxW: w, Text: sp})
		}
	}
	if len(overlays) > 0 {
		for _, overlay := range overlays {
			e.addRenderOverlay(overlay, true)
		}
	}
}

// paintItemMarker draws an item's marker in the column from x, w wide, on
// the baseline.
func (e *Editor) itemMarkerOverlays(p *ui.Painter, c cont, x, baseline, w float32) []render.Overlay {
	s := e.lk.size
	if c.task != syntax.IncrementalNoTask {
		box := s * 0.95
		r := ui.Rect{X: x + w - box - s*0.45, Y: baseline - s*0.82, W: box, H: box}
		if c.task == syntax.IncrementalChecked {
			color := e.lk.prov.OnAccent(e.lk.accent, e.lk.dark)
			return []render.Overlay{
				{Kind: render.FillOverlay, Bounds: r, Color: e.lk.accent, Radius: 3.5},
				{Kind: render.PolylineOverlay, Points: [][2]float32{{r.X + r.W*.24, r.Y + r.H*.52}, {r.X + r.W*.43, r.Y + r.H*.7}, {r.X + r.W*.77, r.Y + r.H*.32}}, Width: 1.8, Color: color},
			}
		}
		return []render.Overlay{{Kind: render.StrokeOverlay, Bounds: r, Color: e.lk.muted.Alpha(0.8), Radius: 3.5, Width: 1.3}}
	}
	text := "•"
	size := s
	if c.ordered {
		text = strconv.Itoa(c.num) + string(c.marker)
	} else {
		switch c.depth % 3 {
		case 1:
			text = "◦"
		case 2:
			text = "▪"
			size = s * 0.8
		}
	}
	sp := ui.Span{Text: text, Style: mygostyle.Of(mygostyle.FontSize(size), mygostyle.TextColor(e.lk.muted))}
	if c.ordered {
		sp = spanWith(sp, mygostyle.FontFeatures("tnum"))
	}
	fm := ui.Font{Family: e.lk.font, Size: size}.Metrics()
	tw := p.ShapeText(sp.Text, sp.Style, 0).Width
	return []render.Overlay{{Kind: render.TextOverlay, Bounds: ui.Rect{X: x + w - tw - s*.45, Y: baseline - fm.Ascent}, Text: sp}}
}

// paintTable draws a table's grid and its header row's fill.
func (e *Editor) paintTable(p *ui.Painter, l *leaf, ox, oy float32, t *ui.Theme) {
	g := l.geom
	if g == nil || len(g.rowY) < 2 || len(g.colX) < 2 {
		return
	}
	x, y := ox+tableContentX(l), oy+l.y
	h := g.rowY[len(g.rowY)-1]
	box := ui.Rect{X: x, Y: y, W: g.w, H: h}
	radius := tableRadius
	line := uiMarkdownColor(e.lk.prov.MarkdownColors(e.lk.dark).TableRule)
	overlays := make([]render.Overlay, 0, len(g.rowY)+len(g.colX)+3)
	if s := e.tableStructureSelection(l); s != nil && !e.previewFrame {
		selection := e.lk.selection.Alpha(0.4)
		if !e.focused {
			selection = selection.Alpha(0.6)
		}
		selected := box
		switch s.axis {
		case tableCells:
			r, ok := e.tableSelectionCellRegion(s)
			if ok {
				top, left, bottom, right := tableRegionBounds(r)
				top = max(0, min(top, len(g.rowY)-2))
				bottom = max(top, min(bottom, len(g.rowY)-2))
				left = max(0, min(left, len(g.colX)-2))
				right = max(left, min(right, len(g.colX)-2))
				selected = ui.Rect{X: x + g.colX[left], Y: y + g.rowY[top], W: g.colX[right+1] - g.colX[left], H: g.rowY[bottom+1] - g.rowY[top]}
			}
		case tableRows:
			first, last := clampPaintSelection(s.firstIndex(), s.lastIndex(), len(g.rowY)-1)
			selected.Y = y + g.rowY[first]
			selected.H = g.rowY[last+1] - g.rowY[first]
		case tableColumns:
			first, last := clampPaintSelection(s.firstIndex(), s.lastIndex(), len(g.colX)-1)
			selected.X = x + g.colX[first]
			selected.W = g.colX[last+1] - g.colX[first]
		}
		if s.axis == tableCells {
			clip := ui.Rect{X: ox + l.x, Y: y, W: tableViewportWidth(l), H: h}
			overlays = append(overlays,
				render.Overlay{Kind: render.FillOverlay, Bounds: selected, Clip: clip, Color: selection, Radius: radius},
				render.Overlay{Kind: render.StrokeOverlay, Bounds: selected, Clip: clip, Color: e.lk.accent.Alpha(0.6), Radius: radius, Width: 1.5},
			)
		} else {
			overlays = append(overlays,
				render.Overlay{Kind: render.FillOverlay, Bounds: selected, Color: selection, Radius: radius},
				render.Overlay{Kind: render.StrokeOverlay, Bounds: selected, Color: e.lk.accent.Alpha(0.6), Radius: radius, Width: 1.5},
			)
		}
	}
	for i, ry := range g.rowY {
		if i == 0 || i == len(g.rowY)-1 {
			continue
		}
		overlays = append(overlays, render.Overlay{Kind: render.FillOverlay, Bounds: ui.Rect{X: x, Y: y + ry - .5, W: g.w, H: 1}, Color: line})
	}
	for i, cx := range g.colX {
		if i == 0 || i == len(g.colX)-1 {
			continue
		}
		overlays = append(overlays, render.Overlay{Kind: render.FillOverlay, Bounds: ui.Rect{X: x + cx - .5, Y: y, W: 1, H: h}, Color: line})
	}
	for _, overlay := range overlays {
		e.addRenderOverlay(overlay, false)
	}
	// The outer edge is the table's container paint, not scrolling content:
	// the grid carries it, but the scroller's inset rounded clip does not.
	// The slot keeps it inside the viewport instead, so its radius survives
	// at every offset.
	savedClip, savedRadius := e.renderScratch.clip, e.renderScratch.clipRadius
	if l == e.containerPainted {
		e.renderScratch.clip = ui.Rect{X: ox + l.x, Y: oy + l.y, W: tableViewportWidth(l), H: l.h}
		e.renderScratch.clipRadius = 0
	}
	e.addRenderOverlay(render.Overlay{Kind: render.StrokeOverlay, Bounds: box, Color: line, Radius: radius, Width: tableBorder}, false)
	e.renderScratch.clip, e.renderScratch.clipRadius = savedClip, savedRadius
}

// clampPaintSelection keeps a structurally selected range inside the current
// layout. A document transaction can temporarily shrink a table while a
// visual delete/paste sequence still owns the previous range.
func clampPaintSelection(first, last, count int) (int, int) {
	if count <= 0 {
		return 0, 0
	}
	first = max(0, min(first, count-1))
	last = max(first, min(last, count-1))
	return first, last
}

// paintCaret draws the caret, blinking, while the editor has the focus.
func (e *Editor) paintCaret(p *ui.Painter, ox, oy float32, clip ui.Rect) {
	if e.compositionText() == "" && e.tableBridge == nil {
		if rowCaret, ok := e.tableSelectionCaretRect(); ok {
			// Structural row selection is its own focus state. Keep the active
			// boundary visible even if the text editor has temporarily lost focus.
			e.paintTableBoundaryCaret(p, ox, oy, rowCaret, clip)
			return
		}
	}
	if !e.focused {
		e.forgetCaretFrame()
		return
	}
	if _, virtualRow := e.vimImageRowScrollRect(e.leafAt(e.Caret())); virtualRow {
		// Below the Markdown line a picture has no text: its rows are marked
		// in the gutter, and no caret is drawn on them.
		e.forgetCaretFrame()
		return
	}
	var nextRedraw time.Duration
	defer func() {
		if nextRedraw > 0 {
			p.RepaintAfter(nextRedraw)
		}
	}()
	scheduleRedraw := func(after time.Duration) {
		if after > 0 && (nextRedraw == 0 || after < nextRedraw) {
			nextRedraw = after
		}
	}
	if e.compositionText() == "" {
		if _, _, _, boundary := e.tableBoundaryAtOffset(e.Caret()); boundary {
			if r, ok := e.caretRect(e.Caret()); ok {
				e.paintTableBoundaryCaret(p, ox, oy, r, clip)
				return
			}
		} else if t, _ := e.tableAtEdge(e.Caret()); t != nil {
			if r, ok := e.caretRect(e.Caret()); ok {
				e.paintTableBoundaryCaret(p, ox, oy, r, clip)
				return
			}
		}
	}
	now := p.Now()
	off := e.Caret()
	travelling := e.compositionText() != ""
	if e.vimSlideActive(e.vimClock()) {
		// The slide is the caret's own clock; keep frames coming while it
		// travels, independently of the smooth-cursor preference, and let the
		// travel keep the caret solid.
		p.AnimationFrameRate(feedback.SmoothCursorFrameRate)
		travelling = true
	}
	if e.Session.Selection().Anchor != off && e.compositionText() == "" && !e.blockCaret() {
		// No caret stands while a range is selected. When the range collapses,
		// the first frame is a fresh rest rather than a continued blink.
		e.forgetCaretFrame()
		return
	}
	r, ok := e.composeCaretRect()
	if !ok {
		r, ok = e.caretRect(off)
	}
	if !ok {
		e.forgetCaretFrame()
		return
	}
	transition := e.feedbackState.CursorState()
	if e.compositionText() == "" && feedback.SmoothCursorNeedsFrames(e.opts.SmoothCursor, transition.Active) {
		from := ui.Rect{X: transition.FromRect.X, Y: transition.FromRect.Y, W: transition.FromRect.W, H: transition.FromRect.H}
		fromOK := transition.FromRectSet
		if !fromOK {
			from, fromOK = e.caretRect(transition.From)
		}
		if fromOK {
			target := r
			e.feedbackState.SetCursorRects(
				feedback.Rect{X: from.X, Y: from.Y, W: from.W, H: from.H},
				feedback.Rect{X: target.X, Y: target.Y, W: target.W, H: target.H},
			)
			if visual, active := e.feedbackState.CursorRects(now); active {
				r = ui.Rect{X: visual.X, Y: visual.Y, W: visual.W, H: visual.H}
				p.AnimationFrameRate(feedback.SmoothCursorFrameRate)
				travelling = true
			}
		} else {
			e.feedbackState.CancelCursor()
		}
	}
	if e.blockCaret() && e.compositionText() == "" {
		r = e.blockCaretRect(r)
	}
	// The caret is solid while it travels and for a blink period after it
	// settles; only then does the blink begin.
	rest := e.observeCaret(now, off, r, travelling)
	scheduleRedraw(feedback.CaretNextRedraw(rest, e.opts.CursorFade))
	caretAlpha, drawn := feedback.CaretOpacity(rest, e.opts.CursorFade)
	if !drawn {
		return
	}
	if e.blockCaret() && e.compositionText() == "" {
		box := ui.Rect{X: ox + r.X, Y: oy + r.Y, W: r.W, H: r.H}
		e.paintCaretOverlay(p, clip, render.Overlay{Kind: render.FillOverlay, Bounds: box, Color: e.lk.caret.Alpha(caretAlpha)})
		// Repaint the shaped text through the caret box so the glyph itself
		// takes a contrasting foreground on the opaque caret background.
		if us := e.units(); len(us) > 0 {
			if i := e.unitIndex(us, e.Caret()); i >= 0 {
				u := us[i]
				v := e.unitView(u, e.Caret())
				if v.layout != nil {
					if d, ok := v.disp.srcToDisp(e.Caret() - u.lineStart); ok {
						if sp, ok := blockCaretGlyph(v.disp, d, blockCaretTextColor(e.lk.caret).Alpha(caretAlpha)); ok {
							glyph := textlayout.Shape([]ui.Span{sp}, v.font, ui.TextShape{}, false)
							lines, glyphLines := v.layout.Lines(), glyph.Lines()
							if len(lines) > 0 && len(glyphLines) > 0 {
								ln := lines[lineOf(lines, d, e.upstream)]
								y := oy + u.y + v.ty + ln.Baseline - glyphLines[0].Baseline
								e.paintCaretOverlay(p, clip, render.Overlay{Kind: render.LayoutOverlay, Clip: box, ClipRadius: 0, Layout: glyph, X: box.X, Y: y, Color: blockCaretTextColor(e.lk.caret).Alpha(caretAlpha)})
							}
						}
					}
				}
			}
		}
		return
	}
	h := r.H
	e.paintCaretOverlay(p, clip, render.Overlay{Kind: render.FillOverlay, Bounds: ui.Rect{X: ox + r.X - .75, Y: oy + r.Y, W: 1.75, H: h}, Color: e.lk.caret.Alpha(caretAlpha), Radius: .5})
}

func (e *Editor) paintCaretOverlay(p *ui.Painter, clip ui.Rect, overlay render.Overlay) {
	if clip.W > 0 && clip.H > 0 {
		if overlay.Clip.W > 0 && overlay.Clip.H > 0 {
			x1, y1 := max(clip.X, overlay.Clip.X), max(clip.Y, overlay.Clip.Y)
			x2, y2 := min(clip.X+clip.W, overlay.Clip.X+overlay.Clip.W), min(clip.Y+clip.H, overlay.Clip.Y+overlay.Clip.H)
			if x2 <= x1 || y2 <= y1 {
				return
			}
			overlay.Clip = ui.Rect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}
		} else {
			overlay.Clip = clip
		}
	}
	e.renderScratch.addOverlay(overlay, true)
}

func (e *Editor) paintTableBoundaryCaret(p *ui.Painter, ox, oy float32, r, clip ui.Rect) {
	// A table boundary has no character cell to invert. Use the same thin
	// accent stroke for every side and row, independent of the modal mode.
	e.paintCaretOverlay(p, clip, render.Overlay{Kind: render.FillOverlay, Bounds: ui.Rect{X: ox + r.X - .75, Y: oy + r.Y, W: 2.25, H: r.H}, Color: e.lk.caret, Radius: .5})
}

// composeCaretRect returns the caret's box inside the composition of an
// input method.
func (e *Editor) composeCaretRect() (ui.Rect, bool) {
	if e.compositionText() == "" {
		return ui.Rect{}, false
	}
	us := e.units()
	i := e.unitIndex(us, e.Caret())
	if i < 0 {
		return ui.Rect{}, false
	}
	u := us[i]
	v := u.view
	if v == nil || v.layout == nil {
		return ui.Rect{}, false
	}
	for _, pc := range v.disp.pieces {
		if pc.kind == pDeco && pc.text == e.compositionText() && pc.s0+u.lineStart == e.Caret() {
			r := v.layout.Caret(pc.d0 + min(e.compositionSelection().End, pc.d1-pc.d0))
			r.X += unitTextX(u, v)
			r.Y += u.y + v.ty
			return r, true
		}
	}
	return ui.Rect{}, false
}
