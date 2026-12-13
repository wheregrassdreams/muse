package overlay

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/contract"
)

var testWindow = ui.Rect{X: 0, Y: 0, W: 1000, H: 700}

func checkRect(t *testing.T, got, want ui.Rect) {
	t.Helper()
	if got != want {
		t.Fatalf("rect = %+v, want %+v", got, want)
	}
}

func TestPlaceCentered(t *testing.T) {
	p := contract.Placement{Kind: contract.PlacementCentered}
	checkRect(t, Place(p, ui.Rect{}, testWindow, ui.Size{Width: 300, Height: 200}, nil),
		ui.Rect{X: 350, Y: 250, W: 300, H: 200})

	// A margin insets the safe area but does not move an already fitting
	// centered panel.
	p.Margin = 8
	checkRect(t, Place(p, ui.Rect{}, testWindow, ui.Size{Width: 300, Height: 200}, nil),
		ui.Rect{X: 350, Y: 250, W: 300, H: 200})

	p.Margin = 0
	p.Offset = ui.Point{X: 10, Y: -5}
	checkRect(t, Place(p, ui.Rect{}, testWindow, ui.Size{Width: 300, Height: 200}, nil),
		ui.Rect{X: 360, Y: 245, W: 300, H: 200})
}

func TestPlaceUnknownKindDefaultsToCentered(t *testing.T) {
	p := contract.Placement{Kind: contract.PlacementKind(0)}
	checkRect(t, Place(p, ui.Rect{}, testWindow, ui.Size{Width: 200, Height: 100}, nil),
		ui.Rect{X: 400, Y: 300, W: 200, H: 100})
}

func TestPlaceAnchoredBelowAndAlign(t *testing.T) {
	p := contract.Placement{Kind: contract.PlacementAnchored, Side: contract.SideBelow, Align: contract.AlignStart, Margin: 8}
	anchor := ui.Rect{X: 100, Y: 100, W: 80, H: 30}
	checkRect(t, Place(p, anchor, testWindow, ui.Size{Width: 200, Height: 100}, nil),
		ui.Rect{X: 100, Y: 138, W: 200, H: 100})

	p.Align = contract.AlignCenter
	checkRect(t, Place(p, anchor, testWindow, ui.Size{Width: 200, Height: 100}, nil),
		ui.Rect{X: 40, Y: 138, W: 200, H: 100})

	p.Align = contract.AlignEnd
	anchor = ui.Rect{X: 600, Y: 100, W: 80, H: 30}
	checkRect(t, Place(p, anchor, testWindow, ui.Size{Width: 200, Height: 100}, nil),
		ui.Rect{X: 480, Y: 138, W: 200, H: 100})
}

func TestPlaceAnchoredFlipsVertically(t *testing.T) {
	p := contract.Placement{Kind: contract.PlacementAnchored, Side: contract.SideBelow, Align: contract.AlignStart, Margin: 8}
	anchor := ui.Rect{X: 100, Y: 600, W: 80, H: 30}
	checkRect(t, Place(p, anchor, testWindow, ui.Size{Width: 200, Height: 100}, nil),
		ui.Rect{X: 100, Y: 492, W: 200, H: 100})
}

func TestPlaceAnchoredFlipsHorizontally(t *testing.T) {
	p := contract.Placement{Kind: contract.PlacementAnchored, Side: contract.SideRight, Align: contract.AlignStart, Margin: 8}
	anchor := ui.Rect{X: 900, Y: 100, W: 50, H: 30}
	checkRect(t, Place(p, anchor, testWindow, ui.Size{Width: 200, Height: 100}, nil),
		ui.Rect{X: 692, Y: 100, W: 200, H: 100})
}

func TestPlaceAnchoredShiftsAndClamps(t *testing.T) {
	p := contract.Placement{Kind: contract.PlacementAnchored, Side: contract.SideBelow, Align: contract.AlignStart}
	anchor := ui.Rect{X: 900, Y: 100, W: 50, H: 30}
	checkRect(t, Place(p, anchor, testWindow, ui.Size{Width: 200, Height: 100}, nil),
		ui.Rect{X: 800, Y: 130, W: 200, H: 100})

	p.Margin = 8
	checkRect(t, Place(p, anchor, testWindow, ui.Size{Width: 200, Height: 100}, nil),
		ui.Rect{X: 792, Y: 138, W: 200, H: 100})
}

func TestPlaceAnchoredAppliesOffset(t *testing.T) {
	p := contract.Placement{
		Kind:   contract.PlacementAnchored,
		Side:   contract.SideBelow,
		Align:  contract.AlignStart,
		Margin: 8,
		Offset: ui.Point{X: 10, Y: 5},
	}
	anchor := ui.Rect{X: 100, Y: 100, W: 80, H: 30}
	checkRect(t, Place(p, anchor, testWindow, ui.Size{Width: 200, Height: 100}, nil),
		ui.Rect{X: 110, Y: 143, W: 200, H: 100})
}

func TestPlaceAtPoint(t *testing.T) {
	p := contract.Placement{Kind: contract.PlacementAtPoint, Offset: ui.Point{X: 4, Y: 6}}
	point := ui.Rect{X: 300, Y: 200}
	checkRect(t, Place(p, point, testWindow, ui.Size{Width: 200, Height: 100}, nil),
		ui.Rect{X: 304, Y: 206, W: 200, H: 100})

	// A menu opened near the bottom right corner stays inside the window.
	point = ui.Rect{X: 950, Y: 680}
	checkRect(t, Place(p, point, testWindow, ui.Size{Width: 200, Height: 100}, nil),
		ui.Rect{X: 800, Y: 600, W: 200, H: 100})
}

func TestPlaceWindowEdge(t *testing.T) {
	size := ui.Size{Width: 320, Height: 600}
	p := contract.Placement{Kind: contract.PlacementWindowEdge, Side: contract.SideRight}
	checkRect(t, Place(p, ui.Rect{}, testWindow, size, nil),
		ui.Rect{X: 680, Y: 0, W: 320, H: 700})

	p.Side = contract.SideLeft
	checkRect(t, Place(p, ui.Rect{}, testWindow, size, nil),
		ui.Rect{X: 0, Y: 0, W: 320, H: 700})

	p.Side = contract.SideBelow
	checkRect(t, Place(p, ui.Rect{}, testWindow, size, nil),
		ui.Rect{X: 0, Y: 100, W: 1000, H: 600})

	p.Side = contract.SideAbove
	checkRect(t, Place(p, ui.Rect{}, testWindow, size, nil),
		ui.Rect{X: 0, Y: 0, W: 1000, H: 600})

	p.Side = contract.Side(0) // unknown side takes the right edge
	checkRect(t, Place(p, ui.Rect{}, testWindow, size, nil),
		ui.Rect{X: 680, Y: 0, W: 320, H: 700})

	p.Side = contract.SideRight
	p.Margin = 10
	checkRect(t, Place(p, ui.Rect{}, testWindow, size, nil),
		ui.Rect{X: 670, Y: 10, W: 320, H: 680})
}

func TestPlaceCenteredAvoidsRects(t *testing.T) {
	p := contract.Placement{Kind: contract.PlacementCentered}
	avoid := []ui.Rect{{X: 450, Y: 280, W: 100, H: 60}}
	checkRect(t, Place(p, ui.Rect{}, testWindow, ui.Size{Width: 200, Height: 100}, avoid),
		ui.Rect{X: 400, Y: 340, W: 200, H: 100})
}

func TestPlaceAnchoredAvoidsHitArea(t *testing.T) {
	p := contract.Placement{Kind: contract.PlacementAnchored, Side: contract.SideBelow, Align: contract.AlignStart}
	anchor := ui.Rect{X: 900, Y: 0, W: 80, H: 30}
	avoid := []ui.Rect{{X: 800, Y: 0, W: 200, H: 40}}
	checkRect(t, Place(p, anchor, testWindow, ui.Size{Width: 200, Height: 100}, avoid),
		ui.Rect{X: 800, Y: 40, W: 200, H: 100})
}

func TestPlaceAvoidsChainOfRects(t *testing.T) {
	p := contract.Placement{Kind: contract.PlacementCentered}
	window := ui.Rect{X: 0, Y: 0, W: 600, H: 400}
	avoid := []ui.Rect{
		{X: 150, Y: 120, W: 100, H: 60},
		{X: 200, Y: 180, W: 100, H: 60},
	}
	got := Place(p, ui.Rect{}, window, ui.Size{Width: 200, Height: 100}, avoid)
	checkRect(t, got, ui.Rect{X: 200, Y: 240, W: 200, H: 100})
	for _, a := range avoid {
		if !got.Intersect(a).Empty() {
			t.Fatalf("placed rect %+v intersects avoid %+v", got, a)
		}
	}
}

func TestPlaceAvoidsRingOfRects(t *testing.T) {
	// Every one-axis escape from the preferred slot either leaves the window
	// or lands on another rect. The free slot is diagonally below the panel,
	// which a single-step greedy dodge would miss.
	p := contract.Placement{Kind: contract.PlacementCentered}
	window := ui.Rect{X: 0, Y: 0, W: 600, H: 400}
	avoid := []ui.Rect{
		{X: 150, Y: 120, W: 100, H: 60}, // left
		{X: 200, Y: 250, W: 200, H: 40}, // below
		{X: 400, Y: 150, W: 100, H: 60}, // right
		{X: 200, Y: 80, W: 200, H: 40},  // above
	}
	got := Place(p, ui.Rect{}, window, ui.Size{Width: 200, Height: 100}, avoid)
	checkRect(t, got, ui.Rect{X: 200, Y: 290, W: 200, H: 100})
	for _, a := range avoid {
		if !got.Intersect(a).Empty() {
			t.Fatalf("placed rect %+v intersects avoid %+v", got, a)
		}
	}
}

func TestPlaceAvoidsWhenImpossibleClampsToWindow(t *testing.T) {
	p := contract.Placement{Kind: contract.PlacementCentered}
	window := ui.Rect{X: 0, Y: 0, W: 400, H: 300}
	avoid := []ui.Rect{{X: 0, Y: 0, W: 400, H: 300}}
	checkRect(t, Place(p, ui.Rect{}, window, ui.Size{Width: 100, Height: 100}, avoid),
		ui.Rect{X: 150, Y: 100, W: 100, H: 100})
}

func TestPlaceIgnoresAvoidOutsidePanel(t *testing.T) {
	p := contract.Placement{Kind: contract.PlacementCentered}
	window := ui.Rect{X: 0, Y: 0, W: 600, H: 400}
	avoid := []ui.Rect{{X: 500, Y: 0, W: 100, H: 100}}
	checkRect(t, Place(p, ui.Rect{}, window, ui.Size{Width: 200, Height: 100}, avoid),
		ui.Rect{X: 200, Y: 150, W: 200, H: 100})
}

func TestPlaceNarrowWindowPinsOversizedPanel(t *testing.T) {
	p := contract.Placement{Kind: contract.PlacementAnchored, Side: contract.SideBelow, Align: contract.AlignStart}
	window := ui.Rect{X: 0, Y: 0, W: 200, H: 150}
	anchor := ui.Rect{X: 20, Y: 20, W: 50, H: 20}
	checkRect(t, Place(p, anchor, window, ui.Size{Width: 300, Height: 200}, nil),
		ui.Rect{X: 0, Y: 0, W: 300, H: 200})

	// A panel that fits the window but not the margin stays in the window
	// rather than hanging off the edge; the axis that still has room keeps
	// the margin.
	p.Margin = 20
	checkRect(t, Place(p, anchor, window, ui.Size{Width: 190, Height: 110}, nil),
		ui.Rect{X: 10, Y: 20, W: 190, H: 110})
}

func TestPlaceNormalizesNegativeMarginAndSize(t *testing.T) {
	p := contract.Placement{Kind: contract.PlacementAnchored, Side: contract.SideBelow, Align: contract.AlignStart, Margin: -50}
	anchor := ui.Rect{X: 100, Y: 100, W: 80, H: 30}
	checkRect(t, Place(p, anchor, testWindow, ui.Size{Width: 200, Height: 100}, nil),
		ui.Rect{X: 100, Y: 130, W: 200, H: 100})

	p.Margin = 0
	checkRect(t, Place(p, anchor, testWindow, ui.Size{Width: 200, Height: -10}, nil),
		ui.Rect{X: 100, Y: 130, W: 200, H: 0})
}

func TestAnchorRectNil(t *testing.T) {
	if _, ok := AnchorRect(nil); ok {
		t.Fatal("AnchorRect(nil) reported an anchor")
	}
}
