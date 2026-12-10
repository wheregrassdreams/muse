package shell

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/internal/core/workspace"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/markdown/images"
	imagepageui "github.com/wheregrassdreams/tarn/internal/shell/features/imagepage"
	workspaceui "github.com/wheregrassdreams/tarn/internal/shell/panes/workspace"
	hostingui "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
)

// paneImage is one workspace pane showing an image document. The image is a
// normal pane surface now, so a picture tab owns its own viewer instead of
// borrowing the focused note pane. The content identity is kept so a replaced
// surface cannot release the one that replaced it.
type paneImage struct {
	path    string
	content *imagepageui.Content
}

// openImagePane creates the image document surface for one workspace pane.
// It is the image sibling of openWorkspacePane's note editor: the tab host
// only names a path, and the same viewer the focused-pane image used renders
// the pane body, zoom and pan included.
func (a *App) openImagePane(request workspaceui.PaneRequest) (hostingui.Handle, error) {
	if a == nil || a.windowing.windows == nil {
		return hostingui.Handle{}, errors.New("nativeui: workspace window host is unavailable")
	}
	surface := a.imageSurfaceOptions()
	surface.LocalFiles = a.storage.imageFiles
	var content *imagepageui.Content
	surface.OnClose = func() { a.releasePaneImage(request.PaneID, content) }
	content, hasImage := imagepageui.NewContent(request.Path, a.storage.imageCache, surface)
	handle, err := a.windowing.windows.Open(content, hostingui.Placement{
		Host: workspaceui.MainHost, Pane: hostingui.PaneID(request.PaneID), Layer: hostingui.PaneContent,
	})
	if err != nil {
		content.Close()
		return hostingui.Handle{}, err
	}
	if a.surfaces.imagePanes == nil {
		a.surfaces.imagePanes = make(map[workspace.PaneID]*paneImage)
	}
	a.surfaces.imagePanes[request.PaneID] = &paneImage{path: request.Path, content: content}
	if request.Focused {
		a.workspace.activePane = request.PaneID
		a.selectImageDocument(request.Path)
	}
	if !hasImage {
		a.notice(i18n.ImageDecodeError(filepath.Base(request.Path)))
	}
	a.invalidate()
	return handle, nil
}

// releasePaneImage forgets one pane's image surface when it closes. The
// identity check keeps a replaced surface from releasing its successor, which
// the window host opens before it closes the old content.
func (a *App) releasePaneImage(pane workspace.PaneID, content *imagepageui.Content) {
	if a == nil || a.surfaces.imagePanes == nil {
		return
	}
	open := a.surfaces.imagePanes[pane]
	if open == nil || (content != nil && open.content != content) {
		return
	}
	delete(a.surfaces.imagePanes, pane)
	a.invalidate()
}

// imagePanePath is the image one live pane shows, or "" for a note pane.
func (a *App) imagePanePath(pane workspace.PaneID) string {
	if a == nil || a.surfaces.imagePanes == nil {
		return ""
	}
	open := a.surfaces.imagePanes[pane]
	if open == nil || open.content == nil || open.content.IsClosed() {
		return ""
	}
	return open.path
}

// selectImageDocument makes the media document the app's selected document.
// The properties sheet is not closed: a media document has its own projection,
// and switching to it re-projects the open sheet from a note's facts to the
// picture's. The panel stays where the reader left it.
func (a *App) selectImageDocument(path string) {
	if a == nil {
		return
	}
	if a.features.properties != nil {
		a.features.properties.CancelEdit()
	}
	if path != "" {
		a.sidebar.selectedPath = path
	}
}

// imageSurfaceOptions is the surface the media document draws in either home:
// the focused-pane viewer and a media tab share the header, metadata line,
// backlinks, preview and copy actions, so only the placement differs.
func (a *App) imageSurfaceOptions() imagepageui.SurfaceOptions {
	return imagepageui.SurfaceOptions{
		Header:       func(c *ui.Context) { a.renderEditorHeader(c, a.panelState.flat) },
		HeaderHeight: func(c *ui.Context) float32 { return a.headerH(c) },
		HeaderFloats: func() bool { return a.panelState.flat },
		PageTopInset: func(c *ui.Context) float32 { return a.pageTopInset(c) },
		// The line above the page is the note's component. It is projected from
		// this pane's own path, not from the active document: a background
		// picture pane must not wear the focused note's type or links.
		DocumentType:  func() string { return i18n.MediaDocumentType() },
		BacklinkCount: func(path string) int { return len(a.backlinkSourcesFor(path)) },
		OnBacklinks:   a.openLinks,
		OnOpenPreview: a.openImagePreview,
		OnCopy:        a.copyImageObject,
	}
}

// copyImageObject copies an image as an internal embed. The focused pane owns
// the editor command when it is a note; an image tab has no editor of its own,
// so any live note pane still supplies the same clipboard command.
func (a *App) copyImageObject(path string) {
	if a == nil {
		return
	}
	if commands := a.noteEditor(); commands != nil {
		commands.ClipboardCommands().CopyImageObject(path)
		return
	}
	for _, document := range a.workspace.paneDocuments {
		if document == nil || document.content == nil {
			continue
		}
		document.content.ClipboardCommands().CopyImageObject(path)
		return
	}
}

// activeViewPane is the pane the window being drawn shows: a torn-out window's
// own pane, or the shared workspace's focused pane.
func (a *App) activeViewPane() workspace.PaneID {
	if a == nil {
		return ""
	}
	if a.windowing.viewing != nil && a.windowing.viewing.Pane != "" {
		return a.windowing.viewing.Pane
	}
	return a.focusedPane()
}

// activeDocumentPath is the file the shown pane presents, whether the pane is
// the note editor or the image document. Selection belongs to the shown
// document, so an image tab keeps its sidebar row highlighted like a note.
func (a *App) activeDocumentPath() string {
	if a == nil {
		return ""
	}
	if path := a.documentPath(); path != "" {
		return path
	}
	return a.imagePanePath(a.activeViewPane())
}

// documentType is the registered type of the document the window shows. The
// header, the tab and the properties projection read this answer rather than
// re-deriving a kind from a path or a file extension.
func (a *App) documentType() *doctypes.Type {
	if a == nil {
		return nil
	}
	return doctypes.TypeOfPath(a.activeDocumentPath())
}

func (a *App) documentTypeID() string {
	if tp := a.documentType(); tp != nil {
		return tp.ID
	}
	return ""
}

// mediaDimensions reads a picture's intrinsic size from its header, once per
// path. It is the properties sheet's dimensions row; the page itself already
// holds the decoded bitmap and does not call this.
func (a *App) mediaDimensions(path string) (int, int, bool) {
	if a == nil || path == "" {
		return 0, 0, false
	}
	if cached, ok := a.surfaces.mediaSizes.Load(path); ok {
		size := cached.(mediaSize)
		return size.width, size.height, size.ok
	}
	size := mediaSize{}
	if data, err := os.ReadFile(path); err == nil {
		if point, ok := images.IntrinsicSize(data); ok {
			size.width, size.height, size.ok = point.X, point.Y, true
		}
	}
	a.surfaces.mediaSizes.Store(path, size)
	return size.width, size.height, size.ok
}

type mediaSize struct {
	width, height int
	ok            bool
}
