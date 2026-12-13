package chrome

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/contract"
)

func TestRenderFollowsPanelRevealAndTabsDock(t *testing.T) {
	window := ui.NewSignal(ui.Size{Width: 1000, Height: 700})
	bar := ui.NewSignal(ui.TitleBar{Height: 44, Left: 80, ControlsLeft: 70})
	open := ui.NewSignal(true)
	reveal := ui.NewSignal(float32(268))
	leadingSidebar := ui.NewSignal(float32(268))
	trailingSidebar := ui.NewSignal(float32(0))
	tabsInside := ui.NewSignal(false)
	inspector := ui.NewSignal(false)

	in := Inputs{
		Window: window, Bar: bar,
		PanelOpen: open, PanelReveal: reveal,
		LeadingSidebarWidth: leadingSidebar, TrailingSidebarWidth: trailingSidebar,
		TabsInside: tabsInside, InspectorOpen: inspector,
		BandMin: 48, TabHeight: 36, TabGap: 8, CanvasInset: 8,
		LeadingAppWidth: 120, TrailingAppWidth: 32,
		InspectorToggleWidth: 36, ToggleInset: 8,
		Background: style.RGBA(1, 2, 3, 255),
	}

	var slotRect ui.Rect
	slots := []contract.Slot{{
		ID: "brand", Size: contract.SlotSize{Flex: true, Min: 40, Max: 300},
		View: func(r ui.Rect) { slotRect = r },
	}}
	var tabsRect ui.Rect
	tabsCalls := 0

	tt := ui.NewTester(func() {
		Render(in, slots, nil, func(r ui.Rect) {
			tabsCalls++
			tabsRect = r
		})
	}, 1000, 700)
	tt.Frame()

	if slotRect.X < 70 || slotRect.X+slotRect.W > 268 {
		t.Fatalf("leading slot %+v is not inside the app slot", slotRect)
	}
	if tabsCalls != 1 {
		t.Fatalf("tabs calls = %d, want 1", tabsCalls)
	}
	firstTabsX := tabsRect.X

	reveal.Set(400)
	leadingSidebar.Set(400)
	tt.Frame()
	if tabsRect.X <= firstTabsX {
		t.Fatalf("tabs did not follow reveal: %v -> %v", firstTabsX, tabsRect.X)
	}
	if tabsRect.X < 400 {
		t.Fatalf("tabs %+v overlap the open panel", tabsRect)
	}

	tabsInside.Set(true)
	tabsCalls = 0
	tt.Frame()
	if tabsCalls != 0 {
		t.Fatalf("tabs called while TabsInside: %d", tabsCalls)
	}
}
