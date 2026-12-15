package shell

import (
	"github.com/wheregrassdreams/tarn/editor/core/markdown/diagrams"
	editorui "github.com/wheregrassdreams/tarn/internal/editor"
	"github.com/wheregrassdreams/tarn/internal/shell/features/viewer"
)

// openImageDocument opens a picture for a caller that is not the tab strip —
// today the assistant's explicit image effect. It takes the same transition
// every other picture open takes: one tab whose pane body is the media page.
// The note the reader was on keeps its own tab and its place, exactly as the
// deleted focused-pane viewer restored it when its overlay closed.
func (a *App) openImageDocument(path string, record bool) {
	if a == nil {
		return
	}
	a.openImageInTabRecording(path, record)
}

// imageDocumentOpen reports whether the window being drawn shows a picture.
// A picture is a pane document like a note, so the pane's own path answers.
func (a *App) imageDocumentOpen() bool {
	return a != nil && a.imagePanePath(a.activeViewPane()) != ""
}

func (a *App) imageDocumentPath() string {
	if a == nil {
		return ""
	}
	return a.imagePanePath(a.activeViewPane())
}

func (a *App) openImagePreview(source string) {
	if a != nil && a.surfaces.imagePreview != nil {
		if a.surfaces.linkPreview != nil {
			a.surfaces.linkPreview.Clear()
		}
		if err := a.surfaces.imagePreview.Open(source); err == nil {
			// The viewer paints inside the overlay revision's Dynamic.
			a.refreshOverlays()
			a.invalidate()
		}
	}
}

func (a *App) openMermaidPreview(source string, result diagrams.Result) {
	if a == nil || a.windowing.windows == nil || a.surfaces.mermaidPreview == nil {
		return
	}
	if err := a.surfaces.mermaidPreview.Open(viewer.MermaidRequest{Source: source, Model: result}); err != nil {
		a.notice(err.Error())
		return
	}
	a.refreshOverlays()
	a.invalidate()
}

func (a *App) closeImagePreview() {
	if a != nil && a.surfaces.imagePreview != nil {
		a.surfaces.imagePreview.Close()
		a.refreshOverlays()
		a.invalidate()
	}
}

func (a *App) imagePreviewOpen() bool {
	return a != nil && a.surfaces.imagePreview != nil && a.surfaces.imagePreview.IsOpen()
}

// openTablePreview opens the whole-table preview from the editor's detached
// snapshot. Table alignment types cross the seam unchanged; the preview copies
// the cells again, so later edits cannot reach it.
func (a *App) openTablePreview(snapshot editorui.TableSnapshot) {
	if a == nil || a.surfaces.tablePreview == nil {
		return
	}
	if a.surfaces.linkPreview != nil {
		a.surfaces.linkPreview.Clear()
	}
	err := a.surfaces.tablePreview.Open(viewer.TableSnapshot{
		Cells: snapshot.Cells, Alignments: snapshot.Alignments, HeaderRows: snapshot.HeaderRows,
	})
	if err != nil {
		a.notice(err.Error())
		return
	}
	a.refreshOverlays()
	a.invalidate()
}

// tablePreviewFont is the document's body type when the preview opens. The
// preview continues the page's type instead of shrinking to a card's.
func (a *App) tablePreviewFont() viewer.Font {
	family := ""
	if a != nil && a.features.settings != nil {
		font := a.features.settings.Runtime().Font
		if font.Document.Family != "" {
			family = editorFontFamily(font)
		}
	}
	return viewer.Font{Family: family, Size: a.editorBodySize(), LineHeight: a.editorBodyLineHeight()}
}

func (a *App) tablePreviewOpen() bool {
	return a != nil && a.surfaces.tablePreview != nil && a.surfaces.tablePreview.IsOpen()
}
