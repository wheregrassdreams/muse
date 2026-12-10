package shell

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/i18n"
)

// TestSidebarMoveToMovesTheOpenNote: choosing the row menu's Move To entry is
// the same intent a drop emits, so the host moves the file through
// moveTreeEntries and the open document, the tree's selection and the rows
// follow the moved path.
func TestSidebarMoveToMovesTheOpenNote(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "note.md")
	if err := os.WriteFile(source, []byte("# note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(root, "Archive")
	if err := os.Mkdir(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, root)
	a.applyOpen(source, "# note\n")

	tt := ui.NewTester(a.renderSidebar, 320, 640)
	tt.Frame()
	if err := tt.RightClick("note"); err != nil {
		t.Fatalf("right click the note row: %v; texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(i18n.CommonMoveTo(), "Archive"); err != nil {
		t.Fatalf("choose Archive: %v; menu=%v", err, tt.Menu())
	}
	tt.Frame()

	moved := filepath.Join(destination, "note.md")
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Fatalf("the note stayed at %q (stat err=%v)", source, err)
	}
	if _, err := os.Stat(moved); err != nil {
		t.Fatalf("the note did not reach %q: %v", moved, err)
	}
	if a.documentPath() != moved {
		t.Fatalf("the open document is %q, want %q", a.documentPath(), moved)
	}
	if filepath.Clean(a.sidebar.selectedPath) != moved {
		t.Fatalf("the tree selection is %q, want %q", a.sidebar.selectedPath, moved)
	}
}

// TestMoveVaultFoldersListsDirectoriesInTreeOrder: the menu is built from the
// catalog only when it opens, and reads like the tree: folders only, depth
// first, names compared without case.
func TestMoveVaultFoldersListsDirectoriesInTreeOrder(t *testing.T) {
	root := t.TempDir()
	for _, directory := range []string{"alpha/Nested", "Beta", "Zeta", "node_modules"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(directory)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "alpha", "note.md"), []byte("# note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, root)
	want := []string{"alpha", "alpha/Nested", "Beta", "Zeta"}
	if got := a.moveVaultFolders(); !reflect.DeepEqual(got, want) {
		t.Fatalf("folders = %q, want %q", got, want)
	}
}

// TestSidebarMoveToMovesAFolderAndKeepsItsExpansion: a folder goes where a
// drop would put it, and the expansion state follows it rather than staying
// behind at the old path.
func TestSidebarMoveToMovesAFolderAndKeepsItsExpansion(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "MoveMe")
	if err := os.MkdirAll(filepath.Join(source, "Child"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "Child", "note.md"), []byte("# note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(root, "Archive")
	if err := os.Mkdir(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, root)
	a.features.fileTree.SetExpanded(source, true)

	tt := ui.NewTester(a.renderSidebar, 320, 640)
	tt.Frame()
	if err := tt.RightClick("MoveMe"); err != nil {
		t.Fatalf("right click the folder row: %v; texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(i18n.CommonMoveTo(), "Archive"); err != nil {
		t.Fatalf("choose Archive: %v; menu=%v", err, tt.Menu())
	}
	tt.Frame()

	moved := filepath.Join(destination, "MoveMe")
	if _, err := os.Stat(filepath.Join(moved, "Child", "note.md")); err != nil {
		t.Fatalf("the folder did not reach %q: %v", moved, err)
	}
	if !a.features.fileTree.IsExpanded(moved) {
		t.Fatalf("the moved folder is not expanded at %q", moved)
	}
	if a.features.fileTree.IsExpanded(source) {
		t.Fatalf("the expansion stayed at the old path %q", source)
	}
}
