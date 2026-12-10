package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	library "github.com/wheregrassdreams/tarn/internal/application/library"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

// trashTargetRect finds the sidebar's footer target. Its accessible label is
// set at rest too, so the same lookup works before and after a drag.
func trashTargetRect(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	rect, ok := tt.Find(i18n.CommonMoveToTrash())
	if !ok {
		t.Fatalf("the trash target is missing; texts=%v", tt.Texts())
	}
	return rect
}

// dragBetween presses at from's middle, crosses to to's middle and releases.
func dragBetween(tt *ui.Tester, from, to ui.Rect) {
	fromX, fromY := from.X+from.W/2, from.Y+from.H/2
	toX, toY := to.X+to.W/2, to.Y+to.H/2
	tt.Press(fromX, fromY)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tt.Move(fromX+(toX-fromX)*f, fromY+(toY-fromY)*f)
	}
	tt.Release(toX, toY)
	tt.Frame()
}

// dragRowToTrash drops the sidebar row named label on the footer's trash.
func dragRowToTrash(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	row, ok := tt.Find(label)
	if !ok {
		t.Fatalf("the row %q is missing; texts=%v", label, tt.Texts())
	}
	dragBetween(tt, row, trashTargetRect(t, tt))
}

// sidebarTester renders only the sidebar, refreshing the vault snapshot each
// frame as View does: without that the tree would keep reading the revision
// from before the move and never show its result.
func sidebarTester(a *App) *ui.Tester {
	tt := ui.NewTester(func(c *ui.Context) {
		if a.workspace.vault != nil {
			a.workspace.vaultSnapshot = a.workspace.vault.Snapshot()
		}
		a.renderSidebar(c)
	}, 320, 640)
	tt.Frame()
	return tt
}

// waitSidebarRow waits for the tree to gain or lose a row; a move reaches the
// tree through the vault's asynchronous rescan.
func waitSidebarRow(t *testing.T, tt *ui.Tester, label string, present bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		tt.Frame()
		_, ok := tt.Find(label)
		if ok == present {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("sidebar row %q present=%v, want %v; texts=%v", label, ok, present, tt.Texts())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// assertTrashed checks the one outcome both a drop and the menu must reach:
// the entry is in .trash with its bytes, the tree has no row, and no tab or
// selection still points at the missing document.
func assertTrashed(t *testing.T, a *App, tt *ui.Tester, source, trashed string, content []byte) {
	t.Helper()
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Fatalf("the item stayed at %q (stat err=%v)", source, err)
	}
	got, err := os.ReadFile(trashed)
	if err != nil {
		t.Fatalf("the item did not reach %q: %v", trashed, err)
	}
	if string(got) != string(content) {
		t.Fatalf("trashed content = %q, want %q", got, content)
	}
	if tt != nil {
		name := strings.TrimSuffix(filepath.Base(source), filepath.Ext(source))
		waitSidebarRow(t, tt, name, false)
	}
	if len(a.workspace.state.Tabs) != 0 {
		t.Fatalf("tabs still open after trashing: %+v", a.workspace.state.Tabs)
	}
	if a.documentPath() != "" {
		t.Fatalf("the trashed document is still open at %q", a.documentPath())
	}
	if a.sidebar.selectedPath != "" {
		t.Fatalf("the tree selection still points at %q", a.sidebar.selectedPath)
	}
}

// TestTrashDropMovesANoteAndClosesItsTab: a note dropped on the footer target
// leaves the tree and its tab, keeps its bytes in .trash/note.md, and a second
// note of the same name is numbered rather than overwriting it.
func TestTrashDropMovesANoteAndClosesItsTab(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "note.md")
	content := []byte("# note\n\nkept body\n")
	if err := os.WriteFile(source, content, 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, root)
	a.openNoteInTab(source)
	if len(a.workspace.state.Tabs) == 0 {
		t.Fatal("the note did not open as a tab")
	}

	tt := sidebarTester(a)
	dragRowToTrash(t, tt, "note")
	assertTrashed(t, a, tt, source, filepath.Join(root, ".trash", "note.md"), content)

	// A second note with the same name lands beside the first as "note 2.md".
	second := []byte("# second\n")
	if err := os.WriteFile(source, second, 0o644); err != nil {
		t.Fatal(err)
	}
	// The watcher is not part of this harness, so report the new file to the
	// vault the way it would.
	_ = a.workspace.vault.Refresh(source)
	a.storage.directoryCatalog.Invalidate()
	a.features.fileTree.InvalidateRows()
	waitSidebarRow(t, tt, "note", true)
	dragRowToTrash(t, tt, "note")
	if _, err := os.Stat(filepath.Join(root, ".trash", "note 2.md")); err != nil {
		t.Fatalf("the second note did not get a numbered name: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(root, ".trash", "note.md")); err != nil || string(got) != string(content) {
		t.Fatalf("the first trashed note was touched: %q (%v)", got, err)
	}
}

// TestTrashDropMovesAFolderTree: a folder is one thing on the tree and one
// move on disk, so its whole tree lands under .trash.
func TestTrashDropMovesAFolderTree(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "Project")
	if err := os.MkdirAll(filepath.Join(folder, "Child"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := []byte("# child\n")
	if err := os.WriteFile(filepath.Join(folder, "Child", "note.md"), content, 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, root)
	tt := sidebarTester(a)
	dragRowToTrash(t, tt, "Project")

	trashed := filepath.Join(root, ".trash", "Project", "Child", "note.md")
	assertTrashed(t, a, tt, folder, trashed, content)
	if _, err := os.Stat(filepath.Join(root, ".trash", "Project", "Child")); err != nil {
		t.Fatalf("the folder's own child is missing: %v", err)
	}
}

// TestDroppingATabOnTheTrashTrashesItsNote: the strip's own drag carries the
// same Note kind, so its pill lands on the same footer target and the host's
// mover closes the tab it came from.
func TestDroppingATabOnTheTrashTrashesItsNote(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "note.md")
	content := []byte("# Atlas\n")
	if err := os.WriteFile(source, content, 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, root)
	a.openNoteInTab(source)

	// The strip and the sidebar share one frame, as they do in the window.
	tt := ui.NewTester(func(c *ui.Context) {
		if a.workspace.vault != nil {
			a.workspace.vaultSnapshot = a.workspace.vault.Snapshot()
		}
		ui.Column(c).Children(func() {
			ui.Row(c).Height(44).Shrink(0).Children(func() { a.renderTabsBar(c) })
			a.renderSidebar(c)
		})
	}, 640, 700)
	tt.Frame()

	pill, ok := tt.Find("Atlas")
	if !ok {
		t.Fatalf("the tab pill is missing; texts=%v", tt.Texts())
	}
	target := trashTargetRect(t, tt)
	dragBetween(tt, pill, target)

	assertTrashed(t, a, tt, source, filepath.Join(root, ".trash", "note.md"), content)

	// The drag framework ended the session: nothing is armed and no copy is
	// still following the pointer.
	if a.tabs.drag.Drag.Active() {
		t.Fatal("the tab drag is still active after the drop")
	}
	quiet := trashTargetRect(t, tt)
	if quiet.W != target.W || quiet.H != target.H {
		t.Fatalf("the trash target stayed armed: %vx%v, want %vx%v", quiet.W, quiet.H, target.W, target.H)
	}
}

// TestMenuTrashUsesTheSameMoverAsTheDrop: the row menu's last item reaches the
// same host mover, so its effects are the drop's effects.
func TestMenuTrashUsesTheSameMoverAsTheDrop(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "note.md")
	content := []byte("# menu\n")
	if err := os.WriteFile(source, content, 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, root)
	a.openNoteInTab(source)

	tt := sidebarTester(a)
	if err := tt.RightClick("note"); err != nil {
		t.Fatalf("right click the row: %v; texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(i18n.CommonMoveToTrash()); err != nil {
		t.Fatalf("choose trash: %v; menu=%q", err, tt.Menu())
	}
	tt.Frame()
	assertTrashed(t, a, tt, source, filepath.Join(root, ".trash", "note.md"), content)
}

// TestTheTrashStaysOutOfTheTreeAndOverview: .trash is a dot-folder, so the
// existing hidden-entry rules keep it out of both projections; trashing needs
// no new exclusion in either.
func TestTheTrashStaysOutOfTheTreeAndOverview(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "note.md")
	if err := os.WriteFile(source, []byte("# note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, root)
	a.workspace.vaultSnapshot = a.workspace.vault.Snapshot()
	a.refreshLibrary()
	a.selectCollection(library.IDAll)

	// The note is on the overview before it is trashed, so its absence after
	// is evidence rather than an empty page.
	before := ui.NewTester(func(c *ui.Context) { a.renderCollectionHome(c, ui.Rect{W: 900 - 2*homePageMargin}) }, 900, 700)
	before.Frame()
	if _, ok := before.Find("note"); !ok {
		t.Fatalf("the overview had no card for the note before trashing; texts=%v", before.Texts())
	}

	a.trashVaultItem("note.md")

	// The index rebuild is asynchronous; the projection must settle without
	// the trashed path.
	deadline := time.Now().Add(2 * time.Second)
	for {
		a.workspace.vaultSnapshot = a.workspace.vault.Snapshot()
		a.refreshLibrary()
		a.selectCollection(library.IDAll)
		leaked := false
		for _, note := range a.activeCollectionNotes() {
			if note.Path == "note.md" || note.Path == ".trash" || strings.HasPrefix(note.Path, ".trash/") {
				leaked = true
			}
		}
		if !leaked {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the overview still lists the trashed note: %+v", a.activeCollectionNotes())
		}
		time.Sleep(10 * time.Millisecond)
	}

	for _, row := range a.sidebarTreeRows("") {
		if row.Path == ".trash" || strings.HasPrefix(row.Path, ".trash/") {
			t.Fatalf("the tree lists the trash row %q", row.Path)
		}
	}
	for _, folder := range a.moveVaultFolders() {
		if folder == ".trash" || strings.HasPrefix(folder, ".trash/") {
			t.Fatalf("the Move To menu lists the trash folder %q", folder)
		}
	}

	tt := sidebarTester(a)
	if _, ok := tt.Find(".trash"); ok {
		t.Fatal("the sidebar tree shows .trash")
	}

	home := ui.NewTester(func(c *ui.Context) { a.renderCollectionHome(c, ui.Rect{W: 900 - 2*homePageMargin}) }, 900, 700)
	home.Frame()
	if _, ok := home.Find(".trash"); ok {
		t.Fatal("the overview shows .trash")
	}
	if _, ok := home.Find("note"); ok {
		t.Fatal("the overview still has a card for the trashed note")
	}
}

// TestOverviewMenuTrashMovesTheNote: the card menu's trash entry reaches the
// same host mover, so the overview needs no path of its own.
func TestOverviewMenuTrashMovesTheNote(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "note.md")
	content := []byte("# note\n")
	if err := os.WriteFile(source, content, 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, root)
	a.workspace.vaultSnapshot = a.workspace.vault.Snapshot()
	a.refreshLibrary()
	a.selectCollection(library.IDAll)

	tt := ui.NewTester(func(c *ui.Context) { a.renderCollectionHome(c, ui.Rect{W: 900 - 2*homePageMargin}) }, 900, 700)
	tt.Frame()
	if err := tt.RightClick("note"); err != nil {
		t.Fatalf("right click the card: %v; texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(i18n.CommonMoveToTrash()); err != nil {
		t.Fatalf("choose trash: %v; menu=%q", err, tt.Menu())
	}
	tt.Frame()
	assertTrashed(t, a, nil, source, filepath.Join(root, ".trash", "note.md"), content)
}
