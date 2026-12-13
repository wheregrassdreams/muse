// Package chrome adapts the app's signals to the shell framework's title
// band. It owns no feature content: callers pass slots and a tab renderer,
// and the controller only reads layout inputs, computes geometry and hands
// the result to titlebar.
package chrome

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/contract"
	"github.com/wheregrassdreams/tarn/internal/shell/layout"
	"github.com/wheregrassdreams/tarn/internal/shell/titlebar"
)

// Inputs are the readers the title band follows. The controller reads them
// inside a Dynamic, so a panel reveal, window resize or title-bar change
// re-renders only the band.
type Inputs struct {
	Window ui.Reader[ui.Size]
	Bar    ui.Reader[ui.TitleBar]

	PanelOpen            ui.Reader[bool]
	PanelReveal          ui.Reader[float32]
	LeadingSidebarWidth  ui.Reader[float32]
	TrailingSidebarWidth ui.Reader[float32]

	TabsInside    ui.Reader[bool]
	InspectorOpen ui.Reader[bool]

	BandMin, TabHeight, TabGap, CanvasInset float32
	LeadingAppWidth, TrailingAppWidth       float32
	InspectorToggleWidth, ToggleInset       float32
	Background                              style.Color
}

// Compute returns the band geometry for the inputs' current values. It is
// exposed for tests and for callers that need the rects outside Render.
func (in Inputs) Compute() layout.Output {
	size := in.Window.Get()
	bar := in.Bar.Get()
	return layout.Compute(layout.Input{
		WindowW: size.Width, WindowH: size.Height,
		Bar: bar, BandMin: in.BandMin,
		PanelOpen: in.PanelOpen.Get(), PanelReveal: in.PanelReveal.Get(),
		LeadingSidebarWidth:  in.LeadingSidebarWidth.Get(),
		TrailingSidebarWidth: in.TrailingSidebarWidth.Get(),
		TabsInside:           in.TabsInside.Get(),
		TabHeight:            in.TabHeight, TabGap: in.TabGap, CanvasInset: in.CanvasInset,
		LeadingAppWidth: in.LeadingAppWidth, TrailingAppWidth: in.TrailingAppWidth,
		InspectorOpen: in.InspectorOpen.Get(), InspectorToggleWidth: in.InspectorToggleWidth,
		ToggleInset: in.ToggleInset,
	})
}

// Render draws the band. It follows the inputs' signals, so changing the
// panel reveal or the title bar updates the band without rebuilding the
// sidebar or the panes.
func Render(in Inputs, leading, trailing []contract.Slot, tabs func(ui.Rect)) {
	ui.Dynamic(func() {
		titlebar.Render(titlebar.Model{
			Geometry:   in.Compute(),
			Leading:    leading,
			Trailing:   trailing,
			Tabs:       tabs,
			Background: in.Background,
		})
	})
}

// RenderSlots is Render without the band: it follows the same inputs and
// allocates the same slots, for a workbench that still paints its own band.
func RenderSlots(in Inputs, leading, trailing []contract.Slot, tabs func(ui.Rect)) {
	ui.Dynamic(func() {
		titlebar.RenderSlots(in.Compute(), leading, trailing, tabs)
	})
}
