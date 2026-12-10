package paragraphui

import "github.com/egoist/mygo/ui"

// ChevronSize is the fold glyph's visual size, in DIP. The block layout owns
// where the glyph goes: the paragraph block owns only how big it draws, so no
// heading can put its fold control in a gutter of its own.
func ChevronSize(fontSize float32) float32 { return fontSize * 0.9 }

// HeadingLineHit reports whether a pointer is in one laid out line of a
// heading. The first line extends through the fold-control corridor.
func HeadingLineHit(line ui.Rect, first bool, chevron ui.Rect, x, y float32) bool {
	if y < line.Y || y > line.Y+line.H {
		return false
	}
	left, right := line.X, line.X+line.W
	if first {
		left = min(left, chevron.X-chevron.W*0.2)
		right = max(right, chevron.X+chevron.W*1.2)
	}
	return x >= left && x <= right
}

// ChevronCorridorHit reports whether a pointer falls into the gap between a
// heading's first line and its icon.
func ChevronCorridorHit(chevron ui.Rect, x, y float32) bool {
	return y >= chevron.Y-chevron.H*0.1 && y <= chevron.Y+chevron.H*1.2 &&
		x >= chevron.X-chevron.W*0.2 && x <= chevron.X+chevron.W*1.2
}

// ChevronHit reports whether a pointer falls inside the expanded fold-control
// target used by the editor host.
func ChevronHit(chevron ui.Rect, x, y float32) bool {
	return x >= chevron.X-chevron.W*0.2 && x <= chevron.X+chevron.W*1.2 &&
		y >= chevron.Y-chevron.H*0.1 && y <= chevron.Y+chevron.H*1.2
}
