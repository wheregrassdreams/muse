package tabstriplegacy

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func reorderTester(tabs []Tab, drag *DragState, actions *[]Action) *ui.Tester {
	model := ViewModel{Mode: Card, Style: Floating, ShowHome: true, Drag: drag, Tabs: tabs}
	return ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(action Action) {
				if actions != nil {
					*actions = append(*actions, action)
				}
			})
		})
	}, 900, 120, ui.TesterOptions{})
}

func step(tester *ui.Tester, x, y float32) {
	tester.MoveTo(ui.Point{X: x, Y: y})
	tester.Frame()
}

// The trigger sits on the edge the hand enters a pill through: its left edge
// going right, its right edge coming back, a bias inside in both cases. So the
// place changes as soon as the pointer is over the neighbour — not a whole pill
// later at the far edge — and the band between the two entries is the pill's
// body, which cannot flap.
func TestThePlaceChangesAtTheEnteredEdge(t *testing.T) {
	widths := []float32{180, 160, 160}
	rest := restPlaces(widths)
	const dragged, gamma = 1, 2
	bias := reorderEdgeBias * widths[gamma]

	firstChange := func(from, to, stride float32, forward bool) float32 {
		last := dropIndex(from, widths, rest, dragged, forward)
		for x := from; stride > 0 && x <= to || stride < 0 && x >= to; x += stride {
			if got := dropIndex(x, widths, rest, dragged, forward); got != last {
				return x
			}
		}
		return -1
	}
	// Going right: the pointer enters Gamma through its left edge.
	if got := firstChange(rest[gamma]-60, rest[gamma]+60, 0.5, true); abs32(got-(rest[gamma]+bias)) > 1 {
		t.Fatalf("going right the place changed at %.1f, want %.1f (a bias inside Gamma's left edge %.1f)",
			got, rest[gamma]+bias, rest[gamma])
	}
	// Coming back: it enters Gamma through its right edge.
	right := rest[gamma] + widths[gamma]
	if got := firstChange(right+60, right-60, -0.5, false); abs32(got-(right-bias)) > 1 {
		t.Fatalf("coming back the place changed at %.1f, want %.1f (a bias inside Gamma's right edge %.1f)",
			got, right-bias, right)
	}
	// Parked inside the body, between the two entries, the place holds
	// whichever way the hand was last going.
	parked := rest[gamma] + widths[gamma]/2
	if got := dropIndex(parked, widths, rest, dragged, true); got != 2 {
		t.Fatalf("parked at %.1f going right the place is %d, want 2", parked, got)
	}
	if got := dropIndex(parked, widths, rest, dragged, false); got != 1 {
		t.Fatalf("parked at %.1f going left the place is %d, want 1", parked, got)
	}
}

// The first place is entered like any other, through the first pill's right
// edge: coming back to it fires just inside that edge, not at the pill's left
// edge, which is where it used to fire — a whole pill too far.
func TestTheFirstPlaceIsTakenInsideTheFirstPillsRightEdge(t *testing.T) {
	widths := []float32{180, 89.56}
	rest := restPlaces(widths)
	right := rest[0] + widths[0]
	bias := reorderEdgeBias * widths[0]
	if got := dropIndex(right-bias-1, widths, rest, 1, false); got != 0 {
		t.Fatalf("a bias inside Home's right edge (%.1f): index %d, want 0", right-bias-1, got)
	}
	if got := dropIndex(right-bias+1, widths, rest, 1, false); got != 1 {
		t.Fatalf("past the bias (%.1f): index %d, want 1", right-bias+1, got)
	}
	// Going the other way the first place is left through Home's left edge.
	left := rest[0]
	if got := dropIndex(left+bias-1, widths, rest, 1, true); got != 0 {
		t.Fatalf("short of Home's left edge (%.1f): index %d, want 0", left+bias-1, got)
	}
	if got := dropIndex(left+bias+1, widths, rest, 1, true); got != 1 {
		t.Fatalf("a bias inside Home's left edge (%.1f): index %d, want 1", left+bias+1, got)
	}
}

// A full drag still reorders every tab, one place at a time.
func TestAFullDragReordersEveryTabInOrder(t *testing.T) {
	drag := &DragState{}
	var actions []Action
	tester := reorderTester([]Tab{
		{ID: "a", Title: "Alpha", Active: true},
		{ID: "b", Title: "Beta"},
		{ID: "c", Title: "Gamma"},
		{ID: "d", Title: "Delta"},
	}, drag, &actions)
	tester.Frame()
	first, _ := tester.Find("Alpha")
	y := first.Y + first.H/2
	tester.Press(ui.Point{X: first.X + first.W/2, Y: y}, 0)
	var seen []int
	for x := first.X + first.W/2; x < 1600; x += 3 {
		step(tester, x, y)
		if n := drag.Index; len(seen) == 0 || n != seen[len(seen)-1] {
			seen = append(seen, n)
		}
	}
	// The places the hand passed, measured while the drag is live: letting go
	// settles the strip and resets the state.
	if len(seen) > 0 && seen[0] < 0 {
		seen = seen[1:]
	}
	// Let go over the strip: a drop needs the pointer on the bar.
	tester.Release(ui.Point{X: 880, Y: y})
	tester.Frame()
	if len(seen) < 2 {
		t.Fatalf("the drag never moved: %v", seen)
	}
	for i := 1; i < len(seen); i++ {
		if seen[i] != seen[i-1]+1 {
			t.Fatalf("the drag visited %v, want every place in order and none skipped", seen)
		}
	}
	if seen[len(seen)-1] != 3 {
		t.Fatalf("the drag ended at place %d, want 3 (past the last pill)", seen[len(seen)-1])
	}
	if len(actions) != 1 || actions[0].Kind != MoveTab || actions[0].Index != seen[len(seen)-1] {
		t.Fatalf("the drop asked for %+v, want one MoveTab to %d", actions, len(seen)-1)
	}
}

// The last pill can still be carried past the strip's end: its place stays the
// end, and letting go there asks for the order it shows.
func TestTheLastPillDragsOutToTheEnd(t *testing.T) {
	drag := &DragState{}
	tester := reorderTester([]Tab{
		{ID: "a", Title: "Alpha", Active: true},
		{ID: "b", Title: "Beta"},
		{ID: "c", Title: "Gamma"},
	}, drag, nil)
	tester.Frame()
	gamma, _ := tester.Find("Gamma")
	y := gamma.Y + gamma.H/2
	tester.Press(ui.Point{X: gamma.X + gamma.W/2, Y: y}, 0)
	step(tester, gamma.X+gamma.W+40, y)
	if drag.Index != 2 {
		t.Fatalf("the last pill dragged past the end sits at %d, want 2", drag.Index)
	}
}

var _ = ui.Context{}
