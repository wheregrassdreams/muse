package motion

import "github.com/egoist/mygo/ui"

// Frame requests the next display frame while something is still moving.
// Callers that are waiting for a measured delay (settle/debounce/clock) keep
// ui.Context.After; this is only for continuous motion.
func Frame(c *ui.Context, moving bool) {
	if moving && c != nil {
		c.AnimationFrame()
	}
}
