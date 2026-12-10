package vaulthome

import (
	"fmt"
	"testing"
	"time"
)

// TestGridReflowSlides checks that a card whose place changes is on its way
// for the duration, that a change mid-slide carries on from where it shows
// rather than jumping, and that it settles.
func TestGridReflowSlides(t *testing.T) {
	var s GridState
	t0 := time.Unix(0, 0)
	if _, _, moving := s.place("a.md", 0, 0, t0); moving {
		t.Fatal("a card at its first place is not on its way")
	}
	dx, dy, moving := s.place("a.md", 200, 100, t0.Add(time.Millisecond))
	if !moving || dx != -200 || dy != -100 {
		t.Fatalf("start of the slide = %v,%v moving=%v, want -200,-100 true", dx, dy, moving)
	}
	dx2, _, moving2 := s.place("a.md", 200, 100, t0.Add(120*time.Millisecond))
	if !moving2 {
		t.Fatal("the card settled in half the duration")
	}
	if dx2 <= -200 || dx2 >= 0 {
		t.Fatalf("halfway distance = %v, want between -200 and 0", dx2)
	}
	// The column changes again mid-slide: the card must carry on from where
	// it shows, so its place moves by what ten milliseconds take, not to the
	// new target at once.
	before := s.pos["a.md"]
	if _, _, moving3 := s.place("a.md", 0, 0, t0.Add(130*time.Millisecond)); !moving3 {
		t.Fatal("a retargeted card is not on its way")
	}
	after := s.pos["a.md"]
	if d := abs32(after.x - before.x); d > 40 {
		t.Fatalf("retarget jumped %v DIPs, from %v to %v", d, before.x, after.x)
	}
	dx4, dy4, moving4 := s.place("a.md", 0, 0, t0.Add(400*time.Millisecond))
	if moving4 || dx4 != 0 || dy4 != 0 {
		t.Fatalf("settled = %v,%v moving=%v, want 0,0 false", dx4, dy4, moving4)
	}
}

// TestGridTakesAWidthOnlyAfterItSettles pins the resize policy: the columns
// keep the width they have while the window's edge is still moving, and take
// the measured one in a single step once it has been quiet.
func TestGridTakesAWidthOnlyAfterItSettles(t *testing.T) {
	var g GridState
	start := time.Now()
	if w := g.settleWidth(900, start); w != 900 {
		t.Fatalf("the first width was not taken: %v", w)
	}
	// A drag crosses a width every frame; none of them moves the grid.
	moving := start
	for i := 0; i < 8; i++ {
		moving = moving.Add(16 * time.Millisecond)
		if w := g.settleWidth(880-float32(i)*10, moving); w != 900 {
			t.Fatalf("the grid followed a moving width at %d: %v", i, w)
		}
	}
	// The last one is taken once it has been quiet for the settle.
	if w := g.settleWidth(810, moving.Add(gridResizeSettle-time.Millisecond)); w != 900 {
		t.Fatalf("the grid took a width before it settled: %v", w)
	}
	if w := g.settleWidth(810, moving.Add(gridResizeSettle+time.Millisecond)); w != 810 {
		t.Fatalf("the grid did not take the settled width: %v", w)
	}
	// And a width it already has is not a change.
	if w := g.settleWidth(810, moving.Add(time.Second)); w != 810 {
		t.Fatalf("a settled grid moved off its own width: %v", w)
	}
}

// TestGridCardsKeepTheirRooms: the room the masonry reserves is the room the
// card occupies, so a column's cards stack with exactly the grid's gap
// between them and no two cards share a pixel. A card whose paper laid out
// taller than its slot — the bug, 402.4 reserved where the card lays out
// 446.4 — would draw over the card below it, so the slot is held against the
// paper the card really paints, not only the estimate it came from.
func TestGridCardsKeepTheirRooms(t *testing.T) {
	paragraphs := []int{11, 1, 4, 2, 7, 1, 3, 9, 1, 6, 2, 11}
	cards := make([]Card, len(paragraphs))
	for i, n := range paragraphs {
		cards[i] = Card{
			Path:  fmt.Sprintf("note-%02d.md", i),
			Title: fmt.Sprintf("Note %d", i),
			Doc:   eyebrowNote(n),
		}
	}
	for _, width := range []float32{330, 744, 1200} {
		slots, cardW, cols := gridLayout(cards, width)
		if len(slots) != len(cards) {
			t.Fatalf("width %.0f: %d slots for %d cards", width, len(slots), len(cards))
		}
		// Every top is where the column's previous card ended plus the gap:
		// the column tops only move down, and they move by the card's own
		// measured height.
		last := make([]int, cols)
		for c := range last {
			last[c] = -1
		}
		for i, s := range slots {
			if s.col < 0 || s.col >= cols || s.h <= 0 || s.y < 0 {
				t.Fatalf("width %.0f: card %d is at %+v in %d columns", width, i, s, cols)
			}
			if want := float32(s.col) * (cardW + gridGap); abs32(s.x-want) > 0.01 {
				t.Fatalf("width %.0f: card %d is at x=%.1f, column %d starts at %.1f", width, i, s.x, s.col, want)
			}
			if need := drawnPreviewHeight(t, cards[i], cardW); need > s.h+2 {
				t.Fatalf("width %.0f: card %d reserves %.1f, its paper lays out %.1f", width, i, s.h, need)
			}
			if p := last[s.col]; p >= 0 {
				prev := slots[p]
				if want := prev.y + prev.h + gridGap; abs32(s.y-want) > 0.01 {
					t.Fatalf("width %.0f: card %d tops at %.1f, card %d ends at %.1f (want y=%.1f)",
						width, i, s.y, p, prev.y+prev.h, want)
				}
			} else if s.y != 0 {
				t.Fatalf("width %.0f: column %d starts at y=%.1f, not the top", width, s.col, s.y)
			}
			last[s.col] = i
		}
		for i := range slots {
			for j := i + 1; j < len(slots); j++ {
				a, b := slots[i], slots[j]
				if a.x < b.x+cardW-0.01 && b.x < a.x+cardW-0.01 &&
					a.y < b.y+b.h-0.01 && b.y < a.y+a.h-0.01 {
					t.Fatalf("width %.0f: cards %d and %d overlap: %+v and %+v", width, i, j, a, b)
				}
			}
		}
	}
}
