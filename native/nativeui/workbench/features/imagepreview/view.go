// Package imagepreview owns the global image preview model and its native UI.
package imagepreview

import (
	"path"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"muse/locales"
	"muse/markdown/images"
	"muse/nativeui/workbench/framework/components/controlrow"
	"muse/nativeui/workbench/framework/components/icons"
	"muse/nativeui/workbench/framework/components/viewport"
	keys "muse/nativeui/workbench/framework/keys"
	markdownui "muse/nativeui/workbench/framework/markdown"
	"muse/theme"
)

const (
	// toolbarTitleGap separates the title from the command row; the row itself
	// keeps the chrome's 2 DIP gap between controls.
	toolbarTitleGap float32 = 8
	// controlTop centres the chrome row on the viewer's 44 DIP band.
	controlTop float32 = (theme.ChromeBand - controlrow.Size) / 2
	// folderRoom is the least room a title needs before the muted folder line
	// under it earns its place.
	folderRoom float32 = 120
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
}

type ViewModel struct {
	Open         bool
	Source       string
	Label        string
	Bitmap       *ui.Bitmap
	Loading      bool
	Zoom         float32
	BaseZoom     float32
	X, Y         float32
	Dragging     bool
	DragX, DragY float32
}

type state struct {
	source    string
	label     string
	asset     *markdownui.ImageAsset
	bmp       *ui.Bitmap
	loading   bool
	transform viewport.Transform
	baseZoom  float32
	open      bool
}

func (s *state) Open(source, label string, cache images.CacheStore, files images.LocalFiles, onMain func(func()), invalidate func()) {
	if s == nil || source == "" {
		return
	}
	*s = state{source: source, label: label, open: true, loading: true, transform: viewport.NewTransform()}
	s.asset = markdownui.LoadImageAssetWithLocalFiles(source, "", files, cache, nil, func() {
		complete := func() {
			if !s.open || s.source != source {
				return
			}
			s.Advance(time.Now())
			s.loading = false
			if invalidate != nil {
				invalidate()
			}
		}
		if onMain == nil {
			complete()
		} else {
			onMain(complete)
		}
	})
	s.Advance(time.Now())
	if s.bmp != nil {
		s.loading = false
	} else if s.asset == nil || s.asset.Failed() {
		s.loading = false
	}
}

func (s *state) Close() {
	if s == nil {
		return
	}
	s.open = false
	s.asset = nil
	s.bmp = nil
	s.loading = false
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
		Loading: s.loading, Zoom: s.transform.Zoom, BaseZoom: s.baseZoom,
		X: s.transform.X, Y: s.transform.Y, Dragging: s.transform.Dragging, DragX: s.transform.DragX, DragY: s.transform.DragY,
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
		s.transform.BeginDrag(action.PointerX, action.PointerY)
	case EndDrag:
		s.transform.EndDrag()
	case ResetView:
		s.transform.Reset()
	case SetBaseZoom:
		s.baseZoom = action.Scale
	}
}

// Render draws a full-window preview and emits typed actions for gestures and
// toolbar commands. The caller schedules animation frames via State.Advance.
func Render(c *ui.Context, vm ViewModel, dispatch func(Action)) {
	if !vm.Open {
		return
	}
	emit := func(action Action) {
		if dispatch != nil {
			dispatch(action)
		}
	}
	gesture := viewport.Transform{Dragging: vm.Dragging, DragX: vm.DragX, DragY: vm.DragY}
	ui.Overlay(c, func() {
		root := ui.Box(c).Key("image-preview").Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Background(ui.RGBA(0, 0, 0, 0.88)).Focusable().Focus().
			ContextMenu(func(m *ui.Menu) {
				if m.Item(locales.CommonCopyAction()).Chosen() {
					emit(Action{Kind: Copy, Source: vm.Source})
				}
			}).HandleInput(func(ev ui.InputEvent) bool {
			switch ev.Kind {
			case ui.InputKeyDown:
				if ev.Key == ui.KeyEscape {
					emit(Action{Kind: Close})
				}
				return true
			case ui.InputKeyUp, ui.InputText, ui.InputCompose, ui.InputCommand:
				return true
			case ui.InputScroll:
				if ev.Precise {
					emit(Action{Kind: PanBy, DX: -ev.DX, DY: -ev.DY})
				} else if ev.DY != 0 {
					emit(Action{Kind: ZoomBy, Scale: viewport.ScrollZoom(ev.DY)})
				}
				return true
			case ui.InputZoom:
				if ev.Scale > 0 {
					emit(Action{Kind: ZoomBy, Scale: ev.Scale})
				}
				return true
			case ui.InputPointerDown:
				if ev.Button == 0 && ev.Y > 60 {
					emit(Action{Kind: BeginDrag, PointerX: ev.X, PointerY: ev.Y})
					gesture.BeginDrag(ev.X, ev.Y)
					return true
				}
				return false
			case ui.InputPointerMove:
				if ev.Button == 0 {
					if dx, dy, ok := gesture.DragTo(ev.X, ev.Y); ok {
						emit(Action{Kind: PanBy, DX: dx, DY: dy})
						emit(Action{Kind: BeginDrag, PointerX: ev.X, PointerY: ev.Y})
						return true
					}
				}
				return false
			case ui.InputPointerUp:
				if gesture.Dragging {
					emit(Action{Kind: EndDrag})
					gesture.EndDrag()
					return true
				}
				return false
			default:
				return false
			}
		})
		root.Children(func() {
			canvas := ui.Box(c).Key("image-preview-canvas").Absolute().Top(0).Left(0).Right(0).Bottom(0)
			vw, vh := canvas.Bounds().W, canvas.Bounds().H
			if vw <= 0 || vh <= 0 {
				vw, vh = 1200, 800
			}
			if vm.Bitmap != nil {
				bw, bh := ui.ImageSize(vm.Bitmap)
				if bw > 0 && bh > 0 {
					base := imageInitialScale(bw, bh, vw-80, vh-100)
					w, h := bw*base*vm.Zoom, bh*base*vm.Zoom
					ui.Image(c, vm.Bitmap).Key("image-preview-image").Size(w, h).Absolute().
						Left((vw-w)/2 + vm.X).Top((vh-h)/2 + vm.Y)
					if vm.BaseZoom != base {
						emit(Action{Kind: SetBaseZoom, Scale: base})
					}
				}
			} else {
				status := locales.ImageLoading()
				if !vm.Loading {
					status = markdownui.MissingImageMessage(vm.Label)
				}
				ui.Text(c, status).Key("image-preview-status").Absolute().Left(0).Right(0).Top(vh/2 - 12).
					TextColor(ui.RGB(255, 255, 255)).TextAlign(ui.Center)
			}
			previewToolbar(c, vm, vw, emit)
		})
	})
}

func imageInitialScale(bw, bh, vw, vh float32) float32 {
	if bw <= 0 || bh <= 0 || vw <= 0 || vh <= 0 {
		return 1
	}
	return min(float32(1), min(vw/bw, vh/bh))
}

// previewToolbar draws the title at the top-left and the commands at the
// top-right, on the viewer's chrome band. width is the window's, so the title
// can stop short of the controls instead of running under them.
func previewToolbar(c *ui.Context, vm ViewModel, width float32, emit func(Action)) {
	name := titleName(vm)
	folder := parentFolder(vm.Source)
	titleWidth := max(0, width-2*theme.ChromeInset-controlrow.Width(true)-toolbarTitleGap)

	ui.Column(c).Key("image-preview-title").Absolute().Top(theme.ChromeInset).Left(theme.ChromeInset).
		Width(titleWidth).Gap(1).Children(func() {
		ui.Text(c, name).SingleLine().Ellipsis("…").FontSize(13.5).FontWeight(500).
			TextColor(ui.RGB(255, 255, 255)).Label(name).Tooltip(vm.Source)
		// Under the name, where the file lives. A narrow window keeps the
		// title alone rather than a clipped second line.
		if folder != "" && titleWidth >= folderRoom {
			ui.Text(c, folder).Key("image-preview-folder").SingleLine().Ellipsis("…").
				FontSize(11).TextColor(theme.Eyebrow(true))
		}
	})

	// The backdrop is near-black in every appearance, so the row is built under
	// the dark theme even when the window is light: that is the rung of the ink
	// ladder and of SurfaceHover the scrim actually sits on.
	controls := *c.Theme()
	controls.Dark = true
	ui.Themed(c, &controls).Background(ui.Transparent).Absolute().
		Top(controlTop).Right(theme.ChromeInset).Width(controlrow.Width(true)).Height(controlrow.Size).
		Children(func() {
			controlrow.Render(c, controlrow.Model{
				Key:  "image-preview-controls",
				Zoom: vm.Zoom,
				Base: vm.BaseZoom,
				Trailing: &controlrow.Trailing{
					Key: "image-preview-close", Label: locales.ImageClosePreview(), Icon: icons.CloseMark(),
					Tooltip: keys.Tooltip(locales.ImageClosePreview(), "preview.close"),
					Run:     func() { emit(Action{Kind: Close}) },
				},
				OnZoom:  func(scale float32) { emit(Action{Kind: ZoomBy, Scale: scale}) },
				OnReset: func() { emit(Action{Kind: ResetView}) },
			})
		})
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
		return locales.ImagePreviewTitle()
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
