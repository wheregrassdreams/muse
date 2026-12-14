package workbench

import (
	"reflect"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/layout"
	"github.com/wheregrassdreams/tarn/internal/shell/sidebarhost"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// testSidebar is one window's sidebar configuration for these tests: open at
// width with the shipped limits. The host owns the state after this; a test
// reads it through layout.SidebarHost() instead of a frame field.
func testSidebar(open bool, width float32) sidebarhost.Config {
	return sidebarhost.Config{
		Leading: sidebarhost.Limits{Min: 216, Max: 440, FoldAt: 120, OpenAt: 36, Default: 268},
		Default: sidebarhost.Persisted{Open: open, Width: width},
	}
}

func testSidebarLimits(open bool, width float32, lim sidebarhost.Limits) sidebarhost.Config {
	return sidebarhost.Config{Leading: lim, Default: sidebarhost.Persisted{Open: open, Width: width}}
}

// sidebarState is the leading sidebar's state in a test layout.
func sidebarState(l *Composer) sidebarhost.State {
	return l.SidebarHost().State(sidebarhost.Leading)
}

func TestComposerComposesSurfacesThroughPorts(t *testing.T) {
	var order []string
	open := ui.NewSignal(true)
	layout := NewComposer(ComposerPorts{
		Sidebar: testSidebar(true, 248),
		Frame: func() Frame {
			order = nil
			return Frame{Background: s.Hex("#fff"), InspectorWidth: 340}
		},
		InspectorOpen: open.Get,
		RenderPanel: func(surface Surface) {
			if surface != SurfaceAgent {
				t.Errorf("panel surface = %v, want agent", surface)
			}
			order = append(order, "panel")
		},
		RenderCanvas: func(ui.Rect, MainSurface) { order = append(order, "canvas") },
		RenderInspector: func() {
			order = append(order, "inspector")
			ui.Box().Label("surface-inspector").Style(s.Width(1), s.Height(1))
		},
		RenderOverlays: func(ui.Rect) { order = append(order, "overlays") },
	})
	layout.SidebarHost().SetSurface(sidebarhost.Leading, SurfaceAgent)
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	if !reflect.DeepEqual(order, []string{"panel", "canvas", "inspector", "overlays"}) {
		t.Fatalf("surface order = %v", order)
	}
	if _, ok := tester.Find("surface-inspector"); !ok {
		t.Fatal("the open sheet drew no card")
	}

	// A shut sheet composes nothing: the feature's card would otherwise be
	// drawn bare beside the canvas on the frame before the slide starts. The
	// shell is retained, so the body that listed the four ports is not run
	// again for this close; the shut state is what its own scope no longer
	// composes, not a callback list a per-frame rebuild would rewrite.
	open.Set(false)
	tester.Advance(250 * time.Millisecond)
	tester.Frame()
	if _, ok := tester.Find("surface-inspector"); ok {
		t.Fatal("a shut sheet left its card in the composition")
	}

	// Reopening builds the sheet's scope again, so the card returns: the
	// close removed the content, not the host's ability to show it.
	open.Set(true)
	tester.Advance(250 * time.Millisecond)
	tester.Frame()
	if _, ok := tester.Find("surface-inspector"); !ok {
		t.Fatal("the reopened sheet did not compose its card again")
	}
}

func TestPanelResizeHandleDoesNotAddCanvasGap(t *testing.T) {
	c := NewComposer(ComposerPorts{
		Sidebar: testSidebar(true, 248),
		Frame:   func() Frame { return Frame{} },
		RenderCanvas: func(_ ui.Rect, _ MainSurface) {
			ui.Box().Key("canvas-marker").Label("canvas-marker").Style(s.Width(1), s.Height(1))
		},
	})
	tester := ui.NewTester(c.Render, 1000, 700)
	tester.Frame()
	canvas, ok := tester.Find("canvas-marker")
	// 248 is the open panel's width, then the card's half of the one seam and
	// its hairline: the panel gives the seam's other 4 DIP, so the resize
	// handle adds no gap of its own (TestTheWindowFrameIsEqualOnEverySide
	// pins the same seat).
	want := float32(248) + layout.DefaultSeam/2 + appearance.CardBorderWidth
	if !ok || canvas.X != want {
		t.Fatalf("canvas x = %+v, want %.0fpx (panel width plus the seam's half and the card's border)", canvas, want)
	}
}

func TestCollapsedHeaderInsetsTabsNotTheCard(t *testing.T) {
	c := NewComposer(ComposerPorts{
		Sidebar: testSidebar(true, 248),
		Frame:   func() Frame { return Frame{TabsOutside: true} },
		RenderTabs: func() {
			ui.Box().Key("tabs-marker").Label("tabs-marker").Style(s.Width(1), s.Height(1))
		},
		RenderCanvas: func(_ ui.Rect, _ MainSurface) {
			ui.Box().Key("canvas-marker").Label("canvas-marker").Style(s.Width(1), s.Height(1))
		},
	})
	tester := ui.NewTester(c.Render, 1000, 700)
	tester.SetTitleBar(ui.TitleBar{Left: 100})
	tester.Frame()
	openedCard, ok := tester.Find("canvas-marker")
	if !ok {
		t.Fatal("the open card did not draw")
	}
	openedTabs, ok := tester.Find("tabs-marker")
	if !ok {
		t.Fatal("the open strip did not draw")
	}
	openedGeom := c.Chrome().Geometry()
	if got := openedTabs.X; got != openedGeom.Tabs.X {
		t.Fatalf("open strip x = %v, want layout's %v", got, openedGeom.Tabs.X)
	}
	if want := openedGeom.MainArea.X + layout.DefaultSeam/2 + appearance.CardBorderWidth; openedCard.X != want {
		t.Fatalf("open card x = %v, want its pane column %v", openedCard.X, want)
	}

	c.SidebarHost().SetOpen(sidebarhost.Leading, false)
	tester.Advance(250 * time.Millisecond)
	tester.Frame()
	closedCard, cardOK := tester.Find("canvas-marker")
	closedTabs, tabsOK := tester.Find("tabs-marker")
	if !cardOK || !tabsOK {
		t.Fatalf("the closed frame lost a surface: card=%v tabs=%v", cardOK, tabsOK)
	}
	closedGeom := c.Chrome().Geometry()
	// The strip follows the band, and only the band: its x is layout's Tabs.
	if got := closedTabs.X; got != closedGeom.Tabs.X {
		t.Fatalf("closed strip x = %v, want layout's %v", got, closedGeom.Tabs.X)
	}
	if closedTabs.X >= openedTabs.X {
		t.Fatalf("the folded strip did not move left with the band: open %v, closed %v", openedTabs.X, closedTabs.X)
	}
	// The card follows its pane column, never the header's inset: the fold
	// widens the pane, and the card sits on the pane's own seat.
	if want := closedGeom.MainArea.X + layout.DefaultSeam/2 + appearance.CardBorderWidth; closedCard.X != want {
		t.Fatalf("closed card x = %v, want its pane column %v (the fold moved the card with the header)", closedCard.X, want)
	}
}

// TestClosedCardPanelKeepsOnePullTarget: a folded panel still has exactly one
// divider, at the window's leading edge, so it can be pulled open again. It
// is a hit target only until a hover or a hold shows its capsule; a second
// handle on the canvas is what let the two disagree.
func TestClosedCardPanelKeepsOnePullTarget(t *testing.T) {
	layout := NewComposer(ComposerPorts{
		Sidebar:      testSidebar(false, 248),
		Frame:        func() Frame { return Frame{} },
		RenderCanvas: func(ui.Rect, MainSurface) {},
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	edge, ok := tester.Find("调整面板宽度")
	if !ok {
		t.Fatal("a closed card panel left no divider to pull open")
	}
	if edge.W < 12 || edge.X != 0 {
		t.Fatalf("closed divider = %+v, want the leading edge with a 12 DIP hit target", edge)
	}
	if edge.Y < 44 {
		t.Fatalf("closed divider top %v is inside the title band", edge.Y)
	}
}

func TestComposerOmitsVerticalSurfaceRail(t *testing.T) {
	layout := NewComposer(ComposerPorts{
		Sidebar:      testSidebar(true, 248),
		Frame:        func() Frame { return Frame{} },
		RenderPanel:  func(Surface) {},
		RenderCanvas: func(ui.Rect, MainSurface) {},
	})
	tester := ui.NewTester(layout.Render, 800, 600)
	tester.Frame()
	if _, ok := tester.Find("shell-rail-files"); ok {
		t.Fatal("vertical surface rail is still rendered")
	}
}

func TestPanelResizeDispatchesGeometryChanges(t *testing.T) {
	layout := NewComposer(ComposerPorts{
		Sidebar: testSidebarLimits(true, 248, sidebarhost.Limits{
			Min: 220, Max: 560, FoldAt: 120, OpenAt: 36, Default: 268,
		}),
		Frame: func() Frame { return Frame{} },
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	edge, ok := tester.Find("调整面板宽度")
	if !ok {
		t.Fatal("panel resize target is missing")
	}
	x, y := edge.X+edge.W/2, edge.Y+edge.H/2
	tester.Press(ui.Point{X: x, Y: y}, 0)
	tester.Frame()
	tester.MoveTo(ui.Point{X: x + 24, Y: y})
	tester.Frame()
	tester.Release(ui.Point{X: x + 24, Y: y})
	tester.Frame()
	st := sidebarState(layout)
	if !st.Open || st.Width < 260 || st.Width > 280 {
		t.Fatalf("resize result open=%v width=%.1f, want open and about 272px", st.Open, st.Width)
	}
}

func TestDraggingPastFoldThresholdCollapsesPanel(t *testing.T) {
	layout := NewComposer(ComposerPorts{
		Sidebar: testSidebar(true, 248),
		Frame:   func() Frame { return Frame{} },
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	edge, _ := tester.Find("调整面板宽度")
	x, y := edge.X+edge.W/2, edge.Y+edge.H/2
	tester.Press(ui.Point{X: x, Y: y}, 0)
	tester.Frame()
	tester.MoveTo(ui.Point{X: x - 220, Y: y})
	tester.Frame()
	tester.Release(ui.Point{X: x - 220, Y: y})
	tester.Frame()
	if st := sidebarState(layout); st.Open {
		t.Fatalf("panel stayed open after crossing fold threshold; width=%.1f", st.Width)
	}
}

func TestVisibleResizeGripCanDragPanelClosed(t *testing.T) {
	layout := NewComposer(ComposerPorts{
		Sidebar: testSidebar(true, 248),
		Frame:   func() Frame { return Frame{} },
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	edge, ok := tester.Find("调整面板宽度")
	if !ok || edge.Y != 88 {
		t.Fatalf("resize edge = %+v, want top inset 88px (below the identity row)", edge)
	}
	tester.MoveTo(ui.Point{X: edge.X + edge.W/2, Y: edge.Y + edge.H/2})
	tester.Frame()
	grip, ok := tester.Find("侧栏把手")
	if !ok || grip.W == 0 || grip.H == 0 {
		t.Fatalf("visible resize grip = %+v, want a hit target", grip)
	}
	x, y := grip.X+grip.W/2, grip.Y+grip.H/2
	tester.Press(ui.Point{X: x, Y: y}, 0)
	tester.Frame()
	tester.MoveTo(ui.Point{X: x - 220, Y: y})
	tester.Frame()
	tester.Release(ui.Point{X: x - 220, Y: y})
	tester.Frame()
	st := sidebarState(layout)
	if st.Open || st.Width != 248 {
		t.Fatalf("dragging visible grip left kept panel open=%v width=%.1f, want folded while retaining width", st.Open, st.Width)
	}
}

func TestPanelResizeCanStartBesideVisibleGrip(t *testing.T) {
	layout := NewComposer(ComposerPorts{
		Sidebar: testSidebar(true, 248),
		Frame:   func() Frame { return Frame{} },
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	edge, ok := tester.Find("调整面板宽度")
	if !ok || edge.W != 12 {
		t.Fatalf("resize hit target = %+v, want main's 12px panel edge", edge)
	}
	// Start near the editor side of the edge, outside the visible 2px grip.
	x, y := edge.X+edge.W-2, edge.Y+edge.H/2
	tester.Press(ui.Point{X: x, Y: y}, 0)
	tester.Frame()
	tester.MoveTo(ui.Point{X: x - 140, Y: y})
	tester.Frame()
	tester.Release(ui.Point{X: x - 140, Y: y})
	tester.Frame()
	if sidebarState(layout).Open {
		t.Fatalf("drag beside the visible grip did not collapse panel")
	}
}

func TestFlatResizeHandleAnchorsToEditorEdge(t *testing.T) {
	layout := NewComposer(ComposerPorts{
		Sidebar:      testSidebar(true, 248),
		Frame:        func() Frame { return Frame{Main: MainSurface{Flat: true}} },
		RenderCanvas: func(ui.Rect, MainSurface) {},
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	edge, ok := tester.Find("调整面板宽度")
	// The strip stays inside the sidebar's edge, where the shipped grip's
	// centre is; the flat canvas no longer carries a second one.
	if !ok || edge.X != 236 {
		t.Fatalf("flat resize hit target = %+v, want the sidebar's inner edge at x=236", edge)
	}
	x, y := edge.X+edge.W/2, edge.Y+edge.H/2
	tester.Press(ui.Point{X: x, Y: y}, 0)
	tester.Frame()
	tester.MoveTo(ui.Point{X: x - 140, Y: y})
	tester.Frame()
	tester.Release(ui.Point{X: x - 140, Y: y})
	tester.Frame()
	if sidebarState(layout).Open {
		t.Fatalf("drag from the sidebar edge did not collapse panel")
	}
}

func TestFlatPanelContinuousDragTracksEachMove(t *testing.T) {
	var changes []Action
	layout := NewComposer(ComposerPorts{
		Sidebar: testSidebarLimits(true, 248, sidebarhost.Limits{
			Min: 220, Max: 560, FoldAt: 120, OpenAt: 36, Default: 268,
		}),
		Frame:        func() Frame { return Frame{Main: MainSurface{Flat: true}} },
		RenderCanvas: func(ui.Rect, MainSurface) {},
		// The layout dispatches one geometry action per completed gesture.
		Dispatch: func(action Action) { changes = append(changes, action) },
	})
	tester := ui.NewTester(layout.Render, 1200, 800)
	tester.Frame()
	edge, _ := tester.Find("调整面板宽度")
	x, y := edge.X+edge.W/2, edge.Y+40
	tester.Press(ui.Point{X: x, Y: y}, 0)
	tester.Frame()
	const start = float32(248)
	for _, delta := range []float32{10, 30, 50, 25} {
		tester.MoveTo(ui.Point{X: x + delta, Y: y})
		tester.Frame()
		tester.Frame()
		if got := sidebarState(layout).Width; got != start+delta {
			t.Fatalf("delta=%v width=%v, want %v", delta, got, start+delta)
		}
		if len(changes) != 0 {
			t.Fatalf("a drag move reported a change before the release: %+v", changes)
		}
	}
	tester.Release(ui.Point{X: x + 25, Y: y})
	tester.Frame()
	if len(changes) != 1 || changes[0].PanelWidth != 273 {
		t.Fatalf("release changes = %+v, want one change at 273", changes)
	}
}

func TestFlatPanelSlowLeftDragTracksBeforeFoldThreshold(t *testing.T) {
	layout := NewComposer(ComposerPorts{
		Sidebar: testSidebarLimits(true, 248, sidebarhost.Limits{
			Min: 224, Max: 440, FoldAt: 200, OpenAt: 36, Default: 268,
		}),
		Frame:        func() Frame { return Frame{Main: MainSurface{Flat: true}} },
		RenderCanvas: func(ui.Rect, MainSurface) {},
	})
	tester := ui.NewTester(layout.Render, 1200, 800)
	tester.Frame()
	edge, ok := tester.Find("调整面板宽度")
	if !ok {
		t.Fatal("panel resize edge is missing")
	}
	x, y, start := edge.X+edge.W/2, edge.Y+40, float32(248)
	tester.Press(ui.Point{X: x, Y: y}, 0)
	tester.Frame()
	for _, delta := range []float32{-8, -16, -24, -32, -40, -48, -56} {
		tester.MoveTo(ui.Point{X: x + delta, Y: y})
		tester.Frame()
		tester.Frame()
		st := sidebarState(layout)
		if delta > -56 {
			if !st.Open || st.Width != max(start+delta, 224) {
				t.Fatalf("slow delta=%v open=%v width=%v, want open width=%v", delta, st.Open, st.Width, max(start+delta, 224))
			}
		}
		if delta == -56 && (st.Open || st.Width != 224) {
			t.Fatalf("slow delta=%v open=%v width=%v, want folded after crossing threshold", delta, st.Open, st.Width)
		}
	}
	tester.Release(ui.Point{X: x - 56, Y: y})
	tester.Frame()
}

func TestFlatPanelSlowDragReopensAtMinAndResumesOneForOne(t *testing.T) {
	layout := NewComposer(ComposerPorts{
		Sidebar: testSidebarLimits(true, 248, sidebarhost.Limits{
			Min: 224, Max: 440, FoldAt: 200, OpenAt: 36, Default: 268,
		}),
		Frame:        func() Frame { return Frame{Main: MainSurface{Flat: true}} },
		RenderCanvas: func(ui.Rect, MainSurface) {},
	})
	tester := ui.NewTester(layout.Render, 1200, 800)
	tester.Frame()
	edge, _ := tester.Find("调整面板宽度")
	x, y := edge.X+edge.W/2, edge.Y+40
	tester.Press(ui.Point{X: x, Y: y}, 0)
	tester.Frame()
	for _, delta := range []float32{-8, -16, -24, -32, -40, -48, -100} {
		tester.MoveTo(ui.Point{X: x + delta, Y: y})
		tester.Frame()
	}
	if st := sidebarState(layout); st.Open {
		t.Fatal("slow left drag did not fold at the configured threshold")
	}
	// Reverse past OpenAt: the panel reopens at Min, not at the pointer's x.
	tester.MoveTo(ui.Point{X: x - 210, Y: y})
	tester.Frame()
	st := sidebarState(layout)
	if !st.Open || st.Width != 224 {
		t.Fatalf("reverse open = %+v, want open at Min 224", st)
	}
	// The reopen reset the drag width to Min; the next DIP moves 1:1.
	tester.MoveTo(ui.Point{X: x - 209, Y: y})
	tester.Frame()
	if got := sidebarState(layout).Width; got != 225 {
		t.Fatalf("after the reopen the edge did not track 1:1: width=%v", got)
	}
	tester.Release(ui.Point{X: x - 209, Y: y})
	tester.Frame()
}

func TestCardPanelSlowDragReopensAtMinAndResumesOneForOne(t *testing.T) {
	layout := NewComposer(ComposerPorts{
		Sidebar: testSidebarLimits(true, 248, sidebarhost.Limits{
			Min: 224, Max: 440, FoldAt: 200, OpenAt: 36, Default: 268,
		}),
		Frame: func() Frame { return Frame{} },
	})
	tester := ui.NewTester(layout.Render, 1200, 800)
	tester.Frame()
	edge, ok := tester.Find("调整面板宽度")
	if !ok {
		t.Fatal("panel resize edge is missing")
	}
	x, y := edge.X+edge.W/2, edge.Y+edge.H/2
	tester.Press(ui.Point{X: x, Y: y}, 0)
	tester.Frame()
	for _, delta := range []float32{-8, -16, -24, -32, -40, -48, -56} {
		tester.MoveTo(ui.Point{X: x + delta, Y: y})
		tester.Frame()
		if delta > -56 && !sidebarState(layout).Open {
			t.Fatalf("slow drag folded before crossing threshold at delta=%v", delta)
		}
	}
	if sidebarState(layout).Open {
		t.Fatal("slow left drag did not fold at the configured threshold")
	}
	tester.MoveTo(ui.Point{X: x - 12, Y: y})
	tester.Frame()
	opened := sidebarState(layout)
	if !opened.Open || opened.Width != 224 {
		t.Fatalf("reverse drag open = %+v, want open at Min 224", opened)
	}
	// The pointer is far to the right of the reopened edge, but the machine is
	// reset to Min: the next DIP widens it by one, not by the pointer's jump.
	tester.MoveTo(ui.Point{X: x - 11, Y: y})
	tester.Frame()
	if got := sidebarState(layout).Width; got != 225 {
		t.Fatalf("after the reopen the edge did not track 1:1: width=%v", got)
	}
	tester.Release(ui.Point{X: x - 11, Y: y})
	tester.Frame()
}

func TestResizeGripExpandsOnHoverAndHold(t *testing.T) {
	layout := NewComposer(ComposerPorts{
		Sidebar: testSidebar(true, 248),
		Frame:   func() Frame { return Frame{} },
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	edge, ok := tester.Find("调整面板宽度")
	if !ok {
		t.Fatal("panel resize edge is missing")
	}
	grip, ok := tester.Find("侧栏把手")
	if !ok || grip.H > 10 {
		t.Fatalf("idle grip = %+v, want collapsed", grip)
	}
	tester.MoveTo(ui.Point{X: edge.X + edge.W/2, Y: edge.Y + edge.H/2})
	tester.Frame()
	grip, _ = tester.Find("侧栏把手")
	if grip.H < 39 || grip.H > 41 {
		t.Fatalf("hovered grip = %+v, want 40px", grip)
	}
	tester.Press(ui.Point{X: edge.X + edge.W/2, Y: edge.Y + edge.H/2}, 0)
	tester.Frame()
	tester.Advance(50 * time.Millisecond)
	grip, _ = tester.Find("侧栏把手")
	if grip.H <= 40 || grip.H >= 56 {
		t.Fatalf("held grip spring = %+v, want an intermediate size", grip)
	}
	tester.Advance(200 * time.Millisecond)
	grip, _ = tester.Find("侧栏把手")
	if grip.H < 55 || grip.H > 57 {
		t.Fatalf("held grip = %+v, want 56px", grip)
	}
}

func TestPanelToggleTravelsBothWays(t *testing.T) {
	open := true
	icon := ui.MustParseSVG([]byte(`<svg width="16" height="16" viewBox="0 0 16 16"><path d="M2 8h12"/></svg>`))
	layout := NewComposer(ComposerPorts{
		Sidebar: testSidebar(true, 248),
		Frame: func() Frame {
			return Frame{PanelToggleLabel: "sidebar", PanelToggleIcon: icon}
		},
		Dispatch: func(action Action) {
			if action.Kind == PanelGeometryChanged {
				open = action.PanelOpen
			}
		},
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.SetTitleBar(ui.TitleBar{Left: 66})
	tester.Frame()
	openGeom := layout.Chrome().Geometry()
	wantOpen := panelToggleSlotX(openGeom)
	openToggle, ok := tester.Find("sidebar")
	if !ok {
		t.Fatal("panel toggle is missing")
	}
	if openToggle.X != wantOpen || openToggle.W != panelToggleSize {
		t.Fatalf("open toggle = %+v, want x=%.0f width=%.0f", openToggle, wantOpen, panelToggleSize)
	}
	wantFolded := openGeom.LeadingSystem.X + chromeToggleInset()
	if wantFolded >= wantOpen {
		t.Fatalf("layout's two toggle homes are not apart: folded %.0f, open %.0f", wantFolded, wantOpen)
	}
	// Fold: the toggle has to be strictly between its two homes while the
	// panel is moving, then settle on the folded dock.
	if err := tester.Click("sidebar"); err != nil {
		t.Fatal(err)
	}
	if mid := foldMidX(t, tester, wantFolded, wantOpen); mid <= wantFolded || mid >= wantOpen {
		t.Fatalf("collapse mid x = %.1f, want strictly between %.0f and %.0f", mid, wantFolded, wantOpen)
	}
	tester.Advance(300 * time.Millisecond)
	tester.Frame()
	closedGeom := layout.Chrome().Geometry()
	closedToggle, ok := tester.Find("sidebar")
	if !ok || closedToggle.X != panelToggleSlotX(closedGeom) || closedToggle.W != panelToggleSize {
		t.Fatalf("closed toggle = %+v, want layout's x=%.0f width=%.0f", closedToggle, panelToggleSlotX(closedGeom), panelToggleSize)
	}
	if open {
		t.Fatal("toggle click did not close panel")
	}
	// Unfold: same path, same endpoints, the other way.
	if err := tester.Click("sidebar"); err != nil {
		t.Fatal(err)
	}
	if mid := foldMidX(t, tester, wantFolded, wantOpen); mid <= wantFolded || mid >= wantOpen {
		t.Fatalf("expand mid x = %.1f, want strictly between %.0f and %.0f", mid, wantFolded, wantOpen)
	}
	tester.Advance(300 * time.Millisecond)
	tester.Frame()
	reopened, ok := tester.Find("sidebar")
	if !ok || reopened.X != panelToggleSlotX(layout.Chrome().Geometry()) {
		t.Fatalf("reopened toggle = %+v, want layout's x=%.0f", reopened, panelToggleSlotX(layout.Chrome().Geometry()))
	}
	if !open {
		t.Fatal("toggle click did not open panel")
	}
}

// panelToggleSlotX is where the band's leading slot draws the panel toggle:
// the box right-aligns against the zone layout allocated, and never crosses
// the native controls. It is the slot's one placement rule.
func panelToggleSlotX(g layout.Output) float32 {
	if g.LeadingApp.W <= 0 {
		return 0
	}
	inset := chromeToggleInset()
	x := g.LeadingApp.X + g.LeadingApp.W - panelToggleSize - inset
	return max(x, g.LeadingApp.X+inset)
}

// foldMidX advances the fold until the drawn toggle is clear of both
// endpoints and returns the x it had on the way, checking each frame against
// the band's own geometry: the control follows the host, not a second
// animation.
func foldMidX(t *testing.T, tester *ui.Tester, lo, hi float32) float32 {
	t.Helper()
	for i := 0; i < 60; i++ {
		tester.Advance(5 * time.Millisecond)
		tester.Frame()
		box, ok := tester.Find("sidebar")
		if !ok {
			t.Fatal("panel toggle vanished mid-fold")
		}
		if box.X > lo+1 && box.X < hi-1 {
			return box.X
		}
	}
	t.Fatalf("toggle never left the ends between %.0f and %.0f", lo, hi)
	return 0
}

func TestPanelTogglePlacementAndFold(t *testing.T) {
	const (
		full         = float32(248)
		trafficRight = float32(66)
	)
	icon := ui.MustParseSVG([]byte(`<svg width="16" height="16" viewBox="0 0 16 16"><path d="M2 8h12"/></svg>`))
	layout := NewComposer(ComposerPorts{
		Sidebar: testSidebar(true, full),
		Frame: func() Frame {
			return Frame{PanelToggleLabel: "sidebar", PanelToggleIcon: icon, TabsOutside: true}
		},
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.SetTitleBar(ui.TitleBar{Left: trafficRight})
	tester.Frame()

	// The inset is a function of the rows' column, not a second number: the
	// glyph's trailing edge, not the box's, lands on sidebarRowContentInset.
	inset := chromeToggleInset()
	if want := sidebarRowContentInset() - panelToggleEdgeStep - panelTogglePad; inset != want {
		t.Fatalf("chromeToggleInset() = %.0f, want %.0f", inset, want)
	}
	if sidebarRowContentInset() != appearance.FrameInsets().Right+12 {
		t.Fatalf("sidebarRowContentInset() = %.0f, want the frame's column %.0f", sidebarRowContentInset(), appearance.FrameInsets().Right+12)
	}
	open := layout.Chrome().Geometry()
	openX := panelToggleSlotX(open)
	// The open slot right-aligns against the panel's own trailing edge.
	if openX != full-inset-panelToggleSize {
		t.Fatalf("open toggle x = %.0f, want %.0f", openX, full-inset-panelToggleSize)
	}
	glyphRight := openX + panelTogglePad + panelToggleGlyph
	// The glyph ends panelToggleEdgeStep nearer the divider than the rows'
	// content column does: the inset takes the box's pad and that step out of
	// the column.
	if gap := full - glyphRight; gap != sidebarRowContentInset()-panelToggleEdgeStep {
		t.Fatalf("open ink gap = %.0f, want %.0f", gap, sidebarRowContentInset()-panelToggleEdgeStep)
	}

	// Folded, the slot's own zone is the folded dock: the box clears the
	// traffic lights layout reports and keeps the strip after the glyph.
	layout.SidebarHost().SetOpen(sidebarhost.Leading, false)
	tester.Advance(300 * time.Millisecond)
	tester.Frame()
	folded := layout.Chrome().Geometry()
	if folded.LeadingApp.W != ChromeLeadingAppWidth() {
		t.Fatalf("folded leading zone = %.0f, want the declared %.0f", folded.LeadingApp.W, ChromeLeadingAppWidth())
	}
	if ChromeLeadingAppWidth() != panelToggleSize+2*inset {
		t.Fatalf("ChromeLeadingAppWidth() = %.0f, want box plus both insets %.0f", ChromeLeadingAppWidth(), panelToggleSize+2*inset)
	}
	foldedX := panelToggleSlotX(folded)
	if foldedX != folded.LeadingApp.X+inset {
		t.Fatalf("folded toggle x = %.0f, want %.0f (zone + inset)", foldedX, folded.LeadingApp.X+inset)
	}
	if foldedX < trafficRight {
		t.Fatalf("folded box x = %.0f is under the %.0f DIP lights", foldedX, trafficRight)
	}
	foldedGlyphRight := foldedX + panelTogglePad + panelToggleGlyph
	if folded.Tabs.X < foldedGlyphRight {
		t.Fatalf("the strip starts at %.0f, before the folded glyph's %.0f", folded.Tabs.X, foldedGlyphRight)
	}
	// The toggles and the strip share the band's axis: the 36 DIP block is
	// centred on the 44 DIP band.
	if top := (folded.BandHeight - panelToggleSize) / 2; top != 4 {
		t.Fatalf("toggle top = %.0f, want 4 in the %.0f DIP band", top, folded.BandHeight)
	}
}

func TestPanelToggleHoverInkStepsUp(t *testing.T) {
	for _, dark := range []bool{true, false} {
		rest := appearance.ControlInk(dark, 0)
		mid := appearance.ControlInk(dark, 0.5)
		lit := appearance.ControlInk(dark, 1)
		t.Logf("dark=%v ink alpha: rest %d, mid %d, hover %d", dark, rest.A, mid.A, lit.A)
		if !(rest.A < mid.A && mid.A < lit.A) {
			t.Fatalf("dark=%v ink alphas are not monotonic: %d, %d, %d", dark, rest.A, mid.A, lit.A)
		}
		// ControlInk is the chrome control ladder: 80% at rest, lifted to
		// full ink under the pointer. The old 85% hover step is gone;
		// TestInspectorToggleIsTheLeftToggleMirrored pins the same endpoints
		// for the control the two toggles share.
		if lit.A != 255 {
			t.Fatalf("dark=%v hover ink alpha = %d, want full ink 255", dark, lit.A)
		}
	}
}

func TestPanelResizeClampsWidthToLimits(t *testing.T) {
	layout := NewComposer(ComposerPorts{
		Sidebar: testSidebarLimits(true, 248, sidebarhost.Limits{
			Min: 220, Max: 320, FoldAt: 120, OpenAt: 36, Default: 268,
		}),
		Frame: func() Frame { return Frame{} },
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	edge, _ := tester.Find("调整面板宽度")
	x, y := edge.X+edge.W/2, edge.Y+edge.H/2
	tester.Press(ui.Point{X: x, Y: y}, 0)
	tester.Frame()
	tester.MoveTo(ui.Point{X: x + 800, Y: y})
	tester.Frame()
	tester.Release(ui.Point{X: x + 800, Y: y})
	tester.Frame()
	st := sidebarState(layout)
	if !st.Open || st.Width != 320 {
		t.Fatalf("clamped resize open=%v width=%.1f, want true/320", st.Open, st.Width)
	}
}

func TestCollapsedPanelReopensAfterPullingPastThreshold(t *testing.T) {
	layout := NewComposer(ComposerPorts{
		Sidebar:      testSidebar(false, 248),
		Frame:        func() Frame { return Frame{Main: MainSurface{Flat: true}} },
		RenderCanvas: func(ui.Rect, MainSurface) {},
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	edge, _ := tester.Find("调整面板宽度")
	x, y := edge.X+edge.W/2, edge.Y+edge.H/2
	tester.Press(ui.Point{X: x, Y: y}, 0)
	tester.Frame()
	for _, delta := range []float32{20, 40, 80, 60} {
		tester.MoveTo(ui.Point{X: x + delta, Y: y})
		tester.Frame()
	}
	tester.Release(ui.Point{X: x + 60, Y: y})
	tester.Frame()
	st := sidebarState(layout)
	if !st.Open || st.Width < 216 || st.Width > 440 {
		t.Fatalf("reopened panel open=%v width=%.1f, want an open panel within the limits", st.Open, st.Width)
	}
}

// TestCollapsedDragOpensAtMinWithoutWaitingForTheEdge is the behaviour that
// replaced awaitingFinalEdge: crossing OpenAt reopens at Min, and the next DIP
// of the pointer moves the width by one, because the drag's own width was
// reset to Min when it opened.
func TestCollapsedDragOpensAtMinWithoutWaitingForTheEdge(t *testing.T) {
	layout := NewComposer(ComposerPorts{
		Sidebar:      testSidebar(false, 248),
		Frame:        func() Frame { return Frame{Main: MainSurface{Flat: true}} },
		RenderCanvas: func(ui.Rect, MainSurface) {},
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	edge, _ := tester.Find("调整面板宽度")
	x, y := edge.X+edge.W/2, edge.Y+40
	tester.Press(ui.Point{X: x, Y: y}, 0)
	tester.Frame()
	tester.MoveTo(ui.Point{X: x + 20, Y: y})
	tester.Frame()
	if sidebarState(layout).Open {
		t.Fatal("the panel opened before OpenAt")
	}
	tester.MoveTo(ui.Point{X: x + 37, Y: y})
	tester.Frame()
	st := sidebarState(layout)
	if !st.Open || st.Width != 216 {
		t.Fatalf("at OpenAt = %+v, want open at Min 216", st)
	}
	tester.MoveTo(ui.Point{X: x + 38, Y: y})
	tester.Frame()
	if got := sidebarState(layout).Width; got != 217 {
		t.Fatalf("one DIP after the reopen = %v, want 217", got)
	}
	tester.Release(ui.Point{X: x + 38, Y: y})
	tester.Frame()
}

func TestComposerOmitsPanelRendererWhenCollapsed(t *testing.T) {
	panelCalls := 0
	layout := NewComposer(ComposerPorts{
		Sidebar:     testSidebar(false, 248),
		Frame:       func() Frame { return Frame{} },
		RenderPanel: func(Surface) { panelCalls++ },
	})
	tester := ui.NewTester(layout.Render, 800, 600)
	tester.Frame()
	if panelCalls != 0 {
		t.Fatalf("collapsed panel rendered %d times", panelCalls)
	}
}

func TestTabStripKeepsItsLineAcrossHomeAndCard(t *testing.T) {
	home := false
	layout := NewComposer(ComposerPorts{
		Sidebar: testSidebar(true, 248),
		Frame: func() Frame {
			page := MainSurface{}
			if home {
				page.Kind = Overview
			}
			return Frame{Main: page, TabsOutside: true}
		},
		RenderTabs: func() {
			ui.Box().Key("tabs-marker").Label("tabs-marker").Style(s.Width(1), s.Height(1))
		},
		RenderCanvas: func(ui.Rect, MainSurface) {},
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	card, ok := tester.Find("tabs-marker")
	if !ok {
		t.Fatal("the card canvas shows no tab strip")
	}
	home = true
	tester.Frame()
	homeRow, ok := tester.Find("tabs-marker")
	if !ok {
		t.Fatal("the home canvas shows no tab strip")
	}
	if card.Y != homeRow.Y {
		t.Fatalf("the tab strip moved from y=%v to y=%v when the home canvas opened", card.Y, homeRow.Y)
	}
}

// TestTabStripKeepsItsBoxAcrossEveryCanvasStyle pins the strip's whole box
// between the home canvas and each editor style, not just its line in the
// one style that happens to share the home band. With the tabs on the card
// the strip starts below the card's 8 DIP canvas inset and its 1 DIP border;
// the home band did not reserve that room, so the Home pill and every tab
// stepped 5 DIP up and left whenever the user opened or left a note.
func TestTabStripKeepsItsBoxAcrossEveryCanvasStyle(t *testing.T) {
	for _, tc := range []struct {
		name          string
		flat, outside bool
	}{
		{"card", false, false},
		{"card-tabs-outside", false, true},
		{"flat", true, false},
		{"flat-tabs-outside", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := false
			layout := NewComposer(ComposerPorts{
				Sidebar: testSidebar(true, 248),
				Frame: func() Frame {
					page := MainSurface{Flat: tc.flat}
					if home {
						page.Kind = Overview
					}
					return Frame{Main: page, TabsOutside: tc.outside}
				},
				RenderTabs: func() {
					ui.Box().Key("tabs-marker").Label("tabs-marker").Style(s.Width(2), s.Height(2))
				},
				RenderCanvas: func(ui.Rect, MainSurface) {},
			})
			tester := ui.NewTester(layout.Render, 1000, 700)
			tester.Frame()
			editor, ok := tester.Find("tabs-marker")
			if !ok {
				t.Fatal("the editor canvas shows no tab strip")
			}
			home = true
			tester.Frame()
			overview, ok := tester.Find("tabs-marker")
			if !ok {
				t.Fatal("the home canvas shows no tab strip")
			}
			if editor != overview {
				t.Fatalf("the tab strip moved from (%v,%v) to (%v,%v) when the home canvas opened",
					editor.X, editor.Y, overview.X, overview.Y)
			}
		})
	}
}

// TestInspectorKeepsThePaneSeam pins how the optional right pane joins the
// window: the canvas gives up half of layout.DefaultSeam, the inspector gives the other
// half, and the window's own inset stays outside the inspector. The card
// starts on the page's first line instead of over the chrome band.
func TestInspectorKeepsThePaneSeam(t *testing.T) {
	// The edge is a signal because the shell is retained: its body runs when
	// the window is made, and the presence of the pane after that reaches the
	// trailing host as a binding (Composer.followInspectorOpen), not by the
	// layout re-reading a plain Go value once per frame.
	open := ui.NewSignal(true)
	c := NewComposer(ComposerPorts{
		Sidebar:       testSidebar(true, 248),
		Frame:         func() Frame { return Frame{TabsOutside: true} },
		InspectorOpen: open.Get,
		RenderCanvas: func(_ ui.Rect, _ MainSurface) {
			// The card's content ends here; an absolute edge marker is the
			// one box whose x is the content's trailing edge whatever width
			// the children measured.
			ui.Box().Label("canvas-edge").Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Width(1), s.Height(1))
		},
		RenderInspector: func() {
			// The trailing host owns whether the shut sheet is shown; the
			// feature draws its card whenever it is composed.
			ui.Box().Label("inspector-card").Style(s.Width(340), s.Height(s.Fill))
		},
	})
	tester := ui.NewTester(c.Render, 1000, 700)
	tester.Frame()
	canvas, ok := tester.Find("canvas-edge")
	if !ok {
		t.Fatal("the canvas did not draw")
	}
	inspector, ok := tester.Find("inspector-card")
	if !ok {
		t.Fatal("the inspector did not draw")
	}
	// The marker is the card's content edge; the visible sheet ends one
	// hairline later, on the border the card is drawn with.
	if seam := inspector.X - (canvas.X + canvas.W + appearance.CardBorderWidth); seam != layout.DefaultSeam {
		t.Fatalf("seam = %v, want layout.DefaultSeam %v (canvas %+v, inspector %+v)", seam, layout.DefaultSeam, canvas, inspector)
	}
	if inset := 1000 - (inspector.X + inspector.W); inset != appearance.CanvasInset+appearance.FrameInsets().Right {
		t.Fatalf("window inset = %v, want %v", inset, appearance.CanvasInset+appearance.FrameInsets().Right)
	}
	if want := appearance.ChromeBand + appearance.FrameInsets().Top; inspector.Y != want {
		t.Fatalf("inspector top = %v, want the page's first line %v", inspector.Y, want)
	}

	// Without the inspector the canvas keeps the window's full inset, so the
	// page does not move when the pane is closed. The close is animated, the
	// panel's fold's own way: the signal turns the state, the clock then moves
	// past the motion before the reading.
	open.Set(false)
	tester.Frame()
	tester.Advance(220 * time.Millisecond)
	closed, ok := tester.Find("canvas-edge")
	if !ok {
		t.Fatal("the canvas did not draw after the inspector closed")
	}
	if inset := 1000 - (closed.X + closed.W + appearance.CardBorderWidth); inset != appearance.CanvasInset+appearance.FrameInsets().Right {
		t.Fatalf("closed canvas inset = %v, want %v", inset, appearance.CanvasInset+appearance.FrameInsets().Right)
	}
}
