package shell

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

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
func recordWindows(a *App) *[]*windowSession {
	opened := &[]*windowSession{}
	a.windowing.openWindow = func(session *windowSession) *mygo.Window {
		*opened = append(*opened, session)
		return nil
	}
	return opened
}

// tabStripWindow renders just the strip, as the workbench does, so a test can
// find and drag a pill without the tree offering the same title.
func tabStripWindow(a *App) *ui.Tester {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Children(func() {
			ui.Row(c).Height(44).Shrink(0).Children(func() { a.renderTabsBar(c) })
		})
	}, 640, 120)
	tt.Frame()
	return tt
}

// dragPillOut drags the pill past the right edge of the strip's window and
// lets go there, the gesture that asks for a window of its own.
func dragPillOut(tt *ui.Tester, pill ui.Rect) {
	x, y := pill.X+pill.W/2, pill.Y+pill.H/2
	tt.Press(x, y)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tt.Move(x+(700-x)*f, y)
	}
	tt.Frame()
	tt.Release(700, y)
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
	tabsBefore := len(a.workspace.state.Tabs)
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
	if got := len(a.workspace.state.Tabs); got != tabsBefore {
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
	tabsBefore := len(a.workspace.state.Tabs)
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
	if got := len(a.workspace.state.Tabs); got != tabsBefore {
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
	if got := len(a.workspace.state.Tabs); got != 1 {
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
	if got := len(a.workspace.state.Tabs); got != 1 {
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
	if len(a.workspace.state.Tabs) != 0 {
		t.Fatalf("the closed tab is still in the workspace: %+v", a.workspace.state.Tabs)
	}
}
