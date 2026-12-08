package nativeui

import (
	"path/filepath"
	"testing"

	"github.com/wheregrassdreams/tarn/internal/i18n"
	library "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/library"
)

// TestCollectionFaceForEveryKind pins the presentation table: every Kind has
// a label, a non-nil icon, and the sidebar/count policy the old switches
// encoded.
func TestCollectionFaceForEveryKind(t *testing.T) {
	app := &App{}
	cases := []struct {
		kind      library.Kind
		label     string
		inSidebar bool
		counted   bool
	}{
		{library.Inbox, i18n.CollectionInbox(), true, true},
		{library.All, i18n.CollectionAll(), true, true},
		{library.Recent, i18n.CollectionRecent(), true, false},
		{library.Archive, i18n.CollectionArchive(), true, false},
		{library.Folder, "Projects", false, false},
		{library.Type, "Project", true, false},
		{library.Query, "Work", true, false},
	}
	for _, tc := range cases {
		collection := library.Collection{
			Kind: tc.kind, Label: tc.label, Folder: "Projects",
			Notes: []int{0, 1, 2, 3},
		}
		face := collectionFaceFor(tc.kind)
		if got := app.collectionLabel(collection); got != tc.label {
			t.Errorf("Kind %d label = %q, want %q", tc.kind, got, tc.label)
		}
		if got := face.label(collection); got != tc.label {
			t.Errorf("Kind %d face label = %q, want %q", tc.kind, got, tc.label)
		}
		if icon := app.collectionIcon(collection); icon == nil {
			t.Errorf("Kind %d has no icon", tc.kind)
		}
		if face.inSidebar != tc.inSidebar {
			t.Errorf("Kind %d inSidebar = %v, want %v", tc.kind, face.inSidebar, tc.inSidebar)
		}
		if face.counted != tc.counted {
			t.Errorf("Kind %d counted = %v, want %v", tc.kind, face.counted, tc.counted)
		}
	}
}

// TestCollectionFaceUnknownKind pins the fallback: a Kind the table does not
// know still renders as a listed, uncounted folder row named by its label.
func TestCollectionFaceUnknownKind(t *testing.T) {
	app := &App{}
	collection := library.Collection{Kind: library.Kind(250), Label: "Custom", Folder: "Custom"}
	face := collectionFaceFor(collection.Kind)
	if !face.inSidebar || face.counted || face.folderScoped {
		t.Fatalf("unknown face = %#v", face)
	}
	if got := app.collectionLabel(collection); got != "Custom" {
		t.Fatalf("unknown label = %q, want Custom", got)
	}
	if app.collectionIcon(collection) == nil {
		t.Fatal("unknown Kind has no icon")
	}
}

// TestActiveDirectoryFollowsFolderFace pins that only a folder-scoped face
// sends a new note into a subdirectory; every other Kind keeps the vault root.
func TestActiveDirectoryFollowsFolderFace(t *testing.T) {
	cases := []struct {
		name   string
		kind   library.Kind
		folder string
		want   string
	}{
		{"folder", library.Folder, "Projects", filepath.Join("/vault", "Projects")},
		{"empty folder", library.Folder, "", "/vault"},
		{"query", library.Query, "", "/vault"},
		{"all", library.All, "", "/vault"},
		{"type", library.Type, "", "/vault"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := &App{root: "/vault"}
			app.activeCollection = "test"
			app.librarySnapshot = library.Snapshot{Collections: []library.Collection{{
				ID: "test", Kind: tc.kind, Folder: tc.folder,
			}}}
			if got := app.activeDirectory(); got != tc.want {
				t.Fatalf("activeDirectory() = %q, want %q", got, tc.want)
			}
		})
	}
}
