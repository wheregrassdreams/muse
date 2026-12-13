package viewer

import (
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	hosting "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	uiviewer "github.com/wheregrassdreams/tarn/internal/ui/preview/viewer"
	"github.com/wheregrassdreams/tarn/markdown/images"
)

type ImageViewModel struct {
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

type imageState struct {
	source  string
	label   string
	asset   *markdownui.ImageAsset
	bmp     *ui.Bitmap
	loading bool
	open    bool
	// session owns the viewport transform, base zoom, press anchor and version
	// signal. It is shared with the Content hosting this state.
	session *Session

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

func (s *imageState) load(source, label string, cache images.CacheStore, files images.LocalFiles, onMain func(func()), invalidate func(), width int) {
	if s == nil || source == "" {
		return
	}
	session := s.session
	if session == nil {
		created := NewSession(false)
		session = &created
	}
	*s = imageState{
		source: source, label: label, open: true, loading: true,
		session: session,
		cache:   cache, files: files, onMain: onMain, invalidate: invalidate,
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
func (s *imageState) requestWidth(width int) {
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
func (s *imageState) ensureZoomWidth(winW, winH float32) {
	if s == nil || s.asset == nil || s.bmp == nil {
		return
	}
	bw, bh := ui.ImageSize(s.bmp)
	intrinsicW := 0
	if size, ok := s.asset.IntrinsicSize(); ok {
		intrinsicW = size.X
	}
	if want := zoomTargetWidth(bw, bh, winW, winH, s.session.View().Zoom, intrinsicW); want > 0 {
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
	base := uiviewer.FitScale(bw, bh, winW, winH)
	if base <= 0 || base*zoom*imagebitmap.DeviceScale() <= 1 {
		return 0
	}
	want := imagebitmap.TargetWidth(bw * base * zoom)
	if intrinsicW > 0 && want > intrinsicW {
		want = intrinsicW
	}
	return want
}

func (s *imageState) release() {
	if s == nil {
		return
	}
	s.open = false
	s.asset = nil
	s.bmp = nil
	s.loading = false
	s.requested, s.targetWidth = false, 0
	if s.session != nil {
		s.session.View().EndDrag()
	}
}

func (s *imageState) Advance(now time.Time) time.Duration {
	if s == nil || s.asset == nil {
		return 0
	}
	next, _ := s.asset.Advance(now)
	s.bmp = s.asset.Bitmap()
	return next
}

func (s imageState) viewModel() ImageViewModel {
	view := s.session.Decorate(uiviewer.Model{})
	return ImageViewModel{
		Open: s.open, Source: s.source, Label: s.label, Bitmap: s.bmp,
		Loading: s.loading, TooLarge: s.asset != nil && s.asset.TooLarge(),
		Zoom: view.Zoom, BaseZoom: view.BaseZoom,
		X: view.X, Y: view.Y, Dragging: view.Dragging, DragX: view.DragX, DragY: view.DragY,
		PressX: view.PressX, PressY: view.PressY, PressOnImage: view.PressOnContent,
	}
}

// Render draws the image preview through the shared full-window uiviewer. The
// image adapter owns the title, the loading and missing status, and the copy
// fallback; the shared component owns the overlay, gestures and chrome.
func RenderImage(vm ImageViewModel, dispatch func(uiviewer.Action)) {
	model := uiviewer.Model{
		Open: vm.Open, Key: "image-preview",
		Title: imageTitleName(vm), Subtitle: imageParentFolder(vm.Source), TitleTooltip: vm.Source,
		Source:   vm.Source,
		Content:  imageBitmapContent(vm.Bitmap),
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
	uiviewer.Render(model, dispatch)
}

func imageBitmapContent(bmp *ui.Bitmap) uiviewer.Content {
	if bmp == nil {
		return nil
	}
	return uiviewer.NewBitmapContent(bmp)
}

// imageRect is the image's box on the full-window canvas: its natural size at
// the frame's fit scale and the user's zoom, centred and moved by the pan.
func imageRect(vm ImageViewModel, vw, vh float32) ui.Rect {
	if vm.Bitmap == nil {
		return ui.Rect{}
	}
	bw, bh := ui.ImageSize(vm.Bitmap)
	return uiviewer.FittedRect(bw, bh, vm.Zoom, imageBaseZoom(vm, vw, vh), vm.X, vm.Y, ui.Rect{W: vw, H: vh})
}

// imageBaseZoom is the scale that fits the bitmap in the viewer at 100 %.
func imageBaseZoom(vm ImageViewModel, vw, vh float32) float32 {
	if vm.Bitmap == nil {
		return 0
	}
	bw, bh := ui.ImageSize(vm.Bitmap)
	if bw <= 0 || bh <= 0 {
		return 0
	}
	return uiviewer.FitScale(bw, bh, vw, vh)
}

// titleName is the file's name for the title line. The shell's label is often
// a path relative to the document, so only its last segment belongs there; an
// unlabelled preview falls back to the source itself.
func imageTitleName(vm ImageViewModel) string {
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
func imageParentFolder(source string) string {
	if source == "" || strings.HasPrefix(source, "data:") || strings.Contains(source, "://") {
		return ""
	}
	if dir := path.Dir(source); dir != "." && dir != "/" {
		return dir
	}
	return ""
}

// ImageOptions are the toolkit/workbench capabilities required by the image
// preview. The feature owns native label policy and content construction; the
// caller supplies only the host and platform capabilities.
type ImageOptions struct {
	Windows     *hosting.Manager
	Placement   hosting.Placement
	ImageCache  images.CacheStore
	LocalFiles  images.LocalFiles
	DocumentDir func() string
	Label       func(source string) string
	CopyImage   func(source string)
	OnMain      func(func())
	Invalidate  func()
	OnError     func(error)
}

// ImageHost is the shell-facing lifecycle contract for the image preview.
type ImageHost interface {
	Open(source string) error
	Close()
	IsOpen() bool
}

// NewImageHost builds the image preview's typed controller. The source string
// is empty for no request; the builder owns decoding and content creation.
func NewImageHost(options ImageOptions) *Controller[string] {
	return NewController[string](
		HostOptions{
			Windows: options.Windows, Placement: options.Placement,
			Invalidate: options.Invalidate, OnError: options.OnError,
		},
		func(source string) bool { return source == "" },
		func(source string) hosting.Content {
			label := source
			if options.Label != nil {
				label = options.Label(source)
			} else if options.DocumentDir != nil {
				label = ImageDisplayLabel(source, options.DocumentDir())
			}
			content := NewImageContent(source, label, options.ImageCache, options.OnMain, options.Invalidate, options.CopyImage, nil)
			content.SetLocalFiles(options.LocalFiles)
			return content
		},
	)
}

// ImageContent hosts one image preview. It owns the picture's loading and
// decode pipeline; Session owns the view, gestures and lifecycle.
type ImageContent struct {
	Session

	state      imageState
	cache      images.CacheStore
	localFiles images.LocalFiles
	source     string
	label      string
	onMain     func(func())
	invalidate func()
	onCopy     func(string)

	// advanceCancel is the pending Animated GIF frame timer.
	advanceCancel func()
}

func NewImageContent(source, label string, cache images.CacheStore, onMain func(func()), invalidate func(), onCopy func(string), onClose func()) *ImageContent {
	content := &ImageContent{
		source: source, label: label, cache: cache, onMain: onMain, invalidate: invalidate,
		onCopy:  onCopy,
		Session: NewSession(false),
	}
	content.state.session = &content.Session
	content.Hooks = Hooks{
		Copy: func(action uiviewer.Action) {
			if onCopy != nil {
				onCopy(action.Source)
			}
		},
		Change: invalidate,
		Release: func() {
			content.cancelAdvance()
			content.state.release()
			if onClose != nil {
				onClose()
			}
		},
	}
	return content
}

// scheduleAdvance arms one timer for the next frame of an animated image. A
// pending timer already covers the frame, so a rebuild does not stack timers.
func (s *ImageContent) scheduleAdvance(c *ui.Context, d time.Duration) {
	if s == nil || s.advanceCancel != nil || c == nil {
		return
	}
	if d <= 0 {
		d = time.Millisecond
	}
	s.advanceCancel = c.After(d, func() {
		s.advanceCancel = nil
		s.Touch()
	})
}

// cancelAdvance stops a frame timer that no longer has an animation to show.
func (s *ImageContent) cancelAdvance() {
	if s != nil && s.advanceCancel != nil {
		s.advanceCancel()
		s.advanceCancel = nil
	}
}

// SetLocalFiles injects the platform file adapter before the first render.
func (s *ImageContent) SetLocalFiles(files images.LocalFiles) {
	if s != nil && !s.state.open {
		s.localFiles = files
	}
}

func (s *ImageContent) Render() {
	c := ui.Current()
	if s == nil || s.Closed() {
		return
	}
	s.Dynamic(func(winW, winH float32) {
		if s.state.asset == nil && !s.state.open {
			// Decode for the width the fitted picture can occupy. The viewport's
			// 80 DIP breathing room matches FitScale's own fit.
			width := imagebitmap.TargetWidth(max(winW-80, 1))
			s.state.load(s.source, s.label, s.cache, s.localFiles, s.onMain, s.invalidate, width)
		}
		if next := s.state.Advance(c.Now()); next > 0 {
			s.scheduleAdvance(c, next)
		} else {
			s.cancelAdvance()
		}
		s.state.ensureZoomWidth(winW, winH)
		RenderImage(s.state.viewModel(), func(action uiviewer.Action) {
			s.Apply(action, uiviewer.Model{}, winW, winH)
		})
	})
}

// ImageDisplayLabel renders a source path relative to its document directory
// while leaving URLs and data URIs unchanged.
func ImageDisplayLabel(source, base string) string {
	if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") || strings.HasPrefix(source, "data:") {
		return source
	}
	if base == "" {
		return filepath.ToSlash(source)
	}
	if absolute, err := filepath.Abs(source); err == nil {
		source = absolute
	}
	if relative, err := filepath.Rel(base, source); err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(relative)
	}
	return filepath.ToSlash(source)
}
