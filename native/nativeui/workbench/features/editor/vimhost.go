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

// pictureEnter is why a picture block is entered. Both reasons show the same
// thing — the block's own Markdown on the first line of its slot, the picture
// shrunk below it — because the block's Markdown is the only text it has.
type pictureEnter uint8

const (
	// enteredForVim is Vim's way in: the cursor walks the block's stops and
	// stands on its Markdown line.
	enteredForVim pictureEnter = iota
	// enteredForSource is the source action's way in: the caret goes to the
	// Markdown line and types there.
	enteredForSource
)

// vimImageEnter is the transient entry of one picture block. Vim enters it for
// the lines the block yields and the source action enters it for its Markdown:
// one state, one slot, one entering ramp. The field keeps its name because the
// picture's Vim walk owned it first; the reason says which way in it was.
type vimImageEnter struct {
	lineStart int
	reason    pictureEnter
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

// scaleAt is the picture's scale at t. Ease-out cubic reaches most of the way
// early: at half the time the picture is already 87.5% of the way to its
// shrunk size, which reads as the page yielding rather than a linear zoom.
// An entered picture always gives its first line up: that line is the block's
// Markdown, and a picture too short to leave one leaves none of itself.
func (h *imageVimHost) scaleAt(t float32) float32 {
	target := max(1-h.lineHeight/max(h.slot.H, 1), 0)
	return 1 + (target-1)*easeOutCubic(t)
}

// rectAt returns the picture's box at t and the eased progress that places it
// below the freed first line.
func (h *imageVimHost) rectAt(t float32) (ui.Rect, float32) {
	eased := easeOutCubic(t)
	scale := h.scaleAt(t)
	w, height := h.picture.W*scale, h.picture.H*scale
	if w < 1 || height < 1 {
		// The line takes the slot whole: there is no room left for the
		// picture, and it is not painted over the text it opened.
		return ui.Rect{}, 0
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

// pictureEntryOffset is where a Vim entry lands: the first column of the
// picture's alt text, right after `![`. That is inside the node, so a keystroke
// there cannot break the tag, and the caret reads as a text caret inside the
// line instead of a bar standing on the slot's left edge. A source too short to
// hold those two characters falls back to the block's first column.
func pictureEntryOffset(l *leaf) int {
	if l == nil {
		return 0
	}
	if at := l.start + 2; at <= l.end {
		return at
	}
	return l.start
}

// enterPicture enters a picture block for one of the two reasons. Both show
// the block's Markdown on the first line of its slot, with the picture shrunk
// below it; the reason only decides how the caret arrives. Vim's way in leaves
// the mode alone: it is walking in Normal and stands on the line. The source
// action's way in puts the caret on the line and types.
//
// land moves a Vim entry's caret into the alt text. A walk from another line
// lands there; a vertical move that is extending a selection does not, because
// collapsing the selection onto the entry would lose what it was growing.
func (e *Editor) enterPicture(l *leaf, reason pictureEnter, now time.Time, land bool) {
	if l == nil || !e.pictureBlock(l) {
		return
	}
	e.vimImageEnter = vimImageEnter{lineStart: l.lineStart, reason: reason, started: now, active: true}
	// Entering again takes the picture over from a restore in flight.
	e.vimImageExit.active = false
	// The block now shows its Markdown line instead of the picture alone.
	e.leavesLaid = false
	if reason == enteredForSource {
		// The control's way in is the text. The caret goes into the alt text,
		// which is the part of the tag a first keystroke cannot break: typing
		// beside the tag would stop the block being a picture and take the line
		// away under the typist.
		at := min(l.start+2, l.end)
		e.setSessionSelection(at, at)
		if e.Keymap() == "vim" || e.Keymap() == "helix" {
			e.modalSetMode(helix.ModeInsert)
		}
		e.blinkStart = time.Now()
		return
	}
	if land {
		// Vim's way in is a convenience landing spot, not a mode of its own:
		// the caret is ordinary text inside the line, and 0, ^ and $ still go
		// where they always do from it.
		at := pictureEntryOffset(l)
		e.setSessionSelection(at, at)
		e.wantReveal = true
		e.blinkStart = time.Now()
	}
}

// beginVimImageExit starts the picture growing back after the cursor leaves
// its block, and puts the block's Markdown away. It begins at the entry
// progress the picture was drawn at, so a quick visit leaves it where it is
// and a settled one grows it all the way.
func (e *Editor) beginVimImageExit(lineStart int, now time.Time) {
	from, ok := e.vimImageEnterProgress(lineStart, now)
	if !ok {
		from = 1
	}
	if e.vimImageExit.active {
		return
	}
	if from < .01 {
		// The picture was never shrunk, so there is nothing to grow back.
		e.vimImageEnter.active = false
		return
	}
	e.vimImageExit = vimImageExit{lineStart: lineStart, started: now, from: from, active: true}
	e.vimImageEnter.active = false
	// The block draws its picture alone again, under the restore.
	e.leavesLaid = false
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

// pictureEnterProgress is how far the entered block's ramp has come, whichever
// way in it was entered.
func (e *Editor) pictureEnterProgress(now time.Time) (float32, bool) {
	s := e.vimImageEnter
	if !s.active {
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
	// The walk setting is not a walk in: the caret stays where it was.
	e.enterPicture(l, enteredForVim, now, false)
}

// noteVimBlockCaret is the one place the block visit follows a caret move. It
// enters the picture, moves the single stop, and starts the exit slide before
// clearing the block the cursor just left. extend says the move is growing a
// selection, whose caret must not be pulled into the alt text.
func (e *Editor) noteVimBlockCaret(prev int, extend bool) {
	cur := e.Caret()
	if cur == prev {
		return
	}
	if !e.vimBlockWalkActive() {
		// Not a modal walk: the entered block, if any, is the source
		// action's and is closed by the selection leaving it.
		e.vimOneStop.active = false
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
			e.enterPicture(curLeaf, enteredForVim, now, !extend)
		}
	} else {
		prevLeaf := e.leafAt(prev)
		wasInPicture := prevLeaf != nil && e.pictureBlock(prevLeaf)
		if inPicture && !wasInPicture {
			e.enterPicture(curLeaf, enteredForVim, now, !extend)
		}
	}
	if !inPicture {
		e.vimImageEnter.active = false
	}
}

// vimOneStopCaretRectAt returns the caret standing on the block's Markdown
// line, if the block still draws a slot. The single stop is that line now: the
// block's only text is the text the picture was written as.
func (e *Editor) vimOneStopCaretRectAt(lineStart int) (ui.Rect, bool) {
	if e.opts.VimBlockWalk != VimWalkOneStop || !e.vimOneStop.active || e.vimOneStop.lineStart != lineStart {
		return ui.Rect{}, false
	}
	if !e.vimBlockWalkActive() {
		return ui.Rect{}, false
	}
	return e.caretRectStatic(lineStart)
}

// vimImageAnimation returns how to draw a picture block that has just been
// left: the restore's progress while the picture grows back. An entered block
// draws its Markdown line through the ordinary view instead (see
// paintPictureEnteredPicture).
func (e *Editor) vimImageAnimation(l *leaf, now time.Time) (line int, t float32, ok bool) {
	if l == nil {
		return 0, 0, false
	}
	if t, exiting := e.vimImageExitProgress(l.lineStart, now); exiting {
		return 0, t, true
	}
	return 0, 0, false
}

// vimSlideActive reports whether the caret is still travelling after a block.
func (e *Editor) vimSlideActive(now time.Time) bool {
	_, ok := e.vimSlideOffset(now)
	return ok
}

// paintImageVimHost draws a picture block that is growing back after being
// entered, at the restore's progress. The slot's own box is not touched, so no
// other block moves. Its box is a document box, like the slot it grows in, and
// the painter moves it once.
func (e *Editor) paintImageVimHost(p *ui.Painter, h *imageVimHost, line int, t float32) {
	doc, eased := h.rectAt(t)
	if doc.W < 1 || doc.H < 1 {
		return
	}
	e.paintObjectWithPanel(p, h.obj, e.painterBox(doc), false)
	if h.obj.imagePath != "" {
		e.imageHits = append(e.imageHits, imageHit{obj: h.obj, box: doc, leaf: h.leaf})
	}
	if t < 1 || eased < 1 {
		p.AnimationFrameRate(60)
	}
}
