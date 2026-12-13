package shell

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	applicationagent "github.com/wheregrassdreams/tarn/agent"
	"github.com/wheregrassdreams/tarn/i18n"
	applicationwindow "github.com/wheregrassdreams/tarn/internal/application/window"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
	"github.com/wheregrassdreams/tarn/internal/shell/features/commandpalette"
	searchui "github.com/wheregrassdreams/tarn/internal/shell/features/search/workspace"
	interactions "github.com/wheregrassdreams/tarn/internal/ui/commands"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	"github.com/wheregrassdreams/tarn/internal/ui/image/thumbnail"
	hostingui "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	"github.com/wheregrassdreams/tarn/internal/ui/preview/peek"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/markdown/images"
	"github.com/wheregrassdreams/tarn/platform"
	vaultfileapp "github.com/wheregrassdreams/tarn/vault/files"
	workspace "github.com/wheregrassdreams/tarn/workspace"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// TestMediaPageShots renders the media page's pass for the visual log: a note
// and a picture side by side (one chrome, one column, one metadata line), the
// properties sheet over each, and the preview overlay open on the picture.
// Each appearance gets a fresh app, so an earlier split pane cannot leave a
// stale surface under the next frame. Like TestShots it is inert without
// TARN_SHOT_DIR; the frames land at 2×.

func TestMediaPageShots(t *testing.T) {
	dir := os.Getenv("TARN_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_SHOT_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	shot := func(t *testing.T, tt *ui.Tester, name string) {
		t.Helper()
		img := tt.Image()
		if img == nil {
			t.Fatalf("%s: the tester drew no image", name)
		}
		writeShot(t, dir, name, shotBackground(img))
	}
	shotCrop := func(t *testing.T, tt *ui.Tester, name string, rect image.Rectangle) {
		t.Helper()
		img := tt.Image()
		if img == nil {
			t.Fatalf("%s: the tester drew no image", name)
		}
		crop := rect.Intersect(img.Bounds())
		region := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
		draw.Draw(region, region.Bounds(), shotBackground(img), crop.Min, draw.Src)
		writeShot(t, dir, name, region)
	}

	for _, appearance := range []struct {
		name string
		dark bool
	}{{"dark", true}, {"light", false}} {
		t.Run(appearance.name, func(t *testing.T) {
			a, tt, notePath, picturePath := newMediaShotApp(t)
			setTheme := func(dark bool) {
				if dark {
					a.setThemeMode(themeDark)
				} else {
					a.setThemeMode(themeLight)
				}
				tt.SetDark(dark)
				tt.Frame()
				tt.Frame()
			}
			settle := func(n int) {
				for range n {
					tt.Frame()
				}
			}
			setTheme(appearance.dark)

			// The properties sheet over the note.
			a.features.properties.Open()
			settle(3)
			tt.MoveTo(ui.Point{X: 4, Y: 4})
			tt.Frame()
			shot(t, tt, "media-note-properties-"+appearance.name)
			a.features.properties.Close()
			settle(2)

			// The properties sheet over the picture.
			a.openImageInTab(picturePath)
			settle(2)
			tt.Advance(time.Second)
			settle(4)
			a.features.properties.Open()
			settle(3)
			tt.MoveTo(ui.Point{X: 4, Y: 4})
			tt.Frame()
			shot(t, tt, "media-picture-properties-"+appearance.name)
			shotCrop(t, tt, "media-picture-properties-"+appearance.name+"-pane",
				image.Rect(1030*shotScale, 28*shotScale, 1400*shotScale, 900*shotScale))
			a.features.properties.Close()
			settle(2)

			// The overlay, over the single media page: all the view controls
			// live here and nowhere else.
			a.openImagePreview(picturePath)
			settle(4)
			tt.MoveTo(ui.Point{X: 4, Y: 4})
			tt.Frame()
			shot(t, tt, "media-overlay-"+appearance.name)
			a.closeImagePreview()
			settle(3)

			// The two pages side by side, note focused. The note tab is the one
			// that owns the split; the picture pane shows its own media line.
			a.openNoteInTab(notePath)
			settle(2)
			tt.Advance(time.Second)
			settle(3)
			openSplitPane(t, a, tt, picturePath)
			settle(2)
			tt.Advance(time.Second)
			settle(4)
			tt.MoveTo(ui.Point{X: 4, Y: 4})
			tt.Frame()
			shot(t, tt, "media-beside-note-"+appearance.name)
			shotCrop(t, tt, "media-beside-note-"+appearance.name+"-pages",
				image.Rect(268*shotScale, 28*shotScale, 1400*shotScale, 760*shotScale))
		})
	}
}

// newMediaShotApp builds one vault and one window for an appearance. It hands
// the image capabilities to NewWithDependencies rather than setDependencies:
// the preview overlay is built with the app and would otherwise be unable to
// decode the picture.
func newMediaShotApp(t *testing.T) (*App, *ui.Tester, string, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "vault")
	if err := os.MkdirAll(filepath.Join(root, "Attachments"), 0o755); err != nil {
		t.Fatal(err)
	}
	picture, err := os.ReadFile("../../testdata/vault-fixture/Attachments/landscape.webp")
	if err != nil {
		t.Fatal(err)
	}
	picturePath := filepath.Join(root, "Attachments/landscape.webp")
	if err := os.WriteFile(picturePath, picture, 0o644); err != nil {
		t.Fatal(err)
	}
	notePath := filepath.Join(root, "Home.md")
	if err := os.WriteFile(notePath, []byte("---\ntype: project\ntags: [design]\n---\n# Home\n\nA note beside the picture.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Ref one.md", "Ref two.md"} {
		body := "![[Attachments/landscape.webp]]\n\n[[Home]]\n"
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	t.Setenv("TARN_CACHE_DIR", t.TempDir())
	cache, err := platform.NewImageCacheStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := NewWithDependencies(Dependencies{
		Configuration:    platform.NewConfigStore(),
		DocumentMetadata: platform.NewFileMetadataReader(),
		ImageCacheStore:  cache,
		ImageLocalFiles:  platform.NewLocalImageFiles(),
	})
	configureVaultPorts(t, a)
	withDocumentPorts(t, a)
	a.setWorkspace(root)
	a.requestOpen(notePath)
	t.Cleanup(func() {
		if a.workspace.vault != nil {
			_ = a.workspace.vault.Close()
		}
	})

	tt := ui.NewTesterWith(a.View, 1400, 900, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.SetScale(2)
	deadline := time.Now().Add(30 * time.Second)
	for {
		tt.Frame()
		if a.workspace.vault != nil && a.workspace.vaultSnapshot.Ready &&
			(a.workspace.vaultSnapshot.SearchAvailable || a.workspace.vaultSnapshot.Search.Error != "") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("vault did not become ready: %+v", a.workspace.vaultSnapshot)
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	return a, tt, notePath, picturePath
}

// The image page's chrome is the note page's chrome: its metadata line stands
// on the note's column and line, and its controls end on the document header's
// column. These are the integration checks; the note editor surface's media
// tests pin the component and the control geometry.

// TestImagePageChromeMatchesANotePage opens a note and a picture that both have
// two backlinks, then compares the two pages' chrome in the real window.
func TestImagePageChromeMatchesANotePage(t *testing.T) {
	root := t.TempDir()
	notePath := filepath.Join(root, "note.md")
	if err := os.WriteFile(notePath, []byte("---\ntype: project\n---\n# Note\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	picture := writeImageTabPicture(t, root, "pic.png")
	for _, name := range []string{"ref-one.md", "ref-two.md"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("![[pic.png]]\n\n[[note]]\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, tt, _ := runtimeFixtureAt(t, root, notePath)

	backlinks := i18n.PropertyBacklinkCount(2)
	noteBox, ok := tt.Find(backlinks)
	if !ok {
		t.Fatalf("the note page shows no %q; texts=%v", backlinks, tt.Texts())
	}
	lineStart, ok := tt.Find("project")
	if !ok {
		t.Fatalf("the note page shows no type label; texts=%v", tt.Texts())
	}
	more, ok := tt.Find(i18n.DocumentMore())
	if !ok {
		t.Fatalf("the note header shows no %q", i18n.DocumentMore())
	}
	headerRight := more.X + more.W

	a.openImageInTab(picture)
	for range 4 {
		tt.Frame()
	}
	mediaType, ok := tt.Find(i18n.MediaDocumentType())
	if !ok {
		t.Fatalf("the media page shows no type label; texts=%v", tt.Texts())
	}
	imageBox, ok := tt.Find(backlinks)
	if !ok {
		t.Fatalf("the media page shows no %q; texts=%v", backlinks, tt.Texts())
	}
	// Both pages start their line with their type on the page column, and
	// both counts keep the same row, type size and ink. The counts do not
	// share x once the media line has a type of its own; the type labels do.
	if math.Abs(float64(mediaType.X-lineStart.X)) > 0.5 || math.Abs(float64(mediaType.Y-lineStart.Y)) > 0.5 {
		t.Fatalf("the media line starts at %.1f,%.1f; the note line at %.1f,%.1f",
			mediaType.X, mediaType.Y, lineStart.X, lineStart.Y)
	}
	if imageBox.W != noteBox.W || imageBox.H != noteBox.H {
		t.Fatalf("the count is %.1f×%.1f on the media page and %.1f×%.1f on the note page",
			imageBox.W, imageBox.H, noteBox.W, noteBox.H)
	}
	if imageBox.Y != noteBox.Y {
		t.Fatalf("the media count sits at y=%.1f, the note count at y=%.1f", imageBox.Y, noteBox.Y)
	}

	// The page is a document, not a viewer: the view controls belong to the
	// overlay. The document header's own info control still ends on the same
	// column as the note's.
	if _, ok := tt.Find(i18n.ImageZoomIn()); ok {
		t.Fatal("the media page still shows a zoom-in control")
	}
	if _, ok := tt.Find(i18n.ImagePreviewTitle()); ok {
		t.Fatal("the media page still shows a fullscreen control")
	}
	mediaMore, ok := tt.Find(i18n.DocumentMore())
	if !ok {
		t.Fatalf("the media header shows no %q", i18n.DocumentMore())
	}
	if got := mediaMore.X + mediaMore.W; got != headerRight {
		t.Fatalf("the media header's controls end at %.1f, the note header's at %.1f", got, headerRight)
	}
}

// The search pane's recent list is a list of documents, not of Markdown files.
// A picture the app opened is recorded and shown with the same row shape a
// note gets: its file name is the title and its type — "Image" — is the
// caption, with its own picture in the media slot once the store has it.

func TestTheRecentListShowsAnOpenedPicture(t *testing.T) {
	config := t.TempDir()
	t.Setenv("TARN_CONFIG_DIR", config)
	dir := t.TempDir()
	picture := writeImageTabPicture(t, dir, "photo.png")
	note := filepath.Join(dir, "note.md")
	if err := os.WriteFile(note, []byte("# note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := New()
	a.setDependencies(Dependencies{
		RecentItems:     workspace.NewRecentItems(platform.NewRecentStore(filepath.Join(config, "recent.json"))),
		ImageLocalFiles: platform.NewLocalImageFiles(),
	})
	a.setWorkspace(dir)
	a.openNoteInTab(note)
	a.openNoteInTab(picture)

	// The decision must be whole: the picture is recorded and the same recent
	// list shows it. It is not stored and then hidden.
	recorded := false
	for _, entry := range a.storage.recents.Entries() {
		recorded = recorded || entry.Path == picture
	}
	if !recorded {
		t.Fatal("opening the picture did not record it as recent")
	}
	var imageItem int = -1
	items := a.workspaceSearchRecentItems()
	for i, item := range items {
		if item.Path == picture {
			imageItem = i
		}
	}
	if imageItem < 0 {
		t.Fatalf("the recent list omitted the opened picture: %+v", items)
	}
	if got := items[imageItem].Title; got != "photo" {
		t.Fatalf("the picture's row title = %q, want photo (the file name without extension)", got)
	}

	// The pane draws that row: its title, and the caption that names what the
	// row is instead of a Markdown note.
	a.openWorkspaceSearch()
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("photo") {
		t.Fatalf("the recent list drew no row for the picture: %v", tt.Texts())
	}
	if !tt.HasText(i18n.SearchTypeImage()) {
		t.Fatalf("the picture's row has no image caption: %v", tt.Texts())
	}

	// The row also carries the picture in its media slot. The store decodes
	// off the frame path, so the ready bitmap arrives on a later frame.
	deadline := time.Now().Add(5 * time.Second)
	for items[imageItem].Thumbnail == nil {
		if time.Now().After(deadline) {
			t.Fatal("the recent picture never produced a media-slot thumbnail")
		}
		tt.Frame()
		time.Sleep(2 * time.Millisecond)
		items = a.workspaceSearchRecentItems()
		for i, item := range items {
			if item.Path == picture {
				imageItem = i
			}
		}
	}
	if items[imageItem].Thumbnail == nil {
		t.Fatal("the recent picture lost its thumbnail")
	}
}

// Note-only commands on an image tab. An image pane has no editor, so Save,
// Save As and Export are absent from every surface that offers them — the
// strip's document menu, the header's menu, the command palette and the native
// File menu — and the keyboard route that remains does nothing rather than
// reporting a workflow that is not there.

// tabMoreMenu renders just the strip and returns the items its More button
// opens for the active document.
func tabMoreMenu(t *testing.T, a *App) []string {
	t.Helper()
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			ui.Row().Style(style.Height(44), style.NoShrink(true)).Children(func() { a.renderTabsBar() })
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
	header := ui.NewTester(func() {
		noteeditor.RenderHeader(noteeditor.HeaderModel{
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

// TestImageTabPolishShots renders the three states this change is about, at
// two device pixels per DIP in both appearances, when TARN_SHOT_DIR is set:
// an image tab's hover card, the strip's More menu on an image tab, and the
// recent list with a picture in it. Inert otherwise, like TestShots.

func shotTheme(a *App, tt *ui.Tester, dark bool) {
	if dark {
		a.setThemeMode(themeDark)
	} else {
		a.setThemeMode(themeLight)
	}
	tt.SetDark(dark)
	tt.Frame()
	tt.Frame()
}

func writePolishShot(t *testing.T, dir, name string, tt *ui.Tester) {
	t.Helper()
	img := tt.Image()
	if img == nil {
		t.Fatalf("%s: the tester drew no image", name)
	}
	img = shotBackground(img)
	f, err := os.Create(filepath.Join(dir, name+".png"))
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

func polishShotApp(t *testing.T) (*App, string, string) {
	t.Helper()
	config := t.TempDir()
	t.Setenv("TARN_CONFIG_DIR", config)
	t.Setenv("TARN_CACHE_DIR", t.TempDir())
	root := filepath.Join(t.TempDir(), "vault")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	thumbnailShotImage(t, filepath.Join(root, "Sunset.png"), sunset())
	note := filepath.Join(root, "Reading list.md")
	if err := os.WriteFile(note, []byte("# Reading list\n\nA note beside the picture.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, root)
	a.setDependencies(Dependencies{
		RecentItems:     workspace.NewRecentItems(platform.NewRecentStore(filepath.Join(config, "recent.json"))),
		ImageLocalFiles: platform.NewLocalImageFiles(),
	})
	a.setWorkspace(root)
	a.openNoteInTab(note)
	a.openNoteInTab(filepath.Join(root, "Sunset.png"))
	return a, root, note
}

func TestImageTabPolishShots(t *testing.T) {
	dir := os.Getenv("TARN_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_SHOT_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	a, root, _ := polishShotApp(t)
	imagePath := filepath.Join(root, "Sunset.png")
	t.Cleanup(func() {
		if a.workspace.vault != nil {
			_ = a.workspace.vault.Close()
		}
	})

	// The hover card, over a strip that holds a note and a picture so the
	// comparison the state needs is in the same frame.
	strip := func() *ui.Tester {
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetMenuPresentation(ui.PopoverMenus)
			ui.Column().Children(func() {
				ui.Row().Style(style.Height(44), style.NoShrink(true)).Children(func() { a.renderTabsBar() })
			})
		}, 900, 420)
		tt.SetScale(shotScale)
		tt.Frame()
		return tt
	}
	hoverShot := func(dark bool, appearance string) {
		tt := strip()
		shotTheme(a, tt, dark)
		pill := hoverTab(t, a, tt, tabByPath(t, a, "Sunset.png"))
		tt.MoveTo(ui.Point{X: pill.X + pill.W/2, Y: pill.Y + pill.H/2})
		tt.Frame()
		tt.Advance(800 * time.Millisecond)
		if !a.tabs.preview.shown {
			t.Fatalf("%s: the image tab's card did not open", appearance)
		}
		waitTabPreviewPicture(t, tt, a)
		tt.Frame()
		writePolishShot(t, dir, "image-tab-hover-"+appearance, tt)
	}
	hoverShot(true, "dark")
	hoverShot(false, "light")

	// The strip's More menu on the image tab: the note commands are absent,
	// the document ones remain.
	moreShot := func(dark bool, appearance string) {
		a.activateTab(tabByPath(t, a, "Sunset.png"))
		a.panelState.flat, a.panelState.tabsInside = true, true
		tt := strip()
		shotTheme(a, tt, dark)
		// Let the hover card that the previous shot opened finish leaving, so
		// this frame is only about the menu.
		tt.MoveTo(ui.Point{X: 880, Y: 360})
		tt.Advance(500 * time.Millisecond)
		tt.Frame()
		if err := tt.Click(i18n.DocumentMore()); err != nil {
			t.Fatalf("%s: open the strip's More menu: %v", appearance, err)
		}
		tt.Frame()
		writePolishShot(t, dir, "image-tab-more-"+appearance, tt)
	}
	moreShot(true, "dark")
	moreShot(false, "light")

	// The recent list: the picture opened last is first, with its own picture
	// in the media slot and "Image" as its caption.
	recentShot := func(dark bool, appearance string) {
		a.openWorkspaceSearch()
		tt := ui.NewTester(a.View, 1200, 800)
		tt.SetScale(shotScale)
		shotTheme(a, tt, dark)
		deadline := time.Now().Add(5 * time.Second)
		for {
			ready := false
			for _, item := range a.workspaceSearchRecentItems() {
				ready = ready || item.Path == imagePath && item.Thumbnail != nil
			}
			if ready {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: the recent picture never decoded", appearance)
			}
			tt.Frame()
			time.Sleep(2 * time.Millisecond)
		}
		tt.Frame()
		writePolishShot(t, dir, "image-recent-"+appearance, tt)
	}
	recentShot(true, "dark")
	recentShot(false, "light")
}

// An image tab's hover card is the picture, not its bytes read as a page. The
// card decodes the file at its own size and captions it with the source
// dimensions and format; the Markdown miniature never runs for it.

func magentaPixelsIn(t *testing.T, tt *ui.Tester, at ui.Rect) int {
	t.Helper()
	img := tt.Image()
	if img == nil {
		t.Fatal("no frame")
	}
	b := img.Bounds()
	count := 0
	for y := max(int(at.Y), b.Min.Y); y < min(int(at.Y+at.H), b.Max.Y); y++ {
		for x := max(int(at.X), b.Min.X); x < min(int(at.X+at.W), b.Max.X); x++ {
			c := img.RGBAAt(x, y)
			if c.R > 200 && c.G < 80 && c.B > 200 {
				count++
			}
		}
	}
	return count
}

// waitTabPreviewPicture pumps frames until the card's decode publishes a
// bitmap, the way a real window would redraw on the loader's invalidation.
func waitTabPreviewPicture(t *testing.T, tt *ui.Tester, a *App) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if a.tabs.preview.picture.bitmap() != nil {
			tt.Frame()
			return
		}
		if time.Now().After(deadline) {
			asset := a.tabs.preview.picture.asset
			if asset == nil {
				t.Fatal("the image tab's preview never started a decode")
			}
			t.Fatalf("the image tab's preview never decoded its picture: loaded=%v failed=%v err=%v",
				asset.Loaded(), asset.Failed(), asset.Failure())
		}
		tt.Advance(20 * time.Millisecond)
		time.Sleep(2 * time.Millisecond)
	}
}

func TestAnImageTabsHoverCardIsAPictureWithItsFacts(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(path)

	tt := tabPreviewWindow(a, 640, 420)
	capturesBefore := tabPreviewSnapshotBuilds
	pill := hoverTab(t, a, tt, tabByPath(t, a, "photo.png"))
	tt.MoveTo(ui.Point{X: pill.X + pill.W/2, Y: pill.Y + pill.H/2})
	tt.Frame()
	tt.Advance(800 * time.Millisecond)

	if !a.tabs.preview.shown {
		t.Fatal("the image tab's card did not open")
	}
	if got := a.tabs.preview.picture.path; got == "" {
		t.Fatalf("the card holds no picture; snapshot=%+v", a.tabs.preview.snapshot)
	}
	// The card must not have read the image bytes as a page: no snapshot may
	// exist for this tab, and the page-frame counter must not have moved.
	if canvas := a.tabs.preview.snapshot.canvas; canvas != nil {
		t.Fatal("the image tab built a page snapshot")
	}
	if got := tabPreviewSnapshotBuilds; got != capturesBefore {
		t.Fatalf("the image tab painted a page frame: %d builds, want %d", got, capturesBefore)
	}

	waitTabPreviewPicture(t, tt, a)
	// 80 x 60 is the width and height writeImageTabPicture creates.
	if want := "80 × 60 · PNG"; !tt.HasText(want) {
		t.Fatalf("the card has no %q caption: %v", want, tt.Texts())
	}
	at := a.tabs.preview.at
	if got := magentaPixelsIn(t, tt, at); got == 0 {
		t.Fatalf("the card at %+v draws no picture pixels", at)
	}
}

// The vault's move surface, seen from the tabs: a rename, a move into another
// folder, a move out of the vault and a delete must leave every tab pointing at
// the file it actually shows — pictures included, since an image tab has no
// note editor path for the old focused-pane relocation to carry.

// assertImageTabStillShows renders the window and checks the picture itself:
// following the path is only useful if the viewer followed it too.
func assertImageTabStillShows(t *testing.T, a *App) {
	t.Helper()
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if got := magentaPixels(t, tt); got == 0 {
		t.Fatal("the image tab no longer draws its picture after the move")
	}
}

func TestRenamingAnImageTabMovesItsPath(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(path)
	tab, pane := imageTabPane(t, a, path)

	a.commitTreeRename("photo.png", "renamed.png")
	renamed := filepath.Join(dir, "renamed.png")

	if _, _, ok := a.tabForPath(path); ok {
		t.Fatal("a tab still shows the path the picture left")
	}
	movedTab, movedPane, ok := a.tabForPath(renamed)
	if !ok || movedTab != tab.ID || movedPane != pane {
		t.Fatalf("tab after rename = %q/%q ok=%v, want %q/%q", movedTab, movedPane, ok, tab.ID, pane)
	}
	if got := a.imagePanePath(pane); got != renamed {
		t.Fatalf("image pane shows %q, want %q", got, renamed)
	}
	if a.sidebar.selectedPath != renamed {
		t.Fatalf("selection = %q, want %q", a.sidebar.selectedPath, renamed)
	}
	updated, ok := a.tabByID(tab.ID)
	if !ok {
		t.Fatal("the image tab disappeared")
	}
	if got := a.tabTitle(updated); got != "renamed" {
		t.Fatalf("tab title = %q, want renamed", got)
	}
	assertImageTabStillShows(t, a)
}

// TestRenamingANoteMovesABackgroundTabsPath is the note half of the same
// hole: the old relocation only followed the focused editor, so a rename of a
// background tab's note left that tab on a path that no longer existed.
func TestRenamingANoteMovesABackgroundTabsPath(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"alpha.md": "---\ntitle: Alpha\n---\n\nalpha body\n",
		"beta.md":  "---\ntitle: Beta\n---\n\nbeta body\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	alpha := filepath.Join(dir, "alpha.md")
	beta := filepath.Join(dir, "beta.md")
	a.openNoteInTab(alpha)
	a.openNoteInTab(beta)
	alphaTab, _, ok := a.tabForPath(alpha)
	if !ok {
		t.Fatal("the first note has no tab")
	}
	a.activateTab(alphaTab)

	a.commitTreeRename("beta.md", "gamma.md")
	gamma := filepath.Join(dir, "gamma.md")

	_, betaPane, ok := a.tabForPath(gamma)
	if !ok {
		t.Fatal("the background note's tab did not follow its rename")
	}
	if _, _, ok := a.tabForPath(beta); ok {
		t.Fatal("the background tab still shows the old note path")
	}
	if open := a.workspace.paneDocuments[betaPane]; open == nil || open.content == nil {
		t.Fatal("the moved note pane has no live editor")
	} else if got := open.content.Snapshot().Path; got != gamma {
		t.Fatalf("the background editor still shows %q, want %q", got, gamma)
	}
	if got := a.documentPath(); got != alpha {
		t.Fatalf("the focused note moved too: %q, want %q", got, alpha)
	}
}

func TestMovingAnImageTabIntoAFolderMovesItsPath(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	folder := filepath.Join(dir, "Album")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(path)
	tab, pane := imageTabPane(t, a, path)

	a.moveTreeEntries([]string{path}, folder)
	moved := filepath.Join(folder, "photo.png")

	movedTab, movedPane, ok := a.tabForPath(moved)
	if !ok || movedTab != tab.ID || movedPane != pane {
		t.Fatalf("tab after folder move = %q/%q ok=%v, want %q/%q", movedTab, movedPane, ok, tab.ID, pane)
	}
	if _, _, ok := a.tabForPath(path); ok {
		t.Fatal("the tab still shows the picture's old path")
	}
	if got := a.imagePanePath(pane); got != moved {
		t.Fatalf("image pane shows %q, want %q", got, moved)
	}
	assertImageTabStillShows(t, a)
}

// TestTrashingAnImageTabClosesIt: the tree's delete moves the file into the
// vault's own .trash, where no tab can show it. Closing is the existing trash
// behaviour for notes and the same rule for a picture.
func TestTrashingAnImageTabClosesIt(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(path)
	_, pane := imageTabPane(t, a, path)

	a.trashVaultItem("photo.png")

	if len(a.workspace.state.Tabs) != 0 {
		t.Fatalf("the trashed picture kept %d tabs: %+v", len(a.workspace.state.Tabs), a.workspace.state.Tabs)
	}
	if a.imagePanePath(pane) != "" {
		t.Fatal("the trashed picture's pane is still live")
	}
	if a.imageDocumentOpen() {
		t.Fatal("the trashed picture is still the shown document")
	}
}

// TestAnAgentTrashClosesTheImageTab covers the same delete arriving from the
// agent rather than the tree: the mutation names the file, and the tab for it
// must close instead of keeping a path that no longer exists.
func TestAnAgentTrashClosesTheImageTab(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(path)
	_, pane := imageTabPane(t, a, path)

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	a.handleAgentWorkspaceMutation(applicationagent.WorkspaceMutation{
		Kind: applicationagent.WorkspaceDocumentsTrashed, Trashed: []string{path},
	})

	if len(a.workspace.state.Tabs) != 0 {
		t.Fatalf("the deleted picture kept %d tabs: %+v", len(a.workspace.state.Tabs), a.workspace.state.Tabs)
	}
	if a.imagePanePath(pane) != "" {
		t.Fatal("the deleted picture's pane is still live")
	}
}

// TestMovingAnImageTabOutOfTheVaultClosesIt: a document outside the active
// vault is not one a tab may show, so the tab closes through the same close
// path a click on its × takes.
func TestMovingAnImageTabOutOfTheVaultClosesIt(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(path)
	_, pane := imageTabPane(t, a, path)

	outside := t.TempDir()
	if err := os.Rename(path, filepath.Join(outside, "photo.png")); err != nil {
		t.Fatal(err)
	}
	a.applyTreeMoves([]vaultfileapp.FileMove{{Source: path, Target: filepath.Join(outside, "photo.png")}})

	if len(a.workspace.state.Tabs) != 0 {
		t.Fatalf("the out-of-vault picture kept %d tabs: %+v", len(a.workspace.state.Tabs), a.workspace.state.Tabs)
	}
	if a.imagePanePath(pane) != "" {
		t.Fatal("the out-of-vault picture's pane is still live")
	}
}

// The tree marks the document the window shows. A picture tab is a shown
// document, so its own row stays selected exactly as a note tab's does.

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

// Integration coverage for image notes as ordinary workspace tabs: the sidebar
// opens one, a session restores one, and opening the same picture twice focuses
// the tab it already has instead of duplicating it.

// writeImageTabPicture writes a solid magenta PNG: the colour is unlike the
// accent, the paper and the chrome, so a thumbnail drawn from it is countable
// in a rendered strip.
func writeImageTabPicture(t *testing.T, dir, name string) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 80, 60))
	for y := range 60 {
		for x := range 80 {
			img.SetRGBA(x, y, color.RGBA{R: 250, G: 20, B: 245, A: 255})
		}
	}
	path := filepath.Join(dir, name)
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
	return path
}

func magentaPixels(t *testing.T, tt *ui.Tester) int {
	t.Helper()
	img := tt.Image()
	if img == nil {
		t.Fatal("no frame")
	}
	count := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.R > 200 && c.G < 80 && c.B > 200 {
				count++
			}
		}
	}
	return count
}

// imageTabPane returns the one tab whose pane shows path, and that pane.
func imageTabPane(t *testing.T, a *App, path string) (workspace.Tab, workspace.PaneID) {
	t.Helper()
	tabID, paneID, ok := a.tabForPath(path)
	if !ok {
		t.Fatalf("no tab for %q; tabs=%+v", path, a.workspace.state.Tabs)
	}
	tab, ok := a.tabByID(tabID)
	if !ok {
		t.Fatalf("tab %q is absent from the workspace", tabID)
	}
	return tab, paneID
}

func isImageContent(t *testing.T, a *App, pane workspace.PaneID) bool {
	t.Helper()
	handle := a.workspace.host.PaneHandle(pane)
	if handle.IsZero() {
		return false
	}
	isImage := false
	err := a.windowing.windows.WithContent(handle, func(content hostingui.Content) error {
		_, isImage = content.(*noteeditor.MediaContent)
		return nil
	})
	if err != nil {
		t.Fatalf("pane %q has no live content: %v", pane, err)
	}
	return isImage
}

// TestImageNoteFromTheSidebarOpensAsATab: one click on a picture in the tree
// leaves exactly one image tab, whose pane body is the image document and whose
// leading icon is the picture's thumbnail.
func TestImageNoteFromTheSidebarOpensAsATab(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()

	row, ok := tt.Find("photo.png")
	if !ok {
		t.Fatalf("image row missing from the tree: %v", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: row.X + 4, Y: row.Y + row.H/2})
	tt.Frame()

	if got := len(a.workspace.state.Tabs); got != 1 {
		t.Fatalf("opening an image from the sidebar left %d tabs, want 1: %+v", got, a.workspace.state.Tabs)
	}
	tab, pane := imageTabPane(t, a, path)
	if tab.ID != a.workspace.state.ActiveTab {
		t.Fatalf("image tab %q is not active; active=%q", tab.ID, a.workspace.state.ActiveTab)
	}
	if !a.imageDocumentOpen() || a.imageDocumentPath() != path {
		t.Fatalf("image document open=%v path=%q, want %q", a.imageDocumentOpen(), a.imageDocumentPath(), path)
	}
	if a.noteEditor() != nil {
		t.Fatal("the image pane exposed a note editor")
	}
	if !isImageContent(t, a, pane) {
		t.Fatal("the tab's body is not the image document")
	}
	if a.imagePreviewOpen() {
		t.Fatal("opening an image from the tree opened the global preview")
	}
	if tt.HasText("无法解码此图片格式") {
		t.Fatal("a valid picture rendered as an undecodable image document")
	}

	// The tab's leading icon is the picture once the shared loader has it.
	deadline := time.Now().Add(5 * time.Second)
	for a.thumbnailFor(path) == nil {
		if time.Now().After(deadline) {
			t.Fatal("the app never produced a thumbnail for the image tab")
		}
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	strip := tabStripWindow(a)
	strip.Frame()
	if got := magentaPixels(t, strip); got == 0 {
		t.Fatal("the image tab's thumbnail is not drawn in the strip")
	}
}

// TestAnImageTabRestoresAsAnImageTab: the durable session stores only the
// pane's path, yet a restored image tab must come back as an image tab with its
// title, thumbnail lookup and the image viewer as its body.
func TestAnImageTabRestoresAsAnImageTab(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	state := workspace.State{
		Version: 1, VaultPath: dir, ActiveTab: "tab-1",
		Tabs: []workspace.Tab{{
			ID: "tab-1", ActivePaneID: "pane-1",
			Layout: workspace.Leaf(workspace.Pane{ID: "pane-1", Document: workspace.Document{Path: path}}),
		}},
	}
	repository := &imageTabWorkspaceRepository{state: state}
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	t.Setenv("TARN_CACHE_DIR", t.TempDir())
	a := NewWithDependencies(Dependencies{
		Workspace: repository, ImageLocalFiles: platform.NewLocalImageFiles(),
	})

	if got := len(a.workspace.state.Tabs); got != 1 {
		t.Fatalf("restored %d tabs, want 1", got)
	}
	tab, pane := imageTabPane(t, a, path)
	if title := a.tabTitle(tab); title != "photo" {
		t.Fatalf("restored image tab title = %q, want photo", title)
	}
	if a.home.visible {
		t.Fatal("the restored image tab was hidden behind the collection home")
	}
	if !a.imageDocumentOpen() || a.imageDocumentPath() != path {
		t.Fatalf("restored image document open=%v path=%q, want %q", a.imageDocumentOpen(), a.imageDocumentPath(), path)
	}
	if !isImageContent(t, a, pane) {
		t.Fatal("the restored tab's body is not the image document")
	}
	deadline := time.Now().Add(5 * time.Second)
	for a.thumbnailFor(path) == nil {
		if time.Now().After(deadline) {
			t.Fatal("the restored image tab has no thumbnail")
		}
		time.Sleep(5 * time.Millisecond)
	}

	// An ordinary persist round-trips the image tab: the serialised state keeps
	// its path and the session restores it again as an image tab.
	if err := a.workspaceRestorer.Persist(a.workspace.state); err != nil {
		t.Fatalf("persist restored image tab: %v", err)
	}
	if got := repository.state.Tabs; len(got) != 1 || got[0].Panes()[0].Document.Path != path {
		t.Fatalf("serialised image tab = %+v, want path %q", got, path)
	}
}

// TestOpeningTheSameImageTwiceFocusesItsTab: a second open is a tab switch, not
// a second tab.
func TestOpeningTheSameImageTwiceFocusesItsTab(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	other := writeImageTabPicture(t, dir, "other.png")
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(path)
	first, firstPane := imageTabPane(t, a, path)
	a.openNoteInTab(other)
	if a.workspace.state.ActiveTab == first.ID {
		t.Fatal("opening another image did not move the active tab")
	}
	a.openNoteInTab(path)

	if got := len(a.workspace.state.Tabs); got != 2 {
		t.Fatalf("opening the same image twice left %d tabs, want 2", got)
	}
	tab, pane := imageTabPane(t, a, path)
	if tab.ID != first.ID || pane != firstPane {
		t.Fatalf("reopening focused tab %q pane %q, want %q %q", tab.ID, pane, first.ID, firstPane)
	}
	if a.workspace.state.ActiveTab != first.ID {
		t.Fatalf("active tab = %q, want the existing image tab %q", a.workspace.state.ActiveTab, first.ID)
	}
	if !a.imageDocumentOpen() || a.imageDocumentPath() != path {
		t.Fatalf("the focused image tab is not showing its picture: open=%v path=%q", a.imageDocumentOpen(), a.imageDocumentPath())
	}
}

// imageTabWorkspaceRepository is the smallest durable workspace store a
// startup restore needs.
type imageTabWorkspaceRepository struct{ state workspace.State }

func (r *imageTabWorkspaceRepository) Load() (workspace.State, error) { return r.state, nil }
func (r *imageTabWorkspaceRepository) Save(state workspace.State) error {
	r.state = state
	return nil
}

// TestImageTabClosesReordersAndNamesItsWindow: the strip treats an image pill
// as a tab for its close button, its drag reorder and a torn-out window's
// title, none of which is a Markdown-only path.
func TestImageTabClosesReordersAndNamesItsWindow(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	note := filepath.Join(dir, "note.md")
	if err := os.WriteFile(note, []byte("# note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(note)
	a.openNoteInTab(path)
	imageTab, _ := imageTabPane(t, a, path)

	// A window torn out with the image tab is named for the picture.
	if got := a.windowTitle(&windowSession{WindowSession: applicationwindow.NewWindowSession("image-window", imageTab.ID, "", false)}); got != "photo" {
		t.Fatalf("image tab window title = %q, want photo", got)
	}

	// Drag the image pill onto the note pill: the strip's ordinary reorder
	// moves the image tab, thumbnail and all.
	strip := tabStripWindow(a)
	imagePill, ok := strip.Find("photo")
	if !ok {
		t.Fatalf("image pill missing; texts=%v", strip.Texts())
	}
	notePill, ok := strip.Find("note")
	if !ok {
		t.Fatalf("note pill missing; texts=%v", strip.Texts())
	}
	dragBetween(strip, imagePill, ui.Rect{X: notePill.X + 2, Y: notePill.Y, W: 2, H: notePill.H})
	if tabs := a.workspace.state.Tabs; len(tabs) != 2 || tabs[0].ID != imageTab.ID {
		t.Fatalf("after the drag tabs = %+v, want the image tab first", tabs)
	}

	// The close button is the strip's own: closing it leaves the note tab and
	// the image is no longer the shown document.
	a.closeTab(imageTab.ID)
	if _, ok := a.tabByID(imageTab.ID); ok {
		t.Fatal("closing the image tab left it in the workspace")
	}
	if a.imageDocumentOpen() {
		t.Fatal("the closed image tab is still the shown document")
	}
	if a.documentPath() != note {
		t.Fatalf("after closing the image tab the shown note is %q, want %q", a.documentPath(), note)
	}
}

// TestTheAssistantImageOpenTakesTheSharedMediaTab: a caller that is not the
// tab strip — today the assistant's explicit image effect — opens the picture
// through the same tab transition every other open takes. The note keeps its
// own tab, so closing the picture returns to it: that is what the deleted
// focused-pane viewer did when its overlay closed.
func TestTheAssistantImageOpenTakesTheSharedMediaTab(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	note := filepath.Join(dir, "note.md")
	if err := os.WriteFile(note, []byte("# note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	// The file-tree harness installs the vault directly, so the workspace
	// session still has no vault path; closing a tab restores through it and
	// would drop every tab. Set it the way a real workspace switch does.
	if _, err := a.workspace.session.SwitchVault(dir, ""); err != nil {
		t.Fatal(err)
	}
	a.workspace.state = a.workspace.session.Snapshot()
	a.openNoteInTab(note)
	noteTab := a.workspace.state.ActiveTab
	tabsBefore := len(a.workspace.state.Tabs)

	a.openImageDocument(path, true)
	if !a.imageDocumentOpen() || a.imageDocumentPath() != path {
		t.Fatalf("assistant image open=%v path=%q, want %q", a.imageDocumentOpen(), a.imageDocumentPath(), path)
	}
	if got := len(a.workspace.state.Tabs); got != tabsBefore+1 {
		t.Fatalf("the assistant image open left %d tabs, want %d", got, tabsBefore+1)
	}
	if _, ok := a.tabByID(noteTab); !ok {
		t.Fatal("the assistant image open took the note's tab")
	}
	imageTab, imagePane := imageTabPane(t, a, path)
	if imageTab.ID == noteTab {
		t.Fatal("the image replaced the note's own tab")
	}
	if !isImageContent(t, a, imagePane) {
		t.Fatal("the image tab's pane body is not the note editor's media page")
	}

	a.closeTab(imageTab.ID)
	if a.imageDocumentOpen() {
		t.Fatal("the closed image tab is still the shown document")
	}
	if got := a.workspace.state.ActiveTab; got != noteTab {
		t.Fatalf("closing the picture left tab %q active, want the note's %q", got, noteTab)
	}
}

// TestAnImageTabLeavesLoadingWhenTheDecodeFinishes: the picture decodes off
// the frame, so the page must draw the still once the body reports it. Before
// the media body carried the load callback an image tab stayed on the loading
// label until some other part of the window asked for a frame.
func TestAnImageTabLeavesLoadingWhenTheDecodeFinishes(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	tt := ui.NewTester(a.View, 1200, 800)
	a.openNoteInTab(path)
	_, pane := imageTabPane(t, a, path)
	open := a.surfaces.imagePanes[pane]
	if open == nil || open.content == nil {
		t.Fatal("the image tab has no media body")
	}
	deadline := time.Now().Add(15 * time.Second)
	for !open.content.State().Loaded() {
		if time.Now().After(deadline) {
			t.Fatal("the picture never finished loading")
		}
		tt.Advance(16 * time.Millisecond)
	}
	tt.Frame()
	tt.Frame()
	if tt.HasText(i18n.ImageLoading()) {
		t.Fatalf("the decoded picture still shows %q", i18n.ImageLoading())
	}
	if !tt.HasText(i18n.ImageOpenPreview()) {
		t.Fatalf("the decoded picture did not replace the status: %q", tt.Texts())
	}
}

// TestAnImageTabRendersInATornOutWindow: a second window showing the image
// tab draws the image viewer in its own pane, header and zoom controls
// included, without falling back to the note surface.
func TestAnImageTabRendersInATornOutWindow(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(path)
	imageTab, imagePane := imageTabPane(t, a, path)
	opened := recordWindows(a)
	a.openTabWindow(imageTab.ID, "")
	if len(*opened) != 1 {
		t.Fatalf("opened %d windows, want 1", len(*opened))
	}
	session := (*opened)[0]
	if session.Pane != imagePane {
		t.Fatalf("the window shows pane %q, want %q", session.Pane, imagePane)
	}
	if got := a.windowTitle(session); got != "photo" {
		t.Fatalf("the torn-out image window title = %q, want photo", got)
	}
	view := ui.NewTester(a.viewFor(session), 900, 700)
	view.Frame()
	if view.HasText("无法解码此图片格式") {
		t.Fatal("the torn-out window rendered the image as undecodable")
	}
	// The torn-out media page is a document, not a viewer: its picture opens
	// the overlay, and the zoom/fit controls are not on the page.
	if !view.HasText(i18n.ImageOpenPreview()) {
		t.Fatalf("the torn-out window has no media picture: %q", view.Texts())
	}
	for _, label := range []string{i18n.ImageZoomOut(), i18n.ImageZoomIn(), i18n.ImageFitWindow()} {
		if view.HasText(label) {
			t.Fatalf("the torn-out media page still shows the %q control", label)
		}
	}
}

// TestHistoryReturnsToAnImageTab: an image tab is a navigation target like a
// note, so back/forward reach it through the same tab switch.
func TestHistoryReturnsToAnImageTab(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	note := filepath.Join(dir, "note.md")
	if err := os.WriteFile(note, []byte("# note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(note)
	a.openNoteInTab(path)
	if !a.imageDocumentOpen() || a.imageDocumentPath() != path {
		t.Fatalf("the image is not the shown document: open=%v path=%q", a.imageDocumentOpen(), a.imageDocumentPath())
	}

	a.navigateDocumentHistory(-1)
	if a.documentPath() != note || a.imageDocumentOpen() {
		t.Fatalf("back showed path=%q image=%v, want %q", a.documentPath(), a.imageDocumentOpen(), note)
	}
	a.navigateDocumentHistory(1)
	if !a.imageDocumentOpen() || a.imageDocumentPath() != path {
		t.Fatalf("forward did not return to the image: open=%v path=%q", a.imageDocumentOpen(), a.imageDocumentPath())
	}
}

// TestTheSamePictureConvergesOnTheLadder is the audit's "same source, 8+
// widths" scenario, measured against the real surface geometry on a 2x
// 1512-DIP window with the production page column:
//
//	tab / file-tree thumbnail   14 DIP  (thumbnail.SlotSize)
//	file-tree hover card       280 DIP  (filetree.imageHoverDIP)
//	home grid card             174 DIP  (decode is pinned to the family cap,
//	                                     vaulthome.gridCardStretchCap 212 less
//	                                     paper and reading padding; cards draw
//	                                     147-172 DIP)
//	link image hover           280 DIP  (app.go linkPreviewPorts)
//	tab hover preview          285 DIP  (tabPreviewCardWidth)
//	editor page                696 DIP  (theme.MainColumn)
//	image document             696 DIP  (the page tier, noteeditor.MediaState.Open)
//	preview overlay            1432 DIP (window less preview.FitScale's 80)
//
// Before the ladder every surface handed its own device pixels to the loader:
// six distinct decodes, and the page surfaces disagreed by 96 px. With one
// ladder the same picture decodes at 28, 384, 576, 1440 and 2880: five widths
// for eight placements, four of them loader decodes (the 28 px icon belongs to
// the thumbnail store's own tiny budget).
func TestTheSamePictureConvergesOnTheLadder(t *testing.T) {
	defer imagebitmap.SetDeviceScale(imagebitmap.DefaultDeviceScale)
	imagebitmap.SetDeviceScale(2)

	const (
		windowDIP   = float32(1512)
		deviceScale = 2
	)
	// The home card decodes at its family cap, not the live column: a reflow
	// between 186 and 210 DIP must not change the decode key.
	cardWidth := float32(212) // vaulthome.gridCardStretchCap
	cardContent := peek.ContentWidthAt(cardWidth, peek.GridSurface)

	type surface struct {
		name string
		// dip is the DIP box the surface requests today.
		dip float32
		// beforeDIP is the box it requested before the ladder (zero means the
		// same). The image document used its own content box rather than the
		// page column, which is why its pixels did not share with the editor's.
		beforeDIP float32
		// store is the thumbnail store's tiny-budget slot, not a loader decode.
		store bool
	}
	surfaces := []surface{
		{name: "tab thumbnail", dip: thumbnail.SlotSize, store: true},
		{name: "file-tree hover", dip: 280},
		{name: "home card", dip: cardContent},
		{name: "link image hover", dip: 280},
		{name: "tab hover preview", dip: tabPreviewCardWidth(windowDIP)},
		{name: "editor page", dip: theme.MainColumn},
		{name: "image document", dip: theme.MainColumn, beforeDIP: theme.MainColumn - 2*24},
		{name: "preview overlay", dip: windowDIP - 80},
	}

	before := make(map[int]bool)
	after := make(map[int]bool)
	loaderWidths := make(map[int]bool)
	for _, s := range surfaces {
		drawn := int(math.Ceil(float64(s.dip) * deviceScale))
		beforeDIP := s.dip
		if s.beforeDIP > 0 {
			beforeDIP = s.beforeDIP
		}
		before[int(math.Ceil(float64(beforeDIP)*deviceScale))] = true
		width := imagebitmap.TargetWidth(s.dip)
		if width < drawn {
			t.Errorf("%s draws %d device px but decodes %d: drawing would upscale", s.name, drawn, width)
		}
		if next := imagebitmap.TargetWidth(float32(width) / deviceScale); next != width {
			t.Errorf("%s asks for %d, which is not a canonical bucket (would round to %d)", s.name, width, next)
		}
		after[width] = true
		if !s.store {
			loaderWidths[width] = true
		}
		t.Logf("%-20s %6.1f DIP -> draws %4d px -> decodes %4d px (%+.1f%% width, %+.1f%% pixels)",
			s.name, s.dip, drawn, width,
			100*(float64(width)/float64(drawn)-1),
			100*((float64(width)/float64(drawn))*(float64(width)/float64(drawn))-1))
	}

	beforeWidths := keys(before)
	afterWidths := keys(after)
	t.Logf("distinct decode widths before the ladder: %d %v", len(beforeWidths), beforeWidths)
	t.Logf("distinct decode widths after the ladder:  %d %v", len(afterWidths), afterWidths)

	if want := []int{28, 384, 576, 1440, 2880}; !slices.Equal(afterWidths, want) {
		t.Fatalf("the scenario decodes at %v, want the documented set %v", afterWidths, want)
	}
	// The loader-decoded surfaces are the four tiers; the icon slot keeps the
	// thumbnail store's separate tiny budget.
	if want := []int{384, 576, 1440, 2880}; !slices.Equal(keys(loaderWidths), want) {
		t.Fatalf("loader surfaces decode at %v, want %v", keys(loaderWidths), want)
	}

	// The pairs that used to differ now share one loader cache entry, keyed by
	// the bucket: opening the same picture in the editor and its image
	// document, or hovering it in the tree and in a link, is one decode.
	pageKey := images.AssetKey{Kind: images.AssetFile, Value: "/vault/photo.jpg", Width: imagebitmap.TargetWidth(theme.MainColumn)}
	documentKey := images.AssetKey{Kind: images.AssetFile, Value: "/vault/photo.jpg", Width: imagebitmap.TargetWidth(theme.MainColumn)}
	if pageKey != documentKey {
		t.Fatalf("page key %+v and document key %+v are separate entries", pageKey, documentKey)
	}
	hoverKey := images.AssetKey{Kind: images.AssetFile, Value: "/vault/photo.jpg", Width: imagebitmap.TargetWidth(280)}
	if hoverKey != (images.AssetKey{Kind: images.AssetFile, Value: "/vault/photo.jpg", Width: imagebitmap.TargetWidth(tabPreviewCardWidth(windowDIP))}) {
		t.Fatal("the file-tree hover and the tab hover preview do not share a decode")
	}

	// A search row's own slot is the tiny thumbnail tier as well; include it
	// so a future policy change that quietly moves it shows up here.
	if got, want := imagebitmap.TargetWidth(searchui.SlotSize), 80; got != want {
		t.Fatalf("the search row decodes %d, want its drawn %d", got, want)
	}
}

// keys returns the sorted keys of a set, so a failure prints a stable list.
func keys(set map[int]bool) []int {
	out := make([]int, 0, len(set))
	for width := range set {
		out = append(out, width)
	}
	slices.Sort(out)
	return out
}

func TestImagePreviewOwnsEscapeBeforeFileTreeActions(t *testing.T) {
	root := keyTestWorkspace(t)
	a := newFileTreeTestApp(t, root)
	a.setWorkspace(root)
	a.focusPanel(interactions.PanelIDFiles)
	a.openImagePreview(filepath.Join(root, "missing.png"))
	tt := ui.NewTester(a.View, 1000, 720)
	tt.Frame()
	a.features.lastPanelAction = ""

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.imagePreviewOpen() {
		t.Fatal("Escape did not close the image preview")
	}
	if a.features.lastPanelAction != "" {
		t.Fatalf("Escape also dispatched a file-tree action %q", a.features.lastPanelAction)
	}
}
