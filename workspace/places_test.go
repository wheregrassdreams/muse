package workspace

import (
	"fmt"
	"path/filepath"
	"testing"
)

type memoryPlaceRepository struct {
	places map[string][]Position
	live   map[string]bool
	saves  int
}

func newMemoryPlaceRepository() *memoryPlaceRepository {
	return &memoryPlaceRepository{places: make(map[string][]Position), live: make(map[string]bool)}
}

func (r *memoryPlaceRepository) Load(root string) ([]Position, error) {
	return append([]Position(nil), r.places[root]...), nil
}

func (r *memoryPlaceRepository) Save(root string, places []Position) error {
	r.saves++
	r.places[root] = append([]Position(nil), places...)
	return nil
}

func (r *memoryPlaceRepository) Exists(path string) bool { return r.live[path] }

func TestPlaceCacheKeepsOneEntryPerNoteAndBoundsItself(t *testing.T) {
	repository := newMemoryPlaceRepository()
	root := "/vault"
	cache := NewPlaceCache(repository, root)
	repository.live["/vault/a.md"] = true
	repository.live["/vault/b.md"] = true
	cache.Put(Position{Path: "/vault/a.md", Caret: 10})
	cache.Put(Position{Path: "/vault/b.md", Caret: 20})
	cache.Put(Position{Path: "/vault/a.md", Caret: 30})

	entries := cache.Entries()
	if len(entries) != 2 || entries[0].Path != "/vault/a.md" || entries[0].Caret != 30 || entries[1].Path != "/vault/b.md" {
		t.Fatalf("entries = %+v, want a at 30 then b", entries)
	}
	if place, ok := cache.Get("/vault/a.md"); !ok || place.Caret != 30 {
		t.Fatalf("get a = %+v %v", place, ok)
	}

	for i := 0; i < MaxPlaceEntries+20; i++ {
		path := fmt.Sprintf("/vault/%03d.md", i)
		repository.live[path] = true
		cache.Put(Position{Path: path, Caret: i + 1})
	}
	if got := len(cache.Entries()); got != MaxPlaceEntries {
		t.Fatalf("cache holds %d entries, want cap %d", got, MaxPlaceEntries)
	}
}

func TestPlaceCachePrunesDeletedAndZeroPlaces(t *testing.T) {
	repository := newMemoryPlaceRepository()
	cache := NewPlaceCache(repository, "/vault")
	repository.live["/vault/gone.md"] = true
	repository.live["/vault/live.md"] = true
	cache.Put(Position{Path: "/vault/gone.md", Caret: 5})
	cache.Put(Position{Path: "/vault/live.md", Caret: 6, Selection: TextRange{Start: 1, End: 6}})
	delete(repository.live, "/vault/gone.md")

	if err := cache.Save(); err != nil {
		t.Fatal(err)
	}
	saved := repository.places["/vault"]
	if len(saved) != 1 || saved[0].Path != "/vault/live.md" {
		t.Fatalf("saved = %+v, want only the live note", saved)
	}
	// A note left at its start forgets the older place instead of jumping
	// back to it on the next open.
	cache.Put(Position{Path: "/vault/live.md"})
	if entries := cache.Entries(); len(entries) != 0 {
		t.Fatalf("zero place left %+v", entries)
	}
}

func TestPlaceCacheLoadDropsMissingAndDuplicateEntries(t *testing.T) {
	repository := newMemoryPlaceRepository()
	repository.live["/vault/a.md"] = true
	repository.places["/vault"] = []Position{
		{Path: "/vault/a.md", Caret: 7},
		{Path: "/vault/a.md", Caret: 9},
		{Path: "/vault/missing.md", Caret: 3},
		{Path: "/vault/a.md"},
	}
	cache := NewPlaceCache(repository, "/vault")
	entries := cache.Entries()
	if len(entries) != 1 || entries[0].Path != "/vault/a.md" || entries[0].Caret != 7 {
		t.Fatalf("loaded = %+v, want one entry for a", entries)
	}
}

func TestPlaceCacheVaultsAreSeparate(t *testing.T) {
	repository := newMemoryPlaceRepository()
	repository.live["/one/a.md"] = true
	repository.live["/two/b.md"] = true
	one := NewPlaceCache(repository, "/one")
	two := NewPlaceCache(repository, "/two")
	one.Put(Position{Path: "/one/a.md", Caret: 1})
	two.Put(Position{Path: "/two/b.md", Caret: 2})
	if err := one.Save(); err != nil {
		t.Fatal(err)
	}
	if err := two.Save(); err != nil {
		t.Fatal(err)
	}
	if got := repository.places[filepath.Clean("/one")]; len(got) != 1 || got[0].Path != "/one/a.md" {
		t.Fatalf("first vault = %+v", got)
	}
	if got := repository.places[filepath.Clean("/two")]; len(got) != 1 || got[0].Path != "/two/b.md" {
		t.Fatalf("second vault = %+v", got)
	}
}
