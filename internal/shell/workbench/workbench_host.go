// Package workbench composes the workbench frame with feature renderers.
package workbench

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	chromehost "github.com/wheregrassdreams/tarn/internal/shell/chrome"
	"github.com/wheregrassdreams/tarn/internal/shell/sidebarhost"
)

type SurfaceRenderer func()

type ActionPorts struct {
	SelectSurface   func(Surface)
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
	RenderCanvas       func(ui.Rect, MainSurface)
	ContentBounds      func(ui.Rect)
	RenderInspector    func()
	InspectorOpen      func() bool
	InspectorPlacement func() InspectorTogglePlacement
	RenderOverlays     func(ui.Rect)
	// Sidebar configures the window's one sidebar host: the persisted default
	// and the limits. The workbench sets its change callback.
	Sidebar      sidebarhost.Config
	ObserveInput func(ui.InputEvent)
	Actions      ActionPorts
}

type WorkbenchHost struct {
	composition Composition
	composer    *Composer
}

func NewWorkbenchHost(composition Composition) *WorkbenchHost {
	host := &WorkbenchHost{composition: composition}
	host.composer = NewComposer(ComposerPorts{
		Frame: composition.Frame,
		RenderPanel: func(surface Surface) {
			if render := composition.Surfaces[surface]; render != nil {
				render()
			}
		},
		RenderTabs:         composition.RenderTabs,
		DrawEditorJoin:     composition.DrawEditorJoin,
		RenderCanvas:       composition.RenderCanvas,
		ContentBounds:      composition.ContentBounds,
		RenderInspector:    composition.RenderInspector,
		InspectorOpen:      composition.InspectorOpen,
		InspectorPlacement: composition.InspectorPlacement,
		ToggleInspector:    composition.Actions.ToggleInspector,
		RenderOverlays:     composition.RenderOverlays,
		Sidebar:            composition.Sidebar,
		ObserveInput:       composition.ObserveInput,
		Dispatch:           host.dispatch,
	})
	return host
}

// SetChrome attaches the window's retained title-band host after the
// composition was built. The app makes the host over its own readers (they
// belong to its window), then hands it here: the composer registers the toggles
// and the tab-strip renderer on it and draws it in place of the old
// hand-computed band.
func (h *WorkbenchHost) SetChrome(c *chromehost.Host) {
	if h == nil || h.composer == nil {
		return
	}
	h.composer.SetChrome(c)
}

// Chrome is the window's title-band host: its Geometry is the one the band,
// the toggles and the strip are placed by.
func (h *WorkbenchHost) Chrome() *chromehost.Host {
	if h == nil || h.composer == nil {
		return nil
	}
	return h.composer.Chrome()
}

// TogglePanel flips the leading sidebar. The host owns the state and starts
// the reveal in the handler; the application only hears the completed change.
func (h *WorkbenchHost) TogglePanel() {
	if h == nil || h.composer == nil {
		return
	}
	h.composer.TogglePanel()
}

// PanelOpen reports the leading sidebar's state for the chrome slots.
func (h *WorkbenchHost) PanelOpen() bool {
	return h != nil && h.composer != nil && h.composer.sidebar.State(sidebarhost.Leading).Open
}

// PanelState reports the leading sidebar's state for the application and for
// tests: open, target width and the animated reveal.
func (h *WorkbenchHost) PanelState() sidebarhost.State {
	if h == nil || h.composer == nil {
		return sidebarhost.State{}
	}
	return h.composer.sidebar.State(sidebarhost.Leading)
}

// SidebarHost is this window's sidebar host.
func (h *WorkbenchHost) SidebarHost() *sidebarhost.Host {
	if h == nil || h.composer == nil {
		return nil
	}
	return h.composer.SidebarHost()
}

// SetPanelOpen opens or folds this window's leading sidebar without touching
// the surface; the app's select/toggle paths use TogglePanel or SelectPanel.
func (h *WorkbenchHost) SetPanelOpen(open bool) {
	if h != nil && h.composer != nil && h.composer.sidebar != nil {
		h.composer.sidebar.SetOpen(sidebarhost.Leading, open)
	}
}

// SelectPanel brings a surface forward and opens the sidebar.
func (h *WorkbenchHost) SelectPanel(surface Surface) {
	if h == nil || h.composer == nil || h.composer.sidebar == nil {
		return
	}
	host := h.composer.sidebar
	host.SetSurface(sidebarhost.Leading, surface)
	if host.State(sidebarhost.Leading).Open {
		return
	}
	host.SetOpen(sidebarhost.Leading, true)
}

func (h *WorkbenchHost) Render() {
	if h != nil && h.composer != nil {
		h.composer.Render()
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
