package dnd

import (
	"testing"
	"time"
)

func TestReflowReturnsTheDistanceToTheOldPlace(t *testing.T) {
	var flow Reflow
	start := time.Unix(1_700_000_000, 0)
	flow.Slide(start, "row", 0)
	// The list inserts a row above: row belongs at 29 now, and starts where it
	// showed, 29 above its new place.
	if dy := flow.Slide(start, "row", 29); dy != -29 {
		t.Fatalf("slid by %v, want -29", dy)
	}
	// Halfway it is between the two places, still offset from its own.
	mid := flow.Slide(start.Add(reflowDuration/2), "row", 29)
	if mid >= 0 || mid <= -29 {
		t.Fatalf("mid-flight offset = %v, want between -29 and 0", mid)
	}
	if !flow.Moving() {
		t.Fatal("a row in flight reports a still list")
	}
	// Once the time is up it sits at its place.
	if done := flow.Slide(start.Add(reflowDuration), "row", 29); done != 0 {
		t.Fatalf("settled offset = %v", done)
	}
	if flow.Moving() {
		t.Fatal("a settled list still reports motion")
	}
}

func TestReflowLeavesUnmovedRowsAlone(t *testing.T) {
	var flow Reflow
	start := time.Unix(1_700_000_000, 0)
	flow.Slide(start, "row", 40)
	if dy := flow.Slide(start.Add(time.Second), "row", 40); dy != 0 {
		t.Fatalf("a row that did not move slid by %v", dy)
	}
}

func TestReflowRetargetsFromWhereTheRowShows(t *testing.T) {
	var flow Reflow
	start := time.Unix(1_700_000_000, 0)
	flow.Slide(start, "row", 0)
	if dy := flow.Slide(start, "row", 100); dy != -100 {
		t.Fatalf("first move slid by %v", dy)
	}
	// A frame part-way through, so the row shows somewhere between.
	quarter := start.Add(reflowDuration / 4)
	showing := 100 + flow.Slide(quarter, "row", 100)
	// A second insert moves it again: it carries on from where it shows
	// rather than snapping back to the first start.
	dy := flow.Slide(quarter.Add(10*time.Millisecond), "row", 200)
	if painted := 200 + dy; painted != showing {
		t.Fatalf("retarget painted %v, want it to start where it showed (%v)", painted, showing)
	}
	if done := flow.Slide(quarter.Add(10*time.Millisecond).Add(reflowDuration), "row", 200); done != 0 {
		t.Fatalf("settled offset = %v", done)
	}
}

// A row that is already where it shows must not be animated to it: this is the
// pill a drag lifts, whose place the gap under it already stands for.
func TestSettlePlacesARowWithoutSlidingIt(t *testing.T) {
	var flow Reflow
	start := time.Unix(1_700_000_000, 0)
	flow.Slide(start, "row", 0)
	// The gap opens far to the right: sliding would be a second trajectory.
	flow.Settle("row", 120)
	if dy := flow.Slide(start.Add(time.Millisecond), "row", 120); dy != 0 {
		t.Fatalf("a settled row slid by %v", dy)
	}
	if flow.Moving() {
		t.Fatal("a settled row reports motion")
	}
	// Settling also ends a slide already on the way.
	var sliding Reflow
	sliding.Slide(start, "row", 0)
	if dy := sliding.Slide(start, "row", 100); dy != -100 {
		t.Fatalf("slide began at %v, want -100", dy)
	}
	if !sliding.Moving() {
		t.Fatal("a row on its way reports no motion")
	}
	sliding.Settle("row", 100)
	if sliding.Moving() {
		t.Fatal("settling kept the slide it ended")
	}
	if dy := sliding.Slide(start.Add(reflowDuration/2), "row", 100); dy != 0 {
		t.Fatalf("settled row slid by %v", dy)
	}
}
