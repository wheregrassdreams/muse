//go:build e2e

// E2E harness: package e2e drives the shipped App through this adapter instead
// of reaching into private state. The file compiles only with the `e2e` build
// tag, so the production binary and the default test build never see it.
//
// The assembly mirrors the fixture the in-package integration tests use: a
// headless App with real documents, filesystem operations, vault index, and
// catalog, on a real temporary directory. Nothing here is a test-only code
// path beyond the dependencies a test already has to inject.

package nativeui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	noteeditor "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/surface"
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
	a.SetDependencies(Dependencies{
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
	session, err := applicationvault.NewSession(root, applicationvault.SessionDependencies{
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
	a.vault = session
	a.vaultSnapshot = session.Snapshot()
	t.Cleanup(func() { _ = session.Close() })
	return &E2EApp{App: a}
}

// SetWorkspace points the app at root and opens the vault's file tree.
func (a *E2EApp) SetWorkspace(root string) { a.setWorkspace(root) }

// DocumentPath is the path of the document the focused editor shows.
func (a *E2EApp) DocumentPath() string { return a.documentPath() }

// DocumentSource is the in-memory text the focused editor shows.
func (a *E2EApp) DocumentSource() string { return a.documentSource() }

// NoteEditor is the focused pane's editor command port.
func (a *E2EApp) NoteEditor() noteeditor.Commands { return a.noteEditor() }

// Save runs the document save workflow, which writes asynchronously on the UI
// queue; tests observe the result through WaitFileContains.
func (a *E2EApp) Save() { a.save() }

// ClickTreeRow clicks the file tree row labelled label.
func (a *E2EApp) ClickTreeRow(t testing.TB, tt *ui.Tester, label string) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("tree item %q missing", label)
	}
	tt.ClickAt(r.X+4, r.Y+r.H/2)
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
	tt.ClickAt(x+2, y)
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
