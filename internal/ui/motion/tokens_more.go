package motion

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// The rest of the shared animation vocabulary: content fading in, a surface
// lifting or scrolling, a long reveal, a movement across the screen, the
// press spring and the named easing curves. Like tokens.go, this file owns
// every number here; a surface consumes a token by name and writes none of
// its own timing.
var (
	// FadeIn brings content in as an opacity change that moves nothing on
	// screen, so it still runs when the desktop asks for less motion.
	FadeIn = ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true}

	// ImageFade is the same one-way opacity entrance for an image, whose
	// pixels carry the change without the eye needing an ease-out to follow
	// it; steady speed keeps a decode-and-appear from feeling hesitant.
	ImageFade = ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.Linear, NonMotion: true}

	// Lift raises a surface to the pointer and settles it back: a short glide,
	// not a spring, because the pose repaints the surface and its shadow.
	Lift = ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}

	// Scroll carries a viewport to a new offset: centred easing so a wheel or
	// keyboard scroll neither lurches off the line nor stops abruptly.
	Scroll = ui.Animation{Duration: 170 * time.Millisecond, Ease: ui.EaseInOut}

	// Reveal unfolds a surface into view — a panel, a section, a preview —
	// long enough to read as an arrival and short enough not to delay a hand.
	Reveal = ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}

	// Move is the longer travel: a surface crossing the screen, a card
	// changing places, where the distance asks for more time than a lift.
	Move = ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.EaseOut}

	// PressSpring is a press's release: the little overshoot that says the
	// control let go, with the house ease-out spring shape rather than a curve.
	PressSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.16}}
)

// The named easing curves behind the tokens above, for a caller that already
// has a duration of its own and only needs the shape. They are ui.Easing
// values — func(t float32) float32 — so they can be passed wherever mygo takes
// an easing.
var (
	// EaseSmoothstep starts and ends without a corner: gentler than a cubic,
	// for a move that should not call attention to its endpoints.
	EaseSmoothstep ui.Easing = func(t float32) float32 { return t * t * (3 - 2*t) }

	// EaseQuadOut leaves quickly and settles slowly, lighter than the cubic
	// ease-out for short, small movements.
	EaseQuadOut ui.Easing = func(t float32) float32 { return 1 - (1-t)*(1-t) }

	// EaseQuadIn starts slowly and keeps accelerating, for something leaving
	// the screen rather than arriving.
	EaseQuadIn ui.Easing = func(t float32) float32 { return t * t }
)

const (
	// PageJumpMin and PageJumpMax bound how long a jump to a far page takes:
	// the floor keeps a short hop readable, the ceiling keeps a long one from
	// feeling stalled.
	PageJumpMin = 170 * time.Millisecond
	PageJumpMax = 400 * time.Millisecond
	// PageJumpPerLog2 is how much each doubling of the distance adds, so a
	// jump grows with the way the eye measures distance rather than with it
	// directly.
	PageJumpPerLog2 = 55 * time.Millisecond
)
