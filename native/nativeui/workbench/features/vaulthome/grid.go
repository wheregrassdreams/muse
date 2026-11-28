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
	pos    map[string]gridRect
	moves  map[string]gridMove
}

// gridRect is where a card shows, in the grid's space.
type gridRect struct{ x, y, w, h float32 }

// gridMove is a card on its way from one place to another.
type gridMove struct {
	from, to gridRect
	start    time.Time
}

const (
	// gridPadX and gridPadTop are the page's margins around the grid: the
	// cards are placed from the scroll's own origin, so they carry them.
	gridPadX   = 24
	gridPadTop = homeHeaderH + 18
	// gridCardMinWidth is the narrowest a card gets before the grid drops a
	// column, and gridColsMax the most columns it grows to.
	gridCardMinWidth = 200
	gridColsMax      = 5
	// gridMoveDuration is how long a card takes to reach its new place.
	gridMoveDuration = 240 * time.Millisecond
)

// gridCols returns how many columns of gridCardMinWidth fit in width.
func gridCols(width float32) int {
	if width <= 0 {
		return 1
	}
	n := int((width + gridGap) / (gridCardMinWidth + gridGap))
	return min(max(n, 1), gridColsMax)
}

// gridLayout places cards in width: each goes to the shortest column, as a
// masonry keeps them, and every column is a card wide minus the gaps.
func gridLayout(cards []Card, width float32) (rects []gridRect, height float32) {
	cols := gridCols(width)
	cardW := (width - float32(cols-1)*gridGap) / float32(cols)
	if cardW < 1 {
		cardW = 1
	}
	heights := make([]float32, cols)
	rects = make([]gridRect, len(cards))
	for i, card := range cards {
		h := cardW / cardAspectFor(card)
		col := 0
		for j := 1; j < cols; j++ {
			if heights[j] < heights[col] {
				col = j
			}
		}
		rects[i] = gridRect{
			x: float32(col) * (cardW + gridGap),
			y: heights[col],
			w: cardW,
			h: h,
		}
		heights[col] += h + gridGap
	}
	for _, v := range heights {
		height = max(height, v)
	}
	if height > 0 {
		height -= gridGap
	}
	return rects, height
}

// place returns where key shows this frame: its target, or on the way there
// from where it last showed, eased out.
func (s *GridState) place(key string, target gridRect, now time.Time) (gridRect, bool) {
	if s.pos == nil {
		s.pos = make(map[string]gridRect)
		s.moves = make(map[string]gridMove)
	}
	if move, ok := s.moves[key]; ok {
		k := float32(now.Sub(move.start)) / float32(gridMoveDuration)
		if k >= 1 {
			delete(s.moves, key)
			s.pos[key] = target
			return target, false
		}
		k = 1 - (1-k)*(1-k)*(1-k)
		r := gridRect{
			x: move.from.x + (move.to.x-move.from.x)*k,
			y: move.from.y + (move.to.y-move.from.y)*k,
			w: target.w, h: target.h,
		}
		s.pos[key] = r
		return r, true
	}
	cur, ok := s.pos[key]
	if !ok {
		s.pos[key] = target
		return target, false
	}
	if cur.x == target.x && cur.y == target.y && cur.w == target.w {
		s.pos[key] = target
		return target, false
	}
	s.moves[key] = gridMove{from: cur, to: target, start: now}
	return s.place(key, target, now)
}
