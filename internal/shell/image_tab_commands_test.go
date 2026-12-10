package shell

// Note-only commands on an image tab. An image pane has no editor, so Save,
// Save As and Export are absent from every surface that offers them — the
// strip's document menu, the header's menu, the command palette and the native
// File menu — and the keyboard route that remains does nothing rather than
// reporting a workflow that is not there.

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/i18n"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
	"github.com/wheregrassdreams/tarn/internal/shell/features/commandpalette"
)

// tabMoreMenu renders just the strip and returns the items its More button
// opens for the active document.
func tabMoreMenu(t *testing.T, a *App) []string {
	t.Helper()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Children(func() {
			ui.Row(c).Height(44).Shrink(0).Children(func() { a.renderTabsBar(c) })
		})
	}, 900, 140)
	tt.Frame()
	if err := tt.Click(i18n.DocumentMore()); err != nil {
		t.Fatalf("open the strip's More menu: %v; texts=%v", err, tt.Texts())
	}
	return tt.Menu()
}

func containsText(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestNoteOnlyCommandsAreAbsentOnAnImageTab(t *testing.T) {
	dir := t.TempDir()
	imagePath := writeImageTabPicture(t, dir, "photo.png")
	notePath := filepath.Join(dir, "note.md")
	if err := os.WriteFile(notePath, []byte("# note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(notePath)
	noteTab, _, ok := a.tabForPath(notePath)
	if !ok {
		t.Fatal("the note has no tab")
	}
	a.openNoteInTab(imagePath)
	imageTab, _, ok := a.tabForPath(imagePath)
	if !ok {
		t.Fatal("the image has no tab")
	}
	a.panelState.flat, a.panelState.tabsInside = true, true

	banned := []string{
		i18n.MenuSave(), i18n.DocumentExportMarkdown(),
		i18n.DocumentExportHTML(), i18n.DocumentExportPDF(),
	}
	wanted := []string{i18n.DocumentCopyPathMenu(), i18n.DocumentInfo(), i18n.CommonClose()}

	// The strip's More menu: Save and Export are absent, not disabled.
	labels := tabMoreMenu(t, a)
	for _, label := range banned {
		if containsText(labels, label) {
			t.Fatalf("the image tab's More menu still lists %q: %v", label, labels)
		}
	}
	for _, label := range wanted {
		if !containsText(labels, label) {
			t.Fatalf("the image tab's More menu lost %q: %v", label, labels)
		}
	}

	// The palette removes the two commands it would otherwise offer.
	ids := make([]commandpalette.CommandID, 0, len(a.paletteCatalog()))
	for _, command := range a.paletteCatalog() {
		ids = append(ids, command.ID)
	}
	for _, id := range []commandpalette.CommandID{commandpalette.DocumentSave, commandpalette.DocumentSaveAs} {
		for _, got := range ids {
			if got == id {
				t.Fatalf("the image tab's palette still offers %q: %v", id, ids)
			}
		}
	}

	// The header's own menu follows the same rule.
	var headerAction noteeditor.HeaderAction
	header := ui.NewTester(func(c *ui.Context) {
		noteeditor.RenderHeader(c, noteeditor.HeaderModel{
			HeaderHeight: 44, ImageDocument: true, HasFile: true,
			Path: "photo.png", InfoItems: []string{i18n.DocumentPathValue("photo.png")},
		}, func(action noteeditor.HeaderAction) { headerAction = action })
	}, 600, 60)
	header.Frame()
	if err := header.Click(i18n.DocumentMore()); err != nil {
		t.Fatalf("open the header's More menu: %v", err)
	}
	headerLabels := header.Menu()
	for _, label := range append(banned, i18n.DocumentHistoryMenu(), i18n.DocumentRecoveryMenu()) {
		if containsText(headerLabels, label) {
			t.Fatalf("the image header still lists %q: %v", label, headerLabels)
		}
	}
	if !containsText(headerLabels, i18n.DocumentLinksMenu()) {
		t.Fatalf("the image header lost its backlinks: %v", headerLabels)
	}
	if headerAction.Kind != 0 {
		t.Fatalf("building the header menu dispatched %+v", headerAction)
	}

	// The native File menu hides Save and Save As while the picture is shown.
	save := &mygo.MenuItem{Label: i18n.MenuSave()}
	saveAs := &mygo.MenuItem{Label: i18n.MenuSaveAs()}
	a.noteOnlyMenuItems = []*mygo.MenuItem{save, saveAs}
	a.noteMenuSynced = false
	a.syncNativeNoteCommands()
	if save.IsVisible() || saveAs.IsVisible() {
		t.Fatal("the native File menu still shows Save and Save As on an image tab")
	}

	// The keyboard path that remains is silent: no workflow failure notice.
	a.statusLine.text = ""
	a.save()
	if a.statusLine.text != "" {
		t.Fatalf("Cmd+S on an image tab reported %q", a.statusLine.text)
	}

	// New is not a note-only command: from a picture tab it opens a note tab
	// of its own instead of doing nothing for want of an editor.
	tabsBefore := len(a.workspace.state.Tabs)
	a.newDoc()
	if len(a.workspace.state.Tabs) != tabsBefore+1 {
		t.Fatalf("New from an image tab left %d tabs, want %d", len(a.workspace.state.Tabs), tabsBefore+1)
	}
	if a.noteEditor() == nil {
		t.Fatal("New from an image tab opened no editor")
	}
	// The picture keeps its own tab: the note did not replace it.
	if _, _, ok := a.tabForPath(imagePath); !ok {
		t.Fatal("New from an image tab replaced the picture's tab")
	}

	// A note tab restores every one of them.
	a.activateTab(noteTab)
	labels = tabMoreMenu(t, a)
	for _, label := range banned {
		if !containsText(labels, label) {
			t.Fatalf("the note tab's More menu lost %q: %v", label, labels)
		}
	}
	hasSave := false
	for _, command := range a.paletteCatalog() {
		hasSave = hasSave || command.ID == commandpalette.DocumentSave
	}
	if !hasSave {
		t.Fatal("the note tab's palette has no Save command")
	}
	if _, _, ok := a.tabForPath(imagePath); !ok {
		t.Fatal("the image tab disappeared")
	}
	a.activateTab(imageTab)
	a.syncNativeNoteCommands()
	if save.IsVisible() || saveAs.IsVisible() {
		t.Fatal("Save stayed hidden after the image tab came back")
	}
	a.activateTab(noteTab)
	a.syncNativeNoteCommands()
	if !save.IsVisible() || !saveAs.IsVisible() {
		t.Fatal("Save did not return on a note tab")
	}
}
