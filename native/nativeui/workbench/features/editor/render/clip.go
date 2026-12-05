package render

import "github.com/egoist/mygo/ui"

// The container paint shared by the editor's blocks: the radius of a code,
// math or HTML block's panel, and a table's own edge and border width. They
// are presentation constants, so the scroller's clip and the container's
// paint cannot drift apart.
const (
	PanelRadius float32 = 6
	TableRadius float32 = 4
	TableBorder float32 = 1
)

// ContentClip is the box a block's scrolling content is clipped to, and the
// radius of that clip.
//
// A block's container paints its own background, border and radius, and the
// scroller never clips that paint: the content is what moves, not the slot.
// So the content is clipped inside a box inset by the container's border, and
// its corners follow the container's radius less that border, as CSS clips
// the scrolling content of a rounded box. A border of zero leaves the box as
// it is; a border wider than the box leaves nothing to clip.
func ContentClip(box ui.Rect, radius, border float32) (ui.Rect, float32) {
	border = max(border, 0)
	w := box.W - 2*border
	h := box.H - 2*border
	if w <= 0 || h <= 0 {
		return ui.Rect{}, 0
	}
	return ui.Rect{X: box.X + border, Y: box.Y + border, W: w, H: h}, max(radius-border, 0)
}
