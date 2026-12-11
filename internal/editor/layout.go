package editor

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/cache"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/markdown/images"
	"hash/fnv"
)

// A block's height, once measured at a width, is remembered. The layout still
// estimates the blocks it never shaped, but an estimate that a later layout
// replaces with a measurement moves the whole document under the reader, which
// is what the page's own jumps were: the height it was showing had never been
// measured, and every relayout settled it a little further.
//
// The key is the block's own text with the width and type it was set in, so a
// rewritten block is measured again and an unchanged one is never estimated
// twice.
type heightCache struct {
	entries *cache.LRU[heightKey, float32]
}

type heightKey struct {
	text  uint64
	width float32
	size  float32
	lh    float32
	kind  leafKind
}

// heightCacheLimit bounds the map: a very long editing session should not grow
// it without end. The bound now evicts the least recently measured block, which
// costs only the estimate that block would have saved, instead of dropping
// every height the session had.
const heightCacheLimit = 1 << 15

func (e *Editor) heightKey(l *leaf) heightKey {
	h := fnv.New64a()
	if src := e.Source(); l.start >= 0 && l.end <= len(src) && l.start <= l.end {
		h.Write([]byte(src[l.start:l.end]))
	}
	return heightKey{text: h.Sum64(), width: l.w, size: e.lk.size, lh: e.lk.lh, kind: l.kind}
}

// measuredHeight is the height a block took the last time it was shaped.
func (e *Editor) measuredHeight(l *leaf) (float32, bool) {
	if e == nil || l == nil || e.heights.entries == nil {
		return 0, false
	}
	return e.heights.entries.Get(e.heightKey(l))
}

// rememberHeight records what a shaped block measured.
func (e *Editor) rememberHeight(l *leaf, h float32) {
	if e == nil || l == nil || h <= 0 {
		return
	}
	if e.heights.entries == nil {
		e.heights.entries = cache.New[heightKey, float32](heightCacheLimit)
	}
	e.heights.entries.Put(e.heightKey(l), h)
}

// RangeRect returns the rect a document range covers in the window this
// frame, from the document's current layout. It is the rect an overlay
// anchored to that range must be placed against, and it is derived again on
// every call: an editor whose page scrolled has no rect to remember.
//
// ok is false when the range has no visible row — scrolled out of the
// viewport, or in a document that is no longer laid out — so an overlay
// dismisses instead of keeping a rect from before the scroll.
func (e *Editor) RangeRect(from, to int) (ui.Rect, bool) {
	r, ok := e.rangeRectDocument(from, to)
	if !ok {
		return ui.Rect{}, false
	}
	// The leaves are laid out in the page's own coordinates; the scroll
	// decides which band of them the reader can see.
	top := e.scroll.Y
	if e.viewH <= 0 || r.Y+r.H <= top || r.Y >= top+e.viewH {
		return ui.Rect{}, false
	}
	return ui.Rect{X: e.elemRect.X + r.X, Y: e.elemRect.Y + r.Y, W: r.W, H: r.H}, true
}

// rangeRectDocument is RangeRect in the page's coordinates, before the scroll.
func (e *Editor) rangeRectDocument(from, to int) (ui.Rect, bool) {
	e.layoutIfNeeded()
	if from > to {
		from, to = to, from
	}
	from = max(from, 0)
	to = min(to, len(e.Source()))
	if from == to {
		return e.caretRect(from)
	}
	var out ui.Rect
	found := false
	for _, u := range e.units() {
		v := u.view
		if v == nil || v.layout == nil || u.end <= from || u.start >= to {
			continue
		}
		rel0, rel1 := max(from, u.start)-u.lineStart, min(to, u.end)-u.lineStart
		for _, p := range v.disp.pieces {
			// Hidden syntax has no visible run of its own: the range's rect is
			// what the reader sees, not the bytes the link is written with.
			if p.kind == pDeco || p.s1 <= rel0 || p.s0 >= rel1 {
				continue
			}
			d0, d1 := p.d0, p.d1
			if p.s0 < rel0 {
				if d, ok := v.disp.srcToDisp(rel0); ok {
					d0 = max(d0, d)
				}
			}
			if p.s1 > rel1 {
				if d, ok := v.disp.srcToDisp(rel1); ok {
					d1 = min(d1, d)
				}
			}
			if d1 <= d0 {
				continue
			}
			for _, r := range v.layout.SelectionRects(ui.TextInputRange{Start: d0, End: d1}) {
				r.X += unitTextX(u, v)
				r.Y += u.y + v.ty
				out, found = unionRect(out, r), true
			}
		}
	}
	if found {
		return out, true
	}
	// A range the layout has no text run for — the inside of an object, say —
	// still has a row: the overlay stands by its caret rather than nowhere.
	return e.caretRect(from)
}

// OffsetAt returns the source offset at an editor-local point, or -1 when the
// point is outside the document: the conversion a host makes once, when it
// opens an overlay, so the overlay can carry a document anchor afterwards.
func (e *Editor) OffsetAt(x, y float32) int {
	if e.viewH <= 0 {
		return -1
	}
	return e.hitTest(x, y)
}

// LayoutMemorySnapshot reports editor-owned source and layout state without
// exposing MyGo types or the renderer's decoded assets.
type LayoutMemorySnapshot struct {
	SourceBytes          int
	Leaves               int
	VirtualLayout        bool
	ImageCandidateLeaves int
	ImageAssetViews      int
}

// ImageMemoryHandle is the narrow diagnostics contract implemented by the
// UI adapter's decoded image handle. It deliberately exposes no bitmap.
type ImageMemoryHandle interface {
	Loaded() bool
	ApproxPixelBytes() int64
}

func (e *Editor) LayoutMemorySnapshot() LayoutMemorySnapshot {
	if e == nil {
		return LayoutMemorySnapshot{}
	}
	snapshot := LayoutMemorySnapshot{
		SourceBytes:   len(e.Source()),
		Leaves:        len(e.leaves),
		VirtualLayout: e.virtualLayout(),
	}
	for _, leaf := range e.leaves {
		if leafMayContainImage(e.Source(), leaf) {
			snapshot.ImageCandidateLeaves++
		}
		if leaf.view != nil && leaf.view.hasImageAsset() {
			snapshot.ImageAssetViews++
		}
	}
	for _, view := range e.views {
		if view != nil && view.hasImageAsset() {
			snapshot.ImageAssetViews++
		}
	}
	return snapshot
}

// ImageMemoryHandles returns unique retained image resources through their
// backend-neutral diagnostics contract. UI objects remain owned by the adapter.
func (e *Editor) ImageMemoryHandles() []ImageMemoryHandle {
	if e == nil {
		return nil
	}
	seen := make(map[ImageMemoryHandle]struct{})
	add := func(asset ImageMemoryHandle) {
		if asset != nil {
			seen[asset] = struct{}{}
		}
	}
	addView := func(view *leafView) {
		if view == nil {
			return
		}
		if view.block != nil {
			add(view.block.asset)
		}
		for _, piece := range view.disp.pieces {
			if piece.obj != nil {
				add(piece.obj.asset)
			}
		}
	}
	for _, leaf := range e.leaves {
		addView(leaf.view)
	}
	for _, view := range e.views {
		addView(view)
	}
	e.dataImageAssets.Range(func(asset *images.Asset) { add(asset) })
	assets := make([]ImageMemoryHandle, 0, len(seen))
	for asset := range seen {
		assets = append(assets, asset)
	}
	return assets
}

// MemorySnapshot is a point-in-time estimate of image memory retained by
// the editor. Pixel bytes exclude allocator overhead and GPU copies.
type MemorySnapshot struct {
	SourceBytes          int
	Leaves               int
	VirtualLayout        bool
	ImageCandidateLeaves int
	ImageAssetViews      int
	ImageAssets          int
	LoadedImageAssets    int
	ImagePixelBytes      int64
}

// CollectMemorySnapshot combines editor layout counts with UI-owned decoded
// image handle accounting. The component never exposes mutable bitmaps.
func CollectMemorySnapshot(e *Editor) MemorySnapshot {
	if e == nil {
		return MemorySnapshot{}
	}
	layout := e.LayoutMemorySnapshot()
	out := MemorySnapshot{
		SourceBytes:          layout.SourceBytes,
		Leaves:               layout.Leaves,
		VirtualLayout:        layout.VirtualLayout,
		ImageCandidateLeaves: layout.ImageCandidateLeaves,
		ImageAssetViews:      layout.ImageAssetViews,
	}
	for _, asset := range e.ImageMemoryHandles() {
		out.ImageAssets++
		if asset.Loaded() {
			out.LoadedImageAssets++
		}
		out.ImagePixelBytes += asset.ApproxPixelBytes()
	}
	return out
}

// MemorySnapshot reports retained editor and image memory through the UI
// component contract, without exposing mutable bitmap handles.
func (e *Editor) MemorySnapshot() MemorySnapshot {
	if e == nil {
		return MemorySnapshot{}
	}
	return CollectMemorySnapshot(e)
}

// blockFadeReach is a shallow band over a block: a code line's or a picture
// slot's own edge is close to the ink it cuts, and the page is never far.
const blockFadeReach float32 = 16

// horizontalOverflowFade marks the side a block's content continues on when
// the block scrolls sideways: an unbreakable code line, or the Markdown a
// picture slot scrolls across. Tables keep their own fade against the table's
// viewport, and a leaf's vertical scroll is the document's, which the page
// header already fades.
func (e *Editor) horizontalOverflowFade(c *ui.Context, page ui.Rect) {
	if page.W <= 0 || page.H <= 0 {
		return
	}
	for _, l := range e.paintVisibleSpan(e.scroll.Y, e.scroll.Y+e.viewH) {
		if l.kind == kTable || l.h <= 0 {
			continue
		}
		// A picture's open Markdown and a table's raw source scroll inside
		// their slot, not across the block's viewport: the band marks the
		// slot's cut side, and is the slot's own surface where it thins.
		vp := e.blockContainerBox(l)
		content := blockContentWidth(l)
		if vp.W <= 0 || content <= vp.W+0.5 {
			continue
		}
		left, right := edgefade.Cut(l.horizontal.Offset, content-vp.W, true)
		if !left && !right {
			continue
		}
		top := page.Y + vp.Y - e.scroll.Y
		bottom := min(top+vp.H, page.Y+page.H)
		top = max(top, page.Y)
		if bottom-top <= 0 {
			continue
		}
		box := ui.Rect{X: page.X + vp.X, Y: top, W: vp.W, H: bottom - top}
		tint := theme.Paper(e.lk.dark)
		slot := false
		if _, ok := e.slotContainerBox(l); ok {
			slot = true
			// The slot is opaque, so the band is the slot's own surface: the
			// fill, and the selection tint a selected slot wears over it.
			tint = theme.Slot(e.lk.dark)
			if e.blockSelected(l) {
				tint = e.lk.accent.Alpha(imageSlotSelectionFill).Over(tint)
			}
		} else if l.kind == kCode {
			tint = e.lk.panel.Over(tint)
		}
		fade := edgefade.Fade{
			Edges: edgefade.Edges{Left: left, Right: right},
			Reach: blockFadeReach,
			Tint:  tint,
		}
		if slot || l.view != nil && l.view.panel {
			// The band belongs to the content: it stays inside the
			// container's own box, so the fade never paints over a corner
			// the container draws.
			fade.Clip, fade.ClipRadius = e.blockContainerClip(l, box)
		}
		ui.Overlay(c, func() {
			edgefade.Show(c, box, fade)
		})
	}
}
