// Package motion is the workbench's motion primitive: one integrator and one
// set of tokens, so the spring tuned for the tab preview card is literally the
// spring under the outline's card.
//
// Reach for a Spring when the thing has to follow something — a card under the
// pointer, a strip bringing an activated tab into view — because a spring
// starts on the frame its target changes and carries its velocity when the
// target moves. Reach for a Tween when something appears or leaves once and
// there is no pointer to track. If the thing is already under the pointer,
// move it at once: any animation there reads as lag.
package motion

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// The house spring, eye-tuned against Craft's tab preview rather than derived.
// Response is the period, Damping the fraction of critical damping, Substep
// the largest integration step, and the thresholds where a spring is
// pronounced landed and snapped exactly onto its target.
//
// A 200 DIP trip, sampled at 60 Hz, covers:
//
//	20 ms  20.1 %     35 ms  41.0 %     50 ms  59.2 %
//	80 ms  82.8 %    150 ms  98.5 %    217 ms  settled
//
// and lands exactly on the frame at 250 ms with 0.03 DIP of overshoot — below
// a pixel. Shortening Response makes it stickier (it follows sooner and
// arrives sooner); lowering Damping lets it overshoot.
const (
	// Response is the spring's period: how long one round trip takes, not how
	// long the whole move lasts. Down = stickier.
	Response = 180 * time.Millisecond
	// Damping is 0.90 of critical: just under, so a move arrives without a
	// bounce worth seeing.
	Damping = 0.90
	// Substep caps one integration step. ω is stiff enough that a 100 ms
	// hitched frame taken in one step would fling the value past its target,
	// so a frame is cut into steps the integrator can follow.
	Substep = 4 * time.Millisecond
	// SettleDistance and SettleVelocity are where a spring is pronounced
	// landed; it then snaps exactly onto its target, so a resting value has no
	// permanent epsilon to jitter against.
	SettleDistance float32 = 0.05 // DIP
	SettleVelocity float32 = 2    // DIP/s
)

// Vec2 is a point or a size in DIPs: the toolkit's geometry, named here for
// the two-axis spring.
type Vec2 = ui.Point

// Rect is a box in DIPs: the toolkit's geometry, named here for the four-axis
// spring.
type Rect = ui.Rect

// Spring is one axis on the house spring. Value and Velocity are its state and
// Target is where it is going; At is when it last advanced, so a caller can
// keep the state in its own struct and hand it back the next frame.
type Spring struct {
	Value, Velocity, Target float32
	At                      time.Time
}

// Advance moves the spring to now. A target change is the only thing a caller
// writes: the velocity is left alone, which is what carries a moving value
// through a retarget instead of restarting it from rest. The first call, and a
// clock that went backwards, only anchor At.
func (s *Spring) Advance(now time.Time) {
	if s.Value == s.Target {
		s.Velocity, s.At = 0, now
		return
	}
	if s.At.IsZero() || now.Before(s.At) {
		s.At = now
		return
	}
	omega, zeta := frequency(), dampingRatio()
	for left := now.Sub(s.At); left > 0; {
		dt := min(left, Substep)
		left -= dt
		s.Value, s.Velocity = step(s.Value, s.Velocity, s.Target, omega, zeta, float32(dt.Seconds()))
		if landed(s.Value-s.Target, s.Velocity) {
			s.Value, s.Velocity, s.At = s.Target, 0, now
			return
		}
	}
	s.At = now
}

// Landed reports whether the spring sits on its target to within the settle
// thresholds and has stopped.
func (s *Spring) Landed() bool { return landed(s.Value-s.Target, s.Velocity) }

// Vec2Spring is two axes on the house spring, sharing one clock: X and Y are
// independent, so a diagonal move arrives on both at once.
type Vec2Spring struct {
	Value, Velocity, Target Vec2
	// At is when the spring last advanced; zero anchors the first frame.
	At time.Time
}

// Advance moves both axes to now under the same rule as Spring.Advance.
func (s *Vec2Spring) Advance(now time.Time) {
	if s.Value == s.Target {
		s.Velocity, s.At = Vec2{}, now
		return
	}
	if s.At.IsZero() || now.Before(s.At) {
		s.At = now
		return
	}
	omega, zeta := frequency(), dampingRatio()
	for left := now.Sub(s.At); left > 0; {
		dt := min(left, Substep)
		left -= dt
		h := float32(dt.Seconds())
		s.Value.X, s.Velocity.X = step(s.Value.X, s.Velocity.X, s.Target.X, omega, zeta, h)
		s.Value.Y, s.Velocity.Y = step(s.Value.Y, s.Velocity.Y, s.Target.Y, omega, zeta, h)
		if s.Landed() {
			s.Value, s.Velocity, s.At = s.Target, Vec2{}, now
			return
		}
	}
	s.At = now
}

// Landed reports whether both axes have settled.
func (s *Vec2Spring) Landed() bool {
	return landed(s.Value.X-s.Target.X, s.Velocity.X) && landed(s.Value.Y-s.Target.Y, s.Velocity.Y)
}

// RectSpring is four axes — X, Y, W and H — on the house spring, sharing one
// clock: a card that moves and resizes at the same time is one body, so a
// retarget of any edge carries the momentum of all of them.
type RectSpring struct {
	Value, Velocity, Target Rect
	// At is when the spring last advanced; zero anchors the first frame.
	At time.Time
}

// Advance moves all four axes to now under the same rule as Spring.Advance.
func (s *RectSpring) Advance(now time.Time) {
	if s.Value == s.Target {
		s.Velocity, s.At = Rect{}, now
		return
	}
	if s.At.IsZero() || now.Before(s.At) {
		s.At = now
		return
	}
	omega, zeta := frequency(), dampingRatio()
	for left := now.Sub(s.At); left > 0; {
		dt := min(left, Substep)
		left -= dt
		h := float32(dt.Seconds())
		s.Value.X, s.Velocity.X = step(s.Value.X, s.Velocity.X, s.Target.X, omega, zeta, h)
		s.Value.Y, s.Velocity.Y = step(s.Value.Y, s.Velocity.Y, s.Target.Y, omega, zeta, h)
		s.Value.W, s.Velocity.W = step(s.Value.W, s.Velocity.W, s.Target.W, omega, zeta, h)
		s.Value.H, s.Velocity.H = step(s.Value.H, s.Velocity.H, s.Target.H, omega, zeta, h)
		if s.Landed() {
			s.Value, s.Velocity, s.At = s.Target, Rect{}, now
			return
		}
	}
	s.At = now
}

// Landed reports whether all four axes have settled.
func (s *RectSpring) Landed() bool {
	return landed(s.Value.X-s.Target.X, s.Velocity.X) &&
		landed(s.Value.Y-s.Target.Y, s.Velocity.Y) &&
		landed(s.Value.W-s.Target.W, s.Velocity.W) &&
		landed(s.Value.H-s.Target.H, s.Velocity.H)
}

// frequency is the spring's angular frequency, from the house period.
func frequency() float32 { return float32(2*math.Pi) / float32(Response.Seconds()) }

// dampingRatio is the house damping ratio.
func dampingRatio() float32 { return float32(Damping) }

// step is one semi-implicit Euler step of
//
//	x'' = -ω²(x - target) - 2ζωx'
//
// Velocity first, then position with the new velocity: the symplectic form
// stays stable under a stiff spring, where explicit Euler would feed energy
// into a large step and throw the value past its target.
func step(x, v, target, omega, zeta, h float32) (float32, float32) {
	accel := -omega*omega*(x-target) - 2*zeta*omega*v
	v += accel * h
	x += v * h
	return x, v
}

// landed is the settle test for one axis: close enough and slow enough that
// the next frame may put it exactly on its target.
func landed(d, v float32) bool {
	return d > -SettleDistance && d < SettleDistance && v > -SettleVelocity && v < SettleVelocity
}
