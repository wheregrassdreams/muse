package tableui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// HandleTarget is the shape a table handle is heading for. A handle is only
// ever an expanded bar: when the pointer's resting position shows no bar, the
// target is HandleHidden and the plate goes in one step, rather than shrinking
// into an edge that will not be painted.
type HandleTarget uint8

const (
	// HandleRest is the bar at rest, the handle's home.
	HandleRest HandleTarget = iota
	// HandleExpanded is the bar grown into its plate, with the grip.
	HandleExpanded
	// HandleHidden is no handle at all.
	HandleHidden
)

// growth is where the target sits on the strip-to-plate scale.
func (t HandleTarget) growth() float32 {
	if t == HandleExpanded {
		return 1
	}
	return 0
}

// HandleGrowthAt reports how far a handle has travelled from one growth value
// towards another after elapsed, easing over the open or close time. The host
// owns the clock and uses this when a pointer reverses in the middle of a
// transition, so the opposite one starts from the growth the handle has
// reached and the mark never snaps back to its start.
func HandleGrowthAt(from, to float32, elapsed time.Duration) float32 {
	if from == to {
		return to
	}
	span := handleOpen
	if to < from {
		span = handleClose
	}
	progress := min(max(float32(elapsed)/float32(span), 0), 1)
	return lerp(from, to, ui.EaseOut(progress))
}

// handleGrow is how far a handle is grown this frame. A zero since means the
// phase has already reached its target, and from is the growth it settled at.
func handleGrow(since time.Time, from float32, target HandleTarget, now time.Time) float32 {
	if since.IsZero() {
		return from
	}
	return HandleGrowthAt(from, target.growth(), now.Sub(since))
}

// handleExit is what a handle does when the pointer is not on its plate. It is
// decided from the resting state before any animation starts.
type handleExit uint8

const (
	// handleNothing: the resting position shows no bar and the handle never
	// opened, so nothing is painted.
	handleNothing handleExit = iota
	// handleStay: the resting position shows the bar, and the handle is
	// already the bar; there is nothing to animate.
	handleStay
	// handleShrink: the resting position still shows the bar, so the plate
	// eases back into it.
	handleShrink
	// handleVanish: the resting position shows no bar at all. The plate was
	// only ever an expanded bar, so it goes in one step instead of shrinking
	// into an edge that will not be painted: the "extinguish" this rule
	// removes.
	handleVanish
)

// handleExitFor decides the transition from the resting state alone.
// restingHit says whether the pointer's position now still shows the bar;
// expanded says whether the handle is grown (or still in flight). A handle
// only shrinks when there will be a bar to receive it.
func handleExitFor(restingHit, expanded bool) handleExit {
	switch {
	case !restingHit && expanded:
		return handleVanish
	case !restingHit:
		return handleNothing
	case expanded:
		return handleShrink
	default:
		return handleStay
	}
}

// HandleClock is the phase bookkeeping behind a host's handle animation: the
// target each handle is heading for, when that phase began, and the growth it
// began from. The component keeps no state between frames, so a host embeds a
// clock and passes its own time in: the editor's frame clock, or a test's.
type HandleClock struct {
	phases map[string]handlePhase
}

// handlePhase is one handle's transition: where it is going, when it started,
// and the growth it started from.
type handlePhase struct {
	start  time.Time
	from   float32
	target HandleTarget
}

// Growth is how far a handle is grown right now, in [0,1], without changing
// where it is heading. The view reads it before choosing a transition: a
// handle that is already at the bar has nothing to shrink.
func (k *HandleClock) Growth(key string, now time.Time) float32 {
	p, ok := k.phases[key]
	if !ok {
		return 0
	}
	return HandleGrowthAt(p.from, p.target.growth(), now.Sub(p.start))
}

// Phase points a handle at target, keeping the growth it has at now as the
// start of the new phase, and reports when that phase began along with the
// growth it began from. A zero since means the target is already reached and
// from is its value. HandleHidden forgets the handle: there is nothing left
// to time.
func (k *HandleClock) Phase(key string, target HandleTarget, now time.Time) (time.Time, float32) {
	if target == HandleHidden {
		delete(k.phases, key)
		return time.Time{}, 0
	}
	if k.phases == nil {
		k.phases = make(map[string]handlePhase)
	}
	p, ok := k.phases[key]
	if !ok {
		// A bar at rest has no phase: it is already where it is going.
		if target == HandleRest {
			return time.Time{}, 0
		}
		p = handlePhase{start: now, target: target}
		k.phases[key] = p
		return p.start, p.from
	}
	if p.target != target {
		// The pointer turned around mid-transition. Start the other way from
		// where the mark is, not from the end it left.
		from := HandleGrowthAt(p.from, p.target.growth(), now.Sub(p.start))
		p = handlePhase{start: now, from: from, target: target}
		k.phases[key] = p
		return p.start, p.from
	}
	if target == HandleRest {
		// A bar that has finished returning has nothing left to time.
		if HandleGrowthAt(p.from, 0, now.Sub(p.start)) <= 0 {
			delete(k.phases, key)
			return time.Time{}, 0
		}
		return p.start, p.from
	}
	if HandleGrowthAt(p.from, 1, now.Sub(p.start)) >= 1 {
		return time.Time{}, 1
	}
	return p.start, p.from
}

// Clear forgets every handle's phase. A reorder moves the bands under the
// handles, so a phase kept across the drop can belong to another band.
func (k *HandleClock) Clear() { k.phases = nil }
