package editor

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/blockcaps"
)

// capabilityValue reports whether the typed accessor agrees with the bitmask.
// A declared name with no value would answer Has but not the accessor, and
// that mismatch is the bug this file exists to catch.
func capabilityValue(c blockcaps.Capabilities, n blockcaps.Name) bool {
	switch n {
	case blockcaps.CapDraggable:
		_, ok := c.Draggable()
		return ok
	case blockcaps.CapSelectable:
		_, ok := c.Selectable()
		return ok
	case blockcaps.CapExpandable:
		_, ok := c.Expandable()
		return ok
	case blockcaps.CapHoverCard:
		_, ok := c.HoverCard()
		return ok
	case blockcaps.CapCaretHost:
		_, ok := c.CaretHost()
		return ok
	case blockcaps.CapCopySource:
		_, ok := c.CopySource()
		return ok
	case blockcaps.CapSourceView:
		_, ok := c.SourceView()
		return ok
	case blockcaps.CapClickable:
		_, ok := c.Clickable()
		return ok
	}
	return false
}

// firstBlockCaps is the capabilities of the document's first real block.
func firstBlockCaps(t *testing.T, src string) blockcaps.Capabilities {
	t.Helper()
	h := newHarness(t, src)
	for _, l := range h.e.leaves {
		if l.kind == kBlank || l.kind == kPhantom {
			continue
		}
		return h.e.blockCaps(l)
	}
	t.Fatal("no real block in the document")
	return blockcaps.Capabilities{}
}

func TestBlockCapabilityTable(t *testing.T) {
	cases := []struct {
		name    string
		src     string
		present []blockcaps.Name
		absent  []blockcaps.Name
	}{
		{
			name:    "paragraph",
			src:     "plain words",
			present: []blockcaps.Name{blockcaps.CapSelectable, blockcaps.CapCopySource, blockcaps.CapSourceView, blockcaps.CapHoverCard, blockcaps.CapClickable},
			absent:  []blockcaps.Name{blockcaps.CapDraggable, blockcaps.CapExpandable, blockcaps.CapCaretHost},
		},
		{
			name:    "heading",
			src:     "# Title",
			present: []blockcaps.Name{blockcaps.CapSelectable, blockcaps.CapCopySource, blockcaps.CapSourceView, blockcaps.CapHoverCard, blockcaps.CapClickable},
			absent:  []blockcaps.Name{blockcaps.CapDraggable, blockcaps.CapExpandable, blockcaps.CapCaretHost},
		},
		{
			name:    "image",
			src:     "![](a.png)",
			present: []blockcaps.Name{blockcaps.CapDraggable, blockcaps.CapSelectable, blockcaps.CapExpandable, blockcaps.CapCaretHost, blockcaps.CapCopySource, blockcaps.CapClickable},
			absent:  []blockcaps.Name{blockcaps.CapSourceView, blockcaps.CapHoverCard},
		},
		{
			name:    "table",
			src:     "| a | b |\n| --- | --- |\n| 1 | 2 |",
			present: []blockcaps.Name{blockcaps.CapDraggable, blockcaps.CapSelectable, blockcaps.CapExpandable, blockcaps.CapCopySource, blockcaps.CapSourceView},
			absent:  []blockcaps.Name{blockcaps.CapHoverCard, blockcaps.CapClickable, blockcaps.CapCaretHost},
		},
		{
			name:    "code fence",
			src:     "```go\nx := 1\n```",
			present: []blockcaps.Name{blockcaps.CapDraggable, blockcaps.CapSelectable, blockcaps.CapExpandable, blockcaps.CapCopySource, blockcaps.CapSourceView},
			absent:  []blockcaps.Name{blockcaps.CapHoverCard, blockcaps.CapCaretHost, blockcaps.CapClickable},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			caps := firstBlockCaps(t, tc.src)
			for _, n := range tc.present {
				if !caps.Has(n) {
					t.Fatalf("%s does not declare %s; declared=%b", tc.name, n, caps.Names())
				}
				if !capabilityValue(caps, n) {
					t.Fatalf("%s declares %s but attaches no value", tc.name, n)
				}
			}
			for _, n := range tc.absent {
				if caps.Has(n) {
					t.Fatalf("%s declares %s, which it does not implement", tc.name, n)
				}
				if capabilityValue(caps, n) {
					t.Fatalf("%s answers %s though it does not declare it", tc.name, n)
				}
			}
			if caps.Len() != len(tc.present) {
				t.Fatalf("%s declares %d capabilities, want %d", tc.name, caps.Len(), len(tc.present))
			}
		})
	}
}

// TestParagraphHostsLinkAndMathCards is the "link" and "inline-maths" row of
// the registry: both are constructs inside a paragraph, and both are the same
// HoverCard mechanism with a different trigger.
func TestParagraphHostsLinkAndMathCards(t *testing.T) {
	caps := firstBlockCaps(t, "see [[Target]] and $x^2$")
	card, ok := caps.HoverCard()
	if !ok {
		t.Fatal("a paragraph hosts no cards")
	}
	note, ok := card.CardFor(blockcaps.TargetNoteLink, blockcaps.Range{Start: 4, End: 14})
	if !ok || note.Kind != blockcaps.CardNote || note.Trigger != blockcaps.TriggerHover {
		t.Fatalf("note card = %+v, %v", note, ok)
	}
	if !note.Trigger.Holds(blockcaps.Triggers{Hover: true}) || note.Trigger.Holds(blockcaps.Triggers{CaretInside: true}) {
		t.Fatal("the note card did not follow the pointer")
	}
	formula, ok := card.CardFor(blockcaps.TargetMath, blockcaps.Range{Start: 19, End: 24})
	if !ok || formula.Kind != blockcaps.CardMath || formula.Trigger != blockcaps.TriggerCaretInside {
		t.Fatalf("maths card = %+v, %v", formula, ok)
	}
	if formula.Trigger.Holds(blockcaps.Triggers{Hover: true}) || !formula.Trigger.Holds(blockcaps.Triggers{CaretInside: true}) {
		t.Fatal("the maths card did not follow the caret")
	}
	if _, ok := card.CardFor(blockcaps.TargetImage, blockcaps.Range{}); ok {
		t.Fatal("a paragraph answered an image card it never declared")
	}
	// The rule belongs to the construct, not the block: a range that holds
	// plain text is not a note-link card even though the paragraph hosts one.
	if _, ok := card.CardFor(blockcaps.TargetNoteLink, blockcaps.Range{Start: 0, End: 3}); ok {
		t.Fatal("a plain-text range answered as a note-link card")
	}
}

// TestImageExpandsOnlyWhenItsOwnLinesOpen: the image's policy is the caret,
// and "the caret" means the block's entered lines, not a press at its edge.
func TestImageExpandsOnlyWhenItsOwnLinesOpen(t *testing.T) {
	h := newHarness(t, "![](a.png)")
	var picture *leaf
	for _, l := range h.e.leaves {
		if h.e.pictureBlock(l) {
			picture = l
			break
		}
	}
	if picture == nil {
		t.Fatal("the document has no picture block")
	}
	x, ok := h.e.blockCaps(picture).Expandable()
	if !ok {
		t.Fatal("the picture declares no expansion")
	}
	if x.ExpandPolicy() != blockcaps.ExpandOnCaretEnter {
		t.Fatalf("picture policy = %s, want caret-enter", x.ExpandPolicy())
	}
	if x.ExpandState() != blockcaps.ExpandCollapsed || h.e.slotOverflow(picture) != SlotWrap {
		t.Fatal("a resting picture started expanded")
	}
	// A selected picture is still not an entered one: a press selects.
	h.e.selectBlock(picture)
	if h.e.slotOverflow(picture) != SlotWrap {
		t.Fatal("selecting the picture opened its Markdown line")
	}

	h.e.enterPicture(picture, enteredForVim, time.Now())
	if x.ExpandState() != blockcaps.ExpandExpanded {
		t.Fatal("entering the picture did not expand it")
	}
	if h.e.slotOverflow(picture) != SlotScrollX {
		t.Fatal("the entered line did not ask its slot to scroll")
	}
	h.e.dismissPictureEntered(time.Now())
	if x.ExpandState() != blockcaps.ExpandCollapsed || h.e.slotOverflow(picture) != SlotWrap {
		t.Fatal("leaving the picture did not collapse it")
	}
}

// TestTableExpandsOnlyThroughItsControl: ExpandNever means no ambient trigger
// opens the source view; the control's ToggleExpand does.
func TestTableExpandsOnlyThroughItsControl(t *testing.T) {
	h := newHarness(t, "| a | b |\n| --- | --- |\n| 1 | 2 |")
	var table *leaf
	for _, l := range h.e.leaves {
		if l.kind == kTable {
			table = l
			break
		}
	}
	if table == nil {
		t.Fatal("the document has no table")
	}
	x, ok := h.e.blockCaps(table).Expandable()
	if !ok {
		t.Fatal("the table declares no expansion")
	}
	if x.ExpandPolicy() != blockcaps.ExpandManual {
		t.Fatalf("table policy = %s, want manual", x.ExpandPolicy())
	}
	ambient := blockcaps.Triggers{CaretInside: true, Hover: true, Selection: true, Modifier: true}
	if x.ExpandPolicy().Expanded(false, ambient) {
		t.Fatal("the table opened itself from ambient state")
	}
	if x.ExpandState() != blockcaps.ExpandCollapsed {
		t.Fatal("the table source started open")
	}
	if !x.ToggleExpand() || !h.e.sourceOpen(table) || !h.e.sourceTable {
		t.Fatal("the table's control did not open its source")
	}
	if x.ExpandState() != blockcaps.ExpandExpanded {
		t.Fatal("an open table source did not read as expanded")
	}
	if !x.ToggleExpand() || h.e.sourceOpen(table) {
		t.Fatal("the control did not close the table's source")
	}
}

// TestCopyWholeBlockAsksTheBlock: a selection exactly one block wide is the
// capability's decision, so the block answers the copy. The copy package owns
// the flavours: a table copies its TSV as plain text, a code fence its code
// without the fence, a picture its alt text, so plain is the block's own text
// rather than its source.
func TestCopyWholeBlockAsksTheBlock(t *testing.T) {
	cases := []struct {
		name, src   string
		plain, html string // html is a fragment; empty means the kind offers none
	}{
		{"paragraph", "hello world", "hello world", "<p>"},
		{"heading", "# Title", "# Title", "<h1>Title</h1>"},
		{"table", "| a | b |\n| --- | --- |\n| 1 | 2 |", "a\tb\n1\t2", "<th>a</th>"},
		{"code fence", "```go\nx := 1\n```", "x := 1", `<pre><code class="language-go">`},
		{"image", "![](a.png)", "a.png", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.src)
			var block *leaf
			for _, l := range h.e.leaves {
				if l.kind == kBlank || l.kind == kPhantom {
					continue
				}
				block = l
				break
			}
			if block == nil {
				t.Fatal("no block to select")
			}
			h.e.selectBlock(block)
			h.frame()
			if !h.e.Copy() {
				t.Fatal("copying the block copied nothing")
			}
			md, err := h.clip.Read(transfer.Markdown)
			if err != nil || string(md) != tc.src {
				t.Fatalf("Markdown = %q, err %v; want the block's source %q", md, err, tc.src)
			}
			plain, err := h.clip.Read(transfer.Text)
			if err != nil || string(plain) != tc.plain {
				t.Fatalf("plain text = %q, err %v; want %q", plain, err, tc.plain)
			}
			html, err := h.clip.Read(transfer.HTML)
			if tc.html == "" {
				if err == nil {
					t.Fatalf("HTML = %q; this block offers no HTML", html)
				}
				return
			}
			if err != nil || !strings.Contains(string(html), tc.html) {
				t.Fatalf("HTML = %q, err %v; want a rendering containing %q", html, err, tc.html)
			}
		})
	}
}

func TestCopyPartialSelectionKeepsTheSelectionPath(t *testing.T) {
	h := newHarness(t, "hello world")
	h.e.setSessionSelection(0, 5)
	h.frame()
	if !h.e.Copy() {
		t.Fatal("partial copy did nothing")
	}
	md, err := h.clip.Read(transfer.Markdown)
	if err != nil || string(md) != "hello" {
		t.Fatalf("partial Markdown = %q, err %v; want hello", md, err)
	}
}

func TestClickActionForPictureLinkAndText(t *testing.T) {
	h := newHarness(t, "plain [[Target]] text")
	if got := h.e.clickActionAt(0); got != blockcaps.ClickDefault {
		t.Fatalf("plain text clicked as %s, want default", got)
	}
	link := strings.Index(h.e.Source(), "Target") + 2
	if got := h.e.clickActionAt(link); got != blockcaps.ClickOpen {
		t.Fatalf("wiki link clicked as %s, want open", got)
	}

	picture := newHarness(t, "![](a.png)")
	if got := picture.e.clickActionAt(0); got != blockcaps.ClickSelect {
		t.Fatalf("picture clicked as %s, want select", got)
	}
}

func TestWikiHoverAsksTheBlocksCardRule(t *testing.T) {
	h := newHarness(t, "before [[Target]] after")
	off := strings.Index(h.e.Source(), "Target") + 2
	link, ok := h.e.linkRangeAt(off)
	if !ok {
		t.Fatal("no link range at the target")
	}
	spec, ok := h.e.hoverCardFor(link, blockcaps.TargetNoteLink)
	if !ok || spec.Trigger != blockcaps.TriggerHover || spec.Kind != blockcaps.CardNote {
		t.Fatalf("hover card = %+v, %v", spec, ok)
	}
	if spec.Source.Start != link.Start || spec.Source.End != link.End {
		t.Fatalf("card source = %+v, want the link range %+v", spec.Source, link)
	}
}

// TestExpandedLayoutKeepsRowsAndCodeApart: the table source and the picture's
// line keep their width; a code fence's source still wraps. The policy says
// when a block is expanded, the layout says what the expanded form is.
func TestExpandedLayoutKeepsRowsAndCodeApart(t *testing.T) {
	image := newHarness(t, "![](a.png)")
	if x, ok := firstExpandable(t, image); !ok || x.ExpandLayout() != blockcaps.ExpandKeepLines {
		t.Fatalf("picture layout = %v, %v; want keep-lines", x, ok)
	}
	table := newHarness(t, "| a | b |\n| --- | --- |\n| 1 | 2 |")
	x, ok := firstExpandable(t, table)
	if !ok || x.ExpandLayout() != blockcaps.ExpandKeepLines {
		t.Fatalf("table layout = %v, %v; want keep-lines", x, ok)
	}
	code := newHarness(t, "```go\nx := 1\n```")
	x, ok = firstExpandable(t, code)
	if !ok || x.ExpandLayout() != blockcaps.ExpandWrap {
		t.Fatalf("code layout = %v, %v; want wrap", x, ok)
	}
}

// TestCodeSourceViewKeepsWrapping pins the behaviour the layout enum protects:
// opening a code fence's source must not turn its slot into a scrolling row.
func TestCodeSourceViewKeepsWrapping(t *testing.T) {
	h := newHarness(t, "```go\nx := 1\n```")
	var code *leaf
	for _, l := range h.e.leaves {
		if l.kind == kCode {
			code = l
			break
		}
	}
	if code == nil {
		t.Fatal("the document has no code fence")
	}
	if h.e.slotOverflow(code) != SlotWrap {
		t.Fatal("a closed code fence did not wrap")
	}
	h.e.toggleSource(code)
	if !h.e.sourceOpen(code) {
		t.Fatal("the code fence's control did not show its source")
	}
	h.frame()
	if h.e.slotOverflow(code) != SlotWrap {
		t.Fatal("the code fence's source started scrolling instead of wrapping")
	}
}

func firstExpandable(t *testing.T, h *harness) (blockcaps.Expandable, bool) {
	t.Helper()
	for _, l := range h.e.leaves {
		if l.kind == kBlank || l.kind == kPhantom {
			continue
		}
		return h.e.blockCaps(l).Expandable()
	}
	t.Fatal("no real block in the document")
	return nil, false
}

// registerCapabilities is what the surface does when it builds a pane: it
// hands the editor's own lookup back through the registered port. A test that
// exercises the chrome calls it, because the nil provider is the fallback.
func registerCapabilities(h *harness) {
	opts := h.e.Options()
	opts.Capabilities = h.e.CapabilitiesProvider()
	h.e.SetOptions(opts)
}

// openBlockMenu right-clicks the middle of a laid-out block and returns the
// labels its context menu shows.
func openBlockMenu(t *testing.T, h *harness, l *leaf) []string {
	t.Helper()
	h.frame()
	h.tt.RightClickAt(l.x+l.w/2, l.y+l.h/2)
	h.frame()
	return h.tt.Menu()
}

// TestBlockMenuItemsFollowCapabilities is the MenuSource contract: the same
// generator, three blocks, exactly the items their capabilities allow.
func TestBlockMenuItemsFollowCapabilities(t *testing.T) {
	ids := func(items []blockcaps.MenuItem) []string {
		out := make([]string, len(items))
		for i, item := range items {
			if item.Label == "" {
				t.Fatalf("item %d has no label", i)
			}
			out[i] = item.ID
		}
		return out
	}
	equal := func(t *testing.T, got []blockcaps.MenuItem, want ...string) {
		t.Helper()
		if strings.Join(ids(got), ",") != strings.Join(want, ",") {
			t.Fatalf("menu = %v, want %v", ids(got), want)
		}
	}
	// Every block's CopySource offers text, Markdown and HTML, so the whole
	// copy group is the shape the menu takes today.
	copyGroup := []string{blockcaps.MenuItemCopy, blockcaps.MenuItemCopyMarkdown, blockcaps.MenuItemCopyPlainText}

	paragraph := newHarness(t, "plain words")
	registerCapabilities(paragraph)
	equal(t, paragraph.e.blockMenuItems(paragraph.e.leaves[0]), copyGroup...)

	image := newHarness(t, "![](a.png)")
	registerCapabilities(image)
	var picture *leaf
	for _, l := range image.e.leaves {
		if image.e.pictureBlock(l) {
			picture = l
		}
	}
	items := image.e.blockMenuItems(picture)
	equal(t, items, append(copyGroup, blockcaps.MenuItemToggleExpand)...)
	last := items[len(items)-1]
	if last.Checked {
		t.Fatal("a resting picture's source item started checked")
	}
	image.e.enterPicture(picture, enteredForVim, time.Now())
	items = image.e.blockMenuItems(picture)
	if !items[len(items)-1].Checked {
		t.Fatal("an entered picture's source item was not checked")
	}

	table := newHarness(t, "| a | b |\n| --- | --- |\n| 1 | 2 |")
	registerCapabilities(table)
	var grid *leaf
	for _, l := range table.e.leaves {
		if l.kind == kTable {
			grid = l
		}
	}
	equal(t, table.e.blockMenuItems(grid), append(copyGroup, blockcaps.MenuItemToggleExpand)...)

	link := newHarness(t, "see [[Target]] now")
	registerCapabilities(link)
	link.caretAt(strings.Index(link.e.Source(), "Target") + 2)
	equal(t, link.e.blockMenuItems(link.e.leaves[0]), append([]string{blockcaps.MenuItemOpen}, copyGroup...)...)
}

// TestSourceMenuItemCheckedWhenTableSourceOpens pins the manual policy's
// state: the entered picture proves caret-entry, this proves the table's own
// control, whose item reads as the source toggle rather than a verb.
func TestSourceMenuItemCheckedWhenTableSourceOpens(t *testing.T) {
	h := newHarness(t, "| a | b |\n| --- | --- |\n| 1 | 2 |")
	registerCapabilities(h)
	var grid *leaf
	for _, l := range h.e.leaves {
		if l.kind == kTable {
			grid = l
		}
	}
	if grid == nil {
		t.Fatal("the document has no table")
	}
	// An open table is a block of raw lines, not the grid, so the item is
	// asked of whichever leaf starts the block now.
	sourceItem := func() blockcaps.MenuItem {
		var block *leaf
		for _, l := range h.e.leaves {
			if l.lineStart == grid.lineStart {
				block = l
			}
		}
		if block == nil {
			t.Fatal("the table's block disappeared")
		}
		items := h.e.blockMenuItems(block)
		if len(items) == 0 {
			t.Fatalf("the table's block answered no items; kind=%v", block.kind)
		}
		return items[len(items)-1]
	}
	if item := sourceItem(); item.ID != blockcaps.MenuItemToggleExpand || item.Checked {
		t.Fatalf("a closed table's source item = %+v, want unchecked", item)
	} else if item.Label != i18n.EditorSourceAction() {
		t.Fatalf("the closed table's source item is labelled %q, want the source toggle", item.Label)
	}
	h.e.toggleSource(grid)
	h.frame()
	if item := sourceItem(); item.ID != blockcaps.MenuItemToggleExpand || !item.Checked {
		t.Fatalf("an open table's source item = %+v, want checked", item)
	} else if item.Label != i18n.CommonCollapse() {
		t.Fatalf("the open table's source item is labelled %q, want the collapse side of the toggle", item.Label)
	}
	h.e.toggleSource(grid)
	h.frame()
	if item := sourceItem(); item.Checked {
		t.Fatalf("a closed table's source item = %+v, want unchecked", item)
	}
}

// TestBlockMenuAsksTheRegisteredProvider is the provider's proof: the menu is
// built from what the registered lookup answers, and a surface that registers
// none keeps the editor's default items. Removing the registration must be
// observable from the menu alone, which is why this drives a real right-click.
// labelCount is how many menu items read exactly label: two identical words
// mean two different actions, which is the bug this file guards against.
func labelCount(menu []string, label string) int {
	n := 0
	for _, item := range menu {
		if item == label {
			n++
		}
	}
	return n
}

func TestBlockMenuAsksTheRegisteredProvider(t *testing.T) {
	h := newHarness(t, "| a | b |\n| --- | --- |\n| 1 | 2 |")
	var grid *leaf
	for _, l := range h.e.leaves {
		if l.kind == kTable {
			grid = l
		}
	}
	if grid == nil {
		t.Fatal("the document has no table")
	}

	// No provider: the menu is the editor's default one, and none of the
	// capability-derived items exist. The generic menu owns the two narrowed
	// copy words, so the proof is their count and the words only a block item
	// carries.
	menu := openBlockMenu(t, h, grid)
	if !slices.Contains(menu, i18n.CommonCopyAction()) {
		t.Fatalf("the default menu lost its generic Copy: %v", menu)
	}
	for _, label := range []string{
		i18n.EditorCopyBlockAction(), i18n.EditorSourceAction(),
	} {
		if slices.Contains(menu, label) {
			t.Fatalf("without a provider the menu showed %q: %v", label, menu)
		}
	}
	for _, label := range []string{
		i18n.EditorCopyAsMarkdown(), i18n.EditorCopyAsPlainText(),
	} {
		if got := labelCount(menu, label); got != 1 {
			t.Fatalf("without a provider %q appeared %d times: %v", label, got, menu)
		}
	}

	// The surface registers the editor's lookup; the same menu now asks the
	// provider and shows the block's own items.
	registerCapabilities(h)
	menu = openBlockMenu(t, h, grid)
	for _, label := range []string{
		i18n.EditorCopyBlockAction(), i18n.EditorCopyAsMarkdown(),
		i18n.EditorCopyAsPlainText(), i18n.EditorSourceAction(),
	} {
		if !slices.Contains(menu, label) {
			t.Fatalf("the registered provider did not reach the menu: %v", menu)
		}
	}
}

// TestBlockMenuCopyWritesTheFlavourTheItemNames proves the copy items do what
// their labels say, from the menu the person actually opens.
func TestBlockMenuCopyWritesTheFlavourTheItemNames(t *testing.T) {
	h := newHarness(t, "| a | b |\n| --- | --- |\n| 1 | 2 |")
	registerCapabilities(h)
	var grid *leaf
	for _, l := range h.e.leaves {
		if l.kind == kTable {
			grid = l
		}
	}
	openBlockMenu(t, h, grid)
	if err := h.tt.ChooseMenuItem(i18n.EditorCopyAsPlainText()); err != nil {
		t.Fatalf("choose the plain-text copy: %v", err)
	}
	data, err := h.clip.Read(transfer.Text)
	if err != nil || string(data) != h.e.Source() {
		t.Fatalf("plain-text copy = %q, err %v; want the table's source", data, err)
	}
	if _, err := h.clip.Read(transfer.HTML); err == nil {
		t.Fatal("the plain-text item also put HTML on the clipboard")
	}

	openBlockMenu(t, h, grid)
	if err := h.tt.ChooseMenuItem(i18n.EditorCopyBlockAction()); err != nil {
		t.Fatalf("choose the block copy: %v", err)
	}
	if _, err := h.clip.Read(transfer.HTML); err != nil {
		t.Fatalf("the unqualified copy wrote no HTML: %v", err)
	}
}

func TestCapabilitiesProviderAnswersBySourceRange(t *testing.T) {
	h := newHarness(t, "| a | b |\n| --- | --- |\n| 1 | 2 |")
	var grid *leaf
	for _, l := range h.e.leaves {
		if l.kind == kTable {
			grid = l
		}
	}
	if grid == nil {
		t.Fatal("the document has no table")
	}
	provider := h.e.CapabilitiesProvider()
	source := capSourceRange(h.e, grid)
	caps := provider(blockcaps.Target{Kind: blockKindTable, Source: source})
	if _, ok := caps.CopySource(); !ok {
		t.Fatalf("the provider did not find the table's copy capability: %b", caps.Names())
	}
	if caps := provider(blockcaps.Target{Kind: blockKindParagraph, Source: source}); caps.Len() != 0 {
		t.Fatalf("a wrong kind claim returned %b, want nothing", caps.Names())
	}
	if caps := provider(blockcaps.Target{Kind: blockKindTable, Source: blockcaps.Range{Start: 9999, End: 10000}}); caps.Len() != 0 {
		t.Fatalf("an out-of-range target returned %b, want nothing", caps.Names())
	}
}
