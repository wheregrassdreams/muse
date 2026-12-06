package editor

import (
	"time"

	"github.com/egoist/mygo/ui"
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
	scroll := ui.Point{X: e.scroll.X, Y: e.scroll.Y}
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
