// Package imagepreview owns the global image preview model and its native UI.
package imagepreview

import (
	"path"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/markdown/images"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/viewport"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/imagebitmap"
	markdownui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/markdown"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/preview"
)

type ActionKind uint8

const (
	Close ActionKind = iota
	Copy
	ZoomBy
	PanBy
	BeginDrag
	EndDrag
	ResetView
	SetBaseZoom
)

// Action describes a user intent emitted by Render. State transitions stay in
// the panel model and app-level effects are handled by the composition shell.
type Action struct {
	Kind               ActionKind
	Source             string
	Scale              float32
	DX, DY             float32
	PointerX, PointerY float32
	// OnImage marks a BeginDrag press that started on the image rather than
	// on the dimmed backdrop. A press elsewhere may dismiss the preview.
	OnImage bool
}

type ViewModel struct {
	Open           bool
	Source         string
	Label          string
	Bitmap         *ui.Bitmap
	Loading        bool
	TooLarge       bool
	Zoom           float32
	BaseZoom       float32
	X, Y           float32
	Dragging       bool
	DragX, DragY   float32
	PressX, PressY float32
	PressOnImage   bool
}

type state struct {
	source         string
	label          string
	asset          *markdownui.ImageAsset
	bmp            *ui.Bitmap
	loading        bool
	transform      viewport.Transform
	baseZoom       float32
	open           bool
	pressX, pressY float32
	pressOnImage   bool

	cache      images.CacheStore
	files      images.LocalFiles
	onMain     func(func())
	invalidate func()
	// requested says a target width was asked for; targetWidth is its display
	// bucket in device pixels. Both only move up, so a zoom-in can request a
	// sharper decode and a zoom-out reuses the pixels already held.
	requested   bool
	targetWidth int
}

func (s *state) Open(source, label string, cache images.CacheStore, files images.LocalFiles, onMain func(func()), invalidate func(), width int) {
	if s == nil || source == "" {
		return
	}
	*s = state{
		source: source, label: label, open: true, loading: true,
		transform: viewport.NewTransform(),
		cache:     cache, files: files, onMain: onMain, invalidate: invalidate,
	}
	s.requestWidth(width)
	s.Advance(time.Now())
	if s.bmp != nil {
		s.loading = false
	} else if s.asset == nil || s.asset.Failed() {
		s.loading = false
	}
}

// requestWidth asks the loader for width device pixels. It is a no-op for a
// bucket the preview already has, and on an upgrade it keeps the current
// pixels on screen until the settled decode lands: the loader's 140 ms width
// settle coalesces a whole zoom gesture into one decode.
func (s *state) requestWidth(width int) {
	if s == nil || s.source == "" {
		return
	}
	bucket := images.DisplayWidthBucket(width)
	if s.requested && bucket <= s.targetWidth {
		return
	}
	s.requested, s.targetWidth = true, bucket
	source := s.source
	var settled *markdownui.ImageAsset
	asset := markdownui.LoadImageAssetForDisplayAnimated(source, "", width, s.files, s.cache, nil, func() {
		// The callback runs on a worker. Asking again for the width that just
		// settled is a loader cache hit that hands back the asset the surface
		// should draw, which is not the same asset the settle path reused.
		settled = markdownui.LoadImageAssetForDisplayAnimated(source, "", width, s.files, s.cache, nil, nil)
		finish := func() {
			if !s.open || s.source != source || images.DisplayWidthBucket(width) != s.targetWidth {
				return
			}
			if settled != nil && !settled.Failed() {
				s.asset = settled
				s.Advance(time.Now())
			}
			s.loading = false
			if s.invalidate != nil {
				s.invalidate()
			}
		}
		if s.onMain != nil {
			s.onMain(finish)
			return
		}
		finish()
	})
	// On the first load the pending asset is the one to follow. On an upgrade
	// the old asset stays the drawn one until the settled decode lands, so the
	// overlay never blanks between the two widths.
	if s.asset == nil && asset != nil {
		s.asset = asset
	}
}

// ensureZoomWidth asks for more pixels once the picture is drawn past one
// device pixel per decoded pixel (100 % on the window's scale). Fit-to-window
// keeps the width it was loaded at.
func (s *state) ensureZoomWidth(winW, winH float32) {
	if s == nil || s.asset == nil || s.bmp == nil {
		return
	}
	bw, bh := ui.ImageSize(s.bmp)
	intrinsicW := 0
	if size, ok := s.asset.IntrinsicSize(); ok {
		intrinsicW = size.X
	}
	if want := zoomTargetWidth(bw, bh, winW, winH, s.transform.Zoom, intrinsicW); want > 0 {
		s.requestWidth(want)
	}
}

// zoomTargetWidth is the device-pixel width a zoomed picture needs, or zero
// while its current pixels still cover the drawn box at one device pixel each.
// The intrinsic width caps the request because the decoder never upscales.
func zoomTargetWidth(bw, bh, winW, winH, zoom float32, intrinsicW int) int {
	if bw <= 0 || bh <= 0 || winW <= 0 || winH <= 0 {
		return 0
	}
	base := preview.FitScale(bw, bh, winW, winH)
	if base <= 0 || base*zoom*imagebitmap.DeviceScale() <= 1 {
		return 0
	}
	want := imagebitmap.TargetWidth(bw * base * zoom)
	if intrinsicW > 0 && want > intrinsicW {
		want = intrinsicW
	}
	return want
}

func (s *state) Close() {
	if s == nil {
		return
	}
	s.open = false
	s.asset = nil
	s.bmp = nil
	s.loading = false
	s.requested, s.targetWidth = false, 0
	s.transform.EndDrag()
}

func (s *state) Advance(now time.Time) time.Duration {
	if s == nil || s.asset == nil {
		return 0
	}
	next, _ := s.asset.Advance(now)
	s.bmp = s.asset.Bitmap()
	return next
}

func (s state) ViewModel() ViewModel {
	return ViewModel{
		Open: s.open, Source: s.source, Label: s.label, Bitmap: s.bmp,
		Loading: s.loading, TooLarge: s.asset != nil && s.asset.TooLarge(),
		Zoom: s.transform.Zoom, BaseZoom: s.baseZoom,
		X: s.transform.X, Y: s.transform.Y, Dragging: s.transform.Dragging, DragX: s.transform.DragX, DragY: s.transform.DragY,
		PressX: s.pressX, PressY: s.pressY, PressOnImage: s.pressOnImage,
	}
}

func (s state) IsOpen() bool { return s.open }

func (s state) Source() string { return s.source }

func (s state) HasAsset() bool { return s.asset != nil }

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
		// A press starts a gesture; the BeginDrag a pan sends while dragging
		// only moves its origin and leaves the press alone.
		if !s.transform.Dragging {
			s.pressX, s.pressY, s.pressOnImage = action.PointerX, action.PointerY, action.OnImage
		}
		s.transform.BeginDrag(action.PointerX, action.PointerY)
	case EndDrag:
		s.transform.EndDrag()
	case ResetView:
		s.transform.Reset()
	case SetBaseZoom:
		s.baseZoom = action.Scale
	}
}

// Render draws the image preview through the shared full-window viewer. The
// image adapter owns the title, the loading and missing status, and the copy
// fallback; the shared component owns the overlay, gestures and chrome.
func Render(c *ui.Context, vm ViewModel, dispatch func(Action)) {
	model := preview.Model{
		Open: vm.Open, Key: "image-preview",
		Title: titleName(vm), Subtitle: parentFolder(vm.Source), TitleTooltip: vm.Source,
		Source:   vm.Source,
		Content:  bitmapContent(vm.Bitmap),
		Zoom:     vm.Zoom,
		BaseZoom: vm.BaseZoom,
		X:        vm.X, Y: vm.Y,
		Dragging: vm.Dragging, DragX: vm.DragX, DragY: vm.DragY,
		PressX: vm.PressX, PressY: vm.PressY, PressOnContent: vm.PressOnImage,
	}
	if vm.Bitmap == nil {
		model.Loading = vm.Loading
		switch {
		case vm.TooLarge:
			model.Status = i18n.ImageTooLarge()
		case vm.Loading:
			model.Status = i18n.ImageLoading()
		default:
			model.Status = markdownui.MissingImageMessage(vm.Label)
		}
	}
	preview.Render(c, model, func(action preview.Action) {
		if dispatch == nil {
			return
		}
		if converted, ok := imageAction(action); ok {
			dispatch(converted)
		}
	})
}

func bitmapContent(bmp *ui.Bitmap) preview.Content {
	if bmp == nil {
		return nil
	}
	return preview.NewBitmapContent(bmp)
}

// imageAction maps the shared viewer's typed actions onto the image preview's
// retained API. Selection actions have no image meaning and are dropped.
func imageAction(action preview.Action) (Action, bool) {
	var kind ActionKind
	switch action.Kind {
	case preview.Close:
		kind = Close
	case preview.Copy:
		kind = Copy
	case preview.ZoomBy:
		kind = ZoomBy
	case preview.PanBy:
		kind = PanBy
	case preview.BeginDrag:
		kind = BeginDrag
	case preview.EndDrag:
		kind = EndDrag
	case preview.ResetView:
		kind = ResetView
	case preview.SetBaseZoom:
		kind = SetBaseZoom
	default:
		return Action{}, false
	}
	return Action{
		Kind: kind, Source: action.Source, Scale: action.Scale, DX: action.DX, DY: action.DY,
		PointerX: action.PointerX, PointerY: action.PointerY, OnImage: action.OnContent,
	}, true
}

// imageRect is the image's box on the full-window canvas: its natural size at
// the frame's fit scale and the user's zoom, centred and moved by the pan.
func imageRect(vm ViewModel, vw, vh float32) ui.Rect {
	if vm.Bitmap == nil {
		return ui.Rect{}
	}
	bw, bh := ui.ImageSize(vm.Bitmap)
	return preview.FittedRect(bw, bh, vm.Zoom, imageBaseZoom(vm, vw, vh), vm.X, vm.Y, ui.Rect{W: vw, H: vh})
}

// imageBaseZoom is the scale that fits the bitmap in the viewer at 100 %.
func imageBaseZoom(vm ViewModel, vw, vh float32) float32 {
	if vm.Bitmap == nil {
		return 0
	}
	bw, bh := ui.ImageSize(vm.Bitmap)
	if bw <= 0 || bh <= 0 {
		return 0
	}
	return preview.FitScale(bw, bh, vw, vh)
}

func imageInitialScale(bw, bh, vw, vh float32) float32 {
	return preview.InitialScale(bw, bh, vw, vh)
}

// titleName is the file's name for the title line. The shell's label is often
// a path relative to the document, so only its last segment belongs there; an
// unlabelled preview falls back to the source itself.
func titleName(vm ViewModel) string {
	source := strings.TrimSpace(vm.Label)
	if source == "" {
		source = vm.Source
	}
	if strings.HasPrefix(source, "data:") {
		return i18n.ImagePreviewTitle()
	}
	if base := path.Base(source); base != "." && base != "/" && base != "" {
		return base
	}
	return source
}

// parentFolder is the directory the title's file sits in. A bare name and an
// inline image have none, and a URL's directory is not a folder on this
// machine.
func parentFolder(source string) string {
	if source == "" || strings.HasPrefix(source, "data:") || strings.Contains(source, "://") {
		return ""
	}
	if dir := path.Dir(source); dir != "." && dir != "/" {
		return dir
	}
	return ""
}

func ClampZoom(zoom float32) float32 { return viewport.ClampZoom(zoom) }

func InitialScale(bw, bh, vw, vh float32) float32 { return imageInitialScale(bw, bh, vw, vh) }
