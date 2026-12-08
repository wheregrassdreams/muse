package nativeui

// The image page's chrome is the note page's chrome: its metadata line stands
// on the note's column and line, and its controls end on the document header's
// column. These are the integration checks; the imagedocument package pins the
// component and the control geometry.

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/wheregrassdreams/tarn/internal/i18n"
)

// TestImagePageChromeMatchesANotePage opens a note and a picture that both have
// two backlinks, then compares the two pages' chrome in the real window.
func TestImagePageChromeMatchesANotePage(t *testing.T) {
	root := t.TempDir()
	notePath := filepath.Join(root, "note.md")
	if err := os.WriteFile(notePath, []byte("---\ntype: project\n---\n# Note\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	picture := writeImageTabPicture(t, root, "pic.png")
	for _, name := range []string{"ref-one.md", "ref-two.md"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("![[pic.png]]\n\n[[note]]\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, tt, _ := runtimeFixtureAt(t, root, notePath)

	backlinks := i18n.PropertyBacklinkCount(2)
	noteBox, ok := tt.Find(backlinks)
	if !ok {
		t.Fatalf("the note page shows no %q; texts=%v", backlinks, tt.Texts())
	}
	lineStart, ok := tt.Find("project")
	if !ok {
		t.Fatalf("the note page shows no type label; texts=%v", tt.Texts())
	}
	more, ok := tt.Find(i18n.DocumentMore())
	if !ok {
		t.Fatalf("the note header shows no %q", i18n.DocumentMore())
	}
	headerRight := more.X + more.W

	a.openImageInTab(picture)
	for range 4 {
		tt.Frame()
	}
	mediaType, ok := tt.Find(i18n.MediaDocumentType())
	if !ok {
		t.Fatalf("the media page shows no type label; texts=%v", tt.Texts())
	}
	imageBox, ok := tt.Find(backlinks)
	if !ok {
		t.Fatalf("the media page shows no %q; texts=%v", backlinks, tt.Texts())
	}
	// Both pages start their line with their type on the page column, and
	// both counts keep the same row, type size and ink. The counts do not
	// share x once the media line has a type of its own; the type labels do.
	if math.Abs(float64(mediaType.X-lineStart.X)) > 0.5 || math.Abs(float64(mediaType.Y-lineStart.Y)) > 0.5 {
		t.Fatalf("the media line starts at %.1f,%.1f; the note line at %.1f,%.1f",
			mediaType.X, mediaType.Y, lineStart.X, lineStart.Y)
	}
	if imageBox.W != noteBox.W || imageBox.H != noteBox.H {
		t.Fatalf("the count is %.1f×%.1f on the media page and %.1f×%.1f on the note page",
			imageBox.W, imageBox.H, noteBox.W, noteBox.H)
	}
	if imageBox.Y != noteBox.Y {
		t.Fatalf("the media count sits at y=%.1f, the note count at y=%.1f", imageBox.Y, noteBox.Y)
	}

	// The page is a document, not a viewer: the view controls belong to the
	// overlay. The document header's own info control still ends on the same
	// column as the note's.
	if _, ok := tt.Find(i18n.ImageZoomIn()); ok {
		t.Fatal("the media page still shows a zoom-in control")
	}
	if _, ok := tt.Find(i18n.ImagePreviewTitle()); ok {
		t.Fatal("the media page still shows a fullscreen control")
	}
	mediaMore, ok := tt.Find(i18n.DocumentMore())
	if !ok {
		t.Fatalf("the media header shows no %q", i18n.DocumentMore())
	}
	if got := mediaMore.X + mediaMore.W; got != headerRight {
		t.Fatalf("the media header's controls end at %.1f, the note header's at %.1f", got, headerRight)
	}
}
