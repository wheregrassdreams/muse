package shell

// The vault's move surface, seen from the tabs: a rename, a move into another
// folder, a move out of the vault and a delete must leave every tab pointing at
// the file it actually shows — pictures included, since an image tab has no
// note editor path for the old focused-pane relocation to carry.

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	applicationagent "github.com/wheregrassdreams/tarn/internal/agent"
	vaultfileapp "github.com/wheregrassdreams/tarn/vault/files"
)

// assertImageTabStillShows renders the window and checks the picture itself:
// following the path is only useful if the viewer followed it too.
func assertImageTabStillShows(t *testing.T, a *App) {
	t.Helper()
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if got := magentaPixels(t, tt); got == 0 {
		t.Fatal("the image tab no longer draws its picture after the move")
	}
}

func TestRenamingAnImageTabMovesItsPath(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(path)
	tab, pane := imageTabPane(t, a, path)

	a.commitTreeRename("photo.png", "renamed.png")
	renamed := filepath.Join(dir, "renamed.png")

	if _, _, ok := a.tabForPath(path); ok {
		t.Fatal("a tab still shows the path the picture left")
	}
	movedTab, movedPane, ok := a.tabForPath(renamed)
	if !ok || movedTab != tab.ID || movedPane != pane {
		t.Fatalf("tab after rename = %q/%q ok=%v, want %q/%q", movedTab, movedPane, ok, tab.ID, pane)
	}
	if got := a.imagePanePath(pane); got != renamed {
		t.Fatalf("image pane shows %q, want %q", got, renamed)
	}
	if a.sidebar.selectedPath != renamed {
		t.Fatalf("selection = %q, want %q", a.sidebar.selectedPath, renamed)
	}
	updated, ok := a.tabByID(tab.ID)
	if !ok {
		t.Fatal("the image tab disappeared")
	}
	if got := a.tabTitle(updated); got != "renamed" {
		t.Fatalf("tab title = %q, want renamed", got)
	}
	assertImageTabStillShows(t, a)
}

// TestRenamingANoteMovesABackgroundTabsPath is the note half of the same
// hole: the old relocation only followed the focused editor, so a rename of a
// background tab's note left that tab on a path that no longer existed.
func TestRenamingANoteMovesABackgroundTabsPath(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"alpha.md": "---\ntitle: Alpha\n---\n\nalpha body\n",
		"beta.md":  "---\ntitle: Beta\n---\n\nbeta body\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	alpha := filepath.Join(dir, "alpha.md")
	beta := filepath.Join(dir, "beta.md")
	a.openNoteInTab(alpha)
	a.openNoteInTab(beta)
	alphaTab, _, ok := a.tabForPath(alpha)
	if !ok {
		t.Fatal("the first note has no tab")
	}
	a.activateTab(alphaTab)

	a.commitTreeRename("beta.md", "gamma.md")
	gamma := filepath.Join(dir, "gamma.md")

	_, betaPane, ok := a.tabForPath(gamma)
	if !ok {
		t.Fatal("the background note's tab did not follow its rename")
	}
	if _, _, ok := a.tabForPath(beta); ok {
		t.Fatal("the background tab still shows the old note path")
	}
	if open := a.workspace.paneDocuments[betaPane]; open == nil || open.content == nil {
		t.Fatal("the moved note pane has no live editor")
	} else if got := open.content.Snapshot().Path; got != gamma {
		t.Fatalf("the background editor still shows %q, want %q", got, gamma)
	}
	if got := a.documentPath(); got != alpha {
		t.Fatalf("the focused note moved too: %q, want %q", got, alpha)
	}
}

func TestMovingAnImageTabIntoAFolderMovesItsPath(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	folder := filepath.Join(dir, "Album")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(path)
	tab, pane := imageTabPane(t, a, path)

	a.moveTreeEntries([]string{path}, folder)
	moved := filepath.Join(folder, "photo.png")

	movedTab, movedPane, ok := a.tabForPath(moved)
	if !ok || movedTab != tab.ID || movedPane != pane {
		t.Fatalf("tab after folder move = %q/%q ok=%v, want %q/%q", movedTab, movedPane, ok, tab.ID, pane)
	}
	if _, _, ok := a.tabForPath(path); ok {
		t.Fatal("the tab still shows the picture's old path")
	}
	if got := a.imagePanePath(pane); got != moved {
		t.Fatalf("image pane shows %q, want %q", got, moved)
	}
	assertImageTabStillShows(t, a)
}

// TestTrashingAnImageTabClosesIt: the tree's delete moves the file into the
// vault's own .trash, where no tab can show it. Closing is the existing trash
// behaviour for notes and the same rule for a picture.
func TestTrashingAnImageTabClosesIt(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(path)
	_, pane := imageTabPane(t, a, path)

	a.trashVaultItem("photo.png")

	if len(a.workspace.state.Tabs) != 0 {
		t.Fatalf("the trashed picture kept %d tabs: %+v", len(a.workspace.state.Tabs), a.workspace.state.Tabs)
	}
	if a.imagePanePath(pane) != "" {
		t.Fatal("the trashed picture's pane is still live")
	}
	if a.imageDocumentOpen() {
		t.Fatal("the trashed picture is still the shown document")
	}
}

// TestAnAgentTrashClosesTheImageTab covers the same delete arriving from the
// agent rather than the tree: the mutation names the file, and the tab for it
// must close instead of keeping a path that no longer exists.
func TestAnAgentTrashClosesTheImageTab(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(path)
	_, pane := imageTabPane(t, a, path)

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	a.handleAgentWorkspaceMutation(applicationagent.WorkspaceMutation{
		Kind: applicationagent.WorkspaceDocumentsTrashed, Trashed: []string{path},
	})

	if len(a.workspace.state.Tabs) != 0 {
		t.Fatalf("the deleted picture kept %d tabs: %+v", len(a.workspace.state.Tabs), a.workspace.state.Tabs)
	}
	if a.imagePanePath(pane) != "" {
		t.Fatal("the deleted picture's pane is still live")
	}
}

// TestMovingAnImageTabOutOfTheVaultClosesIt: a document outside the active
// vault is not one a tab may show, so the tab closes through the same close
// path a click on its × takes.
func TestMovingAnImageTabOutOfTheVaultClosesIt(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(path)
	_, pane := imageTabPane(t, a, path)

	outside := t.TempDir()
	if err := os.Rename(path, filepath.Join(outside, "photo.png")); err != nil {
		t.Fatal(err)
	}
	a.applyTreeMoves([]vaultfileapp.FileMove{{Source: path, Target: filepath.Join(outside, "photo.png")}})

	if len(a.workspace.state.Tabs) != 0 {
		t.Fatalf("the out-of-vault picture kept %d tabs: %+v", len(a.workspace.state.Tabs), a.workspace.state.Tabs)
	}
	if a.imagePanePath(pane) != "" {
		t.Fatal("the out-of-vault picture's pane is still live")
	}
}
