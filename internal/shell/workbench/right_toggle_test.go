package workbench

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// rightToggleIcon is a stand-in mark; the real one is tested in the icons
// package. The shell only needs a non-nil SVG to paint.
func rightToggleIcon() *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg width="16" height="16" viewBox="0 0 16 16"><path d="M2 8h12"/></svg>`))
}

func rightToggleFrame(placement InspectorTogglePlacement) Frame {
	return Frame{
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
		rest := appearance.ControlInk(dark, 0)
		lit := appearance.ControlInk(dark, 1)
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
	layout := NewComposer(ComposerPorts{
		Sidebar:       testSidebar(true, 248),
		Frame:         func() Frame { return rightToggleFrame(InspectorToggleTitleBand) },
		InspectorOpen: func() bool { return false },
	})
	const width = 1000
	tester := ui.NewTester(layout.Render, float32(width), 700)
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
		layout := NewComposer(ComposerPorts{
			Sidebar:       testSidebar(true, 248),
			Frame:         func() Frame { return rightToggleFrame(InspectorToggleTitleBand) },
			InspectorOpen: func() bool { return open },
		})
		tester := ui.NewTester(layout.Render, float32(width), 700)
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
	layout := NewComposer(ComposerPorts{
		Sidebar: testSidebar(true, 248),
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
//
// The marker measures the row's *inner* (content) trailing edge, not its outer
// box. An absolute child is placed in its parent's padding box, so a marker
// put straight into the row lands on the same outer edge in both placements
// and cannot see the reserve. The fill box below is the row's content area;
// the absolute marker inside it therefore lands on the content edge the pills
// are actually laid out against.
func TestTitleBandToggleReservesTheStripTrailingEdge(t *testing.T) {
	const width = 1000
	measure := func(placement InspectorTogglePlacement) float32 {
		l := NewComposer(ComposerPorts{
			Sidebar: testSidebar(true, 248),
			Frame:   func() Frame { return rightToggleFrame(placement) },
			RenderTabs: func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(1)).Children(func() {
					ui.Box().Label("tabs-content-right").Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Width(1), s.Height(1))
				})
			},
			RenderCanvas:  func(ui.Rect, MainSurface) {},
			InspectorOpen: func() bool { return false },
		})
		tester := ui.NewTester(l.Render, width, 700)
		tester.SetTitleBar(ui.TitleBar{Left: 66})
		tester.Frame()
		edge, ok := tester.Find("tabs-content-right")
		if !ok {
			t.Fatal("the tab strip did not draw")
		}
		return edge.X + edge.W
	}
	// The app declares its band slots when it composes the window, so each
	// placement gets its own layout: the header placement has no band control
	// and reserves none.
	reserved := measure(InspectorToggleTitleBand)
	plain := measure(InspectorToggleMainHeader)
	if got, want := plain-reserved, ChromeTrailingAppWidth(InspectorToggleTitleBand); got != want {
		t.Fatalf("the title-band placement reserves %.0f DIP, want the declared %.0f", got, want)
	}
	// The header placement keeps layout's own trailing edge: the window less
	// the card's outer insets and the row's own frame correction, with no band
	// slot reserved.
	want := float32(width) - (appearance.FrameInsets().Right + appearance.CanvasInset + appearance.CardBorderWidth)
	if plain != want {
		t.Fatalf("the strip's content edge = %.0f, want %.0f", plain, want)
	}
}

// TestInspectorSheetTravelsAndCarriesTheReserve pins the sheet's open/close
// motion and the one fact the reserve exists for: the strip's trailing edge
// slides with the sheet's own animated width, never snapping when the state
// flips. The card travels strictly between its homes mid-flight and lands on
// its open column exactly; closing takes the column away again.
func TestInspectorSheetTravelsAndCarriesTheReserve(t *testing.T) {
	const width = 1000
	open := ui.NewSignal(false)
	layout := NewComposer(ComposerPorts{
		Sidebar:       testSidebar(true, 248),
		Frame:         func() Frame { return rightToggleFrame(InspectorToggleTitleBand) },
		InspectorOpen: open.Get,
		RenderCanvas:  func(ui.Rect, MainSurface) {},
		RenderTabs: func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(1)).Children(func() {
				ui.Box().Label("tabs-content-right").Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Width(1), s.Height(1))
			})
		},
		RenderInspector: func() {
			if !open.Peek() {
				return
			}
			ui.Box().Label("inspector-card").Style(s.Width(340), s.Height(s.Fill))
		},
	})
	tester := ui.NewTester(layout.Render, float32(width), 700)
	tester.SetTitleBar(ui.TitleBar{Left: 66})
	stripEdge := func() (float32, bool) {
		edge, ok := tester.Find("tabs-content-right")
		return edge.X + edge.W, ok
	}
	tester.Frame()
	closedEdge, ok := stripEdge()
	if !ok {
		t.Fatal("the closed strip did not draw")
	}
	if _, ok := tester.Find("inspector-card"); ok {
		t.Fatal("the closed sheet left a card behind")
	}

	// Open: one frame turns the state, the clock then moves, and mid-flight
	// both the card and the strip's edge are strictly between their homes.
	open.Set(true)
	tester.Frame()
	tester.Advance(60 * time.Millisecond)
	card, ok := tester.Find("inspector-card")
	if !ok {
		t.Fatal("the opening sheet drew no card")
	}
	midEdge, ok := stripEdge()
	if !ok {
		t.Fatal("the opening strip did not draw")
	}
	tester.Advance(220 * time.Millisecond)
	card, ok = tester.Find("inspector-card")
	if !ok {
		t.Fatal("the opened sheet lost its card")
	}
	openEdge, _ := stripEdge()
	// The card rests on the sheet's open column: the window's own inset is
	// outside it, exactly the seam test's settled geometry.
	want := float32(width) - (appearance.CanvasInset + appearance.FrameInsets().Right)
	if card.X+card.W != want {
		t.Fatalf("the opened card rests at %.1f..%.1f, want its right edge on %.1f", card.X, card.X+card.W, want)
	}
	if openEdge >= closedEdge {
		t.Fatalf("the open strip edge %.1f does not sit left of the closed one %.1f", openEdge, closedEdge)
	}

	if midEdge <= openEdge || midEdge >= closedEdge {
		t.Fatalf("mid-flight strip edge %.1f is not strictly between %.1f and %.1f", midEdge, openEdge, closedEdge)
	}

	// Close: the same path the other way, then the sheet is gone and the
	// reserve is the closed one's again.
	open.Set(false)
	tester.Frame()
	tester.Advance(220 * time.Millisecond)
	if _, ok := tester.Find("inspector-card"); ok {
		t.Fatal("the closed sheet left its card behind")
	}
	edge, ok := stripEdge()
	if !ok || edge != closedEdge {
		t.Fatalf("the closed strip edge = %.1f (ok %v), want the closed %.1f", edge, ok, closedEdge)
	}
}

// TestTheSheetStartsOnTheBandFloor pins the symmetric structure: the inspector
// is a content sibling under the band, not a full-height column that declares
// the band as its own content. Its card starts on the band's floor, and the
// strip keeps the window's whole width above it — the band is chrome there,
// which is what keeps the top-right draggable.
func TestTheSheetStartsOnTheBandFloor(t *testing.T) {
	const width = 1000
	open := ui.NewSignal(true)
	frame := rightToggleFrame(InspectorToggleMainHeader)
	frame.TabsOutside = true
	layout := NewComposer(ComposerPorts{
		Sidebar:       testSidebar(true, 248),
		Frame:         func() Frame { return frame },
		InspectorOpen: open.Get,
		RenderCanvas:  func(ui.Rect, MainSurface) {},
		RenderTabs: func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(1)).Children(func() {
				ui.Box().Label("tabs-content-right").Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Width(1), s.Height(1))
			})
		},
		RenderInspector: func() {
			if !open.Peek() {
				return
			}
			ui.Box().Label("inspector-card").Style(s.Width(340), s.Height(s.Fill))
		},
	})
	tester := ui.NewTester(layout.Render, float32(width), 700)
	tester.SetTitleBar(ui.TitleBar{Left: 66})
	tester.Frame()
	tester.Advance(260 * time.Millisecond)
	card, ok := tester.Find("inspector-card")
	if !ok {
		t.Fatal("the sheet drew no card")
	}
	band := appearance.FrameInsets().Top + appearance.ChromeBand
	if card.Y != band {
		t.Fatalf("the sheet's card starts at y=%.1f, want the band's floor %.1f", card.Y, band)
	}
	edge, ok := tester.Find("tabs-content-right")
	if !ok {
		t.Fatal("the strip did not draw")
	}
	// The sheet sits under the band, so it does not narrow the strip: the
	// strip's box is layout's Tabs rect, which stops at the window's one
	// trailing inset.
	want := float32(width) - layout.Chrome().Geometry().Trailing
	if right := edge.X + edge.W; right != want {
		t.Fatalf("the strip ends at %.1f, want the window's trailing edge %.1f: the band spans the sheet", right, want)
	}
}

// TestTheSheetIsDrawnInEveryCanvasStyle is the guard the symmetric move needs:
// the inspector is content under the band, so every chrome mode composes it.
// The flat sheet with tabs on the paper is the quiet one — its column is the
// paper itself, not a band row — and a mode that forgot the sheet lost the
// pane silently before this.
func TestTheSheetIsDrawnInEveryCanvasStyle(t *testing.T) {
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
			open := true
			layout := NewComposer(ComposerPorts{
				Sidebar: testSidebar(true, 248),
				Frame: func() Frame {
					return Frame{TabsOutside: tc.outside, Main: MainSurface{Flat: tc.flat}}
				},
				InspectorOpen: func() bool { return open },
				RenderCanvas:  func(ui.Rect, MainSurface) {},
				RenderInspector: func() {
					ui.Box().Label("inspector-card").Style(s.Width(340), s.Height(s.Fill))
				},
			})
			tester := ui.NewTester(layout.Render, 1000, 700)
			tester.Frame()
			tester.Advance(260 * time.Millisecond)
			if _, ok := tester.Find("inspector-card"); !ok {
				t.Fatal("the sheet did not compose in this style")
			}
		})
	}
}
