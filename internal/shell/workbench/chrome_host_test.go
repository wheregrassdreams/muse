package workbench

import (
	"fmt"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/sidebarhost"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// chromeBandIcon is a stand-in mark: the shell only needs a non-nil SVG.
func chromeBandIcon() *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg width="16" height="16" viewBox="0 0 16 16"><path d="M2 8h12"/></svg>`))
}

type chromeBandProbe struct {
	tester *ui.Tester
	host   *WorkbenchHost
}

// newChromeBandProbe composes a window whose strip is in the band, the shipped
// editor arrangement, and hands back the host so the test can read the one
// geometry the band, the toggles and the strip are placed by.
func newChromeBandProbe(t *testing.T, width float32, tabsOutside bool) chromeBandProbe {
	t.Helper()
	host := NewWorkbenchHost(Composition{
		Sidebar: testSidebar(true, 248),
		Frame: func() Frame {
			return Frame{
				Main:                     MainSurface{Kind: Document},
				TabsOutside:              tabsOutside,
				PanelToggleLabel:         "sidebar",
				PanelToggleHint:          "Show/Hide Sidebar",
				PanelToggleIcon:          chromeBandIcon(),
				InspectorTogglePlacement: InspectorToggleTitleBand,
				InspectorToggleLabel:     "Properties panel",
				InspectorToggleHint:      "Show Properties",
				InspectorToggleIcon:      chromeBandIcon(),
			}
		},
		RenderTabs: func() {
			// The strip's content stands at its box's own corner, so the
			// marker measures exactly the rect the host handed the strip.
			ui.Box().Key("strip-marker").Label("strip-marker").Style(s.Width(1), s.Height(1))
		},
		RenderCanvas: func(ui.Rect, MainSurface) {},
	})
	tester := ui.NewTester(host.Render, width, 700)
	tester.SetTitleBar(ui.TitleBar{Left: 66})
	return chromeBandProbe{tester: tester, host: host}
}

// panelState leaves the sidebar open or folded, or in flight between the two.
// The two in-flight states are caught where the control is strictly between its
// homes, so the test measures the travel rather than one arbitrary frame.
func (p chromeBandProbe) panelState(t *testing.T, state string) {
	t.Helper()
	sidebar := p.host.SidebarHost()
	settle := func() {
		p.tester.Advance(300 * time.Millisecond)
		p.tester.Frame()
	}
	toggleX := func() float32 {
		box, ok := p.tester.Find("sidebar")
		if !ok {
			t.Fatal("the panel toggle vanished")
		}
		return box.X
	}
	panelWidth := float32(248)
	openX := panelWidth - panelToggleSize - chromeToggleInset()
	foldedX := p.host.Chrome().Geometry().LeadingSystem.W + chromeToggleInset()
	switch state {
	case "open":
		settle()
	case "folded":
		sidebar.SetOpen(sidebarhost.Leading, false)
		settle()
	case "opening":
		sidebar.SetOpen(sidebarhost.Leading, false)
		settle()
		sidebar.SetOpen(sidebarhost.Leading, true)
		catchMid(t, p.tester, toggleX, foldedX, openX)
	case "folding":
		settle()
		sidebar.SetOpen(sidebarhost.Leading, false)
		catchMid(t, p.tester, toggleX, foldedX, openX)
	default:
		t.Fatalf("unknown panel state %q", state)
	}
}

// catchMid advances the reveal until the drawn toggle is strictly between its
// homes: one frame of a 180 ms motion is already most of the way.
func catchMid(t *testing.T, tester *ui.Tester, toggleX func() float32, lo, hi float32) {
	t.Helper()
	// The toggle reads the host's open flag as a binding, so the gesture
	// invalidates the band: draw the flip's frame before measuring the tree.
	tester.Frame()
	for i := 0; i < 60; i++ {
		// Check the frame already drawn: the first one after the gesture is
		// often the only one with the control off both endpoints.
		if x := toggleX(); x > lo+1 && x < hi-1 {
			return
		}
		tester.Advance(4 * time.Millisecond)
		tester.Frame()
	}
	t.Fatalf("the toggle never travelled between %.0f and %.0f", lo, hi)
}

func rectsOverlap(a, b ui.Rect) bool {
	if a.W <= 0 || a.H <= 0 || b.W <= 0 || b.H <= 0 {
		return false
	}
	return a.Intersect(b).W > 0 && a.Intersect(b).H > 0
}

// TestChromeBandFollowsThePanelAndTheWindow is the hand-off's contract across
// the two things that move the band: the window and the panel. At 600, 900 and
// 1200 DIP, with the sidebar open, folded and moving each way, the toggle and
// the strip are exactly where layout.Output puts them, neither enters a native
// control's clear zone, and both travel between the folded and open homes.
func TestChromeBandFollowsThePanelAndTheWindow(t *testing.T) {
	type sample struct{ toggleX, tabsX float32 }
	states := []string{"open", "folded", "opening", "folding"}
	byWidth := map[float32]map[string]sample{}
	for _, width := range []float32{600, 900, 1200} {
		byWidth[width] = map[string]sample{}
		for _, state := range states {
			t.Run(fmt.Sprintf("%.0f/%s", width, state), func(t *testing.T) {
				probe := newChromeBandProbe(t, width, true)
				probe.tester.Frame()
				probe.panelState(t, state)

				g := probe.host.Chrome().Geometry()
				if g.WindowW != width {
					t.Fatalf("window width = %.0f, want %.0f", g.WindowW, width)
				}
				if !g.TabsVisible {
					t.Fatal("the editor's strip must be docked in the band")
				}
				if got := probe.host.Chrome().TabsRect(); got != g.Tabs {
					t.Fatalf("TabsRect = %+v, layout Tabs = %+v", got, g.Tabs)
				}

				toggle, ok := probe.tester.Find("sidebar")
				if !ok {
					t.Fatal("the panel toggle is missing")
				}
				if toggle.W != panelToggleSize || toggle.H != panelToggleSize {
					t.Fatalf("toggle box = %.0fx%.0f, want %.0fx%.0f", toggle.W, toggle.H, panelToggleSize, panelToggleSize)
				}
				if want := panelToggleSlotX(g); toggle.X != want {
					t.Fatalf("toggle x = %.1f, want layout's %.1f", toggle.X, want)
				}
				for _, zone := range []ui.Rect{g.LeadingSystem, g.TrailingSystem} {
					if rectsOverlap(toggle, zone) {
						t.Fatalf("toggle %+v overlaps the native controls %+v", toggle, zone)
					}
				}
				strip, ok := probe.tester.Find("strip-marker")
				if !ok {
					t.Fatal("the strip did not draw")
				}
				// The host's rects are in band coordinates; the band is seated on
				// the frame's optical correction, so the strip's window y is that
				// one offset below layout's.
				if strip.X != g.Tabs.X || strip.Y != g.Tabs.Y+appearance.FrameInsets().Top {
					t.Fatalf("strip at (%.1f,%.1f), want its box at (%.1f,%.1f)", strip.X, strip.Y, g.Tabs.X, g.Tabs.Y+appearance.FrameInsets().Top)
				}
				if strip.W > g.Tabs.W || strip.H > g.Tabs.H {
					t.Fatalf("strip content %+v does not fit its box %+v", strip, g.Tabs)
				}
				byWidth[width][state] = sample{toggleX: toggle.X, tabsX: g.Tabs.X}
			})
		}
	}
	for _, width := range []float32{600, 900, 1200} {
		open, folded := byWidth[width]["open"], byWidth[width]["folded"]
		if folded.tabsX >= open.tabsX || folded.toggleX >= open.toggleX {
			t.Fatalf("%.0f: the folded band did not move left of the open one: folded %+v, open %+v", width, folded, open)
		}
		for _, moving := range []string{"opening", "folding"} {
			mid := byWidth[width][moving]
			if mid.tabsX <= folded.tabsX || mid.tabsX >= open.tabsX {
				t.Errorf("%.0f/%s: strip x %.1f is not between folded %.1f and open %.1f", width, moving, mid.tabsX, folded.tabsX, open.tabsX)
			}
			if mid.toggleX <= folded.toggleX || mid.toggleX >= open.toggleX {
				t.Errorf("%.0f/%s: toggle x %.1f is not between folded %.1f and open %.1f", width, moving, mid.toggleX, folded.toggleX, open.toggleX)
			}
		}
	}
}

// TestChromeBandBothDocks: with the strip in the band the host owns its rect
// and the renderer receives it; with the strip docked in the page header the
// band contributes the toggles only and the card keeps drawing the strip. One
// toggle per side in both docks.
func TestChromeBandBothDocks(t *testing.T) {
	for _, tc := range []struct {
		name        string
		tabsOutside bool
	}{
		{"band", true},
		{"page-header", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probe := newChromeBandProbe(t, 1000, tc.tabsOutside)
			probe.tester.Frame()
			g := probe.host.Chrome().Geometry()
			strip, ok := probe.tester.Find("strip-marker")
			if !ok {
				t.Fatal("the strip did not draw")
			}
			if tc.tabsOutside {
				if !g.TabsVisible || probe.host.Chrome().TabsRect() != g.Tabs {
					t.Fatalf("band dock: TabsVisible=%v TabsRect=%+v Tabs=%+v", g.TabsVisible, probe.host.Chrome().TabsRect(), g.Tabs)
				}
				if strip.X != g.Tabs.X || strip.Y != g.Tabs.Y+appearance.FrameInsets().Top {
					t.Fatalf("band dock: strip at (%.1f,%.1f), want layout's (%.1f,%.1f)", strip.X, strip.Y, g.Tabs.X, g.Tabs.Y+appearance.FrameInsets().Top)
				}
			} else {
				if g.TabsVisible || probe.host.Chrome().TabsRect() != (ui.Rect{}) {
					t.Fatalf("page-header dock still reports a band strip: visible=%v rect=%+v", g.TabsVisible, probe.host.Chrome().TabsRect())
				}
			}
			// Both toggles are drawn, exactly once each, whatever the dock.
			names := map[string]int{}
			for _, info := range probe.tester.AccessAll() {
				names[info.Name]++
			}
			for _, want := range []string{"sidebar", "Properties panel"} {
				if got := names[want]; got != 1 {
					t.Errorf("dock %q: %d slots for %q, want 1", tc.name, got, want)
				}
			}
		})
	}
}

// TestChromeBandStaysRetainedAtIdle: the band is one retained subtree. With no
// reader moving, a frame invokes no slot and no strip renderer and remakes
// nothing.
func TestChromeBandStaysRetainedAtIdle(t *testing.T) {
	probe := newChromeBandProbe(t, 900, true)
	probe.tester.Frame()
	probe.tester.Advance(300 * time.Millisecond)
	probe.tester.Frame()
	probe.tester.Frame()

	remakes := len(probe.tester.Remakes())
	for i := 0; i < 4; i++ {
		probe.tester.Frame()
	}
	for _, r := range probe.tester.Remakes()[remakes:] {
		if r.Cause == ui.RemakeRead {
			t.Fatalf("an idle band remade the view at %s: %+v", r.At, r)
		}
	}
	// The toggles and the strip are still exactly one band's content.
	if _, ok := probe.tester.Find("sidebar"); !ok {
		t.Fatal("the panel toggle vanished at idle")
	}
	if _, ok := probe.tester.Find("strip-marker"); !ok {
		t.Fatal("the strip vanished at idle")
	}
}

// TestChromeBandTabsRectIsTheLayoutOutput also pins the panel-edge arithmetic
// the slot uses: the folded zone is the app's declared width, and the open one
// is the panel's own edge, so the toggle's two homes are layout's numbers.
func TestChromeBandTabsRectIsTheLayoutOutput(t *testing.T) {
	probe := newChromeBandProbe(t, 900, true)
	probe.tester.Frame()
	open := probe.host.Chrome().Geometry()
	if open.LeadingApp.W != open.ContentLeading-open.LeadingSystem.W {
		t.Fatalf("open leading zone = %.0f, want the panel edge past the lights %.0f", open.LeadingApp.W, open.ContentLeading-open.LeadingSystem.W)
	}
	probe.host.SidebarHost().SetOpen(sidebarhost.Leading, false)
	probe.tester.Advance(300 * time.Millisecond)
	probe.tester.Frame()
	folded := probe.host.Chrome().Geometry()
	if folded.LeadingApp.W != ChromeLeadingAppWidth() {
		t.Fatalf("folded leading zone = %.0f, want the declared %.0f", folded.LeadingApp.W, ChromeLeadingAppWidth())
	}
	if folded.Tabs.X+folded.Tabs.W != folded.WindowW-folded.Trailing {
		t.Fatalf("the strip ends at %.0f, want the window less the trailing inset %.0f", folded.Tabs.X+folded.Tabs.W, folded.WindowW-folded.Trailing)
	}
}
