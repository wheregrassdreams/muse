package motion

import "github.com/egoist/mygo/ui"

// Frame keeps the window asking for display frames while something is still
// moving. Callers that are waiting for a measured delay (settle/debounce/clock)
// keep ui.Context.After; this is only for continuous motion.
//
// v1 has no Context.AnimationFrame. A frame loop (ui.OnFrame) is the smallest
// scheduling equivalent outside a Draw: it starts on Frame(true), runs once a
// frame, and stops on Frame(false). A drawing that moves inside Draw should
// use p.AnimationFrame instead, and a retained animation should use
// ui.NewAnimated/Spring. Frame remains as an adapter for the app's existing
// manually advanced springs and tweens, whose values are still computed by
// the caller; in v1 those callers must drive them from an effect or a
// signal-backed view. Frame only owns frame pacing here.
func Frame(moving bool) {
	c, ok := currentWindow()
	if !ok {
		return
	}
	st := frameStates[c]
	if !moving {
		if st != nil {
			st.moving = false
			st.loop.Stop()
		}
		return
	}
	if st == nil {
		st = &frameState{ctx: c}
		if frameStates == nil {
			frameStates = map[*ui.Context]*frameState{}
		}
		frameStates[c] = st
		st.loop = ui.OnFrame(func(ui.Frame) bool {
			return st.moving
		})
		ui.OnCleanup(func() {
			if frameStates[c] == st {
				delete(frameStates, c)
			}
		})
	}
	st.moving = true
	st.loop.Start()
}

// currentWindow is ui.Current with the old helper's nil contract: outside a
// window (a bare package test, a goroutine that did not keep its context) it
// reports false rather than panicking, so Frame stays a no-op there.
func currentWindow() (c *ui.Context, ok bool) {
	defer func() {
		if recover() != nil {
			c, ok = nil, false
		}
	}()
	return ui.Current(), true
}

// frameState is one window's frame loop: moving is what the last Frame call
// said, and the loop asks for another frame while it holds.
type frameState struct {
	ctx    *ui.Context
	loop   *ui.FrameLoop
	moving bool
}

// frameStates keeps one loop per window. The map is touched only while a
// window's view or handlers run, on its own thread.
var frameStates map[*ui.Context]*frameState
