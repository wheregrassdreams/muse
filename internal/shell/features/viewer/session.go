package viewer

import (
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	uiviewer "github.com/wheregrassdreams/tarn/internal/ui/preview/viewer"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll/viewport"
)

type Hooks struct {
	Copy    func(uiviewer.Action)
	Change  func()
	Release func()
}

type Session struct {
	view      viewport.Transform
	baseZoom  float32
	pressX    float32
	pressY    float32
	pressOn   bool
	closed    bool
	anchored  bool
	version   *ui.Signal[int]
	controls  hosting.Controls
	Hooks     Hooks
	onClose   func()
	Selection uiviewer.Selection
}

func NewSession(anchoredZoom bool) Session {
	return Session{view: viewport.NewTransform(), anchored: anchoredZoom, version: ui.NewSignal(0)}
}

func (s *Session) View() *viewport.Transform { return &s.view }
func (s *Session) BaseZoom() float32         { return s.baseZoom }
func (s *Session) Closed() bool              { return s == nil || s.closed }
func (s *Session) Touch() {
	if s == nil || s.version == nil {
		return
	}
	s.version.Update(func(n int) int { return n + 1 })
}

func (s *Session) SetOnClose(onClose func())      { s.onClose = onClose }
func (s *Session) Bind(controls hosting.Controls) { s.controls = controls }
func (s *Session) Focused()                       {}
func (s *Session) Blurred()                       {}
func (s *Session) Dynamic(render func(windowW, windowH float32)) {
	c := ui.Current()
	if s == nil || s.Closed() || c == nil || render == nil || s.version == nil {
		return
	}
	size := c.Size()
	ui.Dynamic(func() {
		s.version.Get()
		if s.Closed() {
			return
		}
		windowW, windowH := size.Get().Width, size.Get().Height
		if windowW <= 0 || windowH <= 0 {
			windowW, windowH = 1200, 800
		}
		render(windowW, windowH)
	})
}

func (s *Session) Render(build func(windowW, windowH float32) uiviewer.Model) {
	s.Dynamic(func(windowW, windowH float32) {
		uiviewer.Render(build(windowW, windowH), func(action uiviewer.Action) {
			s.Apply(action, build(windowW, windowH), windowW, windowH)
		})
	})
}

func (s *Session) Close() {
	if s == nil || s.closed {
		return
	}
	s.closed = true
	s.Touch()
	s.view.EndDrag()
	if s.Hooks.Release != nil {
		s.Hooks.Release()
	}
	if s.onClose != nil {
		s.onClose()
	}
}

func (s *Session) Decorate(m uiviewer.Model) uiviewer.Model {
	if s == nil {
		return m
	}
	m.Zoom = s.view.Zoom
	m.BaseZoom = s.baseZoom
	m.X, m.Y = s.view.X, s.view.Y
	m.Dragging, m.DragX, m.DragY = s.view.Dragging, s.view.DragX, s.view.DragY
	m.PressX, m.PressY, m.PressOnContent = s.pressX, s.pressY, s.pressOn
	m.Selection = s.Selection
	return m
}

func (s *Session) Apply(action uiviewer.Action, model uiviewer.Model, windowW, windowH float32) bool {
	if s == nil || s.closed {
		return false
	}
	if s.Selection.Apply(action) {
		if !s.Selection.Dragging {
			s.changed()
		}
		return true
	}
	switch action.Kind {
	case uiviewer.Close:
		if s.controls != nil {
			s.controls.CloseSelf()
		}
		return false
	case uiviewer.Copy:
		if s.Hooks.Copy != nil {
			s.Hooks.Copy(action)
		}
	case uiviewer.ZoomBy:
		if s.anchored {
			s.zoomBy(action, model, windowW, windowH)
		} else {
			s.view.ZoomBy(action.Scale)
		}
	case uiviewer.PanBy:
		s.view.PanBy(action.DX, action.DY)
	case uiviewer.BeginDrag:
		if !s.view.Dragging {
			s.pressX, s.pressY, s.pressOn = action.PointerX, action.PointerY, action.OnContent
		}
		s.view.BeginDrag(action.PointerX, action.PointerY)
	case uiviewer.EndDrag:
		s.view.EndDrag()
	case uiviewer.ResetView:
		s.view.Reset()
	case uiviewer.SetBaseZoom:
		s.baseZoom = action.Scale
	default:
		return false
	}
	if s.view.Dragging {
		return false
	}
	s.changed()
	return true
}

func (s *Session) zoomBy(action uiviewer.Action, model uiviewer.Model, windowW, windowH float32) {
	if action.Scale <= 0 || model.Content == nil {
		return
	}
	width, height := model.Content.Size()
	if width <= 0 || height <= 0 {
		return
	}
	next := model.ClampZoom(s.view.Zoom * action.Scale)
	if next == s.view.Zoom {
		return
	}
	frame := model.Frame(windowW, windowH)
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
	centred := uiviewer.FittedRect(width, height, next, model.BaseScale(windowW, windowH), 0, 0, frame.Canvas)
	nextScale := centred.W / width
	s.view.Zoom = next
	s.view.X = pointerX - centred.X - anchorX*nextScale
	s.view.Y = pointerY - centred.Y - anchorY*nextScale
}

func (s *Session) changed() {
	s.Touch()
	if s.Hooks.Change != nil {
		s.Hooks.Change()
	}
}
