package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"
	appearance "muse/theme"
)

// rightToggleIcon is a stand-in mark; the real one is tested in the icons
// package. The shell only needs a non-nil SVG to paint.
func rightToggleIcon() *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg width="16" height="16" viewBox="0 0 16 16"><path d="M2 8h12"/></svg>`))
}

func rightToggleFrame(placement InspectorTogglePlacement) Frame {
	return Frame{
		PanelOpen: true, PanelWidth: 248,
		InspectorTogglePlacement: placement,
		InspectorToggleLabel:     "Properties panel",
		InspectorToggleHint:      "Show Properties",
		InspectorToggleIcon:      rightToggleIcon(),
	}
}

// TestInspectorToggleIsTheLeftToggleMirrored pins the shared geometry and ink
// ladder: the right control is not a smaller header button, it is the left
// toggle's 36 DIP box and 18 DIP glyph.
func TestInspectorToggleIsTheLeftToggleMirrored(t *testing.T) {
	if panelToggleSize != 36 || panelToggleRadius != 16 || panelToggleGlyph != 18 {
		t.Fatalf("toggle geometry = %.0f/r%.0f/%.0f, want 36/r16/18", panelToggleSize, panelToggleRadius, panelToggleGlyph)
	}
	if panelTogglePad != 9 {
		t.Fatalf("panelTogglePad = %.0f, want 9", panelTogglePad)
	}
	for _, dark := range []bool{true, false} {
		rest := panelToggleInk(dark, 0)
		lit := panelToggleInk(dark, 1)
		if rest.A < 202 || rest.A > 206 {
			t.Fatalf("dark=%v rest ink alpha = %d, want 80%% (204)", dark, rest.A)
		}
		if lit.A != 255 {
			t.Fatalf("dark=%v hover ink alpha = %d, want 100%% (255)", dark, lit.A)
		}
		if rest == lit {
			t.Fatalf("dark=%v the ink ladder does not move", dark)
		}
	}
}

// TestInspectorToggleSitsOnTheStripTrailingEdge: placement A's box trailing
// edge is the tab strip row's trailing inset, and its top is the same 6 DIP
// the left toggle uses in the 44 DIP band.
func TestInspectorToggleSitsOnTheStripTrailingEdge(t *testing.T) {
	layout := NewLayout(LayoutPorts{
		Frame:         func() Frame { return rightToggleFrame(InspectorToggleTitleBand) },
		InspectorOpen: func() bool { return false },
	})
	const width = 1000
	tester := ui.NewTester(layout.Render, width, 700)
	tester.SetTitleBar(ui.TitleBar{Left: 66})
	tester.Frame()
	tester.Frame()

	toggle, ok := tester.Find("Properties panel")
	if !ok {
		t.Fatal("the title-band inspector toggle is missing")
	}
	if toggle.W != panelToggleSize || toggle.H != panelToggleSize {
		t.Fatalf("toggle box = %.0fx%.0f, want %.0fx%.0f", toggle.W, toggle.H, panelToggleSize, panelToggleSize)
	}
	if got, want := toggle.X+toggle.W, float32(width)-8; got != want {
		t.Fatalf("toggle trailing edge = %.0f, want the strip row's %.0f", got, want)
	}
	if toggle.Y != 6 {
		t.Fatalf("toggle top = %.0f, want the left toggle's 6", toggle.Y)
	}
}

// TestInspectorToggleStaysPutAtThreeWidthsAndBothStates: the control does not
// ride the inspector or the panel; at every width it keeps the same right
// inset whether the sheet is open or closed.
func TestInspectorToggleStaysPutAtThreeWidthsAndBothStates(t *testing.T) {
	for _, width := range []int{900, 1200, 1600} {
		open := false
		layout := NewLayout(LayoutPorts{
			Frame:         func() Frame { return rightToggleFrame(InspectorToggleTitleBand) },
			InspectorOpen: func() bool { return open },
		})
		tester := ui.NewTester(layout.Render, width, 700)
		tester.SetTitleBar(ui.TitleBar{Left: 66})
		for _, state := range []bool{false, true} {
			open = state
			tester.Frame()
			tester.Frame()
			toggle, ok := tester.Find("Properties panel")
			if !ok {
				t.Fatalf("width %d open=%v: toggle missing", width, state)
			}
			if toggle.W != panelToggleSize || toggle.H != panelToggleSize {
				t.Fatalf("width %d open=%v: box = %.0fx%.0f", width, state, toggle.W, toggle.H)
			}
			if got, want := toggle.X+toggle.W, float32(width)-8; got != want {
				t.Fatalf("width %d open=%v: trailing edge = %.0f, want %.0f", width, state, got, want)
			}
			if toggle.Y != 6 {
				t.Fatalf("width %d open=%v: top = %.0f, want 6", width, state, toggle.Y)
			}
		}
	}
}

// TestInspectorToggleOpensAndClosesTheSheet: the control dispatches the one
// action, and its tooltip is the state-bearing half of the pair.
func TestInspectorToggleOpensAndClosesTheSheet(t *testing.T) {
	open := false
	toggles := 0
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame {
			frame := rightToggleFrame(InspectorToggleTitleBand)
			if open {
				frame.InspectorToggleHint = "Hide Properties"
			}
			return frame
		},
		InspectorOpen: func() bool { return open },
		Dispatch: func(action Action) {
			if action.Kind != ToggleInspector {
				t.Fatalf("toggle dispatched %v, want ToggleInspector", action.Kind)
			}
			open = !open
			toggles++
		},
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.SetTitleBar(ui.TitleBar{Left: 66})
	tester.Frame()
	if err := tester.Click("Properties panel"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !open || toggles != 1 {
		t.Fatalf("after first click open=%v toggles=%d, want true/1", open, toggles)
	}
	if err := tester.Click("Properties panel"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if open || toggles != 2 {
		t.Fatalf("after second click open=%v toggles=%d, want false/2", open, toggles)
	}
}

// TestTitleBandToggleReservesTheStripTrailingEdge: placement A is a member of
// the strip's row, not an overlay on its last pill. The row gives up the
// toggle's 36 DIP while the control is there; the header placement leaves the
// strip alone.
func TestTitleBandToggleReservesTheStripTrailingEdge(t *testing.T) {
	const width = 1000
	placement := InspectorToggleTitleBand
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame { return rightToggleFrame(placement) },
		RenderTabs: func(c *ui.Context) {
			ui.Box(c).Label("tabs-right-edge").Absolute().Right(0).Top(0).Width(1).Height(1)
		},
		RenderCanvas:  func(*ui.Context, ui.Rect, PageSurface) {},
		InspectorOpen: func() bool { return false },
	})
	tester := ui.NewTester(layout.Render, width, 700)
	tester.SetTitleBar(ui.TitleBar{Left: 66})
	tester.Frame()
	band, ok := tester.Find("tabs-right-edge")
	if !ok {
		t.Fatal("the tab strip did not draw in the title-band placement")
	}
	placement = InspectorTogglePageHeader
	tester.Frame()
	header, ok := tester.Find("tabs-right-edge")
	if !ok {
		t.Fatal("the tab strip did not draw in the page-header placement")
	}
	// The strip row is inside the card, whose 1 DIP outline sits between the
	// row's padding and the window; the measurement is relative, so the card's
	// outline cancels out of the comparison.
	if got := header.X + header.W - (band.X + band.W); got != panelToggleSize {
		t.Fatalf("the title-band placement reserves %.0f DIP, want %.0f", got, panelToggleSize)
	}
	if header.X+header.W > float32(width) || header.X+header.W < float32(width)-10 {
		t.Fatalf("the strip's trailing edge %.0f is not at the window's right inset", header.X+header.W)
	}
}

// TestInspectorToggleInkIsThePanelInk: the right control and the left control
// read one function, so a future change to the left's ladder cannot leave the
// pair at two weights.
func TestInspectorToggleInkIsThePanelInk(t *testing.T) {
	for _, dark := range []bool{true, false} {
		for _, hover := range []float32{0, 0.5, 1} {
			if got, want := panelToggleInk(dark, hover), appearance.SidebarText(dark).Alpha(0.8).Mix(appearance.SidebarText(dark), hover); got != want {
				t.Fatalf("dark=%v hover=%.1f: right ink %v, want %v", dark, hover, got, want)
			}
		}
	}
}
