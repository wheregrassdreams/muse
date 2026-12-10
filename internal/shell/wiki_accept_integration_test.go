package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestWikiAcceptSurvivesTheFirstSaveAndLandsTheCaret is the report's defect
// through the real app: the fixture note has no frontmatter on disk, so the
// first save writes one — a system edit above the token — while the completion
// panel is open. Accepting must still write the link over the token and leave
// the caret on the link's line, not at the document's first stop.
func TestWikiAcceptSurvivesTheFirstSaveAndLandsTheCaret(t *testing.T) {
	root := filepath.Join(t.TempDir(), "vault")
	if err := os.CopyFS(root, os.DirFS("../../testdata/vault-fixture")); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "Home.md")
	a, tt, _ := runtimeFixtureAt(t, root, home)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.workspace.vaultSnapshot.Ready && len(a.workspace.vault.WikiSuggestions()) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	editor := a.noteEditor()
	editor.FocusCommands().Focus()
	navigation := editor.NavigationCommands()
	src := editor.Source()
	// The blank line the report used: between the search phrase and the
	// attachment gallery.
	at := strings.Index(src, "\n\n## Attachment gallery") + 1
	navigation.Select(at, at)
	tt.Frame()
	for _, ch := range []string{"[", "[", "J", "o", "u", "r"} {
		tt.Type(ch)
		tt.Frame()
	}
	// The managed timestamp flushes before the first autosave and writes the
	// metadata block the note did not have. It is a system edit above the
	// token: every offset the panel holds has just moved.
	expireAutosave(a)
	waitDocument(t, tt, func() bool {
		state := a.noteEditor().PersistenceState()
		return !state.IsSaving() && state.AutosaveDue.IsZero() && state.MetadataDue.IsZero()
	})
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	source := a.noteEditor().Source()
	link := strings.Index(source, "[[2026-11-12]]")
	if link < 0 {
		t.Fatalf("accept did not write the link: %q", source)
	}
	if strings.Contains(source, "[[Jour]]") {
		t.Fatalf("the typed token survived the accept: %q", source)
	}
	caret := navigation.Caret()
	if caret <= link || caret > link+len("[[2026-11-12") {
		t.Fatalf("caret %d is outside the link at %d: %q", caret, link, source)
	}
	x, y, ok := navigation.WindowPoint(caret)
	lx, ly, linkOK := navigation.WindowPoint(link)
	if !ok || !linkOK {
		t.Fatalf("caret or link has no window point: caret=%v link=%v", ok, linkOK)
	}
	if y < ly-1 {
		t.Fatalf("caret at (%v,%v) is above the link's line (%v,%v): the top of the page", x, y, lx, ly)
	}
	if want := strings.Index(source, "## Attachment gallery"); link > want && want > 0 {
		t.Fatalf("link at %d is past the heading it preceded (%d)", link, want)
	}
}
