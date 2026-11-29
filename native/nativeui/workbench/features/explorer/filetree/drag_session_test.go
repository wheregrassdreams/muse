package filetree

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"muse/locales"
)

// treeGuardHarness is the tree beside another surface, laid out the way the
// shell lays them out: a sidebar panel on the left and the editor on the right.
// It is where a drag can be let go over the tree, over the editor, outside the
// window, or not at all.
type treeGuardHarness struct {
	t       *testing.T
	handle  *Handle
	tester  *ui.Tester
	model   ModelInput
	actions []Action[testPayload]
}

func newTreeGuardHarness(t *testing.T) *treeGuardHarness {
	t.Helper()
	h := &treeGuardHarness{t: t, handle: NewHandle()}
	h.model = ModelInput{
		RootLabel:   "/vault",
		RootCanDrop: true,
		Entries: []ModelEntryInput{
			{Row: Row{Path: "/vault/Folder", Directory: true}},
			{Row: Row{Path: "/vault/note.md", Depth: 1}},
			{Row: Row{Path: "/vault/other.md", Depth: 1}},
		},
	}
	h.tester = ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			ui.Box(c).Width(240).Height(320).Children(func() {
				RenderPanel(c, h.handle, PanelInput[testPayload]{
					Model:    h.model,
					Drag:     testDragPort,
					Dispatch: func(action Action[testPayload]) { h.actions = append(h.actions, action) },
				})
			})
			// The editor: another surface, which takes the release when the
			// pointer is let go over it.
			ui.Box(c).Key("editor-surface").Grow(1).Label("editor")
		})
	}, 500, 320)
	h.tester.Frame()
	return h
}

// rowBox is where a row is in the window, from the text it shows.
func (h *treeGuardHarness) rowBox(label string) ui.Rect {
	h.t.Helper()
	box, ok := h.tester.Find(label)
	if !ok {
		h.t.Fatalf("row %q missing; texts=%v", label, h.tester.Texts())
	}
	return box
}

// dragNote carries note.md by its handle onto x, y, leaving the press down.
func (h *treeGuardHarness) dragNote(x, y float32) {
	h.t.Helper()
	handle, ok := h.tester.Find(locales.TreeDragHandleLabel("note.md"))
	if !ok {
		h.t.Fatalf("note drag handle missing; texts=%v", h.tester.Texts())
	}
	fromX, fromY := handle.X+handle.W/2, handle.Y+handle.H/2
	h.tester.Press(fromX, fromY)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		h.tester.Move(fromX+(x-fromX)*f, fromY+(y-fromY)*f)
	}
	h.tester.Frame()
}

// assertNothingLeft is the state the tree must be in once a drag is over,
// whatever ended it: no preview card, no drop line, no dropped-onto row, and
// the drag session closed.
func (h *treeGuardHarness) assertNothingLeft(why string) {
	h.t.Helper()
	if h.handle.DragActive() {
		h.t.Fatalf("%s left a drag in flight", why)
	}
	if preview := h.handle.DragPreview(); preview != (DragPreviewState{}) {
		h.t.Fatalf("%s left a preview behind: %+v", why, preview)
	}
	if rangeHint := h.handle.DropTargetRange(); rangeHint != (DropTargetRange{}) {
		h.t.Fatalf("%s left a drop line: %+v", why, rangeHint)
	}
	if hover := h.handle.DropHover(); hover != (DropHoverState{}) {
		h.t.Fatalf("%s left a drop hover: %+v", why, hover)
	}
	if h.handle.TrashTargetActive() {
		h.t.Fatalf("%s left the trash armed", why)
	}
	if h.tester.HasText(locales.TreeDragProjectionLabel("/vault/note.md")) {
		h.t.Fatalf("%s left the drag card drawn: %v", why, h.tester.Texts())
	}
	// A row that still took the press would paint its drop hint on the next
	// frame, as the model projects the range it comes from.
	if vm := BuildViewModel(h.handle, h.model); vm.Entries[1].DropHint {
		h.t.Fatalf("%s left the row marked as a drop target", why)
	}
}

// assertAnotherDragWorks presses the same note afterwards and carries it onto
// the folder: a stuck row would start nothing, and a stuck zone would swallow
// the release.
func (h *treeGuardHarness) assertAnotherDragWorks(why string) {
	h.t.Helper()
	folder := h.rowBox("Folder")
	h.actions = nil
	h.dragNote(folder.X+folder.W/2, folder.Y+folder.H/2)
	if !h.handle.DragActive() {
		h.t.Fatalf("%s left the row unable to start another drag", why)
	}
	if target := h.handle.DropTargetRange().TargetID; target != "/vault/Folder" {
		h.t.Fatalf("%s showed no drop line on the folder: %q", why, target)
	}
	h.tester.Release(folder.X+folder.W/2, folder.Y+folder.H/2)
	h.tester.Frame()
	h.tester.Frame()
	for _, action := range h.actions {
		if action.Kind != DropEntries || action.ID != "/vault/Folder" {
			continue
		}
		for _, id := range action.ItemIDs {
			if id == "/vault/note.md" {
				return
			}
		}
	}
	h.t.Fatalf("%s left a second drag unable to drop the note on the folder: %+v", why, h.actions)
}

// A tree drag ends wherever the release lands — and where it never lands. Each
// one has to leave nothing of the drag behind and leave the row able to drag
// again; the flags this used to keep from pointer events failed exactly there.
func TestATreeDragLeavesNothingBehind(t *testing.T) {
	cases := []struct {
		name string
		// end lets the press go the way this case ends a drag.
		end func(h *treeGuardHarness, to ui.Rect)
	}{
		{
			name: "release over the tree, on a folder",
			end:  func(h *treeGuardHarness, to ui.Rect) { h.tester.Release(to.X+to.W/2, to.Y+to.H/2) },
		},
		{
			name: "release outside the window",
			end:  func(h *treeGuardHarness, _ ui.Rect) { h.tester.Release(-200, 600) },
		},
		{
			name: "release over the editor",
			end: func(h *treeGuardHarness, _ ui.Rect) {
				editor, ok := h.tester.Find("editor")
				if !ok {
					h.t.Fatal("the editor surface is missing")
				}
				h.tester.Release(editor.X+editor.W/2, editor.Y+40)
			},
		},
		{
			name: "a press that never moved",
			end: func(h *treeGuardHarness, _ ui.Rect) {
				handle, ok := h.tester.Find(locales.TreeDragHandleLabel("note.md"))
				if !ok {
					h.t.Fatal("note drag handle missing")
				}
				h.tester.Release(handle.X+handle.W/2, handle.Y+handle.H/2)
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newTreeGuardHarness(t)
			folder := h.rowBox("Folder")
			if tc.name == "a press that never moved" {
				handle, ok := h.tester.Find(locales.TreeDragHandleLabel("note.md"))
				if !ok {
					t.Fatal("note drag handle missing")
				}
				h.tester.Press(handle.X+handle.W/2, handle.Y+handle.H/2)
				h.tester.Frame()
			} else {
				h.dragNote(folder.X+folder.W/2, folder.Y+folder.H/2)
				if !h.handle.DragActive() {
					t.Fatal("the drag did not start, so its end proves nothing")
				}
			}
			tc.end(h, folder)
			// The frame the release lands in draws no card, and the one after
			// it has settled the session.
			h.tester.Frame()
			h.tester.Frame()
			h.assertNothingLeft(tc.name)
			h.assertAnotherDragWorks(tc.name)
		})
	}
}
