//go:build e2e

// E2E harness: package e2e drives the shipped App through this adapter instead
// of reaching into private state. The file compiles only with the `e2e` build
// tag, so the production binary and the default test build never see it.
//
// The assembly mirrors the fixture the in-package integration tests use: a
// headless App with real documents, filesystem operations, vault index, and
// catalog, on a real temporary directory. Nothing here is a test-only code
// path beyond the dependencies a test already has to inject.

package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/document"
	editorui "github.com/wheregrassdreams/tarn/internal/editor"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
	findreplaceui "github.com/wheregrassdreams/tarn/internal/shell/features/search/findreplace"
	shellui "github.com/wheregrassdreams/tarn/internal/shell/workbench"
	"github.com/wheregrassdreams/tarn/platform"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	vaultcatalog "github.com/wheregrassdreams/tarn/vault/files"
	vaultindex "github.com/wheregrassdreams/tarn/vault/index"
)

// E2EApp is an App assembled for a black-box UI scenario. Tests drive it
// through the public view and hold it by value as a handle, so they never
// depend on App's unexported fields.
type E2EApp struct {
	*App
}

// NewE2EApp builds the headless App over root, ready to switch to that
// workspace. It wires the same capabilities production injects and waits for
// the real vault session to become ready. The session is closed on cleanup.
func NewE2EApp(t testing.TB, root string) *E2EApp {
	t.Helper()
	a := New()
	a.root = root
	fileOps := vaultcatalog.NewFileOperations(platform.NewVaultFileSystem(func(path string) error {
		return os.RemoveAll(path)
	}))
	store := platform.NewDocumentStore(filepath.Join(t.TempDir(), "recovery"))
	a.setDependencies(Dependencies{
		Documents: store, Recovery: store, History: store,
		FileOperations: fileOps, ImageLocalFiles: platform.NewLocalImageFiles(),
		NewVaultIndex: func(root string) (applicationvault.IndexPort, error) {
			source, err := platform.NewVaultIndexSource(root)
			if err != nil {
				return nil, err
			}
			return vaultindex.New(source), nil
		},
		NewVaultCatalog: func(root string) (applicationvault.CatalogPort, error) {
			source, err := platform.NewVaultIndexSource(root)
			if err != nil {
				return nil, err
			}
			return vaultcatalog.New(source), nil
		},
	})
	session, err := applicationvault.NewVaultSession(root, applicationvault.SessionDependencies{
		NewIndex: a.newVaultIndex, NewCatalog: a.newVaultCatalog,
		NewWatcher: func(string) (applicationvault.WatcherPort, error) { return nil, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !session.Snapshot().Ready && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !session.Snapshot().Ready {
		_ = session.Close()
		t.Fatal("vault test session did not initialize")
	}
	a.workspace.vault = session
	a.workspace.vaultSnapshot = session.Snapshot()
	t.Cleanup(func() { _ = session.Close() })
	return &E2EApp{App: a}
}

// NewE2EUntitledApp builds the bare app an untitled note lives in, with the
// document store its save workflow needs. It is the e2e peer of the
// in-package fixture that saves a new document through the dialog.
func NewE2EUntitledApp(t testing.TB) *E2EApp {
	t.Helper()
	store := platform.NewDocumentStore(filepath.Join(t.TempDir(), "recovery"))
	a := NewWithDependencies(Dependencies{Documents: store, Recovery: store, History: store})
	a.home.visible = false
	if a.editorVisible != nil {
		a.editorVisible.Set(true)
	}
	return &E2EApp{App: a}
}

// NewE2EBareApp builds the app on an empty untitled document without injected
// repositories, for scenarios that only drive the editor and its features.
func NewE2EBareApp() *E2EApp {
	a := New()
	if a.editorVisible != nil {
		a.editorVisible.Set(true)
	}
	return &E2EApp{App: a}
}

// SetWorkspace points the app at root and opens the vault's file tree.
func (a *E2EApp) SetWorkspace(root string) {
	a.setWorkspace(root)
	if a.workspace.session == nil {
		return
	}
	// The harness starts from a blank session. Give it the vault root too, or
	// Restore later rejects every document as outside the vault and drops the
	// surviving tabs.
	state := a.workspace.session.Snapshot()
	state.Version = 1
	state.VaultPath = root
	state.Tabs = nil
	state.ActiveTab = ""
	if _, err := a.workspace.session.Restore(state); err == nil {
		a.workspace.state = a.workspace.session.Snapshot()
	}
}

// HomeVisible reports whether the overview page is showing.
func (a *E2EApp) HomeVisible() bool { return a.home.visible }

// PageKind reports the page branch the last frame drew.
func (a *E2EApp) PageKind() string {
	if a.panelState.drawnPage.Kind == shellui.PageHome {
		return "home"
	}
	return "editor"
}

// ActiveCollection reports the collection the overview shows.
func (a *E2EApp) ActiveCollection() string { return string(a.library.activeCollection) }

// TabOrder reports the tabs' titles in strip order.
func (a *E2EApp) TabOrder() []string {
	out := make([]string, 0, len(a.workspace.state.Tabs))
	for _, tab := range a.workspace.state.Tabs {
		out = append(out, a.tabTitle(tab))
	}
	return out
}

// PanelOpen reports whether the left sidebar is open.
func (a *E2EApp) PanelOpen() bool { return a.panelState.panelOpen }

// TabCount reports how many tabs the workspace has.
func (a *E2EApp) TabCount() int { return len(a.workspace.state.Tabs) }

// DocumentPath is the path of the document the focused editor shows.
func (a *E2EApp) DocumentPath() string { return a.documentPath() }

// DocumentSource is the in-memory text the focused editor shows.
func (a *E2EApp) DocumentSource() string { return a.documentSource() }

// NoteEditor is the focused pane's editor command port.
func (a *E2EApp) NoteEditor() noteeditor.Commands { return a.noteEditor() }

// Save runs the document save workflow, which writes asynchronously on the UI
// queue; tests observe the result through WaitFileContains.
func (a *E2EApp) Save() { a.save() }

// StubSaveDialog makes the platform save panel return path for the rest of the
// test, and restores the real seam on cleanup.
func (a *E2EApp) StubSaveDialog(t testing.TB, path string) {
	t.Helper()
	old := saveDialog
	saveDialog = func(mygo.SaveDialogOptions) (string, error) { return path, nil }
	t.Cleanup(func() { saveDialog = old })
}

// LoadSource replaces the active document's content with source and leaves it
// clean, as opening a new unsaved note does.
func (a *E2EApp) LoadSource(t testing.TB, source string) {
	t.Helper()
	commands := a.noteEditor()
	if commands == nil {
		t.Fatal("note editor commands are unavailable")
	}
	if err := commands.Open(document.NewRecord("", source, document.RevisionOf(source)), 0); err != nil {
		t.Fatal(err)
	}
}

// ToggleOutline shows or folds the outline panel.
func (a *E2EApp) ToggleOutline() { a.togglePanel(shellui.SurfaceOutline) }

// NewFindReplaceHost binds a find/replace panel to the focused editor through
// the shipped editor port.
func (a *E2EApp) NewFindReplaceHost(t testing.TB) *findreplaceui.Controller {
	t.Helper()
	return findreplaceui.NewController(findreplaceui.Options{
		Handle: findreplaceui.NewHandle(),
		Ports: findreplaceui.Ports{Editor: findreplaceui.NewEditorAdapter(
			func() noteeditor.Commands { return a.noteEditor() },
			func(err error) { t.Errorf("find/replace: %v", err) },
		)},
	})
}

// CodeLanguageFor reports the syntax language a path opens with: empty means
// the rich Markdown surface, "text" a plain byte-preserving code surface.
func (a *E2EApp) CodeLanguageFor(path string) string { return editorui.CodeLanguageFor(path) }

// ClickTreeRow clicks the file tree row labelled label.
func (a *E2EApp) ClickTreeRow(t testing.TB, tt *ui.Tester, label string) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("tree item %q missing", label)
	}
	tt.ClickAt(ui.Point{X: r.X + 4, Y: r.Y + r.H/2})
}

// ClickSource clicks the editor at the start of the first occurrence of
// needle in the document text, as the user clicks the rendered text there.
func (a *E2EApp) ClickSource(t testing.TB, tt *ui.Tester, needle string) {
	t.Helper()
	source := a.documentSource()
	off := strings.Index(source, needle)
	if off < 0 {
		t.Fatalf("%q not in the document %q", needle, source)
	}
	tt.Frame()
	commands := a.noteEditor()
	if commands == nil {
		t.Fatal("no editor to click")
	}
	x, y, ok := commands.NavigationCommands().WindowPoint(off)
	if !ok {
		t.Fatalf("no position for %q", needle)
	}
	tt.ClickAt(ui.Point{X: x + 2, Y: y})
	tt.Frame()
}

// WaitFileContains polls path until it contains needle or the timeout expires,
// returning the last content read. Save writes on the UI queue, so tests poll
// the file like a user's editor would observe it.
func WaitFileContains(t testing.TB, path, needle string) string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	var got string
	for {
		b, err := os.ReadFile(path)
		if err == nil {
			got = string(b)
			if strings.Contains(got, needle) {
				return got
			}
		}
		if time.Now().After(deadline) {
			return got
		}
		time.Sleep(5 * time.Millisecond)
	}
}
