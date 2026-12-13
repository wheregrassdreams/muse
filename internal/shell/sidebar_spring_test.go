package shell

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// sidebarSpringApp is a vault with a root note and a closed folder holding a
// child, drawn by the real sidebar host: the tree is the host's, not a
// component fixture.
func sidebarSpringApp(t *testing.T) (*App, string, *ui.Tester) {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "Box"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"Note.md":      "# Note\n",
		"Box/Child.md": "# Child\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := newFileTreeTestApp(t, root)
	tt := ui.NewTester(func() { a.renderSidebar(nil) }, 400, 800)
	tt.Frame()
	return a, root, tt
}

func sidebarRow(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	rect, ok := tt.Find(label)
	if !ok {
		t.Fatalf("the sidebar row %q is missing; texts=%v", label, tt.Texts())
	}
	return rect
}

// dragSidebarTo presses a row and moves to a point, staying pressed: a drag
// that rests where it ended.
func dragSidebarTo(tt *ui.Tester, from ui.Rect, toX, toY float32) {
	tt.Press(ui.Point{X: from.X + from.W/2, Y: from.Y + from.H/2}, 0)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tt.MoveTo(ui.Point{
			X: from.X + from.W/2 + (toX-from.X-from.W/2)*f,
			Y: from.Y + from.H/2 + (toY-from.Y-from.H/2)*f,
		})
	}
}

// A drag resting on a closed folder opens it after the spring delay, and the
// child row the folder holds becomes reachable: the host rebuilds the
// retained sidebar from the tree state.
func TestSidebarSpringOpensAClosedFolderWhileDragging(t *testing.T) {
	a, root, tt := sidebarSpringApp(t)
	note := sidebarRow(t, tt, "Note")
	box := sidebarRow(t, tt, "Box")
	folder := filepath.Join(root, "Box")
	if a.features.fileTree.IsExpanded(folder) {
		t.Fatal("Box started open")
	}
	if tt.HasText("Child") {
		t.Fatal("a closed folder shows its child")
	}

	dragSidebarTo(tt, note, box.X+box.W/2, box.Y+box.H/2)
	tt.Frame()
	if a.features.fileTree.IsExpanded(folder) {
		t.Fatal("the folder opened at once")
	}
	if tt.HasText("Child") {
		t.Fatal("the folder's child appeared before the spring delay")
	}

	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if !a.features.fileTree.IsExpanded(folder) {
		t.Fatal("the drag rested on the closed folder but it did not open")
	}
	if !tt.HasText("Child") {
		t.Fatalf("the opened folder's child is not reachable; texts=%v", tt.Texts())
	}
}

// A drag that only crosses the folder leaves it closed, and so does one that
// rests on it and leaves before the delay.
func TestSidebarSpringDoesNotOpenOnAQuickPassOrALeavingDrag(t *testing.T) {
	a, root, tt := sidebarSpringApp(t)
	note := sidebarRow(t, tt, "Note")
	box := sidebarRow(t, tt, "Box")
	folder := filepath.Join(root, "Box")

	// Cross the folder and keep going: the pointer leaves before the wait.
	dragSidebarTo(tt, note, box.X+box.W/2, box.Y+box.H/2)
	tt.Frame()
	tt.MoveTo(ui.Point{X: note.X + note.W/2, Y: note.Y + note.H/2})
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if a.features.fileTree.IsExpanded(folder) {
		t.Fatal("a folder the drag crossed opened")
	}
	if tt.HasText("Child") {
		t.Fatal("a crossed folder's child appeared")
	}

	// Rest on it, then leave before the delay: the wait is cancelled.
	dragSidebarTo(tt, note, box.X+box.W/2, box.Y+box.H/2)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.MoveTo(ui.Point{X: note.X + note.W/2, Y: note.Y + note.H/2})
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if a.features.fileTree.IsExpanded(folder) {
		t.Fatal("a folder the drag left before the delay opened")
	}

	// Coming back starts a fresh wait, so the spring is not left cancelled.
	dragSidebarTo(tt, note, box.X+box.W/2, box.Y+box.H/2)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if !a.features.fileTree.IsExpanded(folder) {
		t.Fatal("the folder did not open after the drag came back and rested")
	}
}

// Dropping into the folder the spring just opened lands the note in it: the
// opened children are a real drop target, not a painted promise.
func TestSidebarSpringOpenedFolderTakesTheDrop(t *testing.T) {
	_, root, tt := sidebarSpringApp(t)
	note := sidebarRow(t, tt, "Note")
	box := sidebarRow(t, tt, "Box")
	folder := filepath.Join(root, "Box")

	dragSidebarTo(tt, note, box.X+box.W/2, box.Y+box.H/2)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("Child") {
		t.Fatalf("the folder did not open; texts=%v", tt.Texts())
	}

	child := sidebarRow(t, tt, "Child")
	tt.MoveTo(ui.Point{X: child.X + child.W/2, Y: child.Y + child.H/2})
	tt.Frame()
	tt.Release(ui.Point{X: child.X + child.W/2, Y: child.Y + child.H/2})
	tt.Frame()

	moved := filepath.Join(folder, "Note.md")
	if _, err := os.Stat(moved); err != nil {
		t.Fatalf("the note did not land in the opened folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "Note.md")); !os.IsNotExist(err) {
		t.Fatalf("the note stayed at the root (stat err=%v)", err)
	}
}
