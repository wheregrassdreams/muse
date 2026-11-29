package vaulthome

import (
	"testing"
	"time"
)

// TestGridReflowSlides checks that a card whose place changes is on its way
// for the duration, that a change mid-slide carries on from where it shows
// rather than jumping, and that it settles.
func TestGridReflowSlides(t *testing.T) {
	var s GridState
	t0 := time.Unix(0, 0)
	if _, _, moving := s.place("a.md", 0, 0, t0); moving {
		t.Fatal("a card at its first place is not on its way")
	}
	dx, dy, moving := s.place("a.md", 200, 100, t0.Add(time.Millisecond))
	if !moving || dx != -200 || dy != -100 {
		t.Fatalf("start of the slide = %v,%v moving=%v, want -200,-100 true", dx, dy, moving)
	}
	dx2, _, moving2 := s.place("a.md", 200, 100, t0.Add(120*time.Millisecond))
	if !moving2 {
		t.Fatal("the card settled in half the duration")
	}
	if dx2 <= -200 || dx2 >= 0 {
		t.Fatalf("halfway distance = %v, want between -200 and 0", dx2)
	}
	// The column changes again mid-slide: the card must carry on from where
	// it shows, so its place moves by what ten milliseconds take, not to the
	// new target at once.
	before := s.pos["a.md"]
	if _, _, moving3 := s.place("a.md", 0, 0, t0.Add(130*time.Millisecond)); !moving3 {
		t.Fatal("a retargeted card is not on its way")
	}
	after := s.pos["a.md"]
	if d := abs32(after.x - before.x); d > 40 {
		t.Fatalf("retarget jumped %v DIPs, from %v to %v", d, before.x, after.x)
	}
	dx4, dy4, moving4 := s.place("a.md", 0, 0, t0.Add(400*time.Millisecond))
	if moving4 || dx4 != 0 || dy4 != 0 {
		t.Fatalf("settled = %v,%v moving=%v, want 0,0 false", dx4, dy4, moving4)
	}
}

// TestGridTakesAWidthOnlyAfterItSettles pins the resize policy: the columns
// keep the width they have while the window's edge is still moving, and take
// the measured one in a single step once it has been quiet.
func TestGridTakesAWidthOnlyAfterItSettles(t *testing.T) {
	var g GridState
	start := time.Now()
	if w := g.settleWidth(900, start); w != 900 {
		t.Fatalf("the first width was not taken: %v", w)
	}
	// A drag crosses a width every frame; none of them moves the grid.
	moving := start
	for i := 0; i < 8; i++ {
		moving = moving.Add(16 * time.Millisecond)
		if w := g.settleWidth(880-float32(i)*10, moving); w != 900 {
			t.Fatalf("the grid followed a moving width at %d: %v", i, w)
		}
	}
	// The last one is taken once it has been quiet for the settle.
	if w := g.settleWidth(810, moving.Add(gridResizeSettle-time.Millisecond)); w != 900 {
		t.Fatalf("the grid took a width before it settled: %v", w)
	}
	if w := g.settleWidth(810, moving.Add(gridResizeSettle+time.Millisecond)); w != 810 {
		t.Fatalf("the grid did not take the settled width: %v", w)
	}
	// And a width it already has is not a change.
	if w := g.settleWidth(810, moving.Add(time.Second)); w != 810 {
		t.Fatalf("a settled grid moved off its own width: %v", w)
	}
}
