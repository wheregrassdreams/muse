package workbench

import (
	"math"
	"reflect"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/sidebarhost"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// TestInspectorIsTheTrailingSidebarHost: the right-hand pane is the host's
// trailing sidebar, not a second animated sheet. Its open flag, reveal and
// column are the host's, and the card travels with that one reveal.
func TestInspectorIsTheTrailingSidebarHost(t *testing.T) {
	layout := NewComposer(ComposerPorts{
		Sidebar: testSidebar(true, 248),
		Frame: func() Frame {
			return Frame{TabsOutside: true, InspectorWidth: 340}
		},
		RenderTabs:   func() {},
		RenderCanvas: func(ui.Rect, MainSurface) {},
		RenderInspector: func() {
			ui.Box().Key("inspector-probe").Label("inspector-probe").
				Style(s.Width(340), s.Height(s.Fill))
		},
	})
	tester := ui.NewTester(layout.Render, 1200, 800)
	tester.SetTitleBar(ui.TitleBar{Left: 66})
	tester.Frame()

	host := layout.SidebarHost()
	if got := host.State(sidebarhost.Trailing); got.Open || got.Reveal != 0 {
		t.Fatalf("the closed inspector = %+v, want closed at zero", got)
	}
	if _, ok := tester.Find("inspector-probe"); ok {
		t.Fatal("the closed inspector left its card behind")
	}

	host.SetOpen(sidebarhost.Trailing, true)
	tester.Frame()
	mid := host.State(sidebarhost.Trailing)
	if !mid.Open || mid.Reveal <= 0 || mid.Reveal >= mid.Width {
		t.Fatalf("opening inspector = %+v, want a reveal strictly inside its width", mid)
	}
	tester.Advance(260 * time.Millisecond)
	tester.Frame()
	settled := host.State(sidebarhost.Trailing)
	if !settled.Open {
		t.Fatal("the inspector did not stay open")
	}
	if math.Abs(float64(settled.Reveal-settled.Width)) > 0.5 {
		t.Fatalf("settled inspector = %+v, want reveal at its width", settled)
	}
	if got, want := layout.Chrome().Geometry().TrailingSidebar.W, settled.Reveal; math.Abs(float64(got-want)) > 0.5 {
		t.Fatalf("layout trailing column = %.1f, host reveal = %.1f", got, want)
	}
	card, ok := tester.Find("inspector-probe")
	if !ok {
		t.Fatal("the open inspector did not compose its card")
	}
	if want := float32(1200) - (appearance.CanvasInset + appearance.FrameInsets().Right); math.Abs(float64(card.X+card.W-want)) > 0.5 {
		t.Fatalf("inspector card ends at %.1f, want the window inset %.1f", card.X+card.W, want)
	}

	host.SetOpen(sidebarhost.Trailing, false)
	tester.Advance(260 * time.Millisecond)
	tester.Frame()
	closed := host.State(sidebarhost.Trailing)
	if closed.Open || closed.Reveal > 0.5 {
		t.Fatalf("closing inspector = %+v, want closed at zero", closed)
	}
	if _, ok := tester.Find("inspector-probe"); ok {
		t.Fatal("the closed inspector left its card behind")
	}
}

// TestTheInspectorHasNoSecondMotion: the layout keeps no motion of its own.
// The trailing sidebar host is the one animated value for the right pane, so
// there is no sheet target/width pair to drift from it.
func TestTheInspectorHasNoSecondMotion(t *testing.T) {
	typ := reflect.TypeOf(Composer{})
	if _, ok := typ.FieldByName("motion"); ok {
		t.Fatal("Composer kept a second motion value beside the sidebar host")
	}
}

// TestToggleHintFollowsTheHostWithoutABodyRebuild: the band's toggle reads the
// host's open flag as a binding. The tooltip turns with the host while the
// sidebar body is not rebuilt (the open transition hands it the same column).
func TestToggleHintFollowsTheHostWithoutABodyRebuild(t *testing.T) {
	panelBuilds := 0
	layout := NewComposer(ComposerPorts{
		Sidebar: testSidebar(true, 248),
		Frame: func() Frame {
			return Frame{
				TabsOutside:         true,
				PanelToggleLabel:    "sidebar",
				PanelToggleHint:     "Show sidebar",
				PanelToggleHintOpen: "Hide sidebar",
				PanelToggleIcon:     chromeBandIcon(),
			}
		},
		RenderTabs: func() {},
		RenderPanel: func(Surface) {
			panelBuilds++
			ui.Box().Label("panel-body").Style(s.Width(s.Fill), s.Height(s.Fill))
		},
		RenderCanvas: func(ui.Rect, MainSurface) {},
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.SetTitleBar(ui.TitleBar{Left: 66})
	tester.Frame()
	tester.Advance(120 * time.Millisecond)
	tester.Frame()
	if panelBuilds != 1 {
		t.Fatalf("the open sidebar built its body %d times", panelBuilds)
	}
	tooltip := func(want, step string) {
		t.Helper()
		if err := tester.Hover("sidebar"); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		tester.Advance(600 * time.Millisecond)
		tester.Frame()
		if !tester.HasText(want) {
			t.Fatalf("%s: tooltip %q missing; texts=%q", step, want, tester.Texts())
		}
	}
	tooltip("Hide sidebar", "open")

	// The host gesture rebuilds the band only: the body stays as it was until
	// the reveal actually hides it, so this frame composes it no anew.
	layout.SidebarHost().SetOpen(sidebarhost.Leading, false)
	tester.Frame()
	if panelBuilds != 1 {
		t.Fatalf("the fold rebuilt the sidebar body %d times", panelBuilds)
	}
	tester.MoveTo(ui.Point{X: 2, Y: 690})
	tester.Frame()
	tester.Advance(600 * time.Millisecond)
	tester.Frame()
	tooltip("Show sidebar", "folded")
	if panelBuilds != 1 {
		t.Fatalf("the folded sidebar rebuilt its body %d times", panelBuilds)
	}
}

// TestSurfacesAreSwitchedOnTheHost: the surface renderer is chosen from the
// host's own value, and a switch is a host call. The layout frame carries no
// second surface for the app to mirror.
func TestSurfacesAreSwitchedOnTheHost(t *testing.T) {
	var surfaces []Surface
	revision := ui.NewSignal(0)
	layout := NewComposer(ComposerPorts{
		Sidebar: testSidebar(true, 248),
		Frame:   func() Frame { return Frame{} },
		RenderPanel: func(surface Surface) {
			surfaces = append(surfaces, surface)
		},
		RenderCanvas: func(ui.Rect, MainSurface) {},
	})
	tester := ui.NewTester(func() {
		ui.Dynamic(func() {
			revision.Get()
			layout.Render()
		})
	}, 800, 600)
	tester.Frame()
	layout.SidebarHost().SetSurface(sidebarhost.Leading, SurfaceOutline)
	// A surface switch is a handler state change in the app, which asks for
	// the frame; the layout itself reads the host at build time.
	revision.Set(1)
	tester.Frame()
	if len(surfaces) < 2 {
		t.Fatalf("the surface renderer ran %d times", len(surfaces))
	}
	if got := surfaces[len(surfaces)-1]; got != SurfaceOutline {
		t.Fatalf("the panel rendered surface %v, want the host's outline", got)
	}
}
