package shell

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// newOverlayInputApp is one note in a throwaway vault, shown in the real
// window, with no tab preview card up.
func newOverlayInputApp(t *testing.T) (*App, *ui.Tester, string) {
	t.Helper()
	dir := t.TempDir()
	note := filepath.Join(dir, "note.md")
	if err := os.WriteFile(note, []byte("# Heading\n\nBODY text for clicking\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(note)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	return a, tt, dir
}

// The always-mounted overlays must take no pointer where they draw nothing:
// with the tab preview card hidden, clicking the editor still moves the caret.
func TestEditorClickReachesTheEditorUnderHiddenOverlays(t *testing.T) {
	a, tt, _ := newOverlayInputApp(t)
	defer tt.Close()
	if a.tabs.preview.shown {
		t.Fatal("a tab preview card is open before the pointer reached a tab")
	}
	before := a.noteEditor().NavigationCommands().Caret()
	clickSource(t, a, tt, "BODY")
	if after := a.noteEditor().NavigationCommands().Caret(); after == before {
		t.Fatalf("the editor click did not reach the page: caret stayed at %d", before)
	}
}
