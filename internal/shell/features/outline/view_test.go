package outline

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

func TestRenderClickEmitsSelectHeadingAction(t *testing.T) {
	var actions []Action
	handle := NewHandle()
	handle.SyncActiveHeading([]Heading{{Level: 1, Text: "Overview", Offset: 12}}, 12)
	model := ViewModel{
		Headings: []Heading{{Level: 1, Text: "Overview", Offset: 12}, {Level: 2, Text: "Details", Offset: 48}},
	}
	tester := ui.NewTester(func(c *ui.Context) {
		handle.Render(c, model, func(action Action) { actions = append(actions, action) })
	}, 360, 180)
	tester.Frame()
	if err := tester.Click("Details"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0] != (Action{Kind: SelectHeading, Offset: 48}) {
		t.Fatalf("actions = %+v, want select-heading at byte offset 48", actions)
	}
}

func TestStateOwnsSelectionAndScroll(t *testing.T) {
	headings := make([]Heading, 24)
	for i := range headings {
		headings[i] = Heading{Level: i%3 + 1, Text: fmt.Sprintf("Heading %02d", i), Offset: i * 10}
	}
	handle := NewHandle()
	handle.SyncActiveHeading(headings, 50)
	model := ViewModel{Headings: headings}
	tester := ui.NewTester(func(c *ui.Context) { handle.Render(c, model, nil) }, 360, 180)
	tester.Frame()
	if !tester.HasText("Heading 05") {
		t.Fatalf("active row missing: %q", tester.Texts())
	}
	tester.Scroll(120, 120, 0, 140)
	tester.Frame()
	if handle.state.scroll.Y <= 0 {
		t.Fatalf("panel-owned scroll state did not receive wheel position: %v", handle.state.scroll.Y)
	}
}

func TestRenderSnapshotSynchronizesCaretAndRoutesSelection(t *testing.T) {
	headings := []Heading{
		{Level: 1, Text: "Overview", Offset: 12},
		{Level: 2, Text: "Details", Offset: 48},
	}
	handle := NewHandle()
	var actions []Action
	tester := ui.NewTester(func(c *ui.Context) {
		handle.RenderSnapshot(c, Snapshot{Headings: headings, Caret: 48}, func(action Action) {
			actions = append(actions, action)
		})
	}, 360, 180)
	tester.Frame()
	if handle.state.activeRow != 1 {
		t.Fatalf("active row = %d, want caret's heading row 1", handle.state.activeRow)
	}
	if err := tester.Click("Overview"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0] != (Action{Kind: SelectHeading, Offset: 12}) {
		t.Fatalf("actions = %+v, want typed selection at source offset 12", actions)
	}
}

func TestRenderEmptyOutline(t *testing.T) {
	handle := NewHandle()
	tester := ui.NewTester(func(c *ui.Context) { handle.Render(c, ViewModel{}, nil) }, 320, 160)
	tester.Frame()
	if !tester.HasText(i18n.DocumentNoHeading()) {
		t.Fatalf("empty state missing: %q", tester.Texts())
	}
}

// TestTheWholeRowIsTheClickTarget: the mark is a 14 × 2.5 DIP tick, but the
// hand still gets the full width of the panel and the whole readable row.
func TestTheWholeRowIsTheClickTarget(t *testing.T) {
	headings := []Heading{{Level: 1, Text: "Overview", Offset: 12}, {Level: 2, Text: "Details", Offset: 48}}
	handle := NewHandle()
	var actions []Action
	tester := ui.NewTester(func(c *ui.Context) {
		handle.Render(c, ViewModel{Headings: headings}, func(action Action) { actions = append(actions, action) })
	}, 360, 180)
	tester.Frame()
	tester.ClickAt(320, 13) // far to the right of the tick, still inside row 0
	if len(actions) != 1 || actions[0] != (Action{Kind: SelectHeading, Offset: 12}) {
		t.Fatalf("a click past the tick dispatched %+v, want row 0's select-heading", actions)
	}
}

// TestHoverGrowsOnlyTheTickUnderThePointer: a hover expands its own tick and
// leaves the neighbours exactly where they were; when the pointer leaves, the
// tick settles back to the inactive mark instead of disappearing.
func TestHoverGrowsOnlyTheTickUnderThePointer(t *testing.T) {
	headings := []Heading{
		{Level: 1, Text: "Overview", Offset: 0},
		{Level: 2, Text: "Details", Offset: 20},
		{Level: 3, Text: "Deep", Offset: 40},
	}
	handle := NewHandle()
	handle.SyncActiveHeading(headings, 20)
	tester := ui.NewTester(func(c *ui.Context) { handle.Render(c, ViewModel{Headings: headings}, nil) }, 360, 180)
	tester.Frame()
	if got := handle.state.ticks[1].length.Value; got != TickLength+TickActiveLengthDelta {
		t.Fatalf("the active tick rests at %.2f, want %.2f", got, TickLength+TickActiveLengthDelta)
	}
	tester.Move(320, 13) // row 0, away from the tick itself
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	if got := handle.state.ticks[0].length.Value; got <= TickLength {
		t.Fatalf("the hovered tick is %.2f long, want longer than the resting %.2f", got, TickLength)
	}
	if got := handle.state.ticks[1].length.Value; got != TickLength+TickActiveLengthDelta {
		t.Fatalf("hovering the first tick moved the active neighbour to %.2f, want it stayed at %.2f", got, TickLength+TickActiveLengthDelta)
	}
	if got := handle.state.ticks[2].length.Value; got != TickLength {
		t.Fatalf("hovering the first tick moved the third to %.2f, want it stayed at %.2f", got, TickLength)
	}
	tester.Move(320, 170) // out of the rows
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	if got := handle.state.ticks[0]; got.length.Value != TickLength || got.height.Value != TickHeight || got.ink.Value != InactiveInk {
		t.Fatalf("after the pointer left, tick 0 rests at %.2f × %.2f ink %.3f, want %.2f × %.2f ink %.3f",
			got.length.Value, got.height.Value, got.ink.Value, TickLength, TickHeight, InactiveInk)
	}
}
