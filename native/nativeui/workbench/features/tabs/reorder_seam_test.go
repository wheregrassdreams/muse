package tabs

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
)

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// seamAt returns the window x of the boundary in front of the tab at index i:
// the place the pills rest at, measured from the strip's own start. The Home
// pill is not a tab, so it moves the strip's start but never the places.
func seamAt(tester *ui.Tester, tabs []Tab, i int) (float32, bool) {
	home, ok := tester.Find("Home")
	if !ok {
		return 0, false
	}
	widths := make([]float32, len(tabs))
	for j := range tabs {
		r, ok := tester.Find(tabs[j].Title)
		if !ok {
			return 0, false
		}
		widths[j] = r.W
	}
	stripLeft := home.X + home.W + barGap
	return stripLeft + restPlaces(widths)[i], true
}

// scanDrag walks the pressed pointer a fraction of a DIP at a time from x for
// at most reach DIP, and returns the x where the place changed, or ok false
// when it never did. It is how a test reads a trigger off the strip the way the
// hand meets it.
func scanDrag(tester *ui.Tester, drag *DragState, from, reach, y, stepX float32) (float32, bool) {
	last := drag.Index
	to := from + reach
	if stepX < 0 {
		to = from - reach
	}
	for x := from; (stepX > 0 && x <= to) || (stepX < 0 && x >= to); x += stepX {
		step(tester, x, y)
		if drag.Index != last {
			return x, true
		}
	}
	return 0, false
}

// TestTheSeamCarriesTheSameTravelEitherWay: the trigger is measured from the
// seam in both directions, so the hand travels as far to take a place as it
// does to give it back. The old rule measured both from the next pill's left
// edge, which put the return boundary fifteen per cent into that pill and the
// forward one twenty-five per cent in: same edge, different travel.
func TestTheSeamCarriesTheSameTravelEitherWay(t *testing.T) {
	for _, tc := range []struct {
		name   string
		widths []float32
	}{
		{"equal widths", []float32{160, 160, 160}},
		{"mixed widths", []float32{108.29, 93.67, 120}},
	} {
		widths := tc.widths
		rest := restPlaces(widths)
		const dragged, seamIndex = 0, 2
		// One non-dragged pill stands before the seam: pill 1, since pill 0
		// is the one in the hand.
		held := 1
		bias := reorderEdgeBias * widths[seamIndex]
		from, to := rest[seamIndex]-2*widths[seamIndex], rest[seamIndex]+2*widths[seamIndex]

		// The place changes at the first position from either side that the
		// next boundary answers to.
		right := from
		for ; right <= to; right += 0.01 {
			if dropIndex(right, widths, rest, dragged, held) > held {
				break
			}
		}
		left := to
		for ; left >= from; left -= 0.01 {
			if dropIndex(left, widths, rest, dragged, held+1) <= held {
				break
			}
		}

		// Equal travel, measured from the seam the hand crosses.
		if got := abs32((rest[seamIndex] - right) - (left - rest[seamIndex])); got > 2 {
			t.Fatalf("%s: the seam at %.2f is crossed %.2f DIP past going right and %.2f DIP short coming back, want equal within 2",
				tc.name, rest[seamIndex], right-rest[seamIndex], rest[seamIndex]-left)
		}
		if want := rest[seamIndex] + bias; abs32(right-want) > 1 {
			t.Fatalf("%s: the rightward trigger at %.2f DIP, want %.2f (%.0f%% of a %.2f pill past the seam)",
				tc.name, right, want, reorderEdgeBias*100, widths[seamIndex])
		}
		if want := rest[seamIndex] - bias; abs32(left-want) > 1 {
			t.Fatalf("%s: the leftward trigger at %.2f DIP, want %.2f (%.0f%% of a %.2f pill short of the seam)",
				tc.name, left, want, reorderEdgeBias*100, widths[seamIndex])
		}
		// Near the seam, not the pill's middle: both triggers sit within the
		// quarter of a pill the seam opens onto.
		if right > rest[seamIndex]+widths[seamIndex]/4 || left < rest[seamIndex]-widths[seamIndex]/4 || left > rest[seamIndex] {
			t.Fatalf("%s: triggers %.2f / %.2f do not sit either side of the seam %.2f", tc.name, right, left, rest[seamIndex])
		}
	}
}

// TestTheHomePillKeepsTheTriggerOnTheSeam: the user's strip — a Home pill
// first, then a note tab dragged over its neighbour and back — must measure the
// same travel as the bare strip did. A constant offset between the point judged
// and the pills drawn would hide here, since the Home pill moves the strip's
// start.
func TestTheHomePillKeepsTheTriggerOnTheSeam(t *testing.T) {
	tabs := []Tab{
		{ID: "a", Title: "Fixture image attribution", Active: true},
		{ID: "b", Title: "Beta"},
		{ID: "c", Title: "Gamma"},
	}
	drag := &DragState{}
	tester := reorderTester(tabs, drag, nil)
	tester.Frame()

	seamX, ok := seamAt(tester, tabs, 1)
	if !ok {
		t.Fatalf("the strip did not draw Home and its pills; texts=%v", tester.Texts())
	}
	beta, _ := tester.Find("Beta")
	gamma, _ := tester.Find("Gamma")
	y := gamma.Y + gamma.H/2

	tester.Press(gamma.X+gamma.W/2, y)
	// A short move wakes the drag; the place is still the last one.
	step(tester, gamma.X+gamma.W/2-6, y)
	if drag.Index != 2 {
		t.Fatalf("the drag woke at place %d, want 2", drag.Index)
	}
	left, ok := scanDrag(tester, drag, gamma.X+gamma.W/2-6, 240, y, -0.25)
	if !ok {
		t.Fatalf("dragging Gamma back over Beta never took the place")
	}
	// Walk short of the seam, still on Beta's far side, and come back right.
	step(tester, seamX-60, y)
	right, ok := scanDrag(tester, drag, seamX-60, 120, y, 0.25)
	if !ok {
		t.Fatalf("dragging Gamma right over Beta never took the place back")
	}

	bias := reorderEdgeBias * beta.W
	if want := seamX - bias; abs32(left-want) > 2 {
		t.Fatalf("coming back to the seam at %.2f the pill gave the place up at %.2f, want %.2f (%.2f DIP short)",
			seamX, left, want, left-want)
	}
	if want := seamX + bias; abs32(right-want) > 2 {
		t.Fatalf("crossing the seam at %.2f the pill took the place at %.2f, want %.2f (%.2f DIP past)",
			seamX, right, want, right-want)
	}
	if got := abs32((seamX - left) - (right - seamX)); got > 2 {
		t.Fatalf("the hand travels %.2f DIP left of the seam but %.2f DIP right of it, want equal within 2, got %.2f",
			seamX-left, right-seamX, got)
	}
}

// TestAFullDragReordersEveryTabWithTheStripScrolled: the Home pill and the
// strip's scroll both shift what is drawn, and neither may shift the places a
// drag visits: a drag across the scrolled strip still passes every one.
func TestAFullDragReordersEveryTabWithTheStripScrolled(t *testing.T) {
	tabs := []Tab{
		{ID: "a", Title: "Alpha", Active: true},
		{ID: "b", Title: "Beta"},
		{ID: "c", Title: "Gamma"},
		{ID: "d", Title: "Delta"},
		{ID: "e", Title: "Epsilon"},
		{ID: "f", Title: "Zeta"},
	}
	scroll := &ui.ScrollState{X: 100}
	drag := &DragState{}
	model := ViewModel{Mode: Card, Style: Floating, ShowHome: true, Scroll: scroll, Drag: drag, Tabs: tabs}
	var actions []Action
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Padding(0).Children(func() {
			Render(c, model, func(action Action) {
				actions = append(actions, action)
			})
		})
	}, 480, 120, ui.TesterOptions{})
	tester.Frame()
	if scroll.MaxX <= 0 {
		t.Fatalf("the strip does not scroll, so nothing is scrolled: max %v", scroll.MaxX)
	}

	alpha, _ := tester.Find("Alpha")
	y := alpha.Y + alpha.H/2
	tester.Press(alpha.X+alpha.W/2, y)
	step(tester, alpha.X+alpha.W/2+6, y)
	seen := []int{drag.Index}
	for x := float32(8); x < 479; x += 2 {
		step(tester, x, y)
		if drag.Index != seen[len(seen)-1] {
			seen = append(seen, drag.Index)
		}
	}
	if want := []int{0, 1, 2, 3, 4, 5}; !reflect.DeepEqual(seen, want) {
		t.Fatalf("the drag visited %v, want every place in order %v", seen, want)
	}
	tester.Release(478, y)
	tester.Frame()
	if want := []Action{{Kind: MoveTab, TabID: "a", Index: 5}}; !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}
}
