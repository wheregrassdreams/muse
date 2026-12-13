package shell

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/platform"
	vaulticons "github.com/wheregrassdreams/tarn/vault/iconpreferences"
	vaultmigration "github.com/wheregrassdreams/tarn/vault/migration"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// TestSidebarMoveToMovesTheOpenNote: choosing the row menu's Move To entry is
// the same intent a drop emits, so the host moves the file through
// moveTreeEntries and the open document, the tree's selection and the rows
// follow the moved path.
func TestSidebarMoveToMovesTheOpenNote(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "note.md")
	if err := os.WriteFile(source, []byte("# note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(root, "Archive")
	if err := os.Mkdir(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, root)
	a.applyOpen(source, "# note\n")

	tt := ui.NewTester(func() { a.renderSidebar(nil) }, 320, 640)
	tt.Frame()
	if err := tt.RightClick("note"); err != nil {
		t.Fatalf("right click the note row: %v; texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(i18n.CommonMoveTo(), "Archive"); err != nil {
		t.Fatalf("choose Archive: %v; menu=%v", err, tt.Menu())
	}
	tt.Frame()

	moved := filepath.Join(destination, "note.md")
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Fatalf("the note stayed at %q (stat err=%v)", source, err)
	}
	if _, err := os.Stat(moved); err != nil {
		t.Fatalf("the note did not reach %q: %v", moved, err)
	}
	if a.documentPath() != moved {
		t.Fatalf("the open document is %q, want %q", a.documentPath(), moved)
	}
	if filepath.Clean(a.sidebar.selectedPath) != moved {
		t.Fatalf("the tree selection is %q, want %q", a.sidebar.selectedPath, moved)
	}
}

// TestMoveVaultFoldersListsDirectoriesInTreeOrder: the menu is built from the
// catalog only when it opens, and reads like the tree: folders only, depth
// first, names compared without case.
func TestMoveVaultFoldersListsDirectoriesInTreeOrder(t *testing.T) {
	root := t.TempDir()
	for _, directory := range []string{"alpha/Nested", "Beta", "Zeta", "node_modules"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(directory)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "alpha", "note.md"), []byte("# note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, root)
	want := []string{"alpha", "alpha/Nested", "Beta", "Zeta"}
	if got := a.moveVaultFolders(); !reflect.DeepEqual(got, want) {
		t.Fatalf("folders = %q, want %q", got, want)
	}
}

// TestSidebarMoveToMovesAFolderAndKeepsItsExpansion: a folder goes where a
// drop would put it, and the expansion state follows it rather than staying
// behind at the old path.
func TestSidebarMoveToMovesAFolderAndKeepsItsExpansion(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "MoveMe")
	if err := os.MkdirAll(filepath.Join(source, "Child"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "Child", "note.md"), []byte("# note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(root, "Archive")
	if err := os.Mkdir(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, root)
	a.features.fileTree.SetExpanded(source, true)

	tt := ui.NewTester(func() { a.renderSidebar(nil) }, 320, 640)
	tt.Frame()
	if err := tt.RightClick("MoveMe"); err != nil {
		t.Fatalf("right click the folder row: %v; texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(i18n.CommonMoveTo(), "Archive"); err != nil {
		t.Fatalf("choose Archive: %v; menu=%v", err, tt.Menu())
	}
	tt.Frame()

	moved := filepath.Join(destination, "MoveMe")
	if _, err := os.Stat(filepath.Join(moved, "Child", "note.md")); err != nil {
		t.Fatalf("the folder did not reach %q: %v", moved, err)
	}
	if !a.features.fileTree.IsExpanded(moved) {
		t.Fatalf("the moved folder is not expanded at %q", moved)
	}
	if a.features.fileTree.IsExpanded(source) {
		t.Fatalf("the expansion stayed at the old path %q", source)
	}
}

// writeTypeNote writes a root note whose frontmatter names typ.
func writeTypeNote(t *testing.T, root, name, typ string) {
	t.Helper()
	body := "---\ntype: " + typ + "\n---\n# " + name + "\n"
	if err := os.WriteFile(filepath.Join(root, name+".md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestSidebarTypeLabelsShowChineseIntact: the types section lists the
// frontmatter value as written; a Chinese type must not arrive as the head of
// its first rune followed by replacement characters.
func TestSidebarTypeLabelsShowChineseIntact(t *testing.T) {
	root := t.TempDir()
	writeTypeNote(t, root, "record", "记录")
	writeTypeNote(t, root, "stats", "统计")

	a := newFileTreeTestApp(t, root)
	a.setWorkspace(root)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()

	for _, want := range []string{"记录", "统计"} {
		if !tt.HasText(want) {
			t.Fatalf("sidebar type %q missing; texts = %q", want, tt.Texts())
		}
	}
	for _, text := range tt.Texts() {
		if !utf8.ValidString(text) || strings.ContainsRune(text, '\uFFFD') {
			t.Fatalf("sidebar text %q is not intact UTF-8", text)
		}
	}
}

// TestLongChineseTypeLabelTruncatesWithoutReplacementCharacters: a type wider
// than the row is clipped by the toolkit's rune-safe ellipsis, never by a
// byte slice that could split a rune.
func TestLongChineseTypeLabelTruncatesWithoutReplacementCharacters(t *testing.T) {
	const typ = "项目计划记录与统计报告汇编归档资料长期保存"
	root := t.TempDir()
	writeTypeNote(t, root, "plan", typ)

	a := newFileTreeTestApp(t, root)
	a.setWorkspace(root)
	tt := ui.NewTester(a.View, 900, 800)
	tt.Frame()

	if !tt.HasText(typ) {
		t.Fatalf("long type label missing; texts = %q", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if !utf8.ValidString(text) || strings.ContainsRune(text, '\uFFFD') {
			t.Fatalf("sidebar text %q is not intact UTF-8", text)
		}
	}
	rect, ok := tt.Find(typ)
	if !ok {
		t.Fatalf("long type row missing; texts = %q", tt.Texts())
	}
	// A 22-rune label cannot lay out its full width inside the panel, so the
	// row must have clipped it rather than grown past the sidebar.
	if natural := float32(utf8.RuneCountInString(typ)) * 13; rect.W >= natural {
		t.Fatalf("label box is %.1f wide, want it clipped below its natural %.1f", rect.W, natural)
	}
	if rect.X+rect.W > a.sidebarState(nil).Width {
		t.Fatalf("label ends at %.1f, past the sidebar's width %.0f", rect.X+rect.W, a.sidebarState(nil).Width)
	}
}

// writeTypedNote writes a root note whose frontmatter names typ.
func writeTypedNote(t *testing.T, root, name, typ string) string {
	t.Helper()
	full := filepath.Join(root, name+".md")
	body := "---\ntype: " + typ + "\n---\n# " + name + "\n"
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return full
}

// typeDisplayFixture is a vault of two "project" notes and one "area" note,
// with a type-row registry over a throwaway icon-store cache directory.
func typeDisplayFixture(t *testing.T) (app *App, tester *ui.Tester, cacheDir string) {
	t.Helper()
	root := t.TempDir()
	writeTypedNote(t, root, "roadmap", "project")
	writeTypedNote(t, root, "retro", "project")
	writeTypedNote(t, root, "plan", "area")
	cacheDir = t.TempDir()
	store, err := platform.NewNavIconStore(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	app = newFileTreeTestApp(t, root)
	app.wireNavIcons(store)
	app.setWorkspace(root)
	tester = ui.NewTester(app.View, 1200, 800)
	tester.Frame()
	if !tester.HasText("Project") {
		t.Fatalf("type row missing; texts=%q", tester.Texts())
	}
	return app, tester, cacheDir
}

// openTypeIconPicker clicks through a type row's menu to the icon picker and
// waits for its catalog search to finish.
func openTypeIconPicker(t *testing.T, app *App, tester *ui.Tester, row string) {
	t.Helper()
	rightClickTreeRow(t, tester, row)
	if err := tester.ChooseMenuItem(i18n.SidebarTypeChangeIcon()); err != nil {
		t.Fatalf("open the type icon picker: %v", err)
	}
	for i := 0; i < 100; i++ {
		tester.Frame()
		if !app.surfaces.navIconPicker.Snapshot().Loading {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("the icon picker never finished its catalog search")
}

// sidebarIconPixels is the 14px icon slot of a row, grabbed from the window:
// a navigation row sets its icon in from the row's left edge by its padding.
func sidebarIconPixels(img *image.RGBA, row ui.Rect) []byte {
	left := int(row.X) + 8
	top := int(row.Y + (row.H-14)/2)
	var out []byte
	for y := top; y < top+14; y++ {
		for x := left; x < left+14; x++ {
			if x < 0 || y < 0 || x >= img.Bounds().Dx() || y >= img.Bounds().Dy() {
				continue
			}
			r, g, b, _ := img.At(x, y).RGBA()
			out = append(out, byte(r>>8), byte(g>>8), byte(b>>8))
		}
	}
	return out
}

// typeIconInk frames, parks the pointer away from the rows and returns the
// type row's icon slot as drawn.
func typeIconInk(tester *ui.Tester, label string) []byte {
	tester.MoveTo(ui.Point{X: 1100, Y: 700})
	tester.Frame()
	row, ok := tester.Find(label)
	if !ok {
		return nil
	}
	return sidebarIconPixels(tester.Image(), row)
}

// TestTypeRowIconChoiceRepaintsAndSurvivesARestart: a type's icon is a
// display choice in the icon store's type namespace; the picker writes it,
// the row draws it, and a fresh store over the same cache reads it back.
func TestTypeRowIconChoiceRepaintsAndSurvivesARestart(t *testing.T) {
	app, tester, cacheDir := typeDisplayFixture(t)
	before := typeIconInk(tester, "Project")
	if len(before) == 0 {
		t.Fatal("the type row has no icon slot")
	}

	openTypeIconPicker(t, app, tester, "Project")
	snapshot := app.surfaces.navIconPicker.Snapshot()
	if snapshot.Path != "type:project" || snapshot.Title != "Project" {
		t.Fatalf("picker edits %q (%q), want the type's own store key and label", snapshot.Path, snapshot.Title)
	}
	if err := tester.Click(i18n.IconPickerSearch()); err != nil {
		t.Fatalf("focus the icon search: %v", err)
	}
	tester.Type("bookmark")
	var option string
	for i := 0; i < 100; i++ {
		tester.Frame()
		if current := app.surfaces.navIconPicker.Snapshot(); !current.Loading {
			for _, result := range current.Results {
				if result.ID == "bookmark" {
					option = result.Label
				}
			}
			break
		}
		time.Sleep(time.Millisecond)
	}
	if option == "" {
		t.Fatalf("the picker has no bookmark option: results=%d", len(app.surfaces.navIconPicker.Snapshot().Results))
	}
	if err := tester.Click(option); err != nil {
		t.Fatalf("choose the bookmark icon: %v", err)
	}
	if got := app.renameState.display.iconID("type:project"); got != "bookmark" {
		t.Fatalf("stored type icon = %q, want bookmark", got)
	}
	collection, found := app.library.snapshot.Collection("type:project")
	if !found {
		t.Fatal("the project type left the library")
	}
	if icon, _ := componenticons.Lookup("bookmark"); app.typeRowIcon(collection) != icon {
		t.Fatal("the type row does not resolve the chosen icon")
	}

	chosen := typeIconInk(tester, "Project")
	if bytes.Equal(before, chosen) {
		t.Fatal("the type row still draws its default icon after the choice")
	}

	// A frame redraws the same choice, and a fresh store over the same cache
	// directory stands for a restart.
	if redraw := typeIconInk(tester, "Project"); !bytes.Equal(chosen, redraw) {
		t.Fatal("the chosen icon did not survive a re-render")
	}
	restarted, err := platform.NewNavIconStore(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	app.wireNavIcons(restarted)
	if got := app.renameState.display.iconID("type:project"); got != "bookmark" {
		t.Fatalf("the restarted store read type icon %q, want bookmark", got)
	}
	if afterRestart := typeIconInk(tester, "Project"); !bytes.Equal(chosen, afterRestart) {
		t.Fatal("the chosen icon did not survive the store round-trip")
	}
}

// TestTypeRowRenameChangesTheLabelNotTheType: the display label is the
// registry's, the collection keeps its frontmatter ID, and no note is written.
func TestTypeRowRenameChangesTheLabelNotTheType(t *testing.T) {
	app, tester, _ := typeDisplayFixture(t)
	notes := []string{
		filepath.Join(app.root, "roadmap.md"),
		filepath.Join(app.root, "retro.md"),
	}
	sources := make([][]byte, len(notes))
	for i, note := range notes {
		data, err := os.ReadFile(note)
		if err != nil {
			t.Fatal(err)
		}
		sources[i] = data
	}

	rightClickTreeRow(t, tester, "Project")
	if err := tester.ChooseMenuItem(i18n.SidebarTypeRename()); err != nil {
		t.Fatalf("start the rename: %v", err)
	}
	field, ok := tester.AccessNamed(i18n.SidebarTypeRename())
	if !ok || field.Value != "Project" || !field.Focused {
		t.Fatalf("rename field = %+v (present=%v), want the row's own label focused", field, ok)
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("Bets")
	tester.Key(0, ui.KeyEnter)
	tester.Frame()

	if !tester.HasText("Bets") || tester.HasText("Project") {
		t.Fatalf("the row did not take the new label; texts=%q", tester.Texts())
	}
	if got := app.renameState.display.label("type:project"); got != "Bets" {
		t.Fatalf("stored display label = %q, want Bets", got)
	}
	collection, found := app.library.snapshot.Collection("type:project")
	if !found || len(collection.Notes) != 2 {
		t.Fatalf("the type collection changed: %+v (found=%v)", collection, found)
	}
	for i, note := range notes {
		data, err := os.ReadFile(note)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, sources[i]) {
			t.Fatalf("renaming wrote note %q: %q", filepath.Base(note), data)
		}
	}

	// Selecting the renamed row still filters by the frontmatter value.
	if err := tester.Click("Bets"); err != nil {
		t.Fatalf("select the renamed row: %v", err)
	}
	if app.library.activeCollection != "type:project" {
		t.Fatalf("the renamed row selects %q, want type:project", app.library.activeCollection)
	}
	if got := app.library.snapshot.NotesFor(app.library.activeCollection); len(got) != 2 {
		t.Fatalf("the selected type holds %d notes, want its two project notes", len(got))
	}
}

// TestTypeRowRenameEscAndEmptyRevert: Escape drops the draft, and submitting
// an empty name drops the override so the row shows the type again.
func TestTypeRowRenameEscAndEmptyRevert(t *testing.T) {
	app, tester, _ := typeDisplayFixture(t)

	rightClickTreeRow(t, tester, "Project")
	if err := tester.ChooseMenuItem(i18n.SidebarTypeRename()); err != nil {
		t.Fatalf("start the rename: %v", err)
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("Nope")
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if tester.HasText("Nope") || !tester.HasText("Project") {
		t.Fatalf("Escape left the draft or hid the label; texts=%q", tester.Texts())
	}
	if got := app.renameState.display.label("type:project"); got != "" {
		t.Fatalf("Escape stored a display label: %q", got)
	}

	rightClickTreeRow(t, tester, "Project")
	if err := tester.ChooseMenuItem(i18n.SidebarTypeRename()); err != nil {
		t.Fatalf("start the rename again: %v", err)
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Key(0, ui.KeyBackspace)
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if !tester.HasText("Project") {
		t.Fatalf("an empty rename did not revert to the type's label; texts=%q", tester.Texts())
	}
	if got := app.renameState.display.label("type:project"); got != "" {
		t.Fatalf("an empty rename stored a display label: %q", got)
	}
}

// TestRenamedTypeShowsItsLabelOnItsHomePage: the type's own page header reads
// the same registry label as its sidebar row, so a rename names the type the
// same way wherever the reader meets it; dropping the override restores the
// library's label on both.
func TestRenamedTypeShowsItsLabelOnItsHomePage(t *testing.T) {
	app, tester, _ := typeDisplayFixture(t)
	if err := app.renameState.display.setLabel("type:project", "Bets"); err != nil {
		t.Fatalf("store the display label: %v", err)
	}
	app.selectCollection("type:project")
	tester.Frame()
	if _, ok := tester.Find("Bets"); !ok {
		t.Fatalf("the sidebar row lost the renamed type; texts=%q", tester.Texts())
	}
	if tester.HasText("Project") {
		t.Fatalf("the sidebar still shows the library label beside the rename; texts=%q", tester.Texts())
	}

	home := ui.NewTester(func() { app.renderCollectionHome(ui.Rect{W: 900 - 2*homePageMargin}) }, 900, 700)
	home.Frame()
	if _, ok := home.Find("Bets"); !ok {
		t.Fatalf("the type's own page header still says Project; texts=%q", home.Texts())
	}
	if home.HasText("Project") {
		t.Fatalf("the type's own page kept the library label; texts=%q", home.Texts())
	}

	// Dropping the override falls back to the library label, in both places.
	if err := app.renameState.display.clearLabel("type:project"); err != nil {
		t.Fatalf("clear the display label: %v", err)
	}
	tester.Frame()
	if _, ok := tester.Find("Project"); !ok {
		t.Fatalf("the sidebar did not fall back to the library label; texts=%q", tester.Texts())
	}
	if tester.HasText("Bets") {
		t.Fatalf("the sidebar kept the cleared label; texts=%q", tester.Texts())
	}
	home = ui.NewTester(func() { app.renderCollectionHome(ui.Rect{W: 900 - 2*homePageMargin}) }, 900, 700)
	home.Frame()
	if _, ok := home.Find("Project"); !ok {
		t.Fatalf("the page header did not fall back to the library label; texts=%q", home.Texts())
	}
	if home.HasText("Bets") {
		t.Fatalf("the page header kept the cleared label; texts=%q", home.Texts())
	}
}

// TestSidebarTreeRowsCountDirectChildren: a folder's number is what sits
// directly inside it — notes and subfolders — rather than its whole subtree,
// and a file row carries none. The count follows the tree's own visibility
// rule, so hidden and unsupported files do not inflate it.
func TestSidebarTreeRowsCountDirectChildren(t *testing.T) {
	root := t.TempDir()
	write := func(relative, body string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Top.md", "# top\n")
	write("Projects/One.md", "# one\n")
	write("Projects/Two.md", "# two\n")
	write("Projects/Nested/Deep.md", "# deep\n")
	write("Projects/.hidden.md", "# hidden\n")
	write("Projects/archive.zip", "not a note\n")
	write("Filtered/.hidden.md", "# hidden\n")
	write("Filtered/archive.zip", "not a note\n")
	a := newFileTreeTestApp(t, root)

	counts := func() map[string]int {
		t.Helper()
		out := map[string]int{}
		for _, row := range a.sidebarTreeRows("") {
			out[row.Path] = row.Count
			if !row.Directory && row.Count != 0 {
				t.Fatalf("the file row %q carries a count: %d", row.Path, row.Count)
			}
		}
		return out
	}

	rows := counts()
	if got, want := rows["Projects"], 3; got != want {
		t.Fatalf("Projects shows %d, want its two notes and one subfolder (%d)", got, want)
	}
	if got := rows["Top.md"]; got != 0 {
		t.Fatalf("the top-level note shows %d, want no count", got)
	}
	if got, ok := rows["Filtered"]; !ok || got != 0 {
		t.Fatalf("a folder of hidden and unsupported files shows %d (present=%v), want 0", got, ok)
	}

	// The subfolder's own note belongs to it, not to the folder above.
	a.features.fileTree.SetExpanded(filepath.Join(root, "Projects"), true)
	rows = counts()
	if got, want := rows["Projects/Nested"], 1; got != want {
		t.Fatalf("Nested shows %d, want %d", got, want)
	}
}

// ---- Display projection ----

// TestTypeDisplaySharesTheIconStore: a type's icon and its display label are
// entries of one per-vault map, keyed apart, so one save carries both and a
// fresh store reads them back.
func TestTypeDisplaySharesTheIconStore(t *testing.T) {
	cacheDir := t.TempDir()
	vault := t.TempDir()
	repository, err := platform.NewNavIconStore(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	store, err := vaulticons.NewIconPreferences(repository)
	if err != nil {
		t.Fatal(err)
	}
	root := func() string { return vault }
	display := newTypeDisplay(store, root)

	// The picker writes a type's icon under the collection ID itself.
	if err := store.Set(vault, "type:project", "bookmark"); err != nil {
		t.Fatal(err)
	}
	if got := display.iconID("type:project"); got != "bookmark" {
		t.Fatalf("type icon = %q, want the picker's bookmark", got)
	}
	if err := display.setLabel("type:project", "  Bets  "); err != nil {
		t.Fatal(err)
	}
	if got := display.label("type:project"); got != "Bets" {
		t.Fatalf("display label = %q, want the trimmed draft", got)
	}

	// A store built over the same cache, as a restart does, sees both.
	restarted, err := platform.NewNavIconStore(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	reloadedStore, err := vaulticons.NewIconPreferences(restarted)
	if err != nil {
		t.Fatal(err)
	}
	reloaded := newTypeDisplay(reloadedStore, root)
	if got := reloaded.iconID("type:project"); got != "bookmark" {
		t.Fatalf("reloaded type icon = %q, want bookmark", got)
	}
	if got := reloaded.label("type:project"); got != "Bets" {
		t.Fatalf("reloaded display label = %q, want Bets", got)
	}

	// Dropping the label leaves the icon alone.
	if err := display.clearLabel("type:project"); err != nil {
		t.Fatal(err)
	}
	if got := display.label("type:project"); got != "" {
		t.Fatalf("cleared display label = %q, want none", got)
	}
	if got := display.iconID("type:project"); got != "bookmark" {
		t.Fatalf("clearing the label dropped the icon: %q", got)
	}
}

// ---- Rename everywhere ----

const typeRenameProjectNote = "---\n" +
	"type: Project\n" +
	"status: active\n" +
	"# the comment belongs to the author, not the rename\n" +
	"tags: [work, 2026]\n" +
	"---\n" +
	"# %s\n" +
	"\n" +
	"A body line that says type: Project and must stay byte-identical.\n"

// typeRenameFixture is a vault of three Project notes and one Area note. The
// fixture wires the real vault index and document workflow, so preview and
// apply read the same projection the sidebar does.
func typeRenameFixture(t *testing.T) (*App, *ui.Tester, string) {
	t.Helper()
	root := t.TempDir()
	notes := map[string]string{
		"alpha.md":        strings.Replace(typeRenameProjectNote, "%s", "Alpha", 1),
		"beta.md":         strings.Replace(typeRenameProjectNote, "%s", "Beta", 1),
		"nested/gamma.md": strings.Replace(typeRenameProjectNote, "%s", "Gamma", 1),
		"area.md":         "---\ntype: Area\n---\n# Area\n",
	}
	for rel, source := range notes {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := New()
	configureVaultPorts(t, a)
	withDocumentPorts(t, a)
	a.setWorkspace(root)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	t.Cleanup(func() {
		if a.workspace.vault != nil {
			_ = a.workspace.vault.Close()
		}
	})
	waitDocument(t, tt, func() bool { return a.workspace.vault != nil && a.workspace.vaultSnapshot.Ready })
	a.refreshLibrary()
	return a, tt, root
}

// openTypeRenameDialog opens the dialog for one type row and waits for the
// asynchronous reference scan.
func openTypeRenameDialog(t *testing.T, a *App, collectionID string) *typeRenameEverywhere {
	t.Helper()
	a.openTypeRenameEverywhere(collectionID)
	return waitTypeRenameState(t, a, func(st *typeRenameEverywhere) bool {
		return st != nil && !st.checking && st.count >= 0
	})
}

func waitTypeRenameState(t *testing.T, a *App, ready func(*typeRenameEverywhere) bool) *typeRenameEverywhere {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var found *typeRenameEverywhere
		// Reading through onMain keeps the check off the worker's writes.
		a.onMain(func() {
			if ready(a.renameState.everywhere) {
				found = a.renameState.everywhere
			}
		})
		if found != nil {
			return found
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("type rename operation did not reach the expected state")
	return nil
}

func waitTypeRenameDone(t *testing.T, a *App) *typeRenameEverywhere {
	t.Helper()
	return waitTypeRenameState(t, a, func(st *typeRenameEverywhere) bool {
		return st != nil && !st.running && !st.checking && (st.errText != "" || st.result != "")
	})
}

func readFileString(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestTypeRenameEverywhereRewritesOnlyTheTypeValue: the preview counts three
// notes, apply rewrites exactly their frontmatter value, and the display
// entries move with the type.
func TestTypeRenameEverywhereRewritesOnlyTheTypeValue(t *testing.T) {
	a, _, root := typeRenameFixture(t)
	store := a.renameState.display.store
	if err := store.Set(root, "type:project", "bookmark"); err != nil {
		t.Fatal(err)
	}
	if err := store.Set(root, "type-label:type:project", "Projects"); err != nil {
		t.Fatal(err)
	}
	originals := map[string]string{}
	for _, name := range []string{"alpha.md", "beta.md", "nested/gamma.md"} {
		originals[name] = readFileString(t, filepath.Join(root, filepath.FromSlash(name)))
	}

	st := openTypeRenameDialog(t, a, "type:project")
	if st.oldValue != "Project" {
		t.Fatalf("rename targets %q, want the authored frontmatter value", st.oldValue)
	}
	if st.count != 3 {
		t.Fatalf("preview count = %d, want 3", st.count)
	}

	a.confirmTypeRenameEverywhere("Travail")
	st = waitTypeRenameDone(t, a)
	if st.errText != "" {
		t.Fatalf("rename failed: %s", st.errText)
	}
	if !strings.Contains(st.result, i18n.TypeRenameEverywhereDone(3)) {
		t.Fatalf("result = %q, want the completed count", st.result)
	}

	for name, original := range originals {
		want := strings.Replace(original, "type: Project", "type: Travail", 1)
		if got := readFileString(t, filepath.Join(root, filepath.FromSlash(name))); got != want {
			t.Fatalf("%s was not rewritten byte-for-byte:\n%s", name, got)
		}
	}
	if body := readFileString(t, filepath.Join(root, "area.md")); body != "---\ntype: Area\n---\n# Area\n" {
		t.Fatalf("an unrelated note changed: %q", body)
	}

	if got := a.renameState.display.iconID("type:travail"); got != "bookmark" {
		t.Fatalf("new type icon = %q, want bookmark", got)
	}
	if got := a.renameState.display.label("type:travail"); got != "Projects" {
		t.Fatalf("new type label = %q, want Projects", got)
	}
	if got := a.renameState.display.iconID("type:project"); got != "" {
		t.Fatalf("old type icon survived: %q", got)
	}
	if got := a.renameState.display.label("type:project"); got != "" {
		t.Fatalf("old type label survived: %q", got)
	}
	if a.renameState.undo == nil || a.renameState.undo.id == "" {
		t.Fatal("a successful rename left no undo handle")
	}
}

// TestTypeRenameEverywhereRollbackRestoresTheVault: an injected write failure
// on the second note rolls the first one back and leaves the registry alone.
func TestTypeRenameEverywhereRollbackRestoresTheVault(t *testing.T) {
	a, _, root := typeRenameFixture(t)
	store := a.renameState.display.store
	if err := store.Set(root, "type:project", "bookmark"); err != nil {
		t.Fatal(err)
	}
	if err := store.Set(root, "type-label:type:project", "Projects"); err != nil {
		t.Fatal(err)
	}
	before := map[string]string{}
	for _, rel := range []string{"alpha.md", "beta.md", "nested/gamma.md"} {
		before[rel] = readFileString(t, filepath.Join(root, filepath.FromSlash(rel)))
	}

	a.renameState.write = func(path string, data []byte) error {
		if filepath.Base(path) == "beta.md" {
			return errors.New("injected write failure")
		}
		perm := os.FileMode(0o644)
		if info, err := os.Stat(path); err == nil {
			perm = info.Mode().Perm()
		}
		_, err := platform.WriteAtomic(path, ".rename-test-*.tmp", data, perm)
		return err
	}

	openTypeRenameDialog(t, a, "type:project")
	a.confirmTypeRenameEverywhere("Travail")
	st := waitTypeRenameDone(t, a)
	if st.errText == "" {
		t.Fatalf("a failed write was reported as success: %q", st.result)
	}
	for rel, want := range before {
		if got := readFileString(t, filepath.Join(root, filepath.FromSlash(rel))); got != want {
			t.Fatalf("%s was not restored after rollback:\n%s", rel, got)
		}
	}
	if got := a.renameState.display.iconID("type:project"); got != "bookmark" {
		t.Fatalf("rollback moved the type icon: %q", got)
	}
	if got := a.renameState.display.label("type:project"); got != "Projects" {
		t.Fatalf("rollback moved the type label: %q", got)
	}
	if a.renameState.undo != nil {
		t.Fatal("a rolled-back rename left an undo handle")
	}
}

// TestTypeRenameEverywhereUndoRestoresFilesAndRegistry reverses a completed
// run, including the display entries.
func TestTypeRenameEverywhereUndoRestoresFilesAndRegistry(t *testing.T) {
	a, _, root := typeRenameFixture(t)
	store := a.renameState.display.store
	if err := store.Set(root, "type:project", "bookmark"); err != nil {
		t.Fatal(err)
	}
	if err := store.Set(root, "type-label:type:project", "Projects"); err != nil {
		t.Fatal(err)
	}
	before := map[string]string{}
	for _, rel := range []string{"alpha.md", "beta.md", "nested/gamma.md"} {
		before[rel] = readFileString(t, filepath.Join(root, filepath.FromSlash(rel)))
	}
	openTypeRenameDialog(t, a, "type:project")
	a.confirmTypeRenameEverywhere("Travail")
	waitTypeRenameDone(t, a)

	a.undoTypeRename()
	// Undo restores the files on its worker and then moves the registry on the
	// UI thread; wait for that same callback before inspecting either.
	waitTypeRenameState(t, a, func(st *typeRenameEverywhere) bool {
		return st != nil && st.result == i18n.TypeRenameUndone(3)
	})
	for rel, want := range before {
		if got := readFileString(t, filepath.Join(root, filepath.FromSlash(rel))); got != want {
			t.Fatalf("%s was not restored by undo:\n%s", rel, got)
		}
	}
	if got := a.renameState.display.iconID("type:project"); got != "bookmark" {
		t.Fatalf("undo did not restore the type icon: %q", got)
	}
	if got := a.renameState.display.label("type:project"); got != "Projects" {
		t.Fatalf("undo did not restore the type label: %q", got)
	}
	if got := a.renameState.display.iconID("type:travail"); got != "" {
		t.Fatalf("undo left the new type icon: %q", got)
	}
}

// TestTypeRenameEverywhereRefusesDirtyOpenNote: an open note with unsaved
// edits blocks the rename before any byte is written.
func TestTypeRenameEverywhereRefusesDirtyOpenNote(t *testing.T) {
	a, tt, root := typeRenameFixture(t)
	alpha := filepath.Join(root, "alpha.md")
	a.requestOpen(alpha)
	tt.Frame()
	waitDocument(t, tt, func() bool { return a.noteEditor() != nil && a.documentPath() == alpha })
	if err := a.noteEditor().ReplaceUser(readFileString(t, alpha) + "\nunsaved edit\n"); err != nil {
		t.Fatal(err)
	}
	if !a.noteEditor().Snapshot().Dirty {
		t.Fatal("the test buffer never became dirty")
	}
	before := readFileString(t, alpha)

	openTypeRenameDialog(t, a, "type:project")
	a.confirmTypeRenameEverywhere("Travail")
	if !strings.Contains(a.statusLine.text, i18n.TypeRenameEverywhereDirtyOpenNote("alpha.md")) {
		t.Fatalf("notice = %q, want the dirty-open-note refusal", a.statusLine.text)
	}
	if got := readFileString(t, alpha); got != before {
		t.Fatalf("a refused rename wrote the note:\n%s", got)
	}
	for _, rel := range []string{"beta.md", "nested/gamma.md"} {
		if got := readFileString(t, filepath.Join(root, filepath.FromSlash(rel))); !strings.Contains(got, "type: Project") {
			t.Fatalf("%s changed during a refused rename", rel)
		}
	}
}

// TestTypeRenameEverywhereRefusesUnsafeYAMLValue: `true` would decode as a
// boolean, so the engine refuses the plan and writes nothing.
func TestTypeRenameEverywhereRefusesUnsafeYAMLValue(t *testing.T) {
	a, _, root := typeRenameFixture(t)
	store := a.renameState.display.store
	if err := store.Set(root, "type:project", "bookmark"); err != nil {
		t.Fatal(err)
	}
	before := map[string]string{}
	for _, rel := range []string{"alpha.md", "beta.md", "nested/gamma.md"} {
		before[rel] = readFileString(t, filepath.Join(root, filepath.FromSlash(rel)))
	}

	openTypeRenameDialog(t, a, "type:project")
	a.confirmTypeRenameEverywhere("true")
	st := waitTypeRenameDone(t, a)
	if st.errText != i18n.TypeRenameEverywhereUnsafeValue() {
		t.Fatalf("error = %q, want the unsafe-value notice", st.errText)
	}
	for rel, want := range before {
		if got := readFileString(t, filepath.Join(root, filepath.FromSlash(rel))); got != want {
			t.Fatalf("%s was written despite an unsafe value:\n%s", rel, got)
		}
	}
	if got := a.renameState.display.iconID("type:project"); got != "bookmark" {
		t.Fatalf("an unsafe rename moved the registry: %q", got)
	}
	if a.renameState.undo != nil {
		t.Fatal("a refused rename left an undo handle")
	}
}

// TestTypeRenameEverywhereReloadsACleanOpenNote: the open note is reconciled
// through the document workflow after the rename, not clobbered.
func TestTypeRenameEverywhereReloadsACleanOpenNote(t *testing.T) {
	a, tt, root := typeRenameFixture(t)
	alpha := filepath.Join(root, "alpha.md")
	a.requestOpen(alpha)
	tt.Frame()
	waitDocument(t, tt, func() bool {
		return a.noteEditor() != nil && a.documentPath() == alpha && a.documentSource() != ""
	})

	openTypeRenameDialog(t, a, "type:project")
	a.confirmTypeRenameEverywhere("Travail")
	waitTypeRenameDone(t, a)
	waitDocument(t, tt, func() bool {
		return strings.Contains(a.documentSource(), "type: Travail")
	})
	if a.noteEditor().Snapshot().Dirty {
		t.Fatal("the reloaded note kept a dirty marker")
	}
	if got := readFileString(t, alpha); !strings.Contains(got, "type: Travail") {
		t.Fatalf("the open note was not rewritten on disk:\n%s", got)
	}
}

// TestTypeRowMenuOpensTheRenameEverywhereDialog: the new entry sits on the
// type row's menu and opens the dialog with the preview count.
func TestTypeRowMenuOpensTheRenameEverywhereDialog(t *testing.T) {
	a, tt, _ := typeRenameFixture(t)
	rightClickTreeRow(t, tt, "Project")
	if err := tt.ChooseMenuItem(i18n.SidebarTypeRenameEverywhere()); err != nil {
		t.Fatalf("choose the type rename entry: %v", err)
	}
	waitTypeRenameState(t, a, func(st *typeRenameEverywhere) bool {
		return st != nil && !st.checking && st.count == 3
	})
	tt.Frame()
	if !tt.HasText(i18n.TypeRenameEverywhereCount(3)) {
		t.Fatalf("the dialog did not show the preview count: %q", tt.Texts())
	}
}

// ---- Startup recovery ----

const recoveryJournalID = "20260101T000000.000000000Z-recovery"

// recoveryNotes is the three-note vault an interrupted rename targets. The
// bodies never contain the type, so a rename touches only the frontmatter.
func recoveryNotes() map[string]string {
	return map[string]string{
		"alpha.md":        "---\ntype: Project\n---\n# Alpha\n",
		"beta.md":         "---\ntype: Project\n---\n# Beta\n",
		"nested/gamma.md": "---\ntype: Project\n---\n# Gamma\n",
	}
}

func renamedRecoveryNote(source string) string {
	return strings.Replace(source, "type: Project", "type: Travail", 1)
}

func writeRecoveryNote(t *testing.T, root, rel, source string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeRecoveryNotes(t *testing.T, root string, notes map[string]string) {
	t.Helper()
	for rel, source := range notes {
		writeRecoveryNote(t, root, rel, source)
	}
}

// writeRenameRecoveryJournal hand-writes the journal a crash leaves behind.
// vaultmigration.Migration is the journal's on-disk shape, so the test can put the
// vault in the exact state the engine would find after a process died between
// two writes: `applied` names the files that already carry the new value.
func writeRenameRecoveryJournal(t *testing.T, root string, notes map[string]string, applied []string, state vaultmigration.MigrationState) {
	t.Helper()
	written := make(map[string]bool, len(applied))
	for _, rel := range applied {
		written[rel] = true
	}
	migration := vaultmigration.Migration{
		Version: 1, ID: recoveryJournalID,
		Symbol:    vaultmigration.Symbol{Kind: vaultmigration.Type, Name: "Project"},
		NewName:   "Travail",
		State:     state,
		CreatedAt: time.Now().UTC(),
	}
	for _, rel := range sortedRecoveryPaths(notes) {
		old := []byte(notes[rel])
		offset := strings.Index(string(old), "type: Project")
		if offset < 0 {
			t.Fatalf("%s carries no Project type to rename", rel)
		}
		record := vaultmigration.FileRecord{
			Path: rel, Offset: offset + len("type: "), Old: "Project", New: "Travail",
			OldHash: sha256Hex(old), OldContent: base64.StdEncoding.EncodeToString(old),
			State: vaultmigration.FilePending,
		}
		if written[rel] {
			record.State = vaultmigration.FileApplied
			record.NewHash = sha256Hex([]byte(renamedRecoveryNote(notes[rel])))
		}
		migration.Files = append(migration.Files, record)
	}
	writeRecoveryJournal(t, root, migration)
}

func writeRecoveryJournal(t *testing.T, root string, migration vaultmigration.Migration) {
	t.Helper()
	dir := filepath.Join(root, filepath.FromSlash(vaultmigration.DefaultJournalDir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(migration, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, migration.ID+".json"), append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// readRecoveryJournal reads the journal back the way a later startup would.
func readRecoveryJournal(t *testing.T, root string) vaultmigration.Migration {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(vaultmigration.DefaultJournalDir), recoveryJournalID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var migration vaultmigration.Migration
	if err := json.Unmarshal(data, &migration); err != nil {
		t.Fatal(err)
	}
	return migration
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func sortedRecoveryPaths(notes map[string]string) []string {
	paths := make([]string, 0, len(notes))
	for rel := range notes {
		paths = append(paths, rel)
	}
	sort.Strings(paths)
	return paths
}

// typeRenameRecoveryFixture starts an app over root. seam, when set, holds the
// startup recovery open; setup runs once the ports are wired and before the
// vault opens, so a test can seed the display registry a crashed run left.
func typeRenameRecoveryFixture(t *testing.T, root string, seam func(), setup func(*App)) (*App, *ui.Tester) {
	t.Helper()
	a := New()
	configureVaultPorts(t, a)
	withDocumentPorts(t, a)
	a.renameState.recoverSeam = seam
	if setup != nil {
		setup(a)
	}
	a.setWorkspace(root)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	t.Cleanup(func() {
		if a.workspace.vault != nil {
			_ = a.workspace.vault.Close()
		}
	})
	return a, tt
}

// waitRecoveryStarted frames until the startup pass exists. With a seam set the
// pass is by then held before it has touched the vault.
func waitRecoveryStarted(t *testing.T, tt *ui.Tester, a *App) *typeRenameRecovery {
	t.Helper()
	waitDocument(t, tt, func() bool { return a.renameState.recover != nil })
	return a.renameState.recover
}

func recoveryFinished(a *App) bool {
	finished := false
	a.onMain(func() {
		finished = a.renameState.recover != nil && a.renameState.recover.done
	})
	return finished
}

func recoveryRunning(a *App) bool {
	running := false
	a.onMain(func() {
		running = a.renameState.recover != nil && a.renameState.recover.running
	})
	return running
}

func recoveryCounts(a *App) (completed, restored, failed int) {
	a.onMain(func() {
		if a.renameState.recover == nil {
			return
		}
		completed, restored, failed = a.renameState.recover.completed, a.renameState.recover.restored, a.renameState.recover.failed
	})
	return completed, restored, failed
}

func waitRecoveryFinished(t *testing.T, tt *ui.Tester, a *App) {
	t.Helper()
	waitDocument(t, tt, func() bool { return recoveryFinished(a) })
}

// TestTypeRenameRecoveryRestoresAnInterruptedRename: a journal left with two of
// three files written is resolved to the old value everywhere — never a half
// state — and the open pane and the library agree with the disk afterwards.
func TestTypeRenameRecoveryRestoresAnInterruptedRename(t *testing.T) {
	root := t.TempDir()
	notes := recoveryNotes()
	writeRecoveryNotes(t, root, notes)
	writeRenameRecoveryJournal(t, root, notes, []string{"alpha.md", "beta.md"}, vaultmigration.StateApplying)
	for _, rel := range []string{"alpha.md", "beta.md"} {
		writeRecoveryNote(t, root, rel, renamedRecoveryNote(notes[rel]))
	}

	blocked := make(chan struct{})
	release := make(chan struct{})
	a, tt := typeRenameRecoveryFixture(t, root, func() { close(blocked); <-release }, func(a *App) {
		// The display entries still sit under the type's old collection ID.
		if err := a.renameState.display.store.Set(root, "type:project", "bookmark"); err != nil {
			t.Fatal(err)
		}
		if err := a.renameState.display.store.Set(root, "type-label:type:project", "Projects"); err != nil {
			t.Fatal(err)
		}
	})
	waitRecoveryStarted(t, tt, a)
	<-blocked

	// With the journal unresolved, one of the already-renamed notes is open.
	alpha := filepath.Join(root, "alpha.md")
	a.requestOpen(alpha)
	waitDocument(t, tt, func() bool { return a.documentSource() == renamedRecoveryNote(notes["alpha.md"]) })
	close(release)

	waitRecoveryFinished(t, tt, a)
	for rel, want := range notes {
		if got := readFileString(t, filepath.Join(root, filepath.FromSlash(rel))); got != want {
			t.Fatalf("%s was left half renamed:\n%s", rel, got)
		}
	}
	waitDocument(t, tt, func() bool { return a.documentSource() == notes["alpha.md"] })
	if a.noteEditor().Snapshot().Dirty {
		t.Fatal("the reloaded note kept a dirty marker")
	}
	if !strings.Contains(a.statusLine.text, i18n.TypeRenameRecoveryRolledBack(1)) {
		t.Fatalf("notice = %q, want the rolled-back recovery", a.statusLine.text)
	}
	waitDocument(t, tt, func() bool {
		_, old := a.library.snapshot.Collection("type:project")
		_, renamed := a.library.snapshot.Collection("type:travail")
		return old && !renamed
	})
	// A restore never moved the display registry, so it stays where it was.
	if got := a.renameState.display.iconID("type:project"); got != "bookmark" {
		t.Fatalf("the restore moved the type icon: %q", got)
	}
	if got := a.renameState.display.label("type:project"); got != "Projects" {
		t.Fatalf("the restore moved the type label: %q", got)
	}
	if got := a.renameState.display.iconID("type:travail"); got != "" {
		t.Fatalf("the restore created a new type icon: %q", got)
	}
	if got := a.renameState.display.label("type:travail"); got != "" {
		t.Fatalf("the restore created a new type label: %q", got)
	}
	if completed, restored, failed := recoveryCounts(a); completed != 0 || restored != 1 || failed != 0 {
		t.Fatalf("recovery counts = %d/%d/%d, want one restore", completed, restored, failed)
	}
}

// TestTypeRenameRecoveryCompletesAPendingRegistryMove: every file already
// carries the new value, so the restart completes the rename and finishes the
// display move the crashed process never made; the recovered run is offered by
// "撤销重命名" and undo reverses the display move too.
func TestTypeRenameRecoveryCompletesAPendingRegistryMove(t *testing.T) {
	root := t.TempDir()
	notes := recoveryNotes()
	writeRecoveryNotes(t, root, notes)
	all := sortedRecoveryPaths(notes)
	writeRenameRecoveryJournal(t, root, notes, all, vaultmigration.StateApplying)
	for _, rel := range all {
		writeRecoveryNote(t, root, rel, renamedRecoveryNote(notes[rel]))
	}
	a, tt := typeRenameRecoveryFixture(t, root, nil, func(a *App) {
		if err := a.renameState.display.store.Set(root, "type:project", "bookmark"); err != nil {
			t.Fatal(err)
		}
		if err := a.renameState.display.store.Set(root, "type-label:type:project", "Projects"); err != nil {
			t.Fatal(err)
		}
	})

	waitRecoveryFinished(t, tt, a)
	if !strings.Contains(a.statusLine.text, i18n.TypeRenameRecoveryCompleted(1)) {
		t.Fatalf("notice = %q, want the completed recovery", a.statusLine.text)
	}
	for rel, source := range notes {
		if got := readFileString(t, filepath.Join(root, filepath.FromSlash(rel))); got != renamedRecoveryNote(source) {
			t.Fatalf("%s was not completed:\n%s", rel, got)
		}
	}
	if got := a.renameState.display.iconID("type:travail"); got != "bookmark" {
		t.Fatalf("the recovered rename left the icon under the old ID: %q", got)
	}
	if got := a.renameState.display.label("type:travail"); got != "Projects" {
		t.Fatalf("the recovered rename left the label under the old ID: %q", got)
	}
	if got := a.renameState.display.iconID("type:project"); got != "" {
		t.Fatalf("the recovered rename kept the old icon: %q", got)
	}
	if got := a.renameState.display.label("type:project"); got != "" {
		t.Fatalf("the recovered rename kept the old label: %q", got)
	}
	if a.renameState.undo == nil || a.renameState.undo.id != recoveryJournalID {
		t.Fatalf("the recovered rename left no undo handle: %#v", a.renameState.undo)
	}

	a.undoTypeRename()
	waitDocument(t, tt, func() bool {
		return readFileString(t, filepath.Join(root, "alpha.md")) == notes["alpha.md"] &&
			a.renameState.display.iconID("type:project") == "bookmark"
	})
	if got := a.renameState.display.label("type:project"); got != "Projects" {
		t.Fatalf("undo did not restore the old label: %q", got)
	}
	if got := a.renameState.display.iconID("type:travail"); got != "" {
		t.Fatalf("undo left the new icon: %q", got)
	}
}

// TestTypeRenameRecoveryIsSilentOnTheSecondStartup: the engine marks the
// journal terminal, so opening the same vault again does no work and says
// nothing — through the app's own startup path, not only the engine's.
func TestTypeRenameRecoveryIsSilentOnTheSecondStartup(t *testing.T) {
	root := t.TempDir()
	notes := recoveryNotes()
	writeRecoveryNotes(t, root, notes)
	writeRenameRecoveryJournal(t, root, notes, []string{"alpha.md", "beta.md"}, vaultmigration.StateApplying)
	for _, rel := range []string{"alpha.md", "beta.md"} {
		writeRecoveryNote(t, root, rel, renamedRecoveryNote(notes[rel]))
	}

	first, firstTester := typeRenameRecoveryFixture(t, root, nil, nil)
	waitRecoveryFinished(t, firstTester, first)
	if _, restored, _ := recoveryCounts(first); restored != 1 {
		t.Fatalf("first startup restored %d journals, want 1", restored)
	}
	if state := readRecoveryJournal(t, root).State; state != vaultmigration.StateRolledBack {
		t.Fatalf("journal state after the first startup = %q, want rolled-back", state)
	}
	_ = first.workspace.vault.Close()
	first.workspace.vault = nil

	second, secondTester := typeRenameRecoveryFixture(t, root, nil, nil)
	waitRecoveryFinished(t, secondTester, second)
	if completed, restored, failed := recoveryCounts(second); completed != 0 || restored != 0 || failed != 0 {
		t.Fatalf("the second startup resolved %d/%d/%d journals, want none", completed, restored, failed)
	}
	// This test app has no workspace repository, so startup reports that;
	// only a recovery notice must be absent.
	for _, notice := range []string{
		i18n.TypeRenameRecoveryCompleted(1),
		i18n.TypeRenameRecoveryRolledBack(1),
	} {
		if strings.Contains(second.statusLine.text, notice) {
			t.Fatalf("the second startup reported %q", second.statusLine.text)
		}
	}
	if state := readRecoveryJournal(t, root).State; state != vaultmigration.StateRolledBack {
		t.Fatalf("the second startup moved the journal to %q", state)
	}
	for rel, want := range notes {
		if got := readFileString(t, filepath.Join(root, filepath.FromSlash(rel))); got != want {
			t.Fatalf("the second startup rewrote %s:\n%s", rel, got)
		}
	}
}

// TestTypeRenameRecoveryPaintsWhileTheJournalIsUnresolved: the first frames are
// drawn while recovery is still running; the notice waits for it.
func TestTypeRenameRecoveryPaintsWhileTheJournalIsUnresolved(t *testing.T) {
	root := t.TempDir()
	notes := recoveryNotes()
	writeRecoveryNotes(t, root, notes)
	writeRenameRecoveryJournal(t, root, notes, []string{"alpha.md", "beta.md"}, vaultmigration.StateApplying)
	for _, rel := range []string{"alpha.md", "beta.md"} {
		writeRecoveryNote(t, root, rel, renamedRecoveryNote(notes[rel]))
	}

	blocked := make(chan struct{})
	release := make(chan struct{})
	a, tt := typeRenameRecoveryFixture(t, root, func() { close(blocked); <-release }, nil)
	waitRecoveryStarted(t, tt, a)
	<-blocked
	for i := 0; i < 3; i++ {
		tt.Frame()
		if !recoveryRunning(a) {
			t.Fatal("a frame waited for recovery to finish")
		}
	}
	if len(tt.Texts()) == 0 {
		t.Fatal("the frame painted nothing while recovery ran")
	}
	if strings.Contains(a.statusLine.text, i18n.TypeRenameRecoveryRolledBack(1)) {
		t.Fatalf("the notice arrived before recovery finished: %q", a.statusLine.text)
	}
	close(release)
	waitRecoveryFinished(t, tt, a)
	if !strings.Contains(a.statusLine.text, i18n.TypeRenameRecoveryRolledBack(1)) {
		t.Fatalf("notice = %q, want the rolled-back recovery", a.statusLine.text)
	}
}

// TestTypeRenameRecoveryConflictLeavesTheJournalOpen: a file edited outside the
// rename makes recovery fail; the journal stays non-terminal and the notice
// names it and the reason, without a dialog.
func TestTypeRenameRecoveryConflictLeavesTheJournalOpen(t *testing.T) {
	root := t.TempDir()
	notes := recoveryNotes()
	writeRecoveryNotes(t, root, notes)
	writeRenameRecoveryJournal(t, root, notes, []string{"alpha.md"}, vaultmigration.StateApplying)
	writeRecoveryNote(t, root, "alpha.md", renamedRecoveryNote(notes["alpha.md"]))
	// beta.md changed outside the rename: neither the old nor the new bytes.
	external := strings.Replace(notes["beta.md"], "# Beta", "# Beta, edited elsewhere", 1)
	writeRecoveryNote(t, root, "beta.md", external)

	a, tt := typeRenameRecoveryFixture(t, root, nil, nil)
	waitRecoveryFinished(t, tt, a)
	if completed, restored, failed := recoveryCounts(a); completed != 0 || restored != 0 || failed != 1 {
		t.Fatalf("recovery counts = %d/%d/%d, want one failure", completed, restored, failed)
	}
	journal := readRecoveryJournal(t, root)
	if journal.State != vaultmigration.StateFailed || journal.Error == "" {
		t.Fatalf("journal = %q (%q), want a non-terminal failure", journal.State, journal.Error)
	}
	want := i18n.TypeRenameRecoveryJournalFailed(recoveryJournalID, journal.Error)
	if a.statusLine.text != want {
		t.Fatalf("notice = %q, want %q", a.statusLine.text, want)
	}
	if got := readFileString(t, filepath.Join(root, "beta.md")); got != external {
		t.Fatalf("the file edited outside was overwritten:\n%s", got)
	}
}
