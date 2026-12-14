package shell

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/noteeditor"
	"github.com/wheregrassdreams/tarn/internal/shell/window"
	"github.com/wheregrassdreams/tarn/platform"
	workspace "github.com/wheregrassdreams/tarn/workspace"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// siblingNote returns the absolute path of a fixture note beside the one the
// fixture opened, the way the sidebar hands a tree row to openNoteInTab.
func siblingNote(t *testing.T, note, name string) string {
	t.Helper()
	return filepath.Join(filepath.Dir(note), name)
}

// TestHistoryArrowsNavigateSidebarOpenedNotes mirrors the owner's report:
// open one note, open another from the sidebar, then ask the strip (flat,
// tabs on the paper) or the editor header (flat, tabs in the chrome strip) to
// go back. The arrows must be enabled once the second note is shown and must
// actually move between the two documents.
func TestHistoryArrowsNavigateSidebarOpenedNotes(t *testing.T) {
	layouts := []struct {
		name       string
		flat       bool
		tabsInside bool
	}{
		{name: "flat strip", flat: true, tabsInside: true},
		{name: "flat header", flat: true, tabsInside: false},
	}
	for _, layout := range layouts {
		t.Run(layout.name, func(t *testing.T) {
			a, tt, noteA := runtimeFixtureWithNotes(t, map[string]string{"B.md": "# B\n"})
			noteB := siblingNote(t, noteA, "B.md")
			a.panelState.flat, a.panelState.tabsInside = layout.flat, layout.tabsInside
			tt.Frame()

			// A fresh window has nowhere to go: the arrows must be disabled,
			// and clicking one must not move the document.
			if a.windowing.primary.History.CanMove(-1) || a.windowing.primary.History.CanMove(1) {
				t.Fatalf("fresh history can move: %v", a.windowing.primary.History.Paths())
			}
			_ = tt.Click(i18n.ToolbarBack())
			tt.Frame()
			if got := a.documentPath(); got != noteA {
				t.Fatalf("disabled back moved to %q, want %q", got, noteA)
			}

			a.openNoteInTab(noteB)
			waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
			tt.Frame()
			if !a.windowing.primary.History.CanMove(-1) {
				t.Fatalf("history after opening two notes cannot go back: %v", a.windowing.primary.History.Paths())
			}

			if err := tt.Click(i18n.ToolbarBack()); err != nil {
				t.Fatalf("click back: %v", err)
			}
			waitDocument(t, tt, func() bool { return a.documentPath() == noteA })
			if a.windowing.primary.History.CanMove(-1) {
				t.Fatalf("back at the first entry should be disabled: %v", a.windowing.primary.History.Paths())
			}
			if !a.windowing.primary.History.CanMove(1) {
				t.Fatalf("back did not leave a forward entry: %v", a.windowing.primary.History.Paths())
			}

			if err := tt.Click(i18n.ToolbarForward()); err != nil {
				t.Fatalf("click forward: %v", err)
			}
			waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
			if a.windowing.primary.History.CanMove(1) {
				t.Fatalf("forward at the last entry should be disabled: %v", a.windowing.primary.History.Paths())
			}
			// A disabled arrow is drawn, but it must not dispatch.
			_ = tt.Click(i18n.ToolbarForward())
			tt.Frame()
			if got := a.documentPath(); got != noteB {
				t.Fatalf("disabled forward moved to %q, want %q", got, noteB)
			}
		})
	}
}

func TestHistoryTruncatesForwardBranchOnNewNavigation(t *testing.T) {
	a, tt, noteA := runtimeFixtureWithNotes(t, map[string]string{
		"B.md": "# B\n",
		"C.md": "# C\n",
		"D.md": "# D\n",
	})
	root := filepath.Dir(noteA)
	noteB := filepath.Join(root, "B.md")
	noteC := filepath.Join(root, "C.md")
	noteD := filepath.Join(root, "D.md")
	a.openNoteInTab(noteB)
	a.openNoteInTab(noteC)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteC })

	a.navigateDocumentHistory(-1)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
	a.navigateDocumentHistory(-1)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteA })
	if !a.windowing.primary.History.CanMove(1) {
		t.Fatalf("two steps back lost the forward branch: %v", a.windowing.primary.History.Paths())
	}

	a.openNoteInTab(noteD)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteD })
	if a.windowing.primary.History.CanMove(1) {
		t.Fatalf("a new navigation kept the forward branch: %v", a.windowing.primary.History.Paths())
	}
	if got := a.windowing.primary.History.Paths(); len(got) != 2 || got[0] != noteA || got[1] != noteD {
		t.Fatalf("history after back-back then a new note = %v, want [%s %s]", got, noteA, noteD)
	}
}

func TestHistoryRecordsARepeatedOpenOnce(t *testing.T) {
	a, tt, noteA := runtimeFixtureWithNotes(t, map[string]string{"B.md": "# B\n"})
	noteB := siblingNote(t, noteA, "B.md")
	a.openNoteInTab(noteB)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
	a.openNoteInTab(noteB)
	tt.Frame()
	if got := a.windowing.primary.History.Paths(); len(got) != 2 || got[0] != noteA || got[1] != noteB {
		t.Fatalf("opening the same note twice = %v, want [%s %s]", got, noteA, noteB)
	}
}

func TestClosedTabHistoryEntryReopensAsATab(t *testing.T) {
	a, tt, noteA := runtimeFixtureWithNotes(t, map[string]string{"B.md": "# B\n"})
	noteB := siblingNote(t, noteA, "B.md")
	a.openNoteInTab(noteB)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
	tabB, _, ok := a.tabForPath(noteB)
	if !ok {
		t.Fatal("the note opened from the sidebar has no tab")
	}
	a.closeTab(tabB)
	waitDocument(t, tt, func() bool { return a.documentPath() != noteB })

	a.navigateDocumentHistory(-1)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteA })
	a.navigateDocumentHistory(1)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
	if _, _, live := a.tabForPath(noteB); !live {
		t.Fatalf("forward to a closed tab did not reopen it: history %v", a.windowing.primary.History.Paths())
	}
	if len(a.tabsSnapshot().Tabs) != 2 {
		t.Fatalf("closed document reopened without a tab of its own: %d tabs", len(a.tabsSnapshot().Tabs))
	}
}

func TestTabSwitchIsNotANavigation(t *testing.T) {
	a, tt, noteA := runtimeFixtureWithNotes(t, map[string]string{"B.md": "# B\n"})
	noteB := siblingNote(t, noteA, "B.md")
	a.openNoteInTab(noteB)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })

	tabA, _, ok := a.tabForPath(noteA)
	if !ok {
		t.Fatal("the first note has no tab")
	}
	a.activateTab(tabA)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteA })
	if got := a.windowing.primary.History.Paths(); len(got) != 2 || got[0] != noteA || got[1] != noteB {
		t.Fatalf("a tab switch recorded a history entry: %v", got)
	}
	if current, ok := a.windowing.primary.History.Current(); !ok || current != noteB {
		t.Fatalf("a tab switch moved the history cursor to %q (ok=%v), want %q", current, ok, noteB)
	}
}

func TestHistoryIsPerWindow(t *testing.T) {
	a, tt, noteA := runtimeFixtureWithNotes(t, map[string]string{
		"B.md": "# B\n",
		"C.md": "# C\n",
	})
	root := filepath.Dir(noteA)
	noteB := filepath.Join(root, "B.md")
	noteC := filepath.Join(root, "C.md")
	a.openNoteInTab(noteB)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })

	tabB, _, ok := a.tabForPath(noteB)
	if !ok {
		t.Fatal("the second note has no tab to tear out")
	}
	a.openTabWindow(tabB, noteB)
	if len(a.windowing.sessions) != 1 {
		t.Fatalf("opened %d sessions, want 1", len(a.windowing.sessions))
	}
	session := a.windowing.sessions[0]
	if got, ok := a.historyFor(session).Current(); !ok || got != noteB {
		t.Fatalf("new window history starts at %q (ok=%v), want its shown note %q", got, ok, noteB)
	}

	a.withSession(session, func() { a.recordNavigation(noteC) })
	if got := a.historyFor(session).Paths(); len(got) != 2 || got[0] != noteB || got[1] != noteC {
		t.Fatalf("second window history = %v, want [%s %s]", got, noteB, noteC)
	}
	if got := a.windowing.primary.History.Paths(); len(got) != 2 || got[0] != noteA || got[1] != noteB {
		t.Fatalf("first window history was changed by the second: %v", got)
	}
	if !a.historyFor(session).CanMove(-1) || a.windowing.primary.History != a.historyFor(nil) {
		t.Fatal("windows do not keep independent histories")
	}
}

// TestPrimaryWindowHistoryBelongsToThePrimarySession pins the shape P5d gave the
// first window: its history lives on the primary session, historyFor(nil) is
// that same history, and tearing a tab out never joins the two.
func TestPrimaryWindowHistoryBelongsToThePrimarySession(t *testing.T) {
	a, tt, noteA := runtimeFixtureWithNotes(t, map[string]string{
		"B.md": "# B\n",
		"C.md": "# C\n",
	})
	noteB := siblingNote(t, noteA, "B.md")
	noteC := siblingNote(t, noteA, "C.md")
	if a.windowing.primary == nil || !a.windowing.primary.Primary {
		t.Fatalf("the first window has no primary session: %+v", a.windowing.primary)
	}
	if got := a.historyFor(nil); got != a.windowing.primary.History {
		t.Fatal("the first window's history is not the primary session's")
	}

	a.openNoteInTab(noteB)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
	if got := a.windowing.primary.History.Paths(); len(got) != 2 || got[0] != noteA || got[1] != noteB {
		t.Fatalf("the first window's history = %v, want [%s %s]", got, noteA, noteB)
	}

	tabB, _, ok := a.tabForPath(noteB)
	if !ok {
		t.Fatal("the second note has no tab to tear out")
	}
	a.openTabWindow(tabB, noteB)
	if len(a.windowing.sessions) != 1 {
		t.Fatalf("opened %d sessions, want 1", len(a.windowing.sessions))
	}
	session := a.windowing.sessions[0]
	if session.History == a.windowing.primary.History {
		t.Fatal("a torn-out window shares the first window's history")
	}

	a.withSession(session, func() { a.recordNavigation(noteC) })
	if got := session.History.Paths(); len(got) != 2 || got[0] != noteB || got[1] != noteC {
		t.Fatalf("the torn-out window's history = %v, want [%s %s]", got, noteB, noteC)
	}
	if got := a.windowing.primary.History.Paths(); len(got) != 2 || got[0] != noteA || got[1] != noteB {
		t.Fatalf("the torn-out window changed the first window's history: %v", got)
	}
}

func TestWikiLinkClickRecordsOneHistoryEntry(t *testing.T) {
	a, tt, noteA := runtimeFixtureWithNotes(t, map[string]string{"B.md": "# B\n"})
	noteB := siblingNote(t, noteA, "B.md")
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("B.md")
		return ok
	})
	a.openLink("wiki:B")
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
	if got := a.windowing.primary.History.Paths(); len(got) != 2 || got[0] != noteA || got[1] != noteB {
		t.Fatalf("a link click recorded %v, want exactly [%s %s]", got, noteA, noteB)
	}
}

func TestHistoryRestoresSelectionNotCollapsed(t *testing.T) {
	source := longNoteSource(120)
	a, tt, noteLong := runtimeFixtureWithNotes(t, map[string]string{"note.md": source, "B.md": longNoteSource(60)})
	noteB := siblingNote(t, noteLong, "B.md")
	waitDocument(t, tt, func() bool { return a.documentPath() == noteLong })
	placeEditor(t, a, tt, a.noteEditor, 50, 300)

	selection := a.noteEditor().NavigationCommands()
	selection.Select(80, 180)
	tt.Frame()
	want := selection.SelectionRange()

	a.openNoteInTab(noteB)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
	a.navigateDocumentHistory(-1)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteLong })
	waitEditorPlace(t, tt, a.noteEditor, noteLong, func(place noteeditor.Place) bool {
		return place.Selection.Start == want.Start && place.Selection.End == want.End
	})
	got := a.noteEditor().NavigationCommands().SelectionRange()
	if got.Start != want.Start || got.End != want.End {
		t.Fatalf("selection restored as %+v, want %+v", got, want)
	}
	if got.Start == got.End {
		t.Fatal("the selection came back collapsed")
	}
}

func TestHistoryRestoresVisualSelectionAndMode(t *testing.T) {
	source := longNoteSource(80)
	a, tt, noteLong := runtimeFixtureWithNotes(t, map[string]string{"note.md": source, "B.md": longNoteSource(60)})
	noteB := siblingNote(t, noteLong, "B.md")
	a.setEditorKeymap("vim")
	tt.Frame()
	placeEditor(t, a, tt, a.noteEditor, 50, 300)
	a.noteEditor().FocusCommands().Focus()
	focus := a.noteEditor().NavigationCommands()
	focus.Select(60, 60)
	tt.Frame()
	tt.Type("v")
	tt.Frame()
	tt.Type("llll")
	tt.Frame()
	if label := a.noteEditor().ModalCommands().ModeLabel(); !strings.Contains(strings.ToLower(label), "visual") {
		t.Fatalf("fixture is not in visual mode: %q", label)
	}
	want := a.noteEditor().NavigationCommands().SelectionRange()
	if want.Start == want.End {
		t.Fatal("visual fixture has no selection")
	}

	a.openNoteInTab(noteB)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
	a.navigateDocumentHistory(-1)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteLong })
	waitEditorPlace(t, tt, a.noteEditor, noteLong, func(place noteeditor.Place) bool {
		return place.Mode == "visual" && place.Selection.Start == want.Start && place.Selection.End == want.End
	})
	if label := a.noteEditor().ModalCommands().ModeLabel(); !strings.Contains(strings.ToLower(label), "visual") {
		t.Fatalf("visual mode did not come back: %q", label)
	}
	if got := a.noteEditor().NavigationCommands().SelectionRange(); got.Start != want.Start || got.End != want.End {
		t.Fatalf("visual selection = %+v, want %+v", got, want)
	}
}

func TestHistoryRestoresHorizontalScrollAndFolds(t *testing.T) {
	source := "# Title\n\n```go\n" + strings.Repeat("wide ", 90) + "\n```\n\n" +
		"## Fold\n\nhidden paragraph\n\n### Deep\n\ndeep paragraph\n\n" +
		longNoteSource(40)
	a, tt, note := runtimeFixtureWithNotes(t, map[string]string{"note.md": source, "B.md": longNoteSource(60)})
	noteB := siblingNote(t, note, "B.md")
	waitDocument(t, tt, func() bool { return a.documentPath() == note })
	a.noteEditor().ModalCommands().SetKeymap("vim")
	a.noteEditor().FocusCommands().Focus()
	tt.Frame()

	fold := strings.Index(source, "## Fold")
	commands := a.noteEditor().NavigationCommands()
	commands.Select(fold, fold)
	tt.Frame()
	tt.Type("z")
	tt.Frame()
	tt.Type("c")
	tt.Frame()
	if folds := editorPlace(t, a).Folds; len(folds) == 0 {
		t.Fatalf("vim zc did not fold a section: %+v", a.noteEditor().Snapshot())
	}

	code := strings.Index(source, "wide ")
	x, y, ok := commands.WindowPoint(code)
	if !ok {
		t.Fatal("the code block has no place in the window")
	}
	tt.Scroll(ui.Point{X: x, Y: y}, 70, 0)
	tt.Frame()
	want := editorPlace(t, a)
	if len(want.Horizontal) == 0 || want.Horizontal[0].X <= 0 {
		t.Fatalf("horizontal scroll was not captured: %+v", want.Horizontal)
	}

	a.openNoteInTab(noteB)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
	a.navigateDocumentHistory(-1)
	waitDocument(t, tt, func() bool { return a.documentPath() == note })
	waitEditorPlace(t, tt, a.noteEditor, note, func(place noteeditor.Place) bool {
		return len(place.Folds) == len(want.Folds) && len(place.Horizontal) == len(want.Horizontal)
	})
	got := editorPlace(t, a)
	if len(got.Folds) != 1 || got.Folds[0].Start != want.Folds[0].Start {
		t.Fatalf("restored folds = %+v, want %+v", got.Folds, want.Folds)
	}
	if len(got.Horizontal) != 1 || got.Horizontal[0].Offset != want.Horizontal[0].Offset || got.Horizontal[0].X != want.Horizontal[0].X {
		t.Fatalf("restored horizontal = %+v, want %+v", got.Horizontal, want.Horizontal)
	}
}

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
	tabsBefore := len(a.tabsSnapshot().Tabs)

	a.navigateDocumentHistory(-1)
	// The pane is already laid out, so the place lands in the navigation
	// itself: no frame and no reload is needed.
	if got := a.documentPath(); got != noteLong {
		t.Fatalf("back shows %q, want %q", got, noteLong)
	}
	assertEditorPosition(t, a.noteEditor, noteLong, 50, 300)
	if len(a.tabsSnapshot().Tabs) != tabsBefore {
		t.Fatalf("back reopened the note: %d tabs, want %d", len(a.tabsSnapshot().Tabs), tabsBefore)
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

// placesFixture builds a headless app with the place cache rooted at cacheDir.
// The cache is explicit (not a side effect of the environment) so a restart
// test can construct a second app over the same directory. Config is separate
// per app: only the cache is shared.
func placesFixture(t *testing.T, cacheDir, configDir, root, path string) (*App, *ui.Tester) {
	t.Helper()
	t.Setenv("TARN_CONFIG_DIR", configDir)
	t.Setenv("TARN_CACHE_DIR", cacheDir)
	store, err := platform.NewPlaceStore(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	configuration := platform.NewConfigStore()
	a := NewWithDependencies(Dependencies{
		Configuration:             configuration,
		AssistantSettingsLocation: configuration.AssistantSettingsLocation(),
		Places:                    store,
	})
	configureVaultPorts(t, a)
	withDocumentPorts(t, a)
	a.setWorkspace(root)
	a.requestOpen(path)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	t.Cleanup(func() {
		if v := a.workspace.vault; v != nil {
			if err := v.Close(); err != nil {
				t.Errorf("close vault session: %v", err)
			}
		}
	})
	waitDocument(t, tt, func() bool {
		return a.workspace.vault != nil && a.workspace.vaultSnapshot.Ready && (a.workspace.vaultSnapshot.SearchAvailable || a.workspace.vaultSnapshot.Search.Error != "")
	})
	return a, tt
}

// placeVault writes the fixture notes and returns the vault root, the note the
// fixture opens, and a config directory for the first app.
func placeVault(t *testing.T, notes map[string]string) (string, string, string) {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "note.md")
	if _, ok := notes["note.md"]; !ok {
		notes["note.md"] = "original"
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
	return root, path, t.TempDir()
}

func TestClosingATabCapturesItsPlaceForReopen(t *testing.T) {
	source := longNoteSource(120)
	root, note, config := placeVault(t, map[string]string{"note.md": source})
	a, tt := placesFixture(t, t.TempDir(), config, root, note)
	waitDocument(t, tt, func() bool { return a.documentPath() == note })
	placeEditor(t, a, tt, a.noteEditor, 60, 280)
	selection := a.noteEditor().NavigationCommands()
	selection.Select(70, 150)
	tt.Frame()
	want := editorPlace(t, a)

	tab, _, ok := a.tabForPath(note)
	if !ok {
		t.Fatal("the note has no tab to close")
	}
	a.closeTab(tab)
	waitDocument(t, tt, func() bool { return a.documentPath() != note })
	if entry, ok := a.windowing.primary.History.EntryFor(note); !ok || entry.Selection.Start != want.Selection.Start || entry.Selection.End != want.Selection.End {
		t.Fatalf("closing the tab lost the history entry: %+v ok=%v", entry, ok)
	}

	// The sidebar, palette and history all use this transition.
	a.openNoteInTab(note)
	waitDocument(t, tt, func() bool { return a.documentPath() == note })
	waitEditorPlace(t, tt, a.noteEditor, note, func(place noteeditor.Place) bool {
		return place.Caret == want.Caret && place.Scroll == want.Scroll &&
			place.Selection.Start == want.Selection.Start && place.Selection.End == want.Selection.End
	})
}

func TestPlaceCacheSurvivesRestart(t *testing.T) {
	cache := t.TempDir()
	source := longNoteSource(140)
	root, note, config := placeVault(t, map[string]string{"note.md": source})

	first, tt := placesFixture(t, cache, config, root, note)
	waitDocument(t, tt, func() bool { return first.documentPath() == note })
	placeEditor(t, first, tt, first.noteEditor, 90, 420)
	selection := first.noteEditor().NavigationCommands()
	selection.Select(100, 260)
	tt.Frame()
	want := editorPlace(t, first)
	first.persistPlacesNow()

	store, err := platform.NewPlaceStore(cache)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(store.Path(root))
	if err != nil {
		t.Fatalf("place cache was not written: %v", err)
	}
	var shape struct {
		Version int                  `json:"version"`
		Root    string               `json:"root"`
		Entries []workspace.Position `json:"entries"`
	}
	if err := json.Unmarshal(data, &shape); err != nil {
		t.Fatalf("place cache is not JSON: %v", err)
	}
	if shape.Version != platform.FormatVersion || shape.Root != filepath.Clean(root) {
		t.Fatalf("cache header = version %d root %q", shape.Version, shape.Root)
	}
	if len(shape.Entries) != 1 || shape.Entries[0].Path != note {
		t.Fatalf("cache entries = %+v, want exactly the note", shape.Entries)
	}
	if shape.Entries[0].Selection.Start != want.Selection.Start || shape.Entries[0].Selection.End != want.Selection.End {
		t.Fatalf("cache selection = %+v", shape.Entries[0].Selection)
	}
	if len(shape.Entries) > workspace.MaxPlaceEntries {
		t.Fatalf("cache holds %d entries, over cap %d", len(shape.Entries), workspace.MaxPlaceEntries)
	}

	// The first app is still alive; stop its vault before a second watcher
	// opens the same root.
	if first.workspace.vault != nil {
		if err := first.workspace.vault.Close(); err != nil {
			t.Fatal(err)
		}
		first.workspace.vault = nil
	}

	second, tt2 := placesFixture(t, cache, t.TempDir(), root, note)
	waitDocument(t, tt2, func() bool { return second.documentPath() == note })
	waitEditorPlace(t, tt2, second.noteEditor, note, func(place noteeditor.Place) bool {
		return place.Caret == want.Caret && place.Scroll == want.Scroll &&
			place.Selection.Start == want.Selection.Start && place.Selection.End == want.Selection.End
	})
	// The restored place is applied once: moving afterwards sticks.
	second.noteEditor().NavigationCommands().Select(0, 0)
	tt2.Frame()
	for i := 0; i < 3; i++ {
		tt2.Frame()
		if got := second.noteEditor().NavigationCommands().Caret(); got != 0 {
			t.Fatalf("a later frame re-applied the stored place: caret=%d", got)
		}
	}
}

func TestPlaceCachePrunesDeletedNotes(t *testing.T) {
	source := longNoteSource(60)
	root, note, config := placeVault(t, map[string]string{"note.md": source})
	a, tt := placesFixture(t, t.TempDir(), config, root, note)
	waitDocument(t, tt, func() bool { return a.documentPath() == note })
	placeEditor(t, a, tt, a.noteEditor, 40, 200)
	tab, _, ok := a.tabForPath(note)
	if !ok {
		t.Fatal("the note has no tab")
	}
	a.closeTab(tab)
	a.flushPlaces()

	cacheDir := os.Getenv("TARN_CACHE_DIR")
	store, err := platform.NewPlaceStore(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	read := func() []workspace.Position {
		t.Helper()
		data, err := os.ReadFile(store.Path(root))
		if err != nil {
			t.Fatal(err)
		}
		var shape struct {
			Entries []workspace.Position `json:"entries"`
		}
		if err := json.Unmarshal(data, &shape); err != nil {
			t.Fatal(err)
		}
		return shape.Entries
	}
	if entries := read(); len(entries) != 1 || entries[0].Path != note {
		t.Fatalf("cache before delete = %+v", entries)
	}
	if err := os.Remove(note); err != nil {
		t.Fatal(err)
	}
	a.flushPlaces()
	if entries := read(); len(entries) != 0 {
		t.Fatalf("deleted note survived the prune: %+v", entries)
	}
}

func TestTwoVaultsDoNotSharePlaces(t *testing.T) {
	cache := t.TempDir()
	rootA, noteA, configA := placeVault(t, map[string]string{"note.md": longNoteSource(80)})
	rootB, noteB, configB := placeVault(t, map[string]string{"note.md": longNoteSource(80)})

	first, tt := placesFixture(t, cache, configA, rootA, noteA)
	waitDocument(t, tt, func() bool { return first.documentPath() == noteA })
	placeEditor(t, first, tt, first.noteEditor, 70, 260)
	first.persistPlacesNow()
	if first.workspace.vault != nil {
		if err := first.workspace.vault.Close(); err != nil {
			t.Fatal(err)
		}
		first.workspace.vault = nil
	}

	second, tt2 := placesFixture(t, cache, configB, rootB, noteB)
	waitDocument(t, tt2, func() bool { return second.documentPath() == noteB })
	placeEditor(t, second, tt2, second.noteEditor, 30, 120)
	second.persistPlacesNow()

	third, tt3 := placesFixture(t, cache, t.TempDir(), rootA, noteA)
	waitDocument(t, tt3, func() bool { return third.documentPath() == noteA })
	waitEditorPlace(t, tt3, third.noteEditor, noteA, func(place noteeditor.Place) bool {
		return place.Caret == 70 && place.Scroll == 260
	})
}

func editorPlace(t *testing.T, a *App) noteeditor.Place {
	t.Helper()
	commands := a.noteEditor()
	if commands == nil || commands.PlaceCommands() == nil {
		t.Fatal("the editor has no place commands")
	}
	return commands.PlaceCommands().Place()
}

// waitEditorPlace pumps frames until the shown note reaches the wanted place.
// A restore that fires before layout never gets there, and a second restore
// that fights a later move shows up as a failure here.
func waitEditorPlace(t *testing.T, tt *ui.Tester, commands func() noteeditor.Commands, path string, want func(noteeditor.Place) bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	var last noteeditor.Place
	for time.Now().Before(deadline) {
		tt.Frame()
		current := commands()
		if current == nil || current.Snapshot().Path != path || current.PlaceCommands() == nil {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		last = current.PlaceCommands().Place()
		if want(last) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("%s never reached the wanted place (last = %+v)", path, last)
}

// windowTestApp opens each note as its own tab in a throwaway vault: the state
// a pill is torn out of.
func windowTestApp(t *testing.T, notes map[string]string) (*App, string) {
	t.Helper()
	root := t.TempDir()
	names := make([]string, 0, len(notes))
	for name, body := range notes {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	sort.Strings(names)
	a := newFileTreeTestApp(t, root)
	a.setWorkspace(root)
	for _, name := range names {
		a.openNoteInTab(filepath.Join(root, name))
	}
	return a, root
}

// recordWindows replaces the toolkit seam: a headless app has no application to
// open windows in, so the test watches the sessions the app asks for.
func recordWindows(a *App) *[]*window.Session {
	opened := &[]*window.Session{}
	a.windowing.openWindow = func(session *window.Session) *mygo.Window {
		*opened = append(*opened, session)
		return nil
	}
	return opened
}

// tabStripWindow renders just the strip, as the window does, so a test can
// find and drag a pill without the tree offering the same title.
func tabStripWindow(a *App) *ui.Tester {
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			ui.Row().Style(s.Height(44), s.NoShrink(true)).Children(func() { a.renderTabsBar() })
		})
	}, 640, 120)
	tt.Frame()
	return tt
}

// dragPillOut drags the pill past the right edge of the strip's window and
// lets go there, the gesture that asks for a window of its own.
func dragPillOut(tt *ui.Tester, pill ui.Rect) {
	x, y := pill.X+pill.W/2, pill.Y+pill.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tt.MoveTo(ui.Point{X: x + (700-x)*f, Y: y})
	}
	tt.Frame()
	tt.Release(ui.Point{X: 700, Y: y})
	tt.Frame()
}

// TestTearingATabOutOpensAWindowOnThatNote: letting a pill go outside the
// window asks the toolkit for one window showing that note, and the source
// window keeps its tab and its document.
func TestTearingATabOutOpensAWindowOnThatNote(t *testing.T) {
	a, root := windowTestApp(t, map[string]string{
		"Alpha.md": "# Alpha\n\nalpha-only-body\n",
		"Beta.md":  "# Beta\n\nbeta-only-body\n",
	})
	alphaPath, betaPath := filepath.Join(root, "Alpha.md"), filepath.Join(root, "Beta.md")
	// Beta is the active tab, so tearing Alpha out also proves a window can
	// show a tab the source window is not looking at.
	alphaTab, alphaPane, ok := a.tabForPath(alphaPath)
	if !ok {
		t.Fatal("Alpha.md was not opened as a tab")
	}
	tabsBefore := len(a.tabsSnapshot().Tabs)
	opened := recordWindows(a)

	tt := tabStripWindow(a)
	pill, ok := tt.Find("Alpha")
	if !ok {
		t.Fatalf("the Alpha pill is missing; texts=%v", tt.Texts())
	}
	dragPillOut(tt, pill)

	if len(*opened) != 1 {
		t.Fatalf("the release opened %d windows, want 1", len(*opened))
	}
	session := (*opened)[0]
	if session.Tab != alphaTab || session.Pane != alphaPane {
		t.Fatalf("the window shows tab %q pane %q, want %q %q", session.Tab, session.Pane, alphaTab, alphaPane)
	}
	if got := a.documentSnapshotFor(session).Path; got != alphaPath {
		t.Fatalf("the window shows document %q, want %q", got, alphaPath)
	}
	if title := a.windowTitle(session); title != "Alpha" {
		t.Fatalf("the window title = %q, want Alpha", title)
	}
	if len(a.windowing.sessions) != 1 || a.windowing.sessions[0] != session {
		t.Fatalf("the opened session is not tracked: %+v", a.windowing.sessions)
	}

	// The pill stays in the strip and its tab stays in the shared workspace:
	// the note is open in two windows, not moved to one.
	if _, ok := a.tabByID(alphaTab); !ok {
		t.Fatal("the torn-out tab left the shared workspace")
	}
	if got := len(a.tabsSnapshot().Tabs); got != tabsBefore {
		t.Fatalf("the shared workspace has %d tabs, want %d", got, tabsBefore)
	}
	if _, ok := tt.Find("Alpha"); !ok {
		t.Fatalf("the source strip lost the torn-out pill; texts=%v", tt.Texts())
	}
	// Input in the new window reaches its own document, while the source
	// window keeps reading the tab it was on.
	a.withSession(session, func() {
		if got := a.documentPath(); got != alphaPath {
			t.Fatalf("the window reads %q, want %q", got, alphaPath)
		}
	})
	if got := a.documentPath(); got != betaPath {
		t.Fatalf("the source window reads %q, want its own %q", got, betaPath)
	}
}

// TestTheSourceWindowKeepsShowingTheTornOutNote: the tab was not moved, so the
// first window still draws the note it came from, through the same pane and
// buffer the new window shows.
func TestTheSourceWindowKeepsShowingTheTornOutNote(t *testing.T) {
	a, root := windowTestApp(t, map[string]string{
		"Beta.md": "# Beta\n\nbeta-only-body\n",
	})
	betaPath := filepath.Join(root, "Beta.md")
	betaTab, betaPane, ok := a.tabForPath(betaPath)
	if !ok {
		t.Fatal("Beta.md was not opened as a tab")
	}
	opened := recordWindows(a)
	a.openTabWindow(betaTab, "")
	session := (*opened)[0]
	if session.Pane != betaPane {
		t.Fatalf("the window shows pane %q, want the note's own %q", session.Pane, betaPane)
	}

	a.panelState.flat, a.panelState.tabsInside = true, false
	source := ui.NewTester(a.View, 900, 700)
	source.Frame()
	torn := ui.NewTester(a.viewFor(session), 900, 700)
	torn.Frame()
	for name, view := range map[string]*ui.Tester{"source": source, "torn-out": torn} {
		if !view.HasText("Beta.md") {
			t.Fatalf("the %s window does not show the note; texts=%q", name, view.Texts())
		}
	}

	// One document, two windows: typing in the source buffer is what the new
	// window reads on its next frame.
	if err := a.noteEditor().ReplaceUser("# Beta\n\nbeta-only-body\nedited once\n"); err != nil {
		t.Fatal(err)
	}
	source.Frame()
	torn.Frame()
	if got := a.documentSnapshotFor(session).Source; !strings.Contains(got, "edited once") {
		t.Fatalf("the new window reads a different document: %q", got)
	}
}

// TestOpeningAWindowRebuildsATabsSurfaceWithoutMovingFocus: a tab can sit in
// the strip with no live surface (a restore only builds the active tab's), so
// the new window builds it; that must not move the source window's document.
func TestOpeningAWindowRebuildsATabsSurfaceWithoutMovingFocus(t *testing.T) {
	a, root := windowTestApp(t, map[string]string{
		"Alpha.md": "# Alpha\n\nalpha-only-body\n",
		"Beta.md":  "# Beta\n\nbeta-only-body\n",
	})
	alphaPath, betaPath := filepath.Join(root, "Alpha.md"), filepath.Join(root, "Beta.md")
	alphaTab, alphaPane, ok := a.tabForPath(alphaPath)
	if !ok {
		t.Fatal("Alpha.md was not opened as a tab")
	}
	if got := a.documentPath(); got != betaPath {
		t.Fatalf("the source window reads %q, want the active Beta.md", got)
	}
	// Take Alpha's surface away: this is what restoring only the active tab
	// leaves behind.
	a.workspace.host.ClosePaneSlot(alphaPane)
	if !a.workspace.host.PaneHandle(alphaPane).IsZero() {
		t.Fatal("the Alpha surface was not closed")
	}

	opened := recordWindows(a)
	a.openTabWindow(alphaTab, "")
	session := (*opened)[0]
	if a.workspace.host.PaneHandle(alphaPane).IsZero() {
		t.Fatal("the new window's tab has no surface")
	}
	if got := a.documentSnapshotFor(session).Path; got != alphaPath {
		t.Fatalf("the window reads %q, want %q", got, alphaPath)
	}
	if got := a.documentPath(); got != betaPath {
		t.Fatalf("building the new window moved the source document to %q", got)
	}
}

// TestTwoWindowsShowDifferentNotesOfOneVault: each window renders the tab its
// session points at, and both read the same vault rather than a second one.
func TestTwoWindowsShowDifferentNotesOfOneVault(t *testing.T) {
	a, root := windowTestApp(t, map[string]string{
		"Alpha.md": "# Alpha\n\nalpha-only-body\n",
		"Beta.md":  "# Beta\n\nbeta-only-body\n",
	})
	alphaPath, betaPath := filepath.Join(root, "Alpha.md"), filepath.Join(root, "Beta.md")
	alphaTab, _, _ := a.tabForPath(alphaPath)
	betaTab, _, _ := a.tabForPath(betaPath)
	opened := recordWindows(a)
	a.openTabWindow(betaTab, "")
	a.openTabWindow(alphaTab, "")
	if len(*opened) != 2 {
		t.Fatalf("opened %d windows, want 2", len(*opened))
	}
	betaWindow, alphaWindow := (*opened)[0], (*opened)[1]
	if got := a.documentSnapshotFor(betaWindow).Path; got != betaPath {
		t.Fatalf("the first window reads %q, want %q", got, betaPath)
	}
	if got := a.documentSnapshotFor(alphaWindow).Path; got != alphaPath {
		t.Fatalf("the second window reads %q, want %q", got, alphaPath)
	}

	// The flat chrome shows the document path in each window's header, which
	// is what tells the two windows apart on screen: the editor's own text is
	// painted, not labelled for the accessibility tree.
	a.panelState.flat, a.panelState.tabsInside = true, false
	tabsBefore := len(a.tabsSnapshot().Tabs)
	betaView := ui.NewTester(a.viewFor(betaWindow), 900, 700)
	betaView.Frame()
	alphaView := ui.NewTester(a.viewFor(alphaWindow), 900, 700)
	alphaView.Frame()

	if !betaView.HasText("Beta.md") || betaView.HasText("Alpha.md") {
		t.Fatalf("the first window drew the wrong note; texts=%q", betaView.Texts())
	}
	if !alphaView.HasText("Alpha.md") || alphaView.HasText("Beta.md") {
		t.Fatalf("the second window drew the wrong note; texts=%q", alphaView.Texts())
	}
	// Both windows read one vault, the same one the first window renders.
	if a.workspace.vault == nil {
		t.Fatal("the windows share no vault")
	}
	for name, body := range map[string]string{"Alpha.md": "alpha-only-body", "Beta.md": "beta-only-body"} {
		document, ok := a.workspace.vault.Document(name)
		if !ok || !strings.Contains(document.Source, body) {
			t.Fatalf("the shared vault lost %q: ok=%v source=%q", name, ok, document.Source)
		}
	}
	if got := len(a.tabsSnapshot().Tabs); got != tabsBefore {
		t.Fatalf("rendering a second window changed the shared tabs: %d, want %d", got, tabsBefore)
	}
	// The window with the keyboard answers app-wide commands with its note.
	a.windowing.focused = alphaWindow
	if got := a.documentPath(); got != alphaPath {
		t.Fatalf("the keyboard window reads %q, want %q", got, alphaPath)
	}
	a.windowing.focused = nil
}

// TestClosingOneWindowLeavesTheOtherAlone: a window's close ends its session
// only, and the same note can be given another window afterwards.
func TestClosingOneWindowLeavesTheOtherAlone(t *testing.T) {
	a, root := windowTestApp(t, map[string]string{
		"Beta.md": "# Beta\n\nbeta-only-body\n",
	})
	betaPath := filepath.Join(root, "Beta.md")
	betaTab, betaPane, ok := a.tabForPath(betaPath)
	if !ok {
		t.Fatal("Beta.md was not opened as a tab")
	}
	opened := recordWindows(a)
	a.openTabWindow(betaTab, "")
	a.openTabWindow(betaTab, "")
	if len(*opened) != 2 {
		t.Fatalf("opened %d windows, want 2", len(*opened))
	}
	first, second := (*opened)[0], (*opened)[1]
	if first.Tab != betaTab || second.Tab != betaTab || first.Pane != betaPane || second.Pane != betaPane {
		t.Fatalf("the two windows do not show the same note: %+v %+v", first, second)
	}
	// Opening the note twice moves nothing: it is still one tab, one pane.
	if got := len(a.tabsSnapshot().Tabs); got != 1 {
		t.Fatalf("opening a second window created a tab: %d tabs", got)
	}

	a.windowing.focused = first
	a.closeSessionWindow(first)
	if a.windowing.focused != nil {
		t.Fatal("closing the keyboard window kept it as the command target")
	}
	if len(a.windowing.sessions) != 1 || a.windowing.sessions[0] != second {
		t.Fatalf("closing one window left %+v, want only the second", a.windowing.sessions)
	}
	if _, ok := a.tabByID(betaTab); !ok {
		t.Fatal("closing a window closed the tab it showed")
	}
	a.panelState.flat, a.panelState.tabsInside = true, false
	view := ui.NewTester(a.viewFor(second), 900, 700)
	view.Frame()
	if !view.HasText("Beta.md") {
		t.Fatalf("the surviving window lost its note; texts=%q", view.Texts())
	}

	// The same note opens in a fresh window again.
	a.openTabWindow(betaTab, "")
	if len(*opened) != 3 || len(a.windowing.sessions) != 2 {
		t.Fatalf("reopening asked for %d windows and kept %d, want 3 and 2", len(*opened), len(a.windowing.sessions))
	}
	for _, session := range a.windowing.sessions {
		if session.Tab != betaTab {
			t.Fatalf("a window drifted to tab %q, want %q", session.Tab, betaTab)
		}
	}
	if got := len(a.tabsSnapshot().Tabs); got != 1 {
		t.Fatalf("reopening created a tab: %d tabs", got)
	}
}

// TestAWindowClosesWhenItsTabLeavesTheWorkspace: a document moved or trashed by
// the shared workspace takes its window with it, cleanly, after the fact.
func TestAWindowClosesWhenItsTabLeavesTheWorkspace(t *testing.T) {
	a, root := windowTestApp(t, map[string]string{
		"Beta.md": "# Beta\n\nbeta-only-body\n",
	})
	betaTab, _, ok := a.tabForPath(filepath.Join(root, "Beta.md"))
	if !ok {
		t.Fatal("Beta.md was not opened as a tab")
	}
	opened := recordWindows(a)
	a.openTabWindow(betaTab, "")
	session := (*opened)[0]
	if len(a.windowing.sessions) != 1 {
		t.Fatalf("the window was not tracked: %+v", a.windowing.sessions)
	}

	// The mover (a trash, a rename) closes the tab of the shared workspace; the
	// window sees it on its next frame and ends rather than paint nothing.
	a.closeTab(betaTab)
	view := ui.NewTester(a.viewFor(session), 900, 700)
	view.Frame()
	if len(a.windowing.sessions) != 0 {
		t.Fatalf("a window whose tab was closed kept its session: %+v", a.windowing.sessions)
	}
	if len(a.tabsSnapshot().Tabs) != 0 {
		t.Fatalf("the closed tab is still in the workspace: %+v", a.tabsSnapshot().Tabs)
	}
}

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
	a.persistWorkspace(a.tabsSnapshot())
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

	a.persistWorkspace(a.tabsSnapshot())
	if a.statusLine.text != boom.Error() {
		t.Fatalf("status = %q, want %q", a.statusLine.text, boom.Error())
	}

	a.statusLine.at = time.Time{}
	a.persistWorkspace(a.tabsSnapshot())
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
	a.refreshTabs()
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
