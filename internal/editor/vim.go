package editor

import (
	"github.com/egoist/mygo/ui"
	tablemodel "github.com/wheregrassdreams/tarn/editor/core/markdown/table"
	textengine "github.com/wheregrassdreams/tarn/editor/core/text"
	helix "github.com/wheregrassdreams/tarn/editor/core/text/helix"
	"github.com/wheregrassdreams/tarn/editor/core/text/input"
	"github.com/wheregrassdreams/tarn/editor/core/text/layout"
	"github.com/wheregrassdreams/tarn/editor/core/text/navigation"
	textvim "github.com/wheregrassdreams/tarn/editor/core/text/vim"
	tableui "github.com/wheregrassdreams/tarn/internal/editor/blocks/table"
	"github.com/wheregrassdreams/tarn/internal/editor/inputadapter"
	"strings"
	"time"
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
func (e *Editor) enterPicture(l *leaf, reason pictureEnter, now time.Time) {
	if l == nil || !e.pictureBlock(l) {
		return
	}
	e.vimImageEnter = vimImageEnter{lineStart: l.lineStart, reason: reason, started: now, active: true}
	// Entering again takes the picture over from a restore in flight.
	e.vimImageExit.active = false
	// The block now shows its Markdown line instead of the picture alone.
	e.leavesLaid = false
	if reason != enteredForSource {
		return
	}
	// The control's way in is the text. The caret goes into the alt text,
	// which is the part of the tag a first keystroke cannot break: typing
	// beside the tag would stop the block being a picture and take the line
	// away under the typist.
	at := min(l.start+2, l.end)
	e.setSessionSelection(at, at)
	if e.Keymap() == "vim" || e.Keymap() == "helix" {
		e.modalSetMode(helix.ModeInsert)
	}
}

// landPictureEntry moves a Vim entry's caret into the picture's alt text. It is
// a convenience landing spot, not a mode of its own: the caret is ordinary text
// inside the line, and 0, ^ and $ still go where they always do from it.
func (e *Editor) landPictureEntry(l *leaf) {
	if l == nil || !e.pictureBlock(l) {
		return
	}
	at := pictureEntryOffset(l)
	e.setSessionSelection(at, at)
	e.wantReveal = true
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
	e.enterPicture(l, enteredForVim, now)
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
			e.enterPicture(curLeaf, enteredForVim, now)
			if !extend {
				e.landPictureEntry(curLeaf)
			}
		}
	} else {
		prevLeaf := e.leafAt(prev)
		wasInPicture := prevLeaf != nil && e.pictureBlock(prevLeaf)
		if inPicture && !wasInPicture {
			e.enterPicture(curLeaf, enteredForVim, now)
			if !extend {
				e.landPictureEntry(curLeaf)
			}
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

// modalKeymap is the keymap-state surface the editor's UI policy uses. Vim
// runs on the session engine's keymap; Helix still runs on the host
// controller. Callers ask for one interface and never select a backend.
type modalKeymap interface {
	Mode() helix.Mode
	View() helix.ViewState
	AcceptsText() bool
	SetMode(helix.Mode)
	SetTextVisualActive(bool)
	SetLinewise(bool)
	SetPending(string, time.Time)
	ClearPending()
	ResetSequence()
	Sequence() helix.Sequence
	SetCount(int)
	SetOperatorCount(int)
	SetSearching(direction int, query string, caret, anchor int, inclusive, linewise bool)
	UpdateSearchQuery(string)
	EndSearch()
	SetLastSearch(string, int)
	SetAwaitingCharacter(direction int, till bool, count int)
	ClearAwaitingCharacter()
	SetAwaitingReplacement(int)
	ClearAwaitingReplacement()
	SetLastFind(character string, direction int, till bool)
	SetTextRegister(value string, linewise bool)
	SetBlockRegister(rows []string)
	SetTableRegister()
	ClearRegister()
}

func (e *Editor) legacyVimController() *helix.Controller {
	if e.vimState == nil {
		e.vimState = helix.New()
		e.vimState.SetKeymap(e.keymapName)
	}
	return e.vimState
}

// vimController selects the backend once per call: Vim grammar and state live
// in the session engine, Helix remains on the host controller until it has an
// engine of its own.
func (e *Editor) vimController() modalKeymap {
	if e.keymapName == "vim" {
		return engineKeymap{e}
	}
	return hostKeymap{e.legacyVimController()}
}

func engineMode(mode helix.Mode) textvim.Mode {
	switch mode {
	case helix.ModeInsert:
		return textvim.Insert
	case helix.ModeVisual, helix.ModeSelect, helix.ModeBlockVisual:
		return textvim.Visual
	default:
		return textvim.Normal
	}
}

func hostMode(mode textvim.Mode) helix.Mode {
	switch mode {
	case textvim.Insert:
		return helix.ModeInsert
	case textvim.Visual:
		return helix.ModeVisual
	case textvim.LineVisual:
		return helix.ModeVisual
	default:
		return helix.ModeNormal
	}
}

// engineKeymap is the Vim backend: all grammar, counts, registers and search
// state belong to Session's keymap.
type engineKeymap struct{ e *Editor }

func (m engineKeymap) Mode() helix.Mode {
	if m.e.vimModeOverride != "" {
		return m.e.vimModeOverride
	}
	return hostMode(m.e.Session.VimKeymap().CurrentMode())
}

func (m engineKeymap) View() helix.ViewState {
	e := m.e
	state := e.Session.VimKeymap().View()
	pending := state.Pending
	if state.Searching {
		pending = ""
	}
	registerKind := helix.RegisterNone
	switch state.RegisterKind {
	case textvim.RegisterText:
		registerKind = helix.RegisterText
	case textvim.RegisterBlock:
		registerKind = helix.RegisterBlock
	case textvim.RegisterTable:
		registerKind = helix.RegisterTable
	}
	return helix.ViewState{
		Keymap: state.Keymap, Mode: m.Mode(), Pending: pending,
		Count: state.Count, OperatorCount: state.OperatorCount, Linewise: state.Linewise,
		Searching: state.Searching, SearchDirection: state.SearchDirection, SearchQuery: state.SearchQuery,
		SearchStartCaret: int(state.SearchStartCaret), SearchStartAnchor: int(state.SearchStartAnchor),
		SearchStartInclusive: state.SearchStartInclusive, SearchStartLinewise: state.SearchStartLinewise,
		LastSearch: state.LastSearch, LastSearchDirection: state.LastSearchDirection,
		AwaitingCharacter: state.AwaitingCharacter, AwaitingTill: state.AwaitingTill,
		AwaitingReplacement: state.AwaitingReplacement, CharacterCount: state.CharacterCount,
		PrefixStartedAt: state.PrefixStartedAt, Register: state.Register, RegisterValid: state.RegisterValid,
		RegisterLine: state.RegisterLine, RegisterBlock: append([]string(nil), e.modal.registerBlock...),
		RegisterKind: registerKind, VimTextVisualActive: state.VimTextVisualActive,
		FindCharacter: state.FindCharacter, FindDirection: state.FindDirection,
		FindTill: state.FindTill, FindValid: state.FindValid,
	}
}

func (m engineKeymap) AcceptsText() bool { return m.e.Session.VimKeymap().AcceptsText() }

func (m engineKeymap) SetMode(mode helix.Mode) {
	e := m.e
	e.vimModeOverride = ""
	if mode == helix.ModeSelect || mode == helix.ModeBlockVisual {
		e.vimModeOverride = mode
		e.Session.VimKeymap().SetMode(textvim.Normal)
		return
	}
	e.Session.VimKeymap().SetMode(engineMode(mode))
}

func (m engineKeymap) SetTextVisualActive(active bool) {
	m.e.Session.VimKeymap().SetTextVisualActive(active)
}
func (m engineKeymap) SetLinewise(linewise bool) {
	m.e.Session.VimKeymap().SetLinewise(linewise)
}
func (m engineKeymap) SetPending(prefix string, started time.Time) {
	m.e.Session.VimKeymap().SetPending(prefix, started)
}
func (m engineKeymap) ClearPending()  { m.e.Session.VimKeymap().ClearPending() }
func (m engineKeymap) ResetSequence() { m.e.Session.VimKeymap().ResetSequence() }

func (m engineKeymap) Sequence() helix.Sequence {
	s := m.e.Session.VimKeymap().Sequence()
	return helix.Sequence{Count: s.Count, OperatorCount: s.OperatorCount, Pending: s.Pending, Linewise: s.Linewise}
}

func (m engineKeymap) SetCount(count int)         { m.e.Session.VimKeymap().SetCount(count) }
func (m engineKeymap) SetOperatorCount(count int) { m.e.Session.VimKeymap().SetOperatorCount(count) }

func (m engineKeymap) SetSearching(direction int, query string, caret, anchor int, inclusive, linewise bool) {
	m.e.Session.VimKeymap().SetSearching(direction, query, textengine.Offset(caret), textengine.Offset(anchor), inclusive, linewise)
}
func (m engineKeymap) UpdateSearchQuery(query string) {
	m.e.Session.VimKeymap().UpdateSearchQuery(query)
}
func (m engineKeymap) EndSearch() { m.e.Session.VimKeymap().EndSearch() }
func (m engineKeymap) SetLastSearch(query string, direction int) {
	m.e.Session.VimKeymap().SetLastSearch(query, direction)
}
func (m engineKeymap) SetAwaitingCharacter(direction int, till bool, count int) {
	m.e.Session.VimKeymap().SetAwaitingCharacter(direction, till, count)
}
func (m engineKeymap) ClearAwaitingCharacter() { m.e.Session.VimKeymap().ClearAwaitingCharacter() }
func (m engineKeymap) SetAwaitingReplacement(count int) {
	m.e.Session.VimKeymap().SetAwaitingReplacement(count)
}
func (m engineKeymap) ClearAwaitingReplacement() { m.e.Session.VimKeymap().ClearAwaitingReplacement() }
func (m engineKeymap) SetLastFind(character string, direction int, till bool) {
	m.e.Session.VimKeymap().SetLastFind(character, direction, till)
}
func (m engineKeymap) SetTextRegister(value string, linewise bool) {
	m.e.Session.VimKeymap().SetTextRegister(value, linewise)
}
func (m engineKeymap) SetBlockRegister(rows []string) {
	m.e.modal.registerBlock = append([]string(nil), rows...)
	m.e.Session.VimKeymap().SetHostRegister(textvim.RegisterBlock)
}
func (m engineKeymap) SetTableRegister() {
	m.e.modal.registerBlock = nil
	m.e.Session.VimKeymap().SetHostRegister(textvim.RegisterTable)
}
func (m engineKeymap) ClearRegister() {
	m.e.modal.registerBlock = nil
	m.e.Session.VimKeymap().ClearRegister()
}

// hostKeymap is the legacy Helix backend. It is a straight delegation: the
// controller already owns its own grammar and state.
type hostKeymap struct{ c *helix.Controller }

func (m hostKeymap) Mode() helix.Mode                 { return m.c.Mode() }
func (m hostKeymap) View() helix.ViewState            { return m.c.View() }
func (m hostKeymap) AcceptsText() bool                { return m.c.AcceptsText() }
func (m hostKeymap) SetMode(mode helix.Mode)          { m.c.SetMode(mode) }
func (m hostKeymap) SetTextVisualActive(a bool)       { m.c.SetTextVisualActive(a) }
func (m hostKeymap) SetLinewise(v bool)               { m.c.SetLinewise(v) }
func (m hostKeymap) SetPending(p string, t time.Time) { m.c.SetPending(p, t) }
func (m hostKeymap) ClearPending()                    { m.c.ClearPending() }
func (m hostKeymap) ResetSequence()                   { m.c.ResetSequence() }
func (m hostKeymap) Sequence() helix.Sequence         { return m.c.Sequence() }
func (m hostKeymap) SetCount(n int)                   { m.c.SetCount(n) }
func (m hostKeymap) SetOperatorCount(n int)           { m.c.SetOperatorCount(n) }
func (m hostKeymap) SetSearching(direction int, query string, caret, anchor int, inclusive, linewise bool) {
	m.c.SetSearching(direction, query, caret, anchor, inclusive, linewise)
}
func (m hostKeymap) UpdateSearchQuery(query string) { m.c.UpdateSearchQuery(query) }
func (m hostKeymap) EndSearch()                     { m.c.EndSearch() }
func (m hostKeymap) SetLastSearch(query string, direction int) {
	m.c.SetLastSearch(query, direction)
}
func (m hostKeymap) SetAwaitingCharacter(direction int, till bool, count int) {
	m.c.SetAwaitingCharacter(direction, till, count)
}
func (m hostKeymap) ClearAwaitingCharacter()      { m.c.ClearAwaitingCharacter() }
func (m hostKeymap) SetAwaitingReplacement(n int) { m.c.SetAwaitingReplacement(n) }
func (m hostKeymap) ClearAwaitingReplacement()    { m.c.ClearAwaitingReplacement() }
func (m hostKeymap) SetLastFind(character string, direction int, till bool) {
	m.c.SetLastFind(character, direction, till)
}
func (m hostKeymap) SetTextRegister(value string, linewise bool) {
	m.c.SetTextRegister(value, linewise)
}
func (m hostKeymap) SetBlockRegister(rows []string) { m.c.SetBlockRegister(rows) }
func (m hostKeymap) SetTableRegister()              { m.c.SetTableRegister() }
func (m hostKeymap) ClearRegister()                 { m.c.ClearRegister() }

// VimViewState returns a detached snapshot for UI labels and prompts.
func (e *Editor) VimViewState() helix.ViewState {
	return e.vimController().View()
}

func (e *Editor) DispatchVimCommand(command helix.Command) {
	visual := e.vimController().Mode() == helix.ModeVisual || e.vimController().Mode() == helix.ModeSelect || e.vimController().Mode() == helix.ModeBlockVisual
	switch command.Kind {
	case helix.CommandFirstLine:
		// The first line the reader can see is the body's first line; gg must
		// not put the caret inside a frontmatter the page has hidden.
		off := e.firstStop()
		for line := 1; line < max(1, command.Count); line++ {
			_, end := e.modalLine(off)
			if end >= len(e.Source()) {
				break
			}
			off = end + 1
		}
		e.nativeSetCaret(off, visual)
		// gg is an explicit return to the first line: reveal the top even
		// when the caret was already resting there.
		e.armFirstLineReveal()
	case helix.CommandVertical:
		for range max(1, command.Count) {
			e.nativeVertical(command.Direction, visual)
		}
	}
}

func (e *Editor) SetKeymap(s string) {
	if s != "vim" && s != "helix" {
		s = "default"
	}
	if e.keymapName == s {
		return
	}
	e.feedbackState.CancelCursor()
	e.smoothCursorNavigation = false
	e.clearVimImageRow()
	e.clearVimSearchHighlights()
	e.feedbackState.CancelYankFlash()
	e.finishBlockInput()
	e.keymapName = s
	e.vimModeOverride = ""
	if s == "vim" {
		e.Session.ResetVim()
		e.vimState = nil
	} else {
		controller := helix.New()
		controller.SetKeymap(s)
		e.vimState = controller
	}
	e.modal = modalState{}
	e.block, e.blockInput = nil, nil
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	e.breakCoalescing()
	e.invalidate()
}
func (e *Editor) Keymap() string {
	return e.keymapName
}
func (e *Editor) ModeLabel() string {
	return e.VimViewState().ModeLabel()
}

// ModalAcceptsText must guard all native composition/replacement entry points.
func (e *Editor) ModalAcceptsText() bool { return e.vimController().AcceptsText() }

type editorVimCommandLineHost struct{ editor *Editor }

func (h editorVimCommandLineHost) VimViewState() helix.ViewState {
	return h.editor.VimViewState()
}

func (h editorVimCommandLineHost) CommandLineInset() float32 { return h.editor.colX }

func (h editorVimCommandLineHost) SetSearchInputFocused(focused bool) {
	h.editor.modal.searchInputFocused = focused
}

func (h editorVimCommandLineHost) UpdateSearchQuery(query string) {
	h.editor.vimController().UpdateSearchQuery(query)
	h.editor.modalRefreshSearchPreview()
}

func (h editorVimCommandLineHost) SubmitSearch() {
	h.editor.ApplyOperation(input.Operation{Kind: input.OperationSubmitSearch})
}

func (h editorVimCommandLineHost) CancelSearch() {
	h.editor.ApplyOperation(input.Operation{Kind: input.OperationCancelSearch})
}

func (e *Editor) modalCommandLineView() {
	inputadapter.ModalCommandLineViewWith(editorVimCommandLineHost{editor: e}, e.opts.Text)
}
func (e *Editor) modalKeyEvent(event input.KeyEvent) bool {
	k, m := event.Key, event.Modifiers
	if e.Keymap() == "default" || m&input.ModCommand != 0 {
		return false
	}
	if e.vimController().View().Searching {
		switch k {
		case input.KeyEscape:
			e.ApplyOperation(input.Operation{Kind: input.OperationCancelSearch})
			return true
		case input.KeyEnter:
			e.ApplyOperation(input.Operation{Kind: input.OperationSubmitSearch})
			return true
		case input.KeyBackspace:
			e.modalSearchBackspace()
			return true
		default:
			if m&(input.ModAlt|input.ModCtrl) != 0 {
				return true
			}
		}
	}
	if k == input.KeyR && m == input.ModCtrl {
		e.Redo()
		e.modalSetMode(helix.ModeNormal)
		e.vimController().SetLinewise(false)
		e.setSessionInclusive(false)
		e.setSessionLinewise(false)
		e.setSessionAnchor(e.Caret())
		return true
	}
	if k == input.KeyV && m == input.ModCtrl {
		e.setSessionHead(e.selectionFocus())
		if t, row, col, ok := e.tableRegionAtCaret(); ok {
			e.tableBridge = nil
			_, _ = e.tableUI().Dispatch(tableui.Action{Kind: tableui.ResetNavigation})
			e.modalSetMode(helix.ModeBlockVisual)
			e.tableSelectionMode = helix.ModeBlockVisual
			e.vimController().SetLinewise(false)
			e.vimController().ClearPending()
			e.vimController().SetCount(0)
			e.setSessionAnchor(e.Caret())
			e.block = nil
			_, _ = e.tableUI().Dispatch(tableui.Action{
				Kind: tableui.SelectCell, LineStart: t.lineStart,
				Anchor: tablemodel.Cell{Row: row, Col: col}, Focus: tablemodel.Cell{Row: row, Col: col},
			})
			e.setSessionInclusive(false)
			e.setSessionLinewise(false)
			e.invalidate()
			return true
		}
		e.tableBridge = nil
		_, _ = e.tableUI().Dispatch(tableui.Action{Kind: tableui.ResetNavigation})
		e.modalSetMode(helix.ModeBlockVisual)
		e.block = nil
		e.startBlockSelection()
		e.vimController().SetLinewise(false)
		e.setSessionInclusive(false)
		e.setSessionLinewise(false)
		e.vimController().ClearPending()
		e.vimController().SetCount(0)
		e.setSessionAnchor(e.Caret())
		e.tableSelection = nil
		e.invalidate()
		return true
	}
	if k == input.KeyEscape {
		wasInsert := e.Keymap() == "vim" && e.vimController().Mode() == helix.ModeInsert
		if e.Keymap() == "vim" {
			intent, handled := e.Session.HandleVimKey(textengine.KeyEvent{Key: "Escape"})
			if handled && intent.Name != "" {
				if intent.Name == "vim.exit-insert" {
					// Let the keymap finalize its insert recipe, but keep caret
					// normalization in the host so it uses grapheme boundaries.
					intent.Count = 0
				}
				_, _ = e.Session.ExecuteVimIntent(intent)
			}
		}
		e.vimController().SetTextVisualActive(false)
		if e.vimHighlightsActive {
			e.clearVimSearchHighlights()
		}
		if e.editBatch != nil {
			e.commit(e.Caret(), e.Caret())
		}
		focus := e.selectionFocus()
		if wasInsert {
			inserted := e.previousGraphemeBoundary(focus)
			if focus > lineStartAt(e.Source(), focus) {
				focus = e.normalize(inserted, -1)
			}
		}
		e.setSessionHead(focus)
		if state, ok := e.vimImageRowState(); ok && e.Caret() != state.LineStart {
			e.clearVimImageRow()
		}
		_, _ = e.tableUI().Dispatch(tableui.Action{Kind: tableui.ResetNavigation})
		e.clearComposition()
		e.modalSetMode(helix.ModeNormal)
		e.setSessionInclusive(false)
		e.setSessionLinewise(false)
		e.vimController().ClearPending()
		e.vimController().ClearAwaitingCharacter()
		e.vimController().ClearAwaitingReplacement()
		e.vimController().ResetSequence()
		e.vimController().SetCount(0)
		e.vimController().SetOperatorCount(0)
		e.vimController().SetLinewise(false)
		e.clearTableSelectionSession()
		e.modal.blockInsert = nil
		e.block = nil
		e.blockInput = nil
		e.setSessionAnchor(e.Caret())
		e.breakCoalescing()
		return true
	}
	if e.blockInput != nil {
		switch k {
		case input.KeyBackspace:
			e.editBlockInputDelete(true)
			return true
		case input.KeyDelete:
			e.editBlockInputDelete(false)
			return true
		case input.KeyEnter:
			e.typeBlockInput("\n")
			return true
		case input.KeyTab:
			e.typeBlockInput("\t")
			return true
		}
		e.finishBlockInput()
	}
	if e.Keymap() == "vim" && e.vimController().Mode() == helix.ModeInsert {
		key := ""
		switch k {
		case input.KeyBackspace:
			key = "Backspace"
		case input.KeyDelete:
			key = "Delete"
		case input.KeyEnter:
			key = "Enter"
		case input.KeyTab:
			key = "Tab"
		}
		if key != "" {
			// Record the complete insert recipe in the engine. The host still
			// performs Enter/Tab/backspace semantics that depend on Markdown or
			// MyGo's structured rows.
			_, _ = e.Session.HandleVimKey(textengine.KeyEvent{Key: key})
			return false
		}
	}
	if e.ModalAcceptsText() {
		return false
	}
	if m&(input.ModAlt|input.ModCtrl) != 0 {
		return true
	}
	switch k {
	case input.KeyBackspace, input.KeyDelete, input.KeyEnter, input.KeyTab:
		return true
	}
	// Let printable keys reach the text callback (preserves case and keyboard layout).
	switch k {
	case input.KeyLeft:
		return e.modalText("h")
	case input.KeyRight:
		return e.modalText("l")
	case input.KeyUp:
		return e.modalText("k")
	case input.KeyDown:
		return e.modalText("j")
	}
	return false
}
func (e *Editor) modalLine(at int) (int, int) {
	return e.sourceLineRange(at)
}

func (e *Editor) modalHorizontal(direction int, extend bool) {
	wasNavigating := e.tableNavigating
	e.tableNavigating = true
	defer func() { e.tableNavigating = wasNavigating }()
	if e.moveTableCellRegion(0, direction) {
		return
	}
	if e.Keymap() == "vim" {
		e.ApplyOperation(input.Operation{
			Kind: input.OperationMoveHorizontal, Direction: direction,
			Extend: extend, WithinLine: true,
		})
		e.promoteVisualTextToCellRegion()
		return
	}
	e.nativeHorizontal(direction, extend)
	e.promoteVisualTextToCellRegion()
}

func (e *Editor) modalEmptyLineAt(off int) bool {
	u := e.unitAt(off)
	return u != nil && (u.kind == kBlank || u.kind == kPhantom)
}

func (e *Editor) modalApply(op editOperator, a, z int) {
	if a > z {
		a, z = z, a
	}
	registerLinewise := e.vimController().Sequence().Linewise || e.Session.Selection().Linewise
	e.setVimTextRegister(e.Source()[a:z], registerLinewise)
	e.vimController().SetLinewise(false)
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	e.setSessionSelection(a, z)
	if op == operatorYank {
		e.Copy()
		e.startVimYankFlash([]Range{{Start: a, End: z}})
		e.setSessionSelection(a, a)
		return
	}
	e.begin(stepEdit)
	e.replace(a, z, "")
	e.commit(a, a)
	if op == operatorChange {
		e.modalSetMode(helix.ModeInsert)
	}
}

func (e *Editor) setVimTextRegister(text string, linewise bool) {
	e.modal.registerTable = nil
	e.vimController().SetTextRegister(text, linewise)
}

func (e *Editor) setVimBlockRegister(rows []string) {
	e.modal.registerTable = nil
	e.vimController().SetBlockRegister(rows)
}

func (e *Editor) setVimTableRegister(reg *tablemodel.Register) {
	e.modal.registerTable = reg
	if reg != nil {
		e.vimController().SetTableRegister()
	} else {
		e.vimController().ClearRegister()
	}
}

func (e *Editor) putRegister(before bool, count int) bool {
	m := &e.modal
	register := e.vimController().View()
	if register.RegisterKind == helix.RegisterBlock && len(register.RegisterBlock) > 0 {
		e.pasteBlockRegister(register.RegisterBlock, before, count)
		return true
	}
	if m.registerTable != nil {
		for i := 0; i < count; i++ {
			if !e.pasteTableRegister(before) {
				return i > 0
			}
		}
		return true
	}
	if register.RegisterValid || register.Register != "" {
		at := e.Caret()
		value := strings.Repeat(register.Register, count)
		if register.RegisterLine {
			value = textvim.LinewiseRegisterPayload(register.Register, count)
			if before {
				at, _ = e.modalLine(at)
				value += "\n"
			} else {
				_, at = e.modalLine(at)
				if at < len(e.Source()) {
					at++
					value += "\n"
				} else {
					value = "\n" + value
				}
			}
		} else {
			_, lineEnd := e.modalLine(at)
			if at < lineEnd {
				at = e.nextGraphemeBoundary(at)
			}
		}
		e.begin(stepEdit)
		e.replace(at, at, value)
		e.commit(at, at)
		return true
	}
	e.setSessionAnchor(e.Caret())
	e.Paste(false)
	return true
}

func (e *Editor) modalStartSearch(dir int) {
	e.clearVimSearchHighlights()
	e.modalSetMode(helix.ModeNormal)
	e.vimController().SetSearching(dir, "", e.Caret(), e.Session.Selection().Anchor, e.Session.Selection().Inclusive, e.Session.Selection().Linewise)
	e.vimController().SetMode(helix.ModeNormal)
	e.breakCoalescing()
	e.invalidate()
}

func (e *Editor) modalCancelSearch() {
	state := e.vimController().View()
	e.vimController().EndSearch()
	e.modalSetMode(helix.ModeNormal)
	e.setSessionSelection(state.SearchStartAnchor, state.SearchStartCaret)
	e.setSessionSelectionMode(state.SearchStartInclusive, state.SearchStartLinewise)
	e.clearVimSearchHighlights()
	e.breakCoalescing()
	e.Focus()
	e.invalidate()
}

func (e *Editor) modalSearchBackspace() {
	if text := e.compositionText(); text != "" {
		e.setComposition(textvim.TrimLastGrapheme(text), ui.TextInputRange{Start: e.compositionSelection().Start, End: e.compositionSelection().End})
		e.invalidate()
		return
	}
	q := e.vimController().View().SearchQuery
	if q == "" {
		return
	}
	query := textvim.TrimLastGrapheme(q)
	e.vimController().UpdateSearchQuery(query)
	e.modalRefreshSearchPreview()
	e.invalidate()
}

func (e *Editor) modalSubmitSearch() {
	state := e.vimController().View()
	query := state.SearchQuery
	if query != "" {
		e.vimController().SetLastSearch(query, state.SearchDirection)
	} else {
		query = state.LastSearch
		if query != "" {
			e.vimController().SetLastSearch(query, state.SearchDirection)
		}
	}
	matchAt, matchFound := -1, false
	if query != "" {
		if at, ok := e.modalSearch(query, state.SearchDirection, 1, state.SearchStartCaret); ok {
			matchAt, matchFound = at, true
			e.nativeSetCaret(at, false)
			e.setSessionSelectionMode(false, false)
			e.modalSetMode(helix.ModeNormal)
		} else {
			e.setSessionSelection(state.SearchStartAnchor, state.SearchStartCaret)
			e.setSessionSelectionMode(state.SearchStartInclusive, state.SearchStartLinewise)
		}
		e.modalApplySearchHighlights(query, matchAt, matchFound)
	}
	e.vimController().EndSearch()
	e.modalSetMode(helix.ModeNormal)
	e.Focus()
	e.invalidate()
}

func (e *Editor) modalRepeatSearch(reverse bool, count int) {
	searchState := e.vimController().View()
	dir := searchState.LastSearchDirection
	if reverse {
		dir = -dir
	}
	if searchState.LastSearch == "" || dir == 0 {
		return
	}
	if at, ok := e.modalSearch(searchState.LastSearch, dir, count, e.Caret()); ok {
		e.nativeSetCaret(at, false)
		e.setSessionSelectionMode(false, false)
		e.modalSetMode(helix.ModeNormal)
		e.vimController().SetMode(helix.ModeNormal)
		e.modalApplySearchHighlights(searchState.LastSearch, at, true)
	}
}

func (e *Editor) modalSearchRanges(query string) []Range {
	matches := e.modalTextSearch().SearchRanges(query)
	out := make([]Range, len(matches))
	for i, match := range matches {
		out[i] = Range{Start: match.Start, End: match.End}
	}
	return out
}

func (e *Editor) modalTextSearch() navigation.TextSearch {
	// A hidden frontmatter is masked, not filtered: a match after it keeps its
	// real offset, and nothing can match inside it.
	return navigation.NewTextSearchWithBoundaries(e.searchSource(), e.graphemeEdges())
}

func (e *Editor) modalApplySearchHighlights(query string, at int, found bool) {
	ranges := e.modalSearchRanges(query)
	current := -1
	if found {
		for i, r := range ranges {
			if r.Start == at {
				current = i
				break
			}
		}
	}
	e.setVimSearchHighlights(ranges, current)
}

func (e *Editor) modalRefreshSearchPreview() {
	state := e.vimController().View()
	if !state.Searching {
		return
	}
	query := state.SearchQuery
	at, found := e.modalSearch(query, state.SearchDirection, 1, state.SearchStartCaret)
	e.modalApplySearchHighlights(query, at, found)
}

func (e *Editor) modalSearch(query string, dir, count, from int) (int, bool) {
	return e.modalTextSearch().Search(query, from, navigation.Direction(dir), count)
}

func (e *Editor) modalFind(char string, dir int, till bool, count int) (int, bool) {
	direction := navigation.Backward
	if dir > 0 {
		direction = navigation.Forward
	}
	return e.modalTextSearch().Find(char, e.Caret(), direction, till, count)
}

func (e *Editor) modalReplace(count int, replacement string) {
	replacement = textvim.FirstGrapheme(replacement)
	if replacement == "" {
		e.vimController().ClearPending()
		return
	}
	start := e.Caret()
	_, lineEnd := e.modalLine(start)
	if _, _, virtual := e.vimVirtualImageLineRange(); virtual {
		e.vimController().ClearPending()
		return
	}
	mode := e.vimController().Mode()
	visual := mode == helix.ModeVisual || mode == helix.ModeSelect
	if visual {
		start, _ = e.selection()
		_, lineEnd = e.modalLine(start)
	}
	end := start
	limit := max(1, count)
	if visual {
		_, end = e.selection()
		if e.Session.Selection().Inclusive && end < len(e.Source()) {
			end = e.nextGraphemeBoundary(end)
		}
		limit = 0
	}
	for i := 0; i < limit && end < lineEnd; i++ {
		next := e.nextGraphemeBoundary(end)
		if next <= end || next > lineEnd {
			break
		}
		// Keep table cell separators intact: replacing one would change the
		// document structure rather than replace a cell's text.
		if e.Source()[end:next] == "|" {
			break
		}
		end = next
	}
	if end == start {
		e.vimController().ClearPending()
		return
	}
	e.modalReplaceRange(start, end, replacement)
}

func (e *Editor) modalReplaceRange(start, end int, replacement string) {
	replacement = textvim.FirstGrapheme(replacement)
	if replacement == "" || start < 0 || end <= start || end > len(e.Source()) {
		e.vimController().ClearPending()
		return
	}
	lineStart, lineEnd := e.modalLine(start)
	if start < lineStart || end > lineEnd {
		e.vimController().ClearPending()
		return
	}
	if strings.Contains(e.Source()[start:end], "\n") || strings.Contains(e.Source()[start:end], "|") || replacement == "\n" || replacement == "|" {
		e.vimController().ClearPending()
		return
	}
	count := 0
	for p := start; p < end; p = e.nextGraphemeBoundary(p) {
		count++
	}
	value := strings.Repeat(replacement, count)
	e.begin(stepEdit)
	e.replace(start, end, value)
	e.commit(start, start+len(value)-len(replacement))
	e.modalSetMode(helix.ModeNormal)
	e.vimController().SetLinewise(false)
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	e.setSessionAnchor(e.Caret())
	e.vimController().ClearPending()
}

// The keymaps translate keys into these editor operations. Geometry, source
// ranges, and history remain owned by the editor rather than by a keymap.
func (e *Editor) nativeHorizontal(dir int, extend bool) {
	e.clearVimImageRow()
	if e.tableVisualLineActive() {
		e.moveTableVisualLineHorizontal(dir)
		return
	}
	e.hasGoal = false
	e.upstream = false
	e.moveHorizontal(dir, extend)
	if e.Session.Selection().Inclusive && e.tableSelection == nil {
		if off := e.snapGraphemeBoundary(e.Caret(), dir); off != e.Caret() {
			e.setCaret(off, extend)
		}
	}
	if e.block != nil && e.vimController().Mode() == helix.ModeBlockVisual {
		e.blockChanged()
	}
}

func (e *Editor) nativeVertical(dir int, extend bool) {
	if dir < 0 {
		// Going up: when the move ends on the first line, the next frame
		// eases the view back to the top the caret cannot reach into.
		defer e.armFirstLineReveal()
	}
	blockSelection := e.block != nil && e.vimController().Mode() == helix.ModeBlockVisual
	if blockSelection {
		defer func() {
			if e.hasGoal {
				e.blockChangedVertical(e.goalX)
			} else {
				e.blockChanged()
			}
		}()
	}
	e.layoutIfNeeded()
	from := e.unitAt(e.Caret())
	targetRow := -1
	if from != nil && from.table == nil {
		v := e.unitView(from, e.Caret())
		if v != nil && v.layout != nil && !v.empty {
			d, _ := v.disp.srcToDisp(e.Caret() - from.lineStart)
			row := lineOf(v.layout.Lines(), d, e.upstream) + dir
			if row >= 0 && row < len(v.layout.Lines()) {
				targetRow = row
			}
		}
	}
	e.vertical(dir, extend)
	if _, ok := e.vimImageRowState(); ok {
		return
	}
	// An entered picture's first line is one row that scrolls, not wraps:
	// there is no display row to refine X against. Its column is the entry's
	// landing in the alt text, which the refinement would pull back to the
	// column the move came from.
	if !extend {
		if l := e.unitAt(e.Caret()); l != nil && e.pictureEntered(l) {
			return
		}
	}
	if !e.hasGoal || dir == 0 {
		return
	}
	// Revealing source can reflow a soft-wrapped line. Keep the destination
	// display row fixed while refining X: following each candidate's new row
	// can walk back to the original line. If the reveal toggles between two
	// layouts, retain the last landing that actually belongs to the target row.
	e.layoutIfNeeded()
	u := e.unitAt(e.Caret())
	if u == nil || u.table != nil {
		return
	}
	v := e.unitView(u, e.Caret())
	if v == nil || v.layout == nil || v.empty {
		return
	}
	d, _ := v.disp.srcToDisp(e.Caret() - u.lineStart)
	row := lineOf(v.layout.Lines(), d, e.upstream)
	if u == from && targetRow >= 0 && targetRow < len(v.layout.Lines()) {
		row = targetRow
	}
	seen := map[int]bool{e.Caret(): true}
	for range 3 {
		if row >= len(v.layout.Lines()) {
			return // a reveal may have removed the last soft-wrapped row
		}
		ln := v.layout.Lines()[row]
		previous, upstream := e.Caret(), e.upstream
		d, _ := v.disp.srcToDisp(previous - u.lineStart)
		previousOnRow := lineOf(v.layout.Lines(), d, upstream) == row
		off := e.hitUnit(u, v, e.goalX, u.y+v.ty+ln.Rect.Y+ln.Rect.H/2)
		if off == e.Caret() {
			return
		}
		if seen[off] {
			e.upstream = upstream
			return
		}
		seen[off] = true
		e.setCaretKeepGoal(off, extend)
		e.layoutIfNeeded()
		v = e.unitView(u, e.Caret())
		d, ok := v.disp.srcToDisp(e.Caret() - u.lineStart)
		if previousOnRow && (!ok || lineOf(v.layout.Lines(), d, e.upstream) != row) {
			e.setCaretKeepGoal(previous, extend)
			e.upstream = upstream
			return
		}
	}
}

// nativePrepareInsert transfers a structural or text selection to one source
// caret before a text command starts an ordinary editing transaction.
func (e *Editor) nativePrepareInsert() int {
	e.clearVimImageRow()
	focus := e.selectionFocus()
	e.clearTableSelectionSession()
	e.setSessionSelection(focus, focus)
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	e.hasGoal = false
	e.upstream = false
	e.wantReveal = true
	e.invalidate()
	return focus
}

func (e *Editor) nativeSetCaret(off int, extend bool) {
	if e.tableVisualLineMode() && e.moveTableVisualLineCaret(off) {
		return
	}
	e.hasGoal = false
	e.upstream = false
	e.setCaret(off, extend)
}

func (e *Editor) sourceLineRange(off int) (int, int) {
	line := navigation.LineRange(e.Source(), off)
	return line.Start, line.End
}

func (e *Editor) nativeLineStart(off int, firstNonSpace bool) int {
	return navigation.LineStart(e.Source(), off, firstNonSpace)
}

func (e *Editor) nativeSelectLine(focus int) {
	if e.startTableVisualLine(focus) {
		return
	}
	e.setSessionSelection(focus, focus)
	e.setSessionInclusive(false)
	e.setSessionLinewise(true)
	e.finishNativeLineSelection()
}

func (e *Editor) finishNativeLineSelection() {
	e.hasGoal = false
	e.upstream = false
	e.wantReveal = true
	e.invalidate()
}

// nativeMoveLineSelection extends a linewise selection by source lines. Vim's
// V mode selects logical Markdown lines; ordinary j/k continue to use the
// displayed layout and its geometric column.
func (e *Editor) nativeMoveLineSelection(dir, count int) {
	if count < 1 {
		count = 1
	}
	if !e.tableVisualLineActive() && e.restoreTableVisualLineFromMixed(dir) {
		count--
		if count == 0 {
			return
		}
	}
	if e.tableVisualLineActive() {
		remaining := count
		for remaining > 0 && e.tableSelection != nil {
			t := e.tableSelectionLeaf()
			oldCaret := e.Caret()
			if !e.moveStructuralRow(dir, true) {
				break
			}
			if e.tableSelection != nil && t != nil {
				e.setSessionHead(e.tableVisualCaretAtRow(t, e.tableSelection.activeIndex(), oldCaret))
			}
			remaining--
		}
		if e.tableSelection != nil || remaining == 0 {
			if e.tableSelection == nil {
				e.setSessionLinewise(true)
			}
			return
		}
		e.setSessionLinewise(true)
		// A counted move can leave the table and continue through ordinary
		// source lines; the table structure itself was handled row by row.
		count = remaining
	}
	focus := e.Caret()
	for range count {
		_, z := e.sourceLineRange(focus)
		if dir > 0 {
			if z >= len(e.Source()) {
				break
			}
			focus = z + 1
		} else {
			a, _ := e.sourceLineRange(focus)
			if a == 0 {
				break
			}
			focus = a - 1
		}
		focus = e.nextVisibleSourceOffset(focus, dir)
	}
	targetStart, _ := e.sourceLineRange(focus)
	e.setSessionHead(targetStart)
	e.finishNativeLineSelection()
}

func (e *Editor) nativeLineRemainder() (int, int, bool) {
	line := navigation.LineRange(e.Source(), e.Caret())
	return e.Caret(), line.End, line.End > e.Caret()
}

func (e *Editor) nativeOpenLine(before bool) {
	line := navigation.LineRange(e.Source(), e.Caret())
	if before {
		e.begin(stepEdit)
		e.replace(line.Start, line.Start, "\n")
		e.commit(line.Start, line.Start)
	} else {
		e.begin(stepEdit)
		e.replace(line.End, line.End, "\n")
		e.commit(line.End+1, line.End+1)
	}
}

func (e *Editor) nativeSubstituteRange(count int, backwards bool) (int, int, bool) {
	if count < 1 {
		count = 1
	}
	a, z := e.Caret(), e.Caret()
	line := navigation.LineRange(e.Source(), e.Caret())
	for range count {
		if backwards {
			if a <= line.Start {
				break
			}
			a = e.step(a, -1, false)
		} else {
			if z >= line.End {
				break
			}
			z = e.step(z, 1, false)
		}
	}
	return a, z, a != z
}

func (e *Editor) nativeLineEndAt(off int) int {
	return navigation.LineEnd(e.Source(), off)
}
