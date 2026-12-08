package nativeui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
)

func TestChildrenShowsImagesButHidesOtherBinaryFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.md", "b.png", "c.json", "d.pdf"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, dir)
	got := a.children(dir)
	want := map[string]bool{
		filepath.Join(dir, "sub"):    true,
		filepath.Join(dir, "a.md"):   true,
		filepath.Join(dir, "b.png"):  true,
		filepath.Join(dir, "c.json"): true,
	}
	if len(got) != len(want) {
		t.Fatalf("children = %v", got)
	}
	for _, p := range got {
		if !want[p] {
			t.Errorf("unexpected child %q", p)
		}
	}
}

func TestCommonImagesAreVisibleButNotEditable(t *testing.T) {
	// The union the renderer draws: no format that used to be visible became
	// hidden, and the ones a drop now embeds are visible too.
	for _, ext := range []string{
		"png", "jpg", "jpeg", "gif", "bmp", "webp", "svg", "avif",
		"heic", "heif", "ico", "tif", "tiff",
	} {
		path := "image." + ext
		if !doctypes.IsImagePath(path) || !doctypes.IsVisibleWorkspacePath(path) {
			t.Errorf("%q should be shown in the file tree", path)
		}
		if doctypes.IsEditablePath(path) {
			t.Errorf("%q must not be opened as editor text", path)
		}
	}
	for _, ext := range []string{"pdf", "zip", "exe", "bin", "docx"} {
		if doctypes.IsVisibleWorkspacePath("payload." + ext) {
			t.Errorf("non-image binary %q should remain hidden", ext)
		}
	}
}

func TestOpenRejectsBinaryData(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fake.txt")
	if err := os.WriteFile(path, []byte{'a', 0, 'b'}, 0o644); err != nil {
		t.Fatal(err)
	}
	a := newAppWithDocumentPorts(t)
	a.loadDoc("keep")
	a.openPathNow(path)
	if a.documentSource() != "keep" {
		t.Fatalf("source = %q", a.documentSource())
	}
}

func TestOpenRejectsBinaryExtension(t *testing.T) {
	if doctypes.IsEditablePath("image.png") {
		t.Fatal("image extensions must never be editable text")
	}
}

func TestFileTreeImageClickOpensImageDocumentAndKeepsDirtyNote(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(path, []byte{0, 1, 2, 3}, 0o600); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(dir, "existing.md")
	if err := os.WriteFile(existing, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(existing)
	a.noteEditor().ReplaceUser("preserve me")
	noteTabID := a.workspaceState.ActiveTab
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("photo.png") {
		t.Fatalf("image missing from tree: %q", tt.Texts())
	}
	imageRow, ok := tt.Find("photo.png")
	if !ok {
		t.Fatal("image missing from tree")
	}
	tt.ClickAt(imageRow.X+4, imageRow.Y+imageRow.H/2)
	if !a.imageDocumentOpen() || a.imageDocumentPath() != path {
		t.Fatalf("image document open=%v path=%q, want %q", a.imageDocumentOpen(), a.imageDocumentPath(), path)
	}
	imageTabID, _, ok := a.tabForPath(path)
	if !ok || imageTabID == noteTabID {
		t.Fatalf("image opened in the note's tab: image=%q note=%q", imageTabID, noteTabID)
	}
	if a.imagePreviewOpen() {
		t.Fatal("opening image from file tree opened global preview")
	}
	if a.displayName() != "photo.png" || a.docPath() != "photo.png" {
		t.Fatalf("image title path=%q display=%q", a.docPath(), a.displayName())
	}
	// The dirty note keeps its own tab and its buffer: the image did not take
	// the text surface away.
	if _, ok := a.tabByID(noteTabID); !ok {
		t.Fatal("opening the image closed the note's tab")
	}
	a.activateTab(noteTabID)
	if a.documentPath() != existing || a.noteEditor().Source() != "preserve me" || !a.documentDirty() {
		t.Fatalf("opening image changed dirty editor document: path=%q source=%q dirty=%v", a.documentPath(), a.noteEditor().Source(), a.documentDirty())
	}
	a.activateTab(imageTabID)
	tt.Frame()
	if !tt.HasText("无法解码此图片格式") {
		t.Fatal("invalid image bytes were not handled by the image document")
	}
}
