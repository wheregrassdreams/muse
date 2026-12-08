package editor

import (
	"math"

	"github.com/egoist/mygo/ui"

	paragraphui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/blocks/paragraph"
)

// gutterColumn is the page's one handle column: the rail left of the text
// column that holds a block's fold control and its paragraph handle. The block
// layout publishes it once, and every block asks the column for a slot instead
// of working out a gutter of its own. A heading, a paragraph, an indented list
// item, a table and a code fence therefore put their handle on one vertical
// line, whatever their own left edge is.
//
// Both slots are centre-aligned on the block's anchor line. The fold owns the
// inner slot, next to the text; the handle owns the outer slot, one fixed gap
// further out.
type gutterColumn struct {
	// X and W are the column's box in document coordinates, in DIP.
	X, W float32
	// Gap is the fixed space between the fold's slot and the handle's slot.
	Gap float32
	// Align is the vertical alignment both slots keep on the block's anchor.
	Align gutterAlign
	// Compact says the window left less room than the two slots need. The
	// handle still sits in the column, but a foldable block hides its handle
	// rather than let the two marks overlap: the fold keeps its priority.
	Compact bool
}

// gutterAlign names how a slot meets the block's anchor line. The column has
// one alignment so the two controls cannot drift against each other.
type gutterAlign uint8

const gutterAlignCenter gutterAlign = iota

const (
	// gutterTextGap is the clear space between the column's inner edge and the
	// text column's left edge.
	gutterTextGap float32 = 4
	// gutterSlotGap is the fixed gap between the fold button and the handle:
	// wide enough that their hit boxes never touch, and a visible pause
	// between the two marks.
	gutterSlotGap float32 = 4
)

// gutterColumn publishes the page's handle column for this frame's text size
// and laid-out text column. The width is the fold's own glyph size plus the
// gap plus the handle's hit box, so a larger body text widens the column
// rather than letting the two slots collide.
//
// A window narrower than that width keeps the column against the text and
// marks it compact: the handle still gets its x, but the fold (which only
// folds can show) takes priority and the handle yields.
func (e *Editor) gutterColumn() gutterColumn {
	fold := paragraphui.ChevronSize(e.lk.size)
	full := fold + gutterSlotGap + blockGripW
	room := max(e.colX-gutterTextGap, 0)
	width := min(full, room)
	x := room - width
	// The column lands on the DIP grid. The handle's ink is drawn from its
	// box, so a sub-DIP x would thin the dots at the left edge; rounding keeps
	// the handle's pixels the ones every block had, now on one line.
	x = float32(math.Round(float64(x)))
	return gutterColumn{
		X:       x,
		W:       width,
		Gap:     gutterSlotGap,
		Align:   gutterAlignCenter,
		Compact: width < full,
	}
}

// gutterSlots is one block's two places in the shared column.
type gutterSlots struct {
	// Fold is the inner slot, next to the text.
	Fold ui.Rect
	// Handle is the outer slot, one Gap beyond the fold's.
	Handle ui.Rect
}

// slots places both controls on a block's anchor line. The priority is the
// slot order itself: the fold takes the inner slot at the column's text edge,
// and the handle is only ever given the outer slot. A full column has the
// fixed Gap between them, so they can never overlap even when both want to
// show; a compact column lets a foldable block hide its handle instead.
func (c gutterColumn) slots(anchorY, foldSize float32) gutterSlots {
	center := c.Align == gutterAlignCenter
	place := func(width, height float32) ui.Rect {
		return ui.Rect{X: c.X, Y: anchorY, W: width, H: height}
	}
	handle := place(blockGripW, blockGripH)
	fold := place(foldSize, foldSize)
	fold.X = c.X + c.W - foldSize
	if center {
		handle.Y = anchorY - blockGripH/2
		fold.Y = anchorY - foldSize/2
	}
	return gutterSlots{Fold: fold, Handle: handle}
}
