package shell

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/application/library"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

// writeQueryFixture writes a vault with one query document. Alpha is the only
// note tagged work; the query document itself must never join a collection.
func writeQueryFixture(t *testing.T, root string) {
	t.Helper()
	for _, directory := range []string{"Projects", "Queries"} {
		if err := os.MkdirAll(filepath.Join(root, directory), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	notes := map[string]string{
		"Projects/Alpha.md": "---\ntype: project\ntags: [work]\ncreated: 2026-01-01\n---\n# Alpha\nAlpha body\n",
		"Projects/Beta.md":  "---\ntype: area\ntags: [home]\n---\n# Beta\nBeta body\n",
		"Queries/Work.md":   "---\ntype: query\nquery: tag:work\nsort: title\nlimit: 10\n---\n# Work\n",
	}
	for name, source := range notes {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestQueryDocumentBecomesACollection(t *testing.T) {
	root := t.TempDir()
	writeQueryFixture(t, root)
	app := newFileTreeTestApp(t, root)
	app.refreshLibrary()

	if len(app.library.snapshot.Queries) != 1 {
		t.Fatalf("queries = %#v, want one", app.library.snapshot.Queries)
	}
	query := app.library.snapshot.Queries[0]
	if query.Kind != library.Query || query.Label != "Work" || query.Query != "tag:work" || query.QueryError != "" {
		t.Fatalf("query collection = %#v", query)
	}
	if got := notePaths(app.library.snapshot.NotesFor(query.ID)); !reflect.DeepEqual(got, []string{"Projects/Alpha.md"}) {
		t.Fatalf("query results = %#v, want Alpha", got)
	}

	// A query document is not a note: it leaves All, the type groups and the
	// folder groups, while remaining openable from the tree.
	for _, id := range []string{library.IDAll, library.IDInbox, library.IDRecent, library.IDArchive} {
		for _, path := range notePaths(app.library.snapshot.NotesFor(id)) {
			if path == "Queries/Work.md" {
				t.Fatalf("query document joined %q", id)
			}
		}
	}
	if _, ok := app.library.snapshot.Collection("type:query"); ok {
		t.Fatal("query document created a type collection")
	}
	if _, ok := app.library.snapshot.Collection("folder:Queries"); ok {
		t.Fatal("query document created a folder collection")
	}

	// The row's label and icon come from the collection model, not a page.
	if got := app.collectionLabel(query); got != "Work" {
		t.Fatalf("collectionLabel(query) = %q, want Work", got)
	}
	if app.collectionIcon(query) == nil {
		t.Fatal("query collection has no icon")
	}

	app.selectCollection(query.ID)
	if app.library.activeCollection != query.ID {
		t.Fatalf("selecting a query chose %q", app.library.activeCollection)
	}
	// A query is not a folder: a new note made from its page belongs at the
	// vault root, exactly as it does from All notes.
	if got := app.activeDirectory(); got != app.root {
		t.Fatalf("activeDirectory(query) = %q, want the vault root %q", got, app.root)
	}
	// A rebuilt snapshot must keep a selected query: Collection() knows the
	// query collection, so the fallback to Recent/All does not run.
	app.library.ready = false
	app.refreshLibrary()
	if app.library.activeCollection != query.ID {
		t.Fatalf("a rebuilt library fell back from %q to %q", query.ID, app.library.activeCollection)
	}

	cards, count, _ := app.homeCardList()
	if count != 1 || len(cards) != 1 || cards[0].Title != "Alpha" {
		t.Fatalf("query home = %#v (%d cards), want Alpha", cards, count)
	}

	tester := ui.NewTester(app.renderSidebar, 320, 640)
	tester.Frame()
	if !tester.HasText(i18n.SidebarQueries()) {
		t.Fatalf("the sidebar has no queries section; texts=%v", tester.Texts())
	}
	if !tester.HasText("Work") {
		t.Fatalf("the query row is missing; texts=%v", tester.Texts())
	}
}

// notePaths is the fixture-side path projection; the library package has its
// own private helper.
func notePaths(notes []library.Note) []string {
	out := make([]string, 0, len(notes))
	for _, note := range notes {
		out = append(out, note.Path)
	}
	return out
}
