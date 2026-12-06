// Package shell composes the workbench frame with feature renderers.
package shell

import (
	"github.com/egoist/mygo/ui"
)

type SurfaceRenderer func(*ui.Context)

type ActionPorts struct {
	SelectSurface   func(Surface)
	TogglePanel     func(open bool, width float32, surface Surface)
	Geometry        func(open bool, width float32, surface Surface)
	OpenSettings    func()
	ToggleInspector func()
}

// Composition is the full view boundary between workbench and application.
// The host chooses the renderer for the selected shell surface, places the
// shared editor canvas and overlays, and translates shell actions into typed
// application actions.
type Composition struct {
	Frame              func() Frame
	Surfaces           map[Surface]SurfaceRenderer
	RenderTabs         func(*ui.Context)
	DrawEditorJoin     func(*ui.Context, ui.Element, float32, ui.Color, float32)
	RenderCanvas       func(*ui.Context, ui.Rect, PageSurface)
	RenderEditorHeader func(*ui.Context)
	RenderInspector    func(*ui.Context)
	InspectorOpen      func() bool
	RenderOverlays     func(*ui.Context, ui.Rect)
	PanelWidth         func(float32)
	ObserveInput       func(ui.InputEvent)
	Actions            ActionPorts
}

type WorkbenchHost struct {
	composition Composition
	layout      *Layout
}

func NewWorkbenchHost(composition Composition) *WorkbenchHost {
	host := &WorkbenchHost{composition: composition}
	host.layout = NewLayout(LayoutPorts{
		Frame: composition.Frame,
		RenderPanel: func(c *ui.Context, surface Surface) {
			if render := composition.Surfaces[surface]; render != nil {
				render(c)
			}
		},
		RenderTabs:         composition.RenderTabs,
		DrawEditorJoin:     composition.DrawEditorJoin,
		RenderCanvas:       composition.RenderCanvas,
		RenderEditorHeader: composition.RenderEditorHeader,
		RenderInspector:    composition.RenderInspector,
		InspectorOpen:      composition.InspectorOpen,
		ToggleInspector:    composition.Actions.ToggleInspector,
		RenderOverlays:     composition.RenderOverlays,
		PanelWidth:         composition.PanelWidth,
		ObserveInput:       composition.ObserveInput,
		Dispatch:           host.dispatch,
	})
	return host
}

func (h *WorkbenchHost) Render(c *ui.Context) {
	if h != nil && h.layout != nil {
		h.layout.Render(c)
	}
}

func (h *WorkbenchHost) dispatch(action Action) {
	if h == nil {
		return
	}
	switch action.Kind {
	case SelectSurface:
		if h.composition.Actions.SelectSurface != nil {
			h.composition.Actions.SelectSurface(action.Surface)
		}
	case TogglePanel:
		if h.composition.Actions.TogglePanel != nil {
			h.composition.Actions.TogglePanel(action.PanelOpen, action.PanelWidth, action.Surface)
		}
	case PanelGeometryChanged:
		if h.composition.Actions.Geometry != nil {
			h.composition.Actions.Geometry(action.PanelOpen, action.PanelWidth, action.Surface)
		}
	case OpenSettings:
		if h.composition.Actions.OpenSettings != nil {
			h.composition.Actions.OpenSettings()
		}
	case ToggleInspector:
		if h.composition.Actions.ToggleInspector != nil {
			h.composition.Actions.ToggleInspector()
		}
	}
}
