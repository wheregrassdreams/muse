package shell

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	library "github.com/wheregrassdreams/tarn/internal/application/library"
	explorer "github.com/wheregrassdreams/tarn/internal/shell/features/explorer"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	vaultfiles "github.com/wheregrassdreams/tarn/vault/files"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func vaultRowsForIntegration(a *App, root string) []explorer.Row {
	files := vaultfiles.NewFileUseCases(root, a.storage.fileOperations, nil)
	return a.features.fileTree.Rows(root, explorer.CatalogPort{
		Pending:  a.workspace.vault == nil || !a.workspace.vaultSnapshot.CatalogReady || filepath.Clean(a.workspace.vaultSnapshot.Root) != filepath.Clean(root),
		Revision: a.workspace.vaultSnapshot.FilesRevision,
		Children: func(directory string) []explorer.CatalogEntry {
			if a.workspace.vault == nil || !a.workspace.vaultSnapshot.CatalogReady || filepath.Clean(a.workspace.vaultSnapshot.Root) != filepath.Clean(root) {
				return nil
			}
			entries := files.CatalogChildren(a.workspace.vault, a.storage.directoryCatalog, directory, vaultfiles.CatalogVersion{
				Ready: a.workspace.vaultSnapshot.CatalogReady, Revision: a.workspace.vaultSnapshot.FilesRevision,
			})
			children := make([]explorer.CatalogEntry, 0, len(entries))
			for _, entry := range entries {
				switch entry.Kind {
				case vaultfiles.EntryDirectory:
					children = append(children, explorer.CatalogEntry{Path: entry.Path, Kind: explorer.CatalogDirectory})
				case vaultfiles.EntryRegular:
					children = append(children, explorer.CatalogEntry{Path: entry.Path, Kind: explorer.CatalogFile})
				}
			}
			return children
		},
		VisibleFile: doctypes.IsVisibleWorkspacePath,
	})
}

func TestCatalogVersionRefreshesTreeCachedBeforeVaultStartup(t *testing.T) {
	root := t.TempDir()
	note := filepath.Join(root, "first.md")
	if err := os.WriteFile(note, []byte("# first"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newFileTreeTestApp(t, root)
	session := a.workspace.vault
	a.workspace.vault = nil
	a.workspace.vaultSnapshot = applicationvault.SessionSnapshot{}

	a.setWorkspace(root)
	if got := vaultRowsForIntegration(a, root); len(got) != 0 {
		t.Fatalf("rows before vault startup = %v, want empty", got)
	}

	a.workspace.vault = session
	a.workspace.vaultSnapshot = session.Snapshot()
	got := vaultRowsForIntegration(a, root)
	if len(got) != 1 || got[0].Path != note {
		t.Fatalf("rows after SessionReady = %+v, want [%s]", got, note)
	}
}

func TestCloseVaultSessionReleasesWikiSuggestionData(t *testing.T) {
	root := t.TempDir()
	a := newFileTreeTestApp(t, root)
	session := a.workspace.vault

	a.closeVaultSessionNow()

	if a.workspace.vault != nil {
		t.Fatal("closeVaultSessionNow left a vault session attached")
	}
	if session.Snapshot().Ready || session.WikiSuggestions() != nil {
		t.Fatal("closeVaultSessionNow retained data for the closed session")
	}
}

func TestWorkspaceSwitchReleasesPreviousVaultSession(t *testing.T) {
	oldRoot, newRoot := t.TempDir(), t.TempDir()
	a := newFileTreeTestApp(t, oldRoot)
	session := a.workspace.vault

	a.setWorkspace(newRoot)

	if a.workspace.vault == session {
		t.Fatal("workspace switch retained the previous vault session")
	}
}

// TestApplyVaultResultRefreshesForMergedChanged pins the widened refresh
// gate: a result whose Changed was merged in from an overwritten notification
// must run the external-change coordination even though its Kind is not
// FilesRefreshed.
func TestApplyVaultResultRefreshesForMergedChanged(t *testing.T) {
	a := New()
	result := applicationvault.Result{
		Kind:     applicationvault.QueryCompleted,
		Changed:  []string{"/vault/a.md", "/vault/b.md"},
		Snapshot: applicationvault.SessionSnapshot{IndexRevision: 4},
	}
	if !a.applyVaultResult(result) {
		t.Fatal("applyVaultResult skipped the refresh coordination for merged Changed")
	}
	if a.workspace.vaultSnapshot.IndexRevision != 4 {
		t.Fatalf("vault snapshot = %+v, want the result snapshot", a.workspace.vaultSnapshot)
	}
}

// TestApplyVaultResultRefreshesOnFull keeps the full-rescan signal working
// when no path was named.
func TestApplyVaultResultRefreshesOnFull(t *testing.T) {
	a := New()
	result := applicationvault.Result{
		Kind:     applicationvault.LinksRefreshed,
		Full:     true,
		Snapshot: applicationvault.SessionSnapshot{IndexRevision: 5},
	}
	if !a.applyVaultResult(result) {
		t.Fatal("applyVaultResult skipped the refresh coordination for a full result")
	}
}

// TestApplyVaultResultSkipsRefreshWithoutChangeSignal guards against running
// the coordination for notifications that only update state or search.
func TestApplyVaultResultSkipsRefreshWithoutChangeSignal(t *testing.T) {
	a := New()
	result := applicationvault.Result{
		Kind:     applicationvault.QueryCompleted,
		Snapshot: applicationvault.SessionSnapshot{IndexRevision: 6},
	}
	if a.applyVaultResult(result) {
		t.Fatal("applyVaultResult ran the refresh coordination without Changed or Full")
	}
	if a.workspace.vaultSnapshot.IndexRevision != 6 {
		t.Fatalf("vault snapshot = %+v, want the result snapshot", a.workspace.vaultSnapshot)
	}
}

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
	tt.Press(ui.Point{X: fromX, Y: fromY}, 0)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tt.MoveTo(ui.Point{X: fromX + (toX-fromX)*f, Y: fromY + (toY-fromY)*f})
	}
	tt.Release(ui.Point{X: toX, Y: toY})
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

// pumpVaultOnFrame drives the vault's result stream while a test frames, as
// the window's shared tick does: a move records itself through Refresh, and
// only the applied result carries the revision that makes the retained tree
// re-read the catalog. A 1.0 view runs once, so a tester's view cannot do this
// by itself; the loop lasts as long as the tester's window.
func pumpVaultOnFrame(a *App) {
	ui.OnFrame(func(ui.Frame) bool {
		a.pollVault()
		return true
	})
}

// sidebarTester renders only the sidebar, refreshing the vault snapshot each
// frame as View does: without that the tree would keep reading the revision
// from before the move and never show its result.
func sidebarTester(a *App) *ui.Tester {
	tt := ui.NewTester(func() {
		if a.workspace.vault != nil {
			a.workspace.vaultSnapshot = a.workspace.vault.Snapshot()
		}
		pumpVaultOnFrame(a)
		a.renderSidebar(nil)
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
	tt := ui.NewTester(func() {
		if a.workspace.vault != nil {
			a.workspace.vaultSnapshot = a.workspace.vault.Snapshot()
		}
		pumpVaultOnFrame(a)
		ui.Column().Children(func() {
			ui.Row().Style(s.Height(44), s.NoShrink(true)).Children(func() { a.renderTabsBar() })
			a.renderSidebar(nil)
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
	if strip := a.stripForSession(a.windowing.viewing); strip != nil && strip.Dragging() {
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
	before := ui.NewTester(func() { a.renderCollectionHome(ui.Rect{W: 900 - 2*homePageMargin}) }, 900, 700)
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

	home := ui.NewTester(func() { a.renderCollectionHome(ui.Rect{W: 900 - 2*homePageMargin}) }, 900, 700)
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

	tt := ui.NewTester(func() { a.renderCollectionHome(ui.Rect{W: 900 - 2*homePageMargin}) }, 900, 700)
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

// TestHomeCardPreviewIsInert checks that an All-notes card is one button
// showing a picture of its note: a wheel over the preview scrolls the
// overview, never anything inside the card, and the card still opens its
// note on a click.
func TestHomeCardPreviewIsInert(t *testing.T) {
	a, tt, _ := runtimeFixtureCopy(t, "../../testdata/vault-fixture")
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Projects/Atlas/Overview.md")
		return ok
	})
	// Smaller than the fixture's overview: the rows overflow, so the page
	// has somewhere to scroll.
	tt.Resize(float32(800), float32(600))
	a.selectCollection("all")
	tt.SetWindowActive(true)
	tt.Frame()

	card, ok := tt.Find("Atlas Overview")
	if !ok {
		t.Fatalf("no Atlas Overview card; texts: %v", tt.Texts())
	}
	// A wheel over the preview turns the overview.
	before := a.home.scroll.Y()
	tt.MoveTo(ui.Point{X: card.X + card.W/2, Y: card.Y + 150})
	tt.Frame()
	tt.Wheel(ui.Point{X: card.X + card.W/2, Y: card.Y + 150}, 0, 120, false, 0)
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if got := a.home.scroll.Y(); got <= before {
		t.Fatalf("a wheel over a card scrolled nothing: the page's scroll %v -> %v", before, got)
	}

	a.selectCollection("all")
	tt.Frame()
	card, ok = tt.Find("Atlas Overview")
	if !ok {
		t.Fatalf("no Atlas Overview card after returning to the overview")
	}
	// A click on the preview, in the card's body, opens the note.
	tt.MoveTo(ui.Point{X: card.X + card.W/2, Y: card.Y + 200})
	tt.Frame()
	tt.ClickAt(ui.Point{X: card.X + card.W/2, Y: card.Y + 200})
	waitDocument(t, tt, func() bool {
		return strings.HasSuffix(a.documentPath(), "Projects/Atlas/Overview.md")
	})
}

func TestSwitchingWorkspaceClearsDocumentAndShowsVaultActions(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "Notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, root)
	a.applyOpen(filepath.Join(t.TempDir(), "Old.md"), "old vault content")
	a.setWorkspace(root)

	if a.documentPath() != "" || a.documentSource() != "" || a.documentDirty() {
		t.Fatalf("workspace switch retained prior document: path=%q source=%q dirty=%v", a.documentPath(), a.documentSource(), a.documentDirty())
	}
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if !tt.HasText(i18n.CollectionNewNote()) || !tt.HasText(i18n.CollectionOpenFile()) {
		t.Fatalf("vault landing actions missing: %q", tt.Texts())
	}
}

func TestSettingSameWorkspaceKeepsCurrentDocument(t *testing.T) {
	root := t.TempDir()
	a := newFileTreeTestApp(t, root)
	a.setWorkspace(root)
	a.applyOpen(filepath.Join(root, "Current.md"), "keep me")
	a.setWorkspace(root)
	if a.documentPath() != filepath.Join(root, "Current.md") || a.documentSource() != "keep me" {
		t.Fatalf("reselecting same workspace cleared document: path=%q source=%q", a.documentPath(), a.documentSource())
	}
}

// waitUntil frames the window until check holds or the timeout expires. Unlike
// waitDocument it reports rather than fails, so one surface's failure does not
// hide the others in a characterization test.
func waitUntil(tt *ui.Tester, timeout time.Duration, check func() bool) bool {
	deadline := time.Now().Add(timeout)
	for {
		if check() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		tt.Frame()
		time.Sleep(20 * time.Millisecond)
	}
}

// TestSelfReferenceDeletesLikeAnyOtherText pins the reported bug: a note that
// links to itself keeps that reference when the user selects it the way any
// other text is selected — a pointer press on the visible label, dragged
// across it, then Backspace. The reference must leave the editor, the file on
// disk, and the vault's index, exactly as the keyboard path already does.
//
// The wiki-link pointer path consumes the press as navigation before any
// selection starts (input_production.go:press). When the target is the note
// itself, that navigation resolves to the same document at offset 0, so the
// click is a silent no-op that parks the caret at the top: no selection is
// made, Backspace deletes nothing, and typing inserts elsewhere while the
// reference stays. The subtest with the keyboard selection shows the editor
// can delete the reference once a selection exists; the pointer is the broken
// part.
func TestSelfReferenceDeletesLikeAnyOtherText(t *testing.T) {
	const selfBody = "This note points at [[Self]] and at [[Self|itself]].\n"

	newVault := func(t *testing.T, notes map[string]string, open string) (*App, *ui.Tester, string) {
		t.Helper()
		notes["Self.md"] = selfBody
		a, tt, path := runtimeFixtureWithNotes(t, notes)
		doc := filepath.Join(filepath.Dir(path), filepath.FromSlash(open))
		openTestDocument(t, a, doc)
		waitDocument(t, tt, func() bool {
			return a.documentPath() == doc && a.workspace.vault != nil && len(a.workspace.vault.Outgoing("Self.md")) > 0
		})
		tt.Frame()
		a.noteEditor().FocusCommands().Focus()
		tt.Frame()
		return a, tt, doc
	}

	// dragLink presses on the link's first source offset, drags past its end
	// and releases: the selection gesture a reader uses on a link's label.
	dragLink := func(t *testing.T, a *App, tt *ui.Tester, start, end int) {
		t.Helper()
		x1, y, ok := a.noteEditor().NavigationCommands().WindowPoint(start)
		if !ok {
			t.Fatalf("no window point for link start %d", start)
		}
		x2, _, ok := a.noteEditor().NavigationCommands().WindowPoint(end)
		if !ok {
			t.Fatalf("no window point for link end %d", end)
		}
		tt.Press(ui.Point{X: x1 + 0.5, Y: y}, 0)
		tt.Frame()
		tt.MoveTo(ui.Point{X: x2 + 2, Y: y})
		tt.Frame()
		tt.Release(ui.Point{X: x2 + 2, Y: y})
		tt.Frame()
	}

	// assertDeleted checks the three surfaces the report names: the editor
	// source, the saved file, and the link index. Typing after the attempt is
	// part of the report: the reference must not stay or come back because the
	// caret never entered it.
	assertDeleted := func(t *testing.T, a *App, tt *ui.Tester, doc, reference string) {
		t.Helper()
		if source := a.noteEditor().Source(); strings.Contains(source, reference) {
			selection := a.noteEditor().NavigationCommands().SelectionRange()
			t.Errorf("the self-reference %q survived Backspace: source=%q caret=%d selection=%+v",
				reference, source, a.noteEditor().NavigationCommands().Caret(), selection)
		}
		tt.Type("x")
		tt.Frame()
		if source := a.noteEditor().Source(); strings.Contains(source, reference) {
			t.Errorf("the self-reference %q came back after typing: source=%q", reference, source)
		}
		waitUntil(tt, 4*time.Second, func() bool {
			saved, err := os.ReadFile(doc)
			return err == nil && !strings.Contains(string(saved), reference)
		})
		saved, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(saved), reference) {
			t.Errorf("the saved file still contains %q: %q", reference, saved)
		}
		waitUntil(tt, 4*time.Second, func() bool {
			for _, link := range a.workspace.vault.Outgoing("Self.md") {
				if link.Kind == "wiki" && link.Target == "Self" && link.Label == "" {
					return false
				}
			}
			return true
		})
		for _, link := range a.workspace.vault.Outgoing("Self.md") {
			if link.Kind == "wiki" && link.Target == "Self" && link.Label == "" {
				t.Errorf("the link index still has the deleted self-reference: %+v", link)
			}
		}
	}

	t.Run("pointer drag deletes the reference", func(t *testing.T) {
		a, tt, doc := newVault(t, map[string]string{}, "Self.md")
		source := a.noteEditor().Source()
		start := strings.Index(source, "[[Self]]")
		if start < 0 {
			t.Fatalf("fixture has no self-reference: %q", source)
		}
		dragLink(t, a, tt, start, start+len("[[Self]]"))
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		assertDeleted(t, a, tt, doc, "[[Self]]")
	})

	t.Run("keyboard selection deletes the reference", func(t *testing.T) {
		a, tt, doc := newVault(t, map[string]string{}, "Self.md")
		source := a.noteEditor().Source()
		start := strings.Index(source, "[[Self]]")
		a.noteEditor().NavigationCommands().Select(start, start+len("[[Self]]"))
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		assertDeleted(t, a, tt, doc, "[[Self]]")
	})

	t.Run("pointer drag deletes a self embed", func(t *testing.T) {
		a, tt, _ := newVault(t, map[string]string{}, "Self.md")
		body := "This note embeds ![[Self]] here.\n"
		if err := a.noteEditor().ReplaceUser(body); err != nil {
			t.Fatal(err)
		}
		waitDocument(t, tt, func() bool { return a.noteEditor().Source() == body })
		start := strings.Index(body, "![[Self]]")
		dragLink(t, a, tt, start, start+len("![[Self]]"))
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		if source := a.noteEditor().Source(); strings.Contains(source, "![[Self]]") {
			t.Errorf("the self embed survived Backspace: %q", source)
		}
	})

	t.Run("pointer drag deletes a Markdown link to the note", func(t *testing.T) {
		a, tt, _ := newVault(t, map[string]string{}, "Self.md")
		body := "This note points at [itself](Self.md) here.\n"
		if err := a.noteEditor().ReplaceUser(body); err != nil {
			t.Fatal(err)
		}
		waitDocument(t, tt, func() bool { return a.noteEditor().Source() == body })
		start := strings.Index(body, "[itself](Self.md)")
		dragLink(t, a, tt, start, start+len("[itself](Self.md)"))
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		if source := a.noteEditor().Source(); strings.Contains(source, "[itself](Self.md)") {
			t.Errorf("the Markdown self link survived Backspace: %q", source)
		}
	})

	t.Run("control link to another note deletes", func(t *testing.T) {
		a, tt, doc := newVault(t, map[string]string{"Other.md": "# Other\n\nbody\n"}, "Self.md")
		body := "This note points at [[Other]] and at [[Other|other]].\n"
		if err := a.noteEditor().ReplaceUser(body); err != nil {
			t.Fatal(err)
		}
		waitDocument(t, tt, func() bool { return a.noteEditor().Source() == body })
		start := strings.Index(body, "[[Other]]")
		a.noteEditor().NavigationCommands().Select(start, start+len("[[Other]]"))
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		if source := a.noteEditor().Source(); strings.Contains(source, "[[Other]]") {
			t.Errorf("the control reference survived Backspace: %q", source)
		}
		waitDocument(t, tt, func() bool { return !a.noteEditor().Snapshot().Dirty })
		saved, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(saved), "[[Other]]") {
			t.Errorf("the saved control note still contains the deleted link: %q", saved)
		}
		waitUntil(tt, 4*time.Second, func() bool {
			for _, link := range a.workspace.vault.Outgoing("Self.md") {
				if link.Kind == "wiki" && link.Target == "Other" && link.Label == "" {
					return false
				}
			}
			return true
		})
	})
}

// TestSelfReferenceIsListedInTheLinksSheetButDoesNotBlockDeletion records the
// dialog surface: a self-referencing note is listed as its own incoming link
// (the note is the source of that link), the sheet closes back onto the same
// document, and the editor still deletes the reference afterwards.
func TestSelfReferenceIsListedInTheLinksSheetButDoesNotBlockDeletion(t *testing.T) {
	body := "This note points at [[Self]] and at [[Self|itself]].\n"
	a, tt, path := runtimeFixtureWithNotes(t, map[string]string{"Self.md": body})
	self := filepath.Join(filepath.Dir(path), "Self.md")
	openTestDocument(t, a, self)
	waitDocument(t, tt, func() bool { return a.documentPath() == self && len(a.workspace.vault.Backlinks("Self.md")) == 2 })
	tt.Frame()

	a.openLinks()
	waitDocument(t, tt, func() bool {
		return !a.workspace.vaultSnapshot.LinksBusy && len(a.workspace.vaultSnapshot.Incoming) > 0
	})
	incoming := a.workspace.vault.BacklinkSources("Self.md")
	if len(incoming) != 1 || incoming[0].Source != "Self.md" || incoming[0].Count != 2 {
		t.Fatalf("self-reference incoming rows = %+v, want one Self.md row with both links", incoming)
	}
	if !tt.HasText("Self.md") {
		t.Fatalf("the sheet did not list the note itself: %q", tt.Texts())
	}
	// The row's open action is a same-note navigation; closing the sheet must
	// not disturb the buffer or the tab.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	waitDocument(t, tt, func() bool { return !a.workspace.vaultSnapshot.LinksOpen })
	if a.documentPath() != self {
		t.Fatalf("closing the links sheet changed the document to %q", a.documentPath())
	}

	source := a.noteEditor().Source()
	start := strings.Index(source, "[[Self]]")
	a.noteEditor().FocusCommands().Focus()
	a.noteEditor().NavigationCommands().Select(start, start+len("[[Self]]"))
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if source := a.noteEditor().Source(); strings.Contains(source, "[[Self]]") {
		t.Fatalf("the links sheet cycle blocked deleting the self-reference: %q", source)
	}
	waitDocument(t, tt, func() bool { return len(a.workspace.vault.Backlinks("Self.md")) == 1 })
	if got := len(a.workspace.vault.Backlinks("Self.md")); got != 1 {
		t.Fatalf("backlinks after deleting one of two self links = %d, want the labeled one", got)
	}
}

// TestSelfReferenceLinkNavigationPolicy pins the seam the editor consults on a
// wiki-link press: a bare self-reference and an unresolved target must not
// consume the press (so the caret and a drag selection work), while an
// anchored self link and a link to another note keep following it. The press
// assertions check the same policy end to end through the real editor.
func TestSelfReferenceLinkNavigationPolicy(t *testing.T) {
	body := "Intro [[Self]] and [[Self#Section]] and [[Other]] and [[Missing]].\n\n# Section\n\nbody\n"
	a, tt, path := runtimeFixtureWithNotes(t, map[string]string{
		"Self.md":  body,
		"Other.md": "# Other\n\nbody\n",
	})
	self := filepath.Join(filepath.Dir(path), "Self.md")
	openTestDocument(t, a, self)
	waitDocument(t, tt, func() bool {
		if a.workspace.vault == nil || len(a.workspace.vault.Outgoing("Self.md")) != 4 {
			return false
		}
		_, ok := a.workspace.vault.ResolveLink("Self.md", "Self#Section")
		return ok
	})
	tt.Frame()
	a.noteEditor().FocusCommands().Focus()
	tt.Frame()

	for _, tc := range []struct {
		href string
		want bool
		why  string
	}{
		{"wiki:Self", false, "a bare self-reference would only move the caret inside the note"},
		{"wiki:Self#Section", true, "an anchored self link still navigates to the heading"},
		{"wiki:Other", true, "a link to another note still opens it"},
		{"wiki:Missing", false, "an unresolved target has nowhere to navigate to"},
		{"wiki:Self#Nope", false, "an unresolved heading has nowhere to navigate to"},
	} {
		if got := a.linkNavigates(tc.href); got != tc.want {
			t.Errorf("linkNavigates(%q) = %v, want %v: %s", tc.href, got, tc.want, tc.why)
		}
	}

	clickLink := func(t *testing.T, a *App, tt *ui.Tester, start int) {
		t.Helper()
		x, y, ok := a.noteEditor().NavigationCommands().WindowPoint(start + 2)
		if !ok {
			t.Fatalf("no window point for link at %d", start)
		}
		tt.ClickAt(ui.Point{X: x, Y: y})
		tt.Frame()
	}

	// A bare self-reference: the click must place the caret, not jump to the
	// top (which is what following the same note at offset 0 used to do).
	a.noteEditor().NavigationCommands().Select(0, 0)
	tt.Frame()
	clickLink(t, a, tt, strings.Index(body, "[[Self]]"))
	if a.documentPath() != self {
		t.Fatalf("a bare self-reference click changed the document to %q", a.documentPath())
	}
	if caret := a.noteEditor().NavigationCommands().Caret(); caret == 0 {
		t.Errorf("a bare self-reference click did not place the caret (caret=%d)", caret)
	}

	// An unresolved target: same, the press must not be swallowed.
	a.noteEditor().NavigationCommands().Select(0, 0)
	tt.Frame()
	clickLink(t, a, tt, strings.Index(body, "[[Missing]]"))
	if a.documentPath() != self {
		t.Fatalf("an unresolved link click changed the document to %q", a.documentPath())
	}
	if caret := a.noteEditor().NavigationCommands().Caret(); caret == 0 {
		t.Errorf("an unresolved link click did not place the caret (caret=%d)", caret)
	}

	// An anchored self link still navigates to its heading.
	a.noteEditor().NavigationCommands().Select(0, 0)
	tt.Frame()
	clickLink(t, a, tt, strings.Index(body, "[[Self#Section]]"))
	if a.documentPath() != self {
		t.Fatalf("an anchored self link changed the document to %q", a.documentPath())
	}
	// The same-note navigation lands on the heading's source offset (the
	// marker itself), unlike opening another note, which settles on the
	// heading text. Either way it must leave the clicked link for the heading
	// line, not stay where the press landed.
	heading := strings.Index(body, "# Section")
	if caret := a.noteEditor().NavigationCommands().Caret(); caret < heading {
		t.Errorf("anchored self link caret = %d, want the heading line at %d or later", caret, heading)
	}

	// A link to another note still opens it.
	clickLink(t, a, tt, strings.Index(body, "[[Other]]"))
	waitDocument(t, tt, func() bool { return filepath.Base(a.documentPath()) == "Other.md" })
}
