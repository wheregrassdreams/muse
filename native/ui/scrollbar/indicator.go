// Package scrollbar provides the application's scroll-only indicator policy.
package scrollbar

import "time"

const VisibleFor = 700 * time.Millisecond

type Indicator struct {
	initialized bool
	x, y        float32
	until       time.Time
	// measured and measuredSet remember the content a lane was measured
	// against, so Measure asks for the post-layout frame once.
	measured    uint64
	measuredSet bool
}

// Visible never reacts to hover, wheel intent at an edge, or an initial offset.
// It only extends the indicator lifetime when the actual offset changes.
func (i *Indicator) Visible(now time.Time, x, y float32) bool {
	if i.initialized && (x != i.x || y != i.y) {
		i.until = now.Add(VisibleFor)
	}
	i.initialized = true
	i.x = x
	i.y = y
	return now.Before(i.until)
}
func (i *Indicator) Remaining(now time.Time) time.Duration { return max(i.until.Sub(now), 0) }

// Measure asks for the extra frame a bar's lane needs after the surface's
// content changes. A scroll container writes ScrollState.MaxY during layout,
// after the build that drew the frame, so a lane that depends on overflow
// reads the previous content's answer once. Measure is true on the first
// call for a signature, and again whenever signature changes; the caller
// asks for a frame then and reads MaxY on the next one. Steady content asks
// for nothing, so a short list settles after one frame rather than repainting.
func (i *Indicator) Measure(signature uint64) bool {
	if i.measuredSet && signature == i.measured {
		return false
	}
	i.measured, i.measuredSet = signature, true
	return true
}
