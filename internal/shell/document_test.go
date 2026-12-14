package shell

import (
	"bytes"
	"context"
	"encoding/base64"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/shell/features/dialogs"
	"github.com/wheregrassdreams/tarn/internal/shell/features/search"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/noteeditor"
	workspaceui "github.com/wheregrassdreams/tarn/internal/shell/panes/workspace"
	"github.com/wheregrassdreams/tarn/internal/shell/workbench"
	"github.com/wheregrassdreams/tarn/platform"
	domainsearch "github.com/wheregrassdreams/tarn/search"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	vaultfiles "github.com/wheregrassdreams/tarn/vault/files"
	vaulticons "github.com/wheregrassdreams/tarn/vault/iconpreferences"
	vaultindex "github.com/wheregrassdreams/tarn/vault/index"
	vaultwatch "github.com/wheregrassdreams/tarn/vault/watch"
	"github.com/wheregrassdreams/tarn/workspace"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	tabID := a.tabsSnapshot().ActiveTab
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
	a.refreshTabs()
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
	firstTab := a.tabsSnapshot().ActiveTab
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

	a.activateTabPane(a.tabsSnapshot().ActiveTab, secondPane)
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
	a.activateTabPane(a.tabsSnapshot().ActiveTab, secondPane)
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

func waitDocument(t *testing.T, tt *ui.Tester, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if check() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("document service did not reach expected state")
}

// openTestDocument routes through the pane opener used by workspace
// navigation, so the document feature receives the injected repositories.
func openTestDocument(t *testing.T, a *App, path string) {
	t.Helper()
	a.requestOpen(path)
	if got := a.documentPath(); got != path {
		t.Fatalf("opened document path = %q, want %q", got, path)
	}
}

func openTestSource(t *testing.T, a *App, source string) {
	openTestNote(t, a, document.NewRecord("", source, document.RevisionOf(source)))
}

func openTestNote(t *testing.T, a *App, note document.Record) {
	t.Helper()
	commands := a.noteEditor()
	if commands == nil {
		t.Fatal("note editor commands are unavailable")
	}
	if err := commands.Open(note, 0); err != nil {
		t.Fatal(err)
	}
}

func TestManagedUpdatedAtIsDebouncedAndKeepsCoreKeys(t *testing.T) {
	a, tt, _ := runtimeFixture(t)
	if err := a.noteEditor().ReplaceUser("a changed note"); err != nil {
		t.Fatal(err)
	}
	if a.noteEditor().PersistenceState().MetadataDue.IsZero() {
		t.Fatal("content edit did not schedule updated_at")
	}
	time.Sleep(document.MetadataUpdateDelay + 10*time.Millisecond)
	tt.Frame()
	properties := document.InspectProperties(a.documentSource()).Properties
	for _, key := range []string{"type", "tags", "aliases", "created_at", "updated_at"} {
		if _, ok := properties.Get(key); !ok {
			t.Fatalf("managed metadata update omitted %q: %q", key, a.documentSource())
		}
	}
	if updatedAt, ok := properties.Get("updated_at"); !ok || updatedAt.Text == "" {
		t.Fatalf("updated_at was not set after debounce: %q", a.documentSource())
	}
	if due := a.noteEditor().PersistenceState().MetadataDue; !due.IsZero() {
		t.Fatalf("managed timestamp scheduled another metadata update: %v", due)
	}
	if !a.noteEditor().Undo() || a.noteEditor().Source() != "original" {
		t.Fatalf("Undo should restore the content and fold away managed metadata, got %q", a.noteEditor().Source())
	}
}

func TestTypingManagedTimestampKeepsCaretAndDoesNotRescheduleForever(t *testing.T) {
	a, tt, path := runtimeFixture(t)
	if !a.noteEditor().FocusCommands().Focused() {
		a.noteEditor().FocusCommands().Focus()
		tt.Frame()
	}
	before := a.noteEditor().NavigationCommands().Caret()
	tt.Type("x")
	tt.Frame()
	if got := a.noteEditor().NavigationCommands().Caret(); got <= before {
		t.Fatalf("typed character did not advance caret: before=%d after=%d", before, got)
	}
	preMetadataSource := a.documentSource()
	preMetadataCaret := a.noteEditor().NavigationCommands().Caret()
	waitDocument(t, tt, func() bool {
		return a.noteEditor().PersistenceState().MetadataDue.IsZero() && strings.Contains(a.documentSource(), "updated_at:")
	})
	postMetadataSource := a.documentSource()
	metadataPrefix := strings.Index(postMetadataSource, preMetadataSource)
	if metadataPrefix < 0 {
		t.Fatalf("managed metadata did not preserve the body: before=%q after=%q", preMetadataSource, postMetadataSource)
	}
	if got, want := a.noteEditor().NavigationCommands().Caret(), preMetadataCaret+metadataPrefix; got != want {
		t.Fatalf("managed metadata changed the caret's body position: got=%d want=%d (prefix=%d)", got, want, metadataPrefix)
	}
	if !a.noteEditor().FocusCommands().Focused() {
		t.Fatal("managed metadata update stole editor focus")
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	stable := string(saved)
	time.Sleep(2 * document.MetadataUpdateDelay)
	tt.Frame()
	saved, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(saved) != stable {
		t.Fatalf("managed timestamp kept autosaving: first=%q second=%q", stable, saved)
	}
	if due := a.noteEditor().PersistenceState().MetadataDue; !due.IsZero() {
		t.Fatalf("managed timestamp scheduled a repeat update: %v", due)
	}
}

func TestTryMergeExternalChangesSavesNonOverlappingEdits(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	path := filepath.Join(t.TempDir(), "merge.md")
	base := "line one\nline two\nline three\n"
	if err := os.WriteFile(path, []byte(base), 0o640); err != nil {
		t.Fatal(err)
	}
	a := New()
	a.setDependencies(Dependencies{NavIcons: &memoryNavIconRepository{values: make(map[string]map[string]string)}})
	withDocumentPorts(t, a)
	openTestDocument(t, a, path)
	if err := a.noteEditor().ReplaceUser("local line one\nline two\nline three\n"); err != nil {
		t.Fatal(err)
	}
	external := "line one\nline two\nexternal line three\n"
	if err := os.WriteFile(path, []byte(external), 0o640); err != nil {
		t.Fatal(err)
	}
	a.dialogs.documentDialogs.Apply(dialogs.DocumentDialogAction{Kind: dialogs.OpenConflict})
	outcome, err := a.documentWorkflows().TryMergeExternalChanges()
	if err != nil || outcome != document.MergeSaved {
		t.Fatal("non-overlapping edits were not merged")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "local line one") || !strings.Contains(string(data), "external line three") || a.noteEditor().Snapshot().Dirty {
		t.Fatalf("merged file is incomplete or still dirty: dirty=%v source=%q", a.noteEditor().Snapshot().Dirty, data)
	}
	if state := a.noteEditor().PersistenceState(); state.Revision != document.RevisionOf(string(data)) || state.BaseSource != string(data) {
		t.Fatalf("successful merge did not adopt the saved revision as its new baseline: %#v", state)
	}
}

func TestTryMergeExternalChangesPreservesDirtyBufferWhenDiskChangesAgain(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	path := filepath.Join(t.TempDir(), "merge-race.md")
	base := "line one\nline two\nline three\n"
	if err := os.WriteFile(path, []byte(base), 0o640); err != nil {
		t.Fatal(err)
	}
	store := platform.NewDocumentStore(filepath.Join(t.TempDir(), "recovery"))
	repository := &changeBeforeSaveRepository{
		Repository: store,
		path:       path,
		source:     "line one\nline two\nconcurrent line three\n",
	}
	a := New()
	a.setDependencies(Dependencies{
		Documents: repository, Recovery: store, History: store,
		NavIcons: &memoryNavIconRepository{values: make(map[string]map[string]string)},
	})
	openTestDocument(t, a, path)
	if err := a.noteEditor().ReplaceUser("local line one\nline two\nline three\n"); err != nil {
		t.Fatal(err)
	}
	external := "line one\nline two\nexternal line three\n"
	if err := os.WriteFile(path, []byte(external), 0o640); err != nil {
		t.Fatal(err)
	}
	a.dialogs.documentDialogs.Apply(dialogs.DocumentDialogAction{Kind: dialogs.OpenConflict})
	if outcome, err := a.documentWorkflows().TryMergeExternalChanges(); err == nil || outcome == document.MergeSaved {
		t.Fatal("merge unexpectedly overwrote a concurrent disk change")
	}
	disk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	buffer := a.documentSource()
	if string(disk) != repository.source || !strings.Contains(buffer, "local line one") || !strings.Contains(buffer, "external line three") || !a.noteEditor().Snapshot().Dirty || !a.dialogs.documentDialogs.IsConflictOpen() {
		t.Fatalf("concurrent conflict lost data: disk=%q buffer=%q dirty=%v conflict=%v", disk, buffer, a.noteEditor().Snapshot().Dirty, a.dialogs.documentDialogs.IsConflictOpen())
	}
	if state := a.noteEditor().PersistenceState(); state.Revision != document.RevisionOf(external) || state.BaseSource != external {
		t.Fatalf("merge race did not retain the last observed disk baseline: %#v", state)
	}
}

type changeBeforeSaveRepository struct {
	document.Repository
	path   string
	source string
}

func (r *changeBeforeSaveRepository) Save(path, source string, expected document.Revision) (document.Revision, error) {
	if path == r.path {
		if err := os.WriteFile(path, []byte(r.source), 0o640); err != nil {
			return "", err
		}
	}
	return r.Repository.Save(path, source, expected)
}

type memoryNavIconRepository struct{ values map[string]map[string]string }

var _ vaulticons.NavigationIconRepository = (*memoryNavIconRepository)(nil)

func (r *memoryNavIconRepository) LoadVault(root string) (map[string]string, error) {
	items := make(map[string]string)
	for key, value := range r.values[root] {
		items[key] = value
	}
	return items, nil
}

func (r *memoryNavIconRepository) SaveVault(root string, icons map[string]string) error {
	items := make(map[string]string)
	for key, value := range icons {
		items[key] = value
	}
	r.values[root] = items
	return nil
}
func runtimeFixture(t *testing.T) (*App, *ui.Tester, string) {
	return runtimeFixtureWithNotes(t, nil)
}

func runtimeFixtureWithNotes(t *testing.T, notes map[string]string) (*App, *ui.Tester, string) {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "note.md")
	if err := os.WriteFile(path, []byte("original"), 0640); err != nil {
		t.Fatal(err)
	}
	for rel, source := range notes {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(source), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return runtimeFixtureAt(t, root, path)
}

func runtimeFixtureAt(t *testing.T, root, path string) (*App, *ui.Tester, string) {
	t.Helper()
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	t.Setenv("TARN_CACHE_DIR", t.TempDir())
	a := New()
	configureVaultPorts(t, a)
	withDocumentPorts(t, a)
	a.setWorkspace(root)
	a.requestOpen(path)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	t.Cleanup(func() {
		v := a.workspace.vault
		if v != nil {
			if err := v.Close(); err != nil {
				t.Errorf("close vault session: %v", err)
			}
		}
	})
	waitDocument(t, tt, func() bool {
		return a.workspace.vault != nil && a.workspace.vaultSnapshot.Ready && (a.workspace.vaultSnapshot.SearchAvailable || a.workspace.vaultSnapshot.Search.Error != "")
	})
	return a, tt, path
}

type nativeUITestSearchReconciler struct {
	store applicationvault.SearchIndexStore
}

func (r nativeUITestSearchReconciler) OpenAndReconcile(ctx context.Context, root string, corpus domainsearch.Corpus) (*domainsearch.Index, error) {
	index, err := r.store.Open(root)
	if err != nil {
		return nil, err
	}
	if err := index.ReconcileCorpus(ctx, corpus); err != nil {
		_ = index.Close()
		return nil, err
	}
	return index, nil
}

func (r nativeUITestSearchReconciler) Reconcile(ctx context.Context, root string, current *domainsearch.Index, corpus domainsearch.Corpus) (*domainsearch.Index, error) {
	if current == nil {
		return r.OpenAndReconcile(ctx, root, corpus)
	}
	return current, current.ReconcileCorpus(ctx, corpus)
}

func configureVaultPorts(t *testing.T, a *App) {
	t.Helper()
	store, err := platform.NewVaultSearchStore(filepath.Join(t.TempDir(), "search"))
	if err != nil {
		t.Fatal(err)
	}
	imageCache, err := platform.NewImageCacheStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.setDependencies(Dependencies{
		DocumentMetadata:      platform.NewFileMetadataReader(),
		ImageCacheStore:       imageCache,
		ImageLocalFiles:       platform.NewLocalImageFiles(),
		NavIcons:              &memoryNavIconRepository{values: make(map[string]map[string]string)},
		VaultSearchReconciler: nativeUITestSearchReconciler{store: store},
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
			return vaultfiles.New(source), nil
		},
		NewWatcher: func(root string) (applicationvault.WatcherPort, error) {
			backend, err := platform.NewWatcherBackend()
			if err != nil {
				return nil, err
			}
			return vaultwatch.New(root, backend, platform.NewDirectoryAccess())
		},
	})
}

func runtimeFixtureCopy(t *testing.T, sourceRoot string) (*App, *ui.Tester, string) {
	t.Helper()
	root := t.TempDir()
	err := filepath.WalkDir(sourceRoot, func(source string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(sourceRoot, source)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		dest := filepath.Join(root, rel)
		if entry.IsDir() {
			return os.MkdirAll(dest, 0755)
		}
		data, err := os.ReadFile(source)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}
		return os.WriteFile(dest, data, 0644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return runtimeFixtureAt(t, root, filepath.Join(root, "Home.md"))
}
func TestAutosaveAndRecoveryHistory(t *testing.T) {
	a, tt, path := runtimeFixture(t)
	if err := a.noteEditor().ReplaceUser("edited 中文"); err != nil {
		t.Fatal(err)
	}
	expireAutosave(a)
	waitDocument(t, tt, func() bool { return !a.noteEditor().Snapshot().Dirty })
	data, _ := os.ReadFile(path)
	if !strings.HasSuffix(string(data), "\n\nedited 中文") {
		t.Fatalf("saved %q", data)
	}
	if !strings.Contains(string(data), "updated_at:") {
		t.Fatalf("autosave omitted managed timestamp: %q", data)
	}
	history, err := a.noteEditor().ListHistory(path)
	if err != nil || len(history) == 0 {
		t.Fatalf("history %v %v", history, err)
	}
	d, err := a.noteEditor().ReadHistory(path, history[0].ID)
	if err != nil || d.Source != "original" {
		t.Fatalf("history content %v %v", d, err)
	}
}
func TestAutosaveDoesNotOverwriteExternalChange(t *testing.T) {
	a, tt, path := runtimeFixture(t)
	if err := a.noteEditor().ReplaceUser("my unsaved edits"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("external content"), 0640); err != nil {
		t.Fatal(err)
	}
	expireAutosave(a)
	waitDocument(t, tt, func() bool { return a.noteEditor().PersistenceState().ConflictPath != "" })
	runtimeShot(t, tt, "document-conflict")
	data, _ := os.ReadFile(path)
	if string(data) != "external content" {
		t.Fatalf("overwritten %q", data)
	}
	if !hasDocumentBody(a.documentSource(), "my unsaved edits") || !a.noteEditor().Snapshot().Dirty {
		t.Fatalf("lost current edits: source=%q dirty=%v", a.documentSource(), a.noteEditor().Snapshot().Dirty)
	}
	draft, err := a.noteEditor().ReadDraft(path)
	if err != nil || !hasDocumentBody(draft.Text, "my unsaved edits") {
		t.Fatalf("recovery %v %v", draft, err)
	}
	a.dialogs.documentDialogs.Apply(dialogs.DocumentDialogAction{Kind: dialogs.CloseConflict})
	a.save()
	data, _ = os.ReadFile(path)
	if string(data) != "external content" {
		t.Fatal("manual save bypassed revision check")
	}
}
func TestCleanExternalEditReloadsAndIndexFindsIt(t *testing.T) {
	a, tt, path := runtimeFixture(t)
	if err := os.WriteFile(path, []byte("external UNIQUE123"), 0640); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool { return a.documentSource() == "external UNIQUE123" })
	if a.noteEditor().Snapshot().Dirty {
		t.Fatal("external reload marked dirty")
	}
	if _, err := a.workspace.vault.Query(applicationvault.QueryRequest{Text: "UNIQUE123", Literal: false, ActivePath: a.documentPath(), ActiveSource: a.diskSource()}); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool {
		return !a.workspace.vaultSnapshot.Search.Busy && len(a.workspace.vaultSnapshot.Search.Hits) == 1
	})
	if len(a.workspace.vaultSnapshot.Search.Hits) != 1 {
		t.Fatal("index did not refresh")
	}
	if a.noteEditor().PersistenceState().Revision != document.RevisionOf(a.diskSource()) {
		t.Fatal("baseline stale")
	}
}

func TestExternalReconciliationReadsRepositoryAcrossIndexGap(t *testing.T) {
	a, _, path := runtimeFixture(t)
	externalSource := "external revision during catalog refresh"
	if err := os.WriteFile(path, []byte(externalSource), 0o640); err != nil {
		t.Fatal(err)
	}

	// Simulate the vault catalog temporarily being unavailable during a
	// rescan. The active file still exists, so reconciliation must consult the
	// document repository instead of treating a missing catalog row as deletion.
	session := a.workspace.vault
	a.workspace.vault = nil
	if _, err := a.documentWorkflows().ReconcileCurrent(path, filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
	a.workspace.vault = session

	if got := a.documentSource(); got != externalSource {
		t.Fatalf("active buffer after repository reconciliation = %q, want %q", got, externalSource)
	}
	if a.noteEditor().PersistenceState().ConflictPath != "" || a.dialogs.documentDialogs.IsConflictOpen() {
		t.Fatalf("existing file was reported as missing: state=%+v", a.noteEditor().PersistenceState())
	}
}

func TestUntitledDraftSurvivesRecreatingApp(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	store := platform.NewDocumentStore(filepath.Join(t.TempDir(), "recovery"))
	a := NewWithDependencies(Dependencies{Documents: store, Recovery: store, History: store})
	if err := a.noteEditor().ReplaceUser("unsaved untitled"); err != nil {
		t.Fatal(err)
	}
	expireAutosave(a)
	tt := ui.NewTester(a.View, 1200, 800)
	waitDocument(t, tt, func() bool {
		state := a.noteEditor().PersistenceState()
		return !state.IsSaving() && state.AutosaveDue.IsZero()
	})
	b := NewWithDependencies(Dependencies{Documents: store, Recovery: store, History: store})
	drafts, err := b.noteEditor().ListDrafts()
	if err != nil || len(drafts) != 1 || !hasDocumentBody(drafts[0].Text, "unsaved untitled") {
		t.Fatalf("draft not recovered: drafts=%+v err=%v state=%+v source=%q", drafts, err, a.noteEditor().PersistenceState(), a.noteEditor().Source())
	}
}

func withDocumentPorts(t *testing.T, a *App) {
	t.Helper()
	store := platform.NewDocumentStore(filepath.Join(t.TempDir(), "recovery"))
	a.setDependencies(Dependencies{Documents: store, Recovery: store, History: store})
}

func expireAutosave(a *App) {
	time.Sleep(document.AutosaveDelay + 10*time.Millisecond)
}

func refreshVaultSearchForTest(t *testing.T, a *App, tt *ui.Tester) {
	t.Helper()
	if a.workspace.vault == nil {
		t.Fatal("vault search is unavailable")
	}
	query, literal := a.features.workspaceSearch.Query(), a.features.workspaceSearch.Mode() == search.Literal
	if _, err := a.workspace.vault.Query(applicationvault.QueryRequest{Text: query, Literal: literal, ActivePath: a.documentPath(), ActiveSource: a.documentSource()}); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool {
		return !a.workspace.vaultSnapshot.Search.Busy && a.workspace.vaultSnapshot.Search.Query == query && a.workspace.vaultSnapshot.Search.Literal == literal
	})
}

func TestIndexedWorkspaceSearchAndAliasNavigation(t *testing.T) {
	a, tt, path := runtimeFixture(t)
	if err := a.noteEditor().ReplaceUser("unsaved-buffer-only"); err != nil {
		t.Fatal(err)
	}
	if doc, ok := a.workspace.vault.Document("note.md"); !ok || doc.Source != "original" {
		t.Fatalf("editor buffer leaked into persistent metadata snapshot: %#v", doc)
	}
	openTestNote(t, a, document.NewRecord(path, "original", document.RevisionOf("original")))
	target := filepath.Join(filepath.Dir(path), "target.md")
	if err := os.WriteFile(target, []byte("---\naliases: [Second]\n---\n# Section\n\nneedle-unique-abc\n"), 0644); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool { _, ok := a.workspace.vault.ResolveLink("note.md", "Second#Section"); return ok })
	a.togglePanel(workbench.SurfaceSearch)
	a.openWorkspaceSearch()
	a.features.workspaceSearch.Apply(search.WorkspaceAction{Kind: search.WorkspaceQueryChanged, Query: "needle-unique-abc"})
	refreshVaultSearchForTest(t, a, tt)
	waitDocument(t, tt, func() bool { return len(a.workspace.vaultSnapshot.Search.Hits) == 1 })
	if err := tt.Click("字面量"); err != nil {
		t.Fatalf("switch to literal mode: %v", err)
	}
	refreshVaultSearchForTest(t, a, tt)
	waitDocument(t, tt, func() bool {
		return a.workspace.vaultSnapshot.Search.Literal && len(a.workspace.vaultSnapshot.Search.Hits) == 1
	})
	if err := tt.Click("全文"); err != nil {
		t.Fatalf("switch to full-text mode: %v", err)
	}
	refreshVaultSearchForTest(t, a, tt)
	waitDocument(t, tt, func() bool {
		return !a.workspace.vaultSnapshot.Search.Literal && len(a.workspace.vaultSnapshot.Search.Hits) == 1
	})
	runtimeShot(t, tt, "vault-search-modal")
	hit := a.workspace.vaultSnapshot.Search.Hits[0]
	commands := a.noteEditor()
	input := search.InputSnapshot{
		Query: a.features.workspaceSearch.Query(), Literal: a.features.workspaceSearch.Mode() == search.Literal,
		ActivePath: a.documentPath(), ActiveRevision: string(commands.PersistenceState().Revision),
		ActiveSource: commands.Source(),
	}
	searchHost := a.features.workspaceSearch
	outcome := searchHost.Navigate(search.NewVaultSearchPort(a.workspace.vault), a.documents.repository, input, hit,
		a.documentPath(), commands.PersistenceState().Revision, time.Now())
	if outcome.Kind != search.OutcomeNavigate {
		t.Fatalf("search navigation outcome = %+v", outcome)
	}
	a.requestOpen(outcome.Path)
	waitDocument(t, tt, func() bool { return a.documentPath() == target })
	if a.documentPath() != target {
		t.Fatalf("search opened %q", a.documentPath())
	}
	a.requestOpen(path)
	if !a.indexedLink("Second#Section") || a.documentPath() != target {
		t.Fatal("alias/heading link did not navigate")
	}
}

func TestWorkspaceSearchCoversNestedNotesAndTracksUpdatesAndDeletion(t *testing.T) {
	a, tt, rootNote := runtimeFixtureCopy(t, filepath.Join("..", "..", "testdata", "vault-fixture"))
	root := filepath.Dir(rootNote)
	nested := filepath.Join(root, "Projects", "Atlas", "Overview.md")
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Projects/Atlas/Overview.md")
		return ok
	})
	a.openWorkspaceSearch()
	a.features.workspaceSearch.Apply(search.WorkspaceAction{Kind: search.WorkspaceQueryChanged, Query: "vaultfixturedeepsearchunique"})
	refreshVaultSearchForTest(t, a, tt)
	waitDocument(t, tt, func() bool {
		return !a.workspace.vaultSnapshot.Search.Busy && len(a.workspace.vaultSnapshot.Search.Hits) == 1
	})
	if got := a.workspace.vaultSnapshot.Search.Hits[0].Path; got != "Projects/Atlas/Overview.md" {
		t.Fatalf("deep note search result path = %q", got)
	}

	original, err := os.ReadFile(nested)
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(original), "vaultfixturedeepsearchunique", "vaultfixturedeepsearchupdated", 1)
	if err := os.WriteFile(nested, []byte(updated), 0644); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool {
		doc, ok := a.workspace.vault.Document("Projects/Atlas/Overview.md")
		return ok && strings.Contains(doc.Source, "vaultfixturedeepsearchupdated")
	})
	a.features.workspaceSearch.Apply(search.WorkspaceAction{Kind: search.WorkspaceQueryChanged, Query: "vaultfixturedeepsearchupdated"})
	refreshVaultSearchForTest(t, a, tt)
	waitDocument(t, tt, func() bool {
		return !a.workspace.vaultSnapshot.Search.Busy && len(a.workspace.vaultSnapshot.Search.Hits) == 1
	})
	a.features.workspaceSearch.Apply(search.WorkspaceAction{Kind: search.WorkspaceQueryChanged, Query: "vaultfixturedeepsearchunique"})
	refreshVaultSearchForTest(t, a, tt)
	waitDocument(t, tt, func() bool {
		return !a.workspace.vaultSnapshot.Search.Busy && len(a.workspace.vaultSnapshot.Search.Hits) == 0
	})

	if err := os.Remove(nested); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Projects/Atlas/Overview.md")
		return !ok
	})
	a.features.workspaceSearch.Apply(search.WorkspaceAction{Kind: search.WorkspaceQueryChanged, Query: "vaultfixturedeepsearchupdated"})
	refreshVaultSearchForTest(t, a, tt)
	waitDocument(t, tt, func() bool {
		return !a.workspace.vaultSnapshot.Search.Busy && len(a.workspace.vaultSnapshot.Search.Hits) == 0
	})
}

func TestHistoryRestoreDoesNotOverwriteOriginal(t *testing.T) {
	a, tt, path := runtimeFixture(t)
	if err := a.noteEditor().ReplaceUser("updated"); err != nil {
		t.Fatal(err)
	}
	a.save()
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	historyEntries, err := a.noteEditor().ListHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	a.dialogs.documentDialogs.OpenHistory(path, historyEntries)
	tt.Frame()
	runtimeShot(t, tt, "document-history")
	history := a.dialogs.documentDialogs.HistoryEntries()
	if len(history) == 0 {
		t.Fatal("history list is empty")
	}
	h := history[0]
	label := i18n.DocumentHistoryVersionLabel(h.CreatedAt.Local(), string(h.Revision)[:8])
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.documentPath() != "" || a.documentSource() != "original" || !a.noteEditor().Snapshot().Dirty {
		t.Fatalf("restore path=%q source=%q dirty=%v", a.documentPath(), a.documentSource(), a.noteEditor().Snapshot().Dirty)
	}
	data, _ := os.ReadFile(path)
	if string(data) != string(original) {
		t.Fatal("history restore overwrote original file")
	}
}
func TestPausedAutosaveKeepsBaseline(t *testing.T) {
	a, tt, path := runtimeFixture(t)
	revision := a.noteEditor().PersistenceState().Revision
	a.noteEditor().SetConflict(path)
	if err := a.noteEditor().ReplaceUser("local edits"); err != nil {
		t.Fatal(err)
	}
	expireAutosave(a)
	waitDocument(t, tt, func() bool {
		state := a.noteEditor().PersistenceState()
		return !state.IsSaving() && state.AutosaveDue.IsZero()
	})
	if a.noteEditor().PersistenceState().Revision != revision || !a.noteEditor().Snapshot().Dirty {
		t.Fatal("paused save changed baseline/dirty state")
	}
	data, _ := os.ReadFile(path)
	if string(data) != "original" {
		t.Fatal("paused save wrote disk")
	}
}

func runtimeShot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("TARN_UI_SHOTS")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestBacklinkUIAndExternalDeletion(t *testing.T) {
	a, tt, path := runtimeFixture(t)
	target := filepath.Join(filepath.Dir(path), "target.md")
	if err := os.WriteFile(target, []byte("# Target\n\nbody"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[[Target]]"), 0640); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool { return len(a.workspace.vault.Backlinks("target.md")) == 1 })
	a.requestOpen(target)
	a.openLinks()
	tt.Frame()
	waitDocument(t, tt, func() bool { return !a.workspace.vaultSnapshot.LinksBusy })
	if len(a.workspace.vaultSnapshot.Incoming) != 1 || a.workspace.vaultSnapshot.Incoming[0].Source != "note.md" {
		t.Fatal("wrong backlink results")
	}
	runtimeShot(t, tt, "backlinks")
	if err := tt.Click("反向链接：note.md"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.documentPath() != path {
		t.Fatal("backlink did not navigate")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) && a.noteEditor().PersistenceState().ConflictPath != path {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if a.noteEditor().PersistenceState().ConflictPath != path {
		t.Fatalf("external deletion was not surfaced: conflict=%q current=%q vault=%+v", a.noteEditor().PersistenceState().ConflictPath, a.documentPath(), a.workspace.vault.Snapshot())
	}
	a.dialogs.documentDialogs.Apply(dialogs.DocumentDialogAction{Kind: dialogs.CloseConflict})
	if err := a.noteEditor().ReplaceUser("keep after deletion"); err != nil {
		t.Fatal(err)
	}
	expireAutosave(a)
	waitDocument(t, tt, func() bool {
		state := a.noteEditor().PersistenceState()
		return !state.IsSaving() && state.AutosaveDue.IsZero()
	})
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("autosave recreated externally deleted file")
	}
	d, err := a.noteEditor().ReadDraft(path)
	if err != nil || !hasDocumentBody(d.Text, "keep after deletion") {
		t.Fatalf("deleted document draft missing: draft=%+v err=%v state=%+v source=%q", d, err, a.noteEditor().PersistenceState(), a.noteEditor().Source())
	}
}

func hasDocumentBody(source, body string) bool {
	return source == body || strings.HasSuffix(source, "\n\n"+body)
}

func TestEditorChangesUpdateSharedBacklinkIndex(t *testing.T) {
	a, tt, _ := runtimeFixtureWithNotes(t, map[string]string{"Target.md": "# Target\n"})
	if err := a.noteEditor().ReplaceUser("[[Target]]"); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool {
		return len(a.workspace.vault.Backlinks("Target.md")) == 1
	})

	if err := a.noteEditor().ReplaceUser("No internal link"); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool {
		return len(a.workspace.vault.Backlinks("Target.md")) == 0
	})
	if got := a.workspace.vault.Outgoing("note.md"); len(got) != 0 {
		t.Fatalf("editor source snapshot left stale outgoing links: %+v", got)
	}
}

func TestIndexedCRLFHeadingOffsets(t *testing.T) {
	a, tt, path := runtimeFixture(t)
	target := filepath.Join(filepath.Dir(path), "crlf.md")
	raw := "# Top\r\n\r\nfirst\r\n\r\n## Second\r\n\r\nbody\r\n"
	if err := os.WriteFile(target, []byte(raw), 0644); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool { _, ok := a.workspace.vault.ResolveLink("note.md", "crlf#Second"); return ok })
	if !a.indexedLink("crlf#Second") {
		t.Fatal("link did not resolve")
	}
	tt.Frame()
	// The rendered heading hides its marker, so navigation lands on the
	// heading's first visible caret stop rather than on the "## " prefix.
	want := strings.Index(a.documentSource(), "Second")
	if a.noteEditor().NavigationCommands().Caret() != want {
		t.Fatalf("caret=%d want=%d", a.noteEditor().NavigationCommands().Caret(), want)
	}
	// The same target in the active CRLF buffer must use the same conversion.
	a.noteEditor().NavigationCommands().Select(0, 0)
	a.indexedLink("#Second")
	tt.Frame()
	if a.noteEditor().NavigationCommands().Caret() != want {
		t.Fatal("same-file CRLF offset drift")
	}
}

// TestFM002 pins bug fm-002: the note editor's HideFrontmatter is recomputed
// from "is an image document open anywhere", so while an image is on screen
// the note behind it is configured as if it had no frontmatter, and closing
// the image does not configure the note again.
func TestFM002ImageDocumentClearsTheNotesHiddenFrontmatter(t *testing.T) {
	const src = "---\naliases:\n  - Atlas Overview\n---\n# Atlas Overview\n\nBody.\n"
	a, tt, path := runtimeFixtureWithNotes(t, map[string]string{"second.md": src})
	second := filepath.Join(filepath.Dir(path), "second.md")
	a.openPathNow(second)
	tt.Frame()
	tt.Frame()

	hideFrontmatter := func() bool {
		commands := a.noteEditor()
		if commands == nil || commands.PresentationCommands() == nil {
			t.Fatal("no live note editor")
		}
		return commands.PresentationCommands().Settings().HideFrontmatter
	}
	if !hideFrontmatter() {
		t.Fatal("fixture: the frontmatter note did not start hidden")
	}

	image := filepath.Join(filepath.Dir(path), "picture.png")
	if err := os.WriteFile(image, []byte("\x89PNG\r\n\x1a\nnot really an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.openImageDocument(image, false)
	tt.Frame()
	// The vault index refresh does this on every snapshot (nativeui/view.go:374,
	// app.go:2442); the note behind the image is the one configured.
	a.configureActiveNote(0)
	tt.Frame()
	imageTab, _, ok := a.tabForPath(image)
	if !ok {
		t.Fatal("the image has no tab to close")
	}
	a.closeTab(imageTab)
	tt.Frame()
	tt.Frame()

	if !hideFrontmatter() {
		t.Fatalf("bug fm-002: after an image document was opened and closed, the note's HideFrontmatter is false, so its YAML is painted as body text")
	}
}

// The note keeps its frontmatter hidden whichever way the picture is opened —
// the shipped image tab (openNoteInTab routes a picture there) and the
// assistant's explicit image open — and whichever order the two are opened in.
func TestFM002HideSurvivesTheImageInBothOrders(t *testing.T) {
	const src = "---\naliases:\n  - Atlas Overview\n---\n# Atlas Overview\n\nBody.\n"
	imageBytes, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatal(err)
	}
	closeImageTab := func(t *testing.T, a *App, tt *ui.Tester, image string) {
		t.Helper()
		tabID, _, ok := a.tabForPath(image)
		if !ok {
			t.Fatalf("no image tab for %s", image)
		}
		a.closeTab(tabID)
		tt.Frame()
		tt.Frame()
	}
	for _, scenario := range []struct {
		name  string
		setup func(t *testing.T, a *App, tt *ui.Tester, note, image string)
	}{
		{
			name: "note then image tab",
			setup: func(t *testing.T, a *App, tt *ui.Tester, note, image string) {
				a.openPathNow(note)
				tt.Frame()
				a.openNoteInTab(image)
				tt.Frame()
				closeImageTab(t, a, tt, image)
			},
		},
		{
			name: "image tab between two notes",
			setup: func(t *testing.T, a *App, tt *ui.Tester, note, image string) {
				// A note first, so the scratch pane is not promoted; the image
				// then gets its own tab, and another note is opened beside it.
				a.openPathNow(note)
				tt.Frame()
				a.openNoteInTab(image)
				tt.Frame()
				a.openNoteInTab(note)
				tt.Frame()
				closeImageTab(t, a, tt, image)
			},
		},
		{
			name: "image tab then the note that already had a tab",
			setup: func(t *testing.T, a *App, tt *ui.Tester, note, image string) {
				a.openPathNow(note)
				tt.Frame()
				a.openNoteInTab(image)
				tt.Frame()
				// The note is clicked while the image tab is active: its tab
				// already exists, so this is the activation early return.
				a.openNoteInTab(note)
				tt.Frame()
				closeImageTab(t, a, tt, image)
			},
		},
		{
			name: "note then the assistant image open",
			setup: func(t *testing.T, a *App, tt *ui.Tester, note, image string) {
				a.openPathNow(note)
				tt.Frame()
				a.openImageDocument(image, true)
				tt.Frame()
				a.configureActiveNote(0)
				closeImageTab(t, a, tt, image)
			},
		},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			a, tt, path := runtimeFixtureWithNotes(t, map[string]string{"second.md": src})
			note := filepath.Join(filepath.Dir(path), "second.md")
			image := filepath.Join(filepath.Dir(path), "pixel.png")
			if err := os.WriteFile(image, imageBytes, 0o644); err != nil {
				t.Fatal(err)
			}
			scenario.setup(t, a, tt, note, image)
			tt.Frame()
			commands := a.noteEditor()
			if commands == nil || commands.PresentationCommands() == nil {
				t.Fatal("no live note editor")
			}
			if !commands.PresentationCommands().Settings().HideFrontmatter {
				t.Fatalf("the note's frontmatter became visible after the image sequence")
			}
		})
	}
}

// The reported leak, as a page: the same note before and after an image tab is
// opened and closed renders pixel for pixel the same page.
func TestFM002PageIsIdenticalBeforeAndAfterAnImageTab(t *testing.T) {
	const src = "---\naliases:\n  - Atlas Overview\n---\n# Atlas Overview\n\nBody.\n"
	imageBytes, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatal(err)
	}
	a, tt, path := runtimeFixtureWithNotes(t, map[string]string{"second.md": src})
	note := filepath.Join(filepath.Dir(path), "second.md")
	image := filepath.Join(filepath.Dir(path), "pixel.png")
	if err := os.WriteFile(image, imageBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	a.openPathNow(note)
	tt.Frame()
	tt.Frame()
	before := copyPixels(tt.Image())

	a.openNoteInTab(image)
	tt.Frame()
	tt.Frame()
	tabID, _, ok := a.tabForPath(image)
	if !ok {
		t.Fatal("no image tab")
	}
	a.closeTab(tabID)
	a.openNoteInTab(note)
	for range 4 {
		tt.Frame()
	}
	// The tab strip above the page (y < 60) is window chrome: closing a tab
	// animates it there and that is not the note. Everything the document
	// paints is compared.
	const mainTop = 60
	if x0, y0, x1, y1, n, ok := pixelDifference(before, tt.Image(), mainTop); ok {
		t.Fatalf("the note's page changed after an image tab was opened and closed: %d pixels in %d,%d..%d,%d", n, x0, y0, x1, y1)
	}
}

// copyPixels snapshots a frame so a later frame can be compared with it.
func copyPixels(img *image.RGBA) *image.RGBA {
	return &image.RGBA{Pix: append([]byte(nil), img.Pix...), Stride: img.Stride, Rect: img.Rect}
}

// pixelDifference reports the bounding box and count of the pixels two frames
// disagree on.
func pixelDifference(a *image.RGBA, b image.Image, minY int) (x0, y0, x1, y1, n int, differ bool) {
	if a.Bounds() != b.Bounds() {
		return 0, 0, 0, 0, -1, true
	}
	bb := b.Bounds()
	x1, y1 = -1, -1
	for y := max(bb.Min.Y, minY); y < bb.Max.Y; y++ {
		for x := bb.Min.X; x < bb.Max.X; x++ {
			cr, cg, cb, ca := b.At(x, y).RGBA()
			i := a.PixOffset(x, y)
			if a.Pix[i] != uint8(cr>>8) || a.Pix[i+1] != uint8(cg>>8) || a.Pix[i+2] != uint8(cb>>8) || a.Pix[i+3] != uint8(ca>>8) {
				n++
				if x1 < 0 || x < x0 {
					x0 = x
				}
				if y1 < 0 || y < y0 {
					y0 = y
				}
				if x > x1 {
					x1 = x
				}
				if y > y1 {
					y1 = y
				}
			}
		}
	}
	return x0, y0, x1, y1, n, n > 0
}

// TestFM003SavingIsIdempotent: the managed timestamp rewrites only its value.
// The block's separator is the one the note already had (or the one the first
// save created), never a second blank line, and a save with nothing to do
// writes the same bytes.
func TestFM003SavingIsIdempotent(t *testing.T) {
	const withFrontmatter = "---\naliases:\n  - Atlas Overview\n---\n# Atlas Overview\n\nBody.\n"
	const plain = "# Atlas Overview\n\nBody.\n"
	for _, tc := range []struct{ name, src string }{
		{"frontmatter", withFrontmatter},
		{"no frontmatter", plain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt, path := runtimeFixtureWithNotes(t, map[string]string{"note.md": tc.src})
			tt.Frame()
			tt.Frame()

			save := func(tail string) string {
				t.Helper()
				if err := a.noteEditor().ReplaceUser(a.noteEditor().Source() + tail); err != nil {
					t.Fatal(err)
				}
				expireAutosave(a)
				waitDocument(t, tt, func() bool {
					state := a.noteEditor().PersistenceState()
					return !state.IsSaving() && state.AutosaveDue.IsZero() && state.MetadataDue.IsZero() && !a.noteEditor().Snapshot().Dirty
				})
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				return string(data)
			}

			first := save("1")
			second := save("2")
			firstSnapshot, secondSnapshot := document.InspectProperties(first), document.InspectProperties(second)
			firstHas, secondHas := strings.HasPrefix(first, firstSnapshot.YAMLSource), strings.HasPrefix(second, secondSnapshot.YAMLSource)
			if firstHas != secondHas {
				t.Fatalf("the first save and the second disagree about having frontmatter: %+v then %+v", firstSnapshot, secondSnapshot)
			}
			// The timestamp's fractional digits vary, so offsets may move by a
			// few bytes; the shape must not. Normalise the value and the edit
			// tail and require the whole note to be the same.
			normal := func(source string) string {
				lines := strings.Split(source, "\n")
				for i, line := range lines {
					if strings.HasPrefix(line, "updated_at:") {
						lines[i] = "updated_at: <timestamp>"
					}
				}
				if n := len(lines); n > 0 {
					lines[n-1] = "<tail>"
				}
				return strings.Join(lines, "\n")
			}
			if normal(first) != normal(second) {
				t.Fatalf("a save changed the note besides its timestamp and edit:\nfirst=%q\nsecond=%q", first, second)
			}
			if strings.Count(first, "\n") != strings.Count(second, "\n") {
				t.Fatalf("a save changed the line count: %d then %d", strings.Count(first, "\n"), strings.Count(second, "\n"))
			}
			firstBody, secondBody := strings.TrimPrefix(first, firstSnapshot.YAMLSource), strings.TrimPrefix(second, secondSnapshot.YAMLSource)
			if firstGap, secondGap := strings.HasPrefix(firstBody, "\n"), strings.HasPrefix(secondBody, "\n"); firstGap != secondGap {
				t.Fatalf("a save added or removed the separator after the block: %q then %q", first, second)
			}

			// Saving with nothing to do is byte-identical.
			if err := a.documents.save.SaveCurrent(); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := a.documents.save.SaveCurrent(); err != nil {
				t.Fatal(err)
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, after) {
				t.Fatalf("two saves with no edit differ:\n%s\n%s", before, after)
			}
		})
	}
}
