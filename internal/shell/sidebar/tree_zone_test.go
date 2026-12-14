package sidebar

import (
	"bytes"
	"image/png"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

// zoneTree is a tree with one expanded folder two levels deep: Projects holds
// the expanded Atlas, Atlas holds a note. The subtree scope, the folder row's
// band precision and the home refusal all have to answer on this shape.
func zoneTree() ViewModel {
	model := testModel()
	model.Drop = &DropState{}
	model.Tree = []TreeRow{
		{Path: "Projects", Title: "Projects", Directory: true, Expanded: true},
		{Path: "Projects/Atlas", Title: "Atlas", Directory: true, Depth: 1, Expanded: true},
		{Path: "Projects/Atlas/Overview.md", Title: "Overview", Depth: 2},
		{Path: "Journal", Title: "Journal", Directory: true},
		{Path: "Journal/Day one.md", Title: "Day one", Depth: 1},
	}
	return model
}

// TestADropAnywhereInAnExpandedFoldersSubtreeLandsInTheFolder: the carried
// note dropped on a deep descendant's row lands in the folder that owns the
// subtree — the row's own band logic and the container's scope agree on one
// target — and a note carried back into the folder that holds it is a home
// drop: refused, nothing asked.
func TestADropAnywhereInAnExpandedFoldersSubtreeLandsInTheFolder(t *testing.T) {
	tester, actions := render(t, zoneTree(), false)
	find := func(label string) ui.Rect {
		t.Helper()
		rect, ok := tester.Find(label)
		if !ok {
			t.Fatalf("row %q missing; texts=%v", label, tester.Texts())
		}
		return rect
	}
	source := find("Day one")
	deep := find("Overview")
	folder := find("Atlas")

	// Onto a deep descendant's row: the drop lands in Projects, the folder
	// whose subtree the row lives in.
	dragOver(tester, source.X+40, source.Y+source.H-2, deep.X+40, deep.Y+deep.H/2)
	tester.Frame()
	tester.Frame()
	tester.Release(ui.Point{X: deep.X + 40, Y: deep.Y + deep.H/2})
	tester.Frame()

	// Onto the expanded folder row's inside band: the row's own precision.
	dragOver(tester, source.X+40, source.Y+source.H-2, folder.X+40, folder.Y+folder.H/2)
	tester.Frame()
	tester.Release(ui.Point{X: folder.X + 40, Y: folder.Y + folder.H/2})
	tester.Frame()

	var got []Action
	for _, action := range *actions {
		if action.Kind == MoveInto {
			got = append(got, action)
		}
	}
	want := []Action{
		{Kind: MoveInto, Path: "Journal/Day one.md", TargetPath: "Projects/Atlas"},
		{Kind: MoveInto, Path: "Journal/Day one.md", TargetPath: "Projects/Atlas"},
	}
	if len(got) != len(want) {
		t.Fatalf("the drops asked for %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("drop %d = %+v, want %+v", i, got[i], want[i])
		}
	}

	// Carrying Projects itself over its own subtree is a home drop: the
	// scope refuses it and nothing is asked.
	dragOver(tester, folder.X+40, folder.Y+2, deep.X+40, deep.Y+deep.H/2)
	tester.Frame()
	tester.Release(ui.Point{X: deep.X + 40, Y: deep.Y + deep.H/2})
	tester.Frame()
	for _, action := range *actions {
		if action.Kind == MoveInto && action.Path == "Projects" {
			t.Fatalf("a folder dropped into its own subtree asked %+v", action)
		}
	}
}

// TestTheSubtreeScopePaintsWhileTheDragIsOverIt pins the visible half: while
// the drag is over the subtree the scope's wash is on, and when the drag
// rests elsewhere it is off.
func TestTheSubtreeScopePaintsWhileTheDragIsOverIt(t *testing.T) {
	tester, _ := render(t, zoneTree(), false)
	find := func(label string) ui.Rect {
		t.Helper()
		rect, ok := tester.Find(label)
		if !ok {
			t.Fatalf("row %q missing; texts=%v", label, tester.Texts())
		}
		return rect
	}
	source := find("Day one")
	deep := find("Overview")
	journal := find("Journal")

	rest := tester.Image().RGBAAt(int(deep.X+60), int(deep.Y+deep.H/2))
	dragOver(tester, source.X+40, source.Y+source.H-2, deep.X+40, deep.Y+deep.H/2)
	tester.Frame()
	tester.Frame()
	over := tester.Image().RGBAAt(int(deep.X+60), int(deep.Y+deep.H/2))
	if over == rest {
		t.Fatalf("the subtree scope did not paint over the descendant row: %v", over)
	}
	// Away from the subtree the scope is off again.
	tester.MoveTo(ui.Point{X: journal.X + 40, Y: journal.Y + 14})
	tester.Frame()
	after := tester.Image().RGBAAt(int(deep.X+60), int(deep.Y+deep.H/2))
	if after != rest {
		t.Fatalf("the scope stayed painted with the drag over %+v: %v", journal, after)
	}
}

// TestSubtreeScopeShots renders the scope's frames for the visual log when
// TARN_SIDEBAR_TREE_SHOT_DIR is set: the drag over a deep descendant, over
// the folder row's inside band, and refused over its own subtree — both
// appearances.
func TestSubtreeScopeShots(t *testing.T) {
	dir := os.Getenv("TARN_SIDEBAR_TREE_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_SIDEBAR_TREE_SHOT_DIR is unset; tree scope shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	scenes := []struct {
		name     string
		from     string
		to       string
		inside   bool
		atMiddle bool
	}{
		{"scope", "Day one", "Overview", true, true},
		{"row", "Day one", "Atlas", true, true},
		{"refused", "Atlas", "Overview", false, true},
	}
	for _, dark := range []bool{true, false} {
		for _, scene := range scenes {
			tester, _ := render(t, zoneTree(), dark)
			find := func(label string) ui.Rect {
				t.Helper()
				rect, ok := tester.Find(label)
				if !ok {
					t.Fatalf("row %q missing; texts=%v", label, tester.Texts())
				}
				return rect
			}
			source, target := find(scene.from), find(scene.to)
			y := target.Y + target.H/2
			if !scene.atMiddle {
				y = target.Y + 2
			}
			dragOver(tester, source.X+40, source.Y+source.H-2, target.X+40, y)
			tester.Frame()
			img := tester.Image()
			var buf bytes.Buffer
			if err := png.Encode(&buf, img); err != nil {
				t.Fatal(err)
			}
			name := scene.name
			if dark {
				name += "-dark"
			} else {
				name += "-light"
			}
			if err := os.WriteFile(dir+"/"+name+".png", buf.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// zoneTreeNested is two expanded levels: Projects holds the expanded Atlas,
// Atlas holds a note. Every position a drag can rest on must light exactly
// one scope — the deepest folder's — and never an ancestor's box on top of it.
func zoneTreeNested() ViewModel {
	model := testModel()
	// The type section's "Projects" row would shadow the vault folder of the
	// same name in Find, and the drop this test walks is the folder's, so the
	// model drops the section rather than guessing which row a label means.
	model.Types = nil
	model.Drop = &DropState{}
	model.Tree = []TreeRow{
		{Path: "Projects", Title: "Projects", Directory: true, Expanded: true},
		{Path: "Projects/Atlas", Title: "Atlas", Directory: true, Depth: 1, Expanded: true},
		{Path: "Projects/Atlas/Overview.md", Title: "Overview", Depth: 2},
		{Path: "Home.md", Title: "Home"},
	}
	return model
}

// TestTheNestedScopeLightsExactlyOneBox walks the three resting places a drag
// has over the nested tree — the subfolder's own row, its child note, the
// outer folder's row — and samples the two folders' rows in each frame: the
// lit folder's row and its children carry the scope's wash, and every other
// folder's row keeps its resting ink.
func TestTheNestedScopeLightsExactlyOneBox(t *testing.T) {
	tester, _ := render(t, zoneTreeNested(), true)
	find := func(label string) ui.Rect {
		t.Helper()
		rect, ok := tester.Find(label)
		if !ok {
			t.Fatalf("row %q missing; texts=%v", label, tester.Texts())
		}
		return rect
	}
	source := find("Home")
	atlas := find("Atlas")
	overview := find("Overview")
	projects := find("Projects")

	// The wash's signature: the scope's fill over the row's resting ink.
	restAtlas := tester.Image().RGBAAt(int(atlas.X+60), int(atlas.Y+atlas.H/2))
	restProjects := tester.Image().RGBAAt(int(projects.X+60), int(projects.Y+projects.H/2))

	// Over the subfolder's row: Atlas lights, Projects stays dark.
	dragOver(tester, source.X+40, source.Y+source.H-2, atlas.X+60, atlas.Y+atlas.H/2)
	tester.Frame()
	tester.Frame()
	if tester.Image().RGBAAt(int(atlas.X+60), int(atlas.Y+atlas.H/2)) == restAtlas {
		t.Fatal("the subfolder's own scope did not light")
	}
	if tester.Image().RGBAAt(int(projects.X+60), int(projects.Y+projects.H/2)) != restProjects {
		t.Fatal("the ancestor's box lit with the subfolder's — two boxes on one drop")
	}

	// Over the child note: the same single box stays.
	dragOver(tester, source.X+40, source.Y+source.H-2, overview.X+60, overview.Y+overview.H/2)
	tester.Frame()
	tester.Frame()
	if tester.Image().RGBAAt(int(atlas.X+60), int(atlas.Y+atlas.H/2)) == restAtlas {
		t.Fatal("the scope went dark over the child note")
	}
	if tester.Image().RGBAAt(int(projects.X+60), int(projects.Y+projects.H/2)) != restProjects {
		t.Fatal("the ancestor's box lit over the child note")
	}

	// Over the outer folder's row: Projects lights alone — Atlas is not on
	// the drop's path any more. A scope's fill covers its whole visible body,
	// so Atlas's row necessarily sits under Projects' one wash; what would
	// read as a second box is its fill stacked on top, which is darker than
	// the same wash elsewhere in Projects' body. Compare it with Projects'
	// own row, which only the outer box covers.
	dragOver(tester, source.X+40, source.Y+source.H-2, projects.X+60, projects.Y+projects.H/2)
	tester.Frame()
	tester.Frame()
	img := tester.Image()
	// Sample the trailing half of each row: the titles are on the left, and
	// only the fills differ there.
	projectsInk := img.RGBAAt(int(projects.X+250), int(projects.Y+projects.H/2))
	atlasInk := img.RGBAAt(int(atlas.X+250), int(atlas.Y+atlas.H/2))
	if projectsInk == restAtlas {
		t.Fatal("the outer folder's scope did not light")
	}
	if atlasInk == restAtlas {
		t.Fatal("Atlas's row did not take Projects' one wash")
	}
	if atlasInk != projectsInk {
		t.Fatalf("Atlas's box lit on top of Projects: %v under it, %v elsewhere", atlasInk, projectsInk)
	}
}

// zoneTreeGutter is a nested tree with a closed subfolder: Projects holds the
// expanded Atlas and, below it, the closed Basel — a folder row one level in,
// with a gutter at its left.
func zoneTreeGutter() ViewModel {
	model := testModel()
	model.Drop = &DropState{}
	model.Tree = []TreeRow{
		{Path: "Projects", Title: "Projects", Directory: true, Expanded: true},
		{Path: "Projects/Atlas", Title: "Atlas", Directory: true, Depth: 1, Expanded: true},
		{Path: "Projects/Atlas/Overview.md", Title: "Overview", Depth: 2},
		{Path: "Projects/Basel", Title: "Basel", Directory: true, Depth: 1},
		{Path: "Home.md", Title: "Home"},
	}
	return model
}

// TestTheGutterLeftOfAScopeIsTheFolderAroundIt pins the hit edge: a pointer
// inside the tree but left of a folder's indent column judges at the level
// the eye reads there. The folder around it lights over its own body — its
// scope paints from the tree's edge, so its gutter strip itself lights — and
// the drop lands in it, never in the folder whose gutter the hand rests in.
func TestTheGutterLeftOfAScopeIsTheFolderAroundIt(t *testing.T) {
	tester, actions := render(t, zoneTree(), true)
	find := func(label string) ui.Rect {
		t.Helper()
		rect, ok := tester.Find(label)
		if !ok {
			t.Fatalf("row %q missing; texts=%v", label, tester.Texts())
		}
		return rect
	}
	day := find("Day one")
	overview := find("Overview")
	atlas := find("Atlas")

	// Two DIPs right of the column's edge, at the row heights: inside
	// Projects' body, left of Atlas's box edge.
	gutterX := int(atlas.X + 2)
	gutterY := func(y float32) int { return int(y) }
	rest := tester.Image().RGBAAt(gutterX, gutterY(atlas.Y+atlas.H/2))

	dragOver(tester, day.X+40, day.Y+day.H-2, overview.X+60, overview.Y+overview.H/2)
	tester.Frame()
	tester.Frame()
	// Over the subtree body the box lights from its own edge; the gutter
	// keeps its resting ink — that strip is not Atlas's.
	if tester.Image().RGBAAt(gutterX, gutterY(atlas.Y+atlas.H/2)) != rest {
		t.Fatal("the subtree scope painted into the gutter left of its own edge")
	}
	// Into the gutter the level changes: the folder around it answers, and
	// its scope paints from the tree's edge, so the gutter lights.
	tester.MoveTo(ui.Point{X: float32(gutterX), Y: overview.Y + overview.H/2})
	tester.Frame()
	tester.Frame()
	if tester.Image().RGBAAt(gutterX, gutterY(atlas.Y+atlas.H/2)) == rest {
		t.Fatal("the folder around it did not light over the gutter")
	}
	// And the release lands there, not in the folder whose gutter it is.
	tester.Release(ui.Point{X: float32(gutterX), Y: overview.Y + overview.H/2})
	tester.Frame()
	for _, action := range *actions {
		if action.Kind == MoveInto && action.TargetPath == "Projects/Atlas" {
			t.Fatalf("a gutter drop landed in the folder it sits left of: %+v", action)
		}
	}
	found := false
	for _, action := range *actions {
		if action.Kind == MoveInto && action.Path == "Journal/Day one.md" && action.TargetPath == "Projects" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the gutter drop did not land in the folder around it: %+v", *actions)
	}
}

// TestAGutterPointerBesideAFolderRowIsTheFolderAroundIt: a closed folder's
// row judges by bands up and down, and by indent across. Left of its own
// indent column the row is not the target at all — the folder around it is;
// right of the edge the row keeps its bands and its dashed target.
func TestAGutterPointerBesideAFolderRowIsTheFolderAroundIt(t *testing.T) {
	tester, actions := render(t, zoneTreeGutter(), false)
	find := func(label string) ui.Rect {
		t.Helper()
		rect, ok := tester.Find(label)
		if !ok {
			t.Fatalf("row %q missing; texts=%v", label, tester.Texts())
		}
		return rect
	}
	home := find("Home")
	basel := find("Basel")

	// Left of Basel's column, on its inside band: Projects answers, and the
	// drop lands in it — not in the row's own folder.
	gutterX := basel.X + 2
	dragOver(tester, home.X+40, home.Y+home.H-2, gutterX, basel.Y+basel.H/2)
	tester.Frame()
	tester.Frame()
	tester.Release(ui.Point{X: gutterX, Y: basel.Y + basel.H/2})
	tester.Frame()
	for _, action := range *actions {
		if action.Kind == MoveInto && action.Path == "Home.md" &&
			(action.TargetPath == "Projects/Basel" || action.TargetPath == "Projects/Atlas") {
			t.Fatalf("a gutter drop landed in the row it sits left of: %+v", action)
		}
	}
	found := false
	for _, action := range *actions {
		if action.Kind == MoveInto && action.Path == "Home.md" && action.TargetPath == "Projects" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the gutter drop beside the row did not land in the folder around it: %+v", *actions)
	}

	// Right of the edge the row is itself again: the inside band means the
	// folder, and the drop lands in it.
	dragOver(tester, home.X+40, home.Y+home.H-2, basel.X+40, basel.Y+basel.H/2)
	tester.Frame()
	tester.Frame()
	tester.Release(ui.Point{X: basel.X + 40, Y: basel.Y + basel.H/2})
	tester.Frame()
	found = false
	for _, action := range *actions {
		if action.Kind == MoveInto && action.Path == "Home.md" && action.TargetPath == "Projects/Basel" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the drop right of the edge did not land in the row's folder: %+v", *actions)
	}
}
