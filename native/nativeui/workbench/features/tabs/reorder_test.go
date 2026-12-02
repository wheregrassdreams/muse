package tabs

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
)

// reorderTester draws the strip with its reorder state so a drag can be walked
// frame by frame, and hands back the tester before anything is pressed: the
// pills' rects are then their resting places.
func reorderTester(tabs []Tab, drag *DragState, actions *[]Action) *ui.Tester {
	model := ViewModel{Mode: Card, Style: Floating, ShowHome: true, Drag: drag, Tabs: tabs}
	return ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Padding(0).Children(func() {
			Render(c, model, func(action Action) {
				if actions != nil {
					*actions = append(*actions, action)
				}
			})
		})
	}, 900, 120, ui.TesterOptions{})
}

// The trigger straddles the seam, not the pill's middle: taking Gamma's place
// needs the pointer twelve per cent past the seam, and giving it back needs it
// twelve per cent short of the same seam, so the hand crosses the same distance
// either way. The dead band between the two is twice that, so a hand resting in
// it cannot make the gap flutter.
func TestTheReorderTriggerIsEdgeBiasedAndHysteretic(t *testing.T) {
	drag := &DragState{}
	tester := reorderTester([]Tab{
		{ID: "a", Title: "Alpha", Active: true},
		{ID: "b", Title: "Beta"},
		{ID: "c", Title: "Gamma"},
		{ID: "d", Title: "Delta"},
	}, drag, nil)
	tester.Frame()

	beta, _ := tester.Find("Beta")
	gamma, _ := tester.Find("Gamma")
	y := beta.Y + beta.H/2
	// The pill the pointer enters, measured from the place it rests at: the
	// gap opening on the way must not move the boundary the hand is crossing.
	at := func(into float32) float32 { return gamma.X + into*gamma.W }

	tester.Press(beta.X+beta.W/2, y)
	step(tester, at(0.05), y)
	if drag.Index != 1 {
		t.Fatalf("a twentieth into Gamma put the gap at %d, want 1: no swap yet", drag.Index)
	}
	steps := []struct {
		name  string
		into  float32
		index int
	}{
		{"short of the seam", 0.11, 1},
		{"past the seam", 0.14, 2},
		{"half in", 0.49, 2},
		// Now walking back: the return boundary is a bias short of the seam.
		{"still past the seam", 0.05, 2},
		{"on the seam", 0.00, 2},
		{"short of the seam", -0.11, 2},
		{"under the return edge", -0.14, 1},
		{"back at the edge", -0.30, 1},
	}
	for _, tc := range steps {
		step(tester, at(tc.into), y)
		if drag.Index != tc.index {
			t.Fatalf("%s (%.0f%% into Gamma): gap at %d, want %d", tc.name, tc.into*100, drag.Index, tc.index)
		}
	}
}

// A pointer parked on the trigger's boundary must settle once, not flip the
// gap every frame. Without the hysteresis the same jitter would toggle it.
func TestAReorderParkedOnTheBoundarySettles(t *testing.T) {
	drag := &DragState{}
	tester := reorderTester([]Tab{
		{ID: "a", Title: "Alpha", Active: true},
		{ID: "b", Title: "Beta"},
		{ID: "c", Title: "Gamma"},
		{ID: "d", Title: "Delta"},
	}, drag, nil)
	tester.Frame()

	beta, _ := tester.Find("Beta")
	gamma, _ := tester.Find("Gamma")
	y := beta.Y + beta.H/2
	at := func(into float32) float32 { return gamma.X + into*gamma.W }

	tester.Press(beta.X+beta.W/2, y)
	step(tester, at(0.11), y)
	if drag.Index != 1 {
		t.Fatalf("just short of the trigger: gap at %d, want 1", drag.Index)
	}
	index, changes := drag.Index, 0
	// Jitter across the trigger boundary, inside the dead band: the gap may
	// take the place once, and must then hold it.
	for frame := 0; frame < 30; frame++ {
		into := float32(0.119)
		if frame%2 == 1 {
			into = 0.121
		}
		step(tester, at(into), y)
		if drag.Index != index {
			changes++
			index = drag.Index
		}
	}
	if changes > 1 {
		t.Fatalf("the gap changed places %d times while the pointer sat in the band", changes)
	}
	if index != 2 {
		t.Fatalf("the gap settled at %d, want 2: the trigger was crossed", index)
	}
}

// A drag across the whole strip visits every place in order: no neighbour is
// skipped, and the last pill can be left at the end.
func TestAFullDragReordersEveryTabInOrder(t *testing.T) {
	drag := &DragState{}
	var actions []Action
	tester := reorderTester([]Tab{
		{ID: "a", Title: "Alpha", Active: true},
		{ID: "b", Title: "Beta"},
		{ID: "c", Title: "Gamma"},
		{ID: "d", Title: "Delta"},
		{ID: "e", Title: "Epsilon"},
	}, drag, &actions)
	tester.Frame()

	alpha, _ := tester.Find("Alpha")
	y := alpha.Y + alpha.H/2
	tester.Press(alpha.X+alpha.W/2, y)
	// The first step past the press wakes the drag; the place is the first
	// pill's own until the pointer reaches the next one.
	step(tester, alpha.X+alpha.W/2+4, y)
	seen := []int{drag.Index}
	for x := alpha.X + 2; x < 700; x += 4 {
		step(tester, x, y)
		if drag.Index != seen[len(seen)-1] {
			seen = append(seen, drag.Index)
		}
	}
	if want := []int{0, 1, 2, 3, 4}; !reflect.DeepEqual(seen, want) {
		t.Fatalf("the drag visited %v, want every place in order %v", seen, want)
	}
	tester.Release(700, y)
	tester.Frame()
	if want := []Action{{Kind: MoveTab, TabID: "a", Index: 4}}; !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}
}

// step moves the pointer and draws the frame that judges the new place: a
// move's own settle runs before the strip has seen it.
func step(tester *ui.Tester, x, y float32) {
	tester.Move(x, y)
	tester.Frame()
}

// The trigger's numbers on a pill of a known width: a bias past the seam
// going right, the same bias short of it coming back, and twice the bias as the
// dead band. At 160 DIP that is 19.2 / 19.2 DIP with 38.4 to undo; at 240 it is
// 28.8 / 28.8 with 57.6. The old rule fired at 25% in and returned at 15% in,
// 40 / 24 with a 16 DIP band, both on the same side of the seam.
func TestTheReorderThresholdsAreEdgeBiasedByWidth(t *testing.T) {
	for _, width := range []float32{160, 240} {
		widths := []float32{width, width}
		rest := restPlaces(widths)
		neighbour := rest[1]
		cases := []struct {
			name  string
			into  float32
			held  int
			index int
		}{
			{"a tenth in", 0.10, 0, 0},
			{"past the seam", 0.13, 0, 1},
			{"half in", 0.49, 0, 1},
			{"inside the dead band", 0.10, 1, 1},
			// The first place leans inward: the seam itself is already its
			// threshold, because there is no pill before it to give the bias
			// back through.
			{"on the seam", 0.00, 1, 0},
			{"under the return edge", -0.13, 1, 0},
		}
		for _, tc := range cases {
			local := neighbour + tc.into*width
			if got := dropIndex(local, widths, rest, 0, tc.held); got != tc.index {
				t.Fatalf("width %.0f, %s (%.0f%%): index %d, want %d", width, tc.name, tc.into*100, got, tc.index)
			}
		}
	}
}

// The last pill can still be carried past the strip's end: its place stays the
// end, and letting go there asks for the order it shows.
func TestTheLastPillDragsOutToTheEnd(t *testing.T) {
	drag := &DragState{}
	var actions []Action
	tester := reorderTester([]Tab{
		{ID: "a", Title: "Alpha", Active: true},
		{ID: "b", Title: "Beta"},
		{ID: "c", Title: "Gamma"},
		{ID: "d", Title: "Delta"},
	}, drag, &actions)
	tester.Frame()

	delta, _ := tester.Find("Delta")
	y := delta.Y + delta.H/2
	tester.Press(delta.X+delta.W/2, y)
	step(tester, 700, y)
	if drag.Index != 3 {
		t.Fatalf("the last pill past the strip end sits at %d, want 3", drag.Index)
	}
	tester.Release(700, y)
	tester.Frame()
	if want := []Action{{Kind: MoveTab, TabID: "d", Index: 3}}; !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}
}

// The first place is a seam with nothing before it: a bias short of it would
// put the threshold outside the strip, where a drag cannot go. The way back to
// the first place therefore stops on the seam, while the way in still needs the
// bias — so the band is the bias wide, not the bias times two.
func TestTheFirstPlaceIsTakenAtTheStripStart(t *testing.T) {
	widths := []float32{180, 89.56}
	rest := restPlaces(widths)
	// Dragging the second pill back over the first: at the strip's start the
	// first place is already taken.
	// The front seam leans inward: half a bias into the first pill is where
	// the first place is taken, so a hand at the strip's start reaches it.
	for _, local := range []float32{0, 5, 10.5, -20} {
		if got := dropIndex(local, widths, rest, 1, 1); got != 0 {
			t.Fatalf("at local %.1f the drag should take the first place, got index %d", local, got)
		}
	}
	// Still inside the first pill past the bias, it keeps the place it had:
	// the band that stops the gap from flipping every frame.
	inside := rest[0] + reorderEdgeBias*widths[0] + 1
	if got := dropIndex(inside, widths, rest, 1, 1); got != 1 {
		t.Fatalf("at local %.1f, past the bias, the drag should keep index 1, got %d", inside, got)
	}
}
