package tablepreview

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/viewport"
	hosting "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/hosting"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/preview"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// Content hosts one table preview. It owns the detached snapshot, the
// laid-out table and the view transform; framework/preview owns the overlay,
// the scrim, the chrome row, gestures, the plate, fades and clipping.
type Content struct {
	snapshot Snapshot
	layout   *tableLayout
	title    string
	subtitle string

	view      viewport.Transform
	baseZoom  float32
	selection preview.Selection

	// pressX, pressY and pressOnContent persist the press the shared viewer
	// reports each frame, so a backdrop release can tell a click from a drag.
	pressX, pressY float32
	pressOnContent bool

	controls hosting.Controls
	onClose  func()
	closed   bool
}

// NewContent copies snapshot and lays it out once in font. The preview is
// read-only: it never writes to the editor and outlives any edit that follows.
func NewContent(snapshot Snapshot, font Font, onClose func()) *Content {
	snapshot = snapshot.clone()
	return &Content{
		snapshot: snapshot,
		layout:   newTableLayout(snapshot, font),
		title:    i18n.TablePreviewTitle(),
		subtitle: fmt.Sprintf("%d × %d", snapshot.Rows(), snapshot.Columns()),
		view:     viewport.NewTransform(),
		onClose:  onClose,
	}
}

func (s *Content) Bind(controls hosting.Controls) { s.controls = controls }

// Render draws the preview through the shared full-window viewer. The
// adapter supplies the table and the actions' state; the shared component
// supplies the chrome and the interaction rules.
func (s *Content) Render(c *ui.Context) {
	if s == nil || s.closed || s.layout == nil {
		return
	}
	winW, winH := c.Size()
	if winW <= 0 || winH <= 0 {
		winW, winH = 1200, 800
	}
	preview.Render(c, s.previewModel(), func(action preview.Action) {
		s.apply(c, action, winW, winH)
	})
}

// previewModel is the shared viewer's state for one frame. Tables fit the
// window like images, keep the image preview's wheel and backdrop rules, and
// ask for overflow fades because a wide table can still be panned past the
// canvas at 100 %.
func (s *Content) previewModel() preview.Model {
	return preview.Model{
		Open: true, Key: "table-preview", Title: s.title, Subtitle: s.subtitle,
		Content:  s,
		Zoom:     s.view.Zoom,
		BaseZoom: s.baseZoom,
		X:        s.view.X, Y: s.view.Y,
		Dragging: s.view.Dragging, DragX: s.view.DragX, DragY: s.view.DragY,
		PressX: s.pressX, PressY: s.pressY, PressOnContent: s.pressOnContent,
		Selection:  s.selection,
		Scrim:      preview.DefaultScrim,
		CloseLabel: i18n.CommonClose(),
		Policy:     preview.Policy{Fades: true},
	}
}

// Size is the laid-out table's intrinsic size in content-local DIPs.
func (s *Content) Size() (float32, float32) {
	if s == nil || s.closed || s.layout == nil {
		return 0, 0
	}
	return s.layout.width, s.layout.height
}

// Draw paints the grid and its text into the frame, scaled by zoom.
func (s *Content) Draw(c *ui.Context, frame preview.Frame) {
	if s == nil || s.closed || s.layout == nil {
		return
	}
	s.layout.draw(frame.Painter, frame.Rect, frame.Scale, frame.Theme)
}

// Selectable is the table's displayed text: one run per wrapped line, ordered
// by row, then column. A line may hold several styled spans, but its run text
// is the marker-free text as painted, so Copy joins cells with a tab and rows
// with a newline without ever exposing Markdown source.
func (s *Content) Selectable() *preview.TextLayer {
	if s == nil || s.closed || s.layout == nil {
		return nil
	}
	return s.layout.layer
}

// Plate asks the viewer for the opaque paper sheet the transparent table
// needs. Padding is content-local, so it zooms with the table; the radius is
// the shared card radius in window DIPs.
func (s *Content) Plate(ui.Rect) (preview.Plate, bool) {
	return preview.Plate{PadX: 16, PadY: 12, Radius: theme.CardRadius}, true
}

// apply maps the shared viewer's typed actions onto the adapter's state.
func (s *Content) apply(c *ui.Context, action preview.Action, winW, winH float32) {
	if s == nil || s.closed {
		return
	}
	if s.selection.Apply(action) {
		c.Invalidate()
		return
	}
	switch action.Kind {
	case preview.Close:
		if s.controls != nil {
			s.controls.CloseSelf()
		}
		return
	case preview.Copy:
		if text := s.layout.layer.SelectedText(s.selection); text != "" {
			c.WriteClipboard(text)
		}
	case preview.ZoomBy:
		s.zoomBy(action, winW, winH)
	case preview.PanBy:
		s.view.PanBy(action.DX, action.DY)
	case preview.BeginDrag:
		// A press starts a gesture; the BeginDrag a pan sends while dragging
		// only moves its origin and leaves the press alone.
		if !s.view.Dragging {
			s.pressX, s.pressY, s.pressOnContent = action.PointerX, action.PointerY, action.OnContent
		}
		s.view.BeginDrag(action.PointerX, action.PointerY)
	case preview.EndDrag:
		s.view.EndDrag()
	case preview.ResetView:
		s.view.Reset()
	case preview.SetBaseZoom:
		s.baseZoom = action.Scale
	}
	c.Invalidate()
}

// zoomBy scales the view. A pointer-anchored zoom (a pinch or a modified
// wheel) keeps the table point under the pointer still; a toolbar or key zoom
// anchors at the canvas centre, as the image preview's does.
func (s *Content) zoomBy(action preview.Action, winW, winH float32) {
	if action.Scale <= 0 || s.layout.width <= 0 || s.layout.height <= 0 {
		return
	}
	model := s.previewModel()
	next := model.ClampZoom(s.view.Zoom * action.Scale)
	if next == s.view.Zoom {
		return
	}
	frame := model.Frame(winW, winH)
	if frame.Rect.W <= 0 || frame.Rect.H <= 0 {
		s.view.Zoom = next
		return
	}
	pointerX, pointerY := action.PointerX, action.PointerY
	if !action.AtPointer {
		pointerX = frame.Canvas.X + frame.Canvas.W/2
		pointerY = frame.Canvas.Y + frame.Canvas.H/2
	}
	anchorX, anchorY := frame.ContentPoint(pointerX, pointerY)
	centred := preview.FittedRect(s.layout.width, s.layout.height, next,
		model.BaseScale(winW, winH), 0, 0, frame.Canvas)
	nextScale := centred.W / s.layout.width
	s.view.Zoom = next
	s.view.X = pointerX - centred.X - anchorX*nextScale
	s.view.Y = pointerY - centred.Y - anchorY*nextScale
}

// Close releases the snapshot and reports the close once.
func (s *Content) Close() {
	if s == nil || s.closed {
		return
	}
	s.closed = true
	s.snapshot = Snapshot{}
	s.layout = nil
	s.view.EndDrag()
	if s.onClose != nil {
		s.onClose()
	}
}

func (s *Content) Focused() {}
func (s *Content) Blurred() {}

// IsClosed reports whether the preview has released its snapshot. The host
// manager asks it before it paints a closing surface.
func (s *Content) IsClosed() bool { return s == nil || s.closed }

var _ hosting.Content = (*Content)(nil)
var _ hosting.Bindable = (*Content)(nil)
var _ hosting.FocusLifecycle = (*Content)(nil)
var _ preview.Content = (*Content)(nil)
