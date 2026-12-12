package motion

import "github.com/egoist/mygo/ui"

// Frame requests the next display frame while something is still moving.
// Callers that are waiting for a measured delay (settle/debounce/clock) keep
// ui.Context.After; this is only for continuous motion.
func Frame(moving bool) {
	c := ui.Current()
	if moving && c != nil {
		// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
		c.AnimationFrame()
	}
}
