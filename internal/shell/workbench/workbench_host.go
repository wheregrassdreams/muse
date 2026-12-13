// Package shell composes the workbench frame with feature renderers.
package shell

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/shell/layout"
)

type SurfaceRenderer func()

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
	RenderTabs         func()
	DrawEditorJoin     func(ui.Element, float32, s.Color, float32)
	RenderCanvas       func(ui.Rect, PageSurface)
	RenderEditorHeader func()
	RenderInspector    func()
	InspectorOpen      func() bool
	RenderOverlays     func(ui.Rect)
	RenderChromeSlots  func(layout.Output)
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
		RenderPanel: func(surface Surface) {
			if render := composition.Surfaces[surface]; render != nil {
				render()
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
		RenderChromeSlots:  composition.RenderChromeSlots,
		PanelWidth:         composition.PanelWidth,
		ObserveInput:       composition.ObserveInput,
		Dispatch:           host.dispatch,
	})
	return host
}

// TogglePanel flips the leading sidebar and starts its reveal motion before
// dispatching, as the built-in toggle does. A framework slot that calls the
// app directly must come through here, or the panel state changes without the
// animated width following.
func (h *WorkbenchHost) TogglePanel() {
	if h == nil || h.layout == nil {
		return
	}
	live := h.layout.currentFrame()
	h.layout.revealPanel(panelTargetFor(!live.PanelOpen, live.PanelWidth))
	h.dispatch(Action{Kind: TogglePanel, PanelOpen: !live.PanelOpen, PanelWidth: live.PanelWidth, Surface: live.Surface})
}

func (h *WorkbenchHost) Render() {
	if h != nil && h.layout != nil {
		h.layout.Render()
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
