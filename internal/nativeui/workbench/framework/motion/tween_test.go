package motion

import (
	"testing"
	"time"
)

// TestTweenIsAFixedDurationMove: a tween is its duration and curve, sampled
// from the clock — early frames sit at From, the end is exactly To, and a
// duration of zero is already there.
func TestTweenIsAFixedDurationMove(t *testing.T) {
	start := testStart
	tw := Tween{From: 20, To: 120, Start: start, Duration: 160 * time.Millisecond}
	if got := tw.At(start); got != 20 {
		t.Fatalf("the tween starts at %.2f, want From 20", got)
	}
	if got := tw.At(start.Add(-time.Second)); got != 20 {
		t.Fatalf("a tween sampled before its start is at %.2f, want From 20", got)
	}
	if got := tw.At(start.Add(80 * time.Millisecond)); got != 70 {
		t.Fatalf("halfway with a nil curve the tween is at %.2f, want 70", got)
	}
	if got := tw.At(start.Add(300 * time.Millisecond)); got != 120 {
		t.Fatalf("past the end the tween is at %.2f, want To 120", got)
	}
	if tw.Done(start.Add(159*time.Millisecond)) || !tw.Done(start.Add(160*time.Millisecond)) {
		t.Fatal("the tween reports done at the wrong moment")
	}
	instant := Tween{From: 20, To: 120, Start: start}
	if got := instant.At(start); got != 120 || !instant.Done(start) {
		t.Fatalf("a zero-duration tween is at %.2f (done=%v), want To at once", got, instant.Done(start))
	}
}

// TestTweenAppliesItsCurve: the curve shapes progress, not the end points, and
// is still clamped to From..To.
func TestTweenAppliesItsCurve(t *testing.T) {
	start := testStart
	square := func(p float32) float32 { return p * p }
	tw := Tween{From: 20, To: 120, Start: start, Duration: 100 * time.Millisecond, Curve: square}
	if got := tw.At(start.Add(50 * time.Millisecond)); got != 20+0.25*100 {
		t.Fatalf("a squared tween halfway is at %.2f, want 45", got)
	}
	if got := tw.At(start.Add(100 * time.Millisecond)); got != 120 {
		t.Fatalf("the curve moved the end point to %.2f, want 120", got)
	}
	if got := tw.At(start.Add(time.Second)); got != 120 {
		t.Fatalf("past the end the curve changed the destination to %.2f, want 120", got)
	}
}
