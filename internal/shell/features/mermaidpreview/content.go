// Package mermaidpreview hosts a Mermaid diagram's full-window preview. The
// feature owns the diagram snapshot and the view transform and implements
// hosting.Content; the generic shell — overlay, scrim, chrome row, gestures,
// fades and clipping — is internal/ui/preview/viewer.
package mermaidpreview

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/markdown/diagrams"
	"github.com/wheregrassdreams/tarn/i18n"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	hosting "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	"github.com/wheregrassdreams/tarn/internal/ui/preview/viewer"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll/viewport"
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

// Content hosts one diagram preview. It owns the diagram snapshot and the view
// transform; the shared internal/ui/preview/viewer component owns the overlay,
// the scrim, the chrome row, gestures, fades and clipping.
type Content struct {
	source   string
	model    diagrams.Result
	diagram  markdownui.Diagram
	view     viewport.Transform
	controls hosting.Controls
	onClose  func()
	closed   bool

	// pressX, pressY and pressOnContent persist the press the shared viewer
	// reports each frame, as the image preview does for its backdrop rule.
	pressX, pressY float32
	pressOnContent bool

	// version drives a ui.Dynamic rebuild after an action changes the plain
	// Go view state: v1 has no c.Invalidate, so the adapter tells its own
	// binding that the model it builds from moved.
	version *ui.Signal[int]
}

// NewContent snapshots the neutral diagram model. The editor remains the
// owner of source and selection; this surface only changes its viewport.
func NewContent(source string, model diagrams.Result, onClose func()) *Content {
	model.Labels = append([]diagrams.Label(nil), model.Labels...)
	return &Content{
		source:  source,
		model:   model,
		diagram: markdownui.DiagramFromResult(model),
		view:    viewport.NewTransform(),
		onClose: onClose,
		version: ui.NewSignal(0),
	}
}

func (s *Content) Bind(controls hosting.Controls) { s.controls = controls }

// Render draws the preview through the shared full-window viewer. The adapter
// supplies the vector diagram and its 100 % transform; the viewer package owns
// the chrome and the interaction rules.
func (s *Content) Render() {
	c := ui.Current()
	if s == nil || s.closed {
		return
	}
	// The window size and the adapter's version are readers in v1: the
	// viewer is rebuilt when the window resizes or an action moves the
	// plain Go view state, in place of the removed c.Invalidate.
	size := c.Size()
	ui.Dynamic(func() {
		s.version.Get()
		if s.closed {
			return
		}
		windowW, windowH := size.Get().Width, size.Get().Height
		viewer.Render(s.previewModel(windowW, windowH), func(action viewer.Action) {
			s.apply(action, windowW, windowH)
		})
	})
}

// touch asks the view to build again after an action changed the adapter's
// state.
func (s *Content) touch() {
	if s.version != nil {
		s.version.Update(func(n int) int { return n + 1 })
	}
}

// previewModel is the shared viewer's state for one frame. Mermaid frames the
// diagram at its intrinsic size (NoFit) below a 48 DIP title band, keeps the
// dark scrim, and asks for the gestures the diagram preview has always had.
func (s *Content) previewModel(windowW, windowH float32) viewer.Model {
	return viewer.Model{
		Open:  true,
		Key:   "mermaid-preview",
		Title: "Mermaid preview",

		Content:  s.vectorContent(),
		Zoom:     s.view.Zoom,
		BaseZoom: 1,
		X:        s.view.X, Y: s.view.Y,
		Dragging: s.view.Dragging, DragX: s.view.DragX, DragY: s.view.DragY,
		PressX: s.pressX, PressY: s.pressY, PressOnContent: s.pressOnContent,

		// The diagram sits on the viewer's near-black sheet, and its fades
		// take the same tint.
		Scrim:      viewer.DefaultScrim,
		CloseLabel: i18n.CommonClose(),
		Viewport: ui.Rect{
			X: 0, Y: mermaidToolbarHeight,
			W: windowW, H: max(windowH-mermaidToolbarHeight, 0),
		},
		Policy: viewer.Policy{
			Band:             mermaidToolbarHeight,
			Wheel:            viewer.WheelModifierZooms,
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
	}
}

// vectorContent adapts the parsed diagram to the shared viewer: an intrinsic
// size, a vector painter, no selectable text and no opaque plate (the diagram
// keeps the preview's dark scrim as its backdrop).
func (s *Content) vectorContent() viewer.Content {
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
func (d diagramContent) Draw(frame viewer.Frame) {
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

func (d diagramContent) Selectable() *viewer.TextLayer { return nil }

func (d diagramContent) Plate(ui.Rect) (viewer.Plate, bool) { return viewer.Plate{}, false }

// apply maps the shared viewer's typed actions back onto the adapter's view
// state. It is the only place Mermaid state changes.
func (s *Content) apply(action viewer.Action, windowW, windowH float32) {
	switch action.Kind {
	case viewer.Close:
		if s.controls != nil {
			s.controls.CloseSelf()
		}
		return
	case viewer.Copy:
		if c := ui.Current(); c != nil && s.source != "" {
			c.WriteClipboard(s.source)
		}
	case viewer.ZoomBy:
		s.zoomBy(action.Scale, action.AtPointer, action.PointerX, action.PointerY, windowW, windowH)
	case viewer.PanBy:
		s.view.PanBy(action.DX, action.DY)
	case viewer.BeginDrag:
		// A press starts a gesture; the BeginDrag a pan sends while dragging
		// only moves its origin and leaves the press alone.
		if !s.view.Dragging {
			s.pressX, s.pressY, s.pressOnContent = action.PointerX, action.PointerY, action.OnContent
		}
		s.view.BeginDrag(action.PointerX, action.PointerY)
	case viewer.EndDrag:
		s.view.EndDrag()
	case viewer.ResetView:
		s.view.Reset()
	case viewer.SetBaseZoom:
		// NoFit content keeps its intrinsic 100 % base; the viewer does not
		// emit this, but ignoring it keeps the adapter exhaustive.
	}
	// Rebuilding mid-gesture would drop the press's pointer capture. The
	// gesture's own moves already updated the view, so the card is remade
	// once, on release.
	if s.view.Dragging {
		return
	}
	s.touch()
}

// zoomBy scales the view by scale. A pointer-anchored zoom (pinch, modified
// wheel) keeps the content point under the pointer still; every other zoom
// anchors at the canvas centre, as the old viewer's buttons and keys did.
func (s *Content) zoomBy(scale float32, atPointer bool, pointerX, pointerY, windowW, windowH float32) {
	if scale <= 0 || s.model.Width <= 0 || s.model.Height <= 0 {
		return
	}
	model := s.previewModel(windowW, windowH)
	next := model.ClampZoom(s.view.Zoom * scale)
	if next == s.view.Zoom {
		return
	}
	frame := model.Frame(windowW, windowH)
	if frame.Rect.W <= 0 || frame.Rect.H <= 0 {
		s.view.Zoom = next
		return
	}
	if !atPointer {
		pointerX = frame.Canvas.X + frame.Canvas.W/2
		pointerY = frame.Canvas.Y + frame.Canvas.H/2
	}
	anchorX, anchorY := frame.ContentPoint(pointerX, pointerY)
	centred := viewer.FittedRect(s.model.Width, s.model.Height, next, 1, 0, 0, frame.Canvas)
	nextScale := centred.W / s.model.Width
	s.view.Zoom = next
	s.view.X = pointerX - centred.X - anchorX*nextScale
	s.view.Y = pointerY - centred.Y - anchorY*nextScale
}

func (s *Content) Close() {
	if s == nil || s.closed {
		return
	}
	s.closed = true
	s.touch()
	s.model = diagrams.Result{}
	s.diagram = markdownui.Diagram{}
	s.view.EndDrag()
	if s.onClose != nil {
		s.onClose()
	}
}

func (s *Content) Focused() {}
func (s *Content) Blurred() {}

var _ hosting.Content = (*Content)(nil)
var _ hosting.Bindable = (*Content)(nil)
var _ hosting.FocusLifecycle = (*Content)(nil)
var _ viewer.Content = diagramContent{}
