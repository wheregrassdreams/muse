package tabs

import (
	"reflect"
	"testing"

	s "github.com/egoist/mygo/style"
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
func TestAFullDragReordersEveryTabWithTheStripScrolled(t *testing.T) {
	tabs := []Tab{
		{ID: "a", Title: "Alpha", Active: true},
		{ID: "b", Title: "Beta"},
		{ID: "c", Title: "Gamma"},
		{ID: "d", Title: "Delta"},
		{ID: "e", Title: "Epsilon"},
		{ID: "f", Title: "Zeta"},
	}
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{X: 100}
	drag := &DragState{}
	model := ViewModel{Mode: Card, Style: Floating, ShowHome: true, Scroll: scroll, Drag: drag, Tabs: tabs}
	var actions []Action
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(action Action) {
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
