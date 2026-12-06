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
	tester.Release(deep.X+40, deep.Y+deep.H/2)
	tester.Frame()

	// Onto the expanded folder row's inside band: the row's own precision.
	dragOver(tester, source.X+40, source.Y+source.H-2, folder.X+40, folder.Y+folder.H/2)
	tester.Frame()
	tester.Release(folder.X+40, folder.Y+folder.H/2)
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
	tester.Release(deep.X+40, deep.Y+deep.H/2)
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
	over := tester.Image().RGBAAt(int(deep.X+60), int(deep.Y+deep.H/2))
	if over == rest {
		t.Fatalf("the subtree scope did not paint over the descendant row: %v", over)
	}
	// Away from the subtree the scope is off again.
	tester.Move(journal.X+40, journal.Y+14)
	tester.Frame()
	after := tester.Image().RGBAAt(int(deep.X+60), int(deep.Y+deep.H/2))
	if after != rest {
		t.Fatalf("the scope stayed painted with the drag over %+v: %v", journal, after)
	}
}

// TestSubtreeScopeShots renders the scope's frames for the visual log when
// MUSE_SIDEBAR_TREE_SHOT_DIR is set: the drag over a deep descendant, over
// the folder row's inside band, and refused over its own subtree — both
// appearances.
func TestSubtreeScopeShots(t *testing.T) {
	dir := os.Getenv("MUSE_SIDEBAR_TREE_SHOT_DIR")
	if dir == "" {
		t.Skip("MUSE_SIDEBAR_TREE_SHOT_DIR is unset; tree scope shots are opt-in")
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
