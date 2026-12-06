package nativeui

// The tree marks the document the window shows. A picture tab is a shown
// document, so its own row stays selected exactly as a note tab's does.

import (
	"path/filepath"
	"testing"
)

// TestAnImageTabKeepsItsSidebarRowSelected: the tree marks the shown document,
// and a picture is a shown document. Reading the selection from the note
// editor alone left the image's own row unmarked while its tab was active.
func TestAnImageTabKeepsItsSidebarRowSelected(t *testing.T) {
	dir := t.TempDir()
	writeImageTabPicture(t, dir, "photo.png")
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(filepath.Join(dir, "photo.png"))

	if got := a.selectedTreeNote(); got != "photo.png" {
		t.Fatalf("the tree selection is %q, want the open picture's row", got)
	}
}
