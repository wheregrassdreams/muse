package editor

import (
	"time"

	"github.com/egoist/mygo/ui"
	helix "github.com/wheregrassdreams/muse-editor/text/helix"
	"github.com/wheregrassdreams/muse-editor/text/layout"
)

// VimHost is how a block lets Vim in. It is the block's own statement about the
// cursor, so a slot with a picture inside can be walked line by line even
// though it holds no text. The editor owns how the cursor moves between hosts;
// a host only says how many stops it offers and draws itself at one of them.
//
// DrawIn receives t, the 0..1 progress of entering the block, and keeps its
// container's size fixed so the document never reflows while Vim is inside.
type VimHost interface {
	// Lines is how many virtual lines the block's container spans: the slot's
	// height divided by the page's line height, so j/k walk through a tall
	// picture the way they walk through a wrapped paragraph.
	Lines() int
	// DrawIn is what the block draws while the cursor is inside it on line n,
	// with t the 0..1 progress of entering.
	DrawIn(p *ui.Painter, line int, t float32)
}

// VimBlockWalk is how Vim crosses a block that holds no text: it can walk the
// block's own virtual lines, or take the block as one stop and let the slide
// cover the distance the stops do not. They are competing strategies, so the
// setting chooses one rather than layering them.
type VimBlockWalk uint8

const (
	// VimWalkLines visits every virtual line of the block's container.
	VimWalkLines VimBlockWalk = iota
	// VimWalkOneStop treats the whole block as one stop; leaving it animates
	// the caret over the distance the missing stops would have covered.
	VimWalkOneStop
)

// Persisted spellings. They are deliberately readable in the settings file.
const (
	VimBlockWalkLines   = "lines"
	VimBlockWalkOneStop = "one-stop"
)

func (w VimBlockWalk) String() string {
	if w == VimWalkOneStop {
		return VimBlockWalkOneStop
	}
	return VimBlockWalkLines
}

// VimBlockWalkFromString reads the persisted spelling, defaulting to virtual
// lines the way the setting does.
func VimBlockWalkFromString(s string) VimBlockWalk {
	if s == VimBlockWalkOneStop {
		return VimWalkOneStop
	}
	return VimWalkLines
}

// Stops is how many stops the walk takes through a host. Virtual lines defer to
// the host; a single stop is one regardless of how tall the block is.
func (w VimBlockWalk) Stops(host VimHost) int {
	if host == nil {
		return 0
	}
	if w == VimWalkOneStop {
		return 1
	}
	return max(host.Lines(), 1)
}

// The entering and leaving motions. Enter is a little longer because it changes
// the picture's shape; leaving only moves the caret past lines that are not
// text lines, and a shorter slide is enough to keep the row continuous.
const (
	vimImageEnterDuration = 180 * time.Millisecond
	vimBlockExitDuration  = 170 * time.Millisecond
)

// vimImageEnter is the transient entry of one picture block.
type vimImageEnter struct {
	lineStart int
	started   time.Time
	active    bool
}

// vimImageExit is the reverse: the picture growing back into its slot after
// the cursor leaves. from is the entry progress it was last drawn at, so the
// picture continues from where it stood instead of snapping to either end.
type vimImageExit struct {
	lineStart int
	started   time.Time
	from      float32
	active    bool
}

// vimOneStop is the block the cursor is standing on while the single-stop walk
// is in use. The block keeps its slot; only its picture is redrawn smaller.
type vimOneStop struct {
	lineStart int
	active    bool
}

// vimBlockSlide keeps a leaving caret's document y continuous. The lines the
// cursor passed are not text lines, so without it the caret would teleport
// from the block to the next source line.
type vimBlockSlide struct {
	started time.Time
	fromY   float32
	toY     float32
	active  bool
}

// imageVimHost is the image block's VimHost: the slot is the container, the
// picture is what shrinks inside it.
type imageVimHost struct {
	e          *Editor
	leaf       *leaf
	obj        *object
	slot       ui.Rect
	picture    ui.Rect
	lineHeight float32
}

func (h *imageVimHost) Lines() int {
	if h == nil || h.lineHeight <= 0 {
		return 0
	}
	return layout.VirtualRows(h.slot.H, h.lineHeight)
}

func (h *imageVimHost) DrawIn(p *ui.Painter, line int, t float32) {
	if h == nil || h.e == nil {
		return
	}
	h.e.paintImageVimHost(p, h, line, t)
}

// vimImageMinScale is the smallest the entered picture is drawn. The slot is
// what gives way, not the picture: below this the picture stops reading as a
// picture at all, so the shrink is refused instead (see yieldsLine).
const vimImageMinScale float32 = .25

// yieldsLine reports whether the slot has a line to give the entering caret. A
// slot under two lines tall has none: shrinking it would leave a sliver, and
// the picture would seem to vanish while the cursor is inside its block.
func (h *imageVimHost) yieldsLine() bool {
	return h != nil && h.lineHeight > 0 && h.slot.H > 2*h.lineHeight
}

// scaleAt is the picture's scale at t. Ease-out cubic reaches most of the way
// early: at half the time the picture is already 87.5% of the way to its
// shrunk size, which reads as the page yielding rather than a linear zoom.
func (h *imageVimHost) scaleAt(t float32) float32 {
	if !h.yieldsLine() {
		return 1
	}
	target := max((h.slot.H-h.lineHeight)/h.slot.H, vimImageMinScale)
	return 1 + (target-1)*easeOutCubic(t)
}

// rectAt returns the picture's box at t and the eased progress that places it
// below the first virtual line.
func (h *imageVimHost) rectAt(t float32) (ui.Rect, float32) {
	if !h.yieldsLine() || h.Lines() <= 1 {
		// No line to yield: the picture keeps the fitted box it was laid out
		// in, rather than collapsing into the line the caret entered.
		return h.picture, 0
	}
	eased := easeOutCubic(t)
	scale := h.scaleAt(t)
	w, height := h.picture.W*scale, h.picture.H*scale
	if !(w >= 1 || height >= 1) {
		// A geometry too small or too odd to shrink keeps the fitted box: an
		// entered block must never paint nothing.
		return h.picture, 0
	}
	return ui.Rect{
		X: h.slot.X + (h.slot.W-w)/2,
		Y: h.slot.Y + h.lineHeight*eased,
		W: w,
		H: height,
	}, eased
}

// easeOutCubic is the entering ramp shared by the picture and the single-stop
// slide. Both settle quickly and then drift, so the eye sees one motion.
func easeOutCubic(t float32) float32 {
	t = min(max(t, 0), 1)
	u := 1 - t
	return 1 - u*u*u
}

// VimHostAt returns the VimHost of the block at a source offset, if the block
// has one. Today only a picture block does; a table or a fence will join by
// implementing the same two methods.
func (e *Editor) VimHostAt(off int) (VimHost, bool) {
	e.layoutIfNeeded()
	return e.vimHostForLeaf(e.leafAt(off))
}

func (e *Editor) vimHostForLeaf(l *leaf) (VimHost, bool) {
	if l == nil || !e.pictureBlock(l) {
		return nil, false
	}
	obj, slot, picture, ok := e.pictureGeometry(l)
	if !ok {
		return nil, false
	}
	return &imageVimHost{
		e:          e,
		leaf:       l,
		obj:        obj,
		slot:       slot,
		picture:    picture,
		lineHeight: max(e.lk.size*e.lk.lh, 1),
	}, true
}

// vimClock is the animation clock. It follows the frame's time when tests
// advance that clock, and the wall clock otherwise, so either way an animation
// can be sampled across frames.
func (e *Editor) vimClock() time.Time {
	now := time.Now()
	if e.frameClock.After(now) {
		return e.frameClock
	}
	return now
}

// vimBlockWalkActive says the cursor can visit a block's stops: Vim's Normal
// mode, where j/k are motion rather than typing.
func (e *Editor) vimBlockWalkActive() bool {
	return e.Keymap() == "vim" && e.vimController().Mode() != helix.ModeInsert
}

func (e *Editor) startVimImageEnter(lineStart int, now time.Time) {
	e.vimImageEnter = vimImageEnter{lineStart: lineStart, started: now, active: true}
	// Entering again takes the picture over from a restore in flight.
	e.vimImageExit.active = false
}

// beginVimImageExit starts the picture growing back after the cursor leaves
// its block. It begins at the entry progress the picture was drawn at, so a
// quick visit leaves it where it is and a settled one grows it all the way.
func (e *Editor) beginVimImageExit(lineStart int, now time.Time) {
	if e.vimImageExit.active {
		return
	}
	from, ok := e.vimImageEnterProgress(lineStart, now)
	if !ok {
		from = 1
	}
	if from < .01 {
		// The picture was never shrunk, so there is nothing to grow back.
		e.vimImageEnter.active = false
		return
	}
	e.vimImageExit = vimImageExit{lineStart: lineStart, started: now, from: from, active: true}
	e.vimImageEnter.active = false
}

// vimImageExitProgress is how shrunk the leaving picture still is, 1 down to 0:
// the entry ramp run backwards over the same duration.
func (e *Editor) vimImageExitProgress(lineStart int, now time.Time) (float32, bool) {
	s := e.vimImageExit
	if !s.active || s.lineStart != lineStart {
		return 0, false
	}
	p := float32(now.Sub(s.started)) / float32(vimImageEnterDuration)
	if p >= 1 {
		e.vimImageExit.active = false
		return 0, false
	}
	return s.from * (1 - easeOutCubic(max(p, 0))), true
}

// vimImageEnterProgress returns the entering progress of the block on screen.
// It stays at 1 once the ramp ends; the block is still entered.
func (e *Editor) vimImageEnterProgress(lineStart int, now time.Time) (float32, bool) {
	s := e.vimImageEnter
	if !s.active || s.lineStart != lineStart {
		return 0, false
	}
	p := float32(now.Sub(s.started)) / float32(vimImageEnterDuration)
	return min(max(p, 0), 1), true
}

// beginVimBlockSlide starts the caret's exit slide from one document row to
// another. The scroll target is computed separately from the static caret, so
// the scroll reveals the destination once while the caret travels there.
func (e *Editor) beginVimBlockSlide(fromY, toY float32, now time.Time) {
	if abs(fromY-toY) < 1 {
		e.vimBlockSlide.active = false
		return
	}
	e.vimBlockSlide = vimBlockSlide{started: now, fromY: fromY, toY: toY, active: true}
}

// vimSlideOffset is how far above its destination the caret still is. The
// scroll target is the static destination, so the caret alone carries the
// motion and the viewport does not chase it.
func (e *Editor) vimSlideOffset(now time.Time) (float32, bool) {
	s := e.vimBlockSlide
	if !s.active {
		return 0, false
	}
	p := float32(now.Sub(s.started)) / float32(vimBlockExitDuration)
	if p >= 1 {
		e.vimBlockSlide.active = false
		return 0, false
	}
	p = max(p, 0)
	return (s.fromY - s.toY) * (1 - easeOutCubic(p)), true
}

func (e *Editor) applyVimBlockSlide(r ui.Rect, now time.Time) ui.Rect {
	if offset, ok := e.vimSlideOffset(now); ok {
		r.Y += offset
	}
	return r
}

// syncVimBlockVisit re-reads the caret after the walk setting changed, so the
// choice takes effect on the open block without a reload or a caret move.
func (e *Editor) syncVimBlockVisit() {
	e.vimOneStop.active = false
	e.vimImageEnter.active = false
	e.vimBlockSlide.active = false
	if !e.vimBlockWalkActive() {
		return
	}
	l := e.leafAt(e.Caret())
	if l == nil || !e.pictureBlock(l) {
		return
	}
	now := e.vimClock()
	if e.opts.VimBlockWalk == VimWalkOneStop {
		e.vimOneStop = vimOneStop{lineStart: l.lineStart, active: true}
	} else if _, rows, ok := e.vimImageGeometry(l); ok {
		// Back in the lines walk, the open block starts on its first row
		// rather than on whatever source offset the caret held.
		e.vimImageRows.Enter(l.lineStart, rows, 1)
	}
	e.startVimImageEnter(l.lineStart, now)
}

// noteVimBlockCaret is the one place the block visit follows a caret move. It
// starts the entry ramp on the picture, moves the single stop, and starts the
// exit slide before clearing the block the cursor just left.
func (e *Editor) noteVimBlockCaret(prev int) {
	cur := e.Caret()
	if cur == prev {
		return
	}
	if !e.vimBlockWalkActive() {
		e.vimOneStop.active = false
		e.vimImageEnter.active = false
		return
	}
	curLeaf := e.leafAt(cur)
	inPicture := curLeaf != nil && e.pictureBlock(curLeaf)
	now := e.vimClock()
	if e.opts.VimBlockWalk == VimWalkOneStop {
		if e.vimOneStop.active && (!inPicture || e.vimOneStop.lineStart != curLeaf.lineStart) {
			if from, ok := e.vimOneStopCaretRectAt(e.vimOneStop.lineStart); ok {
				if to, ok := e.caretRectStatic(cur); ok {
					e.beginVimBlockSlide(from.Y, to.Y, now)
				}
			}
			// The stop was drawn entered, so the picture grows back rather
			// than snapping to full size.
			e.beginVimImageExit(e.vimOneStop.lineStart, now)
			e.vimOneStop.active = false
		}
		if inPicture && (!e.vimOneStop.active || e.vimOneStop.lineStart != curLeaf.lineStart) {
			e.vimOneStop = vimOneStop{lineStart: curLeaf.lineStart, active: true}
			e.startVimImageEnter(curLeaf.lineStart, now)
		}
	} else {
		prevLeaf := e.leafAt(prev)
		wasInPicture := prevLeaf != nil && e.pictureBlock(prevLeaf)
		if inPicture && !wasInPicture {
			e.startVimImageEnter(curLeaf.lineStart, now)
		}
	}
	if !inPicture {
		e.vimImageEnter.active = false
	}
}

// vimOneStopCaretRectAt returns the caret on the slot's first virtual line for
// the block starting at lineStart, if it still draws a slot.
func (e *Editor) vimOneStopCaretRectAt(lineStart int) (ui.Rect, bool) {
	l := e.leafAt(lineStart)
	if l == nil {
		return ui.Rect{}, false
	}
	return e.vimOneStopCaretRect(l)
}

func (e *Editor) vimOneStopCaretRect(l *leaf) (ui.Rect, bool) {
	if e.opts.VimBlockWalk != VimWalkOneStop || !e.vimOneStop.active || l == nil || e.vimOneStop.lineStart != l.lineStart {
		return ui.Rect{}, false
	}
	if !e.vimBlockWalkActive() {
		return ui.Rect{}, false
	}
	_, slot, _, ok := e.pictureGeometry(l)
	if !ok {
		return ui.Rect{}, false
	}
	lineHeight := max(e.lk.size*e.lk.lh, 1)
	return ui.Rect{X: slot.X, Y: slot.Y, W: 1, H: min(lineHeight, slot.H)}, true
}

// vimImageAnimation returns how to draw a picture block that Vim is walking or
// has just left: the entry progress, or the restore's progress while the
// picture grows back.
func (e *Editor) vimImageAnimation(l *leaf, now time.Time) (line int, t float32, ok bool) {
	if line, t, entered := e.vimImagePresentation(l, now); entered {
		return line, t, true
	}
	if l == nil {
		return 0, 0, false
	}
	if t, exiting := e.vimImageExitProgress(l.lineStart, now); exiting {
		return 0, t, true
	}
	return 0, 0, false
}

// vimImagePresentation returns where the picture block starts and the progress
// of its entry, whichever strategy is walking it.
func (e *Editor) vimImagePresentation(l *leaf, now time.Time) (line int, t float32, ok bool) {
	if !e.vimBlockWalkActive() {
		return 0, 0, false
	}
	if e.opts.VimBlockWalk == VimWalkLines {
		state, active := e.vimImageRows.State()
		if !active || l == nil || state.LineStart != l.lineStart {
			return 0, 0, false
		}
		line = state.Row
	} else if e.opts.VimBlockWalk == VimWalkOneStop {
		if !e.vimOneStop.active || l == nil || e.vimOneStop.lineStart != l.lineStart {
			return 0, 0, false
		}
	} else {
		return 0, 0, false
	}
	t, _ = e.vimImageEnterProgress(l.lineStart, now)
	return line, t, true
}

// vimSlideActive reports whether the caret is still travelling after a block.
func (e *Editor) vimSlideActive(now time.Time) bool {
	_, ok := e.vimSlideOffset(now)
	return ok
}

// paintImageVimHost draws the entered picture inside its unchanged slot. The
// picture shrinks with its aspect ratio and settles below the first virtual
// line; the slot's own box is not touched, so no other block moves. Its box is
// a document box, like the slot it shrinks in, and the painter moves it once.
func (e *Editor) paintImageVimHost(p *ui.Painter, h *imageVimHost, line int, t float32) {
	doc, eased := h.rectAt(t)
	e.paintObjectWithPanel(p, h.obj, e.painterBox(doc), false)
	if h.obj.imagePath != "" {
		e.imageHits = append(e.imageHits, imageHit{obj: h.obj, box: doc, leaf: h.leaf})
	}
	if t < 1 || eased < 1 {
		p.AnimationFrameRate(60)
	}
}
