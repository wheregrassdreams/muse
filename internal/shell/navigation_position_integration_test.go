package shell

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
)

// longNoteSource makes a note tall enough that a scroll offset of a few
// hundred DIPs is inside it. The tests use the editor's own position command
// to put a note at a chosen place, then check that history brings it back
// there.
func longNoteSource(lines int) string {
	var source strings.Builder
	for i := 0; i < lines; i++ {
		fmt.Fprintf(&source, "Navigation position line %03d: the quick brown fox jumps over the lazy dog.\n", i)
	}
	return source.String()
}

// placeEditor puts the current editor at caret/scroll through the same
// command a history restore uses, pumping frames until the document has been
// laid out. It fails rather than returning a half-placed editor, so a broken
// setup cannot masquerade as a broken restore.
func placeEditor(t *testing.T, a *App, tt *ui.Tester, commands func() noteeditor.Commands, caret int, scroll float32) {
	t.Helper()
	for attempt := 0; attempt < 30; attempt++ {
		if current := commands(); current != nil {
			if navigation := current.NavigationCommands(); navigation != nil && navigation.RestorePosition(caret, scroll) {
				tt.Frame()
				if gotCaret, gotScroll := navigation.Caret(), navigation.ScrollY(); gotCaret == caret && gotScroll == scroll {
					return
				}
			}
		}
		tt.Frame()
	}
	current := commands()
	if current == nil || current.NavigationCommands() == nil {
		t.Fatal("no editor to place")
	}
	navigation := current.NavigationCommands()
	t.Fatalf("could not place the editor at caret %d scroll %v: caret=%d scroll=%v", caret, scroll, navigation.Caret(), navigation.ScrollY())
}

func editorPosition(t *testing.T, commands noteeditor.Commands) (caret int, scroll float32) {
	t.Helper()
	if commands == nil {
		t.Fatal("no editor is showing")
	}
	navigation := commands.NavigationCommands()
	if navigation == nil {
		t.Fatal("the editor has no navigation commands")
	}
	return navigation.Caret(), navigation.ScrollY()
}

func assertEditorPosition(t *testing.T, commands func() noteeditor.Commands, path string, caret int, scroll float32) {
	t.Helper()
	current := commands()
	if current == nil {
		t.Fatalf("%s: no editor is showing", path)
	}
	if got := current.Snapshot().Path; got != path {
		t.Fatalf("showing %q, want %q", got, path)
	}
	gotCaret, gotScroll := editorPosition(t, current)
	if gotCaret != caret || gotScroll != scroll {
		t.Fatalf("%s: caret=%d scroll=%v, want caret=%d scroll=%v", path, gotCaret, gotScroll, caret, scroll)
	}
}

// waitEditorPosition pumps frames until the editor shows path at the stored
// position. A restore that fires once, before the load has laid the document
// out, never reaches the position and fails here.
func waitEditorPosition(t *testing.T, tt *ui.Tester, commands func() noteeditor.Commands, path string, caret int, scroll float32) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		current := commands()
		if current == nil || current.Snapshot().Path != path {
			continue
		}
		navigation := current.NavigationCommands()
		if navigation != nil && navigation.Caret() == caret && navigation.ScrollY() == scroll {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	current := commands()
	if current == nil {
		t.Fatalf("no editor shows %q", path)
	}
	navigation := current.NavigationCommands()
	t.Fatalf("%s never reached caret %d scroll %v (caret=%d scroll=%v)", path, caret, scroll, navigation.Caret(), navigation.ScrollY())
}

func TestHistoryRestoresCaretAndScrollOnBackAndForward(t *testing.T) {
	a, tt, noteA := runtimeFixtureWithNotes(t, map[string]string{
		"Long.md": longNoteSource(140),
		"B.md":    longNoteSource(90),
	})
	noteLong := siblingNote(t, noteA, "Long.md")
	noteB := siblingNote(t, noteA, "B.md")

	a.openNoteInTab(noteLong)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteLong })
	placeEditor(t, a, tt, a.noteEditor, 50, 300)

	a.openNoteInTab(noteB)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
	placeEditor(t, a, tt, a.noteEditor, 120, 450)

	a.navigateDocumentHistory(-1)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteLong })
	assertEditorPosition(t, a.noteEditor, noteLong, 50, 300)

	a.navigateDocumentHistory(1)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
	assertEditorPosition(t, a.noteEditor, noteB, 120, 450)

	// The restore is applied once. Later frames must not move the view again.
	for i := 0; i < 3; i++ {
		tt.Frame()
		assertEditorPosition(t, a.noteEditor, noteB, 120, 450)
	}
}

// TestHistoryRestoreWaitsForTheAsyncLoad closes the destination's tab, so
// going back rebuilds its pane. The remembered place must survive that load:
// the first frames have no laid-out editor to put it in.
func TestHistoryRestoreWaitsForTheAsyncLoad(t *testing.T) {
	a, tt, noteA := runtimeFixtureWithNotes(t, map[string]string{
		"Long.md": longNoteSource(140),
		"B.md":    longNoteSource(90),
	})
	noteLong := siblingNote(t, noteA, "Long.md")
	noteB := siblingNote(t, noteA, "B.md")

	a.openNoteInTab(noteLong)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteLong })
	placeEditor(t, a, tt, a.noteEditor, 50, 300)

	a.openNoteInTab(noteB)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
	placeEditor(t, a, tt, a.noteEditor, 120, 450)

	longTab, _, ok := a.tabForPath(noteLong)
	if !ok {
		t.Fatal("the long note has no tab to close")
	}
	a.closeTab(longTab)
	waitDocument(t, tt, func() bool { return a.documentPath() != noteLong })

	a.navigateDocumentHistory(-1)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteLong })
	waitEditorPosition(t, tt, a.noteEditor, noteLong, 50, 300)
	// Twice in a row: a one-shot restore that fired before the pane laid the
	// document out would leave the view at zero here.
	for i := 0; i < 2; i++ {
		tt.Frame()
		assertEditorPosition(t, a.noteEditor, noteLong, 50, 300)
	}
}

func TestHistoryRestoreClampsCaretPastTheEnd(t *testing.T) {
	a, tt, noteA := runtimeFixtureWithNotes(t, map[string]string{
		"Long.md": longNoteSource(140),
		"B.md":    longNoteSource(90),
	})
	noteLong := siblingNote(t, noteA, "Long.md")
	noteB := siblingNote(t, noteA, "B.md")

	a.openNoteInTab(noteLong)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteLong })
	placeEditor(t, a, tt, a.noteEditor, 400, 300)

	a.openNoteInTab(noteB)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })

	longTab, _, ok := a.tabForPath(noteLong)
	if !ok {
		t.Fatal("the long note has no tab to close")
	}
	a.closeTab(longTab)
	waitDocument(t, tt, func() bool { return a.documentPath() != noteLong })

	short := "short\n"
	if err := os.WriteFile(noteLong, []byte(short), 0644); err != nil {
		t.Fatalf("rewrite note: %v", err)
	}

	a.navigateDocumentHistory(-1)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteLong })
	waitEditorPosition(t, tt, a.noteEditor, noteLong, len(short), 0)
	for i := 0; i < 2; i++ {
		tt.Frame()
		assertEditorPosition(t, a.noteEditor, noteLong, len(short), 0)
	}
}

// TestHistoryRestoreKeepsAnOpenNoteOpen proves back does not reload a note that
// still has its tab: the pane is reused, its place applied at once, and no new
// tab appears.
func TestHistoryRestoreKeepsAnOpenNoteOpen(t *testing.T) {
	a, tt, noteA := runtimeFixtureWithNotes(t, map[string]string{
		"Long.md": longNoteSource(140),
		"B.md":    longNoteSource(90),
	})
	noteLong := siblingNote(t, noteA, "Long.md")
	noteB := siblingNote(t, noteA, "B.md")

	a.openNoteInTab(noteLong)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteLong })
	placeEditor(t, a, tt, a.noteEditor, 50, 300)
	a.openNoteInTab(noteB)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
	placeEditor(t, a, tt, a.noteEditor, 120, 450)

	longTab, longPane, ok := a.tabForPath(noteLong)
	if !ok {
		t.Fatal("the long note has no tab")
	}
	tabsBefore := len(a.workspace.state.Tabs)

	a.navigateDocumentHistory(-1)
	// The pane is already laid out, so the place lands in the navigation
	// itself: no frame and no reload is needed.
	if got := a.documentPath(); got != noteLong {
		t.Fatalf("back shows %q, want %q", got, noteLong)
	}
	assertEditorPosition(t, a.noteEditor, noteLong, 50, 300)
	if len(a.workspace.state.Tabs) != tabsBefore {
		t.Fatalf("back reopened the note: %d tabs, want %d", len(a.workspace.state.Tabs), tabsBefore)
	}
	tabID, paneID, live := a.tabForPath(noteLong)
	if !live || tabID != longTab || paneID != longPane {
		t.Fatalf("back replaced the open pane: tab=%s pane=%s live=%v, want tab=%s pane=%s", tabID, paneID, live, longTab, longPane)
	}
}

// TestHistoryPositionsArePerWindow gives two windows different places in the
// same note and checks that each history remembers and restores its own.
func TestHistoryPositionsArePerWindow(t *testing.T) {
	a, tt, noteA := runtimeFixtureWithNotes(t, map[string]string{
		"Long.md": longNoteSource(140),
		"B.md":    longNoteSource(90),
		"C.md":    longNoteSource(90),
	})
	noteLong := siblingNote(t, noteA, "Long.md")
	noteB := siblingNote(t, noteA, "B.md")
	noteC := siblingNote(t, noteA, "C.md")

	a.openNoteInTab(noteLong)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteLong })
	placeEditor(t, a, tt, a.noteEditor, 50, 300)
	a.openNoteInTab(noteB)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
	placeEditor(t, a, tt, a.noteEditor, 120, 450)

	tabB, _, ok := a.tabForPath(noteB)
	if !ok {
		t.Fatal("the second note has no tab to tear out")
	}
	a.openTabWindow(tabB, noteB)
	if len(a.windowing.sessions) != 1 {
		t.Fatalf("opened %d sessions, want 1", len(a.windowing.sessions))
	}
	session := a.windowing.sessions[0]

	// The second window leaves B at a different place than the first will.
	a.withSession(session, func() {
		placeEditor(t, a, tt, a.noteEditor, 10, 100)
		a.captureNavigationPosition()
		a.recordNavigation(noteC)
	})
	if got := a.historyFor(session).Entries(); len(got) != 2 || got[0].Path != noteB || got[0].Caret != 10 || got[0].Scroll != 100 || got[1].Path != noteC {
		t.Fatalf("second window entries = %+v, want B at 10/100 then C", got)
	}
	if got := a.windowing.primary.History.Entries(); len(got) != 3 || got[1].Path != noteLong || got[1].Caret != 50 || got[1].Scroll != 300 || got[2].Path != noteB || got[2].Caret != 0 || got[2].Scroll != 0 {
		t.Fatalf("first window entries = %+v, want Long at 50/300 and B untouched", got)
	}

	// Back in the second window restores its own B position.
	a.withSession(session, func() {
		a.navigateDocumentHistory(-1)
	})
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
	waitEditorPosition(t, tt, func() noteeditor.Commands { return a.noteEditorFor(session) }, noteB, 10, 100)
	if got := a.historyFor(session).Entries(); got[0].Caret != 10 || got[0].Scroll != 100 {
		t.Fatalf("second window lost its position: %+v", got)
	}

	// The first window still has its own place for the long note.
	a.navigateDocumentHistory(-1)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteLong })
	assertEditorPosition(t, a.noteEditor, noteLong, 50, 300)
	if got := a.historyFor(session).Entries(); got[0].Caret != 10 || got[0].Scroll != 100 {
		t.Fatalf("first window's navigation changed the second's history: %+v", got)
	}
}
