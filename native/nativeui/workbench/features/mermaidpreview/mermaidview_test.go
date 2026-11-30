package mermaidpreview

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/markdown/diagrams"
	"muse/nativeui/workbench/framework/overflowfade"
)

const mermaidSource = "graph LR\nA[One] --> B[Two]\n"

func testDiagram(t *testing.T) (*Content, diagrams.Result) {
	t.Helper()
	result, ok := diagrams.Parse(mermaidSource, diagrams.Options{})
	if !ok {
		t.Fatal("the fixture diagram did not parse")
	}
	return NewContent(mermaidSource, result, nil), result
}

// TestMermaidWheelPansUnlessZooming: the plain gesture pans; the platform's
// zoom modifier turns the same wheel into a zoom about the pointer.
func TestMermaidWheelPansUnlessZooming(t *testing.T) {
	content, _ := testDiagram(t)
	box := ui.Rect{W: 400, H: 352}

	content.scroll(box, ui.InputEvent{Kind: ui.InputScroll, X: 200, Y: 200, DX: 10, DY: 30})
	if content.view.Zoom != 1 {
		t.Fatalf("a plain scroll zoomed to %v", content.view.Zoom)
	}
	if content.view.TX != -10 || content.view.TY != -30 {
		t.Fatalf("a plain scroll did not pan: %+v", content.view)
	}

	content.view.reset()
	content.scroll(box, ui.InputEvent{Kind: ui.InputScroll, Mods: ui.Ctrl, X: 200, Y: 200, DY: 60})
	if content.view.Zoom >= 1 {
		t.Fatalf("the modified scroll did not zoom in: %v", content.view.Zoom)
	}
	if content.view.TX == 0 && content.view.TY == 0 {
		t.Fatal("zooming at the pointer left the translation untouched")
	}
}

// TestMermaidZoomIsClamped: a gesture cannot take the diagram past its bounds.
func TestMermaidZoomIsClamped(t *testing.T) {
	content, _ := testDiagram(t)
	box := ui.Rect{W: 400, H: 352}
	for i := 0; i < 40; i++ {
		content.scroll(box, ui.InputEvent{Kind: ui.InputScroll, Mods: ui.Super, X: 200, Y: 200, DY: -600})
	}
	if content.view.Zoom != mermaidMaxZoom {
		t.Fatalf("zoom ran to %v, want the %v ceiling", content.view.Zoom, mermaidMaxZoom)
	}
	for i := 0; i < 80; i++ {
		content.scroll(box, ui.InputEvent{Kind: ui.InputScroll, Mods: ui.Super, X: 200, Y: 200, DY: 600})
	}
	if content.view.Zoom != mermaidMinZoom {
		t.Fatalf("zoom fell to %v, want the %v floor", content.view.Zoom, mermaidMinZoom)
	}
}

// TestMermaidZoomHoldsThePointUnderThePointer: zoom is about the pointer, not
// the box's centre, so the node a reader aims at stays where it is.
func TestMermaidZoomHoldsThePointUnderThePointer(t *testing.T) {
	view := newMermaidview()
	box := ui.Rect{W: 400, H: 352}
	const px, py = 290, 210
	u := func() (x, y float32) {
		cx, cy := box.X+box.W/2+view.TX, box.Y+box.H/2+view.TY
		return (px - cx) / view.Zoom, (py - cy) / view.Zoom
	}
	ux, uy := u()
	view.zoomAt(px, py, box, 2)
	vx, vy := u()
	if absF(ux-vx) > 0.01 || absF(uy-vy) > 0.01 {
		t.Fatalf("the pointer's point moved from (%v,%v) to (%v,%v)", ux, uy, vx, vy)
	}
}

// TestMermaidDragPansAndResetFits: a drag moves the diagram; reset returns it
// to 1x at the box's centre, and a double click does the same.
func TestMermaidDragPansAndResetFits(t *testing.T) {
	content, _ := testDiagram(t)
	tester := ui.NewTester(func(c *ui.Context) { content.Render(c) }, 400, 400)
	tester.Frame()
	before := content.view
	tester.Press(100, 200)
	tester.Move(140, 230)
	tester.Frame()
	if dx, dy := content.view.TX-before.TX, content.view.TY-before.TY; dx != 40 || dy != 30 {
		t.Fatalf("the drag panned by (%v,%v), want (40,30)", dx, dy)
	}
	tester.Release(140, 230)
	tester.Frame()

	content.view.Zoom, content.view.TX, content.view.TY = 2, 30, -20
	tester.ClickAt(200, 200)
	tester.ClickAt(200, 200)
	tester.Frame()
	if content.view.Zoom != 1 || content.view.TX != 0 || content.view.TY != 0 {
		t.Fatalf("the double click did not fit the diagram: %+v", content.view)
	}
}

// TestMermaidEdgesFollowTheCutDiagram: an edge fades only where the diagram
// runs past the canvas.
func TestMermaidEdgesFollowTheCutDiagram(t *testing.T) {
	view := newMermaidview()
	box := ui.Rect{W: 400, H: 400}
	none := overflowfade.Edges{}
	if got := view.edges(box, 200, 200); got != none {
		t.Fatalf("a diagram that fits fades: %+v", got)
	}
	view.Zoom = 2
	if got := view.edges(box, 200, 200); got != none {
		t.Fatalf("a diagram fitted by its zoom fades: %+v", got)
	}
	view.Zoom = 4
	all := overflowfade.Edges{Top: true, Bottom: true, Left: true, Right: true}
	if got := view.edges(box, 200, 200); got != all {
		t.Fatalf("the zoomed diagram does not fade on every cut side: %+v", got)
	}
	view.Zoom, view.TX, view.TY = 1, -300, 0
	if got := view.edges(box, 200, 200); !got.Left || got.Right || got.Top || got.Bottom {
		t.Fatalf("a diagram panned off its left side faded wrong: %+v", got)
	}
	view.TX, view.TY = 300, 0
	if got := view.edges(box, 200, 200); got.Left || !got.Right {
		t.Fatalf("a diagram panned off its right side faded wrong: %+v", got)
	}
}

// TestMermaidRenderClipsToItsCanvas: however far the diagram is panned, it
// never draws over the toolbar or outside its box.
func TestMermaidRenderClipsToItsCanvas(t *testing.T) {
	content, result := testDiagram(t)
	tester := ui.NewTester(func(c *ui.Context) { content.Render(c) }, 400, 400)
	tester.Frame()
	tester.Frame()
	// Pan the diagram far up, so its ink would cross the toolbar band.
	content.view.TY = -400
	tester.Frame()
	tester.Frame()
	img := tester.Image()
	backdrop := img.RGBAAt(200, 30)
	for _, p := range [][2]int{{80, 20}, {120, 40}, {200, 44}} {
		if got := img.RGBAAt(p[0], p[1]); channelDiff(got, backdrop) > 6 {
			t.Fatalf("the panned diagram drew over the toolbar at %v: %v", p, got)
		}
	}
	_ = result
}

// TestMermaidFadeAppearsOnTheCutEdges: the shared fade marks the box's edge
// exactly while the diagram continues past it.
func TestMermaidFadeAppearsOnTheCutEdges(t *testing.T) {
	content, _ := testDiagram(t)
	var ctx *ui.Context
	tester := ui.NewTester(func(c *ui.Context) {
		ctx = c
		content.Render(c)
	}, 400, 400)
	// The fixture is a wide graph: at 4x only its sides are cut.
	content.view.Zoom = 4
	tester.Frame()
	tester.Frame()
	edges := content.view.edges(ui.Rect{X: 0, Y: mermaidToolbarHeight, W: 400, H: 352}, content.model.Width, content.model.Height)
	if !edges.Left || !edges.Right || edges.Top || edges.Bottom {
		t.Fatalf("the fixture's cut sides are %+v, want both sides only", edges)
	}
	for name, h := range map[string]*ui.Handle{"left": &content.fadeLeft, "right": &content.fadeRight} {
		if r := h.Bounds(ctx); r.W <= 0 || r.H <= 0 {
			t.Fatalf("the %s edge of a cut diagram did not fade: %+v", name, r)
		}
	}
	if r := content.fadeTop.Bounds(ctx); r.W > 0 || r.H > 0 {
		t.Fatalf("an uncut edge faded: %+v", r)
	}
	content.view.reset()
	tester.Frame()
	tester.Frame()
	if r := content.fadeRight.Bounds(ctx); r.W > 0 {
		t.Fatalf("a diagram that fits still faded at its right edge: %+v", r)
	}
}

func absF(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func channelDiff(a, b color.RGBA) int {
	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	return abs(int(a.R)-int(b.R)) + abs(int(a.G)-int(b.G)) + abs(int(a.B)-int(b.B))
}
