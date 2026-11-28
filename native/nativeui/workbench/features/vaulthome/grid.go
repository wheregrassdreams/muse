package vaulthome

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// GridState keeps the collection grid between frames: where each card last
// showed and the moves under way, so a reflow slides the cards to their new
// places instead of jumping there.
type GridState struct {
	handle ui.Handle
	width  float32
	// pad is how far the page's margins grew for the grid's column count:
	// the header indents by it too, so the two stay aligned.
	pad   float32
	pos   map[string]gridPoint
	moves map[string]gridMove
}

// gridPoint is where a card's column puts it, in the grid's space.
type gridPoint struct{ x, y float32 }

// gridMove is a card on its way from one place to another: how far it still
// is from where its column now puts it, and when it started.
type gridMove struct {
	dx, dy float32
	start  time.Time
}

const (
	// gridCardWidth is the width a card aims for; the grid keeps them
	// between the least and most, adding or dropping columns rather than
	// growing them out of the range.
	gridCardWidth    = 180
	gridCardMinWidth = 150
	gridCardMaxWidth = 230
	gridColsMax      = 6
	// gridMoveDuration is how long a card takes to reach its new place.
	gridMoveDuration = 240 * time.Millisecond
	// cardA4 is a card's width over its height: the proportions of a page of
	// A4, which is the tallest a card gets.
	cardA4 = 0.7071
)

// gridCols returns how many columns fit in width: the fewest whose cards
// stay at or under the widest, so the cards grow with the window until one
// more column fits, and only then step down.
func gridCols(width float32) int {
	if width <= 0 {
		return 1
	}
	n := 1
	for n < gridColsMax {
		if width-float32(n-1)*gridGap <= float32(n)*gridCardMaxWidth {
			break
		}
		n++
	}
	cardW := func(n int) float32 { return (width - float32(n-1)*gridGap) / float32(n) }
	for n > 1 && cardW(n) < gridCardMinWidth {
		n--
	}
	return n
}

// gridSlot is where a card goes: its column's place and its own height.
type gridSlot struct {
	col  int
	x, y float32
	h    float32
}

// gridLayout places cards in width, the room the page has before its margins
// grow by gridPad: each joins the shortest column, as a masonry keeps them,
// and every column is a card wide minus the gaps.
func gridLayout(cards []Card, width float32) (slots []gridSlot, cardW float32, cols int) {
	cols = gridCols(width)
	cardW = (width - float32(cols-1)*gridGap) / float32(cols)
	if cardW < 1 {
		cardW = 1
	}
	heights := make([]float32, cols)
	slots = make([]gridSlot, len(cards))
	for i := range cards {
		h := cardHeight(cards[i], cardW)
		col := 0
		for j := 1; j < cols; j++ {
			if heights[j] < heights[col] {
				col = j
			}
		}
		slots[i] = gridSlot{
			col: col,
			x:   float32(col) * (cardW + gridGap),
			y:   heights[col],
			h:   h,
		}
		heights[col] += h + gridGap
	}
	return slots, cardW, cols
}

// cardHeight is how tall a card is: at least a sheet's own height, taller as
// its note reads, and no taller than a page. A short note keeps the paper's
// proportions and shows its blank space, as Craft's cards do.
func cardHeight(card Card, width float32) float32 {
	const chrome = 72 // the card's padding, eyebrow and title
	chars := 0
	if card.Doc != nil {
		chars = len(card.Doc.Source)
	}
	perLine := max(width/6.0, 8)
	lines := float32(chars) / perLine
	h := chrome + lines*17
	return min(max(h, width*1.15), width/cardA4)
}

// translate returns how far key still is from where its column now puts it,
// and starts a move when that changed, easing out over gridMoveDuration.
func (s *GridState) translate(key string, x, y float32, now time.Time) (float32, float32) {
	if s.pos == nil {
		s.pos = make(map[string]gridPoint)
		s.moves = make(map[string]gridMove)
	}
	if move, ok := s.moves[key]; ok {
		k := float32(now.Sub(move.start)) / float32(gridMoveDuration)
		if k >= 1 {
			delete(s.moves, key)
			s.pos[key] = gridPoint{x: x, y: y}
			return 0, 0
		}
		rest := 1 - k*k*k
		return move.dx * rest, move.dy * rest
	}
	old, seen := s.pos[key]
	s.pos[key] = gridPoint{x: x, y: y}
	if !seen || (old.x == x && old.y == y) {
		return 0, 0
	}
	s.moves[key] = gridMove{dx: old.x - x, dy: old.y - y, start: now}
	return s.moves[key].dx, s.moves[key].dy
}
