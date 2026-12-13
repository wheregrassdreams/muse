package editor

import (
	"github.com/egoist/mygo/ui"
	paragraphui "github.com/wheregrassdreams/tarn/internal/editor/blocks/paragraph"
	"math"
	"time"
)

// restartCaretStill starts the caret's rest clock at now. It is the one
// updater for caretStillSince: paint calls it when this frame's caret differs
// from the last one, or while something carries it, and an input that places
// the caret calls it directly. A press on the caret's own spot is such a
// placement, even though the offset did not change: the caret comes to rest
// again there, solid for a blink period.
func (e *Editor) restartCaretStill(now time.Time) {
	e.caretStillSince = now
}

// caretRest is how long the caret has been still at now. A caret never yet
// painted has just come to rest.
func (e *Editor) caretRest(now time.Time) time.Duration {
	if e.caretStillSince.IsZero() {
		return 0
	}
	return max(now.Sub(e.caretStillSince), 0)
}

// observeCaret tells this frame's caret from the last painted one and returns
// how long it has been still. A changed offset, painted box or scroll, and a
// travel still in flight, all restart the rest clock at now. Travel is the
// smooth cursor's interpolation and the Vim block's exit slide; composition
// counts as travel too, so the composing caret is solid without a branch of
// its own. The box is in document coordinates, so the viewport's scroll is the
// part of its painted position the box cannot see: without it a wheel would
// move the caret across the screen while the rest clock kept running.
func (e *Editor) observeCaret(now time.Time, off int, r ui.Rect, travelling bool) time.Duration {
	scroll := ui.Point{X: e.scroll.X(), Y: e.scroll.Y()}
	if travelling || !e.caretPainted || off != e.caretPaintedOffset || r != e.caretPaintedRect || scroll != e.caretPaintedScroll {
		e.restartCaretStill(now)
	}
	e.caretPainted, e.caretPaintedOffset, e.caretPaintedRect, e.caretPaintedScroll = true, off, r, scroll
	return e.caretRest(now)
}

// forgetCaretFrame says the last frame painted no caret, so its next
// appearance is a fresh rest rather than a continuation of a blink.
func (e *Editor) forgetCaretFrame() {
	e.caretPainted = false
}

// The rail's jump leaves a quiet wash on the heading it landed on: the page
// answers the click for a moment, so the eye finds the place without the rail
// staying marked. It is the app's selection language at a whisper — the accent
// at twelve percent — never a new colour, and it hugs the heading's own lines
// rather than the page's width.
//
// The wash appears on arrival, holds briefly, then goes straight down to
// nothing over the fade. One flash at a time: a second jump retargets this
// value instead of stacking a second wash.
const (
	railFlashInk  = float32(0.12)
	railFlashHold = 180 * time.Millisecond
	railFlashFade = 900 * time.Millisecond
)

// railFlash is the heading offset the last jump landed on, and when its paint
// first saw it. The clock starts at the first painted frame after the jump so
// the wash begins where it is shown, not while the jump is still travelling.
type railFlash struct {
	offset int
	at     time.Time
	armed  bool
}

// railFlashAlpha is the wash's ink at elapsed: full and quiet on arrival, held,
// then a straight fade to zero. Monotonic by construction.
func railFlashAlpha(elapsed time.Duration) float32 {
	if elapsed <= 0 {
		return railFlashInk
	}
	if elapsed <= railFlashHold {
		return railFlashInk
	}
	if elapsed >= railFlashHold+railFlashFade {
		return 0
	}
	left := 1 - float32(elapsed-railFlashHold)/float32(railFlashFade)
	return railFlashInk * left
}

// active reports whether the wash is on the heading at offset for the frame at
// now, and how much ink it has.
func (f railFlash) alpha(offset int, now time.Time) float32 {
	if f.armed || f.at.IsZero() || f.offset != offset {
		return 0
	}
	return railFlashAlpha(now.Sub(f.at))
}

// gutterColumn is the page's one handle column: the rail left of the text
// column that holds a block's fold control and its paragraph handle. The block
// layout publishes it once, and every block asks the column for a slot instead
// of working out a gutter of its own. A heading, a paragraph, an indented list
// item, a table and a code fence therefore put their handle on one vertical
// line, whatever their own left edge is.
//
// Both slots are centre-aligned on the block's anchor line. The fold owns the
// inner slot, next to the text; the handle owns the outer slot, one fixed gap
// further out.
type gutterColumn struct {
	// X and W are the column's box in document coordinates, in DIP.
	X, W float32
	// Gap is the fixed space between the fold's slot and the handle's slot.
	Gap float32
	// Align is the vertical alignment both slots keep on the block's anchor.
	Align gutterAlign
	// Compact says the window left less room than the two slots need. The
	// handle still sits in the column, but a foldable block hides its handle
	// rather than let the two marks overlap: the fold keeps its priority.
	Compact bool
}

// gutterAlign names how a slot meets the block's anchor line. The column has
// one alignment so the two controls cannot drift against each other.
type gutterAlign uint8

const gutterAlignCenter gutterAlign = iota

const (
	// gutterTextGap is the clear space between the column's inner edge and the
	// text column's left edge.
	gutterTextGap float32 = 4
	// gutterSlotGap is the fixed gap between the fold button and the handle:
	// wide enough that their hit boxes never touch, and a visible pause
	// between the two marks.
	gutterSlotGap float32 = 4
)

// gutterColumn publishes the page's handle column for this frame's text size
// and laid-out text column. The width is the fold's own glyph size plus the
// gap plus the handle's hit box, so a larger body text widens the column
// rather than letting the two slots collide.
//
// A window narrower than that width keeps the column against the text and
// marks it compact: the handle still gets its x, but the fold (which only
// folds can show) takes priority and the handle yields.
func (e *Editor) gutterColumn() gutterColumn {
	fold := paragraphui.ChevronSize(e.lk.size)
	full := fold + gutterSlotGap + blockGripW
	room := max(e.colX-gutterTextGap, 0)
	width := min(full, room)
	x := room - width
	// The column lands on the DIP grid. The handle's ink is drawn from its
	// box, so a sub-DIP x would thin the dots at the left edge; rounding keeps
	// the handle's pixels the ones every block had, now on one line.
	x = float32(math.Round(float64(x)))
	return gutterColumn{
		X:       x,
		W:       width,
		Gap:     gutterSlotGap,
		Align:   gutterAlignCenter,
		Compact: width < full,
	}
}

// gutterSlots is one block's two places in the shared column.
type gutterSlots struct {
	// Fold is the inner slot, next to the text.
	Fold ui.Rect
	// Handle is the outer slot, one Gap beyond the fold's.
	Handle ui.Rect
}

// slots places both controls on a block's anchor line. The priority is the
// slot order itself: the fold takes the inner slot at the column's text edge,
// and the handle is only ever given the outer slot. A full column has the
// fixed Gap between them, so they can never overlap even when both want to
// show; a compact column lets a foldable block hide its handle instead.
func (c gutterColumn) slots(anchorY, foldSize float32) gutterSlots {
	center := c.Align == gutterAlignCenter
	place := func(width, height float32) ui.Rect {
		return ui.Rect{X: c.X, Y: anchorY, W: width, H: height}
	}
	handle := place(blockGripW, blockGripH)
	fold := place(foldSize, foldSize)
	fold.X = c.X + c.W - foldSize
	if center {
		handle.Y = anchorY - blockGripH/2
		fold.Y = anchorY - foldSize/2
	}
	return gutterSlots{Fold: fold, Handle: handle}
}
