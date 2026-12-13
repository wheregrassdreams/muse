package shell

import (
	"reflect"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

func TestLayoutComposesSurfacesThroughPorts(t *testing.T) {
	var order []string
	open := true
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame {
			order = nil
			return Frame{
				PanelOpen: true, PanelWidth: 248, Surface: SurfaceAgent, Background: s.Hex("#fff"),
				InspectorWidth: 340,
			}
		},
		InspectorOpen: func() bool { return open },
		RenderPanel: func(surface Surface) {
			if surface != SurfaceAgent {
				t.Errorf("panel surface = %v, want agent", surface)
			}
			order = append(order, "panel")
		},
		RenderCanvas:    func(ui.Rect, PageSurface) { order = append(order, "canvas") },
		RenderInspector: func() { order = append(order, "inspector") },
		RenderOverlays:  func(ui.Rect) { order = append(order, "overlays") },
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	if !reflect.DeepEqual(order, []string{"panel", "canvas", "inspector", "overlays"}) {
		t.Fatalf("surface order = %v", order)
	}

	// A shut sheet composes nothing: the feature's card would otherwise be
	// drawn bare beside the canvas on the frame before the slide starts.
	open = false
	tester.Frame()
	tester.Advance(250 * time.Millisecond)
	tester.Frame()
	if !reflect.DeepEqual(order, []string{"panel", "canvas", "overlays"}) {
		t.Fatalf("closed surface order = %v, want the inspector out of it", order)
	}
}

func TestPanelResizeHandleDoesNotAddCanvasGap(t *testing.T) {
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame { return Frame{PanelOpen: true, PanelWidth: 248} },
		RenderCanvas: func(_ ui.Rect, _ PageSurface) {
			ui.Box().Key("canvas-marker").Label("canvas-marker").Style(s.Width(1), s.Height(1))
		},
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	canvas, ok := tester.Find("canvas-marker")
	if !ok || canvas.X != 257 {
		t.Fatalf("canvas x = %+v, want 257px (panel width plus canvas inset and border)", canvas)
	}
}

func TestCollapsedHeaderInsetsTabsNotTheCard(t *testing.T) {
	open, width := true, float32(248)
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame { return Frame{PanelOpen: open, PanelWidth: width} },
		RenderTabs: func() {
			ui.Box().Key("tabs-marker").Label("tabs-marker").Style(s.Width(1), s.Height(1))
		},
		RenderCanvas: func(_ ui.Rect, _ PageSurface) {
			ui.Box().Key("canvas-marker").Label("canvas-marker").Style(s.Width(1), s.Height(1))
		},
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.SetTitleBar(ui.TitleBar{Left: 100})
	tester.Frame()
	openedCard, ok := tester.Find("canvas-marker")
	if !ok || openedCard.X != 257 {
		t.Fatalf("open card x = %+v, want 257px", openedCard)
	}
	open = false
	tester.Frame()
	tester.Advance(220 * time.Millisecond)
	closedCard, cardOK := tester.Find("canvas-marker")
	closedTabs, tabsOK := tester.Find("tabs-marker")
	if !cardOK || closedCard.X != 9 {
		t.Fatalf("closed card x = %+v, want 9px (8px canvas inset + border)", closedCard)
	}
	wantTabs := float32(9 + collapsedHeaderInset())
	if !tabsOK || closedTabs.X != wantTabs {
		t.Fatalf("closed tabs x = %+v, want %.0fpx (card inset + collapsed header inset)", closedTabs, wantTabs)
	}
}

func TestCollapsedCardPanelDoesNotLeaveAResizeHandleOnCanvas(t *testing.T) {
	layout := NewLayout(LayoutPorts{
		Frame:        func() Frame { return Frame{PanelOpen: false, PanelWidth: 248} },
		RenderCanvas: func(ui.Rect, PageSurface) {},
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	if edge, ok := tester.Find("调整面板宽度"); ok {
		t.Fatalf("collapsed card panel left a canvas resize target at %+v; main renders this handle only while the panel is present", edge)
	}
}

func TestLayoutOmitsVerticalSurfaceRail(t *testing.T) {
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame {
			return Frame{PanelOpen: true, PanelWidth: 248, Surface: SurfaceFiles}
		},
		RenderPanel:  func(Surface) {},
		RenderCanvas: func(ui.Rect, PageSurface) {},
	})
	tester := ui.NewTester(layout.Render, 800, 600)
	tester.Frame()
	if _, ok := tester.Find("shell-rail-files"); ok {
		t.Fatal("vertical surface rail is still rendered")
	}
}

func TestPanelResizeDispatchesGeometryChanges(t *testing.T) {
	open, width := true, float32(248)
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame {
			return Frame{PanelOpen: open, PanelWidth: width, PanelMinWidth: 220, PanelMaxWidth: 560}
		},
		Dispatch: func(action Action) {
			if action.Kind == PanelGeometryChanged {
				open, width = action.PanelOpen, action.PanelWidth
			}
		},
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
	if !open || width < 260 || width > 280 {
		t.Fatalf("resize result open=%v width=%.1f, want open and about 272px", open, width)
	}
}

func TestDraggingPastFoldThresholdCollapsesPanel(t *testing.T) {
	open, width := true, float32(248)
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame { return Frame{PanelOpen: open, PanelWidth: width} },
		Dispatch: func(action Action) {
			if action.Kind == PanelGeometryChanged {
				open, width = action.PanelOpen, action.PanelWidth
			}
		},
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
	if open {
		t.Fatalf("panel stayed open after crossing fold threshold; width=%.1f", width)
	}
}

func TestVisibleResizeGripCanDragPanelClosed(t *testing.T) {
	open, width := true, float32(248)
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame {
			return Frame{PanelOpen: open, PanelWidth: width, PanelResizeTop: 53}
		},
		Dispatch: func(action Action) {
			if action.Kind == PanelGeometryChanged {
				open, width = action.PanelOpen, action.PanelWidth
			}
		},
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	edge, ok := tester.Find("调整面板宽度")
	if !ok || edge.Y != 53 {
		t.Fatalf("resize edge = %+v, want top inset 53px", edge)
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
	if open || width != 248 {
		t.Fatalf("dragging visible grip left kept panel open=%v width=%.1f, want folded while retaining width", open, width)
	}
}

func TestPanelResizeCanStartBesideVisibleGrip(t *testing.T) {
	open, width := true, float32(248)
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame { return Frame{PanelOpen: open, PanelWidth: width} },
		Dispatch: func(action Action) {
			if action.Kind == PanelGeometryChanged {
				open, width = action.PanelOpen, action.PanelWidth
			}
		},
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
	if open {
		t.Fatalf("drag beside the visible grip did not collapse panel; width=%.1f", width)
	}
}

func TestFlatResizeHandleAnchorsToEditorEdge(t *testing.T) {
	open, width := true, float32(248)
	layout := NewLayout(LayoutPorts{
		Frame:        func() Frame { return Frame{PanelOpen: open, PanelWidth: width, Page: PageSurface{Flat: true}} },
		RenderCanvas: func(ui.Rect, PageSurface) {},
		Dispatch: func(action Action) {
			if action.Kind == PanelGeometryChanged {
				open, width = action.PanelOpen, action.PanelWidth
			}
		},
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	edge, ok := tester.Find("调整面板宽度")
	if !ok || edge.X != 248 {
		t.Fatalf("flat resize hit target = %+v, want editor edge at x=248", edge)
	}
	x, y := edge.X+edge.W/2, edge.Y+edge.H/2
	tester.Press(ui.Point{X: x, Y: y}, 0)
	tester.Frame()
	tester.MoveTo(ui.Point{X: x - 140, Y: y})
	tester.Frame()
	tester.Release(ui.Point{X: x - 140, Y: y})
	tester.Frame()
	if open {
		t.Fatalf("drag from editor-edge hit target did not collapse panel; width=%.1f", width)
	}
}

func TestFlatPanelContinuousDragTracksEachMove(t *testing.T) {
	open, width := true, float32(248)
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame {
			return Frame{PanelOpen: open, PanelWidth: width, Page: PageSurface{Flat: true}, PanelMinWidth: 220, PanelMaxWidth: 560}
		},
		RenderCanvas: func(ui.Rect, PageSurface) {},
		Dispatch: func(action Action) {
			if action.Kind == PanelGeometryChanged {
				open, width = action.PanelOpen, action.PanelWidth
			}
		},
	})
	tester := ui.NewTester(layout.Render, 1200, 800)
	tester.Frame()
	edge, _ := tester.Find("调整面板宽度")
	x, y, start := edge.X+edge.W/2, edge.Y+40, width
	tester.Press(ui.Point{X: x, Y: y}, 0)
	tester.Frame()
	for _, delta := range []float32{10, 30, 50, 25} {
		tester.MoveTo(ui.Point{X: x + delta, Y: y})
		tester.Frame()
		tester.Frame()
		if width != start+delta {
			t.Fatalf("delta=%v width=%v, want %v", delta, width, start+delta)
		}
	}
	tester.Release(ui.Point{X: x + 25, Y: y})
	tester.Frame()
}

func TestFlatPanelSlowLeftDragTracksBeforeFoldThreshold(t *testing.T) {
	open, width := true, float32(248)
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame {
			return Frame{PanelOpen: open, PanelWidth: width, Page: PageSurface{Flat: true}, PanelMinWidth: 224, PanelFoldAt: 200}
		},
		RenderCanvas: func(ui.Rect, PageSurface) {},
		Dispatch: func(action Action) {
			if action.Kind == PanelGeometryChanged {
				open, width = action.PanelOpen, action.PanelWidth
			}
		},
	})
	tester := ui.NewTester(layout.Render, 1200, 800)
	tester.Frame()
	edge, ok := tester.Find("调整面板宽度")
	if !ok {
		t.Fatal("panel resize edge is missing")
	}
	x, y, start := edge.X+edge.W/2, edge.Y+40, width
	tester.Press(ui.Point{X: x, Y: y}, 0)
	tester.Frame()
	for _, delta := range []float32{-8, -16, -24, -32, -40, -48, -56} {
		tester.MoveTo(ui.Point{X: x + delta, Y: y})
		tester.Frame()
		tester.Frame()
		if delta > -56 && (!open || width != max(start+delta, 224)) {
			t.Fatalf("slow delta=%v open=%v width=%v, want open width=%v", delta, open, width, max(start+delta, 224))
		}
		if delta == -56 && (open || width != 224) {
			t.Fatalf("slow delta=%v open=%v width=%v, want folded after crossing threshold", delta, open, width)
		}
	}
	tester.Release(ui.Point{X: x - 56, Y: y})
	tester.Frame()
}

func TestFlatPanelSlowDragAndReverseWaitsForHandle(t *testing.T) {
	open, width := true, float32(248)
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame {
			return Frame{PanelOpen: open, PanelWidth: width, Page: PageSurface{Flat: true}, PanelMinWidth: 224, PanelFoldAt: 200, PanelOpenAt: 36}
		},
		RenderCanvas: func(ui.Rect, PageSurface) {},
		Dispatch: func(action Action) {
			if action.Kind == PanelGeometryChanged {
				open, width = action.PanelOpen, action.PanelWidth
			}
		},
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
	if open {
		t.Fatal("slow left drag did not fold at the configured threshold")
	}
	tester.MoveTo(ui.Point{X: x - 64, Y: y})
	tester.Frame()
	if !open {
		t.Fatal("reverse drag did not open the panel at the configured threshold")
	}
	widthAfterOpen := width
	if widthAfterOpen != 224 {
		t.Fatalf("reverse open changed the clamped panel width: %v", widthAfterOpen)
	}
	tester.MoveTo(ui.Point{X: widthAfterOpen - 4, Y: y})
	tester.Frame()
	if width != widthAfterOpen {
		t.Fatalf("panel resized before the handle caught the pointer: got %v want %v", width, widthAfterOpen)
	}
	tester.MoveTo(ui.Point{X: widthAfterOpen + 6, Y: y})
	tester.Frame()
	if width != widthAfterOpen {
		t.Fatalf("catching the handle changed panel width: got %v want %v", width, widthAfterOpen)
	}
	tester.MoveTo(ui.Point{X: widthAfterOpen + 26, Y: y})
	tester.Frame()
	if width <= widthAfterOpen {
		t.Fatalf("panel did not resume resizing after handle catch-up: got %v start %v", width, widthAfterOpen)
	}
	tester.Release(ui.Point{X: widthAfterOpen + 26, Y: y})
	tester.Frame()
}

func TestCardPanelSlowDragAndReverseWaitsForHandle(t *testing.T) {
	open, width := true, float32(248)
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame {
			return Frame{PanelOpen: open, PanelWidth: width, PanelMinWidth: 224, PanelFoldAt: 200, PanelOpenAt: 36}
		},
		Dispatch: func(action Action) {
			if action.Kind == PanelGeometryChanged {
				open, width = action.PanelOpen, action.PanelWidth
			}
		},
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
		if delta > -56 && !open {
			t.Fatalf("slow drag folded before crossing threshold at delta=%v", delta)
		}
	}
	if open {
		t.Fatal("slow left drag did not fold at the configured threshold")
	}
	tester.MoveTo(ui.Point{X: x - 12, Y: y})
	tester.Frame()
	if !open {
		t.Fatal("reverse drag did not open the panel after crossing its threshold")
	}
	openedWidth := width
	if openedWidth != 224 {
		t.Fatalf("reverse open width = %v, want clamped width 224", openedWidth)
	}
	for _, delta := range []float32{openedWidth - 4, openedWidth + 6} {
		tester.MoveTo(ui.Point{X: delta, Y: y})
		tester.Frame()
		if width != openedWidth {
			t.Fatalf("panel resized before its animated edge caught the pointer at x=%v: %v -> %v", delta, openedWidth, width)
		}
	}
	tester.MoveTo(ui.Point{X: openedWidth + 26, Y: y})
	tester.Frame()
	if width <= openedWidth {
		t.Fatalf("resize did not resume after the edge caught the pointer: width=%v start=%v", width, openedWidth)
	}
	tester.Release(ui.Point{X: openedWidth + 26, Y: y})
	tester.Frame()
}

func TestResizeGripExpandsOnHoverAndHold(t *testing.T) {
	layout := NewLayout(LayoutPorts{Frame: func() Frame { return Frame{PanelOpen: true, PanelWidth: 248} }})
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
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame {
			return Frame{PanelOpen: open, PanelWidth: 248, PanelToggleLabel: "sidebar", PanelToggleIcon: icon}
		},
		Dispatch: func(action Action) {
			if action.Kind == TogglePanel {
				open = action.PanelOpen
			}
		},
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	openToggle, ok := tester.Find("sidebar")
	if !ok {
		t.Fatal("panel toggle is missing")
	}
	wantOpen := float32(248) - panelToggleInset() - panelToggleSize
	if openToggle.X != wantOpen || openToggle.W != panelToggleSize {
		t.Fatalf("open toggle = %+v, want x=%.0f width=%.0f", openToggle, wantOpen, panelToggleSize)
	}
	// Fold: the toggle has to be strictly between its two homes while the
	// panel is moving, then settle on the dock.
	if err := tester.Click("sidebar"); err != nil {
		t.Fatal(err)
	}
	if mid := foldMidX(t, tester, collapsedPanelToggleX, wantOpen); mid <= collapsedPanelToggleX || mid >= wantOpen {
		t.Fatalf("collapse mid x = %.1f, want strictly between %.0f and %.0f", mid, collapsedPanelToggleX, wantOpen)
	}
	tester.Advance(300 * time.Millisecond)
	tester.Frame()
	closedToggle, ok := tester.Find("sidebar")
	if !ok || closedToggle.X != collapsedPanelToggleX || closedToggle.W != panelToggleSize {
		t.Fatalf("closed toggle = %+v, want x=%.0f width=%.0f", closedToggle, collapsedPanelToggleX, panelToggleSize)
	}
	if open {
		t.Fatal("toggle click did not close panel")
	}
	// Unfold: same path, same endpoints, the other way.
	if err := tester.Click("sidebar"); err != nil {
		t.Fatal(err)
	}
	if mid := foldMidX(t, tester, collapsedPanelToggleX, wantOpen); mid <= collapsedPanelToggleX || mid >= wantOpen {
		t.Fatalf("expand mid x = %.1f, want strictly between %.0f and %.0f", mid, collapsedPanelToggleX, wantOpen)
	}
	tester.Advance(300 * time.Millisecond)
	tester.Frame()
	reopened, ok := tester.Find("sidebar")
	if !ok || reopened.X != wantOpen {
		t.Fatalf("reopened toggle = %+v, want x=%.0f", reopened, wantOpen)
	}
	if !open {
		t.Fatal("toggle click did not open panel")
	}
}

// foldMidX advances the fold until the toggle is clear of both endpoints and
// returns the x it had on the way.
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
	dock := trafficRight + panelToggleInkGutter - panelTogglePad
	open := full - panelToggleInset() - panelToggleSize
	if panelToggleInset() != 4 {
		t.Fatalf("panelToggleInset() = %.0f, want 4 (14 - (36-16)/2)", panelToggleInset())
	}
	if sidebarRowContentInset() != 14 {
		t.Fatalf("sidebarRowContentInset() = %.0f, want 14", sidebarRowContentInset())
	}
	// The gap belongs to the ink, not the box: the glyph's trailing edge has
	// to land on the sidebar row content's column.
	glyphRight := open + panelTogglePad + panelToggleGlyph
	if gap := full - glyphRight; gap != sidebarRowContentInset() {
		t.Fatalf("open ink gap = %.0f, want %.0f", gap, sidebarRowContentInset())
	}
	// Expand and collapse are the same path read in opposite directions.
	directions := []struct {
		name   string
		widths [3]float32
	}{
		{"expand", [3]float32{0, full / 2, full}},
		{"collapse", [3]float32{full, full / 2, 0}},
	}
	for _, direction := range directions {
		var xs [3]float32
		for i, width := range direction.widths {
			xs[i] = panelToggleX(width, full, dock)
		}
		t.Logf("%s x: start %.0f, mid %.0f, end %.0f DIP", direction.name, xs[0], xs[1], xs[2])
		if xs[1] <= min(xs[0], xs[2]) || xs[1] >= max(xs[0], xs[2]) {
			t.Fatalf("%s mid x %.0f is not strictly between %.0f and %.0f", direction.name, xs[1], xs[0], xs[2])
		}
		wantStart, wantEnd := dock, open
		if direction.name == "collapse" {
			wantStart, wantEnd = open, dock
		}
		if xs[0] != wantStart || xs[2] != wantEnd {
			t.Fatalf("%s endpoints = %.0f..%.0f, want %.0f..%.0f", direction.name, xs[0], xs[2], wantStart, wantEnd)
		}
	}
	if open != 208 || dock != 68 {
		t.Fatalf("toggle homes = %.0f and %.0f, want 68 and 208", dock, open)
	}
	if panelToggleInkGutter != 12 {
		t.Fatalf("panelToggleInkGutter = %.0f, want ceil4(10) = 12", panelToggleInkGutter)
	}
	if overlap := trafficRight - dock; overlap > 0 {
		t.Fatalf("folded box overlaps the lights by %.0f DIP", overlap)
	}
	glyphLeft := dock + panelTogglePad
	glyphRight = glyphLeft + panelToggleGlyph
	if gap := glyphLeft - trafficRight; gap != panelToggleInkGutter {
		t.Fatalf("folded ink gap to traffic lights = %.0f, want %.0f", gap, panelToggleInkGutter)
	}
	if cardContentInset() != 7 || tabsBarLeadingInset != 12 {
		t.Fatalf("strip chrome = card %.0f + pad %.0f, want 7 + 12", cardContentInset(), tabsBarLeadingInset)
	}
	if collapsedHeaderInset() != 87 {
		t.Fatalf("collapsedHeaderInset() = %.0f, want 87", collapsedHeaderInset())
	}
	pillLeft := cardContentInset() + collapsedHeaderInset() + tabsBarLeadingInset
	if gap := pillLeft - glyphRight; gap != tabsBarLeadingInset {
		t.Fatalf("pill left to glyph right = %.0f, want %.0f", gap, tabsBarLeadingInset)
	}
	t.Logf("folded: lights right %.0f, glyph right %.0f, pill left %.0f, gap %.0f, box/lights %+.0f",
		trafficRight, glyphRight, pillLeft, pillLeft-glyphRight, trafficRight-dock)
	if top := appearance.FrameInsets().Top + TabsHeight/2 - panelToggleSize/2; top != 6 {
		t.Fatalf("toggle top = %.0f, want 6", top)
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
		if lit.A < 210 || lit.A > 220 {
			t.Fatalf("dark=%v hover ink alpha = %d, want about 85%% (217)", dark, lit.A)
		}
	}
}

func TestPanelResizeClampsWidthToFrameLimits(t *testing.T) {
	open, width := true, float32(248)
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame {
			return Frame{PanelOpen: open, PanelWidth: width, PanelMinWidth: 220, PanelMaxWidth: 320}
		},
		Dispatch: func(action Action) {
			if action.Kind == PanelGeometryChanged {
				open, width = action.PanelOpen, action.PanelWidth
			}
		},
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
	if !open || width != 320 {
		t.Fatalf("clamped resize open=%v width=%.1f, want true/320", open, width)
	}
}

func TestCollapsedPanelReopensAfterPullingPastThreshold(t *testing.T) {
	open, width := false, float32(248)
	layout := NewLayout(LayoutPorts{
		Frame:        func() Frame { return Frame{PanelOpen: open, PanelWidth: width, Page: PageSurface{Flat: true}} },
		RenderCanvas: func(ui.Rect, PageSurface) {},
		Dispatch: func(action Action) {
			if action.Kind == PanelGeometryChanged {
				open, width = action.PanelOpen, action.PanelWidth
			}
		},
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
		tester.Advance(200 * time.Millisecond)
	}
	tester.Release(ui.Point{X: x + 60, Y: y})
	tester.Frame()
	if !open || width < 220 || width > 560 {
		t.Fatalf("reopened panel open=%v width=%.1f, want an open panel within resize bounds", open, width)
	}
}

func TestCollapsedPanelWaitsForPointerAtFinalEdgeBeforeResize(t *testing.T) {
	open, width := false, float32(248)
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame {
			return Frame{PanelOpen: open, PanelWidth: width, Page: PageSurface{Flat: true}, PanelOpenAt: 36}
		},
		RenderCanvas: func(ui.Rect, PageSurface) {},
		Dispatch: func(action Action) {
			if action.Kind == PanelGeometryChanged {
				open, width = action.PanelOpen, action.PanelWidth
			}
		},
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	edge, _ := tester.Find("调整面板宽度")
	x, y := edge.X+edge.W/2, edge.Y+40
	tester.Press(ui.Point{X: x, Y: y}, 0)
	tester.Frame()
	tester.MoveTo(ui.Point{X: x + 40, Y: y})
	tester.Frame()
	if !open || !layout.awaitingFinalEdge {
		t.Fatalf("after pull threshold open=%v awaiting final edge=%v", open, layout.awaitingFinalEdge)
	}
	if width != 248 {
		t.Fatalf("before pointer reaches target edge width=%v, want 248", width)
	}
	tester.MoveTo(ui.Point{X: 248, Y: y})
	tester.Frame()
	if layout.awaitingFinalEdge || !open || width != 248 {
		t.Fatalf("at final edge open=%v awaiting=%v width=%v", open, layout.awaitingFinalEdge, width)
	}
	tester.Release(ui.Point{X: 248, Y: y})
	tester.Frame()
}

func TestLayoutOmitsPanelRendererWhenCollapsed(t *testing.T) {
	panelCalls := 0
	layout := NewLayout(LayoutPorts{
		Frame:       func() Frame { return Frame{PanelOpen: false, PanelWidth: 248} },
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
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame {
			page := PageSurface{}
			if home {
				page.Kind = PageHome
			}
			return Frame{PanelOpen: true, PanelWidth: 248, Page: page, TabsOutside: true}
		},
		RenderTabs: func() {
			ui.Box().Key("tabs-marker").Label("tabs-marker").Style(s.Width(1), s.Height(1))
		},
		RenderCanvas: func(ui.Rect, PageSurface) {},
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
			layout := NewLayout(LayoutPorts{
				Frame: func() Frame {
					page := PageSurface{Flat: tc.flat}
					if home {
						page.Kind = PageHome
					}
					return Frame{
						PanelOpen: true, PanelWidth: 248, Page: page,
						TabsOutside: tc.outside,
					}
				},
				RenderTabs: func() {
					ui.Box().Key("tabs-marker").Label("tabs-marker").Style(s.Width(2), s.Height(2))
				},
				RenderCanvas: func(ui.Rect, PageSurface) {},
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
// window: the canvas gives up half of PaneSeam, the inspector gives the other
// half, and the window's own inset stays outside the inspector. The card
// starts on the page's first line instead of over the chrome band.
func TestInspectorKeepsThePaneSeam(t *testing.T) {
	open := true
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame {
			return Frame{PanelOpen: true, PanelWidth: 248, TabsOutside: true}
		},
		InspectorOpen: func() bool { return open },
		RenderCanvas: func(_ ui.Rect, _ PageSurface) {
			// The card's content ends here; an absolute edge marker is the
			// one box whose x is the content's trailing edge whatever width
			// the children measured.
			ui.Box().Label("canvas-edge").Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Width(1), s.Height(1))
		},
		RenderInspector: func() {
			if !open {
				return
			}
			ui.Box().Label("inspector-card").Style(s.Width(340), s.Height(s.Fill))
		},
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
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
	if seam := inspector.X - (canvas.X + canvas.W + appearance.CardBorderWidth); seam != PaneSeam {
		t.Fatalf("seam = %v, want PaneSeam %v (canvas %+v, inspector %+v)", seam, PaneSeam, canvas, inspector)
	}
	if inset := 1000 - (inspector.X + inspector.W); inset != CanvasInset+appearance.FrameInsets().Right {
		t.Fatalf("window inset = %v, want %v", inset, CanvasInset+appearance.FrameInsets().Right)
	}
	if want := titleBandHeight() + appearance.FrameInsets().Top; inspector.Y != want {
		t.Fatalf("inspector top = %v, want the page's first line %v", inspector.Y, want)
	}

	// Without the inspector the canvas keeps the window's full inset, so the
	// page does not move when the pane is closed. The close is animated, the
	// panel's fold's own way: one frame turns the state, the clock then moves
	// past the motion before the reading.
	open = false
	tester.Frame()
	tester.Advance(220 * time.Millisecond)
	closed, ok := tester.Find("canvas-edge")
	if !ok {
		t.Fatal("the canvas did not draw after the inspector closed")
	}
	if inset := 1000 - (closed.X + closed.W + appearance.CardBorderWidth); inset != CanvasInset+appearance.FrameInsets().Right {
		t.Fatalf("closed canvas inset = %v, want %v", inset, CanvasInset+appearance.FrameInsets().Right)
	}
}
