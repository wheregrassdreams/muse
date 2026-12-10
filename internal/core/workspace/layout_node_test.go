package workspace

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func variantTestTree() LayoutNode {
	return Branch(Horizontal, .5,
		Leaf(Pane{ID: "left", Document: Document{Path: "/left.md"}}),
		Branch(Vertical, .6,
			Leaf(Pane{ID: "top", Document: Document{Path: "/top.md"}}),
			Leaf(Pane{ID: "bottom", Document: Document{Path: "/bottom.md"}}),
		),
	)
}

func TestLayoutNodeVariantAccessors(t *testing.T) {
	pane := Pane{ID: "pane", Document: Document{Path: "/note.md", CursorOffset: 4}}
	leaf := Leaf(pane)
	if !leaf.IsLeaf() || leaf.IsSplit() {
		t.Fatalf("leaf variants = leaf:%v split:%v, want leaf only", leaf.IsLeaf(), leaf.IsSplit())
	}
	got, ok := leaf.Leaf()
	if !ok || !reflect.DeepEqual(got, pane) {
		t.Fatalf("Leaf() = %+v, %v; want %+v", got, ok, pane)
	}
	got.Document.Path = "/changed.md"
	if leaf.Pane.Document.Path != "/note.md" {
		t.Fatalf("Leaf() exposed tree storage: path = %q", leaf.Pane.Document.Path)
	}

	split := variantTestTree()
	if split.IsLeaf() || !split.IsSplit() {
		t.Fatalf("split variants = leaf:%v split:%v, want split only", split.IsLeaf(), split.IsSplit())
	}
	if _, ok := split.Leaf(); ok {
		t.Fatal("Leaf() accepted a split node")
	}

	tests := map[string]LayoutNode{
		"neither": {},
		"both":    {Pane: &pane, Split: &Split{Axis: Horizontal, Ratio: .5}},
	}
	for name, node := range tests {
		t.Run(name, func(t *testing.T) {
			if node.IsLeaf() || node.IsSplit() {
				t.Fatalf("invalid node variants = leaf:%v split:%v, want neither", node.IsLeaf(), node.IsSplit())
			}
			if _, ok := node.Leaf(); ok {
				t.Fatal("Leaf() accepted an invalid node")
			}
		})
	}
}

func TestLayoutNodeWalkVisitsLeavesDepthFirst(t *testing.T) {
	var ids []PaneID
	variantTestTree().Walk(func(pane Pane) { ids = append(ids, pane.ID) })
	want := []PaneID{"left", "top", "bottom"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("Walk() order = %v, want %v", ids, want)
	}
}

func TestLayoutNodeWalkIgnoresInvalidNodesAndNilCallback(t *testing.T) {
	var visited []PaneID
	LayoutNode{}.Walk(func(pane Pane) { visited = append(visited, pane.ID) })
	LayoutNode{}.Walk(nil)
	invalid := LayoutNode{
		Pane:  &Pane{ID: "both", Document: Document{Path: "/both.md"}},
		Split: &Split{First: Leaf(Pane{ID: "child"})},
	}
	invalid.Walk(func(pane Pane) { visited = append(visited, pane.ID) })
	if len(visited) != 0 {
		t.Fatalf("invalid nodes yielded panes: %v", visited)
	}
}

func TestPanesFirstDocumentAndDocumentLookupAgreeWithWalk(t *testing.T) {
	tab := Tab{Layout: variantTestTree()}
	var walked []Pane
	tab.Layout.Walk(func(pane Pane) { walked = append(walked, pane) })
	if got := tab.Panes(); !reflect.DeepEqual(got, walked) {
		t.Fatalf("Panes() = %+v, Walk() = %+v", got, walked)
	}

	document, ok := firstDocument(tab.Layout)
	if !ok || document.Path != "/left.md" {
		t.Fatalf("firstDocument() = %+v, %v; want /left.md", document, ok)
	}
	if document, ok := documentForPane(tab.Layout, "bottom"); !ok || document.Path != "/bottom.md" {
		t.Fatalf("documentForPane(bottom) = %+v, %v; want /bottom.md", document, ok)
	}

	state := State{Version: 1, ActiveTab: "main", Tabs: []Tab{{ID: "main", ActivePaneID: "missing", Layout: tab.Layout}}}
	if document, ok := state.ActiveDocument(); !ok || document.Path != "/left.md" {
		t.Fatalf("ActiveDocument() with unknown pane = %+v, %v; want first pane", document, ok)
	}
}

func TestInvalidLayoutNodeTraversalsDoNotPanic(t *testing.T) {
	invalid := LayoutNode{}
	if panes := (Tab{Layout: invalid}).Panes(); len(panes) != 0 {
		t.Fatalf("Panes() on invalid node = %+v", panes)
	}
	if _, ok := firstDocument(invalid); ok {
		t.Fatal("firstDocument() found a document in an invalid node")
	}
	if _, ok := documentForPane(invalid, "missing"); ok {
		t.Fatal("documentForPane() found a pane in an invalid node")
	}
	if containsPane(invalid, "missing") {
		t.Fatal("containsPane() found a pane in an invalid node")
	}
	if id, ok := firstPane(invalid); ok || id != "" {
		t.Fatalf("firstPane() on invalid node = %q, %v; want empty", id, ok)
	}
	if count := paneCount(invalid); count != 0 {
		t.Fatalf("paneCount() on invalid node = %d, want 0", count)
	}
	if _, ok := keepOwnedLayout("/vault", invalid); ok {
		t.Fatal("keepOwnedLayout() kept an invalid node")
	}
	if err := validateOwnedLayout("/vault", invalid); err == nil {
		t.Fatal("validateOwnedLayout() accepted an invalid node")
	}
	if got := cloneNode(invalid); !reflect.DeepEqual(got, LayoutNode{}) {
		t.Fatalf("cloneNode() on invalid node = %+v", got)
	}
}

func TestValidateRejectsLayoutNodesWithoutExactlyOneVariant(t *testing.T) {
	pane := Pane{ID: "pane", Document: Document{Path: "/pane.md"}}
	tests := map[string]LayoutNode{
		"root neither variant": {},
		"root both variants":   {Pane: &pane, Split: &Split{Axis: Horizontal, Ratio: .5}},
		"child neither variant": Branch(Horizontal, .5,
			Leaf(pane),
			LayoutNode{},
		),
		"child both variants": Branch(Horizontal, .5,
			Leaf(pane),
			LayoutNode{Pane: &Pane{ID: "both", Document: Document{Path: "/both.md"}}, Split: &Split{Axis: Vertical, Ratio: .5}},
		),
	}
	for name, layout := range tests {
		t.Run(name, func(t *testing.T) {
			state := State{Version: 1, ActiveTab: "main", Tabs: []Tab{{ID: "main", ActivePaneID: "pane", Layout: layout}}}
			if err := state.Validate(); !errors.Is(err, ErrInvalidState) {
				t.Fatalf("Validate() error = %v, want ErrInvalidState", err)
			}
		})
	}
}

func TestLayoutNodeJSONShapeIsUnchanged(t *testing.T) {
	state := State{
		Version: 1, VaultPath: "/vault", ActiveTab: "main",
		Tabs: []Tab{{
			ID: "main", ActivePaneID: "right",
			Layout: Branch(Horizontal, .5,
				Leaf(Pane{ID: "left", Document: Document{Path: "/vault/left.md"}}),
				Leaf(Pane{ID: "right", Document: Document{Path: "/vault/right.md", CursorOffset: 3}}),
			),
		}},
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"version":1,"vaultPath":"/vault","tabs":[{"id":"main","layout":{"split":{"axis":"horizontal","ratio":0.5,"first":{"pane":{"id":"left","document":{"path":"/vault/left.md"}}},"next":{"pane":{"id":"right","document":{"path":"/vault/right.md","cursorOffset":3}}}}},"activePaneId":"right"}],"activeTab":"main"}`
	if string(data) != want {
		t.Fatalf("layout JSON = %s, want %s", data, want)
	}
	var round State
	if err := json.Unmarshal(data, &round); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(round, state) {
		t.Fatalf("round trip = %+v, want %+v", round, state)
	}
}
