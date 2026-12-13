package chrome

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/contract"
)

// panelState is one sidebar state of the band: folded at rest, open at rest,
// and the two ends of the reveal motion. The animated width is passed as both
// PanelReveal and LeadingSidebarWidth, as a window's frame does.
type panelState struct {
	name          string
	open          bool
	reveal, width float32
}

var panelStates = []panelState{
	{name: "open", open: true, reveal: 268, width: 268},
	{name: "folded", open: false, reveal: 0, width: 0},
	{name: "opening", open: true, reveal: 120, width: 120},
	{name: "folding", open: false, reveal: 120, width: 120},
}

var (
	hostMacBar = ui.TitleBar{
		Height: 44, Left: 78, Bottom: 44, ControlsLeft: 78,
	}
	hostWindowsBar = ui.TitleBar{
		Height: 44, Right: 138, Bottom: 44, ControlsRight: 138,
	}
	// Both zones at once: no shipping platform reports this, but the band
	// must clear whatever the platform does report.
	hostBothBar = ui.TitleBar{
		Height: 44, Left: 78, Right: 138, Bottom: 44,
		ControlsLeft: 78, ControlsRight: 138,
	}
	hostFullscreenBar = ui.TitleBar{}
)

var hostBars = []struct {
	name string
	bar  ui.TitleBar
}{
	{"macOS", hostMacBar},
	{"Windows", hostWindowsBar},
	{"both", hostBothBar},
	{"fullscreen", hostFullscreenBar},
}

// fakeInputs owns a window's readers, so a test can move one input after the
// band was retained and see the band follow it.
type fakeInputs struct {
	in         Inputs
	window     *ui.Signal[ui.Size]
	bar        *ui.Signal[ui.TitleBar]
	open       *ui.Signal[bool]
	reveal     *ui.Signal[float32]
	leading    *ui.Signal[float32]
	trailing   *ui.Signal[float32]
	tabsInside *ui.Signal[bool]
	inspector  *ui.Signal[bool]
}

func newFakeInputs(width, height float32, bar ui.TitleBar, state panelState) *fakeInputs {
	f := &fakeInputs{
		window:     ui.NewSignal(ui.Size{Width: width, Height: height}),
		bar:        ui.NewSignal(bar),
		open:       ui.NewSignal(state.open),
		reveal:     ui.NewSignal(state.reveal),
		leading:    ui.NewSignal(state.width),
		trailing:   ui.NewSignal(float32(0)),
		tabsInside: ui.NewSignal(false),
		inspector:  ui.NewSignal(false),
	}
	f.in = Inputs{
		Window: f.window, Bar: f.bar,
		PanelOpen: f.open, PanelReveal: f.reveal,
		LeadingSidebarWidth: f.leading, TrailingSidebarWidth: f.trailing,
		TabsInside: f.tabsInside, InspectorOpen: f.inspector,
		BandMin: 44, TabHeight: 32, TabGap: 8, CanvasInset: 4,
		LeadingAppWidth: 120, TrailingAppWidth: 32,
		InspectorToggleWidth: 36, ToggleInset: 8,
		Background: style.RGBA(240, 240, 240, 255),
	}
	return f
}

// recordingSlots makes the slots the tests use: a fixed toggle and a flexible
// brand in the leading zone, one fixed control in the trailing zone. Every
// View records the rect the host allocated instead of painting feature
// content, so the tests import no feature and no app.
func recordingSlots(rects map[contract.SlotID]ui.Rect) (leading, trailing []contract.Slot) {
	record := func(id contract.SlotID) func(ui.Rect) {
		return func(r ui.Rect) { rects[id] = r }
	}
	leading = []contract.Slot{
		{ID: "toggle", Size: contract.SlotSize{Fixed: 36}, View: record("toggle")},
		{ID: "brand", Size: contract.SlotSize{Flex: true, Min: 40, Max: 300}, View: record("brand")},
	}
	trailing = []contract.Slot{
		{ID: "inspector", Size: contract.SlotSize{Fixed: 32}, View: record("inspector")},
	}
	return leading, trailing
}

func overlaps(a, b ui.Rect) bool {
	return !a.Intersect(b).Empty()
}

// coveredBy reports whether target lies wholly inside one of rects.
func coveredBy(rects []ui.Rect, target ui.Rect) bool {
	const eps = 0.001
	for _, r := range rects {
		if target.X >= r.X-eps && target.Y >= r.Y-eps &&
			target.X+target.W <= r.X+r.W+eps && target.Y+target.H <= r.Y+r.H+eps {
			return true
		}
	}
	return false
}

// TestHostSlotsStayClearOfSystemZones is the band's contract: no app slot may
// be placed in a native control's clear zone, at any window width, with the
// sidebar open, folded, or anywhere along its reveal. The slot rects come from
// the host, not from layout directly, so this also pins that the host uses the
// layout output rather than inventing a zone of its own.
func TestHostSlotsStayClearOfSystemZones(t *testing.T) {
	for _, bar := range hostBars {
		for _, width := range []float32{600, 900, 1200} {
			for _, state := range panelStates {
				t.Run(fmt.Sprintf("%s/%v/%s", bar.name, width, state.name), func(t *testing.T) {
					f := newFakeInputs(width, 800, bar.bar, state)
					host := New(f.in)
					rects := make(map[contract.SlotID]ui.Rect)
					leading, trailing := recordingSlots(rects)
					host.SetSlots(leading, trailing)

					tt := ui.NewTester(host.Render, width, 800)
					tt.Frame()

					g := host.Geometry()
					if len(rects) != 3 {
						t.Fatalf("slots placed = %d, want 3: %v", len(rects), rects)
					}
					for id, rect := range rects {
						if rect.W <= 0 || rect.H <= 0 {
							t.Fatalf("slot %q has an empty rect: %+v", id, rect)
						}
						for _, zone := range []ui.Rect{g.LeadingSystem, g.TrailingSystem} {
							if overlaps(rect, zone) {
								t.Errorf("slot %q %+v overlaps system zone %+v", id, rect, zone)
							}
						}
					}
				})
			}
		}
	}
}

// TestHostTabsRectMatchesDockAndDragIsDisjoint pins the tab strip's box to the
// layout's Tabs, in both docks, and proves the drag regions share no pixel
// with a slot or with the strip. The tab renderer is called only while the
// strip is in the band.
func TestHostTabsRectMatchesDockAndDragIsDisjoint(t *testing.T) {
	f := newFakeInputs(1200, 800, hostMacBar, panelStates[0])
	host := New(f.in)

	rects := make(map[contract.SlotID]ui.Rect)
	leading, trailing := recordingSlots(rects)
	host.SetSlots(leading, trailing)

	var tabRects []ui.Rect
	host.SetTabs(func(r ui.Rect) { tabRects = append(tabRects, r) })

	tt := ui.NewTester(host.Render, 1200, 800)
	tt.Frame()

	g := host.Geometry()
	if host.TabsRect() != g.Tabs {
		t.Fatalf("TabsRect = %+v, layout Tabs = %+v", host.TabsRect(), g.Tabs)
	}
	if !g.TabsVisible {
		t.Fatal("tabs are docked in the band but TabsVisible is false")
	}
	if len(tabRects) != 1 || tabRects[0] != g.Tabs {
		t.Fatalf("tab renderer rects = %+v, want the layout's %+v", tabRects, g.Tabs)
	}
	if len(g.Drag) == 0 {
		t.Fatal("no drag region left beside the strip and slots")
	}
	for _, d := range g.Drag {
		for id, rect := range rects {
			if overlaps(d, rect) {
				t.Errorf("drag %+v overlaps slot %q %+v", d, id, rect)
			}
		}
		if overlaps(d, g.Tabs) {
			t.Errorf("drag %+v overlaps the tab strip %+v", d, g.Tabs)
		}
	}

	// Docked in the page header the band keeps no tab strip at all.
	f.tabsInside.Set(true)
	tt.Frame()
	g = host.Geometry()
	if host.TabsRect() != (ui.Rect{}) || g.Tabs != (ui.Rect{}) || g.TabsVisible {
		t.Fatalf("page-header dock still reports a band strip: %+v visible=%v", g.Tabs, g.TabsVisible)
	}
	if len(tabRects) != 1 {
		t.Fatalf("tab renderer ran while the tabs were docked in the page header: %+v", tabRects)
	}

	// Back in the band, the box returns and the renderer receives it again.
	f.tabsInside.Set(false)
	tt.Frame()
	g = host.Geometry()
	if host.TabsRect() != g.Tabs || !g.TabsVisible {
		t.Fatalf("TabsRect = %+v, layout Tabs = %+v visible=%v", host.TabsRect(), g.Tabs, g.TabsVisible)
	}
	if len(tabRects) != 2 || tabRects[1] != g.Tabs {
		t.Fatalf("tab renderer rects = %+v, want a second call with %+v", tabRects, g.Tabs)
	}
}

// TestHostAvoidCoversSystemZonesAndBand is what an overlay host relies on:
// every zone the window's chrome owns is in the avoid list, and none of the
// avoid rects reaches into the content below the band.
func TestHostAvoidCoversSystemZonesAndBand(t *testing.T) {
	for _, bar := range hostBars {
		t.Run(bar.name, func(t *testing.T) {
			f := newFakeInputs(900, 800, bar.bar, panelStates[0])
			host := New(f.in)
			g := host.Geometry()
			avoid := host.Avoid()

			band := ui.Rect{X: 0, Y: 0, W: g.WindowW, H: g.BandHeight}
			if !coveredBy(avoid, band) {
				t.Fatalf("Avoid %+v does not cover the band %+v", avoid, band)
			}
			for _, zone := range []ui.Rect{g.LeadingSystem, g.TrailingSystem} {
				if zone.Empty() {
					continue
				}
				if !coveredBy(avoid, zone) {
					t.Errorf("Avoid %+v does not cover system zone %+v", avoid, zone)
				}
			}
			for _, r := range avoid {
				if r.Y+r.H > g.BandHeight+0.001 {
					t.Errorf("avoid rect %+v reaches below the band %v", r, g.BandHeight)
				}
			}
		})
	}
}

// TestHostRendersInBothThemesAtRetinaScale runs the retained band through the
// two materials and a 2x device scale. It is a smoke test for panics; the
// geometry assertions make sure the scale did not silently drop the band.
func TestHostRendersInBothThemesAtRetinaScale(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%v", dark), func(t *testing.T) {
			f := newFakeInputs(900, 800, hostMacBar, panelStates[0])
			if dark {
				f.in.Background = style.RGBA(24, 24, 24, 255)
			} else {
				f.in.Background = style.RGBA(245, 245, 245, 255)
			}
			host := New(f.in)
			slotCalls, tabCalls := 0, 0
			host.SetSlots([]contract.Slot{{
				ID: "brand", Size: contract.SlotSize{Flex: true, Min: 40, Max: 300},
				View: func(ui.Rect) { slotCalls++ },
			}}, nil)
			host.SetTabs(func(ui.Rect) { tabCalls++ })

			tt := ui.NewTesterWith(host.Render, 900, 800, ui.TesterOptions{Dark: dark})
			tt.SetScale(2)
			tt.SetDark(dark)
			tt.Frame()

			if slotCalls == 0 || tabCalls == 0 {
				t.Fatalf("band content painted %d slots and %d tabs, want both", slotCalls, tabCalls)
			}
			if g := host.Geometry(); g.WindowW != 900 || g.BandHeight <= 0 {
				t.Fatalf("geometry after a 2x render = %+v", g)
			}
		})
	}
}

// TestHostRenderStaysRetained proves the point of the host: the band is made
// once, and a frame that changes none of its readers calls no slot and no tab
// renderer. Changing a reader re-runs the band in place; replacing the slot
// or tab registration wakes the same retained band instead of remaking it.
func TestHostRenderStaysRetained(t *testing.T) {
	f := newFakeInputs(900, 800, hostMacBar, panelStates[0])
	host := New(f.in)

	slotCalls, tabCalls := 0, 0
	host.SetSlots([]contract.Slot{{
		ID: "brand", Size: contract.SlotSize{Flex: true, Min: 40, Max: 300},
		View: func(ui.Rect) { slotCalls++ },
	}}, nil)
	host.SetTabs(func(ui.Rect) { tabCalls++ })

	tt := ui.NewTester(host.Render, 900, 800)
	tt.Frame()
	if slotCalls != 1 || tabCalls != 1 {
		t.Fatalf("first frame painted %d slots and %d tabs, want 1 each", slotCalls, tabCalls)
	}

	// No reader changed: nothing inside the band may be rebuilt.
	tt.Frame()
	tt.Frame()
	if slotCalls != 1 || tabCalls != 1 {
		t.Fatalf("idle frames rebuilt content: %d slots, %d tabs", slotCalls, tabCalls)
	}

	// A band reader changed: the retained band re-runs with the new width.
	// One write, one run: each reader a window sets wakes the band once.
	f.leading.Set(400)
	tt.Frame()
	if slotCalls != 2 || tabCalls != 2 {
		t.Fatalf("a reader change painted %d slots and %d tabs, want 2 each", slotCalls, tabCalls)
	}
	if got := host.Geometry().MainArea.X; got < 400 {
		t.Fatalf("band did not follow the reveal: main area x = %v", got)
	}

	// Replacing the tab registration wakes the same band.
	host.SetTabs(func(ui.Rect) { tabCalls++ })
	tt.Frame()
	if tabCalls != 3 {
		t.Fatalf("SetTabs did not wake the retained band: %d tab calls", tabCalls)
	}
}

// TestHostRenderSlotsDrawsTheSameBand is the slots-only variant: it receives
// the host's geometry, not a band of its own, so a workbench that paints its
// own surface still cannot drift from the host's placement.
func TestHostRenderSlotsDrawsTheSameBand(t *testing.T) {
	f := newFakeInputs(900, 800, hostMacBar, panelStates[0])
	host := New(f.in)

	var slot ui.Rect
	host.SetSlots([]contract.Slot{{
		ID: "brand", Size: contract.SlotSize{Fixed: 80},
		View: func(r ui.Rect) { slot = r },
	}}, nil)
	var tabs ui.Rect
	host.SetTabs(func(r ui.Rect) { tabs = r })

	tt := ui.NewTester(host.RenderSlots, 900, 800)
	tt.Frame()

	g := host.Geometry()
	if slot.W != 80 {
		t.Fatalf("slot rect = %+v, want the fixed 80 wide slot", slot)
	}
	if !coveredBy([]ui.Rect{g.LeadingApp}, slot) {
		t.Fatalf("slot %+v is outside the leading app zone %+v", slot, g.LeadingApp)
	}
	if tabs != g.Tabs {
		t.Fatalf("tab renderer rect = %+v, layout Tabs = %+v", tabs, g.Tabs)
	}
}
