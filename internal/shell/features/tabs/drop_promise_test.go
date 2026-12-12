package tabs

import (
	"slices"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The strip has one decision about where a drop lands: the place the gap is
// drawn at. These tests read that place off the painted gap and compare it
// with the order a release asks the host for. The gap is the promise; a
// release that asks for a different place is the bug this file pins.

// stripOrigin returns the window x of the strip content's start, measured
// from a pill at rest. The content scrolls as a whole, so the origin already
// carries the scroll offset.
func stripOrigin(tester *ui.Tester, tabs []Tab, widths []float32) (float32, bool) {
	rest := restPlaces(widths)
	for i, tab := range tabs {
		r, ok := tester.Find(tab.Title)
		if !ok || abs32(r.W-widths[i]) > 0.5 {
			// A pill the viewport cuts is narrower than its pill; its X is the
			// clip's edge, not its place.
			continue
		}
		return r.X - rest[i], true
	}
	return 0, false
}

// gapPlace reads the place the gap is painted at and maps it back to the
// strip's own notion of a place. It reports ok false when the gap is scrolled
// out of the viewport: an indicator nobody can see promises nothing.
func gapPlace(t *testing.T, tester *ui.Tester, tabs []Tab, widths []float32, dragged int, origin float32) (int, bool) {
	t.Helper()
	r, found := tester.Find(dropGapProbe)
	if !found || abs32(r.W-widths[dragged]) > 0.5 || r.H <= 0 {
		return 0, false
	}
	got := r.X - origin
	for place := 0; place < len(tabs); place++ {
		_, x := flowLayout(tabs, widths, dragged, place, widths[dragged])
		if abs32(x-got) <= 0.5 {
			return place, true
		}
	}
	t.Fatalf("the gap is painted at %.1f, which is no place in the strip", got)
	return 0, false
}

// sweepStrip drags the pill at dragged from its own place to each pointer
// position across the strip in turn, reads the promise, releases there, and
// checks the release asked for exactly that place. It is the same decision
// read twice: once from the paint, once from the action.
// measureStripWidths sizes every pill the way the strip does, with room for
// all of them: a pill scrolled out of a narrow viewport is still that wide.
func measureStripWidths(t *testing.T, tabs []Tab) []float32 {
	t.Helper()
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(ViewModel{Mode: Card, Style: Floating, ShowHome: true, Tabs: tabs}, func(Action) {})
		})
	}, 1600, 120, ui.TesterOptions{})
	tester.Frame()
	widths := make([]float32, len(tabs))
	for i, tab := range tabs {
		r, ok := tester.Find(tab.Title)
		if !ok || r.W <= 0 {
			t.Fatalf("the strip does not show %q", tab.Title)
		}
		widths[i] = r.W
	}
	return widths
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
func sweepStrip(t *testing.T, width int, tabs []Tab, dragged int, scroll *ui.ScrollState, step float32) (positions int) {
	t.Helper()
	dropGapProbe = "tab-drop-gap"
	t.Cleanup(func() { dropGapProbe = "" })

	drag := &DragState{}
	var actions []Action
	model := ViewModel{Mode: Card, Style: Floating, ShowHome: true, Drag: drag, Tabs: tabs, Scroll: scroll}
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(action Action) { actions = append(actions, action) })
		})
	}, width, 120, ui.TesterOptions{})
	tester.Frame()

	widths := measureStripWidths(t, tabs)
	origin, ok := stripOrigin(tester, tabs, widths)
	if !ok {
		t.Fatal("the strip has no resting pill to measure its content from")
	}
	start := rects(tester, tabs[dragged].Title)[tabs[dragged].Title]
	pressX, pressY := start.X+start.W/2, start.Y+start.H/2

	// Boundary positions first, then the sweep. The release happens at the
	// same position the promise was read at, as a hand does when it stops
	// before letting go.
	positionsToTry := []float32{1, float32(width - 2), pressX}
	for x := float32(step); x < float32(width)-step; x += step {
		positionsToTry = append(positionsToTry, x)
	}

	for _, x := range positionsToTry {
		drag = &DragState{}
		model.Drag = drag
		actions = nil
		tester.Frame()

		tester.Press(pressX, pressY)
		// Cross the drag threshold on the way to x, so the direction of travel
		// is the one a hand approaching x from this side would have.
		if x >= pressX {
			tester.Move(pressX+8, pressY)
		} else {
			tester.Move(pressX-8, pressY)
		}
		tester.Move(x, pressY)

		promised, visible := gapPlace(t, tester, tabs, widths, dragged, origin)
		if drag.Index < 0 {
			t.Fatalf("at x=%.0f the strip shows no place at all", x)
		}
		if visible && promised != drag.Index {
			t.Fatalf("at x=%.0f the gap is drawn at place %d but the strip stored place %d",
				x, promised, drag.Index)
		}
		if !visible {
			// The gap is outside the viewport; still the release must keep the
			// place the strip decided.
			promised = drag.Index
		}
		if scroll == nil {
			// The four boundaries a reorder is easiest to get wrong at: the
			// first place, the last place, and the dragged pill's own slot
			// (which is also the no-op move).
			switch x {
			case 1:
				if promised != 0 {
					t.Fatalf("at the far left the gap shows place %d, want 0", promised)
				}
			case float32(width - 2):
				if promised != len(tabs)-1 {
					t.Fatalf("at the far right the gap shows place %d, want %d", promised, len(tabs)-1)
				}
			case pressX:
				if promised != dragged {
					t.Fatalf("on the pill's own slot the gap shows place %d, want %d", promised, dragged)
				}
			}
		}

		tester.Release(x, pressY)
		tester.Frame()
		if len(actions) != 1 || actions[0].Kind != MoveTab {
			t.Fatalf("at x=%.0f the release asked for %+v, want one MoveTab", x, actions)
		}
		if actions[0].Index != promised {
			t.Fatalf("at x=%.0f the gap promised place %d but the release asked for %d",
				x, promised, actions[0].Index)
		}
		want := moveTabTo(tabs, tabs[dragged].ID, promised)
		if got := moveTabTo(tabs, actions[0].TabID, actions[0].Index); !slices.Equal(tabIDs(got), tabIDs(want)) {
			t.Fatalf("at x=%.0f the release orders %v, the gap promised %v", x, tabIDs(got), tabIDs(want))
		}
		positions++
	}
	return positions
}

func tabIDs(tabs []Tab) []string {
	ids := make([]string, len(tabs))
	for i, tab := range tabs {
		ids[i] = tab.ID
	}
	return ids
}

// TestEveryPointerPositionReleasesAtTheGap sweeps the whole strip, including
// both ends and the dragged pill's own slot, and asserts the release asks for
// the place the gap showed. The four cases that used to produce "no change"
// are the ends, the own slot and the no-op move, which the sweep visits.
func TestEveryPointerPositionReleasesAtTheGap(t *testing.T) {
	tabs := []Tab{
		{ID: "a", Title: "Alpha", Active: true},
		{ID: "b", Title: "Beta"},
		{ID: "c", Title: "Gamma"},
		{ID: "d", Title: "Delta"},
		{ID: "e", Title: "Epsilon"},
	}
	const width, dragged = 720, 2
	n := sweepStrip(t, width, tabs, dragged, nil, 6)
	t.Logf("%d pointer positions across the strip: the gap's place and the release's place agreed at every one", n)
}

// TestTheScrolledStripReleasesAtTheGap does the same with the content already
// scrolled: the pointer is in the viewport and the pills are in the content,
// so a release that dropped the scroll offset would ask for a place the gap
// never showed.
func TestTheScrolledStripReleasesAtTheGap(t *testing.T) {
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
	const width, dragged = 420, 3
	n := sweepStrip(t, width, tabs, dragged, scroll, 6)
	t.Logf("%d pointer positions with the strip scrolled by %.0f: the two places agreed at every one", n, scroll.X)
}

// TestAReleaseKeepsTheSwapTheGapShows is the hand's own case: drag Beta over
// Gamma until the gap shows the swap, then let go back over Beta's own slot
// without a frame in between. A fresh reading of the release point would put
// Beta back where it started; the gap had already promised the swap, so the
// order must be the gap's.
func TestAReleaseKeepsTheSwapTheGapShows(t *testing.T) {
	dropGapProbe = "tab-drop-gap"
	t.Cleanup(func() { dropGapProbe = "" })

	tabs := []Tab{
		{ID: "a", Title: "Alpha", Active: true},
		{ID: "b", Title: "Beta"},
		{ID: "c", Title: "Gamma"},
		{ID: "d", Title: "Delta"},
	}
	drag := &DragState{}
	var actions []Action
	model := ViewModel{Mode: Card, Style: Floating, ShowHome: true, Drag: drag, Tabs: tabs}
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(action Action) { actions = append(actions, action) })
		})
	}, 720, 120, ui.TesterOptions{})
	tester.Frame()

	widths := make([]float32, len(tabs))
	for i, tab := range tabs {
		r, ok := tester.Find(tab.Title)
		if !ok {
			t.Fatalf("the strip does not show %q", tab.Title)
		}
		widths[i] = r.W
	}
	origin, ok := stripOrigin(tester, tabs, widths)
	if !ok {
		t.Fatal("the strip has no resting pill to measure its content from")
	}
	beta := rects(tester, "Beta")["Beta"]
	gamma := rects(tester, "Gamma")["Gamma"]
	ownX, ownY := beta.X+beta.W/2, beta.Y+beta.H/2
	overX := gamma.X + gamma.W/2

	tester.Press(ownX, ownY)
	tester.Move(overX, ownY)
	tester.Frame()
	// One more move inside Gamma, so the frame after the strip first sees the
	// drag paints the gap: a pointer that stops dead may not ask for another.
	tester.Move(overX+1, ownY)
	promised, visible := gapPlace(t, tester, tabs, widths, 1, origin)
	if !visible || promised != 2 || drag.Index != 2 {
		t.Fatalf("the gap shows place %d (visible=%v), stored %d, want the swap at 2", promised, visible, drag.Index)
	}

	// Let go back over Beta's own slot: the release point alone says "stay",
	// the gap already says "swap".
	tester.Release(ownX, ownY)
	tester.Frame()
	if len(actions) != 1 || actions[0].Kind != MoveTab || actions[0].TabID != "b" {
		t.Fatalf("actions = %+v, want one MoveTab of b", actions)
	}
	if actions[0].Index != promised {
		t.Fatalf("the gap promised place %d, the release asked for %d", promised, actions[0].Index)
	}
	want := []string{"a", "c", "b", "d"}
	if got := tabIDs(moveTabTo(tabs, actions[0].TabID, actions[0].Index)); !slices.Equal(got, want) {
		t.Fatalf("the release ordered %v, the gap promised %v", got, want)
	}
}

// TestADropOnTheTabsOwnPlaceChangesNothing is the no-op boundary: the gap
// stands in the pill's own slot, so the release must ask for that slot and
// leave the order alone rather than counting it twice.
func TestADropOnTheTabsOwnPlaceChangesNothing(t *testing.T) {
	dropGapProbe = "tab-drop-gap"
	t.Cleanup(func() { dropGapProbe = "" })

	tabs := []Tab{
		{ID: "a", Title: "Alpha", Active: true},
		{ID: "b", Title: "Beta"},
		{ID: "c", Title: "Gamma"},
	}
	drag := &DragState{}
	var actions []Action
	model := ViewModel{Mode: Card, Style: Floating, ShowHome: true, Drag: drag, Tabs: tabs}
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(action Action) { actions = append(actions, action) })
		})
	}, 600, 120, ui.TesterOptions{})
	tester.Frame()

	widths := make([]float32, len(tabs))
	for i, tab := range tabs {
		r, _ := tester.Find(tab.Title)
		widths[i] = r.W
	}
	origin, _ := stripOrigin(tester, tabs, widths)
	beta := rects(tester, "Beta")["Beta"]
	x, y := beta.X+beta.W/2, beta.Y+beta.H/2

	tester.Press(x, y)
	tester.Move(x+8, y)
	tester.Move(x, y)
	promised, visible := gapPlace(t, tester, tabs, widths, 1, origin)
	if !visible || promised != 1 {
		t.Fatalf("the gap shows place %d (visible=%v), want Beta's own place 1", promised, visible)
	}

	tester.Release(x, y)
	tester.Frame()
	if len(actions) != 1 || actions[0].Kind != MoveTab || actions[0].Index != 1 {
		t.Fatalf("actions = %+v, want one MoveTab to 1", actions)
	}
	if got := tabIDs(moveTabTo(tabs, actions[0].TabID, actions[0].Index)); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Fatalf("dropping on the pill's own place ordered %v, want no change", got)
	}
}
