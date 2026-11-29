package editor

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"muse/nativeui/workbench/features/editor/render"
	"muse/theme"
)

// The slot is the picture block's container: one column-wide recessed surface
// that every picture block shares, so a narrow picture still leaves edges that
// line up with the text. Its selection is drawn on this surface rather than on
// the picture, so a picture of any size keeps the same selected outline.
const (
	imageSlotRadius          float32 = 8
	imageSlotSelectionFill   float32 = 0.11
	imageSlotSelectionBorder float32 = 0.55
	imageSlotSelectionWidth  float32 = 1.5
	// slotPaddingEm is the room a slot keeps around a text block it hosts,
	// in ems of the body text. A picture fills its slot; raw table source
	// reads on it, so it keeps this breathing room above and below.
	slotPaddingEm float32 = .6
)

// pictureGeometry returns a picture block's object, its slot and the picture
// centred in it, in document coordinates. The slot always takes the text
// column's width; its height is the picture's rendered height, never scaled up
// to fill the column. The picture keeps its intrinsic size, so a narrow one
// shows the slot on both sides.
func (e *Editor) pictureGeometry(l *leaf) (*object, ui.Rect, ui.Rect, bool) {
	if l == nil || !e.pictureBlock(l) {
		return nil, ui.Rect{}, ui.Rect{}, false
	}
	v := e.unitView(l, l.lineStart)
	if v == nil || v.layout == nil {
		v = l.view
	}
	if v == nil || v.layout == nil || !pictureOnlyView(v) {
		return nil, ui.Rect{}, ui.Rect{}, false
	}
	for _, o := range v.layout.Objects() {
		for i := range v.disp.pieces {
			pc := &v.disp.pieces[i]
			if pc.obj == nil || !pc.obj.block || pc.obj.imagePath == "" || pc.d0 != o.Index {
				continue
			}
			picture := ui.Rect{
				X: unitTextX(l, v) + o.Rect.X,
				Y: l.y + v.ty + o.Rect.Y,
				W: o.Rect.W,
				H: o.Rect.H,
			}
			slot, picture := e.slotForPicture(picture)
			return pc.obj, slot, picture, true
		}
	}
	return nil, ui.Rect{}, ui.Rect{}, false
}

// slotForPicture fits a picture's rendered box into the text column and centres
// it there. A narrow picture keeps the slot on both sides; one wider than the
// column is scaled to the column so it can never start left of the slot.
func (e *Editor) slotForPicture(picture ui.Rect) (ui.Rect, ui.Rect) {
	if picture.W > e.colW && picture.W > 0 {
		picture.H *= e.colW / picture.W
		picture.W = e.colW
	}
	slot := ui.Rect{X: e.colX, Y: picture.Y, W: e.colW, H: picture.H}
	picture.X = max(slot.X+(slot.W-picture.W)/2, slot.X)
	return slot, picture
}

// pictureSlotFor returns the column-wide slot for a picture block whose object
// is drawn at r, together with the picture's centred box. r and the result are
// in the painter's coordinates; ox is where the document sits in them.
func (e *Editor) pictureSlotFor(l *leaf, v *leafView, r ui.Rect, ox float32) (ui.Rect, ui.Rect, bool) {
	if l == nil || !e.pictureBlock(l) || !pictureOnlyView(v) {
		return ui.Rect{}, ui.Rect{}, false
	}
	slot, picture := e.slotForPicture(r)
	slot.X += ox
	picture.X += ox
	return slot, picture, true
}

// pictureOnlyView reports whether the displayed leaf is the picture alone.
// A revealed source is not: it draws text plus the picture's object, and must
// keep the usual source block rather than wrapping itself in a slot.
func pictureOnlyView(v *leafView) bool {
	if v == nil {
		return false
	}
	pictures := 0
	for i := range v.disp.pieces {
		pc := &v.disp.pieces[i]
		if pc.obj != nil {
			if !pc.obj.block || pc.obj.imagePath == "" {
				return false
			}
			pictures++
			continue
		}
		if strings.TrimSpace(pc.text) != "" {
			return false
		}
	}
	return pictures == 1
}

// paintPictureSlot paints the recessed container and, when the block is the
// one block selection picked, its accent fill and stronger outline. The
// outline goes in front because the picture is drawn inside it: whatever the
// picture does, the border still reads as the slot's edge.
func (e *Editor) paintPictureSlot(slot ui.Rect, selected bool) {
	e.addRenderOverlay(render.Overlay{
		Kind: render.FillOverlay, Bounds: slot, Radius: imageSlotRadius,
		Color: theme.Slot(e.lk.dark),
	}, false)
	if !selected {
		return
	}
	e.addRenderOverlay(render.Overlay{
		Kind: render.FillOverlay, Bounds: slot, Radius: imageSlotRadius,
		Color: e.lk.accent.Alpha(imageSlotSelectionFill),
	}, false)
	e.addRenderOverlay(render.Overlay{
		Kind: render.StrokeOverlay, Bounds: slot, Radius: imageSlotRadius,
		Color: e.lk.accent.Alpha(imageSlotSelectionBorder), Width: imageSlotSelectionWidth,
	}, true)
}

// tableSourceOpen reports whether this raw leaf is the source view of the
// table the source control opened. A table becomes a block of raw lines to
// show its Markdown, and those lines keep the slot the grid does not.
func (e *Editor) tableSourceOpen(l *leaf) bool {
	return l != nil && e.sourceTable && e.sourceTableAt == l.lineStart && l.kind == kRaw
}

// tableSourceSlot is the raw table's backdrop, in document coordinates: the
// text column, from the block's top padding to the last raw line plus the
// same padding. Its height comes from the raw view, not the block's reserved
// height, so the slot hugs the lines it holds.
func (e *Editor) tableSourceSlot(l *leaf, v *leafView) ui.Rect {
	h := l.h
	if v != nil {
		h = v.h
	}
	pad := e.lk.size * slotPaddingEm
	return ui.Rect{X: e.colX, Y: l.y - pad, W: e.colW, H: h + 2*pad}
}

func (e *Editor) paintTableSourceSlot(l *leaf, v *leafView, ox, oy float32) {
	slot := e.tableSourceSlot(l, v)
	slot.X += ox
	slot.Y += oy
	e.addRenderOverlay(render.Overlay{
		Kind: render.FillOverlay, Bounds: slot, Radius: imageSlotRadius,
		Color: theme.Slot(e.lk.dark),
	}, false)
}
