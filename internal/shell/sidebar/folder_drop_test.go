package sidebar

import (
	"reflect"
	"testing"
)

// folderDropModel is a tree with one folder to carry and two destination
// folders to judge: a nested one whose row is another folder's child, and a
// sibling pair under a different parent.
func folderDropModel() ViewModel {
	model := testModel()
	model.Drop = &DropState{}
	model.Tree = []TreeRow{
		{Path: "Source", Title: "Source", Directory: true, Expanded: true},
		{Path: "Source/Tool", Title: "Tool", Depth: 1, Directory: true},
		{Path: "Dest", Title: "Dest", Directory: true, Expanded: true},
		{Path: "Dest/Alpha", Title: "Alpha", Depth: 1, Directory: true},
		{Path: "Dest/Zulu", Title: "Zulu", Depth: 1, Directory: true},
		{Path: "Archive", Title: "Archive", Directory: true},
	}
	return model
}

// TestAFolderDroppedOnAnotherFoldersCenterMovesInside: a folder is one thing
// like a note is, so the middle of another folder's row takes it into that
// folder — the same MoveInto a note gets, with the folder's own path as the
// item.
func TestAFolderDroppedOnAnotherFoldersCenterMovesInside(t *testing.T) {
	tester, actions := render(t, folderDropModel(), false)
	tool, ok := tester.Find("Tool")
	if !ok {
		t.Fatalf("the carried folder is missing; texts=%v", tester.Texts())
	}
	zulu, ok := tester.Find("Zulu")
	if !ok {
		t.Fatalf("the destination folder is missing; texts=%v", tester.Texts())
	}

	// Zulu is collapsed, so its middle band is the "into this folder" one.
	dragFrom(tester, tool.X+tool.W/2, tool.Y+tool.H/2, zulu.X+60, zulu.Y+zulu.H/2)
	tester.Frame()

	want := []Action{{Kind: MoveInto, Path: "Source/Tool", TargetPath: "Dest/Zulu"}}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

// TestAFolderDroppedOnAFolderBandMovesBesideIt: a folder row's top and bottom
// slivers mean "beside this folder", which is the folder around it, not the
// row itself — the folder joins that parent and keeps the tree's own order
// there rather than nesting under the row it was released on.
func TestAFolderDroppedOnAFolderBandMovesBesideIt(t *testing.T) {
	tester, actions := render(t, folderDropModel(), false)
	tool, ok := tester.Find("Tool")
	if !ok {
		t.Fatalf("the carried folder is missing; texts=%v", tester.Texts())
	}
	zulu, ok := tester.Find("Zulu")
	if !ok {
		t.Fatalf("the destination folder is missing; texts=%v", tester.Texts())
	}

	// The top sliver above Zulu's inside band is Zulu's parent, Dest.
	dragFrom(tester, tool.X+tool.W/2, tool.Y+tool.H/2, zulu.X+60, zulu.Y+2)
	tester.Frame()

	want := []Action{{Kind: MoveInto, Path: "Source/Tool", TargetPath: "Dest"}}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}

	// The bottom sliver says the same target: the order a drop lands in is
	// the tree's own, not a sibling index, so both bands name Dest.
	alpha, ok := tester.Find("Alpha")
	if !ok {
		t.Fatalf("the second destination folder is missing; texts=%v", tester.Texts())
	}
	dragFrom(tester, tool.X+tool.W/2, tool.Y+tool.H/2, alpha.X+60, alpha.Y+alpha.H-2)
	tester.Frame()

	want = append(want, Action{Kind: MoveInto, Path: "Source/Tool", TargetPath: "Dest"})
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}
