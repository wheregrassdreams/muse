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
	// pending is the width the page measured last, while the grid still
	// lays out at width: a resize only moves the columns once it settles.
	pending      float32
	pendingSince time.Time
}

// gridResizeSettle is how long a width has to stay put before the grid takes
// it. Dragging a window's edge crosses a width every frame; the columns can
// keep the one they have until the drag stops, which is what makes a resize
// read as something that does not happen instantly. Scrolling and a card's
// own slide are not delayed by this.
const gridResizeSettle = 200 * time.Millisecond

// settleWidth returns the width to lay the grid out at. The first width is
// taken at once, as is one the grid already has; another waits until it has
// been the measured width for gridResizeSettle.
func (s *GridState) settleWidth(width float32, now time.Time) float32 {
	if s.width == 0 || absDiff(width, s.width) < 0.5 {
		s.width, s.pending, s.pendingSince = width, 0, time.Time{}
		return s.width
	}
	if absDiff(width, s.pending) >= 0.5 {
		s.pending, s.pendingSince = width, now
	}
	if !s.pendingSince.IsZero() && now.Sub(s.pendingSince) >= gridResizeSettle {
		s.width, s.pending, s.pendingSince = width, 0, time.Time{}
	}
	return s.width
}

func absDiff(a, b float32) float32 {
	if a > b {
		return a - b
	}
	return b - a
}

// gridPoint is where a card's column puts it, in the grid's space.
type gridPoint struct{ x, y float32 }

// gridMove is a card on its way from one place to another.
type gridMove struct {
	from, to gridPoint
	start    time.Time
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

// place returns how far key still is from where its column now puts it, and
// whether it is on its way. The card's place is kept as where it shows, not
// where it is headed, so a column change mid-slide retargets from what the
// eye sees instead of jumping there.
func (s *GridState) place(key string, x, y float32, now time.Time) (dx, dy float32, moving bool) {
	if s.pos == nil {
		s.pos = make(map[string]gridPoint)
		s.moves = make(map[string]gridMove)
	}
	target := gridPoint{x: x, y: y}
	cur, seen := s.pos[key]
	if !seen {
		s.pos[key] = target
		return 0, 0, false
	}
	if move, ok := s.moves[key]; ok {
		if move.to != target {
			// The layout changed under it: carry on from where it shows.
			move = gridMove{from: cur, to: target, start: now}
			s.moves[key] = move
		}
		k := float32(now.Sub(move.start)) / float32(gridMoveDuration)
		if k >= 1 {
			delete(s.moves, key)
			s.pos[key] = target
			return 0, 0, false
		}
		e := 1 - (1-k)*(1-k)*(1-k)
		cur = gridPoint{
			x: move.from.x + (move.to.x-move.from.x)*e,
			y: move.from.y + (move.to.y-move.from.y)*e,
		}
		s.pos[key] = cur
		if abs32(cur.x-x) < 0.25 && abs32(cur.y-y) < 0.25 {
			delete(s.moves, key)
			s.pos[key] = target
			return 0, 0, false
		}
		return cur.x - x, cur.y - y, true
	}
	if cur == target {
		return 0, 0, false
	}
	s.moves[key] = gridMove{from: cur, to: target, start: now}
	return cur.x - x, cur.y - y, true
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
