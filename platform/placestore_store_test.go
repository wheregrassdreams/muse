package platform

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	workspaceapp "github.com/wheregrassdreams/tarn/workspace"
)

func TestStoreRoundTripsOneBoundedFilePerVault(t *testing.T) {
	cacheRoot := t.TempDir()
	store, err := NewPlaceStore(cacheRoot)
	if err != nil {
		t.Fatal(err)
	}
	rootA, rootB := t.TempDir(), t.TempDir()
	fileA := filepath.Join(rootA, "a.md")
	fileB := filepath.Join(rootB, "b.md")
	for _, file := range []string{fileA, fileB} {
		if err := os.WriteFile(file, []byte("note"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	places := []workspaceapp.Position{{
		Path: fileA, Caret: 12, Selection: workspaceapp.TextRange{Start: 8, End: 12},
		Scroll: 44, Horizontal: []workspaceapp.BlockScroll{{Offset: 2, X: 30}},
		Folds: []workspaceapp.TextRange{{Start: 0, End: 20}}, Mode: "visual",
	}}
	if err := store.Save(rootA, places); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(rootB, []workspaceapp.Position{{Path: fileB, Caret: 3}}); err != nil {
		t.Fatal(err)
	}
	if store.Path(rootA) == store.Path(rootB) {
		t.Fatal("two vault roots share a place file")
	}
	data, err := os.ReadFile(store.Path(rootA))
	if err != nil {
		t.Fatal(err)
	}
	var shape struct {
		Version int                     `json:"version"`
		Root    string                  `json:"root"`
		Entries []workspaceapp.Position `json:"entries"`
	}
	if err := json.Unmarshal(data, &shape); err != nil {
		t.Fatal(err)
	}
	if shape.Version != FormatVersion || shape.Root != filepath.Clean(rootA) {
		t.Fatalf("file header = version %d root %q", shape.Version, shape.Root)
	}
	if len(shape.Entries) != 1 || shape.Entries[0].Path != fileA || shape.Entries[0].Selection != places[0].Selection {
		t.Fatalf("file entries = %+v", shape.Entries)
	}

	loaded, err := store.Load(rootA)
	if err != nil || len(loaded) != 1 || loaded[0].Caret != 12 || loaded[0].Mode != "visual" {
		t.Fatalf("load = %+v, %v", loaded, err)
	}
	other, err := store.Load(rootB)
	if err != nil || len(other) != 1 || other[0].Path != fileB {
		t.Fatalf("second vault load = %+v, %v", other, err)
	}
}

func TestStoreIgnoresAnotherVersionOrRoot(t *testing.T) {
	store, err := NewPlaceStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.MkdirAll(store.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		`{"version": 99, "root": "` + root + `", "entries": [{"path": "/x", "caret": 1}]}`,
		`{"version": 1, "root": "/another/vault", "entries": [{"path": "/x", "caret": 1}]}`,
	} {
		if err := os.WriteFile(store.Path(root), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, err := store.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(loaded) != 0 {
			t.Fatalf("loaded %+v from %q", loaded, body)
		}
	}
}

func TestStoreSaveCapsEntries(t *testing.T) {
	store, err := NewPlaceStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	places := make([]workspaceapp.Position, 0, workspaceapp.MaxPlaceEntries+10)
	for i := 0; i < workspaceapp.MaxPlaceEntries+10; i++ {
		places = append(places, workspaceapp.Position{Path: filepath.Join(root, "note.md"), Caret: i})
	}
	if err := store.Save(root, places); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != workspaceapp.MaxPlaceEntries {
		t.Fatalf("stored %d entries, want cap %d", len(loaded), workspaceapp.MaxPlaceEntries)
	}
}
