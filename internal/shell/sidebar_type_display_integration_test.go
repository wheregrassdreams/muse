package shell

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/i18n"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/platform"
)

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
	tester.Move(1100, 700)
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
	field, ok := tester.Access(i18n.SidebarTypeRename())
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

	home := ui.NewTester(func(c *ui.Context) { app.renderCollectionHome(c, ui.Rect{W: 900 - 2*homePageMargin}) }, 900, 700)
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
	home = ui.NewTester(func(c *ui.Context) { app.renderCollectionHome(c, ui.Rect{W: 900 - 2*homePageMargin}) }, 900, 700)
	home.Frame()
	if _, ok := home.Find("Project"); !ok {
		t.Fatalf("the page header did not fall back to the library label; texts=%q", home.Texts())
	}
	if home.HasText("Bets") {
		t.Fatalf("the page header kept the cleared label; texts=%q", home.Texts())
	}
}
