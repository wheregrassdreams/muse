package motion

import (
	"testing"
	"time"
)

// TestAProgressLandsOnItsFraction: a 0..1 progress on the house integrator
// climbs monotonically, never passes 1, and lands exactly on it. The house
// thresholds would have snapped it at 5 %, which is a fifth of a page.
func TestAProgressLandsOnItsFraction(t *testing.T) {
	start := time.Unix(500, 0)
	p := Progress{
		Target: 1, Response: 145 * time.Millisecond, Damping: 1,
		SettleDistance: 0.0005, SettleVelocity: 0.02,
		At: start, Velocity: 0.6 * frequencyFor(145*time.Millisecond),
	}
	last := float32(0)
	for elapsed := time.Duration(0); elapsed <= time.Second; elapsed += 4 * time.Millisecond {
		p.Advance(start.Add(elapsed))
		if p.Value < last-1e-6 {
			t.Fatalf("progress fell at %v: %v after %v", elapsed, p.Value, last)
		}
		if p.Value > 1+1e-6 {
			t.Fatalf("progress passed its target at %v: %v", elapsed, p.Value)
		}
		last = p.Value
	}
	if !p.Landed() || p.Value != 1 {
		t.Fatalf("progress settled at %v landed=%v, want exactly 1", p.Value, p.Landed())
	}
}

// TestAProgressStartsEager: the initial velocity is what makes a click's
// transition leave at once instead of easing in; a critical spring from rest
// spends its first frames barely moving.
func TestAProgressStartsEager(t *testing.T) {
	start := time.Unix(600, 0)
	eager := Progress{Target: 1, Response: 145 * time.Millisecond, Damping: 1, At: start,
		Velocity: 0.6 * frequencyFor(145*time.Millisecond)}
	rest := Progress{Target: 1, Response: 145 * time.Millisecond, Damping: 1, At: start}
	eager.Advance(start.Add(20 * time.Millisecond))
	rest.Advance(start.Add(20 * time.Millisecond))
	if eager.Value <= rest.Value+0.1 {
		t.Fatalf("a pushed progress at 20ms is %v, a resting one %v: the push does nothing", eager.Value, rest.Value)
	}
	if eager.Value > 0.95 {
		t.Fatalf("the pushed progress is %v at 20ms, already at the page; the travel is gone", eager.Value)
	}
}
