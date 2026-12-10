package shell

import (
	"path/filepath"
	"testing"

	"github.com/wheregrassdreams/tarn/internal/i18n"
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
	if len(a.workspace.state.Tabs) != 2 {
		t.Fatalf("closed document reopened without a tab of its own: %d tabs", len(a.workspace.state.Tabs))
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
