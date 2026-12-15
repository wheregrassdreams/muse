package editor

import (
	"github.com/egoist/mygo/ui"
	editorlayout "github.com/wheregrassdreams/tarn/editor/core/text/layout"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	"math"
	"sort"
	"sync"
	"time"
)

// The page holds the block it is showing under the same pixel when the
// document above it changes size without the reader asking. A picture measured
// for the first time, a block that finally reports its height, a fold — each
// moves everything under it by exactly its height, and without an anchor the
// view moves with it, which reads as the page jumping on its own.
//
// The anchor is a document place, not a leaf pointer: the source offset of
// the first block the viewport shows, and where that block sat on screen.
// A layout may rebuild or prune the leaves (a fold hides a whole section, a
// comment's leaves are rebuilt when the caret enters it), so the place is
// resolved back to whichever visible block now stands at or before it.
// scrollAnchor is the engine's whole state; it lives on the Editor as
// `anchor` and is reached through captureScrollAnchor and settleScrollAnchor
// alone.
type scrollAnchor struct {
	// place is the source offset where the anchored block's first line
	// starts, prefixes included. The block itself may be rebuilt or pruned
	// between the capture and the settle; the offset survives both.
	place int
	// y is where that block sat in the document's content at capture, and
	// screen where that was in the viewport. The anchor's job is to keep
	// screen unchanged when y moves.
	y      float32
	screen float32
	// scroll is the viewport offset at capture. The layout pass never writes
	// it; a difference over a pixel means the reader (or a reveal) moved the
	// viewport, and the anchor must not drag it back.
	scroll float32
	// rev is the document the anchor was taken in. An edit is the reader's
	// own move: the caret reveal and the insert glide answer for it, so the
	// anchor stands aside while the revision differs.
	rev uint64
	// settled records that this anchor has already been compared with a
	// layout. The settle runs once per frame; a second call in the same frame
	// must not compensate twice.
	settled bool
	valid   bool
}

// captureScrollAnchor remembers the first block the viewport shows and where
// it sits, for the next frame to compare against.
func (e *Editor) captureScrollAnchor() {
	if e.viewH <= 0 {
		e.anchor = scrollAnchor{}
		return
	}
	e.anchor = e.anchorAtViewport()
}

// anchorAtViewport takes a fresh anchor at the viewport's first visible
// block. It is the capture, and the settle's answer when the viewport itself
// moved: the reader's place is the authority, so the anchor starts there
// instead of pulling the page back.
func (e *Editor) anchorAtViewport() scrollAnchor {
	span := e.paintVisibleSpan(e.scroll.Y(), e.scroll.Y()+e.viewH)
	if len(span) == 0 {
		return scrollAnchor{}
	}
	// paintVisibleSpan has just synced the span's y from the virtual layout
	// index, so the first leaf's y is where this frame laid it out, in both
	// whole-document and virtual layouts.
	l := span[0]
	return scrollAnchor{
		place:  l.lineStart,
		y:      l.y,
		screen: l.y - e.scroll.Y(),
		scroll: e.scroll.Y(),
		rev:    e.Session.Revision(),
		valid:  true,
	}
}

// settleScrollAnchor keeps the anchored block where it was on screen. It runs
// after the layout has measured the new document and before the caret is
// revealed, so a measurement above the view no longer drags the page with it.
func (e *Editor) settleScrollAnchor() {
	a := &e.anchor
	if !a.valid || a.settled {
		return
	}
	a.settled = true
	// An edit, an undo, a document opening: the source place no longer means
	// what it meant, and the reveal already answers for the caret. Stand
	// aside until the next capture.
	if a.rev != e.Session.Revision() || e.viewH <= 0 {
		a.valid = false
		return
	}
	// The viewport moved since the capture. The layout pass itself never
	// writes scroll.Y; the reader's wheel, a reveal, or the toolkit clamping
	// the offset to a shorter document did. The new offset is the truth —
	// re-capture there rather than compensating and fighting the move.
	if delta := float64(e.scroll.Y()) - float64(a.scroll); delta > 1 || delta < -1 {
		next := e.anchorAtViewport()
		next.settled = true
		*a = next
		return
	}
	r, place, ok := e.anchorRectAt(a.place)
	if !ok {
		// Nothing visible stands at or before the place: the layout dropped
		// the block and everything before it. Leave the viewport alone; the
		// next capture will anchor what is visible now.
		a.valid = false
		return
	}
	// Put the block back where the capture saw it, then keep the result
	// inside the document. The shift is the block's own movement, applied to
	// the viewport of this moment: a scroll in flight (a reveal's glide) has
	// already moved it, and writing the captured offset back would brake the
	// glide one sub-pixel step at a time. A clamp is a legitimately different
	// screen position, so the anchor records where it actually ended up.
	want := e.scroll.Y() + (r.Y - a.y)
	want = min(max(want, 0), max(e.docH-e.viewH, 0))
	if want != e.scroll.Y() {
		e.scroll.ScrollTo(e.scroll.X(), want)
	}
	a.place = place
	a.y = r.Y
	a.scroll = e.scroll.Y()
	a.screen = r.Y - e.scroll.Y()
}

// anchorRectAt resolves a capture's source place to the rect of the block
// that holds it now. The exact block is preferred; when a layout rebuilt or
// pruned it, the nearest visible block at or before the place stands in for
// it, which keeps the screen position of surviving content rather than
// dropping the anchor.
func (e *Editor) anchorRectAt(place int) (ui.Rect, int, bool) {
	i := anchorIndexAt(e.visibleLeaves, place)
	if i < 0 {
		return ui.Rect{}, 0, false
	}
	l := e.visibleLeaves[i]
	y := l.y
	if e.virtualIndex.Ready(len(e.visibleLeaves)) {
		// A virtual layout's leaf y may be stale: the index carries the
		// measured corrections that moved the blocks below them.
		y = e.virtualY(i)
	}
	return ui.Rect{X: l.x, Y: y, W: l.w, H: l.h}, l.lineStart, true
}

// anchorIndexAt finds the leaf that holds place: the one whose first line
// starts there, else the nearest visible leaf before it. It returns -1 when
// every leaf starts after the place, which is the one case with nothing to
// stand in for it. The leaves are in source order, so the lookup is a binary
// search; the function is pure, and the engine's tests exercise it directly.
func anchorIndexAt(leaves []*leaf, place int) int {
	i := sort.Search(len(leaves), func(i int) bool {
		return leaves[i].lineStart >= place
	})
	if i < len(leaves) && leaves[i].lineStart == place {
		return i
	}
	if i > 0 {
		return i - 1
	}
	return -1
}

// scrollCause names the path that moved, or asked to move, the view in one
// frame. Three paths can want the viewport in the same frame -- the reader's
// wheel or drag, the caret reveal after the caret moved or the text changed
// under it, and the scroll anchor keeping the page still while a block above
// it is measured -- and the last writer would otherwise win. The cause is what
// settles that, in this order:
//
//	reader > reveal > compensate
//
// The reader outranks everything: a wheel, a drag, the scrollbar or a paging
// key is the person's own move, and no automatic correction may pull the page
// back from it. A reveal outranks the anchor because the caret has to be seen,
// but when it runs it puts the anchor's correction back on top instead of
// discarding it; otherwise the reveal would undo the very correction that
// keeps a measured block under the same pixel. The anchor is last because it
// is the frame's quiet, corrective path.
//
// The constants are declared in priority order: a later cause outranks an
// earlier one, so claims compare by value.
type scrollCause uint8

const (
	// scrollNone means no path owns this frame's scroll.
	scrollNone scrollCause = iota
	// scrollCompensate is the scroll anchor keeping the block the page shows
	// under the same pixel after the document above it was measured.
	scrollCompensate
	// scrollReveal is the caret coming back into view because it moved, or a
	// deliberate jump to a source range.
	scrollReveal
	// scrollReader is the person: the wheel, a drag, the scrollbar, or a
	// scrolling key. Nothing may overrule it.
	scrollReader
)

// scrollFrame is one editor's scroll decision for one frame: which cause owns
// it, and the correction the anchor applied so a reveal can put that
// correction back on top instead of discarding it.
type scrollFrame struct {
	// frame is the e.frame value the decision belongs to. Input arrives
	// between frames, so a reader claim is made for the frame about to be
	// built; a claim from any other frame is stale and is dropped.
	frame        uint64
	cause        scrollCause
	compensation float32
	compensated  bool
}

// Editor cannot grow a field without touching its declaration, so the frame's
// scroll decision lives in a small map keyed by the editor. Every call for one
// editor happens on the UI thread -- View and the input callback are both main
// thread -- and the mutex keeps separate editors safe in tests that run them
// alongside each other.
var (
	scrollFrameMu sync.Mutex
	scrollFrames  = map[*Editor]*scrollFrame{}
)

// scrollFrameFor returns e's frame decision. The caller holds scrollFrameMu.
func scrollFrameFor(e *Editor) *scrollFrame {
	f := scrollFrames[e]
	if f == nil {
		f = &scrollFrame{}
		scrollFrames[e] = f
	}
	return f
}

// beginScrollFrame starts a frame's scroll decision. e.frame has already
// advanced. A claim made for this frame by the input that arrived before it
// survives; a claim from an earlier frame is dropped here, so a stale cause
// can never suppress this frame's reveal.
func (e *Editor) beginScrollFrame() {
	scrollFrameMu.Lock()
	defer scrollFrameMu.Unlock()
	f := scrollFrameFor(e)
	if f.frame == e.frame {
		return
	}
	f.frame = e.frame
	f.cause = scrollNone
	f.compensation, f.compensated = 0, false
}

// claimScrollCause makes cause this frame's scroll owner when nothing more
// important has claimed it, and reports whether the caller may move the view.
// A cause equal to the current one still runs: one path may write more than
// once while it settles on a target.
func (e *Editor) claimScrollCause(cause scrollCause) bool {
	scrollFrameMu.Lock()
	defer scrollFrameMu.Unlock()
	f := scrollFrameFor(e)
	if cause < f.cause {
		return false
	}
	f.cause = cause
	return true
}

// scrollCauseNow returns the cause that currently owns the frame.
func (e *Editor) scrollCauseNow() scrollCause {
	scrollFrameMu.Lock()
	defer scrollFrameMu.Unlock()
	return scrollFrameFor(e).cause
}

// readerOwnsScroll reports whether the person's scroll already owns this
// frame. It is checked before the anchor and the reveal run, so neither pulls
// a page the reader just moved.
func (e *Editor) readerOwnsScroll() bool {
	return e.scrollCauseNow() == scrollReader
}

// claimReaderScroll records the person as the owner of the frame that the
// input is about. Input arrives before the next View, so the claim is made for
// the frame about to be built, e.frame+1, and beginScrollFrame keeps it.
func (e *Editor) claimReaderScroll() {
	scrollFrameMu.Lock()
	defer scrollFrameMu.Unlock()
	f := scrollFrameFor(e)
	next := e.frame + 1
	if f.frame != next {
		f.frame = next
		f.cause = scrollNone
		f.compensation, f.compensated = 0, false
	}
	f.cause = scrollReader
}

// claimScrollCompensation records the correction the anchor applied this
// frame and claims the frame for it. It only succeeds while nothing more
// important owns the frame, so the anchor never pulls a page the reader is
// holding.
func (e *Editor) claimScrollCompensation(delta float32) bool {
	scrollFrameMu.Lock()
	defer scrollFrameMu.Unlock()
	f := scrollFrameFor(e)
	if scrollCompensate < f.cause {
		return false
	}
	f.cause = scrollCompensate
	f.compensation, f.compensated = delta, true
	return true
}

// takeScrollCompensation returns the correction the anchor applied this frame
// once. A reveal takes it and adds it to its own target, so the correction
// survives the reveal; taking it rather than reading it keeps a second write
// in the same frame from applying it twice.
func (e *Editor) takeScrollCompensation() float32 {
	scrollFrameMu.Lock()
	defer scrollFrameMu.Unlock()
	f := scrollFrameFor(e)
	if !f.compensated {
		return 0
	}
	f.compensated = false
	return f.compensation
}

// scrollInput is the editor's input hook. The reader's scrolling arrives here
// between frames: the wheel, a scrollbar drag, autoscroll while selecting, or
// a key that pages the view. Recording that as the coming frame's cause stops
// the anchor and the caret reveal from pulling the page back to where the
// reader was.
func (e *Editor) scrollInput(ev ui.ScrollEvent) bool {
	before := e.scroll.Y()
	handled := e.scrollBlock(ev)
	if !handled && takeWheelNotch(ev) {
		// The same immediate notch the production OnScroll path takes: the
		// page follows a mouse wheel in the event, not through the container's
		// 150 ms glide.
		e.scrollDocumentBy(ev.DY)
		handled = true
	}
	// A precise move can still be left to the scroll container (this hook
	// returns false and the container moves the view), so a scroll is a reader
	// scroll even when this event did not move scroll.Y itself. A wheel notch
	// is the reader's even where the page has nowhere to go: the frame belongs
	// to the hand, not to a reveal.
	if e.scroll.Y() != before || !handled || takeWheelNotch(ev) {
		e.claimReaderScroll()
	}
	return handled
}

const scrollbarThumbSettle = 180 * time.Millisecond

// scrollbarThumbState keeps the bar's view and content extents steady while
// the document is moving and eases them to the latest measurement after
// scrolling settles.
//
// The extents are not just the length: a thumb's place is a fraction of the
// content, so a content height that grows as an offscreen block is measured
// would pull the thumb backwards on a frame where the scroll offset did not
// move. A bar that kept only its length steady still jittered. Both numbers
// therefore come from the same frozen pair, and scrolling is monotone by
// construction.
type scrollbarThumbState struct {
	initialized bool
	lastOffset  float32
	// view and content are the extents the bar draws and hit-tests with.
	// A resize or a newly measured block updates them once the scroll that
	// moved the viewport has settled, never in the middle of a gesture.
	view, content float32
	holdUntil     time.Time
	animFromView  float32
	animFromCont  float32
	animStarted   time.Time
	dragging      bool
	grab          float32
}

// update freezes the bar's extents while the document is moving and eases
// them to the latest measured extent after scrolling settles. Half a DIP is
// the settle threshold: a subpixel measurement change is not worth a frame.
func (s *scrollbarThumbState) update(now time.Time, offset, view, content float32, visible bool) (show, animate bool) {
	if view <= 0 {
		return false, false
	}
	content = max(content, view)
	if !s.initialized {
		s.initialized = true
		s.lastOffset = offset
		s.view, s.content = view, content
	}
	if offset != s.lastOffset {
		s.holdUntil = now.Add(scrollbar.VisibleFor)
		s.animStarted = time.Time{}
	}
	s.lastOffset = offset
	if s.dragging {
		return true, false
	}
	if now.Before(s.holdUntil) {
		// The reader owns the viewport. Keep the extents of the frame the
		// gesture started in, so the thumb moves only with the offset.
		return visible, false
	}
	if math.Abs(float64(view-s.view)) > 0.5 || math.Abs(float64(content-s.content)) > 0.5 {
		if s.animStarted.IsZero() {
			s.animFromView, s.animFromCont = s.view, s.content
			s.animStarted = now
		}
		progress := min(float32(now.Sub(s.animStarted))/float32(scrollbarThumbSettle), 1)
		// Ease out cubic to make the small size correction feel settled.
		eased := 1 - float32(math.Pow(float64(1-progress), 3))
		s.view = s.animFromView + (view-s.animFromView)*eased
		s.content = s.animFromCont + (content-s.animFromCont)*eased
		if progress < 1 {
			return true, true
		}
	}
	s.view, s.content = view, content
	s.animStarted = time.Time{}
	return visible, false
}

// extents returns the pair the bar is drawn with. Until the first update
// runs, or when the bar has nothing to scroll, the current measurement is
// used.
func (s *scrollbarThumbState) extents(view, content float32) (float32, float32) {
	if !s.initialized || s.view <= 0 || s.content <= s.view {
		return view, max(content, view)
	}
	return s.view, s.content
}

// visualScrollbar draws the thumb from one stable pair of extents: its
// length and its place are computed from the same content, so a block that
// measures itself during a scroll cannot move the thumb against the offset.
func (e *Editor) visualScrollbar(box ui.Rect) ui.Scrollbar {
	return e.visualScrollbarAt(box, e.scroll.Y())
}

// visualScrollbarAt draws the bar at a scroll offset the caller knows to be
// the one on screen. Paint passes the live content position it reads from its
// own bounds: ScrollState is written after present, so on a frame that only
// repaints (a scrolled child, no rebuild) e.scroll.Y() is one frame behind the
// content the window shows. Using it here pinned the bar a delta off its place
// on those frames, and the bar alternated between the two positions while the
// reader scrolled.
func (e *Editor) visualScrollbarAt(box ui.Rect, offset float32) ui.Scrollbar {
	view := box.H
	maxY := e.scroll.MaxY()
	if view <= 0 || maxY <= 0 {
		return ui.Scrollbar{Box: box, View: view, Content: view}
	}
	shownView, shownContent := e.scrollbarThumb.extents(view, view+maxY)
	if shownContent <= shownView {
		return ui.Scrollbar{Box: box, View: view, Content: view}
	}
	offset = min(max(offset, 0), shownContent-shownView)
	return ui.Scrollbar{Box: box, View: shownView, Content: shownContent, Offset: offset}
}

func (e *Editor) scrollbarPointerDown(ev ui.PointerEvent) bool {
	if ev.Button != 0 || !e.scrollbarShown || e.viewH <= 0 || e.scroll.MaxY() <= 0 || ev.X < e.elemW-18 || ev.X > e.elemW {
		return false
	}
	y := ev.Y - e.scroll.Y()
	if y < 0 || y > e.viewH {
		return false
	}
	box := ui.Rect{X: e.elemRect.X, Y: e.scroll.Y() + e.elemRect.Y, W: e.elemW, H: e.viewH}
	bar := e.visualScrollbar(box)
	start, length := bar.Thumb()
	start -= box.Y
	s := &e.scrollbarThumb
	if y >= start && y <= start+length {
		s.dragging, s.grab = true, y-start
	} else {
		// The click centres the thumb under the pointer, so the place it
		// lands is the one the bar's own geometry reports, not one computed
		// from a separately measured length.
		target := bar.OffsetAt(box.Y + y - length/2)
		e.scroll.ScrollTo(e.scroll.X(), min(max(target, 0), e.scroll.MaxY()))
		s.dragging, s.grab = true, length/2
	}
	e.invalidate()
	return true
}

func (e *Editor) dragScrollbarThumb(ev ui.PointerEvent) bool {
	s := &e.scrollbarThumb
	if !s.dragging {
		return false
	}
	if e.viewH <= 0 || e.scroll.MaxY() <= 0 {
		return false
	}
	box := ui.Rect{X: e.elemRect.X, Y: e.scroll.Y() + e.elemRect.Y, W: e.elemW, H: e.viewH}
	bar := e.visualScrollbar(box)
	y := ev.Y - e.scroll.Y()
	// The thumb follows the hand at the place it was grabbed, as the bar's
	// own Thumb/OffsetAt pair lays it out.
	target := bar.OffsetAt(box.Y + y - s.grab)
	e.scroll.ScrollTo(e.scroll.X(), min(max(target, 0), e.scroll.MaxY()))
	e.invalidate()
	return true
}

func policyRect(rect ui.Rect) editorlayout.Rect {
	return editorlayout.Rect{X: rect.X, Y: rect.Y, W: rect.W, H: rect.H}
}

func toolkitRect(rect editorlayout.Rect) ui.Rect {
	return ui.Rect{X: rect.X, Y: rect.Y, W: rect.W, H: rect.H}
}

func horizontalBarRects(box ui.Rect, contentWidth, offset float32) (ui.Rect, ui.Rect) {
	track, thumb := editorlayout.HorizontalBarRects(policyRect(box), contentWidth, offset)
	return toolkitRect(track), toolkitRect(thumb)
}

type blockHorizontalDrag struct {
	leaf *leaf
	drag editorlayout.HorizontalDrag
}

func tableViewportWidth(t *leaf) float32 {
	if t == nil || t.geom == nil {
		return 0
	}
	return min(t.w, t.geom.w)
}

func tableContentX(t *leaf) float32 { return t.x - t.horizontal.Offset }

func blockScrollOffset(u *leaf) float32 {
	if u == nil || u.table != nil {
		return 0 // cell.x already includes the table's scroll
	}
	return u.horizontal.Offset
}

func unitTextX(u *leaf, v *leafView) float32 {
	return u.x + v.tx - blockScrollOffset(u)
}

func blockViewport(l *leaf) ui.Rect {
	w := l.w
	if l.kind == kTable {
		w = tableViewportWidth(l)
	}
	return ui.Rect{X: l.x, Y: l.y, W: w, H: l.h}
}

// horizontalViewport is the box a block scrolls across and keeps its bar in:
// the slot when the slot itself scrolls (a table's raw source), the block
// otherwise. A scrollable raw slot is shorter than the height its block
// reserves for the grid, so its bar stays under the lines it belongs to.
func (e *Editor) horizontalViewport(l *leaf) ui.Rect {
	if l.kind == kRaw && l.view != nil && l.view.slotOverflow == SlotScrollX {
		return e.tableSourceSlot(l, l.view)
	}
	if e.pictureEntered(l) {
		// The Markdown line scrolls inside the picture's slot, not past it.
		if slot, ok := e.pictureEnteredSlot(l); ok {
			return slot
		}
	}
	return blockViewport(l)
}

func blockContentWidth(l *leaf) float32 {
	if l == nil {
		return 0
	}
	if l.view != nil && l.view.pictureEntered {
		// The picture's Markdown is shaped unwrapped: its content is as wide
		// as the tag is long, and the slot scrolls across it.
		if l.view.layout == nil {
			return l.w
		}
		tw, _ := l.view.layout.Size()
		return max(l.w, tw)
	}
	if l.kind == kTable && l.geom != nil {
		return l.geom.w
	}
	v := l.view
	if v == nil || v.diagramModel != nil {
		return l.w
	}
	if l.kind == kRaw {
		// Only a slot that asks to scroll across keeps its lines' width; a
		// wrapped one stays as wide as the column it was wrapped into.
		if v.layout == nil || v.slotOverflow != SlotScrollX {
			return l.w
		}
		tw, _ := v.layout.Size()
		return max(l.w, tw+v.tx)
	}
	if l.kind != kCode && l.kind != kMath && l.kind != kHTML {
		return l.w
	}
	w := l.w
	if v.layout != nil {
		tw, _ := v.layout.Size()
		w = max(w, tw+2*v.tx)
	}
	if v.block != nil {
		w = max(w, v.bx+v.block.w)
	}
	return w
}

func (e *Editor) setBlockHorizontal(l *leaf, x float32) bool {
	x = editorlayout.ClampOffset(blockContentWidth(l), blockViewport(l).W, x)
	if x == l.horizontal.Offset {
		return false
	}
	l.horizontal.Offset = x
	e.leavesLaid = false
	e.invalidate()
	return true
}

func (e *Editor) scrollBlock(ev ui.ScrollEvent) bool {
	if e.scrollDiagram(ev) {
		if ev.Mods&ui.Shift == 0 && ev.DY != 0 {
			e.scrollDocumentBy(ev.DY)
		}
		return true
	}
	dx := ev.DX
	if dx == 0 && ev.Mods&ui.Shift != 0 {
		dx = ev.DY
	}
	if dx == 0 || e.tableHandleDrag != nil {
		return false
	}
	e.layoutIfNeeded()
	for _, l := range e.leaves {
		if e.foldHidden(l) {
			continue
		}
		box := e.horizontalViewport(l)
		if box.Contains(ui.Point{X: ev.X, Y: ev.Y}) && blockContentWidth(l) > box.W {
			e.setBlockHorizontal(l, editorlayout.ScrollOffset(horizontalFrame(l), dx))
			if ev.Mods&ui.Shift == 0 && ev.DY != 0 {
				e.scrollDocumentBy(ev.DY)
			}
			return true
		}
	}
	return false
}

// diagramAt returns an overflowing diagram under the pointer, using editor
// local coordinates like the diagram paint and hit-test paths.
func (e *Editor) diagramAt(x, y float32) (*leaf, *leafView, ui.Rect, float32, bool) {
	for _, l := range e.leaves {
		v := l.view
		if v == nil || v.diagramModel == nil {
			continue
		}
		box, contentW := e.diagramBox(l, v, 0, 0)
		if contentW > box.W && box.Contains(ui.Point{X: x, Y: y}) {
			return l, v, box, contentW, true
		}
	}
	return nil, nil, ui.Rect{}, 0, false
}

// scrollDiagram scrolls an overflowing diagram sideways; the caller keeps
// the vertical component available to the document viewport.
func (e *Editor) scrollDiagram(ev ui.ScrollEvent) bool {
	_, v, box, contentW, ok := e.diagramAt(ev.X, ev.Y)
	if !ok {
		return false
	}
	dx := ev.DX
	if dx == 0 && ev.Mods&ui.Shift != 0 {
		dx = ev.DY
	}
	if dx == 0 {
		return false
	}
	v.diagX = min(max(v.diagX+dx, 0), contentW-box.W)
	e.invalidate()
	return true
}

func (e *Editor) scrollDocumentBy(dy float32) {
	// The bound state's range is the last presented frame's; the document's
	// own measured range is the truth for the first event before that frame.
	limit := e.scroll.MaxY()
	if e.docH > 0 && e.viewH > 0 {
		limit = max(limit, e.docH-e.viewH)
	}
	e.scroll.ScrollTo(e.scroll.X(), min(max(e.scroll.Y()+dy, 0), limit))
	e.invalidate()
}

// Table controls live in root overlays rather than under ui.Scroll. Route
// their wheel events explicitly to the same owning block/document surface.
func (e *Editor) scrollTableOverlay(t *leaf, ev ui.ScrollEvent) bool {
	if e.tableHandleDrag != nil {
		e.finishTableHandleDrag(true)
	}
	dx := ev.DX
	if dx == 0 && ev.Mods&ui.Shift != 0 {
		dx = ev.DY
	}
	if dx != 0 && blockContentWidth(t) > blockViewport(t).W {
		e.setBlockHorizontal(t, editorlayout.ScrollOffset(horizontalFrame(t), dx))
		if ev.Mods&ui.Shift == 0 && ev.DY != 0 {
			e.scrollDocumentBy(ev.DY)
		}
		return true
	}
	if ev.DY != 0 {
		e.scrollDocumentBy(ev.DY)
		return true
	}
	return false
}

func (e *Editor) paintBlockHorizontalBar(p *ui.Painter, l *leaf, ox, oy float32) {
	box := e.horizontalViewport(l)
	w := blockContentWidth(l)
	if w <= box.W || box.W <= 0 {
		l.horizontal.Shown = false
		return
	}
	s := &l.horizontal
	s.Shown = s.Indicator.Visible(p.Now(), s.Offset, 0)
	if !s.Shown && (e.horizontalDrag == nil || e.horizontalDrag.leaf != l) {
		return
	}
	s.Shown = true
	if remaining := s.Indicator.Remaining(p.Now()); remaining > 0 {
		p.RepaintAfter(remaining)
	}
	track, thumb := horizontalBarRects(box, w, s.Offset)
	track.X, track.Y = track.X+ox, track.Y+oy
	thumb.X, thumb.Y = thumb.X+ox, thumb.Y+oy
	e.paintDiagramBar(p, track, thumb, e.horizontalDrag != nil && e.horizontalDrag.leaf == l)
}

func (e *Editor) horizontalBarAt(x, y float32) (*leaf, bool) {
	for _, l := range e.leaves {
		if e.foldHidden(l) || !l.horizontal.Shown || blockContentWidth(l) <= blockViewport(l).W {
			continue
		}
		track, _ := horizontalBarRects(e.horizontalViewport(l), blockContentWidth(l), l.horizontal.Offset)
		if track.Contains(ui.Point{X: x, Y: y}) {
			return l, true
		}
	}
	return nil, false
}

func (e *Editor) pressBlockHorizontal(l *leaf, x float32) {
	drag, offset := editorlayout.BeginHorizontalDrag(horizontalFrame(l), x)
	e.setBlockHorizontal(l, offset)
	e.horizontalDrag = &blockHorizontalDrag{leaf: l, drag: drag}
}

func (e *Editor) dragBlockHorizontal(x float32) {
	d := e.horizontalDrag
	if d == nil {
		return
	}
	e.setBlockHorizontal(d.leaf, editorlayout.DragHorizontal(horizontalFrame(d.leaf), d.drag, x))
}

func horizontalFrame(l *leaf) editorlayout.HorizontalFrame {
	return editorlayout.HorizontalFrame{Viewport: policyRect(blockViewport(l)), ContentWidth: blockContentWidth(l), Offset: l.horizontal.Offset}
}

func (e *Editor) horizontalOwner(off int) *leaf {
	u := e.unitAt(off)
	if u != nil && u.table != nil {
		return u.table
	}
	return u
}

func (e *Editor) revealHorizontalCaret(off int) {
	l := e.horizontalOwner(off)
	if l == nil || blockContentWidth(l) <= blockViewport(l).W {
		return
	}
	r, ok := e.caretRect(off)
	if !ok {
		return
	}
	box := blockViewport(l)
	x := l.horizontal.Offset
	x = editorlayout.RevealOffset(x, box.X, box.W, r.X, r.X+r.W, 4)
	e.setBlockHorizontal(l, x)
}
