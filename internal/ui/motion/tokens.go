package motion

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// The shared animation vocabulary. These are the house timings every retained
// surface names instead of writing a duration of its own: the strip's growth,
// reorder, reveal and press, and the same behaviours wherever else they appear
// as the repo-wide animation migration reaches them. A surface consumes a
// token by name; only this file owns the number.
var (
	// Grow opens a surface into its room and closes it out again: a tab
	// arriving or leaving, a row unfolding. It carries size first and content
	// just behind it.
	Grow = ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}

	// Reorder slides siblings into the places a list just gave them. It is the
	// house ease-out over the reorder's own duration, long enough to read as
	// motion and short enough not to lag a hand.
	Reorder = ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}

	// HouseSpringOptions is the house spring (Response 180 ms, Damping 0.90)
	// as an option set: it follows what the hand or an activation moves, and
	// keeps its velocity when the target moves again.
	HouseSpringOptions = ui.SpringOptions{Duration: 180 * time.Millisecond, Bounce: 0.10}

	// HouseSpring is HouseSpringOptions as an Animation, for a call that takes
	// one. It is the reveal scroll under the strip.
	HouseSpring = ui.Animation{Spring: HouseSpringOptions}

	// Press is how a held control squeezes in: quick enough to feel like the
	// touch itself rather than a click animation.
	Press = ui.Animation{Duration: 90 * time.Millisecond, Ease: ui.EaseOut}

	// Fade is a plain opacity change that moves nothing on screen, so it still
	// runs when the desktop asks for less motion.
	Fade = ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true}

	// Fast is the short non-spring move: a menu or a ghost settling into place
	// where a spring would overshoot.
	Fast = ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}
)

// PressRelease is how long a press takes to spring back once it is let go. The
// overshoot itself belongs to the control that plays it; the duration is the
// shared token.
const PressRelease = 200 * time.Millisecond
