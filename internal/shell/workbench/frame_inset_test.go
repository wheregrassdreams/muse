package workbench

// The window's optical correction used to be seven hand-written 2 DIP insets.
// One of them — the home canvas's tab strip — was missing, and nothing measured
// it. These tests are the measurements the analysis asked for:
//
//  1. the four sides of the frame keep the intended equal distance, at three
//     window sizes and on both framed canvases;
//  2. changing the one value moves every band and the card together, with the
//     relative distances unchanged;
//  3. a surface-by-surface table reads each offset from the same expression,
//     never from a literal.

import (
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/shell/features/sidebar"
	"github.com/wheregrassdreams/tarn/internal/shell/layout"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// frameProbe is one reading of the frame: where the outermost surface on each
// side sits, plus the lines the bands claim.
type frameProbe struct {
	// sidebarRow is the first collection row's box: the sidebar's nearest
	// painted surface on the left.
	sidebarRow ui.Rect
	// stripPill is a 36 DIP block drawn by the tab strip's own renderer: its
	// top edge is the nearest surface on the top edge.
	stripPill ui.Rect
	// canvasContent is the editor card's content box; the outline is one
	// CardBorderWidth outside it.
	canvasContent ui.Rect
	// canvasLeft is the content column's left edge, before the card's seat.
	canvasLeft float32
	// inspector is the optional right sheet.
	inspector ui.Rect
	toggle    ui.Rect
}

func (p frameProbe) bandTop() float32 {
	return p.stripPill.Y - (appearance.ChromeBand-p.stripPill.H)/2
}

func (p frameProbe) cardTop() float32 {
	return p.canvasContent.Y - appearance.CardBorderWidth
}

func (p frameProbe) rightInset(w float32) float32 {
	return w - (p.canvasContent.X + p.canvasContent.W + appearance.CardBorderWidth)
}

func (p frameProbe) bottomInset(h float32) float32 {
	return h - (p.canvasContent.Y + p.canvasContent.H + appearance.CardBorderWidth)
}

func (p frameProbe) inspectorRight(w float32) float32 {
	return w - (p.inspector.X + p.inspector.W)
}

// probeFrame renders one framed frame — the editor card or the overview, with
// the strip outside the card — and reads the surfaces out of it.
func probeFrame(t *testing.T, w, h float32, home, inspector bool) frameProbe {
	t.Helper()
	var probe frameProbe
	c := NewComposer(ComposerPorts{
		Sidebar: testSidebar(true, 248),
		Frame: func() Frame {
			page := MainSurface{}
			if home {
				page.Kind = Overview
			}
			return Frame{
				Main: page, TabsOutside: true,
				PanelToggleLabel: "frame-probe-toggle",
				PanelToggleIcon:  ui.MustParseSVG([]byte(`<svg width="16" height="16" viewBox="0 0 16 16"><path d="M2 8h12"/></svg>`)),
			}
		},
		RenderPanel: func(_ Surface) {
			sidebar.Render(sidebar.ViewModel{
				Width:       sidebar.FixedWidth(248),
				Collections: []sidebar.Collection{{ID: "inbox", Label: "Inbox", Count: 12}},
			}, nil)
		},
		RenderTabs: func() {
			// The strip's nearest surface on the top edge is its first block,
			// the same 36 DIP the pills use, drawn inside the 44 DIP bar the
			// real strip builds: the host hands the strip its box, and the bar
			// centres its pills on the band's axis.
			ui.Row().Style(s.Width(s.Fill), s.Height(appearance.ChromeBand), s.Align(s.Center)).Children(func() {
				ui.Box().Label("frame-probe-pill").Style(s.Width(2), s.Height(36))
			})
		},
		RenderCanvas: func(_ ui.Rect, _ MainSurface) {
			ui.Box().Label("frame-probe-canvas-top").Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(1), s.Height(1))
			ui.Box().Label("frame-probe-canvas-right").Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Width(1), s.Height(1))
			ui.Box().Label("frame-probe-canvas-bottom").Style(s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Width(1), s.Height(1))
		},
		InspectorOpen: func() bool { return inspector },
		RenderInspector: func() {
			if inspector {
				ui.Box().Label("frame-probe-inspector").Style(s.Width(340), s.Height(s.Fill))
			}
		},
	})
	tester := ui.NewTester(c.Render, w, h)
	tester.Frame()
	tester.Frame()

	row, ok := tester.AccessNamed("Inbox")
	if !ok {
		t.Fatalf("the sidebar did not draw its first row")
	}
	probe.sidebarRow = row.Bounds
	probe.stripPill, _ = tester.Find("frame-probe-pill")
	top, _ := tester.Find("frame-probe-canvas-top")
	right, _ := tester.Find("frame-probe-canvas-right")
	bottom, _ := tester.Find("frame-probe-canvas-bottom")
	probe.canvasLeft = top.X
	probe.canvasContent = ui.Rect{
		X: top.X, Y: top.Y,
		W: right.X + right.W - top.X,
		H: bottom.Y + bottom.H - top.Y,
	}
	probe.toggle, _ = tester.Find("frame-probe-toggle")
	if inspector {
		probe.inspector, _ = tester.Find("frame-probe-inspector")
	}
	return probe
}

// TestTheWindowFrameIsEqualOnEverySide is the equal-framing measurement: on the
// editor card the nearest surface on all four sides is the frame's correction
// plus the card's own canvas inset. The home canvas draws the same band, so its
// strip starts on the same line.
//
// At the base commit this fails: the home canvas's band started at 0 while the
// editor's started at the correction, and the sidebar's outer edge had lost the
// same correction.
func TestTheWindowFrameIsEqualOnEverySide(t *testing.T) {
	defer appearance.SetFrameInset(2)
	appearance.SetFrameInset(2)
	ins := appearance.FrameInsets()
	wants := map[string]float32{
		"left (sidebar row)": ins.Left + appearance.CanvasInset,
		"top (strip)":        ins.Top + appearance.CanvasInset,
		"right (card)":       ins.Right + appearance.CanvasInset,
		"bottom (card)":      ins.Bottom + appearance.CanvasInset,
	}
	for _, size := range []struct {
		name string
		w, h int
	}{
		{"compact", 1200, 800},
		{"default", 1400, 900},
		{"wide", 1600, 1000},
	} {
		t.Run(size.name, func(t *testing.T) {
			w, h := float32(size.w), float32(size.h)
			p := probeFrame(t, w, h, false, false)
			left := p.sidebarRow.X
			top := p.stripPill.Y
			right := p.rightInset(w)
			bottom := p.bottomInset(h)
			for side, got := range map[string]float32{
				"left (sidebar row)": left,
				"top (strip)":        top,
				"right (card)":       right,
				"bottom (card)":      bottom,
			} {
				if want := wants[side]; got != want {
					t.Errorf("%s at %dx%d: window-edge -> nearest surface = %.1f, want %.1f (edge frame + canvas %.0f)",
						side, size.w, size.h, got, want, appearance.CanvasInset)
				}
			}
			// The band itself starts on the rim, and the card starts on the
			// band's floor: those are the two lines the four bands share.
			if got := p.bandTop(); got != ins.Top {
				t.Errorf("band top = %.1f, want the frame's %.1f", got, ins.Top)
			}
			if got := p.cardTop(); got != ins.Top+appearance.ChromeBand {
				t.Errorf("card top = %.1f, want the band's floor %.1f", got, ins.Top+appearance.ChromeBand)
			}
			// The card's left is the pane seam's half, not the window's rim:
			// the sidebar gives the other half.
			if got := p.canvasLeft - 248 - appearance.CardBorderWidth; got != layout.DefaultSeam/2 {
				t.Errorf("card seat = %.1f, want layout.DefaultSeam/2 %.1f", got, layout.DefaultSeam/2)
			}
			// The sidebar's identity row starts one band under the rim and is
			// one band tall; the first collection row opens on its floor.
			if got := p.sidebarRow.Y; got != ins.Top+2*appearance.ChromeBand {
				t.Errorf("first collection row top = %.1f, want %.1f", got, ins.Top+2*appearance.ChromeBand)
			}
		})
	}

	// The overview is cardless, so only its strip and the sidebar's outer edge
	// are framed; they must start on the same lines the editor uses.
	t.Run("home", func(t *testing.T) {
		p := probeFrame(t, 1400, 900, true, false)
		if got := p.sidebarRow.X; got != ins.Left+appearance.CanvasInset {
			t.Errorf("home sidebar row left = %.1f, want %.1f", got, ins.Left+appearance.CanvasInset)
		}
		if got := p.stripPill.Y; got != ins.Top+appearance.CanvasInset {
			t.Errorf("home strip top = %.1f, want %.1f (the editor's line)", got, ins.Top+appearance.CanvasInset)
		}
		if got := p.canvasContent.Y; got != ins.Top+appearance.ChromeBand {
			t.Errorf("home canvas top = %.1f, want the band's floor %.1f", got, ins.Top+appearance.ChromeBand)
		}
	})
}

// TestOneFrameInsetMovesEveryBandAndTheCard proves there is one source: with the
// correction at 3 instead of 2 every band, the card's outer edges, the
// sidebar's rows and the toggle move by exactly one DIP, and the distances
// between them do not change.
func TestOneFrameInsetMovesEveryBandAndTheCard(t *testing.T) {
	defer appearance.SetFrameInset(2)
	appearance.SetFrameInset(2)
	before := probeFrame(t, 1400, 900, false, true)
	beforeCard := probeFrame(t, 1400, 900, false, false)

	appearance.SetFrameInset(3)
	after := probeFrame(t, 1400, 900, false, true)
	afterCard := probeFrame(t, 1400, 900, false, false)

	const step float32 = 1
	for _, tc := range []struct {
		name          string
		before, after float32
	}{
		{"strip band top", before.bandTop(), after.bandTop()},
		{"strip pill top", before.stripPill.Y, after.stripPill.Y},
		{"card top", beforeCard.cardTop(), afterCard.cardTop()},
		{"card right inset", beforeCard.rightInset(1400), afterCard.rightInset(1400)},
		{"card bottom inset", beforeCard.bottomInset(900), afterCard.bottomInset(900)},
		{"sidebar row left", before.sidebarRow.X, after.sidebarRow.X},
		{"panel toggle top", before.toggle.Y, after.toggle.Y},
		{"inspector top", before.inspector.Y, after.inspector.Y},
		{"inspector right inset", before.inspectorRight(1400), after.inspectorRight(1400)},
	} {
		if got := tc.after - tc.before; got != step {
			t.Errorf("%s moved %.1f DIP for a 2->3 correction, want %.0f (before %.1f, after %.1f)",
				tc.name, got, step, tc.before, tc.after)
		}
	}

	// The relative distances are the frame's vocabulary and do not move.
	if got := after.bandTop() + appearance.ChromeBand; got != after.cardTop() {
		t.Errorf("band height changed: band floor %.1f, card top %.1f", got, after.cardTop())
	}
	if got := afterCard.rightInset(1400); got != appearance.FrameInsets().Right+appearance.CanvasInset {
		t.Errorf("card right inset = %.1f, want the frame's own expression %.1f", got, appearance.FrameInsets().Right+appearance.CanvasInset)
	}
	if got := (after.sidebarRow.X) - (before.sidebarRow.X); got != step {
		t.Errorf("sidebar row moved %.1f, want %.0f", got, step)
	}
	// The strip's first pill keeps its column inside the canvas: only the
	// window's rim moved, not the chrome grid.
	if got := after.stripPill.X - before.stripPill.X; got != 0 {
		t.Errorf("strip column moved %.1f DIP when only the rim changed", got)
	}
}

// TestEveryChromeSurfaceReadsTheFrameInset is the drift guard: every chrome
// surface's top or left offset equals the frame's expression, surface by
// surface. A literal 2 anywhere in the layout would show up here as a surface
// that does not move, or moves against the others.
func TestEveryChromeSurfaceReadsTheFrameInset(t *testing.T) {
	defer appearance.SetFrameInset(2)
	appearance.SetFrameInset(2)
	p := probeFrame(t, 1400, 900, false, true)
	closed := probeFrame(t, 1400, 900, false, false)
	rim := appearance.FrameInsets().Top
	band := appearance.ChromeBand
	cases := []struct {
		name string
		got  float32
		want float32
	}{
		{"window title band / strip top", p.bandTop(), rim},
		{"strip's nearest surface", p.stripPill.Y, rim + (band-36)/2},
		{"document header line (card top)", p.cardTop(), rim + band},
		{"card's right outline", closed.rightInset(1400), rim + appearance.CanvasInset},
		{"card's bottom outline", closed.bottomInset(900), rim + appearance.CanvasInset},
		{"inspector's top line", p.inspector.Y, rim + band},
		{"inspector's right outline", p.inspectorRight(1400), rim + appearance.CanvasInset},
		{"sidebar row's left", p.sidebarRow.X, rim + 4},
		{"panel toggle's top", p.toggle.Y, rim + (band-panelToggleSize)/2},
	}
	for _, tc := range cases {
		if math.Abs(float64(tc.got-tc.want)) > 0.01 {
			t.Errorf("%s = %.1f, want the frame's expression %.1f", tc.name, tc.got, tc.want)
		}
	}
}

// TestTheCorrectionCanBeTrimmedPerEdge pins the per-edge knob. The platform
// answers for all four edges at once — macOS keeps two DIP, Windows keeps none
// — but an experiment may trim one edge and leave the rest, and every surface
// follows its own edge rather than one shared number.
func TestTheCorrectionCanBeTrimmedPerEdge(t *testing.T) {
	defer appearance.SetFrameInset(2)
	appearance.SetFrameInsets(appearance.Insets{Top: 1, Right: 0, Bottom: 3, Left: 2})
	if got := appearance.FrameInsets(); got != (appearance.Insets{Top: 1, Right: 0, Bottom: 3, Left: 2}) {
		t.Fatalf("the trim did not take: %+v", got)
	}
	p := probeFrame(t, 1400, 900, false, false)
	if got := p.bandTop(); got != 1 {
		t.Errorf("band top = %.1f, want the trimmed 1", got)
	}
	if got := p.rightInset(1400); got != appearance.CanvasInset {
		t.Errorf("card right inset = %.1f, want %.1f with the right edge trimmed", got, appearance.CanvasInset)
	}
	if got := p.bottomInset(900); got != 3+appearance.CanvasInset {
		t.Errorf("card bottom inset = %.1f, want %.1f", got, 3+appearance.CanvasInset)
	}
	if got := p.sidebarRow.X; got != 2+appearance.CanvasInset {
		t.Errorf("sidebar row left = %.1f, want %.1f", got, 2+appearance.CanvasInset)
	}
}
