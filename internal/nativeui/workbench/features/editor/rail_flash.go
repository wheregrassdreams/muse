package editor

import "time"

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
