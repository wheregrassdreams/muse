package filetree

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"muse/locales"
	"muse/nativeui/workbench/framework/dnd"
)

// treeDragTester begins a real tree drag of itemID and returns the tester on
// the frame it is in flight in. The drag card is then drawn from the same
// derived state the panel uses — a source the session reports — not from a
// flag a test set.
func treeDragTester(t *testing.T, handle *Handle, itemID string, draw func(c *ui.Context)) *ui.Tester {
	t.Helper()
	tester := ui.NewTester(func(c *ui.Context) {
		source := ui.Box(c).Key("test-tree-drag-source").Absolute().Left(0).Top(0).Width(40).Height(24).Drag(itemID)
		tracked, _ := handle.state.TrackDrag(source, dnd.Item{Kind: dnd.Note, ID: itemID, Label: itemID})
		handle.state.endDragFrame(c, tracked)
		draw(c)
	}, 480, 240)
	tester.Frame()
	tester.Press(10, 10)
	tester.Move(30, 10)
	tester.Frame()
	if !handle.DragActive() {
		t.Fatal("the test drag did not start")
	}
	// The operation label arrives with the drag, not with its first pixel.
	tester.Advance(150 * time.Millisecond)
	tester.Frame()
	return tester
}

func TestTreeMultiSelectionProjectionShowsCountAndStackedIcon(t *testing.T) {
	handle := NewHandle()
	handle.SetSelection([]string{"/vault/a.md", "/vault/b.md"})
	handle.SetDragOperationDisplay(DragOperationDisplay{Kind: DragOperationMoveToFolder, TargetLabel: "Folder"})
	model := BuildDragProjection(handle, []Row{
		{Path: "/vault/a.md"}, {Path: "/vault/b.md"}, {Path: "/vault/Folder", Directory: true},
	}, DragProjectionInput{
		ItemName:    "b.md",
		DisplayID:   "b.md",
		IsDirectory: func(path string) bool { return path == "/vault/Folder" },
	})
	if model.SelectedCount != 2 || !model.SelectedFilesOnly || model.ItemKind != File || model.OperationKind != DragOperationMoveToFolder {
		t.Fatalf("drag model = %+v", model)
	}
	tester := treeDragTester(t, handle, "/vault/b.md", func(c *ui.Context) {
		RenderDragProjection(c, handle, model)
	})
	if !tester.HasText(locales.FilesSelectedFileCount(2)) || !tester.HasText(locales.TreeDragProjectionOperationLabel("b.md")) {
		t.Fatalf("multi-selection projection text = %v", tester.Texts())
	}
}

func TestTreeTrashHoverKeepsCompactTwoLineProjection(t *testing.T) {
	handle := NewHandle()
	handle.SetSelection([]string{"/vault/note.md"})
	handle.SetDragOperationDisplay(DragOperationDisplay{Kind: DragOperationMoveToTrash})
	model := BuildDragProjection(handle, []Row{{Path: "/vault/note.md"}}, DragProjectionInput{
		ItemName: "/vault/note.md", DisplayID: "/vault/note.md",
	})
	tester := treeDragTester(t, handle, "/vault/note.md", func(c *ui.Context) {
		RenderDragProjection(c, handle, model)
	})
	if !tester.HasText(locales.TreeDragProjectionLabel("/vault/note.md")) || !tester.HasText(locales.TreeDragProjectionOperationLabel("/vault/note.md")) {
		t.Fatalf("projection lost trash operation text: %v", tester.Texts())
	}
}

func TestDragProjectionSurvivesCollapsedFolderExpansion(t *testing.T) {
	handle := NewHandle()
	handle.SetSelection([]string{"/vault/folder", "/vault/folder/note.md"})
	handle.SetDragOperationDisplay(DragOperationDisplay{Kind: DragOperationMoveToFolder, TargetLabel: "Other"})
	rows := []Row{{Path: "/vault/folder", Directory: true}, {Path: "/vault/folder/note.md"}}
	before := BuildDragProjection(handle, rows, DragProjectionInput{ItemName: "folder", ItemDirectory: true})
	handle.SetExpanded("/vault/folder", true)
	after := BuildDragProjection(handle, rows[:1], DragProjectionInput{ItemName: "folder", ItemDirectory: true})
	if before.SelectedCount != 2 || after.SelectedCount != 2 || after.OperationKind != DragOperationMoveToFolder {
		t.Fatalf("drag projection changed as rows were collapsed/expanded: before=%+v after=%+v", before, after)
	}
}
