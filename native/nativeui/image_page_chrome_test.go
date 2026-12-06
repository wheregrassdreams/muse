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

	"muse/locales"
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

	backlinks := locales.PropertyBacklinkCount(2)
	noteBox, ok := tt.Find(backlinks)
	if !ok {
		t.Fatalf("the note page shows no %q; texts=%v", backlinks, tt.Texts())
	}
	lineStart, ok := tt.Find("project")
	if !ok {
		t.Fatalf("the note page shows no type label; texts=%v", tt.Texts())
	}
	more, ok := tt.Find(locales.DocumentMore())
	if !ok {
		t.Fatalf("the note header shows no %q", locales.DocumentMore())
	}
	headerRight := more.X + more.W

	a.openImageInTab(picture)
	for range 4 {
		tt.Frame()
	}
	imageBox, ok := tt.Find(backlinks)
	if !ok {
		t.Fatalf("the image page shows no %q; texts=%v", backlinks, tt.Texts())
	}
	// A picture has no frontmatter type, so its line starts with the count;
	// the note's line starts with the type. Both start on the page column, and
	// the counts share a baseline.
	if math.Abs(float64(imageBox.X-lineStart.X)) > 0.5 || math.Abs(float64(imageBox.Y-noteBox.Y)) > 0.5 {
		t.Fatalf("the image line starts at %.1f,%.1f; the note line at %.1f,%.1f",
			imageBox.X, imageBox.Y, lineStart.X, noteBox.Y)
	}
	if imageBox.W != noteBox.W || imageBox.H != noteBox.H {
		t.Fatalf("the count is %.1f×%.1f on the image page and %.1f×%.1f on the note page",
			imageBox.W, imageBox.H, noteBox.W, noteBox.H)
	}

	fullscreen, ok := tt.Find(locales.ImagePreviewTitle())
	if !ok {
		t.Fatalf("the image page shows no fullscreen control; texts=%v", tt.Texts())
	}
	if got := fullscreen.X + fullscreen.W; got != headerRight {
		t.Fatalf("the controls end at %.1f, the note header's controls at %.1f", got, headerRight)
	}
}
