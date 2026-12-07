package mermaidpreview

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/markdown/diagrams"
	"muse/locales"
	"muse/nativeui/workbench/framework/components/controlrow"
	"muse/nativeui/workbench/framework/components/icons"
	"muse/nativeui/workbench/framework/components/viewport"
	hosting "muse/nativeui/workbench/framework/hosting"
	keys "muse/nativeui/workbench/framework/keys"
	markdownui "muse/nativeui/workbench/framework/markdown"
	"muse/nativeui/workbench/framework/overflowfade"
	"muse/theme"
)

// mermaidToolbarHeight is the title row's band above the canvas; the canvas
// clips to everything below it.
const mermaidToolbarHeight float32 = 48

// mermaidCanvasTint is the preview's own backdrop: the fade marks the diagram
// continuing under the same near-black sheet, not a grey band over it.
var mermaidCanvasTint = ui.RGBA(0, 0, 0, 0.88)

type Content struct {
	source   string
	model    diagrams.Result
	diagram  markdownui.Diagram
	view     mermaidview
	controls hosting.Controls
	onClose  func()
	closed   bool

	// The fade strips the last frame painted, for measuring and tests.
	fadeTop, fadeBottom, fadeLeft, fadeRight ui.Handle
}

// NewContent snapshots the neutral diagram model. The editor remains the
// owner of source and selection; this surface only changes its viewport.
func NewContent(source string, model diagrams.Result, onClose func()) *Content {
	model.Labels = append([]diagrams.Label(nil), model.Labels...)
	return &Content{source: source, model: model, diagram: markdownui.DiagramFromResult(model), view: newMermaidview(), onClose: onClose}
}

func (s *Content) Bind(controls hosting.Controls) { s.controls = controls }

func (s *Content) Render(c *ui.Context) {
	if s == nil || s.closed {
		return
	}
	t := c.Theme()
	windowW, windowH := c.Size()
	canvasBox := ui.Rect{X: 0, Y: mermaidToolbarHeight, W: windowW, H: max(windowH-mermaidToolbarHeight, 0)}
	root := ui.Box(c).Key("mermaid-preview").Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Background(mermaidCanvasTint).Focusable().Focus().HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputKeyDown:
			return s.key(canvasBox, ev)
		case ui.InputText, ui.InputCompose, ui.InputCommand, ui.InputKeyUp:
			return true
		case ui.InputScroll:
			s.scroll(canvasBox, ev)
			return true
		case ui.InputZoom:
			s.view.zoomAt(ev.X, ev.Y, canvasBox, ev.Scale)
			return true
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
			if ev.Clicks >= 2 {
				s.view.reset()
				return true
			}
			s.view.beginDrag(ev.X, ev.Y)
			return true
		case ui.InputPointerMove:
			if _, _, ok := s.view.dragTo(ev.X, ev.Y); ok {
				return true
			}
		case ui.InputPointerUp:
			if s.view.dragging {
				s.view.endDrag()
				return true
			}
		}
		return false
	})
	root.Children(func() {
		canvas := s.view.canvas(canvasBox, s.model.Width, s.model.Height)
		ui.Box(c).Key("mermaid-preview-canvas").Absolute().Top(mermaidToolbarHeight).Left(0).Right(0).Bottom(0).
			Draw(func(p *ui.Painter, r ui.Rect) {
				// The diagram is clipped to the canvas's own box: a panned
				// diagram never draws over the toolbar or the window edge.
				p.Clip(canvasBox, 0, func() {
					s.diagram.Draw(p, canvas, t)
				})
			})
		// The sheet thins where the diagram runs past the canvas, and only
		// there: the same overflow rule every scroller follows.
		ui.Box(c).Key("mermaid-preview-fade").Absolute().Top(mermaidToolbarHeight).Left(0).Right(0).Bottom(0).
			IgnoreInput(true).Children(func() {
			overflowfade.Show(c, ui.Rect{}, overflowfade.Fade{
				Edges:  s.view.edges(canvasBox, s.model.Width, s.model.Height),
				Reach:  26,
				Tint:   mermaidCanvasTint,
				Top:    &s.fadeTop,
				Bottom: &s.fadeBottom,
				Left:   &s.fadeLeft,
				Right:  &s.fadeRight,
			})
		})
		// The scrim is dark in both appearances, so the chrome controls are
		// built under the dark theme even when the window is light.
		controls := *t
		controls.Dark = true
		ui.Row(c).Key("mermaid-preview-toolbar").Absolute().Top(10).Left(theme.ChromeInset).Right(theme.ChromeInset).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "Mermaid preview").TextColor(ui.RGB(255, 255, 255)).Grow(1)
			ui.Themed(c, &controls).Background(ui.Transparent).Children(func() {
				controlrow.Button(c, controlrow.ButtonModel{
					Key: "mermaid-preview-close", Icon: icons.CloseMark(), Label: locales.CommonClose(), Enabled: true,
					Tooltip: keys.Tooltip(locales.CommonClose(), "preview.close"),
					Run: func() {
						if s.controls != nil {
							s.controls.CloseSelf()
						}
					},
				})
			})
		})
		// The view controls ride the same chrome row the picture page and the
		// lightbox wear, out of the diagram's way, with the diagram's own zoom
		// limits and no trailing action.
		if canvasBox.W > 0 && canvasBox.H > 0 {
			ui.Themed(c, &controls).Background(ui.Transparent).Absolute().
				Right(theme.ChromeInset).Bottom(theme.ChromeInset).
				Width(controlrow.Width(false)).Height(controlrow.Size).Children(func() {
				controlrow.Render(c, controlrow.Model{
					Key:  "mermaid-preview-controls",
					Zoom: s.view.Zoom,
					Base: 1,
					// The diagram has its own zoom floor and ceiling.
					MinZoom: mermaidMinZoom, MaxZoom: mermaidMaxZoom,
					OnZoom:  func(scale float32) { s.view.zoomBy(scale, canvasBox) },
					OnReset: func() { s.view.reset() },
				})
			})
		}
	})
}

// scroll maps a wheel or trackpad gesture: plain scroll pans the diagram; the
// platform's zoom modifier (Command on macOS, Control elsewhere) zooms about
// the pointer, as the image preview's pinch does.
func (s *Content) scroll(box ui.Rect, ev ui.InputEvent) {
	if ev.Mods&(ui.Ctrl|ui.Super) != 0 && ev.DY != 0 {
		s.view.zoomAt(ev.X, ev.Y, box, viewport.ScrollZoom(ev.DY))
		return
	}
	s.view.panBy(-ev.DX, -ev.DY)
}

// key maps the preview's keys: Escape closes, Command-0 fits the diagram,
// and the zoom keys scale about the centre for a keyboard-only reader.
func (s *Content) key(canvasBox ui.Rect, ev ui.InputEvent) bool {
	switch {
	case ev.Key == ui.KeyEscape:
		if s.controls != nil {
			s.controls.CloseSelf()
		}
	case ev.Key == ui.Key0 && ev.Mods&ui.Cmd != 0:
		s.view.reset()
	case ev.Key == ui.KeyEqual:
		s.view.zoomBy(1.25, canvasBox)
	case ev.Key == ui.KeyMinus:
		s.view.zoomBy(1/1.25, canvasBox)
	default:
		return true
	}
	return true
}

func (s *Content) Close() {
	if s == nil || s.closed {
		return
	}
	s.closed = true
	s.model = diagrams.Result{}
	s.diagram = markdownui.Diagram{}
	if s.onClose != nil {
		s.onClose()
	}
}

func (s *Content) Focused() {}
func (s *Content) Blurred() {}

var _ hosting.Content = (*Content)(nil)
var _ hosting.Bindable = (*Content)(nil)
var _ hosting.FocusLifecycle = (*Content)(nil)
