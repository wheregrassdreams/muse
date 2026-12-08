package editor

import (
	"strings"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/markdown/syntax"
	"github.com/wheregrassdreams/muse-editor/text/layout"

	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/blockcaps"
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
			if m.Item(item.Label).Chosen() && e.opts.OnLink != nil {
				e.opts.OnLink(e.linkAt(e.Caret()))
			}
		case blockcaps.MenuItemCopy, blockcaps.MenuItemCopyMarkdown, blockcaps.MenuItemCopyPlainText:
			if m.Item(item.Label).Chosen() {
				e.copyBlockFlavour(caps, item.ID)
			}
		case blockcaps.MenuItemToggleExpand:
			if m.Item(item.Label).Checked(item.Checked).Chosen() {
				e.toggleSource(l)
			}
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
