package shell

import (
	"testing"

	"github.com/wheregrassdreams/tarn/internal/application/library"
	"github.com/wheregrassdreams/tarn/internal/shell/features/vaulthome"
)

// overviewApp is a bare application with a fixed library projection: enough
// for the overview's caches, which are pure functions of it.
func overviewApp(t *testing.T) *App {
	t.Helper()
	a := New()
	a.root = t.TempDir()
	a.library.snapshot = library.CollectionSnapshot{
		Notes: []library.Note{
			{Path: "a.md", Title: "Alpha", Body: "# Alpha\n\none"},
			{Path: "b.md", Title: "Beta", Body: "# Beta\n\ntwo alpha"},
			{Path: "c.md", Title: "Gamma", Body: "# Gamma\n\nthree"},
		},
		Collections: []library.Collection{{
			ID: library.IDAll, Kind: library.All, Notes: []int{0, 1, 2},
		}},
	}
	a.library.activeCollection = library.IDAll
	a.library.filesRevision, a.library.indexRevision = 7, 11
	a.home.mode = int(vaulthome.Grid)
	return a
}

// TestOverviewCardsAreCachedByRevision pins the frame's shortcut: the card
// slice is built once per (collection, revision, search, mode), not once per
// frame, and a search change rebuilds it.
func TestOverviewCardsAreCachedByRevision(t *testing.T) {
	a := overviewApp(t)
	cards, count, revision := a.homeCardList()
	if count != 3 || len(cards) != 3 {
		t.Fatalf("%d cards for %d notes", len(cards), count)
	}
	for i, card := range cards {
		if card.Variant != i {
			t.Fatalf("card %d has variant %d", i, card.Variant)
		}
	}
	again, count2, revision2 := a.homeCardList()
	if revision2 != revision || count2 != count {
		t.Fatalf("a second frame rebuilt the cards: revision %d then %d", revision, revision2)
	}
	if len(again) != len(cards) || &again[0] != &cards[0] {
		t.Fatal("the frame did not reuse the card slice")
	}

	a.home.search = "alpha"
	filtered, count3, revision3 := a.homeCardList()
	if revision3 == revision {
		t.Fatal("a search did not change the card revision")
	}
	if count3 != 2 || len(filtered) != 2 {
		t.Fatalf("search matched %d notes, want 2", count3)
	}
	if _, _, revision4 := a.homeCardList(); revision4 != revision3 {
		t.Fatal("the same search rebuilt the cards")
	}

	// A growing query narrows the previous result; a broken one starts from
	// the whole collection again.
	a.home.search = "alph"
	if _, count5, _ := a.homeCardList(); count5 != 2 {
		t.Fatalf("prefix %q matched %d notes, want 2", a.home.search, count5)
	}
	a.home.search = "alphab"
	if _, count6, _ := a.homeCardList(); count6 != 0 {
		t.Fatalf("prefix %q matched %d notes, want 0", a.home.search, count6)
	}

	// A new vault revision re-projects even with the same query.
	a.home.search = ""
	_, _, before := a.homeCardList()
	a.library.indexRevision++
	if _, _, after := a.homeCardList(); after == before {
		t.Fatal("a new index revision did not rebuild the cards")
	}
}

// TestOverviewSearchFilterIsCached checks the filtered-note cache the cards
// are projected from: the same query returns the same list, and a new query
// scans for itself.
func TestOverviewSearchFilterIsCached(t *testing.T) {
	a := overviewApp(t)
	a.home.search = "alpha"
	first := a.activeCollectionNotes()
	if len(first) != 2 {
		t.Fatalf("search matched %d notes, want 2", len(first))
	}
	if second := a.activeCollectionNotes(); len(second) != len(first) || &second[0] != &first[0] {
		t.Fatal("the same query rescanned the collection")
	}
	a.home.search = "three"
	third := a.activeCollectionNotes()
	if len(third) != 1 || third[0].Path != "c.md" {
		t.Fatalf("new query matched %+v", third)
	}
	a.home.search = "  ALPHA "
	if fourth := a.activeCollectionNotes(); len(fourth) != 2 {
		t.Fatalf("the query's case or padding changed the match: %+v", fourth)
	}
}
