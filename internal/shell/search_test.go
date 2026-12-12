package shell

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/application/library"
	"github.com/wheregrassdreams/tarn/platform"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	vaultcatalog "github.com/wheregrassdreams/tarn/vault/files"
	vaultindex "github.com/wheregrassdreams/tarn/vault/index"
	workspaceapp "github.com/wheregrassdreams/tarn/workspace"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// TestWorkspaceSearchKeepsTheCaretFromTheShortcut is the pane's opening from
// the app's side: the shortcut opens it, the first painted frame has the query
// field focused and its hint gone, the first character lands in the query, and
// a frame in the middle of the open animation still has the field focused.
func TestWorkspaceSearchKeepsTheCaretFromTheShortcut(t *testing.T) {
	a := New()
	var ctx *ui.Context
	tt := ui.NewTester(func() {
		c := ui.Current()
		ctx = c
		a.View()
	}, 1200, 800)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyO)
	tt.Frame()
	if !a.features.workspaceSearch.IsOpen() {
		t.Fatal("the workspace search shortcut did not open the pane")
	}
	if !a.features.workspaceSearch.InputFocused(ctx) {
		t.Fatal("the pane opened without the query field's focus")
	}
	if _, hint := tt.Find(i18n.SearchFieldPlaceholder()); hint {
		t.Fatalf("the hint is painted over the focused field: %q", tt.Texts())
	}
	tt.Type("n")
	tt.Frame()
	if got := a.features.workspaceSearch.Query(); got != "n" {
		t.Fatalf("the first character did not reach the query: %q", got)
	}
	// The open is 180 ms; 40 ms in, the paint transform has moved but the
	// keyboard must still belong to the field.
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
	if !a.features.workspaceSearch.InputFocused(ctx) {
		t.Fatal("the open animation took the focus away from the query field")
	}
}

// TestSearchRowsAskTheThumbnailStoreOnlyForImages pins the pane's one store
// gate: a Markdown row is refused before the shared store is asked, an image
// row asks at the pane's own 40 DIP slot, and the answer arrives off the frame
// path. The pane builds its View only while it is on screen, so closing it
// stops these calls at the call site in renderOverlays.
func TestSearchRowsAskTheThumbnailStoreOnlyForImages(t *testing.T) {
	config := t.TempDir()
	t.Setenv("TARN_CONFIG_DIR", config)
	root := t.TempDir()
	home := filepath.Join(root, "Home.md")
	if err := os.WriteFile(home, []byte("# Home\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The picture lives outside the vault, so the sidebar's own 14 DIP lookup
	// cannot add to the store's counters: every request counted here is the
	// search pane's gate.
	picture := filepath.Join(t.TempDir(), "picture.png")
	writeSolidPNG(t, picture, color.RGBA{R: 220, G: 30, B: 30, A: 255})

	a := New()
	a.setDependencies(Dependencies{RecentItems: workspaceapp.NewRecentItems(platform.NewRecentStore(filepath.Join(config, "recent.json")))})
	a.storage.imageFiles = platform.NewLocalImageFiles()
	a.setWorkspace(root)
	if err := a.storage.recents.Add(home, false); err != nil {
		t.Fatal(err)
	}
	store := a.thumbnailStore()
	if store == nil {
		t.Fatal("the app has no thumbnail store")
	}
	a.openWorkspaceSearch()
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if got := store.Stats().Requests; got != 0 {
		t.Fatalf("the Markdown-only pane asked the thumbnail store %d times", got)
	}

	if bmp := a.searchThumbnail(home); bmp != nil {
		t.Fatal("a Markdown note produced a thumbnail")
	}
	if got := store.Stats().Requests; got != 0 {
		t.Fatalf("a Markdown row asked the store: %d requests", got)
	}
	if bmp := a.searchThumbnail(picture); bmp != nil {
		t.Fatal("an image row drew a picture before the store decoded one")
	}
	if got := store.Stats().Requests; got != 1 {
		t.Fatalf("an image row asked the store %d times, want 1", got)
	}
	deadline := time.Now().Add(5 * time.Second)
	for a.searchThumbnail(picture) == nil {
		if time.Now().After(deadline) {
			t.Fatal("the 40 DIP thumbnail never became ready")
		}
		time.Sleep(time.Millisecond)
	}
	// Asking never decoded on the frame path: the ready picture is drawn in
	// a later frame, not returned by the call that started the work.
	if ready := store.Stats().Ready; ready == 0 {
		t.Fatal("the store decoded no picture for the pane's slot")
	}
	// The pane is drawn while closing too, so the view is still built during
	// the fade; once Visible() is false nothing asks.
	a.features.workspaceSearch.ClosePanel()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.features.workspaceSearch.Visible() {
		t.Fatal("the pane is still on screen after its close")
	}
}

// writeSolidPNG writes one small picture for the store to decode.
func writeSolidPNG(t *testing.T, path string, fill color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 40; x++ {
			img.SetRGBA(x, y, fill)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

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

// Package shell contains shell integration coverage for Explorer's typed
// intents after they are composed with the vault and editor workflows. Pure
// selection, projection, drag rendering, and key-binding assertions live in
// workbench/features/explorer/filetree; this suite keeps only checks that
// cross the shell, filesystem, or editor boundary.

func configureFileTreeTestApp(t testing.TB, a *App, root string) {
	t.Helper()
	a.root = root
	fileOps := vaultcatalog.NewFileOperations(platform.NewVaultFileSystem(func(path string) error {
		return os.RemoveAll(path)
	}))
	store := platform.NewDocumentStore(filepath.Join(t.TempDir(), "recovery"))
	a.setDependencies(Dependencies{
		Documents: store, Recovery: store, History: store,
		FileOperations: fileOps, ImageLocalFiles: platform.NewLocalImageFiles(),
		NewVaultIndex: func(root string) (applicationvault.IndexPort, error) {
			source, err := platform.NewVaultIndexSource(root)
			if err != nil {
				return nil, err
			}
			return vaultindex.New(source), nil
		},
		NewVaultCatalog: func(root string) (applicationvault.CatalogPort, error) {
			source, err := platform.NewVaultIndexSource(root)
			if err != nil {
				return nil, err
			}
			return vaultcatalog.New(source), nil
		},
	})
	session, err := applicationvault.NewVaultSession(root, applicationvault.SessionDependencies{
		NewIndex: a.newVaultIndex, NewCatalog: a.newVaultCatalog,
		NewWatcher: func(string) (applicationvault.WatcherPort, error) { return nil, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !session.Snapshot().Ready && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !session.Snapshot().Ready {
		_ = session.Close()
		t.Fatal("vault test session did not initialize")
	}
	a.workspace.vault = session
	a.workspace.vaultSnapshot = session.Snapshot()
	t.Cleanup(func() { _ = session.Close() })
}

func newFileTreeTestApp(t testing.TB, root string) *App {
	t.Helper()
	a := New()
	configureFileTreeTestApp(t, a, root)
	return a
}

func TestNewFileToolbarCreatesAndOpens(t *testing.T) {
	dir := t.TempDir()
	a := New()
	configureFileTreeTestApp(t, a, dir)

	tt := ui.NewTester(a.View, 1200, 800)
	if err := tt.Click("新建文档"); err != nil {
		t.Fatalf("点击新建文件失败: %v", err)
	}

	created := filepath.Join(dir, "未命名.md")
	if _, err := os.Stat(created); err != nil {
		t.Fatalf("文件未创建: %v", err)
	}
	if a.documentPath() != created {
		t.Fatalf("新文件未自动打开: path=%q", a.documentPath())
	}
	properties := document.InspectProperties(a.documentSource()).Properties
	for _, key := range []string{"type", "tags", "aliases", "created_at", "updated_at"} {
		if _, ok := properties.Get(key); !ok {
			t.Fatalf("新文件缺少核心字段 %q: %q", key, a.documentSource())
		}
	}
	typeProperty, _ := properties.Get("type")
	createdAt, _ := properties.Get("created_at")
	updatedAt, _ := properties.Get("updated_at")
	if typeProperty.Text != "note" || createdAt.Text == "" || updatedAt.Text != "" {
		t.Fatalf("新文件核心字段初始值错误: %+v", properties.All())
	}

}

func clickTreeRow(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("tree item %q missing", label)
	}
	tt.ClickAt(r.X+4, r.Y+r.H/2)
}

func keyTestWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"alpha.md", "beta.md"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("# "+name+"\nline two\nline three"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "dest"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func rightClickTreeRow(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("tree item %q missing", label)
	}
	tt.RightClickAt(r.X+4, r.Y+r.H/2)
}
