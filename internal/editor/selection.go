package editor

import (
	"github.com/egoist/mygo/transfer"
	"github.com/wheregrassdreams/tarn/editor/core/markdown/paragraph"
	syntax "github.com/wheregrassdreams/tarn/editor/core/markdown/syntax"
	"github.com/wheregrassdreams/tarn/editor/core/text/helix"
	editormodel "github.com/wheregrassdreams/tarn/editor/core/text/session"
	"github.com/wheregrassdreams/tarn/internal/editor/blockcaps"
	blockcopy "github.com/wheregrassdreams/tarn/internal/editor/blockcopy"
	tableui "github.com/wheregrassdreams/tarn/internal/editor/blocks/table"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// selectionKind names which target owns the current selection. The editor
// keeps the targets themselves in their own state; this value is the one
// read-side projection every caller shares.
type selectionKind uint8

const (
	selectionText selectionKind = iota
	selectionBlockRect
	selectionTable
)

// selectionValue is a selection read once: kind, text metadata, the structure
// that owns it, its source envelope and its ordered ranges. Callers that used
// to re-derive these independently (selection, SelectionRanges, SelectedText,
// Place) consume this value instead.
type selectionValue struct {
	kind      selectionKind
	text      editormodel.Selection
	table     *tableSelection
	block     *blockSelection
	object    *objectSelection
	envelope  Range
	ranges    []Range
	structure bool // a table or block target exists, even if its range failed
}

// currentSelection reads the active selection from Session, table and block
// state. Table projection wins, then a geometric block, then text.
func (e *Editor) currentSelection() selectionValue {
	v := selectionValue{
		kind:      selectionText,
		text:      e.Session.Selection(),
		object:    e.selectedObject,
		structure: e.tableSelection != nil || e.block != nil,
	}
	if s := e.tableSelection; s != nil {
		if a, z, ok := e.tableSelectionSourceRange(e.tableSelectionLeaf(), s); ok {
			v.kind = selectionTable
			v.table = s
			v.envelope = Range{Start: a, End: z}
			if a < z {
				v.ranges = []Range{{Start: a, End: z}}
			}
			return v
		}
	}
	if b := e.block; b != nil {
		v.kind = selectionBlockRect
		v.block = b
		rs := e.blockRanges()
		if len(rs) > 0 {
			v.envelope = Range{Start: rs[0].Start, End: rs[len(rs)-1].End}
			v.ranges = rs
		}
		return v
	}
	a, z := e.textSelectionEnvelope()
	v.envelope = Range{Start: a, End: z}
	if a < z {
		v.ranges = []Range{{Start: a, End: z}}
	}
	return v
}

// textSelectionEnvelope normalizes Session's anchor/head for linewise,
// inclusive and reversed selections.
func (e *Editor) textSelectionEnvelope() (int, int) {
	if e.Session.Selection().Linewise {
		aa, _ := e.sourceLineRange(e.Session.Selection().Anchor)
		ca, cz := e.sourceLineRange(e.Caret())
		if cz < len(e.Source()) {
			cz++
		}
		if aa <= ca {
			return aa, cz
		}
		_, az := e.sourceLineRange(e.Session.Selection().Anchor)
		if az < len(e.Source()) {
			az++
		}
		return ca, az
	}
	if e.Session.Selection().Anchor < e.Caret() {
		if e.Session.Selection().Inclusive {
			return e.Session.Selection().Anchor, e.nextGraphemeBoundary(e.Caret())
		}
		return e.Session.Selection().Anchor, e.Caret()
	}
	if e.Session.Selection().Inclusive {
		return e.Caret(), e.nextGraphemeBoundary(e.Session.Selection().Anchor)
	}
	return e.Caret(), e.Session.Selection().Anchor
}

// SelectionRanges returns the active selection as ordered, half-open UTF-8
// source ranges. A visual block is represented by one range per display row.
func (e *Editor) SelectionRanges() []Range {
	return e.currentSelection().ranges
}

func normalizeRanges(in []Range) []Range {
	r := append([]Range(nil), in...)
	sort.Slice(r, func(i, j int) bool {
		if r[i].Start == r[j].Start {
			return r[i].End < r[j].End
		}
		return r[i].Start < r[j].Start
	})
	out := r[:0]
	for _, v := range r {
		if v.End < v.Start {
			v.Start, v.End = v.End, v.Start
		}
		if v.Start == v.End {
			continue
		}
		if len(out) > 0 && v.Start < out[len(out)-1].End {
			if v.End > out[len(out)-1].End {
				out[len(out)-1].End = v.End
			}
			continue
		}
		out = append(out, v)
	}
	return out
}

// Place is the editor's whole remembered position for one document. It is the
// unit navigation history and the place cache store: a caret alone would lose
// a selection, and a scroll alone would lose the folds and each block's
// horizontal offset.
type Place struct {
	Caret      int
	Selection  TextRange
	Scroll     float32
	Horizontal []BlockScroll
	Folds      []TextRange
	Mode       string
}

// TextRange is a source interval. In a Place.Selection Start is the anchor
// and End the focus, so a backwards selection comes back backwards.
type TextRange struct{ Start, End int }

// BlockScroll is one block's horizontal scroll, keyed by the source offset of
// the block's first line rather than a leaf index.
type BlockScroll struct {
	Offset int
	X      float32
}

// Place captures what the editor would need to show the same view again. It
// reads state only: folds and block scroll are not changed, and a document
// that has not been laid out still reports its caret and selection.
func (e *Editor) Place() Place {
	if e == nil || e.closed {
		return Place{}
	}
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	caret := e.Caret()
	anchor, head := e.Session.Selection().Anchor, e.Session.Selection().Head
	switch {
	case e.tableSelection != nil || e.block != nil:
		// A table or block selection has one text envelope; that is the
		// closest thing to it a plain selection restore can reproduce.
		anchor, head = e.selection()
		caret = head
	case anchor == head:
		// Vim's characterwise visual selection is the caret plus one
		// grapheme, with Inclusive set; an inclusive normal selection is the
		// same. Store the highlighted range, not the collapsed state.
		if start, end := e.selection(); end > start {
			anchor, head, caret = start, end, end
		}
	case e.Session.Selection().Inclusive:
		// Widen the focus by the grapheme visual mode includes, keeping the
		// selection's direction.
		if anchor < head {
			head = e.nextGraphemeBoundary(head)
		} else {
			anchor = e.nextGraphemeBoundary(anchor)
		}
		caret = head
	}
	mode := ""
	if e.Keymap() == "vim" {
		switch e.vimController().Mode() {
		case helix.ModeInsert:
			mode = "insert"
		case helix.ModeVisual:
			if anchor != head {
				mode = "visual"
			}
		}
	}
	return Place{
		Caret:      caret,
		Selection:  TextRange{Start: anchor, End: head},
		Scroll:     e.scroll.Y(),
		Horizontal: e.horizontalScrolls(),
		Folds:      e.foldRanges(),
		Mode:       mode,
	}
}

// RestorePlace installs a whole place in one application. It reports false
// until the document has been laid out, like RestorePosition, so a pending
// restore can retry on a later frame. On success the editor leaves no reveal
// or page-jump state behind: the remembered scroll is the authority, and
// later frames must not move the view again.
func (e *Editor) RestorePlace(place Place) bool {
	if e == nil || e.closed {
		return false
	}
	e.finishBlockInput()
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	if e.elemW <= 0 || e.viewH <= 0 {
		return false
	}
	e.clearTableSelectionSession()
	e.dropPhantom()

	sourceLength := len(e.Source())
	caret := max(0, min(place.Caret, sourceLength))
	anchor := max(0, min(place.Selection.Start, sourceLength))
	head := max(0, min(place.Selection.End, sourceLength))
	if anchor == head && head == 0 && caret != 0 {
		// A place from before selections were stored carries only a caret.
		anchor, head = caret, caret
	}
	if anchor == head {
		head = e.normalize(head, 1)
		anchor, caret = head, head
	} else {
		caret = head
	}

	// A selection is only visible if the folds that covered it while it was
	// made open first; the stored fold state is installed afterwards, so a
	// place with both a selection and a collapsed section comes back with
	// both.
	e.expandFoldsForRange(min(anchor, head), max(anchor, head))
	e.setSessionSelection(anchor, head)
	e.block, e.blockInput = nil, nil
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	e.restoreFolds(place.Folds)
	// Folds change the document height, so lay out before clamping the scroll
	// and each block's horizontal range against the restored shape.
	e.layoutIfNeeded()

	// Opening reveals the caret and may schedule a page jump; neither may
	// move the view after the place lands.
	e.wantReveal = false
	e.revealFirstLine = false
	e.centerReveal = false
	e.hasScrollTo = false
	e.pageJump = false
	e.scrollCenter = false
	e.scrollPlacement = 0
	e.hasGoal = false
	e.cancelPageJump()

	scroll := max(0, place.Scroll)
	maxScroll := e.scroll.MaxY()
	if e.docH > 0 {
		maxScroll = max(e.docH-e.viewH, 0)
	}
	if maxScroll > 0 && scroll > maxScroll {
		scroll = maxScroll
	}
	e.scroll.ScrollTo(e.scroll.X(), scroll)
	e.restoreHorizontalScrolls(place.Horizontal)
	e.restoreVimMode(place.Mode, anchor != head)
	e.invalidate()
	return true
}

// foldRanges returns the collapsed sections as source ranges: the heading's
// first line and the end of the section it hides. Storing ranges rather than a
// count lets a restore find the headings again by position.
func (e *Editor) foldRanges() []TextRange {
	sections := e.foldSections()
	if len(e.folded) == 0 || len(sections) == 0 {
		return nil
	}
	ranges := make([]TextRange, 0, len(sections))
	for _, section := range sections {
		if e.folded[section.heading.lineStart] {
			ranges = append(ranges, TextRange{Start: section.model.HeadingStart, End: section.model.To})
		}
	}
	return ranges
}

// restoreFolds installs the stored collapsed sections. A range whose heading
// no longer starts where it did is dropped: the file changed, and guessing
// which section it became would collapse the wrong part of the note.
func (e *Editor) restoreFolds(ranges []TextRange) {
	if len(ranges) == 0 {
		e.applyFoldResult(paragraph.FoldResult{Folded: nil, Handled: true, Changed: true})
		return
	}
	sections := e.foldSections()
	byStart := make(map[int]struct{}, len(sections))
	for _, section := range sections {
		if section.model.HasContent {
			byStart[section.model.HeadingStart] = struct{}{}
		}
	}
	starts := make([]int, 0, len(ranges))
	for _, r := range ranges {
		if _, ok := byStart[r.Start]; ok {
			starts = append(starts, r.Start)
		}
	}
	e.applyFoldResult(paragraph.FoldResult{Folded: starts, Handled: true, Changed: true})
}

// horizontalScrolls returns every block whose horizontal offset is non-zero,
// keyed by the block's first source line. Diagrams keep their own pan offset
// in the view; both are recorded the same way.
func (e *Editor) horizontalScrolls() []BlockScroll {
	var scrolls []BlockScroll
	for _, l := range e.leaves {
		if l == nil {
			continue
		}
		if l.view != nil && l.view.diagramModel != nil {
			if l.view.diagX != 0 {
				scrolls = append(scrolls, BlockScroll{Offset: l.lineStart, X: l.view.diagX})
			}
			continue
		}
		if l.horizontal.Offset != 0 {
			scrolls = append(scrolls, BlockScroll{Offset: l.lineStart, X: l.horizontal.Offset})
		}
	}
	return scrolls
}

// restoreHorizontalScrolls puts each block's horizontal offset back. Offsets
// clamp to the block's current content width, so a note whose longest line
// shrank does not leave its block scrolled past the end.
func (e *Editor) restoreHorizontalScrolls(scrolls []BlockScroll) {
	if len(scrolls) == 0 {
		return
	}
	for _, entry := range scrolls {
		l := e.leafAtLineStart(entry.Offset)
		if l == nil || e.foldHidden(l) {
			continue
		}
		if l.view != nil && l.view.diagramModel != nil {
			box, contentW := e.diagramBox(l, l.view, 0, 0)
			maxOffset := max(contentW-box.W, 0)
			l.view.diagX = min(max(entry.X, 0), maxOffset)
			continue
		}
		e.setBlockHorizontal(l, entry.X)
	}
}

// leafAtLineStart finds the block whose first line is at off. A block's
// horizontal offset belongs to the block, not to any caret inside it, so a
// lookup by source offset alone would land in the wrong leaf.
func (e *Editor) leafAtLineStart(off int) *leaf {
	for _, l := range e.leaves {
		if l != nil && l.lineStart == off {
			return l
		}
	}
	return nil
}

// restoreVimMode returns the modal state after a place lands. Only Vim is
// restored: the default and Helix keymaps do not remember a mode. Visual is
// applied only when the restored selection is non-empty, because a visual mode
// over a collapsed caret would begin an operator on nothing.
func (e *Editor) restoreVimMode(mode string, hasSelection bool) {
	if e.Keymap() != "vim" {
		return
	}
	switch mode {
	case "insert":
		e.modalSetMode(helix.ModeInsert)
	case "visual":
		if hasSelection {
			e.modalSetMode(helix.ModeVisual)
			return
		}
		e.modalSetMode(helix.ModeNormal)
	default:
		e.modalSetMode(helix.ModeNormal)
	}
}

// The clipboard path: a selection is asked for its block's copyable flavours,
// and one adapter turns those into the toolkit's representations. Keeping the
// flavours free of toolkit types lets each block's copy be tested without a
// window.

// Copy puts the selection on the clipboard with every flavour its block
// offers: a picture carries its pixels and file, a table its TSV, a text its
// Markdown and HTML.
func (e *Editor) Copy() bool { return e.copySelection(0, false) }

// CopyAs puts only kind from the selection, as "Copy as Markdown" does. A kind
// the block does not offer leaves the clipboard alone.
func (e *Editor) CopyAs(kind blockcopy.Kind) bool { return e.copySelection(kind, true) }

func (e *Editor) copySelection(kind blockcopy.Kind, narrow bool) bool {
	c, ctx, ok := e.selectionCopyable()
	if !ok {
		return false
	}
	label := c.CopyLabel()
	if narrow {
		flavours := blockcopy.Narrow(c.Flavours(ctx), kind)
		if len(flavours) == 0 {
			return false
		}
		c = blockcopy.Fixed(flavours, label)
	}
	if err := blockcopy.Copy(editorClipboard{e: e}, c, ctx); err != nil {
		return false
	}
	if e.opts.OnCopied != nil {
		e.opts.OnCopied(label)
	}
	return true
}

// selectionCopyable chooses the block the selection is about, most specific
// first: a selected picture, a table region, a whole code block, then text.
// A selection exactly one block wide is the capability's decision — the block
// says which flavours it offers — while the copy package still owns what each
// flavour holds.
func (e *Editor) selectionCopyable() (blockcopy.Copyable, blockcopy.CopyContext, bool) {
	ctx := e.copyContext()
	if l, source, ok := e.wholeBlockCopySource(); ok {
		if c, ok := e.wholeBlockCopyable(l, source); ok {
			return c, ctx, true
		}
	}
	if hit, ok := e.selectedImageBlock(); ok {
		return e.imageCopyable(hit), ctx, true
	}
	if table, ok := e.tableCopyable(); ok {
		return table, ctx, true
	}
	if code, ok := e.codeCopyable(); ok {
		return blockcopy.Labeled(code, e.opts.Text.CommonCopiedCode()), ctx, true
	}
	text := e.textCopyable()
	if text.Source == "" {
		return nil, ctx, false
	}
	return blockcopy.Labeled(text, e.opts.Text.CommonCopiedText()), ctx, true
}

// wholeBlockCopyable builds the copy of a block the capability named. A
// picture, a table and a code fence have flavours the generic CopySource
// cannot spell — pixels and a file, TSV, the code without its fence — so the
// block kind picks the copy package's implementation. Every other block copies
// the capability's flavours through the adapter below.
func (e *Editor) wholeBlockCopyable(l *leaf, source blockcaps.CopySource) (blockcopy.Copyable, bool) {
	switch e.blockCapKind(l) {
	case blockKindImage:
		if hit, ok := e.selectedImageBlock(); ok {
			return e.imageCopyable(hit), true
		}
	case blockKindTable:
		if table, ok := e.tableCopyable(); ok {
			return table, true
		}
	case blockKindCode:
		if code, ok := e.codeCopyable(); ok {
			return blockcopy.Labeled(code, e.opts.Text.CommonCopiedCode()), true
		}
	}
	flavours := blockCopyFlavours(source.Flavours())
	if len(flavours) == 0 {
		return nil, false
	}
	return blockcopy.Labeled(blockcopy.Fixed(flavours, ""), e.blockCopyLabel(l)), true
}

// blockCopyLabel names the block a whole-block copy is about, so the toast
// matches what the selection looks like.
func (e *Editor) blockCopyLabel(l *leaf) string {
	switch e.blockCapKind(l) {
	case blockKindImage:
		return e.opts.Text.CommonCopiedImage()
	case blockKindTable:
		return e.opts.Text.CommonCopiedTable()
	case blockKindCode:
		return e.opts.Text.CommonCopiedCode()
	}
	return e.opts.Text.CommonCopiedText()
}

// blockCopyFlavours is the one adapter between the framework's clipboard
// vocabulary and the copy package's. The MIME is the identity both layers
// spell the same way; a CopySource offers text, so its bytes become the
// flavour's text unchanged.
func blockCopyFlavours(in []blockcaps.Flavour) []blockcopy.Flavour {
	out := make([]blockcopy.Flavour, 0, len(in))
	for _, f := range in {
		kind, ok := blockCopyKind(f.MIME)
		if !ok {
			continue
		}
		out = append(out, blockcopy.Flavour{Kind: kind, MIME: f.MIME, Text: string(f.Data)})
	}
	return out
}

// blockCopyKind is the app layer's name for a MIME the framework produces. A
// MIME with no kind is dropped rather than guessed at.
func blockCopyKind(mime string) (blockcopy.Kind, bool) {
	switch mime {
	case blockcaps.MIMEText:
		return blockcopy.Plain, true
	case blockcaps.MIMEMarkdown:
		return blockcopy.Markdown, true
	case blockcaps.MIMEHTML:
		return blockcopy.RichText, true
	}
	return 0, false
}

func (e *Editor) copyContext() blockcopy.CopyContext {
	ctx := blockcopy.DefaultContext()
	ctx.AbsolutePath = func(rel string) string {
		if rel == "" {
			return ""
		}
		if filepath.IsAbs(rel) {
			return rel
		}
		base := e.opts.BaseDir
		if base == "" {
			base = e.opts.AssetRoot
		}
		if base == "" {
			return ""
		}
		return filepath.Join(base, filepath.FromSlash(rel))
	}
	return ctx
}

// selectedImageBlock is the picture a press on the picture itself selected:
// blockSelected marks it without opening its Markdown source, so Copy must ask
// the painted hit rather than the source text.
func (e *Editor) selectedImageBlock() (imageHit, bool) {
	if e == nil || e.selectedObject == nil {
		return imageHit{}, false
	}
	for i := len(e.imageHits) - 1; i >= 0; i-- {
		hit := e.imageHits[i]
		if hit.obj == nil || hit.leaf == nil || !hit.obj.block {
			continue
		}
		if hit.leaf.lineStart != e.selectedObject.lineStart || hit.obj.imageSource.From < 0 {
			continue
		}
		return hit, true
	}
	return imageHit{}, false
}

func (e *Editor) imageCopyable(hit imageHit) blockcopy.Copyable {
	obj := hit.obj
	path := e.absoluteImagePath(obj.imagePath)
	markdown := ""
	if src := e.Source(); obj.imageSource.From >= 0 && obj.imageSource.To > obj.imageSource.From && obj.imageSource.To <= len(src) {
		// The block's own source is the exact Markdown the note reads back:
		// ![alt](path), ![[embed]], or an HTML image.
		markdown = src[obj.imageSource.From:obj.imageSource.To]
	}
	block := blockcopy.ImageBlock{
		Path:     path,
		Rel:      e.imageCopyTarget(path),
		Alt:      obj.alt,
		Bytes:    e.readImageBytes(path),
		Markdown: markdown,
	}
	return blockcopy.Labeled(block, e.opts.Text.CommonCopiedImage())
}

// imageCopyObject is the path-only copy the image preview and the image
// document use, where there is no block source to read. Its Markdown stays the
// Obsidian-compatible internal embed the app writes elsewhere.
func (e *Editor) imageCopyObject(path string) blockcopy.Copyable {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	target := e.imageCopyTarget(path)
	target = strings.ReplaceAll(target, "|", "\\|")
	target = strings.ReplaceAll(target, "]", "\\]")
	md := "![[" + target + "]]"
	// Rel stays empty: a preview may name a remote image, and a FileURL must
	// not point at a local file that does not exist.
	return blockcopy.Labeled(blockcopy.ImageBlock{
		Path:      e.absoluteImagePath(path),
		Alt:       "",
		Bytes:     e.readImageBytes(path),
		Wiki:      true,
		Markdown:  md,
		PlainText: md,
	}, e.opts.Text.CommonCopiedImage())
}

// imageCopyTarget names the picture the way the document links it: the path
// under the asset root, or the bare filename outside it.
func (e *Editor) imageCopyTarget(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	target := filepath.Base(path)
	if root := strings.TrimSpace(e.opts.AssetRoot); root != "" {
		if rel, err := filepath.Rel(root, path); err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			target = filepath.ToSlash(rel)
		}
	}
	return target
}

func (e *Editor) absoluteImagePath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" || strings.Contains(path, "://") || strings.HasPrefix(path, "data:") {
		return ""
	}
	if filepath.IsAbs(path) {
		return path
	}
	base := e.opts.BaseDir
	if base == "" {
		base = e.opts.AssetRoot
	}
	if base == "" {
		return ""
	}
	return filepath.Join(base, filepath.FromSlash(path))
}

// readImageBytes reads the stored source, not the resized display bitmap, so a
// copied picture keeps its resolution. A missing file only costs the image
// flavour; the Markdown and path still copy.
func (e *Editor) readImageBytes(path string) []byte {
	if path == "" || !filepath.IsAbs(path) {
		return nil
	}
	var (
		data []byte
		err  error
	)
	if e.opts.ImageLocalFiles != nil {
		data, err = e.opts.ImageLocalFiles.ReadFile(path)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return nil
	}
	return data
}

func (e *Editor) tableCopyable() (blockcopy.Copyable, bool) {
	parts := e.selectionParts()
	if len(parts) != 1 || parts[0].structure == nil {
		return nil, false
	}
	structure := parts[0].structure
	table := e.tableByLineStart(structure.lineStart)
	reg := e.tableRegisterForSelection(table, structure)
	if reg == nil || !reg.Region() {
		return nil, false
	}
	rows, header := reg.Rows(), false
	if structure.axis == tableWhole {
		rows, header = reg.RowsWithHeader(), true
	}
	return blockcopy.Labeled(blockcopy.TableBlock{
		Rows: rows, Header: header,
		HTML:         tableui.ClipboardHTML(*reg),
		MarkdownText: reg.Markdown(),
	}, e.opts.Text.CommonCopiedTable()), true
}

func (e *Editor) codeCopyable() (blockcopy.CodeBlock, bool) {
	leaf := e.selectedWholeCode()
	if leaf == nil {
		return blockcopy.CodeBlock{}, false
	}
	return blockcopy.CodeBlock{Lang: leaf.language(), Code: e.codeText(leaf)}, true
}

// selectedWholeCode reports a fence the selection covers whole: picked by its
// block handle, or all of its source selected by hand.
func (e *Editor) selectedWholeCode() *leaf {
	if e.selectedObject != nil {
		if leaf := e.leafAtLineStart(e.selectedObject.lineStart); leaf != nil && leaf.kind == kCode {
			return leaf
		}
	}
	ranges := e.SelectionRanges()
	if len(ranges) != 1 {
		return nil
	}
	r := ranges[0]
	leaf := e.leafAtLineStart(r.Start)
	if leaf == nil || leaf.kind != kCode {
		return nil
	}
	end := blockEnd(e.Source(), leaf)
	if r.Start <= leaf.lineStart && r.End >= end && r.End <= end+2 {
		return leaf
	}
	return nil
}

// textCopyable is the ordinary passage: the selection's Markdown, and the HTML
// the parser renders from it. A mixed selection that includes a table region
// takes the richer HTML of that region.
func (e *Editor) textCopyable() blockcopy.TextBlock {
	md := e.SelectedText()
	if md == "" {
		return blockcopy.TextBlock{}
	}
	html := syntax.ParseIncrementalSource(md).HTML()
	parts := e.selectionParts()
	var htmlParts []string
	hasStructure := false
	for _, part := range parts {
		if part.structure == nil {
			htmlParts = append(htmlParts, syntax.ParseIncrementalSource(e.Source()[part.source.Start:part.source.End]).HTML())
			continue
		}
		t := e.tableByLineStart(part.structure.lineStart)
		reg := e.tableRegisterForSelection(t, part.structure)
		if reg == nil || !reg.Region() || part.structure.axis == tableWhole {
			htmlParts = append(htmlParts, syntax.ParseIncrementalSource(e.Source()[part.source.Start:part.source.End]).HTML())
			continue
		}
		// Markdown uses the rectangle's first row as its header. HTML keeps
		// source table header semantics through the register's sourceHeader.
		htmlParts = append(htmlParts, tableui.ClipboardHTML(*reg))
		hasStructure = true
	}
	if hasStructure {
		html = strings.Join(htmlParts, "\n")
	}
	return blockcopy.TextBlock{Source: md, HTML: html}
}

type editorClipboard struct{ e *Editor }

func (c editorClipboard) Write(flavours []blockcopy.Flavour) error {
	c.e.writeClipboardData(c.e.clipboardData(flavours))
	return nil
}

// clipboardData maps portable flavours to the toolkit's formats. The
// rectangle payload is the editor's own paste shape, added here because it is
// not one of the representations the copy abstraction promises.
func (e *Editor) clipboardData(flavours []blockcopy.Flavour) transfer.Data {
	seen := map[transfer.Format]bool{}
	reps := make([]transfer.Representation, 0, len(flavours)+1)
	add := func(format transfer.Format, b []byte) {
		if format == "" || seen[format] {
			return
		}
		seen[format] = true
		reps = append(reps, transfer.Bytes(format, b))
	}
	for _, f := range flavours {
		switch f.Kind {
		case blockcopy.Plain:
			add(transfer.Text, []byte(f.Text))
		case blockcopy.Markdown:
			add(transfer.Markdown, []byte(f.Text))
		case blockcopy.RichText:
			add(transfer.HTML, []byte(f.Text))
		case blockcopy.TSV:
			add(transfer.Format(f.MIME), []byte(f.Text))
		case blockcopy.Image:
			add(transfer.PNG, f.Bytes)
		case blockcopy.FileURL:
			data, err := transfer.FileData(f.Path)
			if err != nil {
				continue
			}
			items := data.Items()
			if len(items) == 0 {
				continue
			}
			for _, format := range items[0].Formats() {
				if b, err := items[0].Read(format); err == nil {
					add(format, b)
				}
			}
		}
	}
	if e.block != nil {
		add(rectangleClipboardFormat, encodeRectangleClipboard(e.copyBlockRows()))
	}
	return transfer.New(transfer.NewItem(reps...))
}

func (e *Editor) writeClipboardData(data transfer.Data) {
	if e.opts.WriteClipboard != nil {
		e.opts.WriteClipboard(data)
		return
	}
	e.services.SetData(data)
}

// copyImageObjectAs narrows the path-only image copy to one flavour, as the
// image context menu's "Copy as Markdown" does.
func (e *Editor) copyImageObjectAs(path string, kind blockcopy.Kind) bool {
	c := e.imageCopyObject(path)
	if c == nil {
		return false
	}
	flavours := blockcopy.Narrow(c.Flavours(e.copyContext()), kind)
	if len(flavours) == 0 {
		return false
	}
	return e.writeCopyable(blockcopy.Fixed(flavours, c.CopyLabel()))
}
