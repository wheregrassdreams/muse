package editor

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	mygotransfer "github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	syntax "github.com/wheregrassdreams/muse-editor/markdown/syntax"
	"github.com/wheregrassdreams/muse-editor/text/input"
	"github.com/wheregrassdreams/muse-editor/text/layout"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	blockcopy "github.com/wheregrassdreams/tarn/internal/copy"
	media "github.com/wheregrassdreams/tarn/internal/editor/blocks/media"
	editormenu "github.com/wheregrassdreams/tarn/internal/editor/menu"
	render "github.com/wheregrassdreams/tarn/internal/editor/render"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/transfer"
	"github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
	"github.com/wheregrassdreams/tarn/internal/ui/pageshell"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/actionbutton"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/blockactions"
	"github.com/wheregrassdreams/tarn/internal/ui/zlayers"
	"github.com/wheregrassdreams/tarn/markdown/images"
)

// dropVaultItem inserts an Obsidian-style wiki link for a vault item dragged
// from Muse's tree. Links use the visible name, not an absolute filesystem path.
func (e *Editor) dropVaultItem(item transfer.VaultItem) {
	path := item.Path
	if path == "" {
		path = item.Name
	}
	target := strings.TrimSpace(item.Name)
	if target == "" {
		target = filepath.Base(path)
	}
	if path != "" && strings.TrimSpace(e.opts.AssetRoot) != "" {
		if rel, err := filepath.Rel(e.opts.AssetRoot, path); err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			target = filepath.ToSlash(rel)
		}
	}
	if target == "" {
		return
	}
	isImage := !item.Directory && isImagePath(target)
	if isImage {
		target = strings.ReplaceAll(target, "|", "\\|")
		target = strings.ReplaceAll(target, "]", "\\]")
		e.insertText("![[" + target + "]]")
		return
	}
	if !item.Directory && isMarkdownVaultItem(path) {
		target = strings.TrimSuffix(target, filepath.Ext(target))
		target = strings.ReplaceAll(target, "|", "\\|")
		target = strings.ReplaceAll(target, "]", "\\]")
		e.insertText("[[" + target + "]]")
		return
	}
	// Non-Markdown files cannot resolve through the note index. Use a normal
	// Markdown link relative to this note so Muse can open the actual file.
	linkTarget := path
	if path != "" && e.opts.BaseDir != "" {
		if rel, err := filepath.Rel(e.opts.BaseDir, path); err == nil {
			linkTarget = filepath.ToSlash(rel)
		}
	} else if path != "" && e.opts.AssetRoot != "" {
		if rel, err := filepath.Rel(e.opts.AssetRoot, path); err == nil {
			linkTarget = filepath.ToSlash(rel)
		}
	}
	label := filepath.Base(target)
	label = strings.ReplaceAll(label, "[", "\\[")
	label = strings.ReplaceAll(label, "]", "\\]")
	e.insertText("[" + label + "](" + linkDest(filepath.ToSlash(linkTarget)) + ")")
}

// isMarkdownVaultItem reports whether a dragged vault file opens as a note and
// can resolve through the note index. The document registry owns the extension
// list; TypeOfPath keeps an unknown or extensionless file a plain text file,
// which cannot resolve as a wiki link.
func isMarkdownVaultItem(path string) bool {
	return doctypes.IsMarkdownDocumentPath(path)
}

// laid is what the last layout was made of: the layout is done again only
// when it changes.
type laid struct {
	rev                 uint64
	searchGeneration    uint64
	folds               uint64
	inclusive           bool
	linewise            bool
	caret               int
	anchor              int
	reveal              int
	headingMarkerReveal bool
	compose             string
	colX, colW          float32
	look                lookKey
	assets              uint64
	// deviceScale is part of a layout because a picture's decode width
	// follows it: a window that moves to a 1x display asks for fewer pixels
	// once, and keeps drawing the last bitmap until they arrive.
	deviceScale float32
	blockRev    uint64
	phantom     *phantom
	focused     bool
	// linkDrop is the settled inline drop's label, when one is in the layout:
	// it takes room in a line, so the document is laid out again for it.
	linkDrop inlineDrop
	// scrollY and viewH are part of the layout of a virtualized document
	// only: the leaves it shapes are the ones its viewport shows, so both a
	// scroll and a window made taller or shorter ask for another layout.
	// A document laid out whole keeps exact positions, and neither moves a
	// leaf.
	scrollY float32
	viewH   float32
}

// shapedBand returns the content band a virtual layout keeps shaped: one full
// viewport above the visible screen and one below. It is the hysteresis that
// keeps scrolling from shaping anything: while the viewport stays inside the
// band, no document pass runs and no line is shaped again. The band moves only
// when the viewport leaves it, and then the newly exposed viewport is shaped
// once.
func (e *Editor) shapedBand() (top, bottom float32) {
	return e.scroll.Y() - e.viewH, e.scroll.Y() + 2*e.viewH
}

// layoutIfNeeded lays the document out again when what it shows changed:
// the source, the caret, the width, the look.
func (e *Editor) layoutIfNeeded() {
	e.sync()
	coverageTop, coverageBottom := e.viewTop, e.viewBottom
	// The viewport is what the layout shapes around. Both the key below and
	// the layout pass read it from the scroll position of this moment, so
	// that a scroll made during a frame is laid out for where it landed,
	// not where it was when the frame began.
	if e.viewH > 0 {
		e.viewTop, e.viewBottom = e.shapedBand()
	}
	virtual := e.virtualLayout()
	searchGeneration := uint64(0)
	if !virtual {
		// Small whole-document layouts are cheap to refresh as a unit. Large
		// virtual views instead detect stale source views in the viewport and
		// leave offscreen search results for the next time they are shaped.
		searchGeneration = e.searchGeneration
	}
	blockRev := uint64(0)
	if e.block != nil {
		blockRev = e.block.revision
	}
	k := laid{
		rev:                 e.Session.Revision(),
		searchGeneration:    searchGeneration,
		folds:               e.foldRevision,
		inclusive:           e.Session.Selection().Inclusive,
		linewise:            e.Session.Selection().Linewise,
		caret:               e.Caret(),
		anchor:              e.Session.Selection().Anchor,
		reveal:              e.revealCaret(),
		headingMarkerReveal: e.opts.HeadingMarkerReveal,
		compose:             e.compositionText(),
		colX:                e.colX,
		colW:                e.colW,
		look:                e.lk.key(),
		assets:              e.assetGen.Load(),
		deviceScale:         imagebitmap.DeviceScale(),
		blockRev:            blockRev,
		phantom:             e.phantom,
		focused:             e.focused,
		linkDrop:            e.dropInline(),
	}
	if virtual {
		k.scrollY, k.viewH = e.scroll.Y(), e.viewH
	}
	// A prior height correction can expose estimated paragraphs while the
	// viewport remains inside the same cached scroll band. Check this invariant
	// before the same-key fast return so those paragraphs are shaped before the
	// draw callback consumes the current frame.
	if virtual && e.leavesLaid && k == e.laidKey && e.visibleLeafNeedsShape() {
		if e.layoutVirtualBand() {
			return
		}
		e.leavesLaid = false
	}
	// A view can be released while its leaf is offscreen, then the user can
	// scroll back into it without leaving the cached layout band. Check the
	// actual viewport before either same-key or buffered-band reuse can preserve
	// an unshaped visible leaf (including text views pruned while offscreen).
	if virtual && e.leavesLaid && e.visibleLeafNeedsShape() {
		if e.layoutVirtualBand() {
			e.laidKey = k
			return
		}
		e.leavesLaid = false
	}
	if k == e.laidKey && e.leavesLaid {
		return
	}
	if virtual && e.leavesLaid {
		// A virtual layout shapes leaves around the viewport, leaving a buffer
		// above and below the screen. While the new viewport stays inside that
		// already-shaped band, the scroll position does not affect leaf heights
		// or their y coordinates, so avoid another full-document layout pass.
		// Any non-scroll input changes a different part of laid and falls back
		// to layoutDoc below.
		previous := e.laidKey
		withoutScroll := k
		withoutScroll.scrollY = previous.scrollY
		if withoutScroll == previous && e.scroll.Y() >= coverageTop && e.scroll.Y()+e.viewH <= coverageBottom {
			e.laidKey.scrollY = e.scroll.Y()
			e.viewTop, e.viewBottom = coverageTop, coverageBottom
			return
		}
		if withoutScroll == previous && e.layoutVirtualBand() {
			e.laidKey = k
			return
		}
	}
	e.laidKey = k
	e.leavesLaid = true
	if e.colW <= 0 {
		e.colW = min(e.columnMaxWidth(), 720)
	}
	e.layoutDoc(e.colX, e.colW, virtual)
	e.syncContentHeight()
}

// syncContentHeight publishes the measured document height to the
// ScrollView's content. It is a retained signal write, not a timer: a
// measurement that changed wakes the content column's height binding once,
// and a frame that measured the same height wakes nothing. The height is
// max(docH, viewH), so the document is never shorter than the viewport.
func (e *Editor) syncContentHeight() {
	if e.contentH == nil {
		return
	}
	h := max(e.docH, e.viewH)
	if e.contentH.Peek() == h {
		return
	}
	e.contentH.Set(h)
}

// requestRepaint is how a timer changes what the page draws: it bumps the
// repaint clock, and the effect View keeps follows it and repaints the
// surface. No timer asks for a frame itself.
func (e *Editor) requestRepaint() {
	if e.repaintTick != nil {
		e.repaintTick.Update(func(v uint64) uint64 { return v + 1 })
	}
}

// watchRepaint keeps the one effect that repaints the editor when a timer
// bumps the repaint clock. It is made with the view it belongs to, so it
// lasts exactly as long as that view and never remakes it.
func (e *Editor) watchRepaint() {
	if e.repaintTick == nil {
		return
	}
	last := e.repaintTick.Peek()
	ui.Effect(func() {
		if tick := e.repaintTick.Get(); tick != last {
			last = tick
			e.invalidate()
		}
	})
}

// markCaretOverlay asks the smooth cursor's overlay to paint again: the
// caret moved, and only that element's drawing changed.
func (e *Editor) markCaretOverlay() {
	if e.caretOverlayTick != nil {
		e.caretOverlayTick.Update(func(v uint64) uint64 { return v + 1 })
	}
}

// setElementWidth derives the centered text column from the width MyGo has
// assigned to the editor. The scroll handle can report zero during the first
// View pass, while the draw callback already receives the resolved bounds;
// keeping this calculation in one place lets that first draw correct the
// provisional layout before painting it.
func (e *Editor) setElementWidth(width float32) {
	if width <= 0 {
		return
	}
	maxW := e.columnMaxWidth()
	padX := e.columnPadX()
	colW := max(min(maxW, width-2*padX), 120)
	colX := max((width-colW)/2, 0)
	if e.elemW != width || e.colW != colW || e.colX != colX {
		e.elemW = width
		e.colW = colW
		e.colX = colX
		e.leavesLaid = false
	}
}

// columnMaxWidth is the widest the text column may be.
func (e *Editor) columnMaxWidth() float32 {
	if e.opts.MaxWidth > 0 {
		return e.opts.MaxWidth
	}
	return 820
}

// columnPadX is the least room the page keeps beside its column.
func (e *Editor) columnPadX() float32 {
	if e.opts.PadX > 0 {
		return e.opts.PadX
	}
	return 40
}

// visibleLeafNeedsShape reports when virtual-band reuse would leave a visible
// renderable leaf with no view to paint. Images outside the viewport and stale
// text views may both be released while their leaves remain in the buffered
// layout band, so that band's coverage alone is not enough to reuse it.
func (e *Editor) visibleLeafNeedsShape() bool {
	if e.viewH <= 0 || len(e.visibleLeaves) == 0 {
		return false
	}
	top, bottom := e.scroll.Y(), e.scroll.Y()+e.viewH
	for _, l := range e.paintVisibleSpan(top, bottom) {
		needsShape := l.view == nil || e.sourceRevealStale(l)
		if l.kind == kTable {
			needsShape = e.sourceRevealStale(l)
		}
		if needsShape && l.y+l.h > top && l.y < bottom {
			switch l.kind {
			case kPara, kHeading, kCode, kMath, kHTML, kRaw, kTable:
				return true
			}
		}
	}
	return false
}

// refreshVisibleSourceViews updates just the rendered leaves whose search
// match set changed. If their heights stay fixed, the document geometry stays
// valid; a changed height falls back to the normal layout pass below.
func (e *Editor) refreshVisibleSourceViews() (changed, stableGeometry bool) {
	stableGeometry = true
	for _, l := range e.paintVisibleSpan(e.scroll.Y(), e.scroll.Y()+e.viewH) {
		if !e.sourceRevealStale(l) {
			continue
		}
		changed = true
		if l.kind == kTable {
			return true, false
		}
		oldHeight := l.h
		v := e.view(l, l.w, false, syntax.IncrementalAlignNone)
		l.view, l.h = v, v.h
		l.horizontal.Offset = min(l.horizontal.Offset, max(blockContentWidth(l)-l.w, 0))
		if math.Abs(float64(v.h-oldHeight)) > 0.01 {
			return true, false
		}
	}
	return changed, stableGeometry
}

func (e *Editor) sourceRevealStale(l *leaf) bool {
	if l == nil {
		return false
	}
	if l.kind == kTable && l.tab != nil {
		for _, row := range l.tab.rows {
			for _, cell := range row {
				if cell.view == nil || e.sourceRevealStale(cell) {
					return true
				}
			}
		}
		return false
	}
	return l.view != nil && l.view.params.sourceReveal != e.sourceRevealFingerprint(l.lineStart, blockEnd(e.Source(), l))
}

// layoutVirtualBand shapes the visible band from cached source-order geometry.
// Height corrections update the Fenwick index, moving following leaves without
// a document-wide layout pass.
func (e *Editor) layoutVirtualBand() bool {
	if !e.visibleIndex.matches(e.Session.Revision(), e.foldRevision) {
		return false
	}
	leaves := e.visibleLeaves
	if !e.virtualIndex.Ready(len(leaves)) {
		return false
	}
	s := e.lk.size
	// A correction can expose new estimated leaves at the bottom of the view.
	// Extend the band until all visible renderable leaves have a current view.
	for rounds := 0; ; rounds++ {
		if rounds > len(leaves) {
			return false
		}
		start, end := e.virtualIndex.VisibleRange(e.viewTop-s, e.viewBottom+s, func(i int) float32 {
			return max(leaves[i].h, s)
		})
		shaped := false
		for i := start; i < end; i++ {
			l := leaves[i]
			l.y = e.virtualY(i)
			stale := e.sourceRevealStale(l)
			if l.kind == kTable {
				if l.tab == nil || !stale {
					continue
				}
				oldHeight := l.h
				e.layoutTable(l)
				if delta := l.h - oldHeight; math.Abs(float64(delta)) > 0.01 {
					e.virtualAddHeight(i, delta)
					shaped = true
				}
				continue
			}
			if l.kind == kBlank || l.view != nil && !stale {
				continue
			}
			outsideViewport := l.y > e.scroll.Y()+e.viewH || l.y+l.h < e.scroll.Y()
			imageCandidate := l.view != nil && l.view.hasImageAsset() || leafMayContainImage(e.Source(), l)
			if imageCandidate && outsideViewport && !stale && !sourceRangeTargeted(e, l.lineStart, blockEnd(e.Source(), l), false) {
				continue
			}
			oldHeight := l.h
			v := e.view(l, l.w, false, syntax.IncrementalAlignNone)
			l.view, l.h = v, v.h
			shaped = true
			if delta := v.h - oldHeight; math.Abs(float64(delta)) > 0.01 {
				e.virtualAddHeight(i, delta)
			}
			l.horizontal.Offset = min(l.horizontal.Offset, max(blockContentWidth(l)-l.w, 0))
		}
		e.docH = e.virtualIndex.DocumentHeight()
		for i := start; i < end; i++ {
			leaves[i].y = e.virtualY(i)
		}
		if !e.visibleLeafNeedsShape() {
			break
		}
		if !shaped {
			return false
		}
	}
	// The caret may be outside the new viewport. Update its cached y so the
	// caret layer and a pending reveal use the corrected prefix height.
	if i := sort.Search(len(leaves), func(i int) bool { return leaves[i].end >= e.Caret() }); i < len(leaves) {
		leaves[i].y = e.virtualY(i)
	}
	e.dropFarImageViews()
	return true
}

// dropFarImageViews releases decoded image views well outside the viewport. A
// band layout visits only the new band, so a scroll that jumps far would keep
// every picture it passed until the periodic prune; a picture's bitmap is the
// one view worth dropping immediately.
func (e *Editor) dropFarImageViews() {
	if e.viewH <= 0 {
		return
	}
	margin := max(e.viewH*2, e.lk.size*24)
	top, bottom := e.scroll.Y()-margin, e.scroll.Y()+e.viewH+margin
	for _, l := range e.visibleLeaves {
		if l.view == nil || !l.view.hasImageAsset() || l.y+l.h >= top && l.y <= bottom {
			continue
		}
		if e.Caret() >= leafLo(e, l) && e.Caret() <= l.end {
			continue
		}
		l.view = nil
	}
}

func (e *Editor) virtualY(i int) float32 {
	return e.virtualIndex.Y(i)
}

func (e *Editor) virtualYFor(l *leaf) float32 {
	if !e.virtualIndex.Ready(len(e.visibleLeaves)) || l == nil {
		if l == nil {
			return 0
		}
		return l.y
	}
	i := sort.Search(len(e.visibleLeaves), func(i int) bool {
		return e.visibleLeaves[i].lineStart >= l.lineStart
	})
	for ; i < len(e.visibleLeaves) && e.visibleLeaves[i].lineStart == l.lineStart; i++ {
		if e.visibleLeaves[i] == l {
			return e.virtualY(i)
		}
	}
	return l.y
}

func (e *Editor) virtualHeightPrefix(n int) float32 {
	return e.virtualIndex.Prefix(n)
}

func (e *Editor) virtualAddHeight(i int, delta float32) {
	e.virtualIndex.AddHeight(i, delta)
}

func (e *Editor) captureVirtualLayoutIndex() {
	n := len(e.visibleLeaves)
	e.virtualIndex.CaptureCount(n, e.docH)
	for i, l := range e.visibleLeaves {
		e.virtualIndex.SetBaseY(i, l.y)
	}
}

// virtualLayout reports whether the layout shapes only the leaves near the
// viewport. An ordinary note is laid out whole: exact positions mean a note
// the user reads as one page never moves under them, and no line is shaped
// twice while scrolling. The viewport layout is the safety valve for notes
// whose first paint would not fit the frame budget, and for notes with images,
// whose views start asynchronous decodes.
//
// The decision is a time budget, not a block count. Reform of the shaping
// lanes (textlayout.Shape) changed what a leaf costs, so the threshold that
// follows the cost is the honest one: a note is exact while its estimated
// first-paint shaping time fits exactLayoutBudget, and virtual once it does
// not. The estimate uses only source lengths and the line estimate the
// virtual layout already needs, so it never shapes anything.
func (e *Editor) virtualLayout() bool {
	if len(e.leaves) == 0 {
		return false
	}
	width := e.colW
	if width <= 0 {
		width = 720
	}
	plan := &e.layoutPlan
	if plan.ready && plan.rev == e.Session.Revision() && plan.folds == e.foldRevision && plan.width == width && plan.size == e.lk.size && plan.lh == e.lk.lh {
		return plan.virtual
	}
	virtual := e.computeVirtualLayout(len(e.leaves), width)
	*plan = layoutPlan{
		rev: e.Session.Revision(), folds: e.foldRevision,
		width: width, size: e.lk.size, lh: e.lk.lh,
		ready: true, virtual: virtual,
	}
	return virtual
}

// layoutPlan caches the exact-or-virtual decision of virtualLayout: estimating
// every leaf again on every frame would be the very cost the viewport layout
// exists to avoid. The revision, folds, column width and text size are what
// the estimate depends on.
type layoutPlan struct {
	rev, folds      uint64
	width, size, lh float32
	ready, virtual  bool
}

// The exact-layout budget, in estimated shaping time per first paint.
//
// An ordinary note (about six screens) is ~150 leaves; at the measured cost
// below that is ~12 ms, so it stays exact with room to spare. At ~500 leaves
// of ordinary prose the estimate reaches the budget and the viewport layout
// takes over: the acceptance budget for 513 leaves is 40 ms, and shaping all
// of them on the first frame would exceed it. The leaf ceiling is a second,
// independent guard: a document that large is not read as one page even when
// its paragraphs are unusually short, and enumerating it on every edit should
// not become the next cost.
//
// The cost model is CPU time measured on an M3 with warm font caches at the
// 820 DIP column, where one native shaping call for a two-line paragraph is
// ~90 µs, the smart path ~1 ms, and a source-line-preserved paragraph is one
// call. Per leaf: layout bookkeeping ~8 µs; a paragraph adds one shaping call
// (~40 µs); a line adds its share of shaping (~50 µs). An estimate, not a
// promise: it only has to choose the lane before the work starts.
const (
	exactLayoutBudget    = 36 * time.Millisecond
	virtualLayoutCeiling = 512

	shapeCostPerLeaf      = 8 * time.Microsecond
	shapeCostPerParagraph = 40 * time.Microsecond
	shapeCostPerLine      = 50 * time.Microsecond
)

func (e *Editor) computeVirtualLayout(count int, width float32) bool {
	if count >= virtualLayoutCeiling {
		return true
	}
	// Image views start an asynchronous read/decode on the first layout and
	// keep their bitmap alive. Smaller image notes remain exact, while medium
	// ones avoid decoding every offscreen bitmap on their first frame.
	if count >= layout.VirtualImageLimit {
		for _, l := range e.leaves {
			if leafMayContainImage(e.Source(), l) {
				return true
			}
		}
	}
	cost := time.Duration(count) * shapeCostPerLeaf
	for _, l := range e.leaves {
		if l.kind == kBlank {
			continue
		}
		lines := e.estimatedLines(l, width)
		cost += shapeCostPerParagraph + time.Duration(lines)*shapeCostPerLine
		if cost > exactLayoutBudget {
			return true
		}
	}
	return false
}

// estimatedLines returns how many visual lines a leaf would take at width,
// from the same estimate the virtual layout gives an unshaped leaf.
func (e *Editor) estimatedLines(l *leaf, width float32) int {
	lineH := e.lk.size * e.lk.lh
	switch l.kind {
	case kCode, kMath, kHTML, kRaw:
		lineH = e.lk.size * .875 * 1.6
	case kHeading:
		lineH = e.lk.size * 1.35
	}
	if lineH <= 0 {
		return 1
	}
	return max(1, int(math.Ceil(float64(e.estimateHeight(l, width)/lineH))))
}

// The page's vertical rhythm, in DIPs. The first ink sits pageInset below
// the chrome the note scrolls under; a metadata row (when there is one) is
// its own height, metadataToTitle below it the title's first line starts,
// and titleToBody below the title's last line the body's first line starts.
// The title's own top margin is dropped for the first block, so the page has
// one spacing, not stacked margins.
const (
	// pageInset is the page's own air under the strip the header reserves:
	// four grid cells were taken out of it, which leaves the first line
	// directly under that strip.
	pageInset       = 0
	metadataToTitle = pageshell.MetadataGap
	titleToBody     = 16
)

// View builds the editor: a scroll view of the document as one surface
// the user writes on.
func (e *Editor) View() ui.Element {
	c := ui.Current()
	t := c.Theme()
	e.setLook(t)
	e.frame++
	e.beginScrollFrame()
	e.frameClock = c.Now()
	if changed, animating := e.advanceLinkGlow(e.frameClock); changed || animating {
		// A link's lift changes only its ink, so the leaves that hold it keep
		// their geometry and are reshaped by the glow key alone.
		e.leavesLaid = false
	}
	motion.Frame(e.linkGlowAnimating())
	if e.railFlash.armed || (!e.railFlash.at.IsZero() && railFlashAlpha(e.frameClock.Sub(e.railFlash.at)) > 0) {
		motion.Frame(true)
	}
	// Timers change the repaint clock; this retained effect is what actually
	// marks the drawing. One per build, owned by it, so no timer ever asks
	// the window for a frame itself.
	e.watchRepaint()
	e.services = c.Clipboard()
	e.focused = e.handle.Focused()
	// A grip reports its drag as the content below is built; a frame none
	// reported keeps the last one's state one more frame, which is the frame
	// a release lands in.
	e.blockDrag.dragging = false
	vimState := e.VimViewState()
	if vimState.Pending == "z" {
		remaining := 900*time.Millisecond - c.Now().Sub(vimState.PrefixStartedAt)
		if remaining <= 0 {
			e.vimController().ClearPending()
		} else {
			c.After(remaining, func() { e.vimController().ClearPending() })
		}
	}
	if !e.focused && e.pointerDrag.active {
		e.pointerDrag.active, e.frozen = false, false
	}

	b := e.scrollHandle.Bounds()
	// Everything this page's blocks contribute is clipped to the page's own
	// viewport: a handle for a row scrolled past the top, a toolbar at the
	// page's corner, a cut-edge fade. The box is rounded like the card, so
	// nothing paints into the tab strip or the page's corner.
	zlayers.OpenPage(b, e.opts.PageRadius)
	defer zlayers.ClosePage()
	e.viewport = media.Viewport{X: b.X, Y: b.Y, W: b.W, H: b.H}
	// A first View pass can run before the scroll handle has bounds: it has no
	// reliable column width, and the draw callback will resolve one. Estimate
	// the page now and let the callback lay it out exactly, instead of shaping
	// the whole document at a provisional width and again at the real one.
	e.measureOnly = b.W <= 0
	if b.W > 0 {
		e.setElementWidth(b.W)
		e.viewH = b.H
	}
	// The metadata row draws what its document has: nothing for a note with
	// no type, backlinks or summary. It reports its drawn height, so the page
	// rises to the inset instead of reserving an empty row. Until it has
	// drawn once, HeaderHeight is the estimate: a box only reports the rect
	// it committed last frame, and the frame that first builds the row has
	// none, so taking that empty rect would drop the row's height and lift
	// the page under it by one frame.
	headerH := float32(0)
	if e.opts.Header == nil {
		e.headerLaid = false
	} else {
		headerH = max(e.opts.HeaderHeight, 0)
		if e.headerLaid {
			if b := e.headerHandle.Bounds(); b.W > 0 || b.H > 0 {
				headerH = b.H
			}
		}
	}
	padTop := max(e.opts.TopInset, 0) + pageInset
	if headerH > 0 {
		padTop += headerH + metadataToTitle
	}
	if e.padTop != padTop {
		e.leavesLaid = false
	}
	e.padTop = padTop
	e.padBottom = max(e.viewH*0.35, e.lk.size*4)
	e.layoutIfNeeded()
	// A block that measured itself on this frame moved everything under it:
	// keep the block the view is showing where it was before revealing the
	// caret. The anchor claims the frame first; the reveal may later claim it
	// only if the caret really moved, and puts the correction back on top
	// instead of discarding it (see scroll_cause.go). A reader's scroll already
	// owns a frame that starts with one: the anchor must not drag it back.
	if !e.readerOwnsScroll() {
		before := e.scroll.Y()
		e.settleScrollAnchor()
		if delta := e.scroll.Y() - before; delta != 0 {
			e.claimScrollCompensation(delta)
		}
	}
	e.pruneViews()
	e.scrollIntoView()
	e.advanceVisibleImageAssets()

	e.captureScrollAnchor()
	h := max(e.docH, e.viewH)
	showBar := e.scrollIndicator.Visible(c.Now(), e.scroll.X(), e.scroll.Y())
	if showBar {
		c.After(e.scrollIndicator.Remaining(c.Now()), func() {
			// The indicator's window closed. That is state the page draws, so
			// the timer changes it and the repaint effect paints it; the
			// timer itself never asks for a frame. A reader who scrolled
			// again has already extended the window, and the bar stays.
			if e.scrollIndicator.Visible(c.Now(), e.scroll.X(), e.scroll.Y()) {
				return
			}
			e.scrollbarShown = false
			e.requestRepaint()
		})
	}
	var scrollbarAnimating bool
	e.scrollbarShown, scrollbarAnimating = e.scrollbarThumb.update(c.Now(), e.scroll.Y(), e.viewH, h, showBar)
	motion.Frame(scrollbarAnimating)
	root := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill))
	root.Children(func() {
		// page is the scrolling viewport: a dropped item lands on the page,
		// whichever line the pointer happens to be over.
		page := ui.ScrollView().Style(style.Grow(1), style.MinHeight(0)).Scrollbars(false).TrackScroll(e.scroll).Ref(&e.scrollHandle)
		sc := page
		if e.opts.Edge != nil && e.scroll.Y() > 0.5 {
			e.opts.Edge(b, e.scroll.Y())
		}
		// text is the document surface, where the pointer's shape belongs.
		var text ui.Element
		tablePointer := ui.Point{X: -1, Y: -1}
		sc.Children(func() {
			// The content column's height is the measured document height:
			// the signal is the source of truth, so a measurement lands
			// without rebuilding this view.
			ui.Column().Style(style.Width(style.Fill), style.Height(func() float32 { return e.contentH.Get() }), style.NoShrink(true)).Children(func() {
				label := e.opts.Label
				if label == "" {
					label = i18n.DocumentLabel()
				}
				// Cursor comes after HandleTextInput, which sets the text cursor
				// itself: the shape set last is the one the window shows, and the
				// editor changes it as the pointer moves over links and boxes.
				dragInsertOffset := -1
				drawEditor := func(p *ui.Painter, bounds ui.Rect) {
					e.paint(p, bounds)
					if dragInsertOffset >= 0 {
						e.paintVaultItemInsertion(p, dragInsertOffset)
					}
					e.paintLinkDrop(p, bounds)
				}
				cursor := e.cursor
				if e.opts.HideMouseCursor {
					cursor = style.CursorNone
				}
				// The cursor is a binding below (vault drag over the page
				// turns it into a copy cursor); keys, text input, pointers
				// and the wheel are bound as element handlers.
				vaultOver := ui.NewSignal(false)
				el := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(func() float32 { return e.contentH.Get() }), style.Cursor(cursor)).Focusable().FocusRing(false).Ref(&e.handle).
					Role(ui.RoleTextField).Label(label).
					TextInputClient(e.imeClient).
					OnKey(func(ev ui.KeyEvent) bool { return e.keyInput(ev) }).
					OnPointer(func(ev ui.PointerEvent) { e.pointerInput(ev) }).
					OnScroll(func(ev ui.ScrollEvent) bool { return e.scrollEvent(ev) }).
					Draw(drawEditor).ContextMenu(e.menu)
				el.Style(style.Cursor(func() style.CursorShape {
					if vaultOver.Get() {
						return style.CursorCopy
					}
					return cursor
				}))
				el.OnPointerMove(func(x, y float32) {
					// Read the native surface every move: scrolling under a
					// stationary mouse changes its document-space cell, too.
					tablePointer = ui.Point{X: x, Y: y}
					e.pointerHover(x, y)
				})
				el.OnFileDrop(func(files []string) {
					e.setCaret(e.hitTest(tablePointer.X, tablePointer.Y), false)
					e.dropFiles(files)
				})
				// A vault item's drag writes the insertion the preview paints;
				// the drop reads the same value, so the promise and the write
				// cannot disagree.
				el.OnDragMove(func(_ transfer.VaultItem, at ui.Point) {
					if x, y, inside := el.WindowToLocal(at.X, at.Y); inside {
						dragInsertOffset = vaultItemInsertionOffset(true, x, y, e.hitTest)
					}
				})
				el.OnDragOver(func(_ transfer.VaultItem, in bool) {
					vaultOver.Set(in)
					if in && e.opts.OnVaultItemDragOver != nil {
						e.opts.OnVaultItemDragOver()
					}
				})
				el.OnDrop(func(item transfer.VaultItem, at ui.Point) {
					vaultOver.Set(false)
					if dragInsertOffset >= 0 {
						e.setCaret(dragInsertOffset, false)
					} else if x, y, inside := el.WindowToLocal(at.X, at.Y); inside {
						e.setCaret(e.hitTest(x, y), false)
					}
					e.dropVaultItem(item)
				})
				if e.focusQuiet {
					// A block's control gives the keyboard back without the
					// reveal ui gives a Focus: the caret did not move, so the
					// page stays where the person scrolled it (focusWithoutScroll).
					e.focusQuiet = false
					el.Focus()
				}
				text = el
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if e.smoothCursorOverlayEnabled() {
					// Counter the Scroll content transform so this pass stays a
					// viewport-sized overlay, rather than invalidating the entire
					// document-height element on each animation frame. Its
					// geometry is bound, not fixed at the build: Top follows the
					// live scroll, and Width/Height follow the window, so a
					// resize updates the overlay without this view running
					// again. A caret move marks this element alone for paint
					// (caretOverlayTick), never the document surface.
					size := c.Size()
					overlay := ui.Box().Style(
						style.Position(style.Absolute),
						style.Top(func() style.Length { return style.Px(e.scroll.Y()) }),
						style.Left(0),
						style.Width(func() float32 { return max(e.elemW, size.Get().Width) }),
						style.Height(func() float32 { return max(e.viewH, size.Get().Height) }),
					).PassThrough(true).Draw(func(p *ui.Painter, bounds ui.Rect) {
						e.paintMu.Lock()
						defer e.paintMu.Unlock()
						e.paintCaretLayer(p, bounds.X, bounds.Y-e.scroll.Y())
					})
					e.caretOverlay = overlay
					lastCaretTick := e.caretOverlayTick.Peek()
					ui.Effect(func() {
						if tick := e.caretOverlayTick.Get(); tick != lastCaretTick {
							lastCaretTick = tick
							overlay.Repaint()
						}
					})
				} else {
					e.caretOverlay = ui.Element{}
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if e.opts.Header != nil {
					// The header scrolls with the page, one page inset under
					// the chrome. It keeps its own drawn height, so a header
					// with nothing to show leaves no gap above the title.
					// TopInset is an option read when the view is made, so
					// this height is a function of the build's constants.
					ui.Box().Style(style.Height(max(e.opts.TopInset, 0)+pageInset), style.NoShrink(true))
					// The row is the page shell's, so the note and the media
					// page put their metadata on one column and one line. The
					// editor still owns the measured column and the header
					// handle: the first frame's passes have no width, and a
					// margin computed there would put the row beside its text.
					row := pageshell.PageMetadata(e.columnMaxWidth(), e.columnPadX(), func(column ui.Element) {
						column.Ref(&e.headerHandle).Children(func() { e.opts.Header() })
					})
					row.Key("document-header").Style(style.ZIndex(zlayers.Content.Stack()))
					e.headerLaid = true
				}
				// The grip of the block under the pointer, and, while it is
				// dragged, the page over the block it carries, the bar at the
				// boundary it would land in and the ghost at the pointer. They
				// come last so they ride above the text, and are keyed so
				// their state does not follow their position.
				if r, l, ok := e.blockGrip(tablePointer); ok {
					e.blockGripView(l, r)
				}
				e.blockDragFrame(page)
				e.blockDragView()

			})
		})
		// A note or file dragged from a Muse surface lands as a link: inline
		// in a table cell, or a block of its own after the block under the
		// pointer. The preview shows where, and how much room it takes,
		// before the pointer is released.
		e.linkDropFrame(page, text)
		e.modalCommandLineView()
		if e.pointerDrag.active {
			// Momentum can move the document without a pointer-move event. Read
			// the pointer in the stable viewport, then project it through the
			// current scroll. A cached document Y can otherwise appear outside
			// the viewport and start a self-sustaining selection autoscroll.
			e.pointerX, e.pointerY = tablePointer.X, tablePointer.Y+e.scroll.Y()
		}
		motion.Frame(e.autoScroll())
		// The image and table under the pointer carry the shared block action
		// row at their top-right. It is built before the table's chrome, so a
		// menu the table opens still sits above it.
		e.imageActionsView(b)
		e.tableSourceActionsView(b)
		e.fencedActionsView(b)
		e.mathActionsView(b)
		// The rail floats over the document's right edge, and follows the pointer
		// there as an overlay does.
		tableUI := e.tableUI()
		tableFrame := tableUI.Frame()
		// The paper thins where a block's content is cut sideways (a code
		// line, a picture slot), and where a wide table is; the table's chrome
		// and menus paint after, so their controls stay crisp over the fades.
		e.horizontalOverflowFade(b)
		tableUI.OverflowFade(b, tableFrame, e.lk.dark)
		// While a block is in the hand the page takes the release, a few DIP
		// under a table too: the add-row strip and the cell menus are overlays
		// that would otherwise take the pointer-up before the block's own drop
		// zone. They come back on the frame after the drag, the selection
		// toolbar with them.
		if !e.blockDragLive() {
			tableUI.EdgesView(b, tablePointer, tableFrame, e.lk.dark)
			tableUI.CellMenus(b, tablePointer, tableFrame, e.lk.dark)
			tableUI.AxisToolbar(b, tableFrame, e.lk.dark)
		}
		tableUI.SelectionHandles(b, tablePointer, tableFrame, e.lk.size, e.lk.accent, e.lk.dark)
		e.wikiSuggestionsView(b)
		if _, active := e.searchMatchPulse(c.Now()); active {
			motion.Frame(true)
		}
		if _, active := e.vimYankFlashOpacity(c.Now()); active {
			motion.Frame(true)
		}
		// The caret's blink is a drawing that changes with time, so the
		// painter schedules its own next paint (paintCaret's RepaintAfter,
		// in both the document and the smooth overlay paths); no timer here
		// asks for a frame.
		//
		// The first build can also run before the scroll handle has bounds.
		// preparePaint resolves the column width on the same draw and lays
		// the page out exactly, so nothing waits for a timer frame either.
	})
	// Closing the frame ends a block drag no handle reported, so a released
	// handle leaves neither the bar nor the block it carried in the editor.
	e.endBlockDrag()
	e.blockDrag.session.Settle()
	return root
}

// imageActionRowWidth is the room the image actions need inside the picture:
// two buttons, the gap between them, and the row's inset on either side.
const imageActionRowWidth = 2*actionbutton.DefaultSize + blockactions.Gap + 2*blockactions.DefaultPadding

// imageActionsView floats a hovered image's actions at its top-right corner in
// the shared block action row. It runs in the build pass, so a button's click is
// applied by the frame that draws the button.
//
// The box comes from the last paint, which publishes the image hits, and is
// converted from the document's coordinates to the window's: an overlay lives
// in the window, not in the scrolled page.
func (e *Editor) imageActionsView(viewport ui.Rect) {
	hit, ok := e.imageChromeHit()
	if !ok {
		hit, ok = e.pictureEnteredChromeHit()
	}
	if !ok || hit.obj == nil {
		return
	}
	box := hit.box
	if hit.leaf != nil && e.pictureEntered(hit.leaf) {
		// The row rides where the picture settles, not where the ramp has it
		// this frame: its buttons must not move under the pointer.
		if settled, ok := e.pictureEnteredSettledBox(hit.leaf); ok {
			box = settled
		}
	}
	// A row that does not fit inside the picture would spill over the text
	// beside it: a picture too narrow to hold its two buttons shows none.
	if box.W < imageActionRowWidth {
		return
	}
	bounds := ui.Rect{
		X: viewport.X + box.X,
		Y: viewport.Y - e.scroll.Y() + box.Y,
		W: box.W,
		H: box.H,
	}
	// The document's painter clips to the viewport; a window overlay does not,
	// so an image whose top edge has scrolled away keeps its corner row out of
	// the window's own chrome.
	if bounds.Y < viewport.Y {
		return
	}
	path, leaf := hit.obj.imagePath, hit.leaf
	// A click lands on a button, which takes the press's focus; the editor
	// keeps the keyboard for the action, as a chip inside the text did.
	blockactions.Render(blockactions.Model{
		Bounds: bounds,
		Dark:   e.lk.dark,
		// The row sits on the picture: the over-media plate keeps its ink
		// fixed over whatever the photograph is.
		Plate: actionbutton.PlateMedia,
		Actions: []blockactions.Action{
			{ID: "image-preview", Label: i18n.ImagePreviewTitle(), Icon: icons.Fullscreen(), Run: func() {
				e.focusWithoutScroll()
				if e.opts.OnImagePreview != nil {
					e.opts.OnImagePreview(path)
				}
			}},
			{ID: "image-source", Label: i18n.EditorSourceAction(), Icon: icons.SourceMark(), Run: func() {
				e.focusWithoutScroll()
				if leaf != nil {
					e.toggleSource(leaf)
				}
			}},
		},
		Visible: true,
	})
}

// tableSourceActionsView floats a table's source action in the shared block
// row inside its own top-right corner, the way a picture's actions sit inside
// the picture. It runs in the build pass, so the button's click is applied by
// the frame that draws it, and before the table's chrome, so a cell menu still
// sits above it.
func (e *Editor) tableSourceActionsView(viewport ui.Rect) {
	for _, l := range e.leaves {
		if !e.gridBlock(l) || !e.showsSourceControl(l) {
			continue
		}
		box := e.tableSourceBounds(l)
		// The token insets its button from the box's corner. A table too small
		// to hold the inset button shows none, rather than drawing past its
		// edge: the control never leaves the table's box.
		if box.W < actionbutton.DefaultSize+2*blockactions.DefaultPadding ||
			box.H < actionbutton.DefaultSize+2*blockactions.DefaultPadding {
			continue
		}
		bounds := ui.Rect{
			X: viewport.X + box.X,
			Y: viewport.Y + box.Y - e.scroll.Y(),
			W: box.W,
			H: box.H,
		}
		// The document's painter clips to the viewport; a window overlay does
		// not, so keep a control whose corner has scrolled away out of the
		// window's own chrome.
		if bounds.Y+blockactions.DefaultPadding < viewport.Y {
			continue
		}
		// The source control stays nearest the corner, where it has always
		// been; the preview joins it on its left as the row's secondary action.
		actions := []blockactions.Action{
			{ID: "table-source", Label: i18n.EditorSourceAction(), Icon: icons.SourceMark(), Run: func() {
				e.focusWithoutScroll()
				e.toggleSource(l)
			}},
			{ID: "table-preview", Label: i18n.EditorTablePreviewAction(), Icon: icons.Fullscreen(),
				Hidden: e.opts.OnTablePreview == nil, Run: func() {
					e.focusWithoutScroll()
					e.previewTable(l.lineStart)
				}},
		}
		// A table narrower than its whole row would let the controls spill
		// over the page beside it: keep the source control, which every table
		// has, and drop the preview affordance rather than overhang the box.
		if blockactions.Width(actions, 0) > box.W-2*blockactions.DefaultPadding {
			actions = actions[:1]
		}
		blockactions.Render(blockactions.Model{
			Bounds: bounds,
			Dark:   e.lk.dark,
			// The row sits over the page: the paper plate is the separator.
			Plate:   actionbutton.PlatePaper,
			Actions: actions,
			Visible: true,
		})
	}
}

// fencedActionsView floats a fenced block's actions at the same anchor as
// every other block action: the block's own top-right, inset 8, over its face.
// A code fence shows the language as a text chip — a language is a noun, not an
// icon — and that chip is the source control. A Mermaid fence adds the mode
// chip (Source / Chart, selected while the source shows) and the fullscreen
// mark, whose slot stays reserved while the source is open.
func (e *Editor) fencedActionsView(viewport ui.Rect) {
	for _, l := range e.leaves {
		if l.kind != kCode || !l.fenced || l.view == nil || !l.view.panel || l.view.reveal {
			continue
		}
		lang := l.language()
		if lang == "" {
			continue
		}
		box := ui.Rect{X: l.x, Y: l.y, W: l.w, H: l.h}
		if box.W < actionbutton.DefaultSize+2*blockactions.DefaultPadding ||
			box.H < actionbutton.DefaultSize+2*blockactions.DefaultPadding {
			continue
		}
		bounds := ui.Rect{
			X: viewport.X + box.X,
			Y: viewport.Y + box.Y - e.scroll.Y(),
			W: box.W,
			H: box.H,
		}
		if bounds.Y+blockactions.DefaultPadding < viewport.Y {
			continue
		}
		leaf := l
		open := e.sourceOpen(l)
		var actions []blockactions.Action
		if isMermaid(l) {
			mode := i18n.EditorSourceAction()
			if open {
				mode = i18n.EditorChartAction()
			}
			actions = append(actions, blockactions.Action{
				ID: "mermaid-source", Label: lang + " · " + mode, Text: mode, Selected: open,
				Run: func() { e.focusWithoutScroll(); e.toggleSource(leaf) },
			})
			actions = append(actions, blockactions.Action{
				ID: "mermaid-preview", Label: i18n.EditorDiagramPreviewAction(), Icon: icons.Fullscreen(),
				Hidden: l.view.diagramModel == nil || e.opts.OnDiagramPreview == nil,
				Run: func() {
					e.focusWithoutScroll()
					e.previewDiagram(e.codeText(leaf))
				},
			})
		} else {
			actions = append(actions, blockactions.Action{
				ID: "code-source", Label: lang + " · " + i18n.EditorSourceAction(), Text: lang,
				Run: func() { e.focusWithoutScroll(); e.toggleSource(leaf) },
			})
		}
		blockactions.Render(blockactions.Model{
			Bounds: bounds,
			Dark:   e.lk.dark,
			// The block is a panel on the page: the paper plate separates it.
			Plate:   actionbutton.PlatePaper,
			Actions: actions,
			Visible: true,
		})
	}
}

// mathActionsView gives math the row it never had. Its action is the one the
// block's CapSourceView declares and no control reached: the TeX in place of
// the typeset formula. The row shows while the block is hovered, while the
// caret is in it, or while its source is open, so a keyboard reader who puts
// the caret in the formula gets the Tab stop too.
func (e *Editor) mathActionsView(viewport ui.Rect) {
	for _, l := range e.leaves {
		if l.kind != kMath || l.view == nil {
			continue
		}
		if _, ok := e.blockCaps(l).SourceView(); !ok {
			continue
		}
		if !e.mathActionsShown(l) {
			continue
		}
		box := ui.Rect{X: l.x, Y: l.y, W: l.w, H: l.h}
		if box.W < actionbutton.DefaultSize+2*blockactions.DefaultPadding ||
			box.H < actionbutton.DefaultSize+blockactions.DefaultPadding {
			continue
		}
		bounds := ui.Rect{
			X: viewport.X + box.X,
			Y: viewport.Y + box.Y - e.scroll.Y(),
			W: box.W,
			H: box.H,
		}
		if bounds.Y+blockactions.DefaultPadding < viewport.Y {
			continue
		}
		leaf := l
		blockactions.Render(blockactions.Model{
			Bounds: bounds,
			Dark:   e.lk.dark,
			// The formula is drawn on the page: the paper plate separates it.
			Plate: actionbutton.PlatePaper,
			Actions: []blockactions.Action{
				{ID: "math-source", Label: i18n.EditorSourceAction(), Icon: icons.SourceMark(), Run: func() {
					e.focusWithoutScroll()
					e.toggleSource(leaf)
				}},
			},
			Visible: true,
		})
	}
}

// mathActionsShown is the row's reveal rule: the block under the pointer, the
// caret inside it, or its source open.
func (e *Editor) mathActionsShown(l *leaf) bool {
	if e.sourceOpen(l) {
		return true
	}
	if caret := e.Caret(); caret >= l.start && caret <= l.end {
		return true
	}
	return e.pointerX >= l.x && e.pointerX <= l.x+l.w &&
		e.pointerY >= l.y && e.pointerY <= l.y+l.h
}

// tableSourceBounds returns the box whose top-right corner holds a table's
// source action, in document DIPs: the table's visible box, or the lines it
// shows while its source is open. The action row insets the button from that
// corner, inside the table and clear of the column handles and the add-column
// control at its right edge.
func (e *Editor) tableSourceBounds(l *leaf) ui.Rect {
	if l.kind == kTable && l.geom != nil {
		return ui.Rect{X: l.x, Y: l.y, W: tableViewportWidth(l), H: l.h}
	}
	return ui.Rect{X: l.x, Y: l.y, W: l.w, H: l.h}
}

// vaultItemInsertionOffset intentionally returns no value outside the active
// target; the view recomputes it each frame so leave/cancel cannot retain a
// stale preview position.
func vaultItemInsertionOffset(over bool, x, y float32, hitTest func(float32, float32) int) int {
	if !over || hitTest == nil {
		return -1
	}
	return hitTest(x, y)
}

// paintVaultItemInsertion marks the exact source boundary used by the
// in-process tree item drop. The offset is frame-local, so leaving or ending
// the drag removes the marker without changing document or editor state.
func (e *Editor) paintVaultItemInsertion(p *ui.Painter, off int) {
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	r, ok := e.vaultItemInsertionRect(off)
	if !ok {
		return
	}
	render.PaintOverlay(p, render.Overlay{Kind: render.FillOverlay, Bounds: r, Color: e.lk.caret.Alpha(.86), Radius: 1})
}

func (e *Editor) vaultItemInsertionRect(off int) (ui.Rect, bool) {
	r, ok := e.caretRect(off)
	if !ok {
		return ui.Rect{}, false
	}
	// caretRect is editor-local; paint callbacks receive the editor's bounds
	// in the outer canvas. Scroll is already reflected by caretRect's layout.
	return ui.Rect{X: e.elemRect.X + r.X - 1, Y: e.elemRect.Y + r.Y, W: 2, H: max(r.H, 12)}, true
}

// advanceVisibleImageAssets advances animated assets on the UI thread and
// schedules the next repaint. Nested wiki embeds share the same frame clock.
func (e *Editor) advanceVisibleImageAssets() {
	c := ui.Current()
	now := c.Now()
	var nextFrame time.Duration
	seen := make(map[*images.Asset]struct{})
	var visit func(*Editor)
	visit = func(editor *Editor) {
		if editor == nil {
			return
		}
		layoutChanged := false
		visibleTop := editor.scroll.Y() - 48
		visibleBottom := editor.scroll.Y() + editor.viewH + 48
		advance := func(o *object) {
			if o == nil {
				return
			}
			if o.asset != nil {
				hadObjectBitmap := o.bmp != nil
				if _, ok := seen[o.asset]; !ok {
					seen[o.asset] = struct{}{}
					next, _ := o.asset.Advance(now)
					if next > 0 && (nextFrame == 0 || next < nextFrame) {
						nextFrame = next
					}
				}
				o.refreshAssetBitmap()
				if !hadObjectBitmap && o.bmp != nil && !o.imageSettled {
					// The bitmap is the only size this picture ever gave: measure
					// the block from it. A settled box already came from the
					// header, so the arriving bitmap only changes paint.
					layoutChanged = true
				}
			}
			if o.embed != nil {
				visit(o.embed)
			}
		}
		for _, leaf := range editor.paintVisibleSpan(visibleTop, visibleBottom) {
			if leaf.view == nil {
				continue
			}
			advance(leaf.view.block)
			for i := range leaf.view.disp.pieces {
				advance(leaf.view.disp.pieces[i].obj)
			}
		}
		if layoutChanged {
			editor.assetGen.Add(1)
			// Embedded editors share the host's frame loop but keep their own
			// layout key. Route the invalidation through the editor that changed
			// so its host can include the new measured height in its layout key.
			editor.invalidate()
		}
	}
	visit(e)
	if nextFrame > 0 {
		// An animated asset asks for its next frame by changing the repaint
		// clock; the effect made with this view marks the surface, so the
		// timer carries state rather than asking for a frame itself.
		c.After(nextFrame, func() { e.requestRepaint() })
	}
}

// revealDebug appends one line to a log beside the app's temp files, so a jump
// that is too fast to see can be read afterwards. It is off unless
// TARN_REVEAL_DEBUG is set.
func revealDebug(format string, args ...any) {
	if os.Getenv("TARN_REVEAL_DEBUG") == "" {
		return
	}
	f, err := os.OpenFile(filepath.Join(os.TempDir(), "muse-reveal.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, format+"\n", args...)
}

// scrollIntoView scrolls the caret into view after it moved, or a source
// offset to the top for ScrollToOffset.
func (e *Editor) scrollIntoView() {
	if e.viewH <= 0 {
		return
	}
	if e.centerReveal {
		// A reveal still waits for its frame: when the reader already owns it,
		// the click that asked for the centre fires on the next frame instead
		// of pulling the page out from under the wheel.
		if !e.claimScrollCause(scrollReveal) {
			return
		}
		e.centerReveal = false
		e.wantReveal = false
		e.revealBounds(e.centerBox, revealCenter, revealDuration)
		return
	}
	if e.revealFirstLine {
		if !e.claimScrollCause(scrollReveal) {
			return
		}
		e.revealFirstLine = false
		e.wantReveal = false
		// The keyboard's way back to the top, at the same slow ease as the
		// other small reveals; it starts from where the view shows now, so
		// a wheel or a page jump it interrupted has already stopped.
		e.revealRange(e.firstLineStart(), e.firstLineStart(), revealTop, revealDuration)
		return
	}
	if e.hasScrollTo {
		// A deliberate jump lands where it aims; it outranks the anchor's
		// correction rather than carrying it to the requested source range.
		if !e.claimScrollCause(scrollReveal) {
			return
		}
		e.revealHorizontalCaret(e.scrollTo)
		e.hasScrollTo = false
		e.wantReveal = false
		if e.pageJump && e.pageJumpAlign == layout.PageJumpTopMargin {
			// The outline's heading goes through the one reveal too: the
			// helper keeps its top margin and the page-jump timing.
			e.revealRange(e.scrollTo, e.scrollTo, revealTop, 0)
		} else if r, ok := e.caretRectStatic(e.scrollTo); ok {
			target := e.pendingScrollTarget(r)
			if e.pageJump {
				e.scrollToTarget(target)
			} else {
				e.scroll.ScrollTo(e.scroll.X(), target)
			}
		}
		e.pageJump = false
		e.scrollCenter = false
		e.scrollPlacement = 0
		e.pageJumpAlign = layout.PageJumpNearest
		return
	}
	if !e.wantReveal {
		return
	}
	// The caret really moved, so this reveal outranks the anchor's
	// compensation. It claims the frame and then adds that correction back on
	// top of what it scrolls to: the reveal answers where the caret must be
	// seen, the anchor answers where the page must stay, and the reveal may
	// not throw the anchor's correction away.
	if !e.claimScrollCause(scrollReveal) {
		return
	}
	e.revealHorizontalCaret(e.selectionFocus())
	e.wantReveal = false
	r, ok := e.caretRectStatic(e.selectionFocus())
	if !ok {
		return
	}
	margin := min(e.lk.size*3, e.viewH/4)
	topMargin := max(margin, e.opts.TopInset+8)
	before := e.scroll.Y()
	switch {
	case r.Y < e.scroll.Y()+topMargin:
		e.scroll.ScrollTo(e.scroll.X(), e.revealTarget(max(r.Y-topMargin, 0)))
	case r.Y+r.H > e.scroll.Y()+e.viewH-margin:
		e.scroll.ScrollTo(e.scroll.X(), e.revealTarget(r.Y+r.H-e.viewH+margin))
	}
	if e.scroll.Y() != before {
		// The viewport moved after the band was laid out for the old one: the
		// blocks the new scroll exposes were never shaped, so they keep their
		// estimate and the document's height moves on its own. Drop the layout
		// so the next frame shapes what is actually on screen.
		e.leavesLaid = false
		e.invalidate()
	}
	revealDebug("reveal caret=%d rect=(x%.0f y%.0f h%.0f) scroll %.0f->%.0f viewH=%.0f docH=%.0f",
		e.selectionFocus(), r.X, r.Y, r.H, before, e.scroll.Y(), e.viewH, e.docH)
}

// revealTarget adds the anchor's correction from this frame to a caret
// reveal's own target, once. The reveal's target is where the caret has to be
// seen; the correction is what keeps a block measured a moment earlier under
// the same pixel. Without it the reveal, writing an absolute position, would
// undo the anchor and the page would jump.
func (e *Editor) revealTarget(target float32) float32 {
	target += e.takeScrollCompensation()
	// A reveal that runs past the document's end would leave the viewport
	// showing the overscan: the band laid out for it is shaped at a scroll the
	// document does not have, so the blocks the clamp then exposes stay
	// estimated and the page's height moves on its own.
	return min(max(target, 0), max(e.docH-e.viewH, 0))
}

// revealAlign says where in the viewport a revealed source range sits.
type revealAlign uint8

const (
	// revealTop lines the range's top up with the viewport, keeping the
	// two-line margin the outline has always landed above its heading.
	revealTop revealAlign = iota
	// revealCenter puts the range's middle in the middle of the viewport.
	revealCenter
)

// revealDuration is the short ease for a reveal that is not a long page jump:
// a keyboard move to the first line, and a clicked image.
const revealDuration = 170 * time.Millisecond

// revealOffset returns the scroll offset that reveals the span at y with
// height h, inside the document's scroll range: with revealTop the span's top
// sits margin below the viewport's top, and with revealCenter its middle sits
// in the middle of the viewport.
func revealOffset(y, h, viewH, maxY, margin float32, align revealAlign) float32 {
	target := y - margin
	if align == revealCenter {
		target = y + h/2 - viewH/2
	}
	return min(max(target, 0), max(maxY, 0))
}

// revealRange eases the viewport to the source range [start, end), with the
// alignment chosen. It is the one place a reveal becomes a scroll: the
// outline, the keyboard's return to the first line and a clicked image all
// pass their range and alignment here. A duration of 0 keeps the page-jump
// timing for the distance, as the outline has always had; a positive duration
// is the short ease of a deliberate, nearby reveal.
func (e *Editor) revealRange(start, end int, align revealAlign, duration time.Duration) {
	if e.viewH <= 0 {
		return
	}
	r, ok := e.revealRangeRect(start, end)
	if !ok {
		return
	}
	e.revealBounds(r, align, duration)
}

// revealBounds eases the viewport to a document-space box, with the alignment
// chosen. A click on an image passes the box it hit, which stays the image's
// own even when placing the caret there reveals its source.
func (e *Editor) revealBounds(r ui.Rect, align revealAlign, duration time.Duration) {
	if e.viewH <= 0 {
		return
	}
	margin := float32(0)
	if align == revealTop {
		margin = e.lk.size * 2
	}
	target := revealOffset(r.Y, r.H, e.viewH, max(e.docH-e.viewH, 0), margin, align)
	if duration > 0 {
		e.scroll.ScrollTo(e.scroll.X(), target, ui.Animation{Duration: duration, Ease: ui.EaseInOut})
		return
	}
	e.scrollToTarget(target)
}

// revealRangeRect gives the document-space box of the source range
// [start, end): the top and height of the leaves it touches. A range that
// starts the document starts above its first line, at the top of the editor's
// inset: revealing the first line from the top shows that band too.
func (e *Editor) revealRangeRect(start, end int) (ui.Rect, bool) {
	e.layoutIfNeeded()
	start = max(0, min(start, len(e.Source())))
	r, ok := e.caretRect(start)
	if !ok {
		return ui.Rect{}, false
	}
	if start <= e.firstLineStart() {
		r.Y = 0
	}
	// A leaf's y and height bound the box: a click lands on the line that
	// holds a block image, whose caret sits at the bottom of that line.
	include := func(off int) {
		l := e.leafAt(off)
		if l == nil {
			return
		}
		top, bottom := e.virtualYFor(l), e.virtualYFor(l)+l.h
		if top < r.Y {
			r.H += r.Y - top
			r.Y = top
		}
		r.H = max(r.H, bottom-r.Y)
	}
	include(start)
	if end > start {
		include(end)
	}
	return r, true
}

// firstLineStart returns the offset of the first line the keyboard can reach:
// the document's start, or the first stop when the frontmatter is hidden.
func (e *Editor) firstLineStart() int {
	start, _ := e.sourceLineRange(e.firstStop())
	return start
}

// onFirstLine reports whether off sits on the line the editor's top inset
// sits above.
func (e *Editor) onFirstLine(off int) bool {
	line, _ := e.sourceLineRange(off)
	return line <= e.firstLineStart()
}

// armFirstLineReveal records that the keyboard asked to go up. When the move
// reached the first line while the view is scrolled down, the next frame eases
// the viewport back to the top. Mouse caret placement never calls this, and a
// view already at the top is left alone.
func (e *Editor) armFirstLineReveal() {
	if e.scroll.Y() <= 0 || !e.onFirstLine(e.Caret()) {
		e.revealFirstLine = false
		return
	}
	e.revealFirstLine = true
}

func (e *Editor) pendingScrollTarget(r ui.Rect) float32 {
	maxY := max(e.docH-e.viewH, 0)
	if e.pageJump {
		var target float32
		switch e.pageJumpAlign {
		case layout.PageJumpTopMargin:
			target = r.Y - e.lk.size*2
		case layout.PageJumpCenter:
			target = r.Y - (e.viewH-r.H)/2
		case layout.PageJumpTop:
			target = r.Y
		case layout.PageJumpBottom:
			target = r.Y + r.H - e.viewH
		case layout.PageJumpNearest:
			topMargin := max(min(e.lk.size*3, e.viewH/4), e.opts.TopInset+8)
			bottomMargin := min(e.lk.size*3, e.viewH/4)
			target = e.scroll.Y()
			if r.Y < e.scroll.Y()+topMargin {
				target = r.Y - topMargin
			} else if r.Y+r.H > e.scroll.Y()+e.viewH-bottomMargin {
				target = r.Y + r.H - e.viewH + bottomMargin
			}
		default:
			target = r.Y - e.lk.size*2
		}
		return min(max(target, 0), maxY)
	}
	switch e.scrollPlacement {
	case input.CaretLineTop:
		return min(max(r.Y, 0), maxY)
	case input.CaretLineCenter:
		return min(max(r.Y-(e.viewH-r.H)/2, 0), maxY)
	case input.CaretLineBottom:
		return min(max(r.Y+r.H-e.viewH, 0), maxY)
	default:
		if e.scrollCenter {
			return min(max(r.Y-(e.viewH-r.H)/2, 0), maxY)
		}
		return min(max(r.Y-e.lk.size*2, 0), maxY)
	}
}

// Small moves stay immediate. Longer distances add duration logarithmically,
// so an extreme jump is still quick instead of scaling with document length.
const (
	pageJumpMinDistanceInViews = float32(0.25)
	pageJumpMinDistance        = float32(120)
	pageJumpMaxDuration        = 400 * time.Millisecond
	// A virtual layout still walks its leaves to refresh absolute geometry at
	// each scroll position. Bound that repeated work for very large notes.
	pageJumpMaxAnimatedLeaves = 4096
)

func pageJumpDuration(distance, viewH float32) time.Duration {
	threshold := max(viewH*pageJumpMinDistanceInViews, pageJumpMinDistance)
	if distance <= threshold {
		return 0
	}
	extra := math.Log2(float64(distance / threshold))
	d := 170*time.Millisecond + time.Duration(extra*55*float64(time.Millisecond))
	return min(d, pageJumpMaxDuration)
}

func pageJumpAnimationDuration(distance, viewH float32, leaves int, enabled bool) time.Duration {
	if !enabled || leaves > pageJumpMaxAnimatedLeaves {
		return 0
	}
	return pageJumpDuration(distance, viewH)
}

func (e *Editor) scrollToTarget(target float32) {
	distance := float32(math.Abs(float64(target - e.scroll.Y())))
	duration := pageJumpAnimationDuration(distance, e.viewH, len(e.leaves), e.opts.SmoothPageJumps)
	if duration > 0 {
		e.scroll.ScrollTo(e.scroll.X(), target, ui.Animation{Duration: duration, Ease: ui.EaseInOut})
		return
	}
	if e.scroll.Scrolling() {
		// Retarget an in-flight page glide with a one-tick linear transition;
		// ScrollState has no separate cancel operation.
		e.scroll.ScrollTo(e.scroll.X(), target, ui.Animation{Duration: time.Nanosecond, Ease: ui.Linear})
	} else {
		e.scroll.ScrollTo(e.scroll.X(), target)
	}
}

// textData returns text as clipboard data.
func textData(s string) mygotransfer.Data { return mygotransfer.TextData(s) }

// menu builds the editor context menu using the same command entry points as
// the toolbar and keyboard bindings.
func (e *Editor) menu(m *ui.Menu) {
	e.layoutIfNeeded()
	if source := e.contextDiagramSource; source != "" {
		m.Item(i18n.EditorDiagramPreviewAction()).OnClick(func() {
			e.previewDiagram(source)
		})
		return
	}
	if imagePath := e.contextImagePath; imagePath != "" {
		m.Item(i18n.CommonCopyAction()).OnClick(func() {
			e.copyImageObject(imagePath)
		})
		m.Item(i18n.CommonCopyAsMarkdown()).OnClick(func() {
			e.copyImageObjectAs(imagePath, blockcopy.Markdown)
		})
		m.Item(i18n.CommonCopyAsPlainText()).OnClick(func() {
			e.copyImageObjectAs(imagePath, blockcopy.Plain)
		})
		if e.opts.OnImagePreview != nil {
			m.Item(i18n.ImagePreviewTitle()).OnClick(func() { e.opts.OnImagePreview(imagePath) })
		}
		// The block's own items (its copy group and source toggle) come from
		// its capabilities; the reference copy above is the image object's,
		// not the block's CopySource.
		if e.contextImageAt >= 0 {
			e.blockMenuChoices(m, e.leafAt(e.contextImageAt))
		}
		return
	}
	// The clipboard group comes from the shared menu model: the same rows,
	// labels, accelerators and enablement feed the platform menu.
	for _, item := range editormenu.Clipboard() {
		e.menuCommand(m, item)
	}
	menuBlock := e.leafAt(e.Caret())
	blockCopyAs := e.blockMenuOffersCopyAs(menuBlock)
	if !blockCopyAs {
		m.Item(i18n.CommonCopyAsMarkdown()).Disabled(!e.commandEnabled(commandCopy)).OnClick(func() { e.CopyAs(blockcopy.Markdown) })
		m.Item(i18n.CommonCopyAsPlainText()).Disabled(!e.commandEnabled(commandCopy)).OnClick(func() { e.CopyAs(blockcopy.Plain) })
	}
	m.Separator()
	// The block at the caret supplies its own items: a link opens, a block
	// copies its own representations, a table or picture toggles its source.
	// The generic Cut/Copy/Paste above stay about the text selection.
	blockItemsShown := false
	if url := e.linkAt(e.Caret()); url != "" {
		e.blockMenuChoices(m, menuBlock)
		blockItemsShown = true
		m.Item(i18n.CommonCopyLinkAddress()).OnClick(func() {
			if e.opts.WriteClipboard != nil {
				e.opts.WriteClipboard(textData(url))
			} else {
				ui.Current().WriteClipboard(url)
			}
		})
		m.Separator()
	}
	if !blockItemsShown {
		e.blockMenuChoices(m, menuBlock)
	}
	if t, _, _ := e.cellPos(e.Caret()); t != nil {
		m.Submenu(i18n.EditorTableMenu(), func(m *ui.Menu) {
			for _, spec := range tableCommandSpecs {
				if spec.separator {
					m.Separator()
					continue
				}
				m.Item(spec.label()).OnClick(func() {
					e.TableCommand(spec.id)
				})
			}
		})
	}
	m.Submenu(i18n.EditorParagraphMenu(), func(m *ui.Menu) {
		lv := e.headingLevel()
		for _, item := range editormenu.Paragraph() {
			if item.Separator {
				m.Separator()
				continue
			}
			mi := m.Item(item.Label())
			if item.HasShortcut {
				mi = mi.Shortcut(item.Mods, item.Key)
			}
			if item.ID == editormenu.Body || strings.HasPrefix(string(item.ID), "paragraph.heading-") {
				mi = mi.Shortcut(ui.Cmd, ui.Key0+ui.Key(item.Level)).Checked(lv == item.Level)
			}
			mi.OnClick(func() { e.RunCommand(item.ID, item.Level) })
		}
	})
	m.Submenu(i18n.EditorFormatMenu(), func(m *ui.Menu) {
		for _, item := range editormenu.Format() {
			e.menuCommand(m, item)
		}
	})
	m.Separator()
	m.Item(i18n.CommonSelectAllAction()).Shortcut(ui.Cmd, ui.KeyA).OnClick(func() {
		e.SelectAll()
	})
}

// menuCommand renders one shared menu row and runs it through the single
// command entry point.
func (e *Editor) menuCommand(m *ui.Menu, item editormenu.Item) {
	mi := m.Item(item.Label())
	if item.HasShortcut {
		mi = mi.Shortcut(item.Mods, item.Key)
	}
	if !e.CommandEnabled(item.ID) {
		mi = mi.Disabled(true)
	}
	mi.OnClick(func() { e.RunCommand(item.ID, item.Level) })
}
