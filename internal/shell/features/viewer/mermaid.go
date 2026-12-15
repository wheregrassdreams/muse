// Mermaid preview: a vector diagram at its intrinsic size below the title band.
package viewer

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/editor/core/markdown/diagrams"
	"github.com/wheregrassdreams/tarn/i18n"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	hosting "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	uiviewer "github.com/wheregrassdreams/tarn/internal/ui/preview/viewer"
)

// mermaidToolbarHeight is the title row's band above the canvas; the shared
// viewer clips the diagram to everything below it.
const mermaidToolbarHeight float32 = 48

// Zoom bounds: a diagram smaller than a quarter of its box is unreadable, and
// past 4x the node labels turn into pixels.
const (
	mermaidMinZoom float32 = 0.25
	mermaidMaxZoom float32 = 4
)

// MermaidContent hosts one diagram preview. It owns the diagram snapshot;
// Session owns the view, gestures and lifecycle.
type MermaidContent struct {
	Session

	source  string
	model   diagrams.Result
	diagram markdownui.Diagram
}

// NewMermaidContent snapshots the neutral diagram model. The editor remains
// the owner of source and selection; this surface only changes its viewport.
func NewMermaidContent(source string, model diagrams.Result, onClose func()) *MermaidContent {
	model.Labels = append([]diagrams.Label(nil), model.Labels...)
	content := &MermaidContent{
		Session: NewSession(true),
		source:  source,
		model:   model,
		diagram: markdownui.DiagramFromResult(model),
	}
	// NoFit content keeps its intrinsic 100 % base: there is no fitted scale
	// for the viewer to report, so the adapter seeds it.
	content.baseZoom = 1
	content.Hooks = Hooks{
		Copy: func(uiviewer.Action) {
			if c := ui.Current(); c != nil && content.source != "" {
				c.WriteClipboard(content.source)
			}
		},
		Release: func() {
			content.model = diagrams.Result{}
			content.diagram = markdownui.Diagram{}
			if onClose != nil {
				onClose()
			}
		},
	}
	return content
}

// Render draws the preview through the shared viewer. The adapter supplies
// the vector diagram and its 100 % transform; Session owns the chrome and the
// interaction rules.
func (s *MermaidContent) Render() {
	if s == nil {
		return
	}
	s.Session.Render(s.previewModel)
}

// previewModel is the shared viewer's state for one frame. Mermaid frames the
// diagram at its intrinsic size (NoFit) below a 48 DIP title band, keeps the
// dark scrim, and asks for the gestures the diagram preview has always had.
func (s *MermaidContent) previewModel(windowW, windowH float32) uiviewer.Model {
	return s.Session.Decorate(uiviewer.Model{
		Open:  true,
		Key:   "mermaid-preview",
		Title: "Mermaid preview",

		Content: s.vectorContent(),

		// The diagram sits on the viewer's near-black sheet, and its fades
		// take the same tint.
		Scrim:      uiviewer.DefaultScrim,
		CloseLabel: i18n.CommonClose(),
		Viewport: ui.Rect{
			X: 0, Y: mermaidToolbarHeight,
			W: windowW, H: max(windowH-mermaidToolbarHeight, 0),
		},
		Policy: uiviewer.Policy{
			Band:             mermaidToolbarHeight,
			Wheel:            uiviewer.WheelModifierZooms,
			NoFit:            true,
			Keyboard:         true,
			DoubleClickReset: true,
			Fades:            true,
			// Backdrop clicks dismiss exactly as the image preview's do: a
			// click on the diagram or a drag that pans keeps it open.
			KeepOpenOnBackdrop: false,
			MinZoom:            mermaidMinZoom,
			MaxZoom:            mermaidMaxZoom,
		},
	})
}

// vectorContent adapts the parsed diagram to the shared viewer: an intrinsic
// size, a vector painter, no selectable text and no opaque plate (the diagram
// keeps the preview's dark scrim as its backdrop).
func (s *MermaidContent) vectorContent() uiviewer.Content {
	if s.model.Width <= 0 || s.model.Height <= 0 {
		return nil
	}
	return diagramContent{
		diagram: s.diagram,
		width:   s.model.Width,
		height:  s.model.Height,
	}
}

type diagramContent struct {
	diagram       markdownui.Diagram
	width, height float32
}

func (d diagramContent) Size() (float32, float32) { return d.width, d.height }

// Draw paints the diagram into the frame's window rectangle. The diagram is
// vector work scaled by the rectangle, so zooming stays crisp instead of
// resampling a snapshot.
func (d diagramContent) Draw(frame uiviewer.Frame) {
	c := ui.Current()
	if d.width <= 0 || d.height <= 0 || frame.Painter == nil ||
		frame.Rect.W <= 0 || frame.Rect.H <= 0 {
		return
	}
	theme := frame.Theme
	if theme == nil && c != nil {
		theme = c.Theme()
	}
	d.diagram.Draw(frame.Painter, frame.Rect, theme)
}

func (d diagramContent) Selectable() *uiviewer.TextLayer { return nil }

func (d diagramContent) Plate(ui.Rect) (uiviewer.Plate, bool) { return uiviewer.Plate{}, false }

var _ hosting.Content = (*MermaidContent)(nil)
var _ hosting.Bindable = (*MermaidContent)(nil)
var _ hosting.FocusLifecycle = (*MermaidContent)(nil)
var _ uiviewer.Content = diagramContent{}

type MermaidOptions struct {
	Windows    *hosting.Manager
	Placement  hosting.Placement
	Invalidate func()
	OnError    func(error)
}

// MermaidRequest is the diagram the shell asks the preview to open.
type MermaidRequest struct {
	Source string
	Model  diagrams.Result
}

type MermaidHost interface {
	Open(MermaidRequest) error
	Close()
	IsOpen() bool
}

func NewMermaidHost(options MermaidOptions) *Controller[MermaidRequest] {
	return NewController[MermaidRequest](
		HostOptions{
			Windows: options.Windows, Placement: options.Placement,
			Invalidate: options.Invalidate, OnError: options.OnError,
			InvalidateOnSelfClose: true,
		},
		nil,
		func(request MermaidRequest) hosting.Content {
			return NewMermaidContent(request.Source, request.Model, nil)
		},
	)
}
