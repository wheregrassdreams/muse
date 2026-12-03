package editor

import (
	"sync"

	"github.com/egoist/mygo/ui"
)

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
func (e *Editor) scrollInput(ev ui.InputEvent) bool {
	before := e.scroll.Y
	handled := e.input(ev)
	// A wheel can be left to the scroll container (this hook returns false and
	// the container moves the view), so a scroll is a reader scroll even when
	// this event did not move scroll.Y itself.
	if ev.Kind == ui.InputScroll || e.scroll.Y != before {
		e.claimReaderScroll()
	}
	return handled
}
