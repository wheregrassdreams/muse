// Package scrollbar provides the application's scroll-only indicator policy.
package scrollbar

import "time"

const VisibleFor = 700 * time.Millisecond

type Indicator struct {
	initialized bool
	x, y        float32
	until       time.Time
	// laneSig, laneSet and laneOverflow hold the bar lane's decision for one
	// content signature, so MaxY landing after layout never moves a row.
	laneSig      uint64
	laneSet      bool
	laneOverflow bool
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

// Lane returns the width a bar's lane reserves for the content named by
// signature: 0 for content that fits, width for content that overflows.
//
// content and viewport are the caller's pre-layout estimate, because a scroll
// container writes ScrollState.MaxY during layout, after the build that
// painted the frame. The first build for a signature decides the lane from
// that estimate, and a later MaxY disagreeing never moves the rows: the lane
// stays and only the bar inside it is drawn or hidden. A width that stays one
// frame too wide is invisible; a list narrowing by the width is not. A new
// signature (rows, folds or the window changed) starts a new decision.
func (i *Indicator) Lane(signature uint64, content, viewport, width float32) float32 {
	if !i.laneSet || signature != i.laneSig {
		i.laneSig, i.laneSet = signature, true
		i.laneOverflow = content > viewport+0.5
	}
	if i.laneOverflow {
		return width
	}
	return 0
}
