// Package imagedocument renders a read-only image as the active document.
package imagedocument

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"muse/locales"
	"muse/markdown/images"
	propertypanel "muse/nativeui/workbench/features/properties"
	"muse/nativeui/workbench/framework/components/icons"
	"muse/nativeui/workbench/framework/components/viewport"
	markdownui "muse/nativeui/workbench/framework/markdown"
	"muse/theme"
)

type ActionKind uint8

const (
	ZoomBy ActionKind = iota
	PanBy
	BeginDrag
	EndDrag
	ResetView
	OpenPreview
)

type Action struct {
	Kind               ActionKind
	Scale              float32
	DX, DY             float32
	PointerX, PointerY float32
}

type ViewModel struct {
	Path          string
	Bitmap        *ui.Bitmap
	Zoom          float32
	X, Y          float32
	Dragging      bool
	DragX, DragY  float32
	BacklinkCount int
}

type state struct {
	path      string
	bmp       *ui.Bitmap
	open      bool
	transform viewport.Transform
}

func (s *state) Open(path string, cache images.CacheStore, files images.LocalFiles) {
	if s == nil || path == "" {
		return
	}
	*s = state{path: path, bmp: markdownui.LoadImageWithLocalFiles(path, "", files, cache, nil), open: true, transform: viewport.NewTransform()}
}

func (s *state) Close() {
	if s == nil {
		return
	}
	*s = state{}
}

func (s state) IsOpen() bool { return s.open }

func (s state) Path() string { return s.path }

func (s state) HasImage() bool { return s.bmp != nil }

func (s state) ViewModel(backlinkCount int) ViewModel {
	return ViewModel{
		Path: s.path, Bitmap: s.bmp, Zoom: s.transform.Zoom, X: s.transform.X, Y: s.transform.Y,
		Dragging: s.transform.Dragging, DragX: s.transform.DragX, DragY: s.transform.DragY,
		BacklinkCount: backlinkCount,
	}
}

func (s *state) Apply(action Action) {
	if s == nil || !s.open {
		return
	}
	switch action.Kind {
	case ZoomBy:
		s.transform.ZoomBy(action.Scale)
	case PanBy:
		s.transform.PanBy(action.DX, action.DY)
	case BeginDrag:
		s.transform.BeginDrag(action.PointerX, action.PointerY)
	case EndDrag:
		s.transform.EndDrag()
	case ResetView:
		s.transform.Reset()
	}
}

type Options struct {
	Header func()
	// HeaderHeight is the band the document header occupies.
	HeaderHeight float32
	// HeaderFloats says Header draws itself out of flow (the flat canvas draws
	// the header as an overlay), so the page must reserve its band as part of
	// the page top. An in-flow header has already spent the band; reserving it
	// again put the metadata line a whole chrome band below a note's.
	HeaderFloats bool
	// PageTopInset is where the page's first line starts under the chrome. The
	// note editor and this page read the same value from the app, so their
	// metadata lines stand on one line instead of one chrome band apart.
	PageTopInset float32
	OnBacklinks  func()
	OnFullscreen func()
	OnCopy       func()
}

// The image page's control row, in the chrome's numbers: one 28 DIP square, a
// 7 DIP corner, a 16 DIP Lucide glyph at its own 2 stroke, a 2 DIP gap. That is
// the family the document header's controls and the sidebar's action cluster
// wear; the page adds no border and no resting fill of its own.
const (
	controlSize   float32 = 28
	controlGlyph  float32 = 16
	controlRadius float32 = 7
	controlGap    float32 = 2
	// controlDisabledFade is how much of the quiet ink a control keeps when the
	// action cannot change anything (the zoom limits). Disabled ink is exempt
	// from the 4.5:1 floor; the shape has to stay readable, so it fades rather
	// than disappears.
	controlDisabledFade float32 = 0.35
	// zoomReadoutWidth is the fixed slot of the percentage. "100%" measures
	// 36.29 DIP at 13 DIP tabular figures, the widest string the scale can show
	// ("768%" is the same width), so the next 4 DIP grid step, 40, holds it.
	// Tabular figures keep each digit's width but not the string's, so a fixed
	// slot with an end alignment keeps the number's right edge — and the plus
	// beside it — still.
	zoomReadoutWidth float32 = 40
	// zoomStep is what one press changes the scale by, the same step the picture
	// preview's controls use.
	zoomStep float32 = 1.25
)

// controlTop centres a 28 DIP control on the 24 DIP metadata row: the row is
// the page's rhythm, the hit area is the pointer's.
const controlTop float32 = (propertypanel.MetadataRowHeight - controlSize) / 2

func Render(c *ui.Context, vm ViewModel, opts Options, dispatch func(Action)) {
	if vm.Path == "" {
		return
	}
	emit := func(action Action) {
		if dispatch != nil {
			dispatch(action)
		}
	}
	gesture := viewport.Transform{Dragging: vm.Dragging, DragX: vm.DragX, DragY: vm.DragY}
	t := c.Theme()
	// The page starts where a note's page starts. An in-flow header has already
	// spent its band, so only the rest of the page top is reserved; a floating
	// header (or no header) spends nothing, and the whole top is reserved.
	pageTop := pageTopOf(opts)
	headerInFlow := opts.Header != nil && !opts.HeaderFloats
	reservedTop := pageTop + propertypanel.MetadataRowHeight
	if headerInFlow {
		reservedTop -= opts.HeaderHeight
	}
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		if opts.Header != nil {
			opts.Header()
		}
		if reservedTop > 0 {
			ui.Box(c).Height(reservedTop).Shrink(0).Key("image-document-page-top")
		}
		canvas := ui.Box(c).Grow(1).FillWidth().MinHeight(0).Key("image-document-canvas").Clip().HandleInput(func(ev ui.InputEvent) bool {
			switch ev.Kind {
			case ui.InputScroll:
				if ev.Precise {
					emit(Action{Kind: PanBy, DX: -ev.DX, DY: -ev.DY})
					return true
				}
				if ev.DY != 0 {
					emit(Action{Kind: ZoomBy, Scale: viewport.ScrollZoom(ev.DY)})
					return true
				}
			case ui.InputZoom:
				if ev.Scale > 0 {
					emit(Action{Kind: ZoomBy, Scale: ev.Scale})
					return true
				}
			case ui.InputPointerDown:
				if ev.Button == 0 {
					emit(Action{Kind: BeginDrag, PointerX: ev.X, PointerY: ev.Y})
					gesture.BeginDrag(ev.X, ev.Y)
					return true
				}
			case ui.InputPointerMove:
				if ev.Button == 0 {
					if dx, dy, ok := gesture.DragTo(ev.X, ev.Y); ok {
						emit(Action{Kind: PanBy, DX: dx, DY: dy})
						emit(Action{Kind: BeginDrag, PointerX: ev.X, PointerY: ev.Y})
						return true
					}
				}
			case ui.InputPointerUp:
				if gesture.Dragging {
					emit(Action{Kind: EndDrag})
					gesture.EndDrag()
					return true
				}
			}
			return false
		}).ContextMenu(func(m *ui.Menu) {
			if m.Item(locales.CommonCopyAction()).Chosen() && opts.OnCopy != nil {
				opts.OnCopy()
			}
		})
		vw, vh := canvas.Bounds().W, canvas.Bounds().H
		canvas.Children(func() {
			if vm.Bitmap == nil {
				ui.Text(c, locales.ImageDecodeFailed()).Key("image-document-error").TextColor(t.TextMuted)
				return
			}
			bw, bh := ui.ImageSize(vm.Bitmap)
			if bw <= 0 || bh <= 0 {
				return
			}
			if vw <= 0 || vh <= 0 {
				vw, vh = 1200, 800
			}
			fit := imageInitialScale(bw, bh, vw-64, vh-64) * vm.Zoom
			ui.Row(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Image(c, vm.Bitmap).Key("image-document-image").Size(bw*fit, bh*fit).Translate(vm.X, vm.Y)
			})
		})
		renderPageChrome(c, vm, opts, emit, vw, vh)
	})
}

// pageTopOf is where the page's first line starts. The app supplies the value
// that the note editor uses; a caller that does not is assumed to start a full
// chrome band under the top, the conservative reading.
func pageTopOf(opts Options) float32 {
	if opts.Header == nil {
		return 0
	}
	if opts.PageTopInset > 0 {
		return opts.PageTopInset
	}
	return opts.HeaderHeight
}

// renderPageChrome draws the line above the picture: the document's metadata
// on the note page's column, and the view controls on the chrome grid.
//
// The two anchors are the two the note page already uses: its metadata line
// sits on the centred page column, and its header controls stop
// theme.ChromeInset from the pane's edge. The row is one band, so the line and
// the controls read as one row while each keeps the column it belongs to.
func renderPageChrome(c *ui.Context, vm ViewModel, opts Options, emit func(Action), vw, vh float32) {
	t := c.Theme()
	ui.Row(c).Key("image-document-chrome").Absolute().Left(0).Right(0).Top(pageTopOf(opts)).
		Height(propertypanel.MetadataRowHeight).AlignItems(ui.Center).Children(func() {
		// The line is the note's component, mounted as the note mounts it: the
		// editor's centred column with its gutter, from the shared tokens. A
		// picture has no frontmatter type, so the type slot stays empty and the
		// backlink count is what the line shows.
		ui.Row(c).FillWidth().Shrink(0).Padding(0, theme.PageGutter).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MaxWidth(theme.PageColumn).Children(func() {
				propertypanel.RenderMetadataLine(c, propertypanel.ViewModel{BacklinkCount: vm.BacklinkCount}, func(action propertypanel.Action) {
					if action.Kind == propertypanel.OpenBacklinks && opts.OnBacklinks != nil {
						opts.OnBacklinks()
					}
				})
			})
		})
		if vm.Bitmap == nil {
			return
		}
		bw, bh := ui.ImageSize(vm.Bitmap)
		if vw <= 0 || vh <= 0 {
			vw, vh = 1200, 800
		}
		percent := imageInitialScale(bw, bh, vw-64, vh-64) * vm.Zoom
		// The controls are pinned horizontally to the chrome grid, not to the
		// text column. Pinning is what lets them end on the header's line while
		// the line keeps the column's; vertically they own the same 24 DIP band.
		ui.Row(c).Key("image-document-controls").Absolute().Right(theme.ChromeInset).Top(controlTop).
			Height(controlSize).Gap(controlGap).AlignItems(ui.Center).Children(func() {
			controlButton(c, "image-document-zoom-out", icons.Minus(), locales.ImageZoomOut(),
				vm.Zoom > viewport.MinZoom, func() { emit(Action{Kind: ZoomBy, Scale: 1 / zoomStep}) })
			ui.Text(c, fmt.Sprintf("%.0f%%", percent*100)).Key("image-document-zoom").
				Width(zoomReadoutWidth).Shrink(0).TextAlign(ui.End).
				FontSize(propertypanel.MetadataTextSize).FontFeatures("tnum").
				TextColor(propertypanel.MetadataInk(t.Dark)).SingleLine()
			controlButton(c, "image-document-zoom-in", icons.PlusMark(), locales.ImageZoomIn(),
				vm.Zoom < viewport.MaxZoom, func() { emit(Action{Kind: ZoomBy, Scale: zoomStep}) })
			controlButton(c, "image-document-fit", icons.FitWindow(), locales.ImageFitWindow(),
				true, func() { emit(Action{Kind: ResetView}) })
			controlButton(c, "image-document-fullscreen", icons.Fullscreen(), locales.ImagePreviewTitle(),
				true, func() {
					if opts.OnFullscreen != nil {
						opts.OnFullscreen()
					}
				})
		})
	})
}

// controlButton is one control of the page: a borderless 28 DIP square in the
// button family. Its label is the accessible name and the tooltip, so a glyph
// whose meaning is not universal (fit, fullscreen) still names its action.
func controlButton(c *ui.Context, key string, icon *ui.SVG, label string, enabled bool, click func()) {
	b := ui.ButtonBase(c).Key(key).Size(controlSize, controlSize).Shrink(0).Padding(0).
		Radius(controlRadius).Justify(ui.Center).AlignItems(ui.Center).
		Label(label).Tooltip(label)
	hovered := false
	if enabled {
		hovered = b.Hovered()
		if hovered {
			b.Background(c.Theme().SurfaceHover)
		}
		b.OnClick(click)
	} else {
		b.Disabled(true)
	}
	ink := controlInk(c.Theme().Dark, hovered, enabled)
	b.Children(func() {
		ui.Icon(c, icon).Size(controlGlyph, controlGlyph).TextColor(ink)
	})
}

// controlInk is the quiet ladder for a page control: quiet at rest, a step
// brighter under the pointer, and a faded quiet when the action is spent. It
// is a glyph token, not text ink — the header's own controls read the same
// ladder.
func controlInk(dark, hovered, enabled bool) ui.Color {
	switch {
	case !enabled:
		return theme.SidebarIconQuiet(dark).Alpha(controlDisabledFade)
	case hovered:
		return theme.SidebarIcon(dark)
	default:
		return theme.SidebarIconQuiet(dark)
	}
}

func imageInitialScale(bw, bh, vw, vh float32) float32 {
	if bw <= 0 || bh <= 0 || vw <= 0 || vh <= 0 {
		return 1
	}
	return min(float32(1), min(vw/bw, vh/bh))
}
