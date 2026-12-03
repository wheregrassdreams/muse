package vaulthome

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// anchorFixture renders an overview of four notes at a fixed page width and
// records the action each click emits.
func anchorFixture(t *testing.T, mode Mode) (*ui.Tester, *GridState, *[]Action) {
	t.Helper()
	state := &GridState{}
	actions := &[]Action{}
	cards := []Card{
		{Path: "alpha.md", Title: "Alpha"},
		{Path: "beta.md", Title: "Beta"},
		{Path: "gamma.md", Title: "Gamma"},
		{Path: "delta.md", Title: "Delta"},
	}
	var scroll ui.ScrollState
	model := ViewModel{
		Title: "All notes", CountLabel: "4 notes", Mode: mode,
		Width: 552, Cards: cards, Revision: 1, Grid: state, Scroll: &scroll,
	}
	tester := ui.NewTester(func(c *ui.Context) {
		Render(c, model, func(action Action) { *actions = append(*actions, action) })
	}, 900, 720)
	for i := 0; i < 4; i++ {
		tester.Frame()
	}
	return tester, state, actions
}

// TestClickingACardCarriesTheCardsRect: the open transition starts from the
// sheet the reader clicked. The action carries the whole card in window DIPs,
// with the radius it showed — not the pointer, not the window, and not a rect
// a later frame would have.
func TestClickingACardCarriesTheCardsRect(t *testing.T) {
	tester, state, actions := anchorFixture(t, Grid)
	cardRect, ok := tester.Find("Alpha")
	if !ok {
		t.Fatalf("no Alpha card; texts=%q", tester.Texts())
	}
	if err := tester.Click("Alpha"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if len(*actions) != 1 {
		t.Fatalf("clicking one card emitted %d actions: %+v", len(*actions), *actions)
	}
	action := (*actions)[0]
	if action.Kind != OpenNote || action.Path != "alpha.md" {
		t.Fatalf("action = %+v, want OpenNote alpha.md", action)
	}
	anchor := action.Anchor
	if anchor.W <= 0 || anchor.H <= 0 {
		t.Fatalf("the action carries no card rect: %+v", anchor)
	}
	if !sameRect(anchor, cardRect) {
		t.Fatalf("anchor %+v is not the card that was clicked %+v", anchor, cardRect)
	}
	if !anchor.Contains(cardRect.X+cardRect.W/2, cardRect.Y+cardRect.H/2) {
		t.Fatalf("anchor %+v does not hold the spot the click landed on", anchor)
	}
	// A card is a whole sheet, not a line of type and not the window.
	if anchor.H < 120 {
		t.Fatalf("anchor %+v is too short to be a sheet", anchor)
	}
	cardW := state.CardWidth()
	if math.Abs(float64(anchor.W-cardW)) > 1 {
		t.Fatalf("anchor width = %.1f, want the card column %.1f", anchor.W, cardW)
	}
	if action.AnchorRadius != cardRadius {
		t.Fatalf("anchor radius = %v, want the grid card's %v", action.AnchorRadius, cardRadius)
	}
	// It is placed in the page, not at the window's corner.
	if anchor.X < 24-1 || anchor.Y < homeBodyTop-1 {
		t.Fatalf("anchor %+v is not where the grid drew the first card", anchor)
	}
}

// TestClickingAListRowCarriesTheRowsRect: the compact list opens the same way,
// from the row's shorter sheet with its own radius.
func TestClickingAListRowCarriesTheRowsRect(t *testing.T) {
	tester, state, actions := anchorFixture(t, List)
	title, ok := tester.Find("Beta")
	if !ok {
		t.Fatalf("no Beta row; texts=%q", tester.Texts())
	}
	if err := tester.Click("Beta"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if len(*actions) != 1 {
		t.Fatalf("clicking one row emitted %d actions: %+v", len(*actions), *actions)
	}
	action := (*actions)[0]
	if action.Kind != OpenNote || action.Path != "beta.md" {
		t.Fatalf("action = %+v, want OpenNote beta.md", action)
	}
	if !rectHolds(action.Anchor, title) {
		t.Fatalf("anchor %+v does not hold the title it was clicked on %+v", action.Anchor, title)
	}
	if action.Anchor.H < 64-1 || action.Anchor.H > 80 {
		t.Fatalf("row anchor height = %.1f, want a single row's ~64", action.Anchor.H)
	}
	if action.Anchor.W < state.CardWidth() && action.Anchor.W < 500 {
		t.Fatalf("row anchor width = %.1f, want the row's whole width", action.Anchor.W)
	}
	if action.AnchorRadius != rowRadius {
		t.Fatalf("anchor radius = %v, want the list row's %v", action.AnchorRadius, rowRadius)
	}
}

// rectHolds reports whether the text box sits inside the rect, with the
// one-DIP slack a shaper's rounding can need.
func rectHolds(rect, inner ui.Rect) bool {
	const slack = 1
	return inner.X >= rect.X-slack && inner.Y >= rect.Y-slack &&
		inner.X+inner.W <= rect.X+rect.W+slack && inner.Y+inner.H <= rect.Y+rect.H+slack
}

// sameRect reports whether two rects are the same within a DIP: the grid's
// column width is fractional, and the frame it committed rounds.
func sameRect(a, b ui.Rect) bool {
	const slack = 1
	return math.Abs(float64(a.X-b.X)) <= slack && math.Abs(float64(a.Y-b.Y)) <= slack &&
		math.Abs(float64(a.W-b.W)) <= slack && math.Abs(float64(a.H-b.H)) <= slack
}
