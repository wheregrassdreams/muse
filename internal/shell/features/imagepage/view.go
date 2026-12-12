// Package imagepage renders an image as a read-only page in a workspace tab:
// the page says what the document is, and a click on the picture hands the
// close look to the imagepreview overlay. Zoom, pan and fit are the overlay's
// job, not the page's.
package imagepage

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/i18n"
	propertypanel "github.com/wheregrassdreams/tarn/internal/shell/features/properties"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"github.com/wheregrassdreams/tarn/internal/ui/pageshell"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/markdown/images"
)

type ActionKind uint8

const (
	// OpenPreview asks the app to open the image preview overlay on the
	// document the page shows. It is the page's only view action.
	OpenPreview ActionKind = iota + 1
)

type Action struct {
	Kind ActionKind
	Path string
}

type ViewModel struct {
	Path          string
	Bitmap        *ui.Bitmap
	Loading       bool
	TooLarge      bool
	DocumentType  string
	BacklinkCount int
}

type state struct {
	path  string
	asset *markdownui.ImageAsset
	open  bool
}

// Open starts the picture's load. The document page draws it inside the page
// column less its air, and decodes for the column itself: the column is the
// page tier every page surface shares, so a picture shown here and in the
// editor decodes once, and a 24/48 MP photo is decoded for the box it can show
// rather than for its source plane. The load is asynchronous and the page
// reports its progress until the pixels land.
func (s *state) Open(path string, cache images.CacheStore, files images.LocalFiles, onLoad func()) {
	if s == nil || path == "" {
		return
	}
	width := imagebitmap.TargetWidth(theme.PageColumn)
	asset := markdownui.LoadImageAssetForDisplay(path, "", width, files, cache, nil, onLoad)
	*s = state{path: path, asset: asset, open: true}
}

func (s *state) Close() {
	if s == nil {
		return
	}
	*s = state{}
}

func (s state) IsOpen() bool { return s.open }

func (s state) Path() string { return s.path }

// HasImage reports whether the document has a picture to show or to wait for.
// A source that could not even be stat'ed is not one: the page shows its
// failure label instead.
func (s state) HasImage() bool { return s.asset != nil && !s.asset.Failed() }

// Bitmap is the still frame the page can draw now, nil until it lands.
func (s state) Bitmap() *ui.Bitmap {
	if s.asset == nil {
		return nil
	}
	return s.asset.BitmapStill()
}

func (s state) Loaded() bool { return s.asset != nil && s.asset.Loaded() }

func (s state) TooLarge() bool { return s.asset != nil && s.asset.TooLarge() }

func (s state) ViewModel(documentType string, backlinkCount int) ViewModel {
	return ViewModel{
		Path: s.path, Bitmap: s.Bitmap(), DocumentType: documentType,
		BacklinkCount: backlinkCount, Loading: s.asset != nil && !s.Loaded(), TooLarge: s.TooLarge(),
	}
}

type Options struct {
	Header func()
	// HeaderHeight is the band the document header occupies.
	HeaderHeight float32
	// HeaderFloats says Header draws itself out of flow, so the page reserves
	// its band as part of the page top.
	HeaderFloats bool
	// PageTopInset is where the page's first line starts under the chrome. The
	// note editor and this page read the same value from the app.
	PageTopInset float32
	// Metadata is the shared metadata line component. The note page mounts the
	// same call through the properties host; nil falls back to the shared line
	// with only this page's type and backlink count.
	Metadata      func()
	DocumentType  string
	BacklinkCount int
	OnBacklinks   func()
	OnOpenPreview func()
	OnCopy        func()
}

// contentAir is the air the picture keeps inside the page column: six grid
// cells on each side, so a fitted picture reads as content on the page rather
// than as a canvas painted edge to edge.
const contentAir float32 = 24

func Render(vm ViewModel, opts Options, dispatch func(Action)) {
	if vm.Path == "" {
		return
	}
	emit := func(action Action) {
		if dispatch != nil {
			dispatch(action)
		}
	}
	frame := pageshell.Frame{
		TopInset:       opts.PageTopInset,
		HeaderHeight:   opts.HeaderHeight,
		HeaderFloats:   opts.HeaderFloats,
		MetadataHeight: propertypanel.MetadataRowHeight,
	}
	metadata := func() {
		if opts.Metadata != nil {
			opts.Metadata()
			return
		}
		propertypanel.RenderMetadataLine(propertypanel.ViewModel{
			DocumentType: opts.DocumentType, BacklinkCount: vm.BacklinkCount,
		}, func(action propertypanel.Action) {
			if action.Kind == propertypanel.OpenBacklinks && opts.OnBacklinks != nil {
				opts.OnBacklinks()
			}
		})
	}
	pageshell.Render(frame, pageshell.Slots{
		Chrome: func() {
			if opts.Header != nil {
				opts.Header()
			}
		},
		Metadata: metadata,
		Content: func() {
			renderPicture(vm, opts, emit)
		},
	})
}

// renderPicture centres the document's picture on the page column, fitted to
// the room the column leaves. The picture is the page's content; clicking it
// opens the overlay where the reader can move it.
func renderPicture(vm ViewModel, opts Options, emit func(Action)) {
	// The picture starts where a note's title starts, on the same column,
	// rather than floating in the middle of the page: a document's content
	// begins under its metadata line. Only the horizontal air is the page's;
	// the vertical fit keeps one grid step at the bottom.
	area := ui.Row().Key("image-document-canvas").Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0), style.Padding(0, theme.PageGutter), style.Justify(style.Center), style.Align(style.Start))
	area.Children(func() {
		column := ui.Row().Style(style.Grow(1), style.MaxWidth(theme.PageColumn), style.Height(style.Fill), style.MinHeight(0), style.Justify(style.Center), style.Align(style.Start))
		vw, vh := column.Bounds().W, column.Bounds().H
		column.Children(func() {
			if vm.Bitmap == nil {
				message := i18n.ImageDecodeFailed()
				switch {
				case vm.TooLarge:
					message = i18n.ImageTooLarge()
				case vm.Loading:
					message = i18n.ImageLoading()
				}
				ui.Text(message).Key("image-document-error").
					Style(style.TextColor(style.Palette.TextMuted), style.TextAlign(style.Center))
				return
			}
			bw, bh := ui.ImageSize(vm.Bitmap)
			if bw <= 0 || bh <= 0 {
				return
			}
			if vw <= 0 || vh <= 0 {
				vw, vh = theme.PageColumn, 600
			}
			fit := imageInitialScale(bw, bh, vw-2*contentAir, vh-contentAir)
			// TODO(mygo 1.0): .Size(bw * fit) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Image(vm.Bitmap).Key("image-document-image").
				Style(style.Width(bw*fit), style.Height(bh*fit), style.Cursor(style.CursorPointer)).Label(i18n.ImageOpenPreview()).Tooltip(i18n.ImageOpenPreview()).
				OnClick(func() { emit(Action{Kind: OpenPreview, Path: vm.Path}) }).
				ContextMenu(func(m *ui.Menu) {
					// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
					if m.Item(i18n.CommonCopyAction()).Chosen() && opts.OnCopy != nil {
						opts.OnCopy()
					}
				})
		})
	})
}

func imageInitialScale(bw, bh, vw, vh float32) float32 {
	if bw <= 0 || bh <= 0 || vw <= 0 || vh <= 0 {
		return 1
	}
	return min(float32(1), min(vw/bw, vh/bh))
}
