package editor

import (
	"time"

	"github.com/egoist/mygo/ui"

	"muse/nativeui/workbench/framework/components/icons"
)

// A block's action row belongs to the pointer: it appears when the pointer
// reaches the block and is gone when it leaves. The row fades instead of
// snapping, and its scrim fades on the same curve, so the block steps back
// under the disc rather than blinking dark. The fade is frame state, not a
// transition on an element: the row is built only while it has something to
// draw, so its opacity has to outlive the frame that last saw the pointer.
const (
	// blockActionFadeDuration is how long the row and its scrim take to reach
	// the pointer's state. It is short enough to follow the hand and long
	// enough that the row's arrival is a settle, not a pop.
	blockActionFadeDuration = 140 * time.Millisecond
	// blockActionFrame is the frame the fade asks for while it moves. Sixty
	// frames a second is enough for a 140 ms opacity ramp.
	blockActionFrame = 16 * time.Millisecond
)

// blockActionFade is the opacity curve of one row. It holds the value the
// current frame should draw and the segment it is moving on, so a pointer
// that leaves and returns mid-fade continues from where it was.
var blockActionFade = ui.Animation{Duration: blockActionFadeDuration, Ease: ui.EaseOut, NonMotion: true}

// actionReveal moves one row's opacity toward shown or hidden.
type actionReveal struct {
	value  float32
	from   float32
	target float32
	start  time.Time
	moving bool
}

// step advances the reveal to now and reports its opacity and whether another
// frame is due. A state change starts a new segment from the value on screen,
// so reversing mid-fade cannot jump.
func (r *actionReveal) step(now time.Time, shown bool) (float32, bool) {
	want := float32(0)
	if shown {
		want = 1
	}
	if want != r.target {
		r.from, r.target, r.start, r.moving = r.value, want, now, true
	}
	if !r.moving {
		return r.value, false
	}
	if blockActionFade.Duration <= 0 {
		r.value, r.moving = r.target, false
		return r.value, false
	}
	t := float32(now.Sub(r.start)) / float32(blockActionFade.Duration)
	if t >= 1 {
		r.value, r.moving = r.target, false
		return r.value, false
	}
	if t < 0 {
		t = 0
	}
	ease := ui.EaseOut
	if blockActionFade.Ease != nil {
		ease = blockActionFade.Ease
	}
	r.value = r.from + (r.target-r.from)*ease(t)
	return r.value, true
}

// hideNow drops the reveal without a fade. It is for the states where a block
// control must not be on screen at all: a block in the hand, a picture being
// resized, or text being selected. A fade there would leave the scrim over a
// block the person is already dragging through.
func (r *actionReveal) hideNow() {
	r.value, r.from, r.target, r.moving = 0, 0, 0, false
}

// blockActionHidden reports whether block controls must stay off screen right
// now, even under the pointer: while a block or table is in the hand, while a
// picture is being resized, and while the document has a selection. The rule
// is shared by the picture row and the table rows so the two cannot disagree
// about when a scrim may sit over the text.
func (e *Editor) blockActionHidden() bool {
	if e.dragging || e.blockDragLive() || e.tableHandleDrag != nil || e.tableCellDrag != nil || e.imageDrag != nil {
		return true
	}
	s := e.Session.Selection()
	return s.Anchor != s.Head
}

// blockActionIcon is a block action's Lucide mark at the catalog's own stroke.
// The block disc draws its glyph at 12.5 DIP; Fine's 1.5 stroke thins to a
// hairline there, and the mark is cut out of the disc, so it takes the stock
// weight. The catalog id is known, and Fine's panic is the fallback's shape.
func blockActionIcon(id string) *ui.SVG {
	if icon, ok := icons.Lookup(id); ok {
		return icon
	}
	return icons.Fine(id)
}

// imageActionScrimBox is the picture block's own surface in document
// coordinates: the column-wide slot when the leaf still resolves to one, and
// the picture's bitmap otherwise. The row sits on the picture, but the block
// that recedes behind it is the slot.
func (e *Editor) imageActionScrimBox(hit imageHit) ui.Rect {
	if hit.leaf != nil {
		if _, slot, _, ok := e.pictureGeometry(hit.leaf); ok {
			return slot
		}
	}
	return hit.box
}

// tableActionEntry is one table's action row across frames: the fade it is
// drawing, and the last box it had so a row that is fading out still has a
// scrim to take back when its leaf has already left the layout.
type tableActionEntry struct {
	reveal actionReveal
	box    ui.Rect
}
