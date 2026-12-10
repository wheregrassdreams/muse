package shell

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/platform"
)

func writeRenameVault(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Old.md"), []byte("# Old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "Box"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Box", "Inner.md"), []byte("# Inner\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func newRenameApp(t *testing.T) (*App, string) {
	t.Helper()
	root := writeRenameVault(t)
	app := newFileTreeTestApp(t, root)
	store, err := platform.NewNavIconStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app.wireNavIcons(store)
	app.setWorkspace(root)
	return app, root
}

// TestSidebarNoteRenameInPlace: a note's own title becomes the field, and the
// committed name renames the file on disk while the row keeps its place.
func TestSidebarNoteRenameInPlace(t *testing.T) {
	app, root := newRenameApp(t)
	tester := ui.NewTester(app.View, 1200, 800)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if !tester.HasText("Old") {
		t.Fatalf("tree has no Old row: %q", tester.Texts())
	}
	app.beginTreeRename("Old.md")
	tester.Frame()
	field, ok := tester.Access(i18n.FilesRenameTitle())
	if !ok || field.Value != "Old" || !field.Focused {
		t.Fatalf("rename field = %+v (present=%v), want a focused field holding Old", field, ok)
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("New")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if _, err := os.Stat(filepath.Join(root, "New.md")); err != nil {
		t.Fatalf("New.md was not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "Old.md")); !os.IsNotExist(err) {
		t.Fatalf("Old.md still exists (err=%v)", err)
	}
	if app.renameState.inline != nil {
		t.Fatalf("rename still open after Enter: %+v", app.renameState.inline)
	}
	if !tester.HasText("New") {
		t.Fatalf("sidebar does not show New: %q", tester.Texts())
	}
}

// TestSidebarFolderRenameInPlace: a folder's name is the field, and the
// rename carries what it holds.
func TestSidebarFolderRenameInPlace(t *testing.T) {
	app, root := newRenameApp(t)
	tester := ui.NewTester(app.View, 1200, 800)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	app.beginTreeRename("Box")
	tester.Frame()
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("Holder")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if _, err := os.Stat(filepath.Join(root, "Holder", "Inner.md")); err != nil {
		t.Fatalf("Holder/Inner.md was not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "Box")); !os.IsNotExist(err) {
		t.Fatalf("Box still exists (err=%v)", err)
	}
	if !tester.HasText("Holder") {
		t.Fatalf("sidebar does not show Holder: %q", tester.Texts())
	}
}

// TestRenameEscapeLeavesTheName: Escape drops the draft before the host
// touches the disk, and the row shows the name it had.
func TestRenameEscapeLeavesTheName(t *testing.T) {
	app, root := newRenameApp(t)
	tester := ui.NewTester(app.View, 1200, 800)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	app.beginTreeRename("Old.md")
	tester.Frame()
	tester.Type("Wrong")
	tester.Frame()
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if app.renameState.inline != nil {
		t.Fatalf("rename still open after Escape: %+v", app.renameState.inline)
	}
	if _, err := os.Stat(filepath.Join(root, "Old.md")); err != nil {
		t.Fatalf("Escape renamed the note: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "OldWrong.md")); !os.IsNotExist(err) {
		t.Fatalf("Escape wrote OldWrong.md (err=%v)", err)
	}
	if !tester.HasText("Old") {
		t.Fatalf("row does not show Old after Escape: %q", tester.Texts())
	}
}

// TestRenameEmptyNameKeepsThePreviousOne: clearing the field and confirming it
// falls back rather than renaming anything to nothing.
func TestRenameEmptyNameKeepsThePreviousOne(t *testing.T) {
	app, root := newRenameApp(t)
	app.beginTreeRename("Old.md")
	app.commitRename("   ")
	if _, err := os.Stat(filepath.Join(root, "Old.md")); err != nil {
		t.Fatalf("Old.md was renamed by an empty name: %v", err)
	}
	if app.renameState.inline != nil {
		t.Fatalf("rename still open: %+v", app.renameState.inline)
	}
}

// TestRenameKeepsTheExtension: typing a note's name without the extension
// keeps the file's own, so the note stays Markdown.
func TestRenameKeepsTheExtension(t *testing.T) {
	app, root := newRenameApp(t)
	app.beginTreeRename("Old.md")
	app.commitRename("Fresh")
	if _, err := os.Stat(filepath.Join(root, "Fresh.md")); err != nil {
		t.Fatalf("Fresh.md was not written: %v", err)
	}
}

// TestRenameRejectsAPathSeparator: a name is one segment; the use case
// refuses a path and nothing moves.
func TestRenameRejectsAPathSeparator(t *testing.T) {
	app, root := newRenameApp(t)
	tester := ui.NewTester(app.View, 1200, 800)
	tester.Frame()
	app.beginTreeRename("Old.md")
	app.commitRename("nested/Old")
	if _, err := os.Stat(filepath.Join(root, "Old.md")); err != nil {
		t.Fatalf("Old.md moved after a refused name: %v", err)
	}
	if app.renameState.inline != nil {
		t.Fatalf("rename still open: %+v", app.renameState.inline)
	}
}

// TestVaultRenameIsInPlaceAndDisplayOnly: the brand row's name is the field;
// the vault's folder stays where it is, and the shown name is kept in the
// vault's own display store.
func TestVaultRenameIsInPlaceAndDisplayOnly(t *testing.T) {
	app, root := newRenameApp(t)
	tester := ui.NewTester(app.View, 1200, 800)
	tester.Frame()
	app.beginVaultRename()
	tester.Frame()
	field, ok := tester.Access(i18n.FilesRenameTitle())
	if !ok || field.Value != filepath.Base(root) || !field.Focused {
		t.Fatalf("vault field = %+v (present=%v), want the folder's name", field, ok)
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("Study")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if got := app.vaultShownName(); got != "Study" {
		t.Fatalf("shown vault name = %q, want Study", got)
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatalf("the vault folder moved: %v", err)
	}
	if app.renameState.display == nil || app.renameState.display.vaultLabel() != "Study" {
		t.Fatalf("the display name was not stored: %+v", app.renameState.display)
	}
	if !tester.HasText("Study") {
		t.Fatalf("brand row does not show Study: %q", tester.Texts())
	}
}

// TestTypeRenameEmptyKeepsTheDisplayLabel: the type row's empty commit keeps
// the label it showed, as every rename path now does.
func TestTypeRenameEmptyKeepsTheDisplayLabel(t *testing.T) {
	app, _, _ := typeDisplayFixture(t)
	if app.renameState.display == nil {
		t.Fatal("type display store is not wired")
	}
	app.beginTypeRename("project")
	app.commitRename("")
	if got := app.renameState.display.label("project"); got != "" {
		// With no override the row still shows the library label; what matters
		// is that no override was invented.
		t.Fatalf("an empty rename stored %q", got)
	}
	app.beginTypeRename("project")
	app.commitRename("Bets")
	if got := app.renameState.display.label("project"); got != "Bets" {
		t.Fatalf("display label = %q, want Bets", got)
	}
	app.beginTypeRename("project")
	app.commitRename("")
	if got := app.renameState.display.label("project"); got != "Bets" {
		t.Fatalf("empty commit replaced the previous name with %q", got)
	}
}
