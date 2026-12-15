package editor

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/editor/core/markdown/diagrams"
	"github.com/wheregrassdreams/tarn/editor/core/markdown/syntax"
	helix "github.com/wheregrassdreams/tarn/editor/core/text/helix"
	"github.com/wheregrassdreams/tarn/internal/editor/blockcaps"
	blockcopy "github.com/wheregrassdreams/tarn/internal/editor/blockcopy"
	media "github.com/wheregrassdreams/tarn/internal/editor/blocks/media"
	render "github.com/wheregrassdreams/tarn/internal/editor/render"
	"github.com/wheregrassdreams/tarn/markdown/images"
	texmath "github.com/wheregrassdreams/tarn/markdown/render/math"
	"strings"
	"time"
)

// editorMediaHost supplies only vault resolution and asset acquisition. The
// media package owns image metrics, placeholder sizing, and bitmap refresh.
type editorMediaHost struct{ editor *Editor }

func (h editorMediaHost) ResolveImage(destination string) string {
	e := h.editor
	if e.opts.ResolveImage != nil {
		return e.opts.ResolveImage(destination, e.opts.BaseDir, e.opts.AssetRoot)
	}
	return images.ResolveSource(destination, images.SourceOptions{
		BaseDir: e.opts.BaseDir, Root: e.opts.AssetRoot, LocalFiles: e.opts.ImageLocalFiles,
	})
}

func (h editorMediaHost) LoadImage(path string, dataURL bool, targetWidth int) *images.Asset {
	e := h.editor
	source := images.SourceOptions{BaseDir: e.opts.BaseDir, Root: e.opts.AssetRoot, LocalFiles: e.opts.ImageLocalFiles}
	if dataURL {
		return e.dataImageAssets.Load(path, images.LoadOptions{
			Source: images.SourceOptions{LocalFiles: e.opts.ImageLocalFiles}, Store: e.opts.ImageCacheStore,
			TargetWidth: targetWidth,
		}, e.assetMeasured, e.assetLoaded)
	}
	return images.Load(path, images.LoadOptions{
		Source: source, Store: e.opts.ImageCacheStore, TargetWidth: targetWidth,
	}, e.assetMeasured, e.assetLoaded)
}

// DecodeWidth is the page's widest picture box, not the current column. The
// column shrinks with the pane while the page's maximum stays put, so keying
// the decode to the column threw the picture away every 32 DIP of a resize
// and showed its skeleton until the replacement decoded. One width per page
// also keeps a data URL's registry to one entry instead of one per column.
func (h editorMediaHost) DecodeWidth() int {
	return media.ImageTargetWidth(h.editor.columnMaxWidth())
}

func (e *Editor) imageObject(destination, alt string, width float32, alone bool) *object {
	image := media.NewImageObject(editorMediaHost{editor: e}, destination, alt, width, e.lk.size, alone)
	return objectFromMediaImage(image, media.ImageSize{}, width)
}

func (e *Editor) sizedImage(destination, alt string, size media.ImageSize, width float32, alone bool) *object {
	image := media.NewImageObject(editorMediaHost{editor: e}, destination, alt, width, e.lk.size, alone)
	if image == nil {
		return nil
	}
	image.ApplySize(size, width)
	return objectFromMediaImage(image, size, width)
}

// objectFromMediaImage turns the media projection into a layout object. Its
// box is settled from the source's intrinsic pixels so the same picture keeps
// the same height whether or not this frame still holds its decoded bitmap.
func objectFromMediaImage(image *media.ImageObject, size media.ImageSize, width float32) *object {
	if image == nil {
		return nil
	}
	settleImageGeometry(image, size, width)
	return &object{
		asset: image.Asset, bmp: image.Bitmap, assetFrameVersion: image.FrameVersion,
		imageSettled: image.Settled(),
		imagePath:    image.Path, imageDest: image.Destination,
		alt: image.Alt, w: image.Width, h: image.Height, descent: image.Descent, block: image.Block,
		mediaImage: image,
	}
}

func (e *Editor) htmlImageObject(html string, width float32) *object {
	src, alt, _, imageWidth, imageHeight, ok := syntax.HTMLOnlyImage(html)
	if !ok {
		return nil
	}
	size := media.ImageSize{Width: imageWidth, Height: imageHeight}
	if i := strings.Index(strings.ToLower(html), "<img"); i >= 0 {
		if j := strings.IndexByte(html[i:], '>'); j >= 0 {
			if _, _, parsed, ok := render.HTMLImageTag(html[i : i+j+1]); ok {
				size = media.ImageSize{Width: parsed.Width, Height: parsed.Height, Zoom: parsed.Zoom}
			}
		}
	}
	return e.sizedImage(src, alt, size, width, true)
}

func (o *object) refreshAssetBitmap() {
	if o == nil {
		return
	}
	if o.mediaImage != nil {
		o.mediaImage.Refresh()
		o.bmp, o.assetFrameVersion = o.mediaImage.Bitmap, o.mediaImage.FrameVersion
		return
	}
	o.bmp, o.assetFrameVersion = media.RefreshImageBitmap(o.asset, o.bmp, o.assetFrameVersion)
}

// assetMeasured bumps the layout generation when a source's header arrives:
// the box the picture will take is now known, and the page must measure again.
func (e *Editor) assetMeasured() {
	e.assetGen.Add(1)
	e.assetLoaded()
}

// assetLoaded asks for a frame once pixels land. It does not invalidate the
// layout: the header has already settled the box, and the paint refreshes the
// block's bitmap in place. A picture whose header never named a size is
// re-measured by advanceVisibleImageAssets when its bitmap arrives.
//
// The surface itself is marked, not only the shell: a retained window runs no
// view on an invalidate, so a decode that lands after the frame that asked for
// it would otherwise keep the skeleton until the next unrelated repaint.
func (e *Editor) assetLoaded() {
	e.invalidate()
}

func (e *Editor) mathObject(tex string, size float32, display bool) *object {
	formula, ok := media.TypesetInline(tex, size, display)
	if !ok {
		return nil
	}
	return objectFromMath(formula)
}

func (e *Editor) mathBlockObject(tex string, width float32) *object {
	formula, ok := media.TypesetBlock(tex, e.lk.size, width)
	if !ok {
		return nil
	}
	return objectFromMath(formula)
}

func objectFromMath(formula media.MathObject) *object {
	return &object{math: formula.Raster, w: formula.Width, h: formula.Height, descent: formula.Descent, block: formula.Block}
}

func (e *Editor) sketchOptions() diagrams.Options {
	return diagrams.Options{Theme: media.DiagramTheme(e.lk.panel, e.lk.text, e.lk.muted, e.lk.border, e.lk.codeBg, e.lk.accent)}
}

var _ media.ImageHost = editorMediaHost{}

// imageHit and the adapter around it remain at the editor host because they
// join a media control target to the editor's leaf and source transaction.
type imageHit struct {
	obj  *object
	box  ui.Rect
	leaf *leaf
}

type imageResizeDrag struct {
	hit     imageHit
	gesture media.ImageResizeGesture
}

type editorImageResizeHost struct{ editor *Editor }

func (h editorImageResizeHost) Source() string { return h.editor.Source() }

func (h editorImageResizeHost) CommitImageResize(from, to int, replacement string) {
	e := h.editor
	e.replace(from, to, replacement)
	e.commit(e.Session.Selection().Anchor, e.Caret())
	e.invalidate()
}

func (e *Editor) applyImagePreview(obj *object, from, to int) {
	d := e.imageDrag
	if d == nil || d.hit.obj == nil || d.hit.obj.imageSource.From != from || d.hit.obj.imageSource.To != to || obj == nil {
		return
	}
	if obj.mediaImage != nil {
		obj.mediaImage.ApplyPreviewWidth(d.gesture.PreviewWidth())
		obj.bmp, obj.assetFrameVersion = obj.mediaImage.Bitmap, obj.mediaImage.FrameVersion
		obj.w, obj.h, obj.descent = obj.mediaImage.Width, obj.mediaImage.Height, obj.mediaImage.Descent
	}
}

func (e *Editor) resizeImageSource(hit imageHit, width float32) {
	obj := hit.obj
	if obj == nil {
		return
	}
	var intrinsicWidth, intrinsicHeight float32
	obj.refreshAssetBitmap()
	if obj.bmp != nil {
		w, h := obj.bmp.Size()
		intrinsicWidth, intrinsicHeight = float32(w), float32(h)
	} else if obj.asset != nil {
		if size, ok := obj.asset.IntrinsicSize(); ok {
			intrinsicWidth, intrinsicHeight = float32(size.X), float32(size.Y)
		}
	}
	media.ResizeImageSource(editorImageResizeHost{editor: e}, obj.imageSource, width, intrinsicWidth, intrinsicHeight)
}

func (e *Editor) imageAt(x, y float32) (imageHit, bool) {
	for i := len(e.imageHits) - 1; i >= 0; i-- {
		h := e.imageHits[i]
		if h.box.Contains(ui.Point{X: x, Y: y}) {
			return h, true
		}
	}
	return imageHit{}, false
}

// imageChromeHit returns the image whose chrome is shown: the one under the
// pointer, or the one being resized, whose handle must stay under the pointer
// that took it even as the pointer leaves the picture. The build and paint
// passes share this one rule.
func (e *Editor) imageChromeHit() (imageHit, bool) {
	if hit, ok := e.imageAt(e.pointerX, e.pointerY); ok {
		return hit, true
	}
	d := e.imageDrag
	if d == nil || d.hit.obj == nil {
		return imageHit{}, false
	}
	for i := len(e.imageHits) - 1; i >= 0; i-- {
		hit := e.imageHits[i]
		if hit.obj != nil && hit.obj.imageSource.From == d.hit.obj.imageSource.From && hit.obj.imageSource.To == d.hit.obj.imageSource.To {
			return hit, true
		}
	}
	return imageHit{}, false
}

// pictureEnteredChromeHit is the picture whose actions stay reachable while
// its own Markdown is open: the pointer is on the slot, not necessarily on the
// shrunk picture below the line. Without it the row would vanish the moment
// the picture moved out from under the pointer that opened it.
func (e *Editor) pictureEnteredChromeHit() (imageHit, bool) {
	if !e.vimImageEnter.active {
		return imageHit{}, false
	}
	for i := len(e.imageHits) - 1; i >= 0; i-- {
		hit := e.imageHits[i]
		if hit.leaf == nil || !e.pictureEntered(hit.leaf) {
			continue
		}
		if slot, ok := e.pictureEnteredSlot(hit.leaf); ok && slot.Contains(ui.Point{X: e.pointerX, Y: e.pointerY}) {
			return hit, true
		}
	}
	return imageHit{}, false
}

// copyImageObject places an Obsidian-compatible internal embed on the
// Markdown clipboard, keeping the original asset file in place.
func (e *Editor) copyImageObject(path string) {
	if !e.writeCopyable(e.imageCopyObject(path)) {
		return
	}
}

// writeCopyable writes one block's flavours through the same adapter Copy
// uses, so a path-only image copy carries pixels and a file URL too.
func (e *Editor) writeCopyable(c blockcopy.Copyable) bool {
	if c == nil {
		return false
	}
	if err := blockcopy.Copy(editorClipboard{e: e}, c, e.copyContext()); err != nil {
		return false
	}
	if e.opts.OnCopied != nil {
		e.opts.OnCopied(c.CopyLabel())
	}
	return true
}

// CopyImageObject copies an image as an internal Markdown embed without
// changing the asset file. Workbench clipboard commands use this entry point.
func (e *Editor) CopyImageObject(path string) {
	e.copyImageObject(path)
}

// imageAlignCenter reports whether a standalone image is centred. A block image
// is always centred: the state defaults to centred, and nothing in the UI
// stores left any more (see toggleImageAlignment, kept for a future layout).
func (e *Editor) imageAlignCenter(sourceFrom int) bool {
	return e.imageAlignments.Centered(sourceFrom)
}

// toggleImageAlignment is kept for a future block-level layout: a block image
// is centred and nothing in the UI offers left alignment, so no UI path reaches
// it today.
func (e *Editor) toggleImageAlignment(hit imageHit) {
	if hit.obj == nil || !hit.obj.block || hit.obj.imageSource.From < 0 {
		return
	}
	e.imageAlignments.Toggle(hit.obj.imageSource.From)
	e.views = make(map[viewKey]*leafView)
	for _, l := range e.leaves {
		l.view = nil
	}
	e.leavesLaid = false
	e.invalidate()
}

// previewDiagram exports a detached diagram model to the app-owned preview
// surface. It only reads the source and current theme; it does not change the
// source, selection, caret, or inline diagram state.
func (e *Editor) previewDiagram(source string) bool {
	if e.opts.OnDiagramPreview == nil {
		return false
	}
	result, ok := media.PreviewDiagram(source, e.diagramTheme())
	if !ok {
		return false
	}
	e.opts.OnDiagramPreview(strings.Clone(source), result)
	return true
}

func (e *Editor) diagramTheme() *diagrams.Theme {
	if e.lk == (look{}) {
		return nil
	}
	return media.DiagramTheme(e.lk.panel, e.lk.text, e.lk.muted, e.lk.border, e.lk.codeBg, e.lk.accent)
}

// InlineMathPreview is the editor host seam for the media-owned preview
// behavior. The adapter exposes values and narrow operations only.
func (e *Editor) InlineMathPreview() (media.MathPreviewFrame, bool) {
	if e == nil {
		return media.MathPreviewFrame{}, false
	}
	return media.InlineMathPreview(editorInlineMathHost{editor: e})
}

type editorInlineMathHost struct{ editor *Editor }

// PreviewAllowed asks the formula's block for its card rule instead of
// deciding by itself: the maths result is a hover card whose trigger is the
// caret, the same mechanism as a note link's card.
func (h editorInlineMathHost) PreviewAllowed() bool {
	e := h.editor
	if e == nil || !e.focused || e.isComposing() || e.inlineMath.PreviewHidden() {
		return false
	}
	session, active := e.inlineMath.Range()
	if !active {
		return false
	}
	l := e.leafAt(session.Start)
	if l == nil {
		return false
	}
	card, ok := e.blockCaps(l).HoverCard()
	if !ok {
		return false
	}
	spec, ok := card.CardFor(blockcaps.TargetMath, blockcaps.Range{Start: session.Start, End: session.End})
	if !ok {
		return false
	}
	return spec.Trigger.Holds(blockcaps.Triggers{
		CaretInside: e.inlineMath.ContainsCaret(e.Caret()),
		Focus:       e.focused,
	})
}

func (h editorInlineMathHost) ActiveFormula() (int, string, bool) {
	start, _, tex, ok := h.editor.activeInlineMath()
	return start, tex, ok
}

func (h editorInlineMathHost) CaretRect(offset int) (ui.Rect, bool) {
	return h.editor.caretRect(offset)
}

func (h editorInlineMathHost) CaretOffset() int { return h.editor.Caret() }

func (h editorInlineMathHost) Viewport() (media.Viewport, float32) {
	e := h.editor
	return media.Viewport{X: e.viewport.X, Y: e.viewport.Y, W: e.viewport.W, H: e.viewport.H}, e.scroll.Y()
}

func (h editorInlineMathHost) TextStyle() (float32, string, bool) {
	e := h.editor
	return e.lk.size, e.lk.font, e.lk.dark
}

func (h editorInlineMathHost) Typeset(tex string, fontSize float32) (*texmath.Raster, float32, float32, float32, bool) {
	obj, ok := media.TypesetInline(tex, fontSize, false)
	if !ok || obj.Raster == nil {
		return nil, 0, 0, 0, false
	}
	return obj.Raster, obj.Width, obj.Height, obj.Descent, true
}

// viewInlines uses the syntax-owned large-image scanner only for paragraph
// leaves. The parser remains the fallback for every other Markdown form.
func (e *Editor) viewInlines(l *leaf) []syntax.IncrementalInline {
	ins := e.rawViewInlines(l)
	if l.kind != kPara {
		return ins
	}
	// A paragraph's wiki image embeds are images written another way: the
	// display sees the image inline their picture, slot and entered line
	// already know, over the embed's own source range.
	return wikiImageInlines(e.Source(), ins)
}

func (e *Editor) rawViewInlines(l *leaf) []syntax.IncrementalInline {
	if l == nil || l.id < 0 || e.p.Parser() == nil {
		return nil
	}
	if imageOnly := e.p.ImageInlines(); len(imageOnly) > 0 && imageOnly[0].Start == l.start && imageOnly[0].End <= l.end {
		return imageOnly
	}
	if cached, ok := e.largeDataImageCache.Lookup(e.Session.Revision(), l.id); ok {
		return cached
	}
	if l.kind == kPara {
		if inlines, ok := syntax.LargeDataImageInlines(e.Source(), l.start, l.end); ok {
			e.largeDataImageCache.Store(e.Session.Revision(), l.id, inlines)
			return inlines
		}
	}
	return e.p.Parser().Inlines(l.id)
}

func (e *Editor) isInlineMathRange(start, end int) bool {
	if start < 0 || end > len(e.Source()) || end <= start {
		return false
	}
	e.sync()
	i := e.leafIndex(start)
	if i < 0 {
		return false
	}
	l := e.leaves[i]
	if l.id < 0 || end > l.end {
		return false
	}
	for _, in := range e.p.Parser().Inlines(l.id) {
		if in.Kind == syntax.IncrementalMath && in.Start == start && in.End == end {
			return true
		}
	}
	return false
}

// activeInlineMath reports source bounds including delimiters and the TeX
// inside them. The range survives invalid TeX while editing.
func (e *Editor) activeInlineMath() (start, end int, tex string, ok bool) {
	if !e.focused {
		e.inlineMath.Clear()
		return
	}
	if e.inlineMath.Active() {
		e.inlineMath.Validate(len(e.Source()), e.Caret())
	}
	if !e.inlineMath.Active() {
		e.sync()
		i := e.leafIndex(e.Caret())
		if i < 0 {
			return
		}
		l := e.leaves[i]
		if l.id < 0 {
			return
		}
		for _, in := range e.p.Parser().Inlines(l.id) {
			if in.Kind == syntax.IncrementalMath && in.Start <= e.Caret() && e.Caret() <= in.End {
				e.inlineMath.Begin(in.Start, in.End)
				break
			}
		}
		if !e.inlineMath.Active() {
			return
		}
	}
	r, _ := e.inlineMath.Range()
	content, ok := e.inlineMath.ContentBounds(e.Source())
	if !ok {
		return
	}
	return r.Start, r.End, e.Source()[content.Start:content.End], true
}

// inlineMathRange projects the real editing session into a speculative view.
func (e *Editor) inlineMathRange(l *leaf, at int) (int, int, bool) {
	if l == nil {
		return 0, 0, false
	}
	r, ok := e.inlineMath.Project(e.Caret(), at, l.lineStart, l.end)
	return r.Start, r.End, ok
}

// vimImageRowMarkerW is how wide the walked row's gutter bar is: one short
// stroke, not a strip.
const vimImageRowMarkerW float32 = 2

// clearVimImageRow ends the walk of a picture. The picture it was walking grows
// back instead of snapping, from wherever the entry had reached.
func (e *Editor) clearVimImageRow() {
	if state, ok := e.vimImageRows.State(); ok {
		e.beginVimImageExit(state.LineStart, e.vimClock())
	}
	e.vimImageRows.Clear()
}

func (e *Editor) vimImageRowState() (media.VirtualImageRow, bool) { return e.vimImageRows.State() }

func (e *Editor) vimImageRowsActive() bool {
	return e.opts.VimBlockWalk == VimWalkLines && e.Keymap() == "vim" && e.vimController().Mode() != helix.ModeInsert
}

// vimImageGeometry returns the picture block's slot in document coordinates
// and its number of virtual rows. Only standalone image leaves participate;
// inline images keep their ordinary text-line navigation.
func (e *Editor) vimImageGeometry(l *leaf) (ui.Rect, int, bool) {
	host, ok := e.vimHostForLeaf(l)
	if !ok {
		return ui.Rect{}, 0, false
	}
	rows := max(host.Lines(), 1)
	_, slot, _, ok := e.pictureGeometry(l)
	if !ok || rows < 2 {
		return ui.Rect{}, 0, false
	}
	return slot, rows, true
}

// vimImageRowScrollRect is where a walked picture row stands in the document,
// for scrolling it into view. Only its vertical position is used: the row has
// no text and no caret of its own, and nothing paints this box.
func (e *Editor) vimImageRowScrollRect(l *leaf) (ui.Rect, bool) {
	state, active := e.vimImageRows.State()
	if !active || l == nil || l.lineStart != state.LineStart {
		return ui.Rect{}, false
	}
	if state.Row == 0 {
		// The block's first row is its Markdown line, real text: the caret
		// is the text's own, wherever on the line it stands.
		return ui.Rect{}, false
	}
	box, rows, ok := e.vimImageGeometry(l)
	if !ok {
		e.clearVimImageRow()
		return ui.Rect{}, false
	}
	lineHeight := max(e.lk.size*e.lk.lh, 1)
	_, offset, height, ok := e.vimImageRows.CaretY(rows, lineHeight)
	if !ok {
		return ui.Rect{}, false
	}
	y := box.Y + offset
	return ui.Rect{X: box.X, Y: y, W: 1, H: min(height, box.Y+box.H-y)}, true
}

// vimImageRowMarkerRect is the quiet mark of the picture row the cursor walks:
// a short bar in the gutter beside the slot, in the strip the block's grip
// stands in. A picture's rows below its Markdown line hold no text, so the bar
// must read as a position in the block rather than as something to type into;
// the picture's own edge stays clean, and a window too narrow for a grip has
// no gutter to put the bar in either.
func (e *Editor) vimImageRowMarkerRect(l *leaf) (ui.Rect, bool) {
	state, active := e.vimImageRows.State()
	if !active || l == nil || l.lineStart != state.LineStart || state.Row == 0 {
		return ui.Rect{}, false
	}
	slot, rows, ok := e.vimImageGeometry(l)
	if !ok {
		return ui.Rect{}, false
	}
	lineHeight := max(e.lk.size*e.lk.lh, 1)
	_, offset, height, ok := e.vimImageRows.CaretY(rows, lineHeight)
	if !ok {
		return ui.Rect{}, false
	}
	y := slot.Y + offset
	h := min(min(height, lineHeight), slot.Y+slot.H-y)
	grip, ok := e.blockGripRect(l)
	if !ok || h <= 0 {
		return ui.Rect{}, false
	}
	return ui.Rect{X: grip.X + (grip.W-vimImageRowMarkerW)/2, Y: y, W: vimImageRowMarkerW, H: h}, true
}

// moveVimImageRow consumes vertical movement while the virtual caret is
// inside a tall image. Crossing either image edge falls through to ordinary
// document navigation.
func (e *Editor) moveVimImageRow(dir int, extend bool) bool {
	state, active := e.vimImageRows.State()
	if !active || dir == 0 {
		return false
	}
	l := e.leafAt(state.LineStart)
	_, rows, ok := e.vimImageGeometry(l)
	if !ok {
		e.clearVimImageRow()
		return false
	}
	if !e.vimImageRows.Move(dir, rows) {
		// Crossing an edge leaves the block, and the walk's state is already
		// gone: start the picture's restore here, from where it was drawn.
		e.beginVimImageExit(state.LineStart, e.vimClock())
		return false
	}
	if extend {
		e.setSessionInclusive(false)
		e.setSessionLinewise(true)
	}
	e.wantReveal = true
	e.invalidate()
	return true
}

func (e *Editor) enterVimImageRow(l *leaf, dir int, extend bool) bool {
	if !e.vimImageRowsActive() {
		return false
	}
	_, rows, ok := e.vimImageGeometry(l)
	if !ok {
		return false
	}
	if !e.vimImageRows.Enter(l.lineStart, rows, dir) {
		return false
	}
	// Vim's way in shows the block's Markdown line: it is the only text the
	// block has, and the row the walk starts on. The note that follows this
	// move lands the caret in the alt text; a selection being extended keeps
	// its own head on the line instead.
	e.enterPicture(l, enteredForVim, time.Now())
	e.setCaretKeepGoal(l.lineStart, extend)
	if extend {
		e.setSessionInclusive(false)
		e.setSessionLinewise(true)
	}
	return true
}

func (e *Editor) vimVirtualImageLineRange() (int, int, bool) {
	state, active := e.vimImageRows.State()
	if !active || !e.vimImageRowsActive() || state.Row == 0 {
		// Row 0 is the block's Markdown line, real text: an edit there is the
		// ordinary one, character by character. Only the picture's rows
		// below it stand for the line as a whole.
		return 0, 0, false
	}
	l := e.leafAt(state.LineStart)
	if _, _, ok := e.vimImageGeometry(l); !ok {
		return 0, 0, false
	}
	a, z := e.sourceLineRange(state.LineStart)
	if z < len(e.Source()) {
		z++
	}
	return a, z, z > a
}
