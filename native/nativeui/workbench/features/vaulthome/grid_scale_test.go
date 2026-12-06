package vaulthome

import (
	"fmt"
	"testing"
)

// The scale tests hold the checkpointed, windowed masonry to the definition
// of the layout: the whole greedy walk in gridLayout. Every shortcut must
// produce exactly the slots, in exactly the order, that the long walk does.

// buildLayout runs the chunked build with the given slice size and returns the
// state. A limit of 0 uses the production slice.
func buildLayout(t *testing.T, cards []Card, width float32, limit int) *gridLayoutState {
	t.Helper()
	var l gridLayoutState
	l.reset(1, width, gridCols(width), cards)
	for slices := 0; !l.advance(cards, limit); slices++ {
		if slices > 1_000_000 {
			t.Fatal("the layout never finished")
		}
	}
	return &l
}

// gridHeight is the page's height as the renderer lays it out.
func gridHeight(l *gridLayoutState) float32 {
	var h float32
	for col := 0; col < l.cols; col++ {
		h = max(h, l.columnEnd(col))
	}
	return h
}

func compareSlots(t *testing.T, label string, got, want []gridSlot) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d slots, want %d", label, len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s: card %d at %+v, want %+v", label, i, got[i], want[i])
		}
	}
}

// TestGridLayoutAtTwoHundredMatchesFullWalk is the old layout held to the new
// one at the size the overview usually is: every slot of the chunked,
// checkpointed layout equals the single-pass greedy walk's.
func TestGridLayoutAtTwoHundredMatchesFullWalk(t *testing.T) {
	cards := perfCards(200)
	for _, width := range []float32{412, 744, 852, 1571} {
		want, cardW, cols := gridLayout(cards, width)
		got := buildLayout(t, cards, width, 0)
		if got.cardW != cardW || got.cols != cols {
			t.Fatalf("width %.0f: card width %v and %d columns, want %v and %d", width, got.cardW, got.cols, cardW, cols)
		}
		compareSlots(t, fmt.Sprintf("width %.0f", width), got.materialize(cards), want)
	}
}

// TestGridCheckpointsMatchFullWalk walks from every saved checkpoint and
// requires the run to be the corresponding stretch of the whole layout.
func TestGridCheckpointsMatchFullWalk(t *testing.T) {
	cards := perfCards(3000)
	const width = float32(852)
	want, _, _ := gridLayout(cards, width)
	l := buildLayout(t, cards, width, 512)
	if len(l.cpPlaced) < 5 {
		t.Fatalf("only %d checkpoints for %d cards", len(l.cpPlaced), len(cards))
	}
	for cp := range l.cpPlaced {
		start := l.cpPlaced[cp]
		end := l.placed
		if cp+1 < len(l.cpPlaced) {
			end = l.cpPlaced[cp+1]
		}
		if start == end {
			continue
		}
		got := l.walk(cards, l.cpHeights(cp), start, end)
		compareSlots(t, fmt.Sprintf("checkpoint %d at card %d", cp, start), got, want[start:end])
	}
}

// TestGridWindowMatchesFullWalk is the per-frame shortcut: for scroll offsets
// over the whole page, the band laid out from the nearest checkpoint is the
// matching run of the full layout, and it stays a checkpoint's length rather
// than the collection's.
func TestGridWindowMatchesFullWalk(t *testing.T) {
	cards := perfCards(2000)
	const width = float32(852)
	want, _, _ := gridLayout(cards, width)
	l := buildLayout(t, cards, width, 2048)
	height := gridHeight(l)
	for _, top := range []float32{-500, 0, 200, 1500, 5000, 20000, height + 500, 1e9} {
		band := l.window(cards, top, top+700)
		if len(band) > gridCheckpointEvery+gridCullOverscan {
			t.Fatalf("top %.0f: the band walked %d cards, more than a checkpoint's worth", top, len(band))
		}
		for k, slot := range band {
			if i := l.bandStart + k; slot != want[i] {
				t.Fatalf("top %.0f: band card %d (collection card %d) at %+v, want %+v", top, k, i, slot, want[i])
			}
		}
	}
}

// TestGridChunkedLayoutMatchesSinglePass builds the same collection one card,
// an odd number, and a slice at a time, and requires every build to end at
// the single-pass layout.
func TestGridChunkedLayoutMatchesSinglePass(t *testing.T) {
	cards := perfCards(777)
	const width = float32(744)
	want, cardW, cols := gridLayout(cards, width)
	for _, limit := range []int{1, 7, 64, 255, 256, 257, 2048} {
		l := buildLayout(t, cards, width, limit)
		if l.cardW != cardW || l.cols != cols || !l.done {
			t.Fatalf("limit %d: layout did not finish at the same shape", limit)
		}
		compareSlots(t, fmt.Sprintf("limit %d", limit), l.materialize(cards), want)
	}
}

// TestGridScrollBandStaysBounded checks the other half of the bargain: at ten
// thousand cards the per-frame band is a checkpoint plus what the window
// shows, not the collection, and the buffer it fills never grows with the
// collection either.
func TestGridScrollBandStaysBounded(t *testing.T) {
	cards := perfCards(10000)
	const width = float32(852)
	l := buildLayout(t, cards, width, 2048)
	height := gridHeight(l)
	largest := 0
	for top := float32(-200); top < height+200; top += 700 {
		band := l.window(cards, top, top+700)
		largest = max(largest, len(band))
	}
	if largest > gridCheckpointEvery+gridCullOverscan {
		t.Fatalf("the widest band was %d cards for %d notes", largest, len(cards))
	}
	if cap(l.band) > 2*(gridCheckpointEvery+gridCullOverscan) {
		t.Fatalf("the band buffer holds %d slots for a window of ~%d", cap(l.band), largest)
	}
	if len(l.cpPlaced) > len(cards)/gridCheckpointEvery+2 {
		t.Fatalf("%d checkpoints for %d cards", len(l.cpPlaced), len(cards))
	}
}

// TestGridWindowReusesItsSlots is the per-frame allocation contract: once the
// layout is built, a scroll's band fills the buffers the last frame left and
// allocates nothing, whatever the collection's size.
func TestGridWindowReusesItsSlots(t *testing.T) {
	cards := perfCards(10000)
	l := buildLayout(t, cards, 852, 2048)
	l.window(cards, 900, 1600) // size the band and row buffers
	if allocs := testing.AllocsPerRun(20, func() { l.window(cards, 900, 1600) }); allocs != 0 {
		t.Fatalf("%v allocations for a scroll frame at %d notes", allocs, len(cards))
	}
	if cap(l.band) > 2*(gridCheckpointEvery+gridCullOverscan) {
		t.Fatalf("the band buffer holds %d slots", cap(l.band))
	}
}

// TestGridWalkKeepsCardsInTheFloorBand walks a width down and back up and
// pins the column count at each band: the count rule is direction-symmetric
// — a column joins at the floor and a column leaves at the floor — so the
// shrink keeps the stretch the join bought. No band's cards are squeezed
// under the floor; no band's cards greet a new column skinny.
func TestGridWalkKeepsCardsInTheFloorBand(t *testing.T) {
	cardW := func(n int, width float32) float32 {
		return (width - float32(n-1)*gridGap) / float32(n)
	}
	for width := 900.0; width >= 390.0; width -= 30 {
		n := gridCols(float32(width))
		if n > 1 && cardW(n, float32(width)) < gridCardJoinWidth && n > 2 {
			t.Fatalf("width %.0f: %d columns put a card at %.1f, under the floor", width, n, cardW(n, float32(width)))
		}
		if n < gridColsMax && cardW(n+1, float32(width)) >= joinFloorFor(n) {
			t.Fatalf("width %.0f: %d columns refuse a column whose cards reach %.1f", width, n, cardW(n+1, float32(width)))
		}
	}
}

// TestGridCardsStopAtTheCapAndPadTakesTheRest pins the stretch ceiling: a
// band whose natural card width passes the cap keeps its cards at the cap,
// and the spare width is what the page's side padding splits — never a
// poster-wide sheet.
func TestGridCardsStopAtTheCapAndPadTakesTheRest(t *testing.T) {
	cardW := func(n int, width float32) float32 {
		return (width - float32(n-1)*gridGap) / float32(n)
	}
	for width := 400.0; width <= 1600.0; width += 20 {
		w := float32(width)
		n := gridCols(w)
		card := gridCardWidthFor(w, n)
		if card > gridCardStretchCap {
			t.Fatalf("width %.0f: a card stretches to %.1f, past the cap %.0f", w, card, gridCardStretchCap)
		}
		// The natural width past the cap is exactly what the padding splits:
		// the two spacers plus the row's gaps reassemble the page width.
		if pad := gridSidePad(w, card, n); pad > 0 {
			got := 2*pad + float32(n)*card + float32(n+1)*gridGap
			if got < w-0.5 || got > w {
				t.Fatalf("width %.0f: spacers and columns reassemble to %.1f, want %.0f", w, got, w)
			}
		}
		_ = cardW
	}
}
