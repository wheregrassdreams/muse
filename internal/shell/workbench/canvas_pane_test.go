package workbench

import (
	"fmt"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestCanvasIsLaidOutAgainstTheContentPane: the canvas and the overlays
// receive layout.Output.PaneArea, on the frame they compose in. The first
// frame of a mount and the first frame after a resize are both sampled: the
// rect must be that frame's pane, never the previous one, with the panel open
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
		{"editor-folded", false, false, 248},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var canvasRects, overlayRects, contentRects []ui.Rect
			var lagging []string
			var layout *Composer
			sample := func(kind string, pane ui.Rect) {
				want := ui.Untrack(func() ui.Rect { return layout.Chrome().Geometry().PaneArea })
				if pane != want {
					lagging = append(lagging, fmt.Sprintf("%s got %+v, layout says %+v", kind, pane, want))
				}
			}
			layout = NewComposer(ComposerPorts{
				Sidebar: testSidebar(tc.open, tc.panel),
				Frame: func() Frame {
					surface := MainSurface{}
					if tc.home {
						surface.Kind = Overview
					}
					return Frame{Main: surface}
				},
				RenderCanvas: func(pane ui.Rect, _ MainSurface) {
					sample("canvas", pane)
					canvasRects = append(canvasRects, pane)
					ui.Box().Key("canvas-probe").Label("canvas-probe").Style(s.Width(s.Fill), s.Height(s.Fill))
				},
				RenderOverlays: func(pane ui.Rect) {
					sample("overlays", pane)
					overlayRects = append(overlayRects, pane)
				},
				ContentBounds: func(content ui.Rect) {
					contentRects = append(contentRects, content)
				},
			})
			tester := ui.NewTester(layout.Render, 1200, 800)
			tester.Frame()
			if len(canvasRects) == 0 || len(overlayRects) == 0 {
				t.Fatalf("the mount frame built no canvas: canvas=%d overlays=%d", len(canvasRects), len(overlayRects))
			}
			mounted := canvasRects[0]
			if mounted.W <= 0 || mounted.H <= 0 {
				t.Fatalf("the mount canvas is empty: %+v", mounted)
			}
			want := ui.Untrack(func() ui.Rect { return layout.Chrome().Geometry().PaneArea })
			if mounted != want {
				t.Fatalf("the mount canvas = %+v, layout.Output.PaneArea = %+v", mounted, want)
			}
			if tc.open {
				if mounted.X < tc.panel-0.5 || mounted.W >= 1200-0.5 {
					t.Fatalf("the mount canvas is not the open panel's pane: %+v", mounted)
				}
			} else if mounted.X != 0 {
				t.Fatalf("the folded canvas starts at x=%v, want the window's 0", mounted.X)
			}
			if len(contentRects) == 0 {
				t.Fatal("the mount frame measured no content column")
			}
			assertContentInsidePane(t, "mount", contentRects[len(contentRects)-1], mounted)

			// The resize frame is the frame the layout output changes: the
			// canvas must compose again in it, with the new pane, not a frame
			// later and not with the old rect.
			before := len(canvasRects)
			tester.Resize(900, 700)
			if len(canvasRects) == before {
				t.Fatal("the resize frame handed the canvas no rect")
			}
			resized := canvasRects[len(canvasRects)-1]
			want = ui.Untrack(func() ui.Rect { return layout.Chrome().Geometry().PaneArea })
			if resized != want {
				t.Fatalf("the resize frame's canvas = %+v, layout.Output.PaneArea = %+v", resized, want)
			}
			if resized == mounted {
				t.Fatalf("the resize frame kept the old pane: %+v", resized)
			}
			if len(contentRects) == 0 {
				t.Fatal("the resize frame measured no content column")
			}
			resizedContent := contentRects[len(contentRects)-1]
			assertContentInsidePane(t, "resize", resizedContent, resized)
			if resizedContent == contentRects[0] {
				t.Fatalf("the content column kept its old rect across the resize: %+v", resizedContent)
			}
			if len(overlayRects) != len(canvasRects) {
				t.Fatalf("the resize frame built %d canvas rects but %d overlay rects", len(canvasRects), len(overlayRects))
			}
			for i := range overlayRects {
				if overlayRects[i] != canvasRects[i] {
					t.Fatalf("frame %d: overlays got %+v, canvas got %+v", i, overlayRects[i], canvasRects[i])
				}
			}
			if len(lagging) > 0 {
				t.Fatalf("the canvas/overlays lagged layout.Output.PaneArea: %v", lagging)
			}
		})
	}
}

// assertContentInsidePane pins the two rects' ownership: the renderers get the
// content pane, while the content column measured inside it is the smaller rect
// the application keeps as paneRect. It may never be empty or escape the pane.
func assertContentInsidePane(t *testing.T, step string, content, pane ui.Rect) {
	t.Helper()
	if content.W <= 0 || content.H <= 0 {
		t.Fatalf("%s: the content column is empty: %+v", step, content)
	}
	if content == pane {
		t.Fatalf("%s: the content column is the content pane, not the canvas inside it: %+v", step, content)
	}
	if content.X < pane.X-0.5 || content.Y < pane.Y-0.5 ||
		content.X+content.W > pane.X+pane.W+0.5 || content.Y+content.H > pane.Y+pane.H+0.5 {
		t.Fatalf("%s: the content column %+v escapes the content pane %+v", step, content, pane)
	}
}
