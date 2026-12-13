package shell

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestCanvasIsLaidOutAgainstTheContentPane: the canvas port and the overlays
// receive the pane's rect, on the first frame and after, with the panel open
// and folded. A canvas never sees the window's own rect while the sidebar is
// open, which is what let feature content size itself to the window.
func TestCanvasIsLaidOutAgainstTheContentPane(t *testing.T) {
	for _, tc := range []struct {
		name  string
		open  bool
		home  bool
		panel float32
	}{
		{"home-open", true, true, 248},
		{"editor-open", true, false, 248},
		{"home-folded", false, true, 248},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var canvasRects, overlayRects []ui.Rect
			layout := NewLayout(LayoutPorts{
				Sidebar: testSidebar(tc.open, tc.panel),
				Frame: func() Frame {
					page := PageSurface{}
					if tc.home {
						page.Kind = PageHome
					}
					return Frame{Page: page}
				},
				RenderCanvas: func(pane ui.Rect, _ PageSurface) {
					canvasRects = append(canvasRects, pane)
					ui.Box().Key("canvas-probe").Label("canvas-probe").Style(s.Width(s.Fill), s.Height(s.Fill))
				},
				RenderOverlays: func(pane ui.Rect) {
					overlayRects = append(overlayRects, pane)
				},
			})
			tester := ui.NewTester(layout.Render, 1200, 800)
			tester.Frame()
			tester.Frame()
			if len(canvasRects) < 2 || len(overlayRects) < 2 {
				t.Fatalf("canvas/overlay frames = %d/%d", len(canvasRects), len(overlayRects))
			}
			want := ui.Rect{X: tc.panel, W: 1200 - tc.panel}
			if !tc.open {
				// A folded panel's pane is the window, and the canvas has to
				// leave room for the traffic lights rather than start at 0.
				want = ui.Rect{X: 0, W: 1200}
			}
			for i, pane := range canvasRects {
				if pane.W <= 0 || pane.X < want.X-0.5 || pane.W > want.W+0.5 {
					t.Fatalf("frame %d: canvas pane = %+v, want x>=%v w<=%v", i, pane, want.X, want.W)
				}
				if tc.open && pane.W >= 1200-0.5 {
					t.Fatalf("frame %d: canvas pane is the window: %+v", i, pane)
				}
			}
			for i, pane := range overlayRects {
				if pane != canvasRects[i] {
					t.Fatalf("frame %d: overlays got %+v, canvas got %+v", i, pane, canvasRects[i])
				}
			}
		})
	}
}
