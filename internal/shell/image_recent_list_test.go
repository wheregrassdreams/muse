package shell

// The search pane's recent list is a list of documents, not of Markdown files.
// A picture the app opened is recorded and shown with the same row shape a
// note gets: its file name is the title and its type — "Image" — is the
// caption, with its own picture in the media slot once the store has it.

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	workspaceapp "github.com/wheregrassdreams/tarn/internal/core/workspace"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/platform"
)

func TestTheRecentListShowsAnOpenedPicture(t *testing.T) {
	config := t.TempDir()
	t.Setenv("TARN_CONFIG_DIR", config)
	dir := t.TempDir()
	picture := writeImageTabPicture(t, dir, "photo.png")
	note := filepath.Join(dir, "note.md")
	if err := os.WriteFile(note, []byte("# note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := New()
	a.setDependencies(Dependencies{
		RecentItems:     workspaceapp.NewRecentItems(platform.NewRecentStore(filepath.Join(config, "recent.json"))),
		ImageLocalFiles: platform.NewLocalImageFiles(),
	})
	a.setWorkspace(dir)
	a.openNoteInTab(note)
	a.openNoteInTab(picture)

	// The decision must be whole: the picture is recorded and the same recent
	// list shows it. It is not stored and then hidden.
	recorded := false
	for _, entry := range a.storage.recents.Entries() {
		recorded = recorded || entry.Path == picture
	}
	if !recorded {
		t.Fatal("opening the picture did not record it as recent")
	}
	var imageItem int = -1
	items := a.workspaceSearchRecentItems()
	for i, item := range items {
		if item.Path == picture {
			imageItem = i
		}
	}
	if imageItem < 0 {
		t.Fatalf("the recent list omitted the opened picture: %+v", items)
	}
	if got := items[imageItem].Title; got != "photo" {
		t.Fatalf("the picture's row title = %q, want photo (the file name without extension)", got)
	}

	// The pane draws that row: its title, and the caption that names what the
	// row is instead of a Markdown note.
	a.openWorkspaceSearch()
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("photo") {
		t.Fatalf("the recent list drew no row for the picture: %v", tt.Texts())
	}
	if !tt.HasText(i18n.SearchTypeImage()) {
		t.Fatalf("the picture's row has no image caption: %v", tt.Texts())
	}

	// The row also carries the picture in its media slot. The store decodes
	// off the frame path, so the ready bitmap arrives on a later frame.
	deadline := time.Now().Add(5 * time.Second)
	for items[imageItem].Thumbnail == nil {
		if time.Now().After(deadline) {
			t.Fatal("the recent picture never produced a media-slot thumbnail")
		}
		tt.Frame()
		time.Sleep(2 * time.Millisecond)
		items = a.workspaceSearchRecentItems()
		for i, item := range items {
			if item.Path == picture {
				imageItem = i
			}
		}
	}
	if items[imageItem].Thumbnail == nil {
		t.Fatal("the recent picture lost its thumbnail")
	}
}
