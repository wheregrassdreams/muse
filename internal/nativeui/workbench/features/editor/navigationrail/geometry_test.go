package navigationrail

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestTheCardSitsOnTheRailColumn: the card is not a neighbour of the rail, it
// is an outgrowth of it. Its right edge must be the rail column's right edge —
// the same edge the teeth are right-aligned to — so no gap can appear in a
// narrow or a wide window. Growing from a strip that is already clipped by the
// page must not push the card off the page either.
func TestTheCardSitsOnTheRailColumn(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height float32
	}{
		{"narrow", 420, 500},
		{"wide", 1400, 900},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bounds := ui.Rect{X: 20, Y: 30, W: tc.width, H: tc.height}
			strip := ui.Rect{
				X: bounds.X + bounds.W - Width - Inset, Y: bounds.Y + Inset,
				W: Width, H: bounds.H - 2*Inset,
			}
			card := PreviewCardRect(bounds, strip, bounds.Y+100)
			if got, want := card.X+card.W, strip.X+strip.W; got != want {
				t.Fatalf("card right edge = %v, want the rail column's right edge %v", got, want)
			}
			if got, want := card.X+card.W, bounds.X+bounds.W-Inset; got != want {
				t.Fatalf("card right edge = %v, want the column's edge %v (Inset in from the page)", got, want)
			}
			if card.W <= 0 || card.X < bounds.X {
				t.Fatalf("card box %+v leaves the page", card)
			}
		})
	}
}
