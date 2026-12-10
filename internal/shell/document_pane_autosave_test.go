package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/core/workspace"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
	workspaceui "github.com/wheregrassdreams/tarn/internal/shell/panes/workspace"
	"github.com/wheregrassdreams/tarn/platform"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
)

// paneCommands resolves one live pane's command port through the window host,
// the same seam the App uses, so a test can edit a pane that is not focused.
func paneCommands(t *testing.T, a *App, pane workspace.PaneID) noteeditor.Commands {
	t.Helper()
	handle := a.workspace.host.PaneHandle(pane)
	if handle.IsZero() {
		t.Fatalf("pane %q has no live surface", pane)
	}
	var commands noteeditor.Commands
	if err := noteeditor.WithCommands(a.windowing.windows, handle, func(value noteeditor.Commands) error {
		commands = value
		return nil
	}); err != nil {
		t.Fatalf("pane %q commands: %v", pane, err)
	}
	return commands
}

// openSplitPane adds a second pane to the active tab and opens path there.
// The plan keeps the first pane focused; the caller can move focus with
// activateTabPane, which is exactly what a click on the other split does.
func openSplitPane(t *testing.T, a *App, tt *ui.Tester, path string) workspace.PaneID {
	t.Helper()
	tabID := a.workspace.state.ActiveTab
	firstPane := a.focusedPane()
	if tabID == "" || firstPane == "" {
		t.Fatalf("active tab/pane unavailable: tab=%q pane=%q", tabID, firstPane)
	}
	secondPane := workspace.PaneID("pane-2")
	layout := workspace.Branch(workspace.Horizontal, 0.5,
		workspace.Leaf(workspace.Pane{ID: firstPane, Document: workspace.Document{Path: a.documentPath()}}),
		workspace.Leaf(workspace.Pane{ID: secondPane, Document: workspace.Document{Path: path}}),
	)
	if err := a.workspace.session.SetLayout(tabID, layout); err != nil {
		t.Fatal(err)
	}
	a.workspace.state = a.workspace.session.Snapshot()
	a.restoreActiveTab()
	tt.Frame()
	if a.workspace.host.PaneHandle(secondPane).IsZero() {
		t.Fatal("second pane surface was not created")
	}
	// Creating a pane focuses it; return focus to the first pane so the second
	// one really is a background pane for the rest of the test.
	a.activateTabPane(tabID, firstPane)
	return secondPane
}

// TestAutosavePersistsTabPaneInBackground is the data-loss hole: type in pane
// A, open pane B in another tab, and A must reach disk on its own debounce
// while B keeps focus and B is the only pane the user is looking at.
func TestAutosavePersistsTabPaneInBackground(t *testing.T) {
	a, tt, path := runtimeFixtureWithNotes(t, map[string]string{"second.md": "second original"})
	second := filepath.Join(filepath.Dir(path), "second.md")

	first := a.noteEditor()
	firstPane := first.Snapshot().PaneID
	if err := first.ReplaceUser("first edit"); err != nil {
		t.Fatal(err)
	}

	// Opening a second tab is a focus change, never a save trigger.
	a.openNoteInTab(second)
	tt.Frame()
	secondPane := a.noteEditor().Snapshot().PaneID
	if secondPane == firstPane {
		t.Fatalf("second tab did not take focus: pane=%q", secondPane)
	}
	if data, err := os.ReadFile(path); err != nil || strings.Contains(string(data), "first edit") {
		t.Fatalf("switching tabs wrote the background pane early: %q (%v)", data, err)
	}
	if err := a.noteEditor().ReplaceUser("second edit"); err != nil {
		t.Fatal(err)
	}

	expireAutosave(a)
	waitDocument(t, tt, func() bool {
		firstBytes, firstErr := os.ReadFile(path)
		secondBytes, secondErr := os.ReadFile(second)
		return firstErr == nil && secondErr == nil &&
			strings.Contains(string(firstBytes), "first edit") &&
			strings.Contains(string(secondBytes), "second edit")
	})
	if got := a.focusedPane(); got != secondPane {
		t.Fatalf("background save moved focus: got=%q want=%q", got, secondPane)
	}
	if !a.noteEditor().FocusCommands().Focused() {
		t.Fatal("background save stole the focused pane's editor focus")
	}
	if source := paneCommands(t, a, firstPane).Source(); !strings.Contains(source, "first edit") {
		t.Fatalf("background pane lost its buffer after its save: %q", source)
	}
}

// TestActivatingTabKeepsUnsavedBackgroundPane proves the tab strip cannot be
// the thing that decides a save: leaving an unsaved pane and coming back
// restores the same live buffer (not a reread from disk), and the save still
// happens on the pane's own debounce.
func TestActivatingTabKeepsUnsavedBackgroundPane(t *testing.T) {
	a, tt, path := runtimeFixtureWithNotes(t, map[string]string{"second.md": "second original"})
	second := filepath.Join(filepath.Dir(path), "second.md")
	firstTab := a.workspace.state.ActiveTab
	firstPane := a.focusedPane()
	if err := a.noteEditor().ReplaceUser("unsaved across tabs"); err != nil {
		t.Fatal(err)
	}

	a.openNoteInTab(second)
	tt.Frame()
	a.activateTab(firstTab)
	tt.Frame()
	if got := a.focusedPane(); got != firstPane {
		t.Fatalf("activating the first tab focused %q, want %q", got, firstPane)
	}
	commands := paneCommands(t, a, firstPane)
	if source := commands.Source(); !strings.Contains(source, "unsaved across tabs") {
		t.Fatalf("tab activation replaced the live buffer with disk content: %q", source)
	}
	// No frame ran a tick between the switch and this read, so a switch that
	// saved would have written the file already.
	if data, err := os.ReadFile(path); err != nil || strings.Contains(string(data), "unsaved across tabs") {
		t.Fatalf("tab activation wrote the file: %q (%v)", data, err)
	}

	expireAutosave(a)
	// The file lands before the pane's debounce clears its dirty flag, so the
	// write alone is not the end state; waiting for it would read Dirty while
	// the save was still settling its frame.
	waitDocument(t, tt, func() bool {
		if commands.Snapshot().Dirty {
			return false
		}
		data, err := os.ReadFile(path)
		return err == nil && strings.Contains(string(data), "unsaved across tabs")
	})
	if commands.Snapshot().Dirty {
		t.Fatal("pane stayed dirty after its own debounce wrote it")
	}
}

// TestTwoPanesPersistIndependently holds two different notes in one tab.
// Each pane keeps its own baseline, managed timestamp, recovery draft key and
// history link, so both files reach disk without a focus switch.
func TestTwoPanesPersistIndependently(t *testing.T) {
	a, tt, firstPath := runtimeFixture(t)
	secondPath := filepath.Join(filepath.Dir(firstPath), "second.md")
	if err := os.WriteFile(secondPath, []byte("second original"), 0o640); err != nil {
		t.Fatal(err)
	}
	firstPane := a.focusedPane()
	secondPane := openSplitPane(t, a, tt, secondPath)
	if got := a.focusedPane(); got != firstPane {
		t.Fatalf("first pane did not keep focus: got=%q want=%q", got, firstPane)
	}

	first, second := paneCommands(t, a, firstPane), paneCommands(t, a, secondPane)
	if err := first.ReplaceUser("first pane body"); err != nil {
		t.Fatal(err)
	}
	if err := second.ReplaceUser("second pane body"); err != nil {
		t.Fatal(err)
	}
	expireAutosave(a)
	waitDocument(t, tt, func() bool {
		return !first.Snapshot().Dirty && !second.Snapshot().Dirty
	})

	for _, pane := range []struct {
		name     string
		path     string
		body     string
		commands noteeditor.Commands
	}{
		{name: "first", path: firstPath, body: "first pane body", commands: first},
		{name: "second", path: secondPath, body: "second pane body", commands: second},
	} {
		data, err := os.ReadFile(pane.path)
		if err != nil {
			t.Fatalf("%s pane file: %v", pane.name, err)
		}
		if !strings.Contains(string(data), pane.body) {
			t.Fatalf("%s pane file is missing its body: %q", pane.name, data)
		}
		if !strings.Contains(string(data), "updated_at:") {
			t.Fatalf("%s pane file has no managed timestamp: %q", pane.name, data)
		}
		if pane.commands.PersistenceState().ConflictPath != "" {
			t.Fatalf("%s pane reported a conflict for its own write", pane.name)
		}
		history, err := pane.commands.ListHistory(pane.path)
		if err != nil || len(history) == 0 {
			t.Fatalf("%s pane history = %+v, %v", pane.name, history, err)
		}
		version, err := pane.commands.ReadHistory(pane.path, history[0].ID)
		if err != nil {
			t.Fatalf("%s pane history read: %v", pane.name, err)
		}
		if !strings.Contains(version.Source, "original") {
			t.Fatalf("%s pane history did not preserve its own previous source: %q", pane.name, version.Source)
		}
	}
	// Both panes crossed their debounce while the first one kept focus.
	if got := a.focusedPane(); got != firstPane {
		t.Fatalf("background pane took focus while saving: got=%q want=%q", got, firstPane)
	}

	// Ticking the background pane must not disturb the focused editor's
	// caret or buffer. The focused pane is clean here, so its own tick has no
	// work; only the background pane's second edit advances.
	focusedBefore := first.NavigationCommands().Caret()
	focusedSource := first.Source()
	if err := second.ReplaceUser("second pane tail"); err != nil {
		t.Fatal(err)
	}
	expireAutosave(a)
	waitDocument(t, tt, func() bool { return !second.Snapshot().Dirty })
	if got := first.NavigationCommands().Caret(); got != focusedBefore {
		t.Fatalf("background tick moved the focused caret: got=%d want=%d", got, focusedBefore)
	}
	if got := first.Source(); got != focusedSource {
		t.Fatalf("background tick changed the focused buffer: %q", got)
	}
	if got := a.focusedPane(); got != firstPane {
		t.Fatalf("background save took focus: got=%q want=%q", got, firstPane)
	}
}

// TestBackgroundPaneDeletionIsMarkedBeforeFocus removes a background pane's
// file. The pane must be marked (not silently recreated), keep a recovery
// draft, and surface the conflict dialog only once it is focused.
func TestBackgroundPaneDeletionIsMarkedBeforeFocus(t *testing.T) {
	a, tt, firstPath := runtimeFixture(t)
	secondPath := filepath.Join(filepath.Dir(firstPath), "second.md")
	if err := os.WriteFile(secondPath, []byte("second original"), 0o640); err != nil {
		t.Fatal(err)
	}
	firstPane := a.focusedPane()
	secondPane := openSplitPane(t, a, tt, secondPath)
	second := paneCommands(t, a, secondPane)

	if err := os.Remove(secondPath); err != nil {
		t.Fatal(err)
	}
	a.reconcileRefreshedDocuments(applicationvault.Result{Full: true})
	tt.Frame()
	if state := second.PersistenceState(); state.ConflictPath != secondPath {
		t.Fatalf("deleted background pane was not marked: conflict=%q want=%q", state.ConflictPath, secondPath)
	}
	if a.dialogs.documentDialogs.IsConflictOpen() {
		t.Fatal("a background deletion interrupted the focused pane with a dialog")
	}
	if got := a.focusedPane(); got != firstPane {
		t.Fatalf("background deletion stole focus: got=%q want=%q", got, firstPane)
	}

	a.activateTabPane(a.workspace.state.ActiveTab, secondPane)
	tt.Frame()
	if !a.dialogs.documentDialogs.IsConflictOpen() {
		t.Fatal("deletion conflict did not surface when the pane was focused")
	}
	if err := second.ReplaceUser("local after deletion"); err != nil {
		t.Fatal(err)
	}
	expireAutosave(a)
	waitDocument(t, tt, func() bool {
		state := second.PersistenceState()
		return !state.IsSaving() && state.AutosaveDue.IsZero()
	})
	if _, err := os.Stat(secondPath); !os.IsNotExist(err) {
		t.Fatal("autosave recreated an externally deleted background file")
	}
	draft, err := second.ReadDraft(secondPath)
	if err != nil || !strings.Contains(draft.Text, "local after deletion") {
		t.Fatalf("deleted background pane draft = %+v, %v", draft, err)
	}
}

// TestBackgroundPaneExternalChangeMarksConflictBeforeFocus changes a
// background pane's file under an overlapping local edit. The pane must be
// reconciled (marked, draft preserved) without stealing focus or opening a
// dialog, must not overwrite the external edit when its debounce fires, and
// must surface the usual conflict dialog once it is focused.
func TestBackgroundPaneExternalChangeMarksConflictBeforeFocus(t *testing.T) {
	a, tt, firstPath := runtimeFixture(t)
	secondPath := filepath.Join(filepath.Dir(firstPath), "second.md")
	base := "line one\nline two\nline three\n"
	if err := os.WriteFile(secondPath, []byte(base), 0o640); err != nil {
		t.Fatal(err)
	}
	firstPane := a.focusedPane()
	secondPane := openSplitPane(t, a, tt, secondPath)
	second := paneCommands(t, a, secondPane)
	if err := second.ReplaceUser("local line one\nline two\nline three\n"); err != nil {
		t.Fatal(err)
	}

	external := "external line one\nline two\nline three\n"
	if err := os.WriteFile(secondPath, []byte(external), 0o640); err != nil {
		t.Fatal(err)
	}
	a.reconcileRefreshedDocuments(applicationvault.Result{Full: true})
	tt.Frame()

	if state := second.PersistenceState(); state.ConflictPath != secondPath {
		t.Fatalf("background pane was not marked: conflict=%q want=%q", state.ConflictPath, secondPath)
	}
	if a.dialogs.documentDialogs.IsConflictOpen() {
		t.Fatal("a background conflict interrupted the focused pane with a dialog")
	}
	if got := a.focusedPane(); got != firstPane {
		t.Fatalf("background reconciliation stole focus: got=%q want=%q", got, firstPane)
	}
	if data, _ := os.ReadFile(firstPath); string(data) != "original" {
		t.Fatalf("reconciliation touched the focused pane's file: %q", data)
	}

	// Switching to it must not save over the external edit; the conflict
	// dialog appears then, exactly as for the focused pane.
	a.activateTabPane(a.workspace.state.ActiveTab, secondPane)
	tt.Frame()
	if !a.dialogs.documentDialogs.IsConflictOpen() {
		t.Fatal("conflict did not surface when the background pane was focused")
	}
	expireAutosave(a)
	waitDocument(t, tt, func() bool {
		state := second.PersistenceState()
		return !state.IsSaving() && state.AutosaveDue.IsZero()
	})
	if data, err := os.ReadFile(secondPath); err != nil || string(data) != external {
		t.Fatalf("autosave overwrote the external edit: %q (%v)", data, err)
	}
	draft, err := second.ReadDraft(secondPath)
	if err != nil || !strings.Contains(draft.Text, "local line one") {
		t.Fatalf("background pane recovery draft = %+v, %v", draft, err)
	}
}

// TestUntitledPaneDraftIsRecoveredPerPane keeps an untitled blank pane open
// next to the window's default untitled note. Each pane owns its own recovery
// key, so a restart recovers the background pane's draft on its own.
func TestUntitledPaneDraftIsRecoveredPerPane(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	store := platform.NewDocumentStore(filepath.Join(t.TempDir(), "recovery"))
	a := NewWithDependencies(Dependencies{Documents: store, Recovery: store, History: store})
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if _, err := a.workspace.host.OpenPane(workspaceui.PaneRequest{PaneID: "pane-untitled", Focused: true}); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	second := paneCommands(t, a, "pane-untitled")
	if err := second.ReplaceUser("second pane draft"); err != nil {
		t.Fatal(err)
	}
	expireAutosave(a)
	waitDocument(t, tt, func() bool {
		state := second.PersistenceState()
		return !state.IsSaving() && state.AutosaveDue.IsZero()
	})

	restarted := NewWithDependencies(Dependencies{Documents: store, Recovery: store, History: store})
	drafts, err := restarted.noteEditor().ListDrafts()
	if err != nil || len(drafts) != 1 || !strings.Contains(drafts[0].Text, "second pane draft") {
		t.Fatalf("recovered drafts = %+v, %v; want the untitled pane's draft", drafts, err)
	}
}
