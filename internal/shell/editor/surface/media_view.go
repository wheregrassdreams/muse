package noteeditor

// The media body: a document page whose content is one picture. Zoom, pan and
// fit belong to the preview overlay, not to the page; a click on the picture
// hands the close look to that overlay. The page frame, its document header
// and its metadata row belong to the shell's main area; this file draws only
// the body.

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// MediaView is one frame of a picture body. The page draws the still frame it
// can, and a status while there is none.
type MediaView struct {
	Path     string
	Bitmap   *ui.Bitmap
	Loading  bool
	TooLarge bool
}

// contentAir is the air the picture keeps inside the page column: six grid
// cells on each side, so a fitted picture reads as content on the page rather
// than as a canvas painted edge to edge.
const contentAir float32 = 24

// renderMedia draws the picture in the main area's body slot. The shell owns
// the header, the metadata row and the top inset, so the body starts exactly
// where the frame put it.
func renderMedia(view MediaView, callbacks MediaCallbacks) {
	if view.Path == "" {
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		renderMediaPicture(view, callbacks)
	})
}

// renderMediaPicture centres the document's picture on the page column,
// fitted to the room the column leaves. The picture is the page's content;
// clicking it opens the overlay where the reader can move it.
func renderMediaPicture(view MediaView, callbacks MediaCallbacks) {
	// The picture starts where a note's title starts, on the same column,
	// rather than floating in the middle of the page: a document's content
	// begins under its metadata line. Only the horizontal air is the page's;
	// the vertical fit keeps one grid step at the bottom.
	area := ui.Row().Key("image-document-canvas").Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0), style.Padding(0, theme.MainGutter), style.Justify(style.Center), style.Align(style.Start))
	area.Children(func() {
		column := ui.Row().Style(style.Grow(1), style.MaxWidth(theme.MainColumn), style.Height(style.Fill), style.MinHeight(0), style.Justify(style.Center), style.Align(style.Start))
		vw, vh := column.Bounds().W, column.Bounds().H
		column.Children(func() {
			if view.Bitmap == nil {
				message := i18n.ImageDecodeFailed()
				switch {
				case view.TooLarge:
					message = i18n.ImageTooLarge()
				case view.Loading:
					message = i18n.ImageLoading()
				}
				ui.Text(message).Key("image-document-error").
					Style(style.TextColor(style.Palette.TextMuted), style.TextAlign(style.Center))
				return
			}
			bw, bh := ui.ImageSize(view.Bitmap)
			if bw <= 0 || bh <= 0 {
				return
			}
			if vw <= 0 || vh <= 0 {
				vw, vh = theme.MainColumn, 600
			}
			fit := mediaInitialScale(bw, bh, vw-2*contentAir, vh-contentAir)
			ui.Image(view.Bitmap).Key("image-document-image").
				Style(style.Width(bw*fit), style.Height(bh*fit), style.Cursor(style.CursorPointer)).Label(i18n.ImageOpenPreview()).Tooltip(i18n.ImageOpenPreview()).
				OnClick(func() {
					if callbacks.OnOpenPreview != nil {
						callbacks.OnOpenPreview(view.Path)
					}
				}).
				ContextMenu(func(m *ui.Menu) {
					m.Item(i18n.CommonCopyAction()).OnClick(func() {
						if callbacks.OnCopy != nil {
							callbacks.OnCopy(view.Path)
						}
					})
				})
		})
	})
}

func mediaInitialScale(bw, bh, vw, vh float32) float32 {
	if bw <= 0 || bh <= 0 || vw <= 0 || vh <= 0 {
		return 1
	}
	return min(float32(1), min(vw/bw, vh/bh))
}
