package workbench

import (
	"testing"
)

func TestDispatchRoutesShellActionsToFeatureComposition(t *testing.T) {
	var selected Surface
	var geometryOpen bool
	var geometryWidth float32
	host := NewWorkbenchHost(Composition{Actions: ActionPorts{
		SelectSurface: func(surface Surface) { selected = surface },
		Geometry:      func(open bool, width float32, _ Surface) { geometryOpen, geometryWidth = open, width },
	}})
	host.dispatch(Action{Kind: SelectSurface, Surface: SurfaceOutline})
	host.dispatch(Action{Kind: PanelGeometryChanged, PanelOpen: true, PanelWidth: 312})
	if selected != SurfaceOutline || !geometryOpen || geometryWidth != 312 {
		t.Fatalf("routed actions = surface %v, open %v, width %v", selected, geometryOpen, geometryWidth)
	}
}
