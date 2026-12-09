package editor

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	syntax "github.com/wheregrassdreams/muse-editor/markdown/syntax"

	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/render"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/blockcaps"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/imagebitmap"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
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

// SlotOverflow is what a slot does with content wider than the column: wrap it
// into more lines, or keep the lines whole and scroll the slot across them. It
// is the slot's own option, so a block that reads better unwrapped asks for it
// once rather than special-casing itself in the paint.
type SlotOverflow uint8

const (
	// SlotWrap wraps content at the slot's edge: the page's usual behaviour.
	SlotWrap SlotOverflow = iota
	// SlotScrollX keeps each line as one line and scrolls the slot across it.
	SlotScrollX
)

// slotOverflow is the overflow the leaf's slot asks for. A table's raw source
// is Markdown written one row per line, and wrapping a row turns it into a
// paragraph: it keeps the lines and scrolls instead. A picture's own Markdown
// is one line the same way, whether it is entered by Vim or by its control.
// Both are the block's expanded form, so the capability decides and the
// policy says what opened it; a code fence's expanded form still wraps.
func (e *Editor) slotOverflow(l *leaf) SlotOverflow {
	if x, ok := e.blockCaps(l).Expandable(); ok && x.ExpandLayout() == blockcaps.ExpandKeepLines {
		open := x.ExpandState() == blockcaps.ExpandExpanded
		if x.ExpandPolicy().Expanded(open, e.expandTriggers(l)) {
			return SlotScrollX
		}
	}
	return SlotWrap
}

// pictureEntered reports whether this leaf is a picture block showing its own
// Markdown on the slot's first line, whichever way in the block was entered.
func (e *Editor) pictureEntered(l *leaf) bool {
	return l != nil && e.vimImageEnter.active && e.vimImageEnter.lineStart == l.lineStart
}

// pictureEnteredForSource reports whether the block was entered by its source
// action, which is the way in that puts the caret on the line and types.
func (e *Editor) pictureEnteredForSource(l *leaf) bool {
	return e.pictureEntered(l) && e.vimImageEnter.reason == enteredForSource
}

// togglePictureEntered is the block's source action: it enters the block for
// its Markdown, or puts the Markdown away again. Entering moves the caret onto
// the line and types there; leaving starts the picture growing back.
func (e *Editor) togglePictureEntered(l *leaf, now time.Time) {
	if e.pictureEntered(l) {
		if e.vimImageEnter.reason == enteredForSource {
			e.dismissPictureEntered(now)
			return
		}
		// Vim walked in and is standing on the line. The action's way in is
		// the typing one, so it takes the caret over instead of closing.
	} else {
		e.leavesLaid = false
	}
	e.enterPicture(l, enteredForSource, now)
	e.invalidate()
}

// dismissPictureEntered puts the Markdown away and starts the picture growing
// back from wherever its entry had reached, through the Vim restore's frames.
// It reports whether there was an entered block to put away.
func (e *Editor) dismissPictureEntered(now time.Time) bool {
	if !e.vimImageEnter.active {
		return false
	}
	e.beginVimImageExit(e.vimImageEnter.lineStart, now)
	e.leavesLaid = false
	e.invalidate()
	return true
}

// dismissPictureEnteredOutside leaves the block when the caret does: the
// entered line is the block's Markdown, so a caret inside it keeps it open,
// and a click anywhere else is the way out. It reads the caret, not the
// selection's anchor: a press that lands in the line starts with the old
// anchor outside it and is still the line's.
func (e *Editor) dismissPictureEnteredOutside(caret int) {
	if !e.vimImageEnter.active {
		return
	}
	l := e.leafAt(e.vimImageEnter.lineStart)
	if l == nil || !e.pictureBlock(l) {
		e.vimImageEnter.active = false
		return
	}
	if caret >= l.lineStart && caret <= l.end {
		return
	}
	e.dismissPictureEntered(e.vimClock())
}

// pictureEnteredSettledBox is where an entered block's picture will stand
// once the ramp finishes, in document coordinates. The action row is placed
// there rather than on the moving picture, so its buttons do not slide out
// from under the pointer that opened the source.
func (e *Editor) pictureEnteredSettledBox(l *leaf) (ui.Rect, bool) {
	host, ok := e.vimHostForLeaf(l)
	if !ok {
		return ui.Rect{}, false
	}
	h, ok := host.(*imageVimHost)
	if !ok {
		return ui.Rect{}, false
	}
	box, _ := h.rectAt(1)
	return box, box.W > 0 && box.H > 0
}

// pictureEnteredView lays a picture block out as its own Markdown on the first
// line of its slot, with the picture scaled into what that line leaves below
// it. The line is shaped unwrapped — one `![](...)` is one line, like a table's
// raw row — and the picture keeps its fitted size in the object, so the slot
// geometry stays the one the picture alone had (see pictureEnteredGeometry).
func (e *Editor) pictureEnteredView(l *leaf, width float32, at int, withCompose bool) *leafView {
	f := e.textFont(l)
	b := e.newBuilder(l, at, withCompose, f.Size, width)
	b.alone, b.sourceLine = true, true
	st := istyle{}
	ins := e.viewInlines(l)
	img := -1
	for i := range ins {
		if ins[i].Kind == syntax.IncrementalImage {
			img = i
			break
		}
	}
	if img < 0 {
		// A picture block always holds its image inline; if the parser has
		// not built it yet, the source is still the line it shows.
		b.spanRun(l.start, l.end, b.span(st))
	} else {
		// The ordinary inline walk styles the line: markers, alt, destination.
		b.inlines(ins, l.start, l.end, st)
	}
	v := &leafView{pictureEntered: true, slotOverflow: SlotScrollX}
	if img >= 0 {
		if obj := b.pictureObject(ins, img); obj != nil {
			// The picture moves to its own line, as tall as what the entered
			// line leaves of the slot. There may be no room at all: a picture
			// shorter than a text line gives the line the whole slot and goes
			// unpainted, rather than overlapping the text that opened it.
			lineHeight := max(f.Size*f.LineHeight, 1)
			if h := obj.h - lineHeight; h >= 1 && obj.w > 0 {
				b.deco(l.end, "\n", b.span(st), nil)
				b.decoBox(l.end, b.span(st), obj, obj.w*h/obj.h, h)
			}
		}
	}
	finishLeafView(b, v, f, ui.TextShape{}, l.end, l.start, 0, false, nil)
	return v
}

// pictureEnteredSlot is the box a picture block's slot keeps while its source
// line is open: the fitted picture's box, not the shrunk object's, so opening
// and closing the source never resizes it. It falls back to the leaf's own box
// when the slot has no room for the picture at all.
func (e *Editor) pictureEnteredSlot(l *leaf) (ui.Rect, bool) {
	if _, slot, _, ok := e.pictureEnteredGeometry(l); ok {
		return slot, true
	}
	if l == nil {
		return ui.Rect{}, false
	}
	return ui.Rect{X: e.colX, Y: l.y, W: e.colW, H: l.h}, true
}

// pictureEnteredGeometry returns the picture block's object, the slot it keeps
// while its source line is open, and the picture fitted in that slot. The
// object holds the size the picture was fitted at; only the box it is drawn in
// shrinks, so this is the same slot pictureGeometry returns when the picture
// alone is showing (the box the Vim visit enters).
func (e *Editor) pictureEnteredGeometry(l *leaf) (*object, ui.Rect, ui.Rect, bool) {
	if l == nil || !e.pictureBlock(l) {
		return nil, ui.Rect{}, ui.Rect{}, false
	}
	v := l.view
	if v == nil || !v.pictureEntered {
		v = e.unitView(l, l.lineStart)
	}
	if v == nil || !v.pictureEntered {
		return nil, ui.Rect{}, ui.Rect{}, false
	}
	for i := range v.disp.pieces {
		pc := &v.disp.pieces[i]
		obj := pc.obj
		if obj == nil || !obj.block || obj.imagePath == "" || obj.w <= 0 || obj.h <= 0 {
			continue
		}
		slot := ui.Rect{X: e.colX, Y: l.y, W: e.colW, H: obj.h}
		picture := ui.Rect{X: slot.X + max((slot.W-obj.w)/2, 0), Y: slot.Y, W: obj.w, H: obj.h}
		return obj, slot, picture, true
	}
	return nil, ui.Rect{}, ui.Rect{}, false
}

// pictureGeometry returns a picture block's object, its slot and the picture
// centred in it, in document coordinates. The slot always takes the text
// column's width; its height is the picture's rendered height, never scaled up
// to fill the column. The picture keeps its intrinsic size, so a narrow one
// shows the slot on both sides.
func (e *Editor) pictureGeometry(l *leaf) (*object, ui.Rect, ui.Rect, bool) {
	if e.pictureEntered(l) {
		return e.pictureEnteredGeometry(l)
	}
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
// is laid out at r, together with the picture's box centred in it. r and the
// result are document boxes: the painter moves them with painterBox, once.
func (e *Editor) pictureSlotFor(l *leaf, v *leafView, r ui.Rect) (ui.Rect, ui.Rect, bool) {
	if l == nil || !e.pictureBlock(l) || !pictureOnlyView(v) {
		return ui.Rect{}, ui.Rect{}, false
	}
	slot, picture := e.slotForPicture(r)
	return slot, picture, true
}

// pictureSlotBox returns a picture block's slot in the painter's coordinates.
// The slot's surface is painted over the block's own line, so a fill the line
// carries — a selection, a search match — has to keep to the slot's rounded
// edge; a line-height rectangle behind it would show past that edge.
func (e *Editor) pictureSlotBox(l *leaf) (ui.Rect, bool) {
	if l == nil || l.view == nil || l.view.pictureEntered || !pictureOnlyView(l.view) {
		return ui.Rect{}, false
	}
	_, slot, _, ok := e.pictureGeometry(l)
	if !ok {
		return ui.Rect{}, false
	}
	return e.painterBox(slot), true
}

// painterBox turns a box in document coordinates into the painter's. The
// document is laid out in its own space and the scroll container moves only
// the document's origin, so this is the one conversion a block box makes: the
// slot, the picture inside it and the Vim presentation all draw from here.
func (e *Editor) painterBox(r ui.Rect) ui.Rect {
	return ui.Rect{X: e.elemRect.X + r.X, Y: e.elemRect.Y + r.Y, W: r.W, H: r.H}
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

// paintSlotSurface paints a slot's recessed surface and, when the block it
// holds is selected, the accent tint over it. It takes the slot's own box, so
// every slot paints from one place.
func (e *Editor) paintSlotSurface(slot ui.Rect, selected bool) {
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
}

// paintSlotOutline draws the selected slot's border from the slot's box: its
// rounded rectangle, all four edges, whatever the picture inside does. It goes
// in front because the picture is drawn inside it, and the border is the
// slot's edge, not the picture's.
func (e *Editor) paintSlotOutline(slot ui.Rect) {
	e.addRenderOverlay(render.Overlay{
		Kind: render.StrokeOverlay, Bounds: slot, Radius: imageSlotRadius,
		Color: e.lk.accent.Alpha(imageSlotSelectionBorder), Width: imageSlotSelectionWidth,
	}, true)
}

// paintSlot paints a slot: its recessed surface, its selection tint and, when
// the block selection picked it, its outline. Every slot wears one chrome,
// whether it holds a picture or a table's raw source.
func (e *Editor) paintSlot(slot ui.Rect, selected bool) {
	e.paintSlotSurface(slot, selected)
	if selected {
		e.paintSlotOutline(slot)
	}
}

// paintPictureInSlot draws a picture inside its slot, clipped to the slot's
// rounded edge. A picture clips its own corners to a smaller radius than the
// slot's, so one that fills the column would paint past the slot's corner; the
// slot is the shape, the picture is what it holds.
func (e *Editor) paintPictureInSlot(p *ui.Painter, o *object, picture, slot ui.Rect) {
	o.refreshAssetBitmap()
	if o.bmp == nil {
		// The picture may be decoding again at a new width or scale, while the
		// box already shows where it will be: draw its last pixels stretched
		// into that box instead of dropping to the skeleton. Only a picture
		// that has never painted has no fallback, and keeps the skeleton.
		if last := imageFallback(o); last != nil {
			e.addPictureBlock(o, last, picture, slot, imageSlotRadius, 1, false)
			return
		}
		// A picture still loading, or a file that is not there, draws its
		// placeholder in the slot; the slot is already its surface.
		e.paintObjectWithPanel(p, o, picture, false)
		return
	}
	under, opacity := e.imageFade(p, o)
	if under != nil {
		e.addPictureBlock(o, under, picture, slot, imageSlotRadius, 1, false)
	}
	e.addPictureBlock(o, o.bmp, picture, slot, imageSlotRadius, opacity, under != nil)
}

// imageFadeDuration is how long a replacement takes to dissolve over the
// pixels it replaces. Craft changes a picture this way; 140 ms is long enough
// to read as a dissolve and short enough that a slow resize never looks like
// it is lagging behind the pointer.
const imageFadeDuration = 140 * time.Millisecond

// imageFade returns the pixels under o's current bitmap and the share of the
// current bitmap this frame draws, 1 meaning "no fade". It records the bitmap
// it shows as the path's last good pixels, which is what a later frame with a
// pending asset paints. Both returned bitmaps are borrowed for the draw only.
//
// The object remembers what it painted, so an in-place refresh (a new decode
// landing on the same block) fades too; a block rebuilt by a layout has no
// memory of its own, and starts from the path fallback instead.
func (e *Editor) imageFade(p *ui.Painter, o *object) (under *ui.Bitmap, opacity float32) {
	if o == nil || o.bmp == nil || !fallbackPath(o.imagePath) {
		return nil, 1
	}
	// A preview paints one detached snapshot, not a running page: a ramp
	// there would only freeze at an arbitrary point and ask the live window
	// for frames it does not need.
	if e.previewFrame {
		return nil, 1
	}
	now := p.Now()
	if o.fadeShown != o.bmp {
		previous := o.fadeShown
		if previous == nil {
			previous = imagebitmap.Fallback(o.imagePath)
		}
		o.fadeShown = o.bmp
		if previous != nil && previous != o.bmp {
			o.fadeFrom, o.fadeStart = previous, now
		} else {
			o.fadeFrom = nil
		}
		imagebitmap.RememberFallback(o.imagePath, o.bmp)
	}
	if o.fadeFrom == nil {
		return nil, 1
	}
	elapsed := now.Sub(o.fadeStart)
	if elapsed >= imageFadeDuration {
		o.fadeFrom = nil
		return nil, 1
	}
	if elapsed < 0 {
		elapsed = 0
	}
	// The ramp is a drawing in motion: ask for the frames it needs instead of
	// waiting for input. At its end the picture is already recorded, so the
	// next frame draws it once and stops asking.
	p.AnimationFrameRate(60)
	return o.fadeFrom, float32(elapsed) / float32(imageFadeDuration)
}

// imageFallback returns the last pixels painted for a picture block, if any.
func imageFallback(o *object) *ui.Bitmap {
	if o == nil || !fallbackPath(o.imagePath) {
		return nil
	}
	return imagebitmap.Fallback(o.imagePath)
}

// fallbackPath reports whether path is a key worth remembering. A file's path
// is short and stable; a data URL can be a megabyte, and hashing it on every
// frame of a pending replacement would cost more than the picture. Those
// decode from memory and keep their first-load skeleton instead.
func fallbackPath(path string) bool {
	return path != "" && !strings.HasPrefix(path, "data:")
}

// addPictureBlock adds one picture draw to the frame. The clip is the slot a
// picture block wears; a picture outside one passes an empty clip and the
// frame's own clip applies.
func (e *Editor) addPictureBlock(o *object, bitmap *ui.Bitmap, box, clip ui.Rect, clipRadius, opacity float32, fade bool) {
	alt := ""
	if o != nil {
		alt = o.alt
	}
	e.renderScratch.addBlock(render.Block{
		Kind: render.ImageBlock, Bounds: box, Clip: clip, ClipRadius: clipRadius,
		Resource: e.renderScratch.resources.addImage(bitmap), Alt: alt,
		Fade: fade, Opacity: opacity,
	})
}

// paintPictureEnteredSlot paints the slot of a picture block showing its own
// Markdown: the same surface and selection the picture-only slot wears. It is
// painted before the text, because the Markdown line now sits on it.
func (e *Editor) paintPictureEnteredSlot(l *leaf) {
	slot, ok := e.pictureEnteredSlot(l)
	if !ok {
		return
	}
	e.paintSlot(e.painterBox(slot), e.blockSelected(l))
}

// paintPictureEnteredPicture draws the picture below the open Markdown line at
// the entry ramp's progress: it shrinks from the fitted box to what the line
// leaves of the slot, through the same frames as the Vim entry. Its box is a
// document box, like the slot it shrinks in.
func (e *Editor) paintPictureEnteredPicture(p *ui.Painter, l *leaf, now time.Time) {
	obj, _, _, ok := e.pictureEnteredGeometry(l)
	if !ok {
		return
	}
	host, ok := e.vimHostForLeaf(l)
	if !ok {
		return
	}
	h, ok := host.(*imageVimHost)
	if !ok {
		return
	}
	t, _ := e.pictureEnterProgress(now)
	doc, eased := h.rectAt(t)
	if doc.W < 1 || doc.H < 1 {
		// No room for the picture under the line: the Markdown keeps the
		// slot rather than the picture painting over it.
		return
	}
	slot, ok := e.pictureEnteredSlot(l)
	if !ok {
		return
	}
	e.paintPictureInSlot(p, obj, e.painterBox(doc), e.painterBox(slot))
	e.imageHits = append(e.imageHits, imageHit{obj: obj, box: doc, leaf: l})
	if t < 1 || eased < 1 {
		p.AnimationFrameRate(60)
	}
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

// paintTableSourceSlot paints the raw table's slot exactly as a picture's: its
// surface, the accent tint and, when the block is picked, the outline. A
// selected table is a selected block, whether it shows its grid or its source.
func (e *Editor) paintTableSourceSlot(l *leaf, v *leafView) {
	e.paintSlot(e.painterBox(e.tableSourceSlot(l, v)), e.blockSelected(l))
}
