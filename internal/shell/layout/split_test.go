package layout

import (
	"math"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/workspace"
)

func leaf(id workspace.PaneID) *Node {
	return &Node{Pane: id}
}

func splitNode(direction Direction, ratio float32, first, second *Node) *Node {
	return &Node{Direction: direction, Ratio: ratio, First: first, Second: second}
}

func TestLayoutSingleLeafFillsRect(t *testing.T) {
	tree := &Tree{Root: leaf("main")}
	rect := ui.Rect{X: 10, Y: 20, W: 300, H: 200}

	got := tree.Layout(rect, 8)
	if len(got) != 1 || got["main"] != rect {
		t.Fatalf("Layout() = %+v, want only main at %+v", got, rect)
	}
}

func TestLayoutRowUsesRatioAndGap(t *testing.T) {
	tree := &Tree{Root: splitNode(Row, .25, leaf("a"), leaf("b"))}
	got := tree.Layout(ui.Rect{W: 100, H: 40}, 10)

	wantA := ui.Rect{X: 0, Y: 0, W: 22.5, H: 40}
	wantB := ui.Rect{X: 32.5, Y: 0, W: 67.5, H: 40}
	if !rectClose(got["a"], wantA) || !rectClose(got["b"], wantB) {
		t.Fatalf("Layout() = a:%+v b:%+v, want a:%+v b:%+v", got["a"], got["b"], wantA, wantB)
	}
	if end := got["b"].X + got["b"].W; !closeEnough(end, 100) {
		t.Fatalf("second pane ends at %v, want 100", end)
	}
}

func TestLayoutColumnUsesRatio(t *testing.T) {
	tree := &Tree{Root: splitNode(Column, .6, leaf("top"), leaf("bottom"))}
	got := tree.Layout(ui.Rect{W: 100, H: 100}, 0)

	wantTop := ui.Rect{X: 0, Y: 0, W: 100, H: 60}
	wantBottom := ui.Rect{X: 0, Y: 60, W: 100, H: 40}
	if !rectClose(got["top"], wantTop) || !rectClose(got["bottom"], wantBottom) {
		t.Fatalf("Layout() = top:%+v bottom:%+v, want top:%+v bottom:%+v", got["top"], got["bottom"], wantTop, wantBottom)
	}
}

func TestLayoutNestedKeepsRectsDisjointAndGapped(t *testing.T) {
	tree := &Tree{Root: splitNode(Row, .5,
		leaf("a"),
		splitNode(Column, .5, leaf("b"), leaf("c")),
	)}
	got := tree.Layout(ui.Rect{W: 210, H: 210}, 10)

	wantA := ui.Rect{X: 0, Y: 0, W: 100, H: 210}
	wantB := ui.Rect{X: 110, Y: 0, W: 100, H: 100}
	wantC := ui.Rect{X: 110, Y: 110, W: 100, H: 100}
	if !rectClose(got["a"], wantA) || !rectClose(got["b"], wantB) || !rectClose(got["c"], wantC) {
		t.Fatalf("Layout() = %+v, want a:%+v b:%+v c:%+v", got, wantA, wantB, wantC)
	}
	if overlap(got["a"], got["b"]) || overlap(got["a"], got["c"]) || overlap(got["b"], got["c"]) {
		t.Fatalf("Layout() produced overlapping rects: %+v", got)
	}
	if gap := got["b"].X - (got["a"].X + got["a"].W); !closeEnough(gap, 10) {
		t.Fatalf("horizontal gap = %v, want 10", gap)
	}
	if gap := got["c"].Y - (got["b"].Y + got["b"].H); !closeEnough(gap, 10) {
		t.Fatalf("vertical gap = %v, want 10", gap)
	}
}

func TestLayoutClampsRatioAndHonoursMinimums(t *testing.T) {
	tests := []struct {
		name   string
		ratio  float32
		minA   float32
		minB   float32
		wantA  float32
		wantB  float32
		reason string
	}{
		{name: "base lower bound", ratio: .01, wantA: 10, wantB: 190, reason: "ratio below 0.05"},
		{name: "base upper bound", ratio: .99, wantA: 190, wantB: 10, reason: "ratio above 0.95"},
		{name: "first minimum wins", ratio: .05, minA: 80, minB: 30, wantA: 80, wantB: 120, reason: "MinFirst exceeds ratio share"},
		{name: "second minimum wins", ratio: .95, minA: 20, minB: 150, wantA: 50, wantB: 150, reason: "MinSecond exceeds ratio share"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			node := splitNode(Row, test.ratio, leaf("a"), leaf("b"))
			node.MinFirst, node.MinSecond = test.minA, test.minB
			tree := &Tree{Root: node}
			got := tree.Layout(ui.Rect{W: 200, H: 100}, 0)

			if !closeEnough(got["a"].W, test.wantA) || !closeEnough(got["b"].W, test.wantB) {
				t.Fatalf("%s: widths = %v/%v, want %v/%v", test.reason, got["a"].W, got["b"].W, test.wantA, test.wantB)
			}
			if tree.Root.Ratio != test.ratio {
				t.Fatalf("Layout() mutated ratio to %v, want %v", tree.Root.Ratio, test.ratio)
			}
		})
	}
}

func TestLayoutShrinksProportionallyWhenMinimumsCannotFit(t *testing.T) {
	node := splitNode(Row, .5, leaf("a"), leaf("b"))
	node.MinFirst, node.MinSecond = 120, 120
	tree := &Tree{Root: node}

	got := tree.Layout(ui.Rect{W: 200, H: 100}, 0)
	if !closeEnough(got["a"].W, 100) || !closeEnough(got["b"].W, 100) {
		t.Fatalf("widths = %v/%v, want proportional 100/100", got["a"].W, got["b"].W)
	}
	if overlap(got["a"], got["b"]) || got["a"].W < 0 || got["b"].W < 0 {
		t.Fatalf("tiny-space layout is invalid: %+v", got)
	}
}

func TestResizeClampsDeltaByRatioAndMinimums(t *testing.T) {
	node := splitNode(Row, .5, leaf("a"), leaf("b"))
	node.MinFirst, node.MinSecond = 50, 50
	tree := &Tree{Root: node}

	tree.Resize(node, -80, 200)
	if !closeEnough(node.Ratio, .25) {
		t.Fatalf("ratio after resize left = %v, want clamped .25", node.Ratio)
	}
	tree.Resize(node, 200, 200)
	if !closeEnough(node.Ratio, .75) {
		t.Fatalf("ratio after resize right = %v, want clamped .75", node.Ratio)
	}
	tree.Resize(node, 0, 200)
	if !closeEnough(node.Ratio, .75) {
		t.Fatalf("ratio after zero delta = %v, want .75", node.Ratio)
	}

	noMin := splitNode(Column, .5, leaf("top"), leaf("bottom"))
	tree = &Tree{Root: noMin}
	tree.Resize(noMin, -200, 200)
	if !closeEnough(noMin.Ratio, .05) {
		t.Fatalf("ratio without minimums = %v, want .05", noMin.Ratio)
	}
	tree.Resize(noMin, 200, 200)
	if !closeEnough(noMin.Ratio, .95) {
		t.Fatalf("ratio without minimums = %v, want .95", noMin.Ratio)
	}
}

func TestResizeRejectsInvalidInput(t *testing.T) {
	node := splitNode(Row, .4, leaf("a"), leaf("b"))
	tree := &Tree{Root: node}

	tree.Resize(node, 20, 0)
	tree.Resize(node, 20, -10)
	tree.Resize(node, 20, float32(math.NaN()))
	tree.Resize(node, float32(math.NaN()), 200)
	tree.Resize(leaf("a"), 20, 200)
	tree.Resize(nil, 20, 200)

	if node.Ratio != .4 {
		t.Fatalf("invalid Resize() changed ratio to %v, want .4", node.Ratio)
	}
}

func TestClosePromotesSiblingSubtree(t *testing.T) {
	inner := splitNode(Column, .5, leaf("b"), leaf("c"))
	root := splitNode(Row, .4, leaf("a"), inner)
	tree := &Tree{Root: root}

	if !tree.Close("b") {
		t.Fatal("Close(b) = false, want true")
	}
	if tree.Root != root || root.First.Pane != "a" || root.Second != inner.Second {
		t.Fatalf("Close(b) tree = %+v, want a and promoted c", tree.Root)
	}
	if got, want := tree.Leaves(), []workspace.PaneID{"a", "c"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Leaves() after Close(b) = %v, want %v", got, want)
	}
	if root.Ratio != .4 {
		t.Fatalf("Close() changed ratio to %v, want .4", root.Ratio)
	}

	if !tree.Close("a") {
		t.Fatal("Close(a) = false, want true")
	}
	if tree.Root != inner.Second || !tree.Root.IsLeaf() || tree.Root.Pane != "c" {
		t.Fatalf("Close(a) root = %+v, want c leaf", tree.Root)
	}
	if got, want := tree.Leaves(), []workspace.PaneID{"c"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Leaves() after Close(a) = %v, want %v", got, want)
	}

	if tree.Close("c") {
		t.Fatal("Close(last pane) = true, want false")
	}
	if tree.Close("missing") {
		t.Fatal("Close(missing) = true, want false")
	}
	if tree.Root.Pane != "c" {
		t.Fatalf("failed Close() changed root to %+v", tree.Root)
	}
}

func TestSplitReplacesLeaf(t *testing.T) {
	tree := &Tree{Root: leaf("a")}

	if !tree.Split("a", Row, .3, "b") {
		t.Fatal("Split(a) = false, want true")
	}
	if !tree.Root.IsSplit() || tree.Root.Direction != Row || !closeEnough(tree.Root.Ratio, .3) {
		t.Fatalf("root = %+v, want row split at .3", tree.Root)
	}
	if tree.Root.First.Pane != "a" || tree.Root.Second.Pane != "b" {
		t.Fatalf("split children = %+v, want a/b", tree.Root)
	}

	if !tree.Split("b", Column, .9, "c") {
		t.Fatal("Split(b) = false, want true")
	}
	inner := tree.Root.Second
	if !inner.IsSplit() || inner.Direction != Column || !closeEnough(inner.Ratio, .9) {
		t.Fatalf("nested split = %+v, want column split at .9", inner)
	}
	if got, want := tree.Leaves(), []workspace.PaneID{"a", "b", "c"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Leaves() = %v, want %v", got, want)
	}
}

func TestSplitClampsRatioAndRejectsInvalidTargets(t *testing.T) {
	tree := &Tree{Root: leaf("a")}

	if !tree.Split("a", Row, .001, "b") {
		t.Fatal("Split(a) = false, want true")
	}
	if !closeEnough(tree.Root.Ratio, .05) {
		t.Fatalf("low ratio = %v, want .05", tree.Root.Ratio)
	}
	if !tree.Split("b", Column, 5, "c") {
		t.Fatal("Split(b) = false, want true")
	}
	if !closeEnough(tree.Root.Second.Ratio, .95) {
		t.Fatalf("high ratio = %v, want .95", tree.Root.Second.Ratio)
	}
	if !tree.Split("c", Row, float32(math.NaN()), "d") {
		t.Fatal("Split(c) with NaN ratio = false, want true")
	}
	if !closeEnough(tree.Root.Second.Second.Ratio, .5) {
		t.Fatalf("NaN ratio = %v, want .5", tree.Root.Second.Second.Ratio)
	}

	wantLeaves := tree.Leaves()
	before := *tree.Root
	if tree.Split("missing", Row, .5, "d") {
		t.Fatal("Split(missing) = true, want false")
	}
	if tree.Split("a", Row, .5, "b") {
		t.Fatal("Split(duplicate new pane) = true, want false")
	}
	if tree.Split("a", Row, .5, "") {
		t.Fatal("Split(empty new pane) = true, want false")
	}
	if tree.Split("a", Left, .5, "d") {
		t.Fatal("Split(navigation-only direction) = true, want false")
	}
	if tree.Split("a", Direction(0), .5, "d") {
		t.Fatal("Split(invalid direction) = true, want false")
	}
	if got := tree.Leaves(); !reflect.DeepEqual(got, wantLeaves) {
		t.Fatalf("failed Split() changed leaves to %v, want %v", got, wantLeaves)
	}
	if tree.Root.Direction != before.Direction || tree.Root.Ratio != before.Ratio {
		t.Fatalf("failed Split() changed root from %+v to %+v", before, *tree.Root)
	}
}

func TestNavigateUsesSpatialCenters(t *testing.T) {
	// Tree order is a, c, b but b is spatially right of a and c sits below a.
	tree := &Tree{Root: splitNode(Row, .5,
		splitNode(Column, .5, leaf("a"), leaf("c")),
		leaf("b"),
	)}

	tests := []struct {
		from workspace.PaneID
		dir  Direction
		want workspace.PaneID
		ok   bool
	}{
		{from: "a", dir: Right, want: "b", ok: true},
		{from: "a", dir: Down, want: "c", ok: true},
		{from: "a", dir: Left, ok: false},
		{from: "a", dir: Up, ok: false},
		{from: "b", dir: Left, want: "a", ok: true},
		{from: "b", dir: Right, ok: false},
		{from: "b", dir: Up, want: "a", ok: true},
		{from: "b", dir: Down, want: "c", ok: true},
		{from: "c", dir: Right, want: "b", ok: true},
		{from: "c", dir: Up, want: "a", ok: true},
		{from: "c", dir: Down, ok: false},
		{from: "c", dir: Left, ok: false},
		{from: "a", dir: Row, want: "b", ok: true},
		{from: "b", dir: Row, want: "a", ok: true},
		{from: "missing", dir: Right, ok: false},
	}
	for _, test := range tests {
		got, ok := tree.Navigate(test.from, test.dir)
		if ok != test.ok || (ok && got != test.want) {
			t.Fatalf("Navigate(%q, %v) = %q, %v; want %q, %v", test.from, test.dir, got, ok, test.want, test.ok)
		}
	}
}

func TestNavigateByRowAndColumnAxis(t *testing.T) {
	tree := &Tree{Root: splitNode(Row, .5,
		leaf("left"),
		splitNode(Column, .5, leaf("top"), leaf("bottom")),
	)}

	if got, ok := tree.Navigate("left", Row); !ok || got != "top" {
		t.Fatalf("Navigate(left, Row) = %q, %v; want top, true", got, ok)
	}
	if got, ok := tree.Navigate("top", Column); !ok || got != "bottom" {
		t.Fatalf("Navigate(top, Column) = %q, %v; want bottom, true", got, ok)
	}

	column := &Tree{Root: splitNode(Column, .5, leaf("up"), leaf("down"))}
	if got, ok := column.Navigate("down", Column); !ok || got != "up" {
		t.Fatalf("Navigate(down, Column) = %q, %v; want up, true", got, ok)
	}
	if got, ok := column.Navigate("down", Up); !ok || got != "up" {
		t.Fatalf("Navigate(down, Up) = %q, %v; want up, true", got, ok)
	}
}

func TestLayoutZeroAndNegativeRectsStayNonNegative(t *testing.T) {
	tree := &Tree{Root: splitNode(Row, .5, leaf("a"), leaf("b"))}

	for _, rect := range []ui.Rect{
		{},
		{X: 5, Y: 6, W: 0, H: 0},
		{X: 5, Y: 6, W: -20, H: -10},
	} {
		got := tree.Layout(rect, 8)
		if len(got) != 2 {
			t.Fatalf("Layout(%+v) = %+v, want both panes", rect, got)
		}
		for id, r := range got {
			if r.W < 0 || r.H < 0 {
				t.Fatalf("Layout(%+v) pane %q has negative size: %+v", rect, id, r)
			}
		}
		if got["a"].X+got["a"].W > rect.X+maxFloat(rect.W, 0)+epsilon {
			t.Fatalf("Layout(%+v) first pane escapes: %+v", rect, got["a"])
		}
		if got["b"].X+got["b"].W > rect.X+maxFloat(rect.W, 0)+epsilon {
			t.Fatalf("Layout(%+v) second pane escapes: %+v", rect, got["b"])
		}
	}
}

func TestLayoutGapLargerThanSpanFitsInside(t *testing.T) {
	tree := &Tree{Root: splitNode(Row, .5, leaf("a"), leaf("b"))}
	got := tree.Layout(ui.Rect{W: 4, H: 10}, 10)

	if got["a"].W != 0 || got["b"].W != 0 {
		t.Fatalf("widths = %v/%v, want zero", got["a"].W, got["b"].W)
	}
	if got["b"].X > 4+epsilon || got["b"].X < -epsilon {
		t.Fatalf("second pane starts at %v, want inside [0,4]", got["b"].X)
	}
}

func TestFindAndLeaves(t *testing.T) {
	tree := &Tree{Root: splitNode(Row, .5, leaf("a"), splitNode(Column, .5, leaf("b"), leaf("c")))}

	if got, want := tree.Leaves(), []workspace.PaneID{"a", "b", "c"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Leaves() = %v, want %v", got, want)
	}
	if found := tree.Find("b"); found == nil || found.Pane != "b" {
		t.Fatalf("Find(b) = %+v, want b leaf", found)
	}
	if found := tree.Find("missing"); found != nil {
		t.Fatalf("Find(missing) = %+v, want nil", found)
	}
	if found := tree.Find(""); found != nil {
		t.Fatalf("Find(empty) = %+v, want nil", found)
	}

	var empty Tree
	if got := empty.Leaves(); len(got) != 0 {
		t.Fatalf("empty Leaves() = %v, want none", got)
	}
	if got := empty.Layout(ui.Rect{W: 10, H: 10}, 0); len(got) != 0 {
		t.Fatalf("empty Layout() = %v, want none", got)
	}
}

func rectClose(a, b ui.Rect) bool {
	return closeEnough(a.X, b.X) && closeEnough(a.Y, b.Y) &&
		closeEnough(a.W, b.W) && closeEnough(a.H, b.H)
}

func closeEnough(a, b float32) bool {
	return float32(math.Abs(float64(a-b))) <= 1e-4
}

func overlap(a, b ui.Rect) bool {
	return a.W > 0 && a.H > 0 && b.W > 0 && b.H > 0 &&
		a.X < b.X+b.W-epsilon && b.X < a.X+a.W-epsilon &&
		a.Y < b.Y+b.H-epsilon && b.Y < a.Y+a.H-epsilon
}

func maxFloat(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

// nestedTree is a row whose second child is a column: a, and (b above c).
func nestedTree() *Tree {
	return &Tree{Root: splitNode(Row, .5,
		leaf("a"),
		splitNode(Column, .5, leaf("b"), leaf("c")),
	)}
}

func TestDividersTileTheSameSpaceAsLayout(t *testing.T) {
	tree := nestedTree()
	rect := ui.Rect{X: 10, Y: 20, W: 410, H: 310}
	const gap float32 = 10

	panes := tree.Layout(rect, gap)
	dividers := tree.Dividers(rect, gap)

	wantPanes := map[workspace.PaneID]ui.Rect{
		"a": {X: 10, Y: 20, W: 200, H: 310},
		"b": {X: 220, Y: 20, W: 200, H: 150},
		"c": {X: 220, Y: 180, W: 200, H: 150},
	}
	for id, want := range wantPanes {
		if !rectClose(panes[id], want) {
			t.Fatalf("Layout() pane %q = %+v, want %+v", id, panes[id], want)
		}
	}

	wantDividers := []Divider{
		{Path: "root", Rect: ui.Rect{X: 210, Y: 20, W: 10, H: 310}, Axis: Row, Total: 400},
		{Path: "root/S", Rect: ui.Rect{X: 220, Y: 170, W: 200, H: 10}, Axis: Column, Total: 300},
	}
	if len(dividers) != len(wantDividers) {
		t.Fatalf("Dividers() = %+v, want %d", dividers, len(wantDividers))
	}
	for i, want := range wantDividers {
		got := dividers[i]
		if got.Path != want.Path || !rectClose(got.Rect, want.Rect) ||
			got.Axis != want.Axis || !closeEnough(got.Total, want.Total) {
			t.Fatalf("Dividers()[%d] = %+v, want %+v", i, got, want)
		}
		if got.Node == nil || !got.Node.IsSplit() {
			t.Fatalf("Dividers()[%d].Node = %+v, want the split node", i, got.Node)
		}
	}

	// Pane rects never overlap each other.
	ids := tree.Leaves()
	for i := range ids {
		for j := i + 1; j < len(ids); j++ {
			if overlap(panes[ids[i]], panes[ids[j]]) {
				t.Fatalf("panes %q and %q overlap: %+v %+v",
					ids[i], ids[j], panes[ids[i]], panes[ids[j]])
			}
		}
	}

	// A pane never paints into a divider's gap strip.
	for id, r := range panes {
		for _, d := range dividers {
			if overlap(r, d.Rect) {
				t.Fatalf("pane %q %+v overlaps divider %q %+v", id, r, d.Path, d.Rect)
			}
		}
	}

	// The gap between siblings is exactly the divider rect.
	if panes["a"].X+panes["a"].W != dividers[0].Rect.X {
		t.Fatalf("first pane ends at %v, divider starts at %v",
			panes["a"].X+panes["a"].W, dividers[0].Rect.X)
	}
	if dividers[0].Rect.X+dividers[0].Rect.W != panes["b"].X {
		t.Fatalf("divider ends at %v, second subtree starts at %v",
			dividers[0].Rect.X+dividers[0].Rect.W, panes["b"].X)
	}
	if gap := panes["b"].X - (panes["a"].X + panes["a"].W); !closeEnough(gap, 10) {
		t.Fatalf("horizontal gap = %v, want 10", gap)
	}
	if gap := panes["c"].Y - (panes["b"].Y + panes["b"].H); !closeEnough(gap, 10) {
		t.Fatalf("vertical gap = %v, want 10", gap)
	}

	// Panes plus gap strips tile the parent exactly.
	var covered float32
	for _, r := range panes {
		covered += r.W * r.H
	}
	for _, d := range dividers {
		covered += d.Rect.W * d.Rect.H
	}
	if !closeEnough(covered, rect.W*rect.H) {
		t.Fatalf("panes+dividers cover %v, want %v", covered, rect.W*rect.H)
	}
}

func TestDividerPathsStayStableAcrossFrames(t *testing.T) {
	tree := nestedTree()
	first := tree.Dividers(ui.Rect{X: 10, Y: 20, W: 410, H: 310}, 10)
	second := tree.Dividers(ui.Rect{X: 100, Y: 200, W: 410, H: 310}, 10)

	if len(first) != 2 || len(second) != 2 {
		t.Fatalf("Dividers() counts = %d/%d, want 2/2", len(first), len(second))
	}
	for i := range first {
		if first[i].Path != second[i].Path {
			t.Fatalf("path[%d] changed between frames: %q -> %q",
				i, first[i].Path, second[i].Path)
		}
		if first[i].Node != second[i].Node {
			t.Fatalf("node[%d] changed between frames: %p -> %p",
				i, first[i].Node, second[i].Node)
		}
	}
	if dy := second[0].Rect.Y - first[0].Rect.Y; !closeEnough(dy, 180) {
		t.Fatalf("divider did not follow the frame: dy = %v, want 180", dy)
	}

	root := first[0]
	tree.Resize(root.Node, 40, root.Total)
	after := tree.Dividers(ui.Rect{X: 10, Y: 20, W: 410, H: 310}, 10)
	if len(after) != 2 || after[0].Path != "root" || after[1].Path != "root/S" {
		t.Fatalf("paths changed after Resize: %+v", after)
	}
	if after[0].Node != root.Node {
		t.Fatal("root divider node changed after Resize")
	}
	if !closeEnough(after[0].Total, 400) {
		t.Fatalf("total after Resize = %v, want 400", after[0].Total)
	}
	if !closeEnough(after[0].Rect.X, 250) {
		t.Fatalf("divider X after Resize = %v, want 250", after[0].Rect.X)
	}
	if got := tree.Layout(ui.Rect{X: 10, Y: 20, W: 410, H: 310}, 10)["a"].W; !closeEnough(got, 240) {
		t.Fatalf("first pane after Resize = %v, want 240", got)
	}

	// Splitting a leaf adds one branch path and leaves the others alone.
	if !tree.Split("c", Column, .5, "d") {
		t.Fatal("Split(c) = false, want true")
	}
	afterSplit := tree.Dividers(ui.Rect{W: 410, H: 310}, 10)
	var paths []string
	for _, d := range afterSplit {
		paths = append(paths, d.Path)
	}
	wantPaths := []string{"root", "root/S", "root/S/S"}
	if !reflect.DeepEqual(paths, wantPaths) {
		t.Fatalf("paths after Split(c) = %v, want %v", paths, wantPaths)
	}
}

func TestDividerTotalIsTheResizeTotal(t *testing.T) {
	row := &Tree{Root: splitNode(Row, .5, leaf("a"), leaf("b"))}
	rowRect := ui.Rect{W: 410, H: 100}
	rowDividers := row.Dividers(rowRect, 10)
	if len(rowDividers) != 1 || !closeEnough(rowDividers[0].Total, 400) {
		t.Fatalf("row Dividers() = %+v, want one with total 400", rowDividers)
	}
	before := row.Layout(rowRect, 10)
	row.Resize(rowDividers[0].Node, 40, rowDividers[0].Total)
	after := row.Layout(rowRect, 10)
	if delta := after["a"].W - before["a"].W; !closeEnough(delta, 40) {
		t.Fatalf("first pane moved by %v, want the 40 delta", delta)
	}
	if got := row.Dividers(rowRect, 10)[0]; !closeEnough(got.Total, 400) {
		t.Fatalf("total after Resize = %v, want 400", got.Total)
	}

	column := &Tree{Root: splitNode(Column, .5, leaf("top"), leaf("bottom"))}
	columnRect := ui.Rect{W: 100, H: 210}
	columnDividers := column.Dividers(columnRect, 10)
	if len(columnDividers) != 1 || !closeEnough(columnDividers[0].Total, 200) {
		t.Fatalf("column Dividers() = %+v, want one with total 200", columnDividers)
	}
	column.Resize(columnDividers[0].Node, 20, columnDividers[0].Total)
	got := column.Layout(columnRect, 10)
	if !closeEnough(got["top"].H, 120) {
		t.Fatalf("top pane height = %v, want 120", got["top"].H)
	}
	if columnDividers[0].Axis != Column {
		t.Fatalf("column divider axis = %v, want Column", columnDividers[0].Axis)
	}
}

func TestDividersFollowMinimumSizeClamp(t *testing.T) {
	node := splitNode(Row, .5, leaf("a"), leaf("b"))
	node.MinFirst, node.MinSecond = 120, 120
	tree := &Tree{Root: node}
	rect := ui.Rect{W: 400, H: 100}
	const gap float32 = 10

	dividers := tree.Dividers(rect, gap)
	if len(dividers) != 1 {
		t.Fatalf("Dividers() = %+v, want one", dividers)
	}
	if !closeEnough(dividers[0].Total, 390) {
		t.Fatalf("total = %v, want 390 (400 minus the 10 gap)", dividers[0].Total)
	}

	tree.Resize(dividers[0].Node, 100, dividers[0].Total)
	panes := tree.Layout(rect, gap)
	if !closeEnough(panes["a"].W, 270) || !closeEnough(panes["b"].W, 120) {
		t.Fatalf("pane widths = %v/%v, want 270/120 (min clamp)", panes["a"].W, panes["b"].W)
	}
	if got := tree.Dividers(rect, gap)[0]; !rectClose(got.Rect, ui.Rect{X: 270, W: 10, H: 100}) {
		t.Fatalf("divider rect = %+v, want x=270 w=10", got.Rect)
	}

	// Tiny space: a zero gap still reports a boundary at the pane edge.
	tiny := splitNode(Column, .5, leaf("x"), leaf("y"))
	tiny.MinFirst, tiny.MinSecond = 120, 120
	tinyTree := &Tree{Root: tiny}
	tinyGap := tinyTree.Dividers(ui.Rect{W: 100, H: 200}, 0)
	if len(tinyGap) != 1 || !closeEnough(tinyGap[0].Rect.H, 0) {
		t.Fatalf("zero-gap Dividers() = %+v, want one zero-height divider", tinyGap)
	}
	if !closeEnough(tinyGap[0].Total, 200) {
		t.Fatalf("zero-gap total = %v, want 200", tinyGap[0].Total)
	}
}

func TestDividersOnEmptyAndLeafTrees(t *testing.T) {
	var empty Tree
	if got := empty.Dividers(ui.Rect{W: 10, H: 10}, 4); got != nil {
		t.Fatalf("empty Dividers() = %+v, want nil", got)
	}
	leafOnly := &Tree{Root: leaf("a")}
	if got := leafOnly.Dividers(ui.Rect{W: 10, H: 10}, 4); got != nil {
		t.Fatalf("leaf Dividers() = %+v, want nil", got)
	}
	// Dividers must not mutate the tree.
	node := splitNode(Row, .4, leaf("a"), leaf("b"))
	tree := &Tree{Root: node}
	tree.Dividers(ui.Rect{W: 100, H: 100}, 8)
	if node.Ratio != .4 {
		t.Fatalf("Dividers() mutated ratio to %v, want .4", node.Ratio)
	}
}
