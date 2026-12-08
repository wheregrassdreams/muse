package nativeui

// The media page is a document page, not a viewer. These are the integration
// checks: the registered type is reported, the page mounts the note's frame
// (column, chrome band, metadata line), the view controls are gone from the
// page and still work in the overlay, and the open properties sheet projects
// media facts instead of note fields.

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"muse/locales"
)

func TestMediaDocumentOpensAsMediaTypeAndSharesTheNoteFrame(t *testing.T) {
	root := t.TempDir()
	notePath := filepath.Join(root, "note.md")
	if err := os.WriteFile(notePath, []byte("---\ntype: project\n---\n# Note\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	picture := writeImageTabPicture(t, root, "pic.png")
	a, tt, _ := runtimeFixtureAt(t, root, notePath)

	noteType, ok := tt.Find("project")
	if !ok {
		t.Fatalf("the note page shows no type label; texts=%v", tt.Texts())
	}
	noteBack, ok := tt.Find(locales.ToolbarBack())
	if !ok {
		t.Fatalf("the note header shows no back control; texts=%v", tt.Texts())
	}

	a.openImageInTab(picture)
	for range 4 {
		tt.Frame()
	}
	if got := a.documentTypeID(); got != "media" {
		t.Fatalf("the open document's type = %q, want media", got)
	}
	if got := a.propertiesPanel.ViewModel().DocumentType; got != locales.MediaDocumentType() {
		t.Fatalf("metadata type = %q, want %q", got, locales.MediaDocumentType())
	}

	mediaType, ok := tt.Find(locales.MediaDocumentType())
	if !ok {
		t.Fatalf("the media page shows no type label; texts=%v", tt.Texts())
	}
	mediaBack, ok := tt.Find(locales.ToolbarBack())
	if !ok {
		t.Fatalf("the media header shows no back control; texts=%v", tt.Texts())
	}
	// The page column and the metadata line are one implementation: the two
	// type labels stand on one x and one y, and the two chrome rows on one y.
	if math.Abs(float64(mediaType.X-noteType.X)) > 0.5 || math.Abs(float64(mediaType.Y-noteType.Y)) > 0.5 {
		t.Fatalf("the media line starts at %.1f,%.1f; the note line at %.1f,%.1f",
			mediaType.X, mediaType.Y, noteType.X, noteType.Y)
	}
	if math.Abs(float64(mediaBack.Y-noteBack.Y)) > 0.5 {
		t.Fatalf("the media chrome band starts at %.1f, the note's at %.1f", mediaBack.Y, noteBack.Y)
	}
	if math.Abs(float64(mediaBack.X-noteBack.X)) > 0.5 {
		t.Fatalf("the media chrome band starts at x=%.1f, the note's at x=%.1f", mediaBack.X, noteBack.X)
	}
}

func TestMediaPageHasNoViewControlsAndTheOverlayKeepsThem(t *testing.T) {
	root := t.TempDir()
	notePath := filepath.Join(root, "note.md")
	if err := os.WriteFile(notePath, []byte("# Note\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	picture := writeImageTabPicture(t, root, "pic.png")
	a, tt, _ := runtimeFixtureAt(t, root, notePath)

	a.openImageInTab(picture)
	for range 4 {
		tt.Frame()
	}
	for _, label := range []string{
		locales.ImageZoomOut(), locales.ImageZoomIn(),
		locales.ImageFitWindow(), locales.ImagePreviewTitle(),
	} {
		if tt.HasText(label) {
			t.Fatalf("the media page still shows the %q control", label)
		}
	}

	if _, ok := tt.Find(locales.ImageOpenPreview()); !ok {
		t.Fatalf("the media page shows no picture; texts=%v", tt.Texts())
	}
	if err := tt.Click(locales.ImageOpenPreview()); err != nil {
		t.Fatalf("click the picture: %v", err)
	}
	for range 3 {
		tt.Frame()
	}
	if !a.imagePreviewOpen() {
		t.Fatal("clicking the picture did not open the preview overlay")
	}
	for _, label := range []string{
		locales.ImageZoomOut(), locales.ImageZoomIn(),
		locales.ImageFitWindow(), locales.ImageClosePreview(),
	} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("the overlay is missing the %q control; texts=%v", label, tt.Texts())
		}
	}
	if err := tt.Click(locales.ImageFitWindow()); err != nil {
		t.Fatalf("fit on the overlay: %v", err)
	}
	tt.Frame()
	// The picture remains the page's own content after the overlay closes.
	if err := tt.Click(locales.ImageClosePreview()); err != nil {
		t.Fatalf("close the overlay: %v", err)
	}
	tt.Frame()
	if a.imagePreviewOpen() {
		t.Fatal("the overlay did not close")
	}
	if _, ok := tt.Find(locales.ImageOpenPreview()); !ok {
		t.Fatal("the media page lost its picture after the overlay closed")
	}
}

func TestMediaPropertiesShowMediaNotNoteFields(t *testing.T) {
	root := t.TempDir()
	notePath := filepath.Join(root, "note.md")
	note := "---\ntype: project\ntags: [design]\naliases: [Atlas]\nstatus: draft\n---\n# Note\n\nbody\n"
	if err := os.WriteFile(notePath, []byte(note), 0o644); err != nil {
		t.Fatal(err)
	}
	picture := writeImageTabPicture(t, root, "pic.png")
	a, tt, _ := runtimeFixtureAt(t, root, notePath)
	a.propertiesPanel.Open()
	// The sheet slides in the panel's own way, so the clock moves past the
	// motion before the tree is read.
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if !tt.HasText(locales.PropertyTagsFieldLabel()) {
		t.Fatalf("the note sheet lost its tags field; texts=%v", tt.Texts())
	}

	a.openImageInTab(picture)
	for range 4 {
		tt.Frame()
	}
	model := a.propertiesPanel.ViewModel()
	if !model.Media || model.Title != locales.MediaDocumentType() {
		t.Fatalf("media panel model = media=%v title=%q", model.Media, model.Title)
	}
	for _, label := range []string{
		locales.PropertyFileName(), locales.PropertyDimensions(), locales.PropertyFormat(),
		locales.PropertyFileSize(), locales.PropertyCreationDate(), locales.PropertyPath(),
	} {
		if !tt.HasText(label) {
			t.Errorf("the media sheet is missing %q; texts=%v", label, tt.Texts())
		}
	}
	for _, label := range []string{
		locales.PropertyTagsFieldLabel(), locales.PropertyAliasesFieldLabel(),
		locales.PropertyStatusFieldLabel(), locales.PropertyEditType(),
	} {
		if tt.HasText(label) {
			t.Errorf("the media sheet still shows the note control %q", label)
		}
	}

	// Switching back re-projects the same open sheet, and the panel stays
	// open across the switch.
	if !a.propertiesPanel.IsOpen() {
		t.Fatal("the media projection closed the properties sheet")
	}
	a.requestOpen(notePath)
	for range 3 {
		tt.Frame()
	}
	if !a.propertiesPanel.IsOpen() {
		t.Fatal("returning to the note closed the properties sheet")
	}
	if !tt.HasText(locales.PropertyTagsFieldLabel()) {
		t.Fatalf("the note sheet did not return; texts=%v", tt.Texts())
	}
	if got := a.propertiesPanel.ViewModel().Media; got {
		t.Fatal("the note projection is still marked media")
	}
}
