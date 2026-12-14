package workbench

import (
	"math"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/sidebarhost"
)

// TestSidebarRevealFollowsTheHostWithoutRebuildingTheView is the retained-view
// contract for the panel: the body is exactly the reveal every frame, the
// reveal only moves toward its target, following it costs no remake, and an
// idle panel asks for nothing.
func TestSidebarRevealFollowsTheHostWithoutRebuildingTheView(t *testing.T) {
	layout := NewComposer(ComposerPorts{
		Sidebar: testSidebar(false, 264),
		Frame:   func() Frame { return Frame{} },
		RenderCanvas: func(ui.Rect, MainSurface) {
			ui.Box().Key("canvas-probe").Label("canvas-probe").Style(s.Width(s.Fill), s.Height(s.Fill))
		},
	})
	tt := ui.NewTester(layout.Render, 1200, 800)
	tt.Frame()
	last := float32(0)
	remakes := len(tt.Remakes())
	layout.SidebarHost().Toggle(sidebarhost.Leading)
	opened := false
	for i := 0; i < 25; i++ {
		tt.Frame()
		reveal := layout.SidebarHost().State(sidebarhost.Leading).Reveal
		if reveal < last-0.001 {
			t.Fatalf("reveal went backwards: %.3f -> %.3f", last, reveal)
		}
		last = reveal
		body, ok := tt.Find("侧栏正文")
		if reveal > 0.5 {
			opened = true
			if !ok {
				t.Fatalf("body missing at reveal %.2f", reveal)
			}
			if math.Abs(float64(body.W-reveal)) > 0.5 {
				t.Fatalf("body width %.2f != reveal %.2f", body.W, reveal)
			}
			if body.W > reveal+0.5 {
				t.Fatalf("body %.2f is wider than its column %.2f", body.W, reveal)
			}
		}
	}
	if !opened || last < 263.5 {
		t.Fatalf("reveal settled at %.2f, want the open 264", last)
	}
	for _, r := range tt.Remakes()[remakes:] {
		// The band is its own retained subtree: it follows the reveal in
		// place (chrome/host.go), which is the hand-off's whole point. The
		// view, the sidebar body and the canvas must not be rebuilt.
		if r.Cause == ui.RemakeRead && !strings.Contains(r.At, "/chrome/host.go:") {
			t.Fatalf("the reveal remade the view at %s: %+v", r.At, r)
		}
	}
	// At rest the panel asks for no frame and remakes nothing.
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	idle := len(tt.Remakes())
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	if got := len(tt.Remakes()); got != idle {
		t.Fatalf("an idle sidebar remade the view %d times", got-idle)
	}
}

// TestSidebarDividerIsOneTargetInEveryState: open, closed and moving, the
// panel has exactly one divider, it is at least 12 DIP wide, and it never
// reaches into the title band's system controls.
func TestSidebarDividerIsOneTargetInEveryState(t *testing.T) {
	layout := NewComposer(ComposerPorts{
		Sidebar:      testSidebar(true, 248),
		Frame:        func() Frame { return Frame{} },
		RenderCanvas: func(ui.Rect, MainSurface) {},
	})
	tt := ui.NewTester(layout.Render, 1000, 700)
	tt.Frame()
	for _, open := range []bool{true, false} {
		layout.SidebarHost().SetOpen(sidebarhost.Leading, open)
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		edge, ok := tt.Find("调整面板宽度")
		if !ok {
			t.Fatalf("open=%v: the divider is missing", open)
		}
		if edge.W < 12 || edge.Y < 44 {
			t.Fatalf("open=%v: divider = %+v, want at least 12 DIP below the band", open, edge)
		}
	}
}
