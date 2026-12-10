package shell

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/wheregrassdreams/tarn/internal/core/workspace"
)

// workspacePersistTestRepository is a durable workspace store whose writes can
// fail. Load stays empty so startup has nothing to restore.
type workspacePersistTestRepository struct {
	state workspace.State
	err   error
}

func (r *workspacePersistTestRepository) Load() (workspace.State, error) { return r.state, nil }
func (r *workspacePersistTestRepository) Save(workspace.State) error     { return r.err }

// TestWorkspacePersistIgnoresUnavailable: headless or unconfigured runs have
// no repository, and that expected absence must not reach the status line.
func TestWorkspacePersistIgnoresUnavailable(t *testing.T) {
	a := New()
	a.statusLine.text = "unchanged"
	a.persistWorkspace(a.workspace.state)
	if a.statusLine.text != "unchanged" {
		t.Fatalf("ErrUnavailable was shown: %q", a.statusLine.text)
	}
}

// TestWorkspacePersistReportsRealErrorOnce: a failing store is reported, but
// the next identical failure does not replace the notice already on screen.
func TestWorkspacePersistReportsRealErrorOnce(t *testing.T) {
	a := New()
	boom := errors.New("workspace disk is full")
	a.workspaceRestorer = workspace.NewRestorer(&workspacePersistTestRepository{err: boom}, nil)
	a.statusLine.text = ""

	a.persistWorkspace(a.workspace.state)
	if a.statusLine.text != boom.Error() {
		t.Fatalf("status = %q, want %q", a.statusLine.text, boom.Error())
	}

	a.statusLine.at = time.Time{}
	a.persistWorkspace(a.workspace.state)
	if !a.statusLine.at.IsZero() {
		t.Fatal("the same workspace error was notified twice in a row")
	}
}

// TestTabOperationReportsWorkspacePersistFailure: closing a tab is a user
// transition, so a failed write reaches the status line through that path.
func TestTabOperationReportsWorkspacePersistFailure(t *testing.T) {
	dir := t.TempDir()
	boom := errors.New("workspace disk is full")
	repository := &workspacePersistTestRepository{
		state: workspace.State{Version: 1, VaultPath: dir},
		err:   boom,
	}
	a := NewWithDependencies(Dependencies{Workspace: repository})

	tabID, paneID := a.nextTabID(), a.nextPaneID()
	path := filepath.Join(dir, "note.md")
	tab := workspace.Tab{
		ID: tabID, ActivePaneID: paneID,
		Layout: workspace.Leaf(workspace.Pane{ID: paneID, Document: workspace.Document{Path: path}}),
	}
	if err := a.workspace.session.CreateTab(tab, false); err != nil {
		t.Fatalf("create background tab: %v", err)
	}
	a.workspace.state = a.workspace.session.Snapshot()
	a.statusLine.text = ""

	a.closeTab(tabID)
	if a.statusLine.text != boom.Error() {
		t.Fatalf("status after closing a tab = %q, want %q", a.statusLine.text, boom.Error())
	}
}

// TestWorkspacePersistAtExitIsBestEffort: the close path in run.go ignores the
// write error because there is no window left to report it; it must not panic.
func TestWorkspacePersistAtExitIsBestEffort(t *testing.T) {
	a := New()
	a.workspaceRestorer = workspace.NewRestorer(&workspacePersistTestRepository{err: errors.New("disk full")}, nil)
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("exit-time workspace persist panicked: %v", recovered)
		}
	}()
	_ = a.workspaceRestorer.Persist(a.workspace.session.Snapshot())
}
