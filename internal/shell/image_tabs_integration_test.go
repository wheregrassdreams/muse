package shell

// Integration coverage for image notes as ordinary workspace tabs: the sidebar
// opens one, a session restores one, and opening the same picture twice focuses
// the tab it already has instead of duplicating it.

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	applicationwindow "github.com/wheregrassdreams/tarn/internal/application/window"
	"github.com/wheregrassdreams/tarn/internal/core/workspace"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/shell/features/imagepage"
	hostingui "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	"github.com/wheregrassdreams/tarn/platform"
)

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
		_, isImage = content.(*imagepage.Content)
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
	tt.ClickAt(row.X+4, row.Y+row.H/2)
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
	if got := a.windowTitle(&windowSession{Session: applicationwindow.NewSession("image-window", imageTab.ID, "", false)}); got != "photo" {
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

// TestTheFocusedPaneImagePathStillReachesTheController: a caller that is not
// the tab strip — today the assistant's explicit image effect — keeps the old
// focused-pane viewer and does not create a tab.
func TestTheFocusedPaneImagePathStillReachesTheController(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	note := filepath.Join(dir, "note.md")
	if err := os.WriteFile(note, []byte("# note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(note)
	tabsBefore := len(a.workspace.state.Tabs)

	a.openImageDocument(path, true)
	if got := len(a.workspace.state.Tabs); got != tabsBefore {
		t.Fatalf("the focused-pane image path created a tab: %d tabs, want %d", got, tabsBefore)
	}
	if !a.imageDocumentOpen() || a.imageDocumentPath() != path {
		t.Fatalf("focused-pane image open=%v path=%q, want %q", a.imageDocumentOpen(), a.imageDocumentPath(), path)
	}
	if a.surfaces.imageDocument.Handle().IsZero() {
		t.Fatal("the focused-pane image content has no host handle")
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
