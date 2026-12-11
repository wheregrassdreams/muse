package workspace

import (
	"math"
	"reflect"
	"testing"
)

func TestSplitLeafSingleLeaf(t *testing.T) {
	original := Pane{ID: "main", Document: Document{Path: "/main.md", CursorOffset: 3}}
	newPane := Pane{ID: "side", Document: Document{Path: "/side.md"}}

	got, ok := SplitLeaf(Leaf(original), original.ID, newPane, Vertical, .4)
	if !ok {
		t.Fatal("SplitLeaf() rejected a valid single-leaf split")
	}
	if !got.IsSplit() {
		t.Fatalf("SplitLeaf() node = %+v, want a split", got)
	}
	if got.Split.Axis != Vertical || got.Split.Ratio != .4 {
		t.Fatalf("split = axis:%q ratio:%v, want vertical/.4", got.Split.Axis, got.Split.Ratio)
	}
	first, ok := got.Split.First.Leaf()
	if !ok || !reflect.DeepEqual(first, original) {
		t.Fatalf("First leaf = %+v, %v; want %+v", first, ok, original)
	}
	next, ok := got.Split.Next.Leaf()
	if !ok || !reflect.DeepEqual(next, newPane) {
		t.Fatalf("Next leaf = %+v, %v; want %+v", next, ok, newPane)
	}
	var ids []PaneID
	got.Walk(func(pane Pane) { ids = append(ids, pane.ID) })
	if want := []PaneID{"main", "side"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("pane order = %v, want %v", ids, want)
	}
}

func TestSplitLeafNestedTarget(t *testing.T) {
	layout := Branch(Horizontal, .5,
		Leaf(Pane{ID: "left", Document: Document{Path: "/left.md"}}),
		Branch(Vertical, .6,
			Leaf(Pane{ID: "top", Document: Document{Path: "/top.md"}}),
			Leaf(Pane{ID: "bottom", Document: Document{Path: "/bottom.md"}}),
		),
	)
	newPane := Pane{ID: "new", Document: Document{Path: "/new.md"}}

	got, ok := SplitLeaf(layout, "top", newPane, Horizontal, .25)
	if !ok {
		t.Fatal("SplitLeaf() rejected a nested target")
	}
	// The root and the untouched left/bottom leaves keep their shape.
	if got.Split.Axis != Horizontal || got.Split.Ratio != .5 {
		t.Fatalf("root split = axis:%q ratio:%v, want horizontal/.5", got.Split.Axis, got.Split.Ratio)
	}
	if left, ok := got.Split.First.Leaf(); !ok || left.ID != "left" {
		t.Fatalf("root first = %+v, want left leaf", got.Split.First)
	}
	nested := got.Split.Next
	if nested.Split == nil || nested.Split.Axis != Vertical || nested.Split.Ratio != .6 {
		t.Fatalf("nested split = %+v, want vertical/.6", nested)
	}
	topSplit := nested.Split.First
	if topSplit.Split == nil || topSplit.Split.Axis != Horizontal || topSplit.Split.Ratio != .25 {
		t.Fatalf("target split = %+v, want horizontal/.25", topSplit)
	}
	if first, _ := topSplit.Split.First.Leaf(); first.ID != "top" {
		t.Fatalf("target split first = %+v, want top", topSplit.Split.First)
	}
	if next, _ := topSplit.Split.Next.Leaf(); !reflect.DeepEqual(next, newPane) {
		t.Fatalf("target split next = %+v, want %+v", topSplit.Split.Next, newPane)
	}
	if bottom, ok := nested.Split.Next.Leaf(); !ok || bottom.ID != "bottom" {
		t.Fatalf("nested next = %+v, want bottom leaf", nested.Split.Next)
	}

	var ids []PaneID
	got.Walk(func(pane Pane) { ids = append(ids, pane.ID) })
	if want := []PaneID{"left", "top", "new", "bottom"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("pane order = %v, want %v", ids, want)
	}
}

func TestSplitLeafRejectsUnknownTarget(t *testing.T) {
	layout := variantTestTree()
	got, ok := SplitLeaf(layout, "missing", Pane{ID: "new"}, Horizontal, .5)
	if ok {
		t.Fatalf("SplitLeaf() accepted absent target: %+v", got)
	}
	if !reflect.DeepEqual(got, layout) {
		t.Fatalf("rejected split changed layout = %+v, want %+v", got, layout)
	}
}

func TestSplitLeafRejectsDuplicatePane(t *testing.T) {
	layout := variantTestTree()
	got, ok := SplitLeaf(layout, "left", Pane{ID: "bottom"}, Horizontal, .5)
	if ok {
		t.Fatalf("SplitLeaf() accepted duplicate pane id: %+v", got)
	}
	if !reflect.DeepEqual(got, layout) {
		t.Fatalf("rejected split changed layout = %+v, want %+v", got, layout)
	}

	if _, ok := SplitLeaf(layout, "left", Pane{ID: ""}, Horizontal, .5); ok {
		t.Fatal("SplitLeaf() accepted an empty new pane id")
	}
	if _, ok := SplitLeaf(layout, "", Pane{ID: "new"}, Horizontal, .5); ok {
		t.Fatal("SplitLeaf() accepted an empty target id")
	}
}

func TestSplitLeafRejectsInvalidAxisAndRatio(t *testing.T) {
	layout := Leaf(Pane{ID: "main", Document: Document{Path: "/main.md"}})
	valid := Pane{ID: "new"}
	axes := []Axis{"", "diagonal", "HORIZONTAL"}
	for _, axis := range axes {
		if _, ok := SplitLeaf(layout, "main", valid, axis, .5); ok {
			t.Fatalf("SplitLeaf() accepted axis %q", axis)
		}
	}
	ratios := []float64{0, 1, -.1, 1.1, math.NaN(), math.Inf(1), math.Inf(-1)}
	for _, ratio := range ratios {
		if _, ok := SplitLeaf(layout, "main", valid, Horizontal, ratio); ok {
			t.Fatalf("SplitLeaf() accepted ratio %v", ratio)
		}
	}
}

func TestSplitLeafRejectsMalformedLayout(t *testing.T) {
	pane := Pane{ID: "main", Document: Document{Path: "/main.md"}}
	invalid := []LayoutNode{
		{},
		{Pane: &pane, Split: &Split{Axis: Horizontal, Ratio: .5}},
		Branch(Horizontal, 0, Leaf(pane), Leaf(Pane{ID: "other"})),
		Branch("diagonal", .5, Leaf(pane), Leaf(Pane{ID: "other"})),
		Branch(Horizontal, .5, Leaf(pane), Leaf(pane)),
		Branch(Horizontal, .5, Leaf(Pane{ID: ""}), Leaf(Pane{ID: "other"})),
	}
	for i, layout := range invalid {
		if got, ok := SplitLeaf(layout, "main", Pane{ID: "new"}, Vertical, .5); ok {
			t.Fatalf("case %d: SplitLeaf() accepted malformed layout: %+v", i, got)
		}
	}
}

func TestSplitLeafDoesNotMutateOriginal(t *testing.T) {
	layout := variantTestTree()
	before := variantTestTree()
	got, ok := SplitLeaf(layout, "bottom", Pane{ID: "new", Document: Document{Path: "/new.md"}}, Vertical, .5)
	if !ok {
		t.Fatal("SplitLeaf() rejected a valid nested split")
	}
	if !reflect.DeepEqual(layout, before) {
		t.Fatalf("SplitLeaf() mutated input: got %+v, want %+v", layout, before)
	}
	// Every node in the result is a clone, so mutating it cannot reach the
	// input tree through a shared pointer.
	if got.Split == layout.Split || got.Split.First.Pane == layout.Split.First.Pane {
		t.Fatal("SplitLeaf() result shares nodes with the input layout")
	}
	got.Split.First.Pane.Document.Path = "/changed.md"
	if layout.Split.First.Pane.Document.Path == "/changed.md" {
		t.Fatal("mutating the result changed the input layout")
	}
	if !reflect.DeepEqual(layout, before) {
		t.Fatalf("mutating the result changed input: got %+v, want %+v", layout, before)
	}
}
