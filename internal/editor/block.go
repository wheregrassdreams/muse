package editor

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/markdown/syntax"
	"github.com/wheregrassdreams/muse-editor/text/layout"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/editor/blockcaps"
	paragraphui "github.com/wheregrassdreams/tarn/internal/editor/blocks/paragraph"
	"github.com/wheregrassdreams/tarn/internal/editor/dragghost"
	render "github.com/wheregrassdreams/tarn/internal/editor/render"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/grip"
	"github.com/wheregrassdreams/tarn/internal/ui/zlayers"
	"strings"
)

// The editor's kinds, as the capability registry names them. They are strings
// because the framework never learns what a leaf is; the adapter is the only
// place that knows both vocabularies.
const (
	blockKindParagraph blockcaps.Kind = "paragraph"
	blockKindHeading   blockcaps.Kind = "heading"
	blockKindImage     blockcaps.Kind = "image"
	blockKindTable     blockcaps.Kind = "table"
	blockKindCode      blockcaps.Kind = "code"
	blockKindMath      blockcaps.Kind = "math"
	blockKindHTML      blockcaps.Kind = "html"
	blockKindRule      blockcaps.Kind = "rule"
	blockKindRaw       blockcaps.Kind = "raw"
)

// editorBlockCaps declares which capabilities a kind has. A kind that is
// absent — a blank line, the phantom — has none, and a block of it falls back
// to the caret on a click.
//
// The values are supplied by blockCaps; this table is what keeps the two in
// step, because a name declared here but not attached is a bug the registry
// test catches.
var editorBlockCaps = blockcaps.NewRegistry(map[blockcaps.Kind][]blockcaps.Name{
	blockKindParagraph: {
		blockcaps.CapSelectable, blockcaps.CapCopySource, blockcaps.CapSourceView,
		blockcaps.CapHoverCard, blockcaps.CapClickable,
	},
	blockKindHeading: {
		blockcaps.CapSelectable, blockcaps.CapCopySource, blockcaps.CapSourceView,
		blockcaps.CapHoverCard, blockcaps.CapClickable,
	},
	blockKindImage: {
		blockcaps.CapDraggable, blockcaps.CapSelectable, blockcaps.CapExpandable,
		blockcaps.CapCaretHost, blockcaps.CapCopySource, blockcaps.CapClickable,
	},
	blockKindTable: {
		blockcaps.CapDraggable, blockcaps.CapSelectable, blockcaps.CapExpandable,
		blockcaps.CapCopySource, blockcaps.CapSourceView,
	},
	blockKindCode: {
		blockcaps.CapDraggable, blockcaps.CapSelectable, blockcaps.CapExpandable,
		blockcaps.CapCopySource, blockcaps.CapSourceView,
	},
	blockKindMath: {
		blockcaps.CapDraggable, blockcaps.CapSelectable,
		blockcaps.CapCopySource, blockcaps.CapSourceView,
	},
	blockKindHTML: {
		blockcaps.CapDraggable, blockcaps.CapSelectable,
		blockcaps.CapCopySource, blockcaps.CapSourceView,
	},
	blockKindRule: {
		blockcaps.CapDraggable, blockcaps.CapSelectable, blockcaps.CapSourceView,
	},
	blockKindRaw: {
		blockcaps.CapSelectable, blockcaps.CapCopySource, blockcaps.CapSourceView,
	},
})

// blockCaps is the one translation from a leaf to the framework's vocabulary.
// It runs per block per frame; the values hold only the editor and the leaf,
// so a capability cannot outlive the frame that asked for it.
func (e *Editor) blockCaps(l *leaf) blockcaps.Capabilities {
	if e == nil || l == nil {
		return blockcaps.Capabilities{}
	}
	kind := e.blockCapKind(l)
	if kind == "" {
		return blockcaps.Capabilities{}
	}
	names := editorBlockCaps.Declared(kind)
	caps := editorBlockCaps.For(kind)
	if names.Has(blockcaps.CapDraggable) {
		caps = caps.With(capDraggable{e: e, l: l})
	}
	if names.Has(blockcaps.CapSelectable) {
		caps = caps.With(capSelectable{e: e, l: l})
	}
	if names.Has(blockcaps.CapExpandable) {
		mode, lines := expandSource, blockcaps.ExpandWrap
		switch kind {
		case blockKindImage:
			mode, lines = expandPicture, blockcaps.ExpandKeepLines
		case blockKindTable:
			// The table's expanded form is its raw rows, not its grid.
			lines = blockcaps.ExpandKeepLines
		}
		caps = caps.With(capExpandable{e: e, l: l, mode: mode, layout: lines})
	}
	if names.Has(blockcaps.CapHoverCard) {
		caps = caps.With(capHoverCard{e: e, l: l})
	}
	if names.Has(blockcaps.CapCaretHost) {
		caps = caps.With(capCaretHost{e: e, l: l})
	}
	if names.Has(blockcaps.CapCopySource) {
		caps = caps.With(capCopySource{e: e, l: l})
	}
	if names.Has(blockcaps.CapSourceView) {
		caps = caps.With(capSourceView{e: e, l: l})
	}
	if names.Has(blockcaps.CapClickable) {
		caps = caps.With(capClickable{e: e, l: l})
	}
	// The raw lines of an open table are that table's expanded form, not a
	// kind of their own: the override keeps the policy with the block while
	// the leaf is a block of lines.
	if e.tableSourceOpen(l) {
		caps = caps.With(capExpandable{e: e, l: l, mode: expandSource, layout: blockcaps.ExpandKeepLines})
	}
	return caps
}

// blockCapKind maps a leaf to the vocabulary's kind. The picture case is the
// one real translation: a picture block is a paragraph whose whole display is
// one image, and the capability table should not make every caller repeat it.
func (e *Editor) blockCapKind(l *leaf) blockcaps.Kind {
	if l == nil {
		return ""
	}
	switch l.kind {
	case kPara:
		if e.pictureBlock(l) {
			return blockKindImage
		}
		return blockKindParagraph
	case kHeading:
		return blockKindHeading
	case kCode:
		return blockKindCode
	case kMath:
		return blockKindMath
	case kHTML:
		return blockKindHTML
	case kRule:
		return blockKindRule
	case kTable:
		return blockKindTable
	case kRaw:
		return blockKindRaw
	}
	return ""
}

// capSourceRange is the source a block capability is about: the block's whole
// lines, syntax included, because that is what a copy, a move, or a source
// view means.
func capSourceRange(e *Editor, l *leaf) blockcaps.Range {
	if e == nil || l == nil {
		return blockcaps.Range{}
	}
	src := e.Source()
	start := max(0, min(l.lineStart, len(src)))
	end := max(start, min(blockEnd(src, l), len(src)))
	return blockcaps.Range{Start: start, End: end}
}

// capDraggable is a block a move carries by its whole lines.
type capDraggable struct {
	e *Editor
	l *leaf
}

func (c capDraggable) Name() blockcaps.Name { return blockcaps.CapDraggable }
func (c capDraggable) DragPayload() blockcaps.Payload {
	return blockcaps.Payload{Kind: "block", Source: capSourceRange(c.e, c.l)}
}

// capSelectable is a block the UI may take whole. Text blocks select their
// content; blocks that draw as one thing select their lines, markers included.
type capSelectable struct {
	e *Editor
	l *leaf
}

func (c capSelectable) Name() blockcaps.Name { return blockcaps.CapSelectable }
func (c capSelectable) SelectRange() blockcaps.Range {
	if c.l.kind == kPara || c.l.kind == kHeading {
		start := max(0, min(c.l.start, len(c.e.Source())))
		end := max(start, min(c.l.end, len(c.e.Source())))
		return blockcaps.Range{Start: start, End: end}
	}
	return capSourceRange(c.e, c.l)
}

// expandMode says which of the two real expansion paths a block takes: the
// picture's entered line, or the source shown in place. It is not a flag to
// hide a difference; the two paths still draw differently.
type expandMode uint8

const (
	expandPicture expandMode = iota
	expandSource
)

// capExpandable adapts the editor's stored expansion state. The policy is the
// whole point: the image opens when the caret enters its own lines, the table
// only when its control asks.
type capExpandable struct {
	e      *Editor
	l      *leaf
	mode   expandMode
	layout blockcaps.ExpandLayout
}

func (c capExpandable) Name() blockcaps.Name { return blockcaps.CapExpandable }

func (c capExpandable) ExpandState() blockcaps.ExpandState {
	var open bool
	switch c.mode {
	case expandPicture:
		open = c.e.pictureEntered(c.l)
	default:
		open = c.e.sourceOpen(c.l)
	}
	if open {
		return blockcaps.ExpandExpanded
	}
	return blockcaps.ExpandCollapsed
}

func (c capExpandable) ExpandLayout() blockcaps.ExpandLayout { return c.layout }

func (c capExpandable) ExpandPolicy() blockcaps.ExpandPolicy {
	if c.mode == expandPicture {
		return blockcaps.ExpandOnCaretEnter
	}
	return blockcaps.ExpandManual
}

func (c capExpandable) ToggleExpand() bool {
	if c.mode == expandPicture {
		c.e.togglePictureEntered(c.l, c.e.vimClock())
		return true
	}
	return c.e.toggleSourceState(c.l)
}

// inlineCardRules is the construct's own rule, not the block's: a link waits
// for the pointer, a formula for the caret. The block only hosts them, and the
// block kind never decides what a construct does.
var inlineCardRules = map[blockcaps.CardTarget]blockcaps.CardSpec{
	blockcaps.TargetNoteLink: {Kind: blockcaps.CardNote, Trigger: blockcaps.TriggerHover},
	blockcaps.TargetMath:     {Kind: blockcaps.CardMath, Trigger: blockcaps.TriggerCaretInside},
}

// capHoverCard is the block's hosting of inline cards. It delegates the rule to
// the construct and answers nothing when the range is not that construct: a
// host with no card is not a card.
type capHoverCard struct {
	e *Editor
	l *leaf
}

func (c capHoverCard) Name() blockcaps.Name { return blockcaps.CapHoverCard }

func (c capHoverCard) CardFor(target blockcaps.CardTarget, at blockcaps.Range) (blockcaps.CardSpec, bool) {
	rule, ok := inlineCardRules[target]
	if !ok || at.Start < c.l.start || at.End > c.l.end {
		return blockcaps.CardSpec{}, false
	}
	if !c.e.hasInlineConstruct(target, at) {
		return blockcaps.CardSpec{}, false
	}
	rule.Source = at
	return rule, true
}

// hasInlineConstruct reports whether the source range is really the construct
// the card is for. The caller names the construct; this is the check that the
// range holds it, so a stale or guessed range gets no card.
func (e *Editor) hasInlineConstruct(target blockcaps.CardTarget, at blockcaps.Range) bool {
	if e == nil || at.Empty() {
		return false
	}
	switch target {
	case blockcaps.TargetNoteLink:
		r, ok := e.linkRangeAt(at.Start)
		if !ok || r.Start != at.Start || r.End != at.End {
			return false
		}
		return strings.HasPrefix(e.linkAt(at.Start), "wiki:")
	case blockcaps.TargetMath:
		// The active session is the formula's live identity; the parser may
		// have stopped seeing it while TeX is being typed, and the failed
		// preview is exactly what that state should show.
		if r, ok := e.inlineMath.Range(); ok && r.Start == at.Start && r.End == at.End {
			return true
		}
		return e.hasInlineKind(at, uint8(syntax.IncrementalMath))
	case blockcaps.TargetImage:
		return e.hasInlineKind(at, uint8(syntax.IncrementalImage))
	}
	return false
}

// hasInlineKind finds a parsed inline of one kind that is exactly this range.
// kind stays a plain byte because the parser's InlineKind is internal to the
// syntax package and this check only needs identity.
func (e *Editor) hasInlineKind(at blockcaps.Range, kind uint8) bool {
	l := e.leafAt(at.Start)
	if l == nil || l.id < 0 || e.p.Parser() == nil {
		return false
	}
	for _, in := range e.p.Parser().Inlines(l.id) {
		if uint8(in.Kind) == kind && in.Start == at.Start && in.End == at.End {
			return true
		}
	}
	return false
}

// capCaretHost is the picture's Vim standing room. It asks the geometry the
// vim host already uses, so the capability and the host cannot disagree.
type capCaretHost struct {
	e *Editor
	l *leaf
}

func (c capCaretHost) Name() blockcaps.Name { return blockcaps.CapCaretHost }

func (c capCaretHost) Lines() int {
	_, slot, _, ok := c.e.pictureGeometry(c.l)
	if !ok {
		return 0
	}
	lineHeight := max(c.e.lk.size*c.e.lk.lh, 1)
	return layout.VirtualRows(slot.H, lineHeight)
}

// capCopySource is the block's clipboard answer: its source as text and
// Markdown, and the parser's HTML.
type capCopySource struct {
	e *Editor
	l *leaf
}

func (c capCopySource) Name() blockcaps.Name { return blockcaps.CapCopySource }

func (c capCopySource) Flavours() []blockcaps.Flavour {
	r := capSourceRange(c.e, c.l)
	if r.Empty() {
		return nil
	}
	md := c.e.Source()[r.Start:r.End]
	return []blockcaps.Flavour{
		{MIME: blockcaps.MIMEText, Data: []byte(md)},
		{MIME: blockcaps.MIMEMarkdown, Data: []byte(md)},
		{MIME: blockcaps.MIMEHTML, Data: []byte(syntax.ParseIncrementalSource(md).HTML())},
	}
}

// capSourceView is the Markdown a block would show in place of its drawing.
type capSourceView struct {
	e *Editor
	l *leaf
}

func (c capSourceView) Name() blockcaps.Name { return blockcaps.CapSourceView }
func (c capSourceView) SourceRange() blockcaps.Range {
	return capSourceRange(c.e, c.l)
}

// capClickable is the block's opinion about a press. A picture is selected; a
// wiki link is followed; everything else declines, and the caret enters.
type capClickable struct {
	e *Editor
	l *leaf
}

func (c capClickable) Name() blockcaps.Name { return blockcaps.CapClickable }

func (c capClickable) Click(ctx blockcaps.ClickContext) blockcaps.ClickAction {
	if c.e.pictureBlock(c.l) {
		return blockcaps.ClickSelect
	}
	if !ctx.Source.Contains(ctx.Offset) {
		return blockcaps.ClickDefault
	}
	if strings.HasPrefix(c.e.linkAt(ctx.Offset), "wiki:") {
		return blockcaps.ClickOpen
	}
	return blockcaps.ClickDefault
}

// clickActionAt asks the block holding off what a press there means. The
// fallback is the caret, so a press handler never switches on the block kind.
func (e *Editor) clickActionAt(off int) blockcaps.ClickAction {
	l := e.leafAt(off)
	if l == nil {
		return blockcaps.ClickDefault
	}
	return e.blockCaps(l).ClickAction(blockcaps.ClickContext{Offset: off, Source: capSourceRange(e, l)})
}

// hoverCardFor asks the block holding at for the rule of one of its cards.
func (e *Editor) hoverCardFor(at Range, target blockcaps.CardTarget) (blockcaps.CardSpec, bool) {
	l := e.leafAt(at.Start)
	if l == nil {
		return blockcaps.CardSpec{}, false
	}
	card, ok := e.blockCaps(l).HoverCard()
	if !ok {
		return blockcaps.CardSpec{}, false
	}
	return card.CardFor(target, blockcaps.Range{Start: at.Start, End: at.End})
}

// expandTriggers is one frame's ambient state for a block. A picture counts as
// "caret inside" only when the caret has entered its own lines — the Vim walk
// or the source action — because a press at the picture's edge must not open
// its Markdown.
func (e *Editor) expandTriggers(l *leaf) blockcaps.Triggers {
	var inside bool
	if e.pictureBlock(l) {
		inside = e.pictureEntered(l)
	} else {
		caret := e.Caret()
		inside = caret >= l.start && caret <= l.end
	}
	sel := e.Session.Selection()
	return blockcaps.Triggers{
		CaretInside: inside,
		Hover:       e.hoverBlock == l.lineStart,
		Selection:   sel.Anchor != e.Caret(),
	}
}

// writeClipboard puts data where the editor's clipboard callbacks point. The
// capabilities produce flavours; this is the one place they become clipboard
// data.
func (e *Editor) writeClipboard(data transfer.Data) {
	if e.opts.WriteClipboard != nil {
		e.opts.WriteClipboard(data)
		return
	}
	e.services.WriteClipboardData(data)
}

// wholeBlockCopySource is the block's clipboard answer when the selection is
// exactly that block's source: the capability decides that this is a copy of
// one block, and what it offers. A sub-range, several blocks, or a table
// region is not "a copy of the block" and keeps the selection path.
func (e *Editor) wholeBlockCopySource() (*leaf, blockcaps.CopySource, bool) {
	if e.block != nil || e.tableSelection != nil {
		return nil, nil, false
	}
	start, end := e.selection()
	if start >= end {
		return nil, nil, false
	}
	l := e.leafAt(start)
	if l == nil {
		return nil, nil, false
	}
	r := capSourceRange(e, l)
	if start != r.Start || end != r.End {
		return nil, nil, false
	}
	source, ok := e.blockCaps(l).CopySource()
	if !ok {
		return nil, nil, false
	}
	return l, source, true
}

// CapabilitiesProvider exposes the block lookup to the shell: the shell asks
// with a source range and never imports the editor's leaves. The kind is a
// claim to check, not the lookup key — a range that holds another kind is a
// miss, and a miss is the shell's fallback.
func (e *Editor) CapabilitiesProvider() blockcaps.Provider {
	return func(target blockcaps.Target) blockcaps.Capabilities {
		if e == nil || target.Source.Empty() {
			return blockcaps.Capabilities{}
		}
		l := e.leafAt(target.Source.Start)
		if l == nil || e.blockCapKind(l) != target.Kind {
			return blockcaps.Capabilities{}
		}
		return e.blockCaps(l)
	}
}

// blockMenuLabels is the block menu's words. The generator decides which items
// exist; the catalogue decides how they read, and the framework stays free of
// product strings. The copy group's words are the block's own: the generic
// Cut/Copy/Paste item is about the text selection and keeps its own word.
func blockMenuLabels() blockcaps.MenuLabels {
	return blockcaps.MenuLabels{
		Open:          i18n.CommonOpenLinkAction(),
		Copy:          i18n.EditorCopyBlockAction(),
		CopyMarkdown:  i18n.EditorCopyAsMarkdown(),
		CopyPlainText: i18n.EditorCopyAsPlainText(),
		Expand:        i18n.EditorSourceAction(),
		Collapse:      i18n.CommonCollapse(),
	}
}

// blockMenuCaps resolves a block through the provider the surface registered.
// The menu is the chrome's ask: it knows a kind, a range and a place, never a
// leaf. A surface that registered no provider gets no answer, which is the
// default menu.
func (e *Editor) blockMenuCaps(l *leaf) (blockcaps.Capabilities, bool) {
	if e == nil || l == nil || e.opts.Capabilities == nil {
		return blockcaps.Capabilities{}, false
	}
	kind := e.blockCapKind(l)
	if kind == "" {
		return blockcaps.Capabilities{}, false
	}
	caps := e.opts.Capabilities(blockcaps.Target{
		Kind:   kind,
		Source: capSourceRange(e, l),
		Rect:   blockcaps.Rect{X: l.x, Y: l.y, W: l.w, H: l.h},
	})
	return caps, caps.Len() > 0
}

// blockMenuOffersCopyAs reports whether the block under the caret shows its
// own narrowed copy items. Their words are the generic menu's words too, so
// the caller must not show both.
func (e *Editor) blockMenuOffersCopyAs(l *leaf) bool {
	for _, item := range e.blockMenuItems(l) {
		if item.ID == blockcaps.MenuItemCopyMarkdown || item.ID == blockcaps.MenuItemCopyPlainText {
			return true
		}
	}
	return false
}

// blockMenuItems is the block's own menu, derived from what it can do. The
// editor's generic cut/copy/paste stay outside: they are about the text
// selection, and the copy group here copies the block under the caret whether
// or not it is selected.
func (e *Editor) blockMenuItems(l *leaf) []blockcaps.MenuItem {
	caps, ok := e.blockMenuCaps(l)
	if !ok {
		return nil
	}
	return e.menuItemsFor(caps, l)
}

// menuItemsFor runs the generator for one block's answer. The provider is
// asked once per menu open; both the items and their actions come from it.
func (e *Editor) menuItemsFor(caps blockcaps.Capabilities, l *leaf) []blockcaps.MenuItem {
	off := max(l.lineStart, min(e.Caret(), l.end))
	click := blockcaps.ClickContext{Offset: off, Source: capSourceRange(e, l)}
	return blockcaps.MenuItems(caps, click, blockMenuLabels())
}

// blockMenuChoices runs the block's menu, action by action. It is one loop for
// the image menu and the general menu, so the two cannot drift.
func (e *Editor) blockMenuChoices(m *ui.Menu, l *leaf) {
	caps, ok := e.blockMenuCaps(l)
	if !ok {
		return
	}
	for _, item := range e.menuItemsFor(caps, l) {
		switch item.ID {
		case blockcaps.MenuItemOpen:
			// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
			if m.Item(item.Label).Chosen() && e.opts.OnLink != nil {
				e.opts.OnLink(e.linkAt(e.Caret()))
			}
		case blockcaps.MenuItemCopy, blockcaps.MenuItemCopyMarkdown, blockcaps.MenuItemCopyPlainText:
			m.Item(item.Label).OnClick(func() {
				e.copyBlockFlavour(caps, item.ID)
			})
		case blockcaps.MenuItemToggleExpand:
			m.Item(item.Label).Checked(item.Checked).OnClick(func() {
				e.toggleSource(l)
			})
		}
	}
}

// copyBlockFlavour writes what the menu promised: one of the block's own
// representations, chosen by the generator. It is the same CopySource a
// whole-block selection copy uses, so the two paths cannot disagree.
func (e *Editor) copyBlockFlavour(caps blockcaps.Capabilities, item string) {
	flavour, ok := blockcaps.CopyFlavour(caps, item)
	if !ok {
		return
	}
	e.writeClipboard(transfer.New(transfer.NewItem(transfer.Bytes(transfer.Format(flavour.MIME), flavour.Data))))
}

// A block is dragged by the grip in its gutter: a press holds it, a drag
// carries it to the boundary between two top-level blocks, the bar says where
// it will land, and the release moves its source lines there.
//
// The grip is a drag source of its own, one small element over the gutter, so
// a press on the block's text still places the caret. It exists only for the
// block under the pointer, and only while the pointer is on the document.
const (
	// blockGripW and blockGripH are the grip's hit box: the table's 10×24
	// handle grown enough for dots a size up, with the ink centred in it.
	blockGripW float32 = 12
	blockGripH float32 = 26
	// blockGripScale draws the gutter's dots a touch bigger than the table's:
	// the old 6×10 read too small beside Craft's, anything past ~1.4 too big.
	// The ink is 7–8 × 13–14 DIP at this scale. Below 1.35 lucide's dots touch
	// on some half-pixel positions, so the handle reads as three shapes.
	blockGripScale float32 = 1.35
	// blockDragFadeAlpha is how much of the page covers the block a drag
	// carries: enough that it reads as a pale copy, little enough that its
	// shape stays legible.
	blockDragFadeAlpha float32 = 0.55
)

// The block drag's floating piece: the block's own pixels, ghosted, at the
// pointer. It is cut from the block rather than drawn again, so what follows
// the hand is the thing being carried.
const (
	// blockGhostAlpha is how much of the block's pixels the ghost shows: at
	// once plainly the block and plainly a copy of it, as Craft's is.
	blockGhostAlpha float32 = 0.6
	// blockGhostOffsetX and blockGhostOffsetY put the ghost just clear of the
	// pointer, down and to the right, so the hand does not cover its text.
	// They are the grab dragghost.Carried.Place adds.
	blockGhostOffsetX float32 = 12
	blockGhostOffsetY float32 = 8
	// blockGhostMargin is the least room the ghost keeps from the window's
	// edge when it is clamped. The value belongs to the framework's policy
	// table (dragghost.ClampInset); this name stays for the ghost's readers.
	blockGhostMargin float32 = dragghost.ClampInset
	// blockGhostFadeH is the band where a block taller than the window fades
	// out, and blockGhostFadeSteps how many steps the band is done in: the
	// painter has no alpha ramp, so the last rows of the bitmap are drawn in
	// slices that thin out.
	blockGhostFadeH     float32 = 24
	blockGhostFadeSteps int     = 8
	// A ghost is capped by what the window can show, not by a fixed size.
	// Which kinds are capped is dragghost.PolicyFor's decision now; these
	// names keep the numbers the tests and the visual language read.
	blockGhostShareW float32 = dragghost.ShareW // of the window's width
	blockGhostShareH float32 = dragghost.ShareH // of the window's height
	// blockGhostRasterCap is the most a bitmap's larger axis may be, in
	// pixels: a thumbnail loses nothing below that, and a huge table would
	// otherwise cost a texture of tens of megabytes.
	blockGhostRasterCap float32 = dragghost.RasterCap
)

// blockGripDrag is the value a grip drags: the block's first line. A block
// moves within its own document, so no other surface asks for the value and
// the editor is both its source and its one target.
type blockGripDrag struct{ lineStart int }

// blockDragState is the block move in flight, from the frame the grip is
// pressed to the frame the release ends it. The session is what keeps it
// across frames: a grip nothing reported has let go, so a released handle
// cannot leave a bar behind.
//
// Nothing here is set by a pointer-up, because a release is not something the
// grip can be sure to hear: it may land on the drop zone, outside the window,
// or on another surface's chrome. held and dragging are read from the grip
// element every frame it is built (Dragged, Dragging); from is the block the
// press named, which no later event could recover; and bar is the boundary the
// bar marks, in document coordinates — the nearest one, whether or not the drop
// would take it. endBlockDrag is the one place any of it is cleared.
//
// barSeeded says the bar's fade was started this drag: its first frame comes
// in from nothing rather than appearing whole, and every drag starts over.
type blockDragState struct {
	session   dnd.DragSession
	from      int
	held      bool
	dragging  bool
	bar       ui.Rect
	barSeeded bool
	ghost     blockGhost
}

// blockGhost is the block a drag carries, taken once: the block's own painted
// pixels in a bitmap, and the box they show in. The bitmap is what the
// document's own paint pass drew for the block, not a second drawing of its
// source, so a paragraph goes as its whole text, a picture as its pixels and a
// table as its grid.
//
// w and h are the size the ghost shows: the block's own, or smaller when the
// block is over the window's share, so that a block too large to carry is a
// thumbnail of itself. A table is never shrunk, so its w and h are always its
// own. scale is what the block's box was multiplied by to get there, 1 for a
// block under the share and 1 for a table. rasterW and rasterH are the
// bitmap's size, never smaller than what shows so that the thumbnail is not
// drawn from a crop.
//
// cutH says the window itself is smaller than the capped ghost, which is then
// cut as it always was and its end fades out; a table is never cut either, and
// is simply allowed to run past the window. rect is where the last frame put
// it in the window, which for a table may be outside the window.
type blockGhost struct {
	lineStart int
	canvas    *ui.Canvas
	rasterW   float32
	rasterH   float32
	w, h      float32
	scale     float32
	cutH      bool
	rect      ui.Rect
}

// blockGripKey keys one block's grip, so its hover state follows the block and
// not the position it has among its siblings.
type blockGripKey struct{ lineStart int }

// blockDragZoneKey keys the editor-wide target of a grip drag, apart from the
// grip it serves.
const blockDragZoneKey = "block-drag-zone"

// blockDragFadeKey, blockDragBarKey and blockGhostKey key the three pieces a
// drag shows: the page over the block it carries, the boundary bar, and the
// block's own pixels at the pointer.
const (
	blockDragFadeKey = "block-drag-fade"
	blockDragBarKey  = "block-drag-bar"
	blockGhostKey    = "block-drag-ghost"
)

// blockGrip returns the grip of the block under the pointer: its box in
// document coordinates and the block's first leaf. pointer is the pointer as
// the document reads it; X below zero says it is not on the document.
func (e *Editor) blockGrip(pointer ui.Point) (ui.Rect, *leaf, bool) {
	l := e.gripBlock(pointer)
	if l == nil {
		return ui.Rect{}, nil, false
	}
	r, ok := e.blockGripRect(l)
	if !ok {
		return ui.Rect{}, nil, false
	}
	return r, l, true
}

// gripBlock returns the block the gutter marks: the block a drag in flight
// carries, so the handle the press started on stands still under the pointer,
// and the block under the pointer otherwise.
//
// A line between blocks belongs to no block, and a drag of text or of a table
// row takes the pointer for itself: neither shows a grip. A table does: its
// row and column handles sit on its own edges, inside it, and the page's
// handle column stands outside the text column, so the two keep out of each
// other's way.
func (e *Editor) gripBlock(pointer ui.Point) *leaf {
	if e.pointerDrag.active || e.tableHandleDrag != nil {
		return nil
	}
	if e.blockDrag.held || e.blockDrag.session.Active() {
		if e.blockDrag.from < 0 {
			return nil
		}
		// The last leaf at or above the block's first line: a fence's own
		// text begins below its opening line, so leafAt alone would lose the
		// block a press picked when the pointer leaves the handle.
		return e.blockLeafAt(e.blockDrag.from)
	}
	if pointer.X < 0 && pointer.Y < 0 {
		return nil
	}
	if _, task := e.taskBoxAt(pointer.X, pointer.Y); task || e.foldChevronAt(pointer.X, pointer.Y) != nil {
		// A block's own gutter controls keep the pointer they are under: the
		// grip steps aside rather than swallow their press.
		return nil
	}
	l := e.leafAtPoint(pointer.Y)
	if l == nil || l.isLine() || l.frontMatter || e.foldHidden(l) {
		return nil
	}
	// A block's grip belongs to the whole block: a list's handle sits on the
	// list's first line and carries every item with it.
	if b, ok := e.topBlockAt(l.lineStart); ok {
		if first := e.leafAt(b.Start); first != nil {
			return first
		}
	}
	return l
}

// blockGripRect returns the grip's box in document coordinates: in the page's
// shared handle column, level with what the block starts with. ok is false
// when the window leaves no column to put it in.
//
// The block decides only the anchor line; the column decides x. A block of
// text anchors on its first line, while a block that draws as a box — a
// picture, a fence, a formula, an embed — has no caret on its first line (a
// picture's caret stands below the picture), so it anchors on the middle of
// its box instead. A table keeps the head anchor of a paragraph, on its first
// line, even though its own row handles stand level with the rows.
func (e *Editor) blockGripRect(l *leaf) (ui.Rect, bool) {
	line, ok := e.caretRect(l.start)
	if !ok {
		return ui.Rect{}, false
	}
	y := line.Y + line.H/2
	if e.blockObject(l) && l.kind != kTable {
		y = l.y + l.h/2
		if l.h < blockGripH {
			// Too short to centre the handle in: the first line is all there
			// is to mark.
			y = line.Y + line.H/2
		}
	}
	// However the block is laid out, the grip never sits below its middle: it
	// marks the block, not whatever follows the text.
	y = min(y, l.y+l.h/2)
	column := e.gutterColumn()
	if column.W < blockGripW {
		// A narrow window leaves no room for even the handle: a mark clamped
		// into the text would cover the very block it belongs to, so the
		// block has none.
		return ui.Rect{}, false
	}
	if column.Compact {
		// With no room for both slots the fold owns the column. A foldable
		// block yields its handle rather than drawing it over the fold.
		if _, foldable := e.foldSectionAtHeading(l); foldable {
			return ui.Rect{}, false
		}
	}
	return column.slots(y, paragraphui.ChevronSize(e.lk.size)).Handle, true
}

// blockObject reports whether a block draws as one thing the caret does not
// stand inside of: a table, a fence of code or math, a block of HTML, a rule, a
// picture in a paragraph of its own, or a block embed. Those have no caret on
// what they show, so the grip marks the box rather than a line.
func (e *Editor) blockObject(l *leaf) bool {
	if l == nil {
		return false
	}
	if e.wholeBlock(l) {
		return true
	}
	if v := l.view; v != nil {
		for _, pc := range v.disp.pieces {
			if pc.obj != nil && pc.obj.block {
				return true
			}
		}
	}
	return false
}

// blockGripView builds one block's grip: the drag source of a block move and,
// on a plain press, the block's whole source as the selection. The element
// keeps the keyboard focus, so taking a block by its handle does not end the
// editing the pointer started elsewhere.
func (e *Editor) blockGripView(l *leaf, r ui.Rect) {
	c := ui.Current()
	label := i18n.EditorDragBlock()
	// TODO(mygo 1.0): .Left(r.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(r.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(r.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(r.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .ZIndex(zlayers.BlockDecoration.Stack()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.ZIndex(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	el := ui.Box().Key(blockGripKey{lineStart: l.lineStart}).Style(style.Position(style.Absolute), style.Left(r.X), style.Top(r.Y), style.Width(r.W), style.Height(r.H), style.Cursor(style.CursorGrab), style.ZIndex(zlayers.BlockDecoration.Stack())).KeepFocus().Label(label).Tooltip(label).
		Drag(blockGripDrag{lineStart: l.lineStart}).
		OnClick(func() { e.selectBlock(l) })
	// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
	_, _, over := el.PointerPosition()
	dark := c.Theme().Dark
	// The press and the drag are read from the element every frame it is
	// built, never from the events that would have to end them: a release the
	// handle never hears cannot leave either stuck.
	// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
	_, _, pressing := el.Dragged()
	e.blockDrag.held = pressing || e.blockDrag.session.Active()
	if e.blockDrag.session.TrackLive(el) {
		e.blockDrag.dragging, e.blockDrag.held = true, true
	}
	// The dots follow the pointer and the hand on the shared ramp, so the
	// gutter and the drawer's handle read the same: barely there at rest,
	// louder under the pointer, loudest in the hand. No plate: the motion is
	// what says the handle, and a plate over the page would hide the cue.
	state := grip.Rest
	if e.blockDrag.held {
		state = grip.Held
	} else if over {
		state = grip.Hover
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	alpha := el.AnimateTo("ink", grip.Alpha(state), grip.InkMotion)
	el.Draw(func(p *ui.Painter, box ui.Rect) {
		ink := grip.Ink(p.Theme(), dark).Alpha(alpha)
		grip.GripScaled(p, box, grip.Vertical, ink, blockGripScale)
	})
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	el.HandleInput(func(ev ui.InputEvent) bool {
		// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
			// The press names the block: the pointer leaves the handle before
			// the drag starts, and the handle has to stay where the press took
			// it. The handler takes nothing, so the press is still the grip's
			// drag source and a press that does not move is still its click.
			e.blockDrag.from = l.lineStart
			e.focusWithoutScroll()
		case ui.InputPointerMove:
			// The handle stands over the document and takes the moves the text
			// beside it would: the editor's hover — a link's, a wiki preview's
			// — follows the pointer instead of staying where the handle began.
			e.hover(r.X+ev.X, r.Y+ev.Y)
		}
		return false
	})
}

// endBlockDrag ends the block move when no grip reported one in this frame. It
// is the one place the drag's state is cleared, so no release has to remember
// to: a release over the drop zone, outside the window or on another surface's
// chrome, and a press that never became a drag, all leave the same clean
// state — the grip follows the pointer again, the bar and the ghost are gone,
// and the drop zone dies with the session.
func (e *Editor) endBlockDrag() {
	if e.blockDrag.held || e.blockDrag.dragging {
		return
	}
	e.blockDrag.from = -1
	e.blockDrag.held = false
	e.blockDrag.dragging = false
	e.blockDrag.bar = ui.Rect{}
	e.blockDrag.barSeeded = false
	// The bitmap is the block's, so it dies with the drag: the next one takes
	// its own, and a block left behind holds no pixels.
	e.blockDrag.ghost = blockGhost{}
}

// blockDragLive reports whether a grip drag is genuinely in flight: the one
// condition the editor-wide drop zone is built on. The session only lives for
// frames a grip reported, so the frame after a release builds no zone at all.
func (e *Editor) blockDragLive() bool {
	return e.blockDrag.session.Active()
}

// blockDragView is the target of a grip drag: while one is in flight the whole
// document takes the block, so a release anywhere over it moves the block, and
// a release anywhere else moves nothing. The element takes only the grip's
// value, so it cannot take a link or a file dragged from another surface.
func (e *Editor) blockDragView() {
	if !e.blockDragLive() {
		return
	}
	// Drop is what makes the element ask for the grip's value: the bar follows
	// the pointer already, and this is only where a release lands.
	// TODO(mygo 1.0): .Width(e.elemW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(max(e.docH, e.viewH)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	zone := ui.Box().Key(blockDragZoneKey).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(e.elemW), style.Height(max(e.docH, e.viewH)))
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if drop, ok := ui.Drop[blockGripDrag](zone); ok {
		// The release decides: the pointer may have moved since the frame
		// that drew the bar.
		// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
		if _, y, inside := zone.PointerPosition(); inside {
			if _, place, ok := e.blockDragTarget(y, drop.lineStart); ok {
				e.moveBlockTo(drop.lineStart, place)
			}
		}
	}
}

// blockDragFrame follows a grip drag for the frame being built: the page under
// the pointer says which boundary the bar marks, and the bar element, the page
// over the block and the ghost at the pointer are built from it. They are built
// here, after the grip, because a grip is what reports the drag in the frame
// they first appear in.
//
// A frame no grip reported builds none of them, and endBlockDrag clears what
// they left at the close of that frame.
func (e *Editor) blockDragFrame(page ui.Element) {
	if !e.blockDrag.dragging || e.blockDrag.from < 0 {
		return
	}
	// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
	px, py, inside := page.PointerPosition()
	if inside {
		// The bar marks the nearest boundary, clamped to the document's ends
		// when the pointer is above the first block or below the last. The
		// block's own place still refuses the drop, but the bar shows where
		// the nearest boundary is: a drag always has one.
		if bar, ok := e.blockDragBar(py + e.scroll.Y()); ok {
			e.blockDrag.bar = bar
		}
	}
	e.blockDragFadeView()
	e.blockDragBarView()
	if inside {
		e.blockGhostView(page, px, py)
	}
}

// blockDragFadeView lays the page over the block a drag carries, so it reads
// as a pale copy of itself while the rest of the document stays as it is. The
// scroll content clips it to the viewport, so a block taller than the window
// fades only where it shows.
func (e *Editor) blockDragFadeView() {
	box, ok := e.blockDragBox()
	if !ok {
		return
	}
	// TODO(mygo 1.0): .Left(box.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(box.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(box.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(box.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(theme.Paper(e.lk.dark).Alpha(blockDragFadeAlpha)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Key(blockDragFadeKey).Style(style.Position(style.Absolute), style.Left(box.X), style.Top(box.Y), style.Width(box.W), style.Height(box.H), style.Background(theme.Paper(e.lk.dark).Alpha(blockDragFadeAlpha))).
		IgnoreInput(true)
}

// blockDragBox is the box of the block the drag carries, in document
// coordinates: the column it occupies, from its first line to its last.
func (e *Editor) blockDragBox() (ui.Rect, bool) {
	for _, b := range e.visibleBlocks() {
		if e.blockDrag.from >= b.start && e.blockDrag.from <= b.end {
			return ui.Rect{X: e.colX, Y: b.top, W: e.colW, H: b.bottom - b.top}, true
		}
	}
	return ui.Rect{}, false
}

// blockDragBarView shows where the block would land: the accent bar across the
// text column, a real element in the scroll content so it travels with the
// document, slides between boundaries and glows.
func (e *Editor) blockDragBarView() {
	bar := e.blockDrag.bar
	if bar.W <= 0 || bar.H <= 0 {
		return
	}
	// TODO(mygo 1.0): .Left(bar.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(bar.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(bar.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	el := ui.Box().Key(blockDragBarKey).Style(style.Position(style.Absolute), style.Left(bar.X), style.Width(bar.W), style.Height(bar.H)).IgnoreInput(true)
	if !e.blockDrag.barSeeded {
		// First frame of the drag: the bar comes in from nothing rather than
		// appearing whole. Jump seeds the fade; AnimateTo then runs it.
		// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
		el.Jump("fade", 0)
		e.blockDrag.barSeeded = true
	}
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	el.Top(el.AnimateTo("top", bar.Y, grip.BarMotion)).Style(ui.LiveOpacity(el.AnimateTo("fade", 1, grip.InkMotion)))
	el.Draw(func(p *ui.Painter, box ui.Rect) {
		accent := grip.Accent(p.Theme())
		line := ui.Rect{X: box.X, Y: box.Y + (box.H-grip.BarThickness)/2, W: box.W, H: grip.BarThickness}
		// A faint accent glow under the line, as Craft's reads: the bar is lit
		// rather than ruled across the page.
		p.Shadow(line, grip.BarThickness/2, 0, 0, 10, 0, accent.Alpha(0.45))
		grip.Bar(p, box, accent)
	})
}

// blockGhostView shows the block beside the pointer: its own pixels, ghosted,
// in the window's overlay so they ride above everything. It is placed from the
// pointer, never from the block's own corner, and it takes no input: what is
// under it is still the document.
//
// The size starts at the block's own, so a ghost is the block and not a card
// about it. A block over the cap is scaled down to it, keeping its shape: a
// code block too tall to carry follows the hand as a thumbnail. Only a window
// too small for even the capped ghost cuts it, and its end then fades out (see
// paintBlockGhost).
//
// A table is the one block that keeps its own size whatever the window: rows
// and columns are its meaning, so a thumbnail of it would say less about where
// the block lands than the grid does. Its ghost is neither scaled to the
// window's share nor kept inside the window: it follows the pointer past the
// page column and the window's edge, which is where a wide table is read
// anyway. The kind is asked of dragghost.PolicyFor once, and the framework
// places the ghost: this function no longer branches on the block type.
func (e *Editor) blockGhostView(page ui.Element, px, py float32) {
	c := ui.Current()
	box, ok := e.blockGhostBox()
	if !ok {
		return
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	winW, winH := c.Size()
	window := ui.Rect{W: winW, H: winH}
	pol := dragghost.PolicyFor(e.blockGhostKind())
	carried := dragghost.Carried{Box: box}
	size := carried.Fit(window, pol)
	w, h, scale, cutH := size.W, size.H, size.Scale, size.Cut
	if w <= 0 || h <= 0 {
		return
	}
	g := &e.blockDrag.ghost
	if g.lineStart != e.blockDrag.from || g.w != w || g.h != h || g.cutH != cutH {
		// A new block, or a window that changed under the drag: the old bitmap
		// is the wrong size for the box the ghost shows, so the paint takes a
		// new one before the overlay draws it.
		*g = blockGhost{lineStart: e.blockDrag.from, w: w, h: h, scale: scale, cutH: cutH}
	}
	// The ghost follows the pointer, down and to the right; the policy says
	// whether the window keeps it inside its margin.
	bounds := page.Bounds()
	rect := carried.Place(
		dragghost.WinPoint{X: bounds.X + px, Y: bounds.Y + py},
		dragghost.Point{X: blockGhostOffsetX, Y: blockGhostOffsetY},
		window, pol,
	)
	g.rect = rect
	zlayers.Build(zlayers.BlockToolbar, func() {
		// TODO(mygo 1.0): .Left(rect.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(rect.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Width(rect.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(rect.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Key(blockGhostKey).Style(style.Position(style.Absolute), style.Left(rect.X), style.Top(rect.Y), style.Width(rect.W), style.Height(rect.H), style.Opacity(blockGhostAlpha)).IgnoreInput(true).
			Draw(func(p *ui.Painter, box ui.Rect) { e.paintBlockGhost(p, box) })
	})
}

// blockGhostKind names the block a drag carries for the policy table: the one
// decision about the ghost's behaviour that is still made from the block's
// type. A picture is a paragraph block with an image piece in this editor, so
// it takes the paragraph policy; dragghost.PolicyFor gives it the same one as
// ImageBlock.
func (e *Editor) blockGhostKind() dragghost.BlockKind {
	l := e.blockLeafAt(e.blockDrag.from)
	if l == nil {
		return dragghost.ParagraphBlock
	}
	switch l.kind {
	case kTable:
		return dragghost.TableBlock
	case kCode:
		return dragghost.CodeBlock
	}
	return dragghost.ParagraphBlock
}

// blockGhostTable returns the table the drag carries, or nil. A table's ghost
// is the table and not the slice its slot shows: its box is the whole grid, so
// a table wider than its column keeps every column, and one taller than the
// window keeps every row.
func (e *Editor) blockGhostTable() *leaf {
	l := e.blockLeafAt(e.blockDrag.from)
	if l == nil || l.kind != kTable || l.geom == nil {
		return nil
	}
	return l
}

// blockGhostSize returns the size a block of w×h shows at as a drag's ghost,
// the scale its box is shrunk by, and whether the window still cuts it. It is
// the capped policy's measure (dragghost.PolicyFor for a paragraph, picture or
// code block); a table is measured by the policy itself, since it is not
// scaled. The cap is the window's share, so a column-wide block keeps its own
// size in a normal window and only a block too large for the window shrinks;
// the scale is never more than 1, so a small block is never blown up.
func blockGhostSize(w, h, winW, winH float32) (gw, gh, scale float32, cutH bool) {
	pol := dragghost.PolicyFor(dragghost.ParagraphBlock)
	size := dragghost.Carried{Box: ui.Rect{W: w, H: h}}.Fit(ui.Rect{W: winW, H: winH}, pol)
	return size.W, size.H, size.Scale, size.Cut
}

// blockGhostRaster returns the size a block's bitmap is taken at: the block's
// own, scaled down so that neither axis passes blockGhostRasterCap. The whole
// block is kept, since what is drawn is a thumbnail of it, not a crop.
func blockGhostRaster(w, h float32) (float32, float32) {
	r := min(1, min(blockGhostRasterCap/w, blockGhostRasterCap/h))
	return w * r, h * r
}

// blockGhostBox is the box of the block a drag carries, in document
// coordinates: its leaves' own boxes and the quotation bars of the containers
// around them, which are part of what the block paints. Its width is the
// block's, not the column's, so a narrow table or a picture keeps its size.
//
// A table is the one case where the box is not taken from a viewport at all:
// it is the whole grid, from the table's content origin, at l.geom.w by l.h.
// A table wider than its column has more columns than the slot shows, and a
// table taller than the window has more rows than it shows; both are part of
// the thing the drag carries, and both must be in the ghost
// (docs/block-drag-confinement.md).
func (e *Editor) blockGhostBox() (ui.Rect, bool) {
	if e.blockDrag.from < 0 {
		return ui.Rect{}, false
	}
	if t := e.blockGhostTable(); t != nil {
		// tableContentX is the origin the grid is laid out from: l.x minus the
		// table's horizontal scroll. The viewport's X would move the ghost
		// with the scroll and cut the columns scrolled off to the left.
		return ui.Rect{X: tableContentX(t), Y: t.y, W: t.geom.w, H: t.h}, true
	}
	for _, b := range e.visibleBlocks() {
		if e.blockDrag.from < b.start || e.blockDrag.from > b.end {
			continue
		}
		var x0, x1 float32
		found := false
		for _, l := range e.visibleLeaves {
			if l.lineStart < b.start || l.lineStart > b.end {
				continue
			}
			vp := blockViewport(l)
			right := vp.X + min(blockContentWidth(l), vp.W)
			if !found {
				x0, x1, found = vp.X, right, true
			} else {
				x0, x1 = min(x0, vp.X), max(x1, right)
			}
			// A quotation's bar stands in the column, left of the text it
			// opens: the block paints it, so the block's box holds it.
			cx := e.colX
			for _, c := range l.conts {
				if c.kind == cQuote && !isCalloutContainer(c) {
					x0 = min(x0, cx)
				}
				cx += e.indentOf([]cont{c})
			}
		}
		if !found || x1 <= x0 {
			return ui.Rect{}, false
		}
		return ui.Rect{X: x0, Y: b.top, W: x1 - x0, H: b.bottom - b.top}, true
	}
	return ui.Rect{}, false
}

// blockGhostSnapshot takes the block a drag carries into a bitmap, once for
// the drag: the frame this paint pass just built holds exactly what the block
// paints, so the ghost is a copy of the block rather than a second drawing of
// its source. The frame's part over the block's box is filtered out of it and
// moved to the bitmap's corner; the drag's own chrome, the caret and the bars
// are not in it, because the pass adds them after this point.
func (e *Editor) blockGhostSnapshot(p *ui.Painter, ox, oy float32) {
	g := &e.blockDrag.ghost
	if g.canvas != nil || g.lineStart != e.blockDrag.from || g.w <= 0 || g.h <= 0 {
		return
	}
	box, ok := e.blockGhostBox()
	if !ok || box.W <= 0 || box.H <= 0 {
		return
	}
	s := &e.renderScratch
	// The bitmap is the block at raster size, taken from the box the frame
	// holds. A ghost the window cuts is taken at the size it shows, from the
	// block's corner, as it always was; a scaled ghost is taken whole, at the
	// block's own size capped for memory, and painted at that scale, so what
	// shrinks is the bitmap and not what it holds.
	area := ui.Rect{X: ox + box.X, Y: oy + box.Y, W: g.w, H: g.h}
	rw, rh := g.w, g.h
	if !g.cutH {
		area.W, area.H = box.W, box.H
		rw, rh = blockGhostRaster(box.W, box.H)
	}
	// The factory copies what the box covers, moves it to the bitmap's corner
	// and clears every clip the frame carried: a table's grid paints inside
	// the slot that scrolls it, and what the slot cut away is exactly what the
	// ghost has to show.
	frame := render.Frame{
		Revision: e.Session.Revision(),
		Style:    e.renderStyle(),
		Behind:   s.behind,
		Blocks:   s.blocks,
		InFront:  s.inFront,
	}
	g.canvas = dragghost.Snap(p, frame, s.resources.ports(), area, rw, rh)
	g.rasterW, g.rasterH = rw, rh
}

// unionRect grows r to hold b.
func unionRect(r, b ui.Rect) ui.Rect {
	if b.W <= 0 || b.H <= 0 {
		return r
	}
	if r.W <= 0 || r.H <= 0 {
		return b
	}
	x0, y0 := min(r.X, b.X), min(r.Y, b.Y)
	x1, y1 := max(r.X+r.W, b.X+b.W), max(r.Y+r.H, b.Y+b.H)
	return ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// paintBlockGhost shows the block's bitmap in the ghost's box. The bitmap is
// the block at rasterW×rasterH, and the box is what it shows at, so a scaled
// ghost is the whole block drawn down to the thumbnail's size, while a ghost
// the window cut shows only the part that fits, at the block's own scale.
func (e *Editor) paintBlockGhost(p *ui.Painter, box ui.Rect) {
	g := &e.blockDrag.ghost
	if g.canvas == nil || box.W <= 0 || box.H <= 0 {
		return
	}
	img := g.canvas.Bitmap()
	// The bitmap is the block at rasterW×rasterH; the box is the size that
	// shows, so ImageRegion stretches the whole block down into a scaled
	// ghost's box and leaves it alone in a cut one, whose bitmap is already
	// the size it shows.
	src := ui.Rect{W: g.rasterW, H: g.rasterH}
	shownH := box.H
	if g.cutH {
		// The block goes on below the window: its last band thins out instead
		// of ending on a line the eye would read as its end.
		src.H = max(box.H-blockGhostFadeH, 0)
		shownH = src.H
	}
	p.ImageRegion(img, src, ui.Rect{X: box.X, Y: box.Y, W: box.W, H: shownH}, ui.ImageOptions{})
	if fade := box.H - shownH; fade > 0 {
		for i := 0; i < blockGhostFadeSteps; i++ {
			t0 := float32(i) / float32(blockGhostFadeSteps)
			t1 := float32(i+1) / float32(blockGhostFadeSteps)
			p.ImageRegion(img,
				ui.Rect{X: 0, Y: src.H + fade*t0, W: src.W, H: fade * (t1 - t0)},
				ui.Rect{X: box.X, Y: box.Y + shownH + fade*t0, W: src.W, H: fade * (t1 - t0)},
				ui.ImageOptions{Tint: style.RGBA(255, 255, 255, 1-t1)})
		}
	}
}

// paintBlockBar draws one block-boundary bar. box is in document coordinates
// and bounds is where the document's origin sits in the window, so the bar
// travels with the scroll whoever paints it: a block drag and a dropped link
// point at a boundary with the same 2 DIP line.
func (e *Editor) paintBlockBar(p *ui.Painter, box, bounds ui.Rect, color style.Color) {
	grip.Bar(p, ui.Rect{X: bounds.X + box.X, Y: bounds.Y + box.Y, W: box.W, H: box.H}, color)
}

// blockBox is one top-level block as a move sees it: the source lines it
// holds, and its box in document coordinates.
type blockBox struct {
	start, end  int
	top, bottom float32
}

// visibleBlocks lists the document's top-level blocks in order, with the box
// each one's lines occupy. A block inside a folded section has no box and no
// boundary: the pointer cannot mark what the layout does not show.
func (e *Editor) visibleBlocks() []blockBox {
	e.layoutIfNeeded()
	leaves := e.visibleLeaves
	boxes := make([]blockBox, 0, len(leaves))
	li := 0
	e.eachTopBlock(func(b syntax.IncrementalBlock) bool {
		for li < len(leaves) && leaves[li].lineStart < b.Start {
			li++
		}
		first := li
		for li < len(leaves) && leaves[li].lineStart <= b.End {
			li++
		}
		if first == li {
			return true
		}
		last := leaves[li-1]
		boxes = append(boxes, blockBox{
			start: b.Start, end: b.End,
			top:    e.virtualYFor(leaves[first]),
			bottom: e.virtualYFor(last) + last.h,
		})
		return true
	})
	return boxes
}

// blockDragTarget returns where the block starting at from would land at
// document y: the bar's box and the place the block's lines are written to.
// The boundary nearest the pointer wins; the one above or below the block
// itself is that block's own place, so it offers nothing — the move would
// write the block back where it was.
func (e *Editor) blockDragTarget(y float32, from int) (ui.Rect, linkDropPlace, bool) {
	blocks := e.visibleBlocks()
	if len(blocks) == 0 {
		return ui.Rect{}, linkDropPlace{}, false
	}
	own := -1
	for i, b := range blocks {
		if from >= b.start && from <= b.end {
			own = i
			break
		}
	}
	best, place := e.nearestBoundary(blocks, y)
	if own >= 0 && (best == own || best == own+1) {
		return ui.Rect{}, linkDropPlace{}, false
	}
	return e.boundaryBar(blocks, best), place, true
}

// blockDragBar returns the bar's box at the boundary nearest document y,
// whether or not the drop would take it. A drag in flight always marks a
// boundary: the block's own place refuses the move, and the bar still shows
// where the nearest boundary is; above the first block or below the last it
// sits at that end.
func (e *Editor) blockDragBar(y float32) (ui.Rect, bool) {
	blocks := e.visibleBlocks()
	if len(blocks) == 0 {
		return ui.Rect{}, false
	}
	best, _ := e.nearestBoundary(blocks, y)
	return e.boundaryBar(blocks, best), true
}

// nearestBoundary returns the index of the boundary nearest y and its place:
// the boundary above blocks[j] is the next block's first line, and the last
// boundary is the end of the document, where the document's own rule puts a
// block after the one above it.
func (e *Editor) nearestBoundary(blocks []blockBox, y float32) (int, linkDropPlace) {
	gap := func(j int) (float32, linkDropPlace) {
		if j == len(blocks) {
			last := blocks[j-1]
			return last.bottom, e.linkPlaceAfter(last.end)
		}
		return blocks[j].top, blockPlaceBefore(blocks[j].start)
	}
	best, bestD := -1, float32(0)
	for j := 0; j <= len(blocks); j++ {
		gapY, _ := gap(j)
		if d := abs(gapY - y); best < 0 || d < bestD {
			best, bestD = j, d
		}
	}
	_, place := gap(best)
	return best, place
}

// boundaryBar is the bar's box on boundary j of blocks: across the text
// column, two DIP of accent centred in the band the caller fills.
func (e *Editor) boundaryBar(blocks []blockBox, j int) ui.Rect {
	y := blocks[len(blocks)-1].bottom
	if j < len(blocks) {
		y = blocks[j].top
	}
	return ui.Rect{X: e.colX, Y: y - 1, W: e.colW, H: grip.BarThickness + 2}
}

// blockPlaceBefore is where a block moved above the block starting at start
// goes: on that line, with the blank line after it that keeps it from joining
// the block it now follows. It is the place linkPlaceAtStart gives the
// document's first block, for any block.
func blockPlaceBefore(start int) linkDropPlace {
	return linkDropPlace{offset: start, after: "\n\n", block: true}
}

// selectBlock takes a block whole, as a plain press on its handle does: its
// lines are the selection, so the next copy, cut or edit is about all of it,
// and the caret does not move into the text.
func (e *Editor) selectBlock(l *leaf) {
	span, ok := e.blockSpanAt(l.lineStart)
	if !ok {
		return
	}
	e.finishBlockInput()
	e.block = nil
	e.clearTableSelectionSession()
	e.tableHandleDrag = nil
	e.dropPhantom()
	e.clearVimImageRow()
	e.vimOneStop.active = false
	e.vimImageEnter.active = false
	e.vimBlockSlide.active = false
	e.setSessionSelection(span.start, span.end)
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	e.wantReveal = false
	// The session selection is the state the next edit acts on; this marker
	// only lets the block paint the selection it shares with the gutter grip,
	// without opening its Markdown source.
	e.selectedObject = &objectSelection{lineStart: l.lineStart}
	e.invalidate()
	if !e.focused {
		// Taking a block whole is a press's doing, not a move: the view keeps
		// the place the person was reading (see focusWithoutScroll).
		e.focusWithoutScroll()
	}
}

// blockSelected reports whether a plain press picked this block, by the gutter
// grip or by a click on a picture. Setting it is selectBlock's job, so both
// entry points share one state.
func (e *Editor) blockSelected(l *leaf) bool {
	return l != nil && e.selectedObject != nil && e.selectedObject.lineStart == l.lineStart
}

// blockSpan is a block as a move sees it: the lines that carry it, and the
// range a move takes out of the source, the blank separator included so the
// file keeps the blank lines it has.
type blockSpan struct {
	start, end       int
	cutStart, cutEnd int
}

// blockSpanAt returns the top-level block holding off as a move sees it. A
// move is about whole lines — a list or a quotation goes as one piece — so the
// span runs from the first line's start to the end of the last one.
func (e *Editor) blockSpanAt(off int) (blockSpan, bool) {
	if e == nil {
		return blockSpan{}, false
	}
	e.layoutIfNeeded()
	src := e.Source()
	var start, end int
	if b, ok := e.topBlockAt(off); ok {
		start, end = b.Start, b.End
	} else if l := e.leafAt(off); l != nil && !l.frontMatter {
		// Source no block holds — a link reference definition — is a block of
		// its own on the top level, as the link drop reads it.
		start, end = l.lineStart, e.topBlockEnd(l)
	} else {
		return blockSpan{}, false
	}
	start = max(0, min(start, len(src)))
	span := blockSpan{start: start, end: lineEndAt(src, max(start, min(end, len(src))))}
	span.cutStart, span.cutEnd = span.start, min(len(src), span.end+1)
	// One blank separator travels with the block: the one below it, so a move
	// leaves the same number of blank lines behind. At the end of the
	// document there is none below, and the one above is the separator.
	if span.cutEnd < len(src) && blankLineAt(src, span.cutEnd) {
		span.cutEnd = min(len(src), lineEndAt(src, span.cutEnd)+1)
	} else if span.cutEnd >= len(src) && span.cutStart > 0 {
		if above := lineStartAt(src, span.cutStart-1); above < span.cutStart && blankLineAt(src, above) {
			span.cutStart = above
		}
	}
	return span, true
}

// moveBlockTo moves the block starting at lineStart into place, as one step of
// undo, and leaves the caret at the moved block's new start. It reports
// whether the source changed: a place that is the block's own writes it back
// unchanged, and changes nothing.
func (e *Editor) moveBlockTo(lineStart int, place linkDropPlace) bool {
	span, ok := e.blockSpanAt(lineStart)
	if !ok || place.offset < 0 {
		return false
	}
	own := place.offset >= span.cutStart && place.offset <= span.cutEnd
	if own {
		return false
	}
	e.layoutIfNeeded()
	src := e.Source()
	text := place.before + src[span.start:span.end] + place.after
	caret := place.offset + len(place.before)
	e.dropPhantom()
	e.breakCoalescing()
	e.begin(stepEdit)
	// A move is a cut and a write, and each moves the other's offsets: the
	// later one goes first, so both keep the offsets the source had when they
	// were computed.
	if place.offset >= span.cutEnd {
		caret -= span.cutEnd - span.cutStart
		e.replace(place.offset, place.offset, text)
		e.replace(span.cutStart, span.cutEnd, "")
	} else {
		e.replace(span.cutStart, span.cutEnd, "")
		e.replace(place.offset, place.offset, text)
	}
	e.commit(caret, caret)
	e.breakCoalescing()
	e.invalidate()
	return e.Source() != src
}

// linkDropPlace is where a dropped link lands. block says the link is a block
// of its own, written between before and after at offset; otherwise it is
// written inline into a table cell and both separators are empty. atStart says
// the block comes before the first block of the document, rather than after
// the one under the pointer.
type linkDropPlace struct {
	offset        int
	before, after string
	block         bool
	atStart       bool
}

// CellInsertion reports where a link dropped at point would land: the caret
// offset inside the table cell under it. ok is false when the point is not in
// a cell's text — a drop on a table's pipes or its delimiter row is a drop on
// its structure, not on a cell.
//
// The cell is a byte range of the document source, so writing inside it is an
// ordinary text edit that the ordinary parse picks up.
func (e *Editor) CellInsertion(point ui.Point) (offset int, ok bool) {
	if e == nil {
		return 0, false
	}
	offset = e.hitTest(point.X, point.Y)
	return offset, e.OffsetInCell(offset)
}

// OffsetInCell reports whether a source offset sits inside the text of a table
// cell. The pipes and the delimiter row are the table's structure: a link
// written there would land between two cells rather than in one.
func (e *Editor) OffsetInCell(offset int) bool {
	if e == nil {
		return false
	}
	for _, t := range e.leaves {
		if t.kind != kTable || t.tab == nil {
			continue
		}
		for _, row := range t.tab.rows {
			for _, cell := range row {
				if offset >= cell.start && offset <= cell.end {
					return true
				}
			}
		}
	}
	return false
}

// linkDropPlaceAt reports where a link dropped at point lands, and whether it
// can land at all. It is the drop's one rule: a table cell takes the link
// inline, and every other safe place takes it as a block of its own right
// after the top-level block under the pointer.
//
// A line inside a list or a quotation belongs to that container, so the link
// goes after the container whole rather than splitting it in two. A fence of
// code or math, a block of HTML and the frontmatter are read as the exact
// lines they are written as: a block put at one of their lines would change
// what they mean, so those refuse the drop, as does a table's structure
// outside a cell.
func (e *Editor) linkDropPlaceAt(point ui.Point) (linkDropPlace, bool) {
	if e == nil {
		return linkDropPlace{}, false
	}
	e.layoutIfNeeded()
	if offset, ok := e.CellInsertion(point); ok {
		return linkDropPlace{offset: offset}, true
	}
	l := e.leafAtPoint(point.Y)
	if l == nil {
		return linkDropPlace{}, false
	}
	switch l.kind {
	case kTable, kCode, kMath, kHTML:
		return linkDropPlace{}, false
	}
	if l.frontMatter {
		return linkDropPlace{}, false
	}
	if l.isLine() {
		// A line owns no block: the link goes after the block before it, or
		// before the first block when the line is at the top. A line inside
		// a container is still inside the container's block.
		if b, ok := e.topBlockAt(l.start); ok {
			if openVerbatim(b) {
				return linkDropPlace{}, false
			}
			return e.linkPlaceAfter(b.End), true
		}
		if prev := e.blockLeafBefore(l.start); prev != nil {
			// A fence or a block of HTML without its closing line runs to the
			// end of the source: the line after its last one is still inside
			// it, and a block written there would be part of it.
			if b, ok := e.topBlockAt(prev.lineStart); ok && openVerbatim(b) {
				return linkDropPlace{}, false
			}
			return e.linkPlaceAfter(e.topBlockEnd(prev)), true
		}
		return e.linkPlaceAtStart(), true
	}
	// A line of text takes the link where the pointer is: a link inside a
	// paragraph, a heading or a list item is ordinary Markdown, and the caret
	// says exactly which character it follows. What lies left of the text is
	// the block's gutter, where a drop means the whole block, so it keeps the
	// block rule.
	if start, ok := e.caretRect(l.start); ok && point.X >= start.X {
		return linkDropPlace{offset: e.hitTest(point.X, point.Y)}, true
	}
	// Source no block holds — a link reference definition — is a block of
	// its own on the top level of the document.
	return e.linkPlaceAfter(e.topBlockEnd(l)), true
}

// eachTopBlock visits the document's top-level blocks in order, until visit
// returns false. A block's Next skips the lines it holds, so the lines of a
// list or a quotation are one visit and not one block each.
func (e *Editor) eachTopBlock(visit func(syntax.IncrementalBlock) bool) {
	if e == nil || e.p == nil {
		return
	}
	p := e.p.Parser()
	if p == nil {
		return
	}
	for i := 1; i < p.Len(); {
		b := p.Block(i)
		if !visit(b) {
			return
		}
		if b.Next <= i {
			return
		}
		i = b.Next
	}
}

// topBlockAt returns the top-level block holding off, from the parse: the
// block whose source span contains it. Source no block holds, as a blank line
// or a link reference definition, has none.
func (e *Editor) topBlockAt(off int) (syntax.IncrementalBlock, bool) {
	var found syntax.IncrementalBlock
	ok := false
	e.eachTopBlock(func(b syntax.IncrementalBlock) bool {
		if off >= b.Start && off <= b.End {
			found, ok = b, true
			return false
		}
		return true
	})
	return found, ok
}

// openVerbatim reports whether b is a verbatim block still open at the end of
// the source: a code fence, a block of math or HTML without its closing line
// runs on, so every line after it is still part of it.
func openVerbatim(b syntax.IncrementalBlock) bool {
	if !b.Open {
		return false
	}
	switch b.Kind {
	case syntax.IncrementalCodeBlock, syntax.IncrementalMathBlock, syntax.IncrementalHTMLBlock:
		return true
	}
	return false
}

// topBlockEnd returns where the top-level block holding l ends: the end of its
// last line, which is the whole list or quotation around a leaf, or the raw
// lines no block holds.
func (e *Editor) topBlockEnd(l *leaf) int {
	if b, ok := e.topBlockAt(l.lineStart); ok {
		return b.End
	}
	return lineEndAt(e.Source(), l.end)
}

// blockLeafBefore returns the last block leaf above off: the block a blank
// line at off follows.
func (e *Editor) blockLeafBefore(off int) *leaf {
	var before *leaf
	for _, l := range e.leaves {
		if l.lineStart >= off {
			break
		}
		if !l.isLine() && !e.foldHidden(l) {
			before = l
		}
	}
	return before
}

// linkPlaceAfter is the block after the line ending at offset. Two breaks open
// the block; a third keeps the block coming next from reading as the link's
// continuation when it starts on the very next line.
func (e *Editor) linkPlaceAfter(offset int) linkDropPlace {
	src := e.Source()
	offset = max(0, min(offset, len(src)))
	end := lineEndAt(src, offset)
	after := ""
	if end+1 < len(src) && src[end] == '\n' && !blankLineAt(src, end+1) {
		after = "\n"
	}
	return linkDropPlace{offset: end, before: "\n\n", after: after, block: true}
}

// linkPlaceAtStart is the block before the first block of the document: a
// blank line at the top has no block above it to follow.
func (e *Editor) linkPlaceAtStart() linkDropPlace {
	at := 0
	for _, l := range e.leaves {
		if !l.isLine() {
			at = l.lineStart
			break
		}
	}
	if at == 0 {
		// Nothing but lines: the link is the first line, and there is no
		// block below for it to run into.
		return linkDropPlace{offset: 0, block: true, atStart: true}
	}
	return linkDropPlace{offset: at, after: "\n\n", block: true, atStart: true}
}

// blankLineAt reports whether the line at off holds only whitespace, which
// Markdown reads as an empty line.
func blankLineAt(src string, off int) bool {
	if off < 0 || off >= len(src) {
		return true
	}
	return strings.TrimSpace(src[off:lineEndAt(src, off)]) == ""
}

// insertLink writes a dropped link at place, as one undoable edit, and leaves
// the caret after the link. The place already decided that writing there is
// safe — a cell's text, or a character boundary of a line of text — so this
// only writes what linkfmt formatted.
func (e *Editor) insertLink(place linkDropPlace, link string) bool {
	if e == nil || link == "" || place.offset < 0 {
		return false
	}
	caret := place.offset + len(place.before) + len(link)
	return e.writeAt(place.offset, place.before+link+place.after, caret)
}

// writeAt replaces the empty range at offset with text and puts the caret at
// caret, as one step the user takes back with one undo.
func (e *Editor) writeAt(offset int, text string, caret int) bool {
	e.layoutIfNeeded()
	before := e.Source()
	if offset < 0 || offset > len(before) {
		return false
	}
	e.setCaret(offset, false)
	e.begin(stepEdit)
	e.replace(offset, offset, text)
	e.commit(offset+len(text), offset+len(text))
	// A hidden closing delimiter — a link's ]] — is no stop of the display,
	// so the commit's normalization pulls the caret back inside the link.
	// Put it after what was written, where typing continues the line.
	if e.Caret() != caret {
		e.setCaret(caret, false)
	}
	return e.Source() != before
}
