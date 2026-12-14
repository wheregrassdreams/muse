package editor

import (
	"github.com/egoist/mygo/ui"
	syntax "github.com/wheregrassdreams/muse-editor/markdown/syntax"
	"github.com/wheregrassdreams/tarn/cache"
	media "github.com/wheregrassdreams/tarn/internal/editor/blocks/media"
	"github.com/wheregrassdreams/tarn/internal/editor/render"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/markdown/images"
	texmath "github.com/wheregrassdreams/tarn/markdown/render/math"
	"hash/fnv"
	"sort"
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
	top := e.contentScroll()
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
func (e *Editor) horizontalOverflowFade(page ui.Rect) {
	if page.W <= 0 || page.H <= 0 {
		return
	}
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, l := range e.paintVisibleSpan(e.scroll.Y(), e.scroll.Y()+e.viewH) {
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
		top := page.Y + vp.Y - e.scroll.Y()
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
		ui.Overlay(func() {
			edgefade.Show(box, fade)
		})
	}
}

// renderSourceTokens keeps each piece byte-for-byte tied to the same source
// bytes. Syntax owns lexical ranges; the render package maps token kinds to
// the configured presentation palette.
func renderSourceTokens(b *builder, offset int, text string, tokens []syntax.SourceToken, base ui.Span) {
	portable := make([]render.SourceToken, 0, len(tokens))
	for _, token := range tokens {
		portable = append(portable, render.SourceToken{Start: token.Start, End: token.End, Kind: render.SourceTokenKind(token.Kind)})
	}
	for _, run := range render.ProjectSourceTokens(len(text), portable, base, b.e.lk.code) {
		b.codeRun(offset+run.Start, offset+run.End, run.Style)
	}
}

func normalizeSourceRevealRanges(in []Range) []Range {
	less := func(a, b Range) bool {
		return a.Start < b.Start || a.Start == b.Start && a.End < b.End
	}
	for i, r := range in {
		if r.End < r.Start || i > 0 && less(r, in[i-1]) {
			return normalizeRanges(in)
		}
	}
	if len(in) == 0 {
		return nil
	}
	out := make([]Range, 0, len(in))
	for _, r := range in {
		if r.End < r.Start {
			r.Start, r.End = r.End, r.Start
		}
		if r.Start == r.End {
			continue
		}
		if n := len(out); n > 0 && r.Start < out[n-1].End {
			if r.End > out[n-1].End {
				out[n-1].End = r.End
			}
			continue
		}
		out = append(out, r)
	}
	return out
}

// sourceRangeTargeted reports whether a selection or active search match
// overlaps source syntax. Caret reveal remains caller-specific because some
// source objects open only when the caret is inside their body.
func sourceRangeTargeted(e *Editor, s, end int, tableCell bool) bool {
	if e == nil || end <= s {
		return false
	}
	if selectionReveals(e, s, end, tableCell) {
		return true
	}
	return sourceRangeSearched(e, s, end)
}

// sourceRangeSearched reports whether a search found something in the block:
// its source shows so the match can be read. It is the reveal a picture block
// keeps (see builder.objectOpen): a picture shows its picture, but a search
// still shows what it found.
func sourceRangeSearched(e *Editor, s, end int) bool {
	if e == nil || end <= s || len(e.sourceRevealRanges) == 0 {
		return false
	}
	// The index is sorted and non-overlapping, so this remains logarithmic
	// even for large result sets while layout visits each visible leaf.
	i := sort.Search(len(e.sourceRevealRanges), func(i int) bool {
		return e.sourceRevealRanges[i].End > s
	})
	return i < len(e.sourceRevealRanges) && e.sourceRevealRanges[i].Start < end
}

func sourceRangeRevealed(e *Editor, s, end int, tableCell bool, caret int) bool {
	return caret >= s && caret <= end || sourceRangeTargeted(e, s, end, tableCell)
}

// sourceRevealFingerprint identifies the active matches that touch one leaf.
// Views for unaffected leaves stay reusable during incremental search edits.
func (e *Editor) sourceRevealFingerprint(s, end int) uint64 {
	if e == nil || end <= s || len(e.sourceRevealRanges) == 0 {
		return 0
	}
	i := sort.Search(len(e.sourceRevealRanges), func(i int) bool {
		return e.sourceRevealRanges[i].End > s
	})
	const offset = uint64(1469598103934665603)
	const prime = uint64(1099511628211)
	h := offset
	found := false
	for ; i < len(e.sourceRevealRanges) && e.sourceRevealRanges[i].Start < end; i++ {
		r := e.sourceRevealRanges[i]
		if r.End <= s {
			continue
		}
		found = true
		for _, n := range [...]uint64{uint64(max(r.Start, s) - s), uint64(min(r.End, end) - s)} {
			for shift := uint(0); shift < 64; shift += 8 {
				h ^= uint64(byte(n >> shift))
				h *= prime
			}
		}
	}
	if !found {
		return 0
	}
	return h
}

// selectionReveals reports whether the editor's nonempty source selection
// overlaps a syntax range. Cell text selection can reveal inline syntax;
// ranges represented as a table structure keep their grid rendering.
func selectionReveals(e *Editor, s, end int, tableCell bool) bool {
	if e == nil {
		return false
	}
	if e.block != nil {
		for _, r := range e.SelectionRanges() {
			if r.Start < end && r.End > s {
				return true
			}
		}
		return false
	}
	a, z := e.textSelectionRange()
	if a == z {
		return false
	}
	if tableCell {
		for _, t := range e.leaves {
			if t.kind != kTable || e.tableStructureSelection(t) == nil {
				continue
			}
			if s >= t.lineStart && end <= blockEnd(e.Source(), t) {
				return false
			}
		}
	}
	return a < end && z > s
}

// quoteDepth is the number of source-backed quotation markers carried by a
// leaf. A callout is a quotation with an additional semantic projection.
func quoteDepth(l *leaf) int {
	if l == nil {
		return 0
	}
	n := 0
	for _, c := range l.conts {
		if c.kind == cQuote {
			n++
		}
	}
	return n
}

// quoteSourcePrefixes returns the Markdown prefix range on each physical
// source line represented by l. The first line can also contain list or
// indentation syntax; later lines use the parser's quoted continuation
// prefix. These ranges describe real source, independently of whether the
// current view exposes it.
func quoteSourcePrefixes(e *Editor, l *leaf) []Range {
	depth := quoteDepth(l)
	if e == nil || l == nil || depth == 0 {
		return nil
	}
	firstEnd := min(lineEndAt(e.Source(), l.lineStart), max(l.start, l.lineStart))
	var out []Range
	if prefixHasQuotes(e.Source(), l.lineStart, firstEnd, depth) {
		out = append(out, Range{Start: l.lineStart, End: firstEnd})
	}
	if l.id >= 0 {
		for _, in := range e.p.Parser().Inlines(l.id) {
			if in.Kind != syntax.IncrementalSoftBreak && in.Kind != syntax.IncrementalLineBreak {
				continue
			}
			s, z, ok := quotePrefixForBreak(e.Source(), in.Start, in.End, depth)
			if ok {
				out = append(out, Range{Start: s, End: z})
			}
		}
	}
	return out
}

func prefixHasQuotes(src string, start, end, depth int) bool {
	if depth == 0 || end <= start {
		return false
	}
	n := 0
	for i := start; i < end; i++ {
		if src[i] == '>' {
			n++
		}
	}
	return n >= depth
}

func leadingQuotePrefixEnd(src string, start, end, depth int) (int, bool) {
	p := start
	for n := 0; n < depth; n++ {
		for p < end && (src[p] == ' ' || src[p] == '\t') {
			p++
		}
		if p >= end || src[p] != '>' {
			return 0, false
		}
		p++
		for p < end && (src[p] == ' ' || src[p] == '\t') {
			p++
		}
	}
	return p, true
}

func (e *Editor) quotePrefixOpen(l *leaf) bool {
	if l == nil {
		return false
	}
	return e.quotePrefixOpenAt(l, e.revealCaret()-l.lineStart)
}

func (e *Editor) quotePrefixOpenAt(l *leaf, rel int) bool {
	// Most document leaves are not inside a quote. Avoid checking callout and
	// quoted source prefixes for them during every virtual layout pass.
	if l == nil || quoteDepth(l) == 0 {
		return false
	}
	caret := -1
	if rel >= 0 {
		caret = l.lineStart + rel
	}
	if e.calloutHeaderSourceOpenAt(l, caret) {
		return true
	}
	for _, r := range quoteSourcePrefixes(e, l) {
		if caret >= r.Start && caret < r.End || sourceRangeTargeted(e, r.Start, r.End, false) {
			return true
		}
	}
	return false
}

func (e *Editor) quotePrefixShift(l *leaf) float32 {
	if e.containerPrefixOpen(l) {
		return e.indentOf(l.conts)
	}
	return e.quoteIndentOf(l.conts)
}

func (e *Editor) quoteIndentOf(conts []cont) float32 {
	var shift float32
	for _, c := range conts {
		if c.kind == cQuote {
			if isCalloutContainer(c) {
				shift += e.lk.size * 1.4
			} else {
				shift += e.lk.size * quoteIndent
			}
		}
	}
	return shift
}

func quotePrefixForBreak(src string, start, end, depth int) (int, int, bool) {
	if depth == 0 || start >= end {
		return 0, 0, false
	}
	p := start
	for p < end && src[p] != '\n' {
		p++
	}
	if p < end {
		p++
	}
	if p >= end {
		return 0, 0, false
	}
	q, ok := leadingQuotePrefixEnd(src, p, end, depth)
	if !ok {
		return 0, 0, false
	}
	return p, q, true
}

// containerPrefixRange returns a container's source prefix on the first line
// it opens: indentation, list/quote/footnote markers, and their separator.
func containerPrefixRange(l *leaf) (int, int, bool) {
	if l == nil || len(l.firstOf) == 0 || l.isLine() || l.kind == kTable || l.table != nil {
		return 0, 0, false
	}
	return l.lineStart, l.start, l.lineStart < l.start
}

// editablePrefixRange returns source syntax that becomes navigable when a
// caret moves left from the first rendered character. List/container markers
// already use this rule; headings opt in through HeadingMarkerReveal.
func (e *Editor) editablePrefixRange(l *leaf) (int, int, bool) {
	if l == nil {
		return 0, 0, false
	}
	if l.kind == kHeading && e.opts.HeadingMarkerReveal {
		return l.lineStart, l.start, l.lineStart < l.start
	}
	return containerPrefixRange(l)
}

func itemPrefixRange(l *leaf) (int, int, bool) {
	if l == nil || !l.opensItem() {
		return 0, 0, false
	}
	return containerPrefixRange(l)
}

func (e *Editor) containerPrefixOpen(l *leaf) bool {
	s, end, ok := containerPrefixRange(l)
	if !ok {
		return false
	}
	caret := e.revealCaret()
	return caret >= s && caret < end && e.revealFor(l, caret) >= 0 ||
		sourceRangeTargeted(e, s, end, false)
}

func (e *Editor) itemPrefixOpen(l *leaf) bool {
	if _, _, ok := itemPrefixRange(l); !ok {
		return false
	}
	return e.containerPrefixOpen(l)
}

func (b *builder) containerPrefixRevealed(s, end, lineEnd int) bool {
	return b.reveal >= s && b.reveal < end || sourceRangeTargeted(b.e, s, end, false)
}

func (e *Editor) visibleRenderBlocks(resources *editorRenderResources) []render.Block {
	if e == nil || resources == nil {
		return nil
	}
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	e.layoutIfNeeded()
	top := e.contentScroll() - 40
	bottom := e.contentScroll() + e.viewH + 40
	if e.viewH <= 0 {
		bottom = e.docH
	}
	visible := e.paintVisibleSpan(top, bottom)
	blocks := render.ProjectCallouts(e.calloutLines(visible), top, bottom)
	for _, leaf := range visible {
		if leaf.kind == kTable && leaf.tab != nil {
			for _, row := range leaf.tab.rows {
				for _, cell := range row {
					blocks = append(blocks, e.visibleRenderBlock(cell, resources)...)
				}
			}
			continue
		}
		blocks = append(blocks, e.visibleRenderBlock(leaf, resources)...)
	}
	return blocks
}

func (e *Editor) visibleRenderBlock(leaf *leaf, resources *editorRenderResources) []render.Block {
	if leaf == nil {
		return nil
	}
	var blocks []render.Block
	view := leaf.view
	if view == nil {
		return nil
	}
	if view.layout != nil && view.diagramModel == nil {
		w, h := view.layout.Size()
		blocks = append(blocks, render.Block{
			Kind:   render.TextBlock,
			Bounds: ui.Rect{X: leaf.x, Y: leaf.y, W: max(w, leaf.w), H: max(h, leaf.h)},
			Layout: view.layout, TextX: leaf.x - blockScrollOffset(leaf) + view.tx, TextY: leaf.y + view.ty,
		})
	}
	if view.block != nil {
		object := view.block
		object.refreshAssetBitmap()
		bounds := ui.Rect{X: leaf.x - blockScrollOffset(leaf) + view.bx, Y: leaf.y + view.by, W: object.w, H: object.h}
		switch {
		case object.embed != nil:
			children := object.embed.visibleRenderBlocks(resources)
			blocks = append(blocks, render.Block{Kind: render.EmbedBlock, Bounds: bounds, Children: children, Label: object.embedBlocked})
		case object.bmp != nil:
			blocks = append(blocks, render.Block{Kind: render.ImageBlock, Bounds: bounds, Resource: resources.addImage(object.bmp), Alt: object.alt})
		case object.math != nil:
			blocks = append(blocks, render.Block{Kind: render.MathBlock, Bounds: bounds, Resource: resources.addMath(object.math, e.lk.dark, e.lk.font, e.mathRenderer)})
		case object.embedBlocked != "":
			blocks = append(blocks, render.Block{Kind: render.EmbedBlock, Bounds: bounds, Label: object.embedBlocked})
		}
	}
	if view.diagramModel != nil {
		box, _ := e.diagramBox(leaf, view, 0, 0)
		blocks = append(blocks, render.Block{Kind: render.DiagramBlock, Bounds: box, Resource: resources.addDiagram(e.diagramVisual(view.diagramModel))})
	}
	return blocks
}

func (e *Editor) renderStyle() render.Style {
	return render.Style{
		Dark: e.lk.dark, Text: e.lk.text, Muted: e.lk.muted, Accent: e.lk.accent,
		Panel: e.lk.panel, Border: e.lk.border, Selection: e.lk.selection,
		Caret: e.lk.caret, QuoteBar: e.lk.quoteBar, Font: e.lk.font,
		Mono: e.lk.mono, HeadingFont: e.lk.headingFont,
		BodyWeight: e.lk.bodyWeight, MonoWeight: e.lk.monoWeight,
		FontSize: e.lk.size, LineHeight: e.lk.lh,
		Heading: e.lk.heading, Marker: e.lk.marker, Link: e.lk.link, LinkHover: e.lk.linkHover,
		InlineCodeText: e.lk.codeText, InlineCodeBackground: e.lk.codeBg, MarkBackground: e.lk.markBg,
	}
}

// editorRenderResources is a frame-scoped set of visible assets. It stores
// only decoded presentation values and is discarded as soon as Paint returns.
type editorRenderResources struct {
	next         render.ResourceID
	images       map[render.ResourceID]*ui.Bitmap
	maths        map[render.ResourceID]render.MathVisual
	mathSources  map[render.ResourceID]*texmath.Raster
	mathPainters map[render.ResourceID]MathRenderer
	diagrams     map[render.ResourceID]markdownui.Diagram
}

// editorRenderScratch owns reusable frame and resource buffers. The host
// resets it under paintMu and render borrows the slices only for Paint.
type editorRenderScratch struct {
	blocks     []render.Block
	behind     []render.Overlay
	inFront    []render.Overlay
	clip       ui.Rect
	clipRadius float32
	resources  editorRenderResources
}

func (s *editorRenderScratch) reset() {
	s.blocks = s.blocks[:0]
	s.behind = s.behind[:0]
	s.inFront = s.inFront[:0]
	s.clip = ui.Rect{}
	s.clipRadius = 0
	s.resources.reset()
}

func (s *editorRenderScratch) addBlock(block render.Block) {
	if s.clip.W > 0 && s.clip.H > 0 && block.Clip.W == 0 {
		block.Clip, block.ClipRadius = s.clip, s.clipRadius
	}
	s.blocks = append(s.blocks, block)
}

func (s *editorRenderScratch) addOverlay(overlay render.Overlay, front bool) {
	if s.clip.W > 0 && s.clip.H > 0 {
		if overlay.Clip.W > 0 && overlay.Clip.H > 0 {
			x1, y1 := max(s.clip.X, overlay.Clip.X), max(s.clip.Y, overlay.Clip.Y)
			x2, y2 := min(s.clip.X+s.clip.W, overlay.Clip.X+overlay.Clip.W), min(s.clip.Y+s.clip.H, overlay.Clip.Y+overlay.Clip.H)
			if x2 <= x1 || y2 <= y1 {
				return
			}
			overlay.Clip = ui.Rect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}
			overlay.ClipRadius = 0
		} else {
			overlay.Clip, overlay.ClipRadius = s.clip, s.clipRadius
		}
	}
	if front {
		s.inFront = append(s.inFront, overlay)
	} else {
		s.behind = append(s.behind, overlay)
	}
}

func (s *editorRenderScratch) snapshot(e *Editor, viewport ui.Rect, style render.Style) render.RenderSnapshot {
	return render.RenderSnapshot{
		Revision: e.Session.Revision(), Viewport: viewport, Style: style,
		Behind: s.behind, Blocks: s.blocks, InFront: s.inFront,
	}
}

func (e *Editor) addRenderOverlay(overlay render.Overlay, front bool) {
	e.renderScratch.addOverlay(overlay, front)
}

func (r *editorRenderResources) reset() {
	r.next = 0
	if r.images != nil {
		clear(r.images)
	} else {
		r.images = make(map[render.ResourceID]*ui.Bitmap)
	}
	if r.maths != nil {
		clear(r.maths)
	} else {
		r.maths = make(map[render.ResourceID]render.MathVisual)
	}
	if r.mathSources != nil {
		clear(r.mathSources)
	} else {
		r.mathSources = make(map[render.ResourceID]*texmath.Raster)
	}
	if r.mathPainters != nil {
		clear(r.mathPainters)
	} else {
		r.mathPainters = make(map[render.ResourceID]MathRenderer)
	}
	if r.diagrams != nil {
		clear(r.diagrams)
	} else {
		r.diagrams = make(map[render.ResourceID]markdownui.Diagram)
	}
}

func (r *editorRenderResources) id() render.ResourceID {
	r.next++
	return r.next
}

func (r *editorRenderResources) addImage(bitmap *ui.Bitmap) render.ResourceID {
	id := r.id()
	r.images[id] = bitmap
	return id
}

func (r *editorRenderResources) addMath(raster *texmath.Raster, dark bool, font string, painter MathRenderer) render.ResourceID {
	id := r.id()
	if painter == nil {
		r.maths[id] = media.MathVisualFor(raster, dark, font)
	}
	r.mathSources[id] = raster
	r.mathPainters[id] = painter
	return id
}

func (r *editorRenderResources) addDiagram(painter markdownui.Diagram) render.ResourceID {
	id := r.id()
	r.diagrams[id] = painter
	return id
}

func (r *editorRenderResources) Image(id render.ResourceID) (*ui.Bitmap, bool) {
	bitmap, ok := r.images[id]
	return bitmap, ok && bitmap != nil
}

func (r *editorRenderResources) Math(id render.ResourceID, _ bool, _ string) (render.MathVisual, bool) {
	visual, ok := r.maths[id]
	return visual, ok && visual != nil
}

func (r *editorRenderResources) DrawMath(p *ui.Painter, rect ui.Rect, id render.ResourceID, dark bool, font string) bool {
	if painter, source := r.mathPainters[id], r.mathSources[id]; painter != nil && source != nil {
		painter(p, rect, source, dark, font)
		return true
	}
	return false
}

func (r *editorRenderResources) Diagram(id render.ResourceID) (render.DiagramVisual, bool) {
	painter, ok := r.diagrams[id]
	return painter, ok
}

func (r *editorRenderResources) ports() render.Resources {
	return render.Resources{Images: r, Math: r, Diagrams: r}
}

// This file holds the helpers of carryViews, which keeps the measurements a
// leaf took on one frame for the frame after an edit.

// carryLeafView gives l the measurements of o, the leaf of the previous
// parse that showed the same block: its view, its grid, the height it was
// last laid out at, and its horizontal origin. The caller establishes that
// the two leaves show the same thing (sameLeaf for an edit in place,
// sameMovedLeaf for one the edit moved); the view is only treated as the
// leaf's own by e.view while its parameters still match.
func carryLeafView(o, l *leaf) {
	l.horizontal = o.horizontal
	l.view, l.geom = o.view, o.geom
	// The height is an estimate until the leaf is shaped again: it is what
	// the leaf took where it was last laid out.
	l.h = o.h
	if l.tab == nil || o.tab == nil || !sameTableShape(o.tab, l.tab) {
		return
	}
	for r, row := range l.tab.rows {
		for c, cell := range row {
			cell.view = o.tab.rows[r][c].view
		}
	}
}

// sameTableShape reports whether two tables have the same rows and cells.
// A leaf matched across an edit has the same table source; the check keeps
// carryLeafView within the cells both tables have.
func sameTableShape(a, b *table) bool {
	if len(a.rows) != len(b.rows) {
		return false
	}
	for r, row := range a.rows {
		if len(row) != len(b.rows[r]) {
			return false
		}
	}
	return true
}

// sameMovedLeaf reports whether a leaf of the parse before an edit and one
// of the parse after it show the same block, moved by the edit: the same
// kind and presentation flags, the same span shape, the same container
// path, and the same bytes.
//
// It is sameLeaf relaxed twice, for the two things the parser renumbers
// when an edit adds or removes a block. A leaf's id is its block's index in
// the parse, so every block after the edit gets a new one; its containers'
// ids move the same way, and a container that started before the edit no
// longer starts at the same offset from a leaf the edit pushed down. Those
// fields identify a block, not what it shows, so they are left out here. The
// line start, which the caller checks against the byte length of the edit,
// is what places the block; the container path below is what surrounds it.
func sameMovedLeaf(oldSrc, src string, o, l *leaf) bool {
	if o.kind != l.kind || o.level != l.level ||
		o.fenced != l.fenced || o.pending != l.pending || o.setext != l.setext ||
		o.frontMatter != l.frontMatter || o.whole != l.whole {
		return false
	}
	// The editable span and the prefix before it keep their shape when the
	// block's own bytes do: an edit that changed either changed the text,
	// which is compared last.
	if o.end-o.start != l.end-l.start ||
		o.syntaxStart-o.lineStart != l.syntaxStart-l.lineStart ||
		len(o.codeLines()) != len(l.codeLines()) {
		return false
	}
	if (o.tab == nil) != (l.tab == nil) ||
		(o.tab != nil && !sameTableShape(o.tab, l.tab)) {
		return false
	}
	if len(o.conts) != len(l.conts) {
		return false
	}
	for i, a := range o.conts {
		b := l.conts[i]
		if a.kind != b.kind || a.alert != b.alert || a.title != b.title ||
			a.ordered != b.ordered || a.num != b.num || a.marker != b.marker ||
			a.tight != b.tight || a.depth != b.depth ||
			a.task != b.task || a.label != b.label {
			return false
		}
	}
	return sameText(oldSrc, src, o, l)
}

// htmlBlockDisplay adapts the render package's detached HTML projection into
// editor-owned pieces and image objects. Source and object lifetimes remain
// owned by the editor host.
func htmlBlockDisplay(b *builder, l *leaf) {
	lines := l.codeLines()
	input := make([]render.HTMLLine, 0, len(lines))
	for _, line := range lines {
		input = append(input, render.HTMLLine{Offset: line.off, Text: line.text})
	}
	for _, segment := range render.ProjectHTMLBlock(input, b.e.lk.renderStyle(), b.fontSize) {
		switch segment.Kind {
		case render.HTMLText:
			b.spanRun(segment.SourceStart, segment.SourceEnd, segment.Style)
		case render.HTMLAtom:
			b.spanAtom(segment.SourceStart, segment.SourceEnd, segment.Text, segment.Style)
		case render.HTMLImage:
			obj := b.e.sizedImage(segment.ImageSource, segment.Alt, media.ImageSize{
				Width: segment.ImageWidth, Height: segment.ImageHeight, Zoom: segment.ImageZoom,
			}, b.width, false)
			if obj != nil {
				obj.imageSource = media.ImageSource{From: segment.SourceStart, To: segment.SourceEnd, Syntax: media.ImageSyntaxHTML}
				obj.width = obj.w
				b.e.applyImagePreview(obj, segment.SourceStart, segment.SourceEnd)
			}
			b.atomSpan(segment.SourceStart, segment.SourceEnd, "", segment.Style, obj)
		}
	}
}

// imgSize is the source-facing image size hint used by the editor's layout
// model. Parsing the HTML tag itself belongs to the render presentation API.
type imgSize struct{ w, h, zoom float32 }

func imgTag(tag string) (src, alt string, size imgSize, ok bool) {
	src, alt, requested, ok := render.HTMLImageTag(tag)
	if !ok {
		return "", "", imgSize{}, false
	}
	return src, alt, imgSize{w: requested.Width, h: requested.Height, zoom: requested.Zoom}, true
}

// htmlTagStyle adapts the editor's inline style flags to the neutral style
// value owned and interpreted by the render package.
func htmlTagStyle(name, tag string, style istyle) istyle {
	styled := render.HTMLTagStyle(name, tag, render.InlineStyle{
		Bold: style.bold, Italic: style.italic, Strike: style.strike, Code: style.code,
		Mono: style.mono, Link: style.link, Tag: style.tag, Under: style.under,
		Mark: style.mark, Sup: style.sup, Sub: style.sub, Kbd: style.kbd,
		LinkHover: style.linkHover, LinkInvalid: style.linkInvalid,
		CodeJoined: style.codeJoined, Marker: style.marker, Muted: style.muted,
		Heading: style.heading, Color: style.color, Background: style.bg,
	})
	style.bold, style.italic, style.strike, style.code = styled.Bold, styled.Italic, styled.Strike, styled.Code
	style.mono, style.link, style.tag, style.under = styled.Mono, styled.Link, styled.Tag, styled.Under
	style.mark, style.sup, style.sub, style.kbd = styled.Mark, styled.Sup, styled.Sub, styled.Kbd
	style.linkHover, style.linkInvalid = styled.LinkHover, styled.LinkInvalid
	style.codeJoined, style.marker, style.muted = styled.CodeJoined, styled.Marker, styled.Muted
	style.heading, style.color, style.bg = styled.Heading, styled.Color, styled.Background
	return style
}
