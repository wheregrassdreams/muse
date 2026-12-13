package editor

import (
	"fmt"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/markdown/diagrams"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/editor/blockcaps"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/actionbutton"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/blockactions"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// checkBlockAction pins the one rank and the one anchor every block action
// wears: a 24 DIP square (a text chip is 24 high) whose top-right corner is the
// block's own top-right inset 8, with a name, a tooltip and a Tab stop.
func checkBlockAction(t *testing.T, h *harness, label string, docBox ui.Rect) ui.Rect {
	t.Helper()
	box := ui.Rect{
		X: h.e.elemRect.X + docBox.X,
		Y: h.e.elemRect.Y - h.e.scroll.Y() + docBox.Y,
		W: docBox.W, H: docBox.H,
	}
	r, ok := h.tt.Find(label)
	if !ok {
		t.Fatalf("%s: the action is missing; labels=%v", label, h.tt.Texts())
	}
	if r.H != actionbutton.DefaultSize {
		t.Fatalf("%s: height = %v, want the rank's %v", label, r.H, actionbutton.DefaultSize)
	}
	if r.X+r.W != box.X+box.W-blockactions.DefaultPadding || r.Y != box.Y+blockactions.DefaultPadding {
		t.Fatalf("%s: action = %+v, want the block's top-right inset %v (block %+v)",
			label, r, blockactions.DefaultPadding, box)
	}
	info, ok := accessNamed(h.tt, label)
	if !ok {
		t.Fatalf("%s: no accessible name", label)
	}
	if !info.Focusable {
		t.Fatalf("%s: not a Tab stop", label)
	}
	if info.Description != label {
		t.Fatalf("%s: tooltip = %q, want the name", label, info.Description)
	}
	if info.Role != ui.RoleButton {
		t.Fatalf("%s: role = %v, want a button", label, info.Role)
	}
	return r
}

func TestEveryBlockActionIsOneRank(t *testing.T) {
	t.Run("table", func(t *testing.T) {
		h := newHarness(t, "before\n\n| a | b |\n| --- | --- |\n| 1 | 2 |\n")
		h.caretAt(len(h.e.Source()))
		var tbl *leaf
		for _, l := range h.e.leaves {
			if l.kind == kTable {
				tbl = l
			}
		}
		h.tt.MoveTo(ui.Point{X: tbl.x + 40, Y: tbl.y + 20 - h.e.scroll.Y()})
		h.frame()
		checkBlockAction(t, h, i18n.EditorSourceAction(), h.e.tableSourceBounds(tbl))
	})
	t.Run("code", func(t *testing.T) {
		h := newHarness(t, "```go\nx := 1\n```\n")
		l := plainCodeLeaf(h)
		h.frame()
		checkBlockAction(t, h, "go · "+i18n.EditorSourceAction(), ui.Rect{X: l.x, Y: l.y, W: l.w, H: l.h})
	})
	t.Run("mermaid", func(t *testing.T) {
		h := newHarness(t, "```mermaid\ngraph TD\n A --> B\n```\n")
		l := mermaidLeaf(h)
		h.frame()
		checkBlockAction(t, h, "mermaid · "+i18n.EditorSourceAction(), ui.Rect{X: l.x, Y: l.y, W: l.w, H: l.h})
	})
	t.Run("math", func(t *testing.T) {
		h := newHarness(t, "before\n\n$$\nx^2 + 1\n$$\n")
		h.caretAt(len(h.e.Source()))
		l := mathLeaf(h)
		h.tt.MoveTo(ui.Point{X: l.x + 40, Y: l.y + l.h/2 - h.e.scroll.Y()})
		h.frame()
		checkBlockAction(t, h, i18n.EditorSourceAction(), ui.Rect{X: l.x, Y: l.y, W: l.w, H: l.h})
	})
	t.Run("image", func(t *testing.T) {
		h, hit := pictureHarness(t, "![flat](flat.png)", flatPicture(t, color.RGBA{R: 90, G: 120, B: 150, A: 255}))
		hoverPicture(h, hit)
		// The picture's first action is nearest the corner; its source sits
		// one step (24 + 4) to the left, both on the same row.
		preview := checkBlockAction(t, h, i18n.ImagePreviewTitle(), hit.box)
		source, ok := h.tt.Find(i18n.EditorSourceAction())
		if !ok {
			t.Fatalf("the picture's source action is missing; labels=%v", h.tt.Texts())
		}
		if source.X+source.W != preview.X-blockactions.Gap || source.Y != preview.Y {
			t.Fatalf("source action = %+v, want it one gap left of %+v", source, preview)
		}
	})
}

// TestBlockActionShots renders each block's action at two device pixels per
// DIP in both appearances: the table, the picture, the code fence, the Mermaid
// fence at rest and in source mode, and math. It is inert without TARN_SHOT_DIR.
func TestBlockActionShots(t *testing.T) {
	dir := os.Getenv("TARN_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_SHOT_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	save := func(t *testing.T, name string, img *image.RGBA) {
		t.Helper()
		out := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
		// A checker behind the page makes a transparent area a fact.
		for y := 0; y < out.Bounds().Dy(); y++ {
			for x := 0; x < out.Bounds().Dx(); x++ {
				c := color.RGBA{0x4a, 0x4a, 0x4a, 0xff}
				if ((x/16)+(y/16))%2 == 0 {
					c = color.RGBA{0x3e, 0x3e, 0x3e, 0xff}
				}
				out.SetRGBA(x, y, c)
			}
		}
		draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Over)
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, out); err != nil {
			t.Fatal(err)
		}
	}
	render := func(t *testing.T, name, src string, hover func(h *harness)) {
		t.Helper()
		for _, dark := range []bool{false, true} {
			appearance := "light"
			if dark {
				appearance = "dark"
			}
			h := newHarness(t, src)
			opts := h.e.Options()
			opts.OnDiagramPreview = func(string, diagrams.Result) {}
			h.e.SetOptions(opts)
			h.tt.SetScale(2)
			h.tt.SetDark(dark)
			h.caretAt(0)
			h.frame()
			h.frame()
			if hover != nil {
				hover(h)
				h.frame()
				h.frame()
			}
			save(t, name+"-"+appearance, h.tt.Image())
		}
	}

	render(t, "block-table", "Before the grid.\n\n| 甲 | 乙 | 丙 |\n| --- | --- | --- |\n| one | two | three |\n| four | five | six |\n\nAfter the grid.\n", func(h *harness) {
		var tbl *leaf
		for _, l := range h.e.leaves {
			if l.kind == kTable {
				tbl = l
			}
		}
		h.tt.MoveTo(ui.Point{X: tbl.x + 60, Y: tbl.y + 40 - h.e.scroll.Y()})
	})
	render(t, "block-code", "Before the fence.\n\n```go\nfunc add(a, b int) int {\n\treturn a + b\n}\n```\n\nAfter the fence.\n", nil)
	render(t, "block-mermaid-rest", "Before the diagram.\n\n```mermaid\ngraph LR\n  A[Start] --> B[Parse]\n  B --> C[Draw]\n```\n\nAfter the diagram.\n", nil)
	render(t, "block-mermaid-source", "Before the diagram.\n\n```mermaid\ngraph LR\n  A[Start] --> B[Parse]\n```\n\nAfter the diagram.\n", func(h *harness) {
		label := "mermaid · " + i18n.EditorSourceAction()
		if r, ok := h.tt.Find(label); ok {
			h.tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
			h.frame()
			h.frame()
		}
	})
	render(t, "block-math", "Before the formula.\n\n$$\n\\frac{a}{b} + \\sum_{i=1}^{n} i^2\n$$\n\nAfter the formula.\n", func(h *harness) {
		l := mathLeaf(h)
		h.tt.MoveTo(ui.Point{X: l.x + 60, Y: l.y + l.h/2 - h.e.scroll.Y()})
	})

	// The picture needs a decoded bitmap; a flat white photo is the worst
	// backdrop for the media plate, so it is the one the frame shows.
	for _, dark := range []bool{false, true} {
		appearance := "light"
		if dark {
			appearance = "dark"
		}
		h, hit := pictureHarness(t, "![white](flat.png)", flatPicture(t, color.RGBA{R: 255, G: 255, B: 255, A: 255}))
		h.tt.SetScale(2)
		h.tt.SetDark(dark)
		h.frame()
		hoverPicture(h, hit)
		h.frame()
		save(t, "block-image-"+appearance, h.tt.Image())
	}

}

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
	h.tt.RightClickAt(ui.Point{X: l.x + l.w/2, Y: l.y + l.h/2})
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

// theGrip is where the grip of the block starting at off belongs in the
// window, from the geometry the editor laid out: on the block's first line, and
// never below the middle of the block's box. It asks the editor rather than
// working the place out again, so a table's own offset — which keeps its grip
// clear of its row handles — is the geometry every test sees.
func theGrip(t *testing.T, e *Editor, off int) ui.Rect {
	t.Helper()
	l := e.leafAt(off)
	if l == nil {
		// A fence's own text begins below its first line, so the caret's leaf
		// is not the block's: the last leaf at or above names it.
		l = e.blockLeafAt(off)
	}
	if l == nil {
		t.Fatalf("no block at offset %d", off)
	}
	r, ok := e.blockGripRect(l)
	if !ok {
		t.Fatalf("the block at %d has no grip", off)
	}
	// elemRect is the text element's own window box, the scroll already
	// applied: the grip's document box rides it as it is.
	return ui.Rect{
		X: e.elemRect.X + r.X,
		Y: e.elemRect.Y + r.Y,
		W: r.W, H: r.H,
	}
}

// hoverBlock puts the pointer on the block starting at off and lets the frame
// that shows its grip build.
func hoverBlock(h *dropHarness, off int) ui.Rect {
	h.t.Helper()
	x, y := h.point(off)
	h.tt.MoveTo(ui.Point{X: x, Y: y})
	h.tt.Frame()
	return theGrip(h.t, h.e, off)
}

// gripShapes groups the pixels of box that differ from the page beside them
// into the shapes drawn on it: the grip's dots.
func gripShapes(img *image.RGBA, box ui.Rect) []ui.Rect {
	if box.W <= 0 || box.H <= 0 {
		return nil
	}
	back := img.RGBAAt(int(box.X)-3, int(box.Y)+1)
	inked := func(x, y int) bool {
		c := img.RGBAAt(x, y)
		return absInt(int(c.R)-int(back.R)) > 4 || absInt(int(c.G)-int(back.G)) > 4 || absInt(int(c.B)-int(back.B)) > 4
	}
	x0, y0 := int(box.X), int(box.Y)
	x1, y1 := int(box.X+box.W), int(box.Y+box.H)
	seen := make(map[[2]int]bool)
	var out []ui.Rect
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if seen[[2]int{x, y}] || !inked(x, y) {
				continue
			}
			minX, minY, maxX, maxY := x, y, x, y
			queue := [][2]int{{x, y}}
			seen[[2]int{x, y}] = true
			for len(queue) > 0 {
				p := queue[len(queue)-1]
				queue = queue[:len(queue)-1]
				minX, minY = min(minX, p[0]), min(minY, p[1])
				maxX, maxY = max(maxX, p[0]), max(maxY, p[1])
				for _, next := range [][2]int{{p[0] - 1, p[1]}, {p[0] + 1, p[1]}, {p[0], p[1] - 1}, {p[0], p[1] + 1}} {
					if next[0] < x0 || next[0] >= x1 || next[1] < y0 || next[1] >= y1 {
						continue
					}
					if !seen[next] && inked(next[0], next[1]) {
						seen[next] = true
						queue = append(queue, next)
					}
				}
			}
			out = append(out, ui.Rect{X: float32(minX), Y: float32(minY), W: float32(maxX - minX + 1), H: float32(maxY - minY + 1)})
		}
	}
	return out
}

// distinct returns how many different values of key the shapes have, rounded
// to whole DIPs so that subpixel anti-aliasing does not split a column.
func distinct(shapes []ui.Rect, key func(ui.Rect) float32) int {
	seen := map[int]bool{}
	for _, r := range shapes {
		seen[int(math.Round(float64(key(r))))] = true
	}
	return len(seen)
}

// pressGrip presses the grip of the block starting at off, and drags it to the
// window point x, y.
func pressGrip(h *dropHarness, box ui.Rect, x, y float32) {
	h.t.Helper()
	fromX, fromY := box.X+box.W/2, box.Y+box.H/2
	h.tt.Press(ui.Point{X: fromX, Y: fromY}, 0)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		h.tt.MoveTo(ui.Point{X: fromX + (x-fromX)*f, Y: fromY + (y-fromY)*f})
	}
	h.tt.Frame()
}

// The gutter shows a grip on the block under the pointer, and only there: six
// lucide dots, no plate, and nothing over a table or off the document.
func TestTheGutterGripMarksTheBlockUnderThePointer(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	second := len("first paragraph\n\n")

	// Nothing in the gutter before the pointer is on a block.
	if shapes := gripShapes(h.tt.Image(), theGrip(t, h.e, second)); len(shapes) != 0 {
		t.Fatalf("the gutter drew %d shapes without the pointer on a block: %+v", len(shapes), shapes)
	}

	box := hoverBlock(h, second)
	dots := gripShapes(h.tt.Image(), box)
	if len(dots) != 6 {
		t.Fatalf("the grip is %d shapes, want the six dots: %+v", len(dots), dots)
	}
	if cols, rows := distinct(dots, func(r ui.Rect) float32 { return r.X + r.W/2 }), distinct(dots, func(r ui.Rect) float32 { return r.Y + r.H/2 }); cols != 2 || rows != 3 {
		t.Fatalf("the dots form %d columns by %d rows, want 2 by 3: %+v", cols, rows, dots)
	}
	for _, dot := range dots {
		// A dot of lucide's grip at the block's scale: about 4 DIP of ink,
		// still a dot rather than a glyph.
		if dot.W > 6 || dot.H > 6 {
			t.Fatalf("a dot is %vx%v DIP, want a dot and not a glyph", dot.W, dot.H)
		}
	}

	// On the handle itself the dots deepen, and the pointer says the press
	// there is a drag. No plate is drawn: the ink alone marks the handle.
	h.tt.MoveTo(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
	h.tt.Frame()
	if shapes := gripShapes(h.tt.Image(), box); len(shapes) != 6 {
		t.Fatalf("the handle made %d shapes, want the six dots: %+v", len(shapes), shapes)
	}
	if got := h.tt.Cursor(); got != style.CursorGrab {
		t.Fatalf("the pointer over the handle is %v, want the grab cursor", got)
	}

	// A press without a move takes the block whole, and the caret stays out of
	// the text it selected.
	h.tt.ClickAt(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
	h.tt.Frame()
	if a, z := h.e.selection(); a != second || z != len(strings.TrimRight(proseDoc, "\n")) {
		t.Fatalf("the handle's click selected %d..%d, want the second block %d..%d", a, z, second, len(strings.TrimRight(proseDoc, "\n")))
	}

	// A press on the text is still a caret.
	x, y := h.point(second + 3)
	h.tt.ClickAt(ui.Point{X: x, Y: y})
	h.tt.Frame()
	if got := h.e.Caret(); got != second+3 {
		t.Fatalf("a press on the text put the caret at %d, want %d", got, second+3)
	}

	// Off the document there is no handle: the row above the editor is not one.
	h.tt.MoveTo(ui.Point{X: box.X + 20, Y: 8})
	h.tt.Frame()
	if shapes := gripShapes(h.tt.Image(), box); len(shapes) != 0 {
		t.Fatalf("the grip outlived the pointer leaving the document: %+v", shapes)
	}

	// A table keeps the grip too: its own handles are inside it, on its
	// edges, and the grip stands out in the gutter, beyond them.
	table := newDropHarness(t, tableDoc, Options{FontSize: 16})
	x, y = table.point(cellEnd)
	table.tt.MoveTo(ui.Point{X: x, Y: y})
	table.tt.Frame()
	tr, tl, ok := table.e.blockGrip(ui.Point{X: x, Y: y - table.e.elemRect.Y})
	if !ok || tl == nil || tl.kind != kTable {
		t.Fatal("a table offered no block grip")
	}
	if tr.X+tr.W > tl.x || tr.X < 0 {
		t.Fatalf("the table's grip %+v is not in the gutter left of its edge at %v", tr, tl.x)
	}
	if tr.X+tr.W > tl.x-18 {
		t.Fatalf("the table's grip reaches into the strip of its row handles: %+v", tr)
	}
}

// While a block is dragged, the bar marks the boundary it would land in: the
// start of the next block's line, two accent DIP across the text column.
func TestADraggedGripShowsTheInsertionBar(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	first, second := h.e.leafAt(0), h.e.leafAt(len("first paragraph\n\n"))
	if first == nil || second == nil {
		t.Fatal("the fixture lost a paragraph")
	}
	box := hoverBlock(h, first.lineStart)
	// Drag past the middle of the second block: the boundary below it wins.
	toX, toY := h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+second.y+second.h-2
	pressGrip(h, box, toX, toY)

	bar := h.e.blockDrag.bar
	if want := second.y + second.h; math.Abs(float64(bar.Y+1-want)) > .5 {
		t.Fatalf("the bar marks y %v, want the boundary at %v", bar.Y+1, want)
	}
	if bar.X != h.e.colX || bar.W != h.e.colW {
		t.Fatalf("the bar spans x %v..%v, want the text column %v..%v", bar.X, bar.X+bar.W, h.e.colX, h.e.colX+h.e.colW)
	}

	// The bar fades in over the first frames: let it arrive, then read it.
	h.tt.Advance(200 * time.Millisecond)

	// The geometry is painted: two DIP of accent, edge to edge across the
	// column.
	img := h.tt.Image()
	accent := h.e.lk.accent
	midX := int(h.e.elemRect.X + bar.X + bar.W/2)
	top := int(h.e.elemRect.Y + bar.Y - h.e.scroll.Y())
	var rows []int
	for y := top; y <= top+int(bar.H)+1; y++ {
		if isColor(img.RGBAAt(midX, y), accent) {
			rows = append(rows, y)
		}
	}
	if len(rows) != 2 || rows[1] != rows[0]+1 {
		t.Fatalf("the bar painted rows %v, want two adjacent DIP at y %d: %v", rows, top, img.RGBAAt(midX, top))
	}
	for _, x := range []int{int(h.e.elemRect.X+bar.X) + 2, midX, int(h.e.elemRect.X+bar.X+bar.W) - 3} {
		if !isColor(img.RGBAAt(x, rows[0]), accent) {
			t.Fatalf("the bar is missing at x %d: %v", x, img.RGBAAt(x, rows[0]))
		}
	}
}

// isColor reports whether a pixel is the colour, allowing the rounding of a
// rasterised fill.
func isColor(c color.RGBA, want style.Color) bool {
	return absInt(int(c.R)-int(want.R)) <= 2 && absInt(int(c.G)-int(want.G)) <= 2 && absInt(int(c.B)-int(want.B)) <= 2
}

// Releasing the grip moves the block's source lines to the boundary the bar
// marked, in one undo step, and leaves the caret at the moved block's start.
func TestReleasingTheGripMovesTheParagraph(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	first := h.e.leafAt(0)
	second := h.e.leafAt(len("first paragraph\n\n"))
	box := hoverBlock(h, first.lineStart)
	toX, toY := h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+second.y+second.h-2
	pressGrip(h, box, toX, toY)
	h.tt.Release(ui.Point{X: toX, Y: toY})
	h.tt.Frame()

	want := "second paragraph\n\nfirst paragraph\n"
	if got := h.source(); got != want {
		t.Fatalf("the move wrote %q, want %q", got, want)
	}
	if got, at := h.e.Caret(), len("second paragraph\n\n"); got != at {
		t.Fatalf("the caret is at %d, want the moved block's start %d", got, at)
	}
	if !h.e.Undo() || h.source() != proseDoc {
		t.Fatalf("one undo did not restore the document: %q", h.source())
	}
	if h.e.Undo() {
		t.Fatal("the move took more than one undo step")
	}
}

// A list is one block: its handle drags every item, and a block put at the end
// of the document still has exactly one blank line between it and the block
// above.
func TestAWholeListMovesAsOneBlock(t *testing.T) {
	const src = "- one\n- two\n\npara\n"
	h := newDropHarness(t, src, Options{FontSize: 16})
	list := h.e.leafAt(0)
	para := h.e.leafAt(len("- one\n- two\n\n"))
	if list == nil || para == nil || len(list.conts) == 0 {
		t.Fatal("the fixture is not a list and a paragraph")
	}
	box := hoverBlock(h, list.lineStart)
	// The end of the document: the last block's bottom is the last boundary.
	toX, toY := h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+para.y+para.h
	pressGrip(h, box, toX, toY)
	if want := para.y + para.h; math.Abs(float64(h.e.blockDrag.bar.Y+1-want)) > .5 {
		t.Fatalf("the bar marks y %v, want the end of the document at %v", h.e.blockDrag.bar.Y+1, want)
	}
	h.tt.Release(ui.Point{X: toX, Y: toY})
	h.tt.Frame()

	want := "para\n\n- one\n- two\n"
	if got := h.source(); got != want {
		t.Fatalf("the list move wrote %q, want %q", got, want)
	}
	if strings.Count(want, "\n\n") != 1 || strings.Count(h.source(), "\n\n") != 1 {
		t.Fatalf("the move changed the blank lines between blocks: %q", h.source())
	}
	// The caret is on the moved list's first line, wherever its marker leaves
	// it.
	if l := h.e.leafAt(h.e.Caret()); l == nil || l.lineStart != len("para\n\n") {
		t.Fatalf("the caret is at %d, not on the moved list at line %d", h.e.Caret(), len("para\n\n"))
	}
	if !h.e.Undo() || h.source() != src {
		t.Fatalf("one undo did not restore the list: %q", h.source())
	}
}

// The boundary above or below a block is its own place: the bar marks it, but
// the release writes nothing, and no undo step is left behind.
func TestAMoveOntoItsOwnPlaceChangesNothing(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	second := h.e.leafAt(len("first paragraph\n\n"))
	box := hoverBlock(h, second.lineStart)
	// A little way down, still inside the block's own lines.
	toX, toY := h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+second.y+second.h-3
	pressGrip(h, box, toX, toY)
	// The bar is eager: it marks the nearest boundary even where the drop
	// refuses, so that a drag always shows where it is pointing.
	if bar := h.e.blockDrag.bar; bar.W <= 0 {
		t.Fatalf("the drag marks no boundary at the block's own place")
	}
	h.tt.Release(ui.Point{X: toX, Y: toY})
	h.tt.Frame()
	if got := h.source(); got != proseDoc {
		t.Fatalf("a move onto the block's own place wrote %q", got)
	}
	if h.e.Undo() {
		t.Fatal("a move onto the block's own place left an undo step")
	}
}

// The bar belongs to the document and not to the viewport: with the document
// scrolled, it is painted where the window shows the boundary.
func TestTheInsertionBarTravelsWithTheDocument(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 20; i++ {
		fmt.Fprintf(&b, "paragraph %d\n\n", i)
	}
	h := newDropHarness(t, b.String(), Options{FontSize: 16})
	h.e.scroll.ScrollTo(h.e.scroll.X(), 160)
	h.tt.Frame()
	var first, next *leaf
	for _, l := range h.e.leaves {
		if l.isLine() {
			continue
		}
		if first == nil {
			// Below the top edge, so the pointer can reach its line.
			if l.y >= h.e.scroll.Y() {
				first = l
			}
			continue
		}
		next = l
		break
	}
	if first == nil || next == nil {
		t.Fatal("the fixture has no two blocks in view")
	}
	box := hoverBlock(h, first.lineStart)
	pressGrip(h, box, h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+next.y+next.h+40)
	// The bar fades in over the first frames: let it arrive before reading it.
	h.tt.Advance(200 * time.Millisecond)

	bar := h.e.blockDrag.bar
	if bar.W <= 0 || bar.Y+1 <= h.e.scroll.Y() {
		t.Fatalf("the drag marked no boundary in view: %+v", bar)
	}
	img := h.tt.Image()
	row := int(h.e.elemRect.Y + bar.Y + 1)
	left := int(h.e.elemRect.X + h.e.colX)
	for _, x := range []int{left + 2, left + int(h.e.colW)/2, left + int(h.e.colW) - 3} {
		if !isColor(img.RGBAAt(x, row), h.e.lk.accent) {
			t.Fatalf("the bar is not painted where the window shows it, at %d,%d: %v", x, row, img.RGBAAt(x, row))
		}
	}
}

// pictureDropHarness opens a picture in a drop harness and waits for its
// bitmap: the box a picture takes arrives asynchronously.
func pictureDropHarness(t *testing.T, src string) (*dropHarness, imageHit) {
	t.Helper()
	dir := flatPicture(t, color.RGBA{R: 120, G: 120, B: 120, A: 255})
	h := newDropHarness(t, src, Options{FontSize: 16})
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.tt.Frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
			return h, h.e.imageHits[0]
		}
		if time.Now().After(deadline) {
			t.Fatal("the picture did not render")
		}
		time.Sleep(time.Millisecond)
	}
}

// shapesExtent is the box covering every shape.
func shapesExtent(shapes []ui.Rect) ui.Rect {
	if len(shapes) == 0 {
		return ui.Rect{}
	}
	ext := shapes[0]
	for _, s := range shapes[1:] {
		ext.X, ext.Y = min(ext.X, s.X), min(ext.Y, s.Y)
		ext.W, ext.H = max(ext.X+ext.W, s.X+s.W)-ext.X, max(ext.Y+ext.H, s.Y+s.H)-ext.Y
	}
	return ext
}

// luma is a pixel's brightness, as the eye reads it.
func luma(c color.RGBA) float64 {
	return .299*float64(c.R) + .587*float64(c.G) + .114*float64(c.B)
}

// meanLuma is the average brightness of a window box.
func meanLuma(img *image.RGBA, box ui.Rect) float64 {
	if box.W <= 0 || box.H <= 0 {
		return 0
	}
	var sum, n float64
	for y := int(box.Y); y < int(box.Y+box.H); y++ {
		for x := int(box.X); x < int(box.X+box.W); x++ {
			sum, n = sum+luma(img.RGBAAt(x, y)), n+1
		}
	}
	return sum / n
}

// darkestLuma is the brightness of the darkest pixel of a box: its ink.
func darkestLuma(img *image.RGBA, box ui.Rect) float64 {
	best := math.Inf(1)
	for y := int(box.Y); y < int(box.Y+box.H); y++ {
		for x := int(box.X); x < int(box.X+box.W); x++ {
			best = min(best, luma(img.RGBAAt(x, y)))
		}
	}
	return best
}

// inkLimit is the brightest a pixel can be and still count as a block's ink:
// plainly darker than the page, plainly lighter than nothing.
const inkLimit = 120

// darkPixels counts the pixels of a box darker than inkLimit.
func darkPixels(img *image.RGBA, box ui.Rect, limit float64) int {
	n := 0
	for y := int(box.Y); y < int(box.Y+box.H); y++ {
		for x := int(box.X); x < int(box.X+box.W); x++ {
			if luma(img.RGBAAt(x, y)) < limit {
				n++
			}
		}
	}
	return n
}

// rgba is a theme colour as a pixel.
func rgba(c style.Color) color.RGBA { return color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A} }

// colorDistance is how far apart two colours are, channel by channel.
func colorDistance(a, b color.RGBA) int {
	return absInt(int(a.R)-int(b.R)) + absInt(int(a.G)-int(b.G)) + absInt(int(a.B)-int(b.B))
}

// barRows lists the window rows where the column at x is the accent itself:
// the bar's two DIP of ink, as opposed to its glow.
func barRows(img *image.RGBA, x, y0, y1 int, accent style.Color) []int {
	var rows []int
	for y := max(y0, 0); y <= y1 && y < img.Bounds().Dy(); y++ {
		if isColor(img.RGBAAt(x, y), accent) {
			rows = append(rows, y)
		}
	}
	return rows
}

// brightestBarRow is the row of the bar's ink, even when it is on the way
// between two boundaries and covers no whole pixel: the row closest to the
// accent between y0 and y1.
func brightestBarRow(img *image.RGBA, x, y0, y1 int, accent style.Color) (int, bool) {
	best, bestD := 0, 1<<30
	for y := max(y0, 0); y <= y1; y++ {
		if d := colorDistance(img.RGBAAt(x, y), rgba(accent)); d < bestD {
			best, bestD = y, d
		}
	}
	return best, bestD < 40
}

// blockBoxWindow is where a top-level block shows in the window.
func blockBoxWindow(e *Editor, start int) (ui.Rect, bool) {
	for _, b := range e.visibleBlocks() {
		if start >= b.start && start <= b.end {
			return ui.Rect{X: e.elemRect.X + e.colX, Y: e.elemRect.Y + b.top - e.scroll.Y(), W: e.colW, H: b.bottom - b.top}, true
		}
	}
	return ui.Rect{}, false
}

// A block that draws as a box is marked at its middle, not on a caret it does
// not show: a picture's caret stands below the picture, and a grip put on it
// hangs under the block instead of marking it.
func TestAGripMarksABlockBoxAtItsMiddle(t *testing.T) {
	h, hit := pictureDropHarness(t, "![flat](flat.png)")
	l := hit.leaf
	r, ok := h.e.blockGripRect(l)
	if !ok {
		t.Fatal("the picture has no grip")
	}
	centre := l.y + l.h/2
	got := r.Y + r.H/2
	if math.Abs(float64(got-centre)) > 2 {
		t.Fatalf("the picture's grip is centred on y %v, want the box's middle %v", got, centre)
	}
	if got > centre+.01 {
		t.Fatalf("the picture's grip is below the box's middle: %v > %v", got, centre)
	}
	// The first-line rule this replaces put the grip below the picture: the
	// fixture has to keep that shape, or this test proves nothing.
	if line, ok := h.e.caretRect(l.start); !ok || line.Y+line.H/2 <= centre {
		t.Fatalf("the picture's caret is not below its box: the fixture no longer shows the bug")
	}

	// The dots are painted at that middle, over the picture's own box.
	x := h.e.elemRect.X + hit.box.X + 10
	y := h.e.elemRect.Y - h.e.scroll.Y() + hit.box.Y + hit.box.H/2
	h.tt.MoveTo(ui.Point{X: x, Y: y})
	h.tt.Frame()
	box := ui.Rect{X: h.e.elemRect.X + r.X, Y: h.e.elemRect.Y + r.Y - h.e.scroll.Y(), W: r.W, H: r.H}
	dots := gripShapes(h.tt.Image(), box)
	if len(dots) != 6 {
		t.Fatalf("the picture's grip is %d shapes, want the six dots: %+v", len(dots), dots)
	}
	if ext := shapesExtent(dots); math.Abs(float64(ext.Y+ext.H/2-(h.e.elemRect.Y+centre-h.e.scroll.Y()))) > 2 {
		t.Fatalf("the picture's dots are centred on y %v, want the box's middle %v", ext.Y+ext.H/2, h.e.elemRect.Y+centre-h.e.scroll.Y())
	}

	// A table is a box too, but its own row handles stand level with the
	// middle of its rows: a table keeps its grip on its first line, the
	// block's head, out in the gutter beyond them.
	th := newDropHarness(t, tableDoc, Options{FontSize: 16})
	tl := th.e.leafAt(0)
	tr, ok := th.e.blockGripRect(tl)
	if !ok {
		t.Fatal("the table has no grip geometry")
	}
	tline, ok := th.e.caretRect(tl.start)
	if !ok {
		t.Fatal("the table has no first line")
	}
	if got := tr.Y + tr.H/2; math.Abs(float64(got-(tline.Y+tline.H/2))) > .5 {
		t.Fatalf("the table's grip is centred on y %v, want its first line %v", got, tline.Y+tline.H/2)
	}
	// It keeps clear of the strip the row handles take beside the edge.
	if tr.X+tr.W > tl.x-18 {
		t.Fatalf("the table's grip %+v reaches into its row handles", tr)
	}

	// Text keeps its grip on its first line.
	ph := newDropHarness(t, proseDoc, Options{FontSize: 16})
	pl := ph.e.leafAt(0)
	pr, ok := ph.e.blockGripRect(pl)
	if !ok {
		t.Fatal("the paragraph has no grip geometry")
	}
	line, ok := ph.e.caretRect(pl.start)
	if !ok {
		t.Fatal("the paragraph has no line geometry")
	}
	if math.Abs(float64(pr.Y+pr.H/2-(line.Y+line.H/2))) > .5 {
		t.Fatalf("the paragraph's grip is centred on y %v, want its first line %v", pr.Y+pr.H/2, line.Y+line.H/2)
	}
}

// The gutter's grip is a touch bigger than the table's — 7 by 13 DIP of ink,
// between the old 6 by 10 and the size that read too big.
func TestTheGripsInkIsABlockSizeGrip(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	box := hoverBlock(h, len("first paragraph\n\n"))
	dots := gripShapes(h.tt.Image(), box)
	if len(dots) != 6 {
		t.Fatalf("the grip is %d shapes, want six dots: %+v", len(dots), dots)
	}
	ext := shapesExtent(dots)
	if ext.W < 7 || ext.W > 9 || ext.H < 13 || ext.H > 15 {
		t.Fatalf("the grip's ink spans %vx%v DIP, want about 7x13", ext.W, ext.H)
	}
	// It stays inside the hit box it is drawn for.
	if ext.X < box.X || ext.Y < box.Y || ext.X+ext.W > box.X+box.W || ext.Y+ext.H > box.Y+box.H {
		t.Fatalf("the grip's ink %+v leaves the handle's box %+v", ext, box)
	}
}

// The dots read louder as the pointer and the hand ask for them, from the same
// ramp the drawer's handle reads.
func TestTheGripsInkDeepensUnderThePointerAndInTheHand(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	second := len("first paragraph\n\n")
	// At rest: the pointer is on the block, not on the handle.
	box := hoverBlock(h, second)
	h.tt.Advance(200 * time.Millisecond)
	rest := darkestLuma(h.tt.Image(), box)
	// Under the pointer, on the handle itself.
	h.tt.MoveTo(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
	h.tt.Frame()
	h.tt.Advance(200 * time.Millisecond)
	hover := darkestLuma(h.tt.Image(), box)
	// In the hand: pressed and carried off the handle.
	toX, toY := h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+h.e.leafAt(second).y+30
	pressGrip(h, box, toX, toY)
	h.tt.Advance(200 * time.Millisecond)
	held := darkestLuma(h.tt.Image(), box)

	if !(rest > hover && hover > held) {
		t.Fatalf("the dots' darkest pixel is at rest %v, under the pointer %v, in the hand %v: want it darker each time", rest, hover, held)
	}
	if rest-hover < 4 || hover-held < 4 {
		t.Fatalf("the ink barely changes: %v, %v, %v", rest, hover, held)
	}
}

// The block a drag carries fades into the page: from the first dragged frame it
// is a pale copy of itself, and the rest of the document stays as it is.
func TestTheDraggedBlockFadesIntoThePage(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	first := h.e.leafAt(0)
	second := h.e.leafAt(len("first paragraph\n\n"))
	box, ok := blockBoxWindow(h.e, first.lineStart)
	if !ok {
		t.Fatal("the first block has no box in the window")
	}
	before := h.tt.Image()
	// Drag the block down past the end of the document, so the bar and the
	// card stay clear of the box this test reads.
	gripBox := hoverBlock(h, first.lineStart)
	toX, toY := h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+second.y+second.h+10
	pressGrip(h, gripBox, toX, toY)
	h.tt.Frame()
	after := h.tt.Image()

	if ink := darkPixels(before, box, inkLimit); ink == 0 {
		t.Fatal("the first block has no ink to fade: the fixture changed")
	}
	if ink := darkPixels(after, box, inkLimit); ink != 0 {
		t.Fatalf("%d inked pixels are left on the dragged block: the source did not fade", ink)
	}
	if wasDark, nowDark := darkestLuma(before, box), darkestLuma(after, box); nowDark-wasDark < 40 {
		t.Fatalf("the dragged block's darkest pixel is %v, was %v: the text did not fade", nowDark, wasDark)
	}
	// The rest of the document keeps its ink.
	other, ok := blockBoxWindow(h.e, second.lineStart)
	if !ok {
		t.Fatal("the second block has no box in the window")
	}
	if wasInk, nowInk := darkPixels(before, other, inkLimit), darkPixels(after, other, inkLimit); wasInk != nowInk {
		t.Fatalf("the second block's ink went from %d pixels to %d while the first one was dragged", wasInk, nowInk)
	}
}

// ghostParagraph is a paragraph long enough to wrap over several lines: the
// card a drag used to show could only ever carry the first of them.
const ghostParagraph = "alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron pi rho sigma tau upsilon phi chi psi omega tau upsilon chi psi omega\n\nsecond paragraph\n"

// ghostInkLimit is the brightest a pixel can be and still count as a ghost's
// ink: the block's text at 60% over the page is plainly darker than the page,
// and plainly lighter than the text in the document.
const ghostInkLimit = 200

// inkedBands counts the runs of rows that hold ink in box: the lines of text a
// block paints.
func inkedBands(img *image.RGBA, box ui.Rect, limit float64) int {
	bands, inBand := 0, false
	for y := int(box.Y); y < int(box.Y+box.H); y++ {
		ink := false
		for x := int(box.X); x < int(box.X+box.W); x++ {
			if luma(img.RGBAAt(x, y)) < limit {
				ink = true
				break
			}
		}
		if ink && !inBand {
			bands++
		}
		inBand = ink
	}
	return bands
}

// inkAcross counts the pixels of one ghost row that are not the page.
func inkAcross(img *image.RGBA, box ui.Rect, y int) int {
	n := 0
	for x := int(box.X); x < int(box.X+box.W); x++ {
		if luma(img.RGBAAt(x, y)) < 250 {
			n++
		}
	}
	return n
}

// dragBlockTo presses the grip of the block starting at off and carries it to
// the window point x, y, leaving the drag in flight.
func dragBlockTo(h *dropHarness, off int, x, y float32) {
	h.t.Helper()
	pressGrip(h, hoverBlock(h, off), x, y)
	h.tt.Frame()
}

// newSizedDropHarness is newDropHarness in a window of winW×winH: the ghost's
// cap is the window's share, so a small window is what tests it.
func newSizedDropHarness(t *testing.T, src string, winW, winH int) *dropHarness {
	t.Helper()
	return newSizedDropHarnessWith(t, src, Options{FontSize: 16}, winW, winH)
}

// newSizedDropHarnessWith is newSizedDropHarness with the editor's own options,
// for a small window whose padding would otherwise leave the column under the
// ghost's share, so the cap never binds.
func newSizedDropHarnessWith(t *testing.T, src string, opts Options, winW, winH int) *dropHarness {
	t.Helper()
	h := &dropHarness{t: t}
	h.e = New(src, editorTestOptions(opts))
	h.tt = ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Box().Style(style.Height(24), style.Width(style.Fill))
			h.e.View().Style(style.Grow(1))
		})
	}, float32(winW), float32(winH))
	h.tt.Frame()
	h.tt.Frame()
	return h
}

// The block a drag carries is shown as itself, ghosted: the paragraph's whole
// text, not a card holding its first line. A block over the window's share is
// the block scaled down, never a crop of it, and it is only there while the
// drag is.
func TestTheGhostIsTheBlockItself(t *testing.T) {
	h := newDropHarness(t, ghostParagraph, Options{FontSize: 16})
	first := h.e.leafAt(0)
	before := h.tt.Image()
	source, ok := blockBoxWindow(h.e, first.lineStart)
	if !ok {
		t.Fatal("the first block has no box in the window")
	}
	// The blank page below the document, where what shows inside the ghost is
	// the ghost.
	dragBlockTo(h, first.lineStart, h.e.elemRect.X+h.e.colX+20, h.e.elemRect.Y+380)
	g := h.e.blockDrag.ghost
	if g.canvas == nil {
		t.Fatal("the drag shows no ghost")
	}

	// A paragraph is as wide as the column, and a normal window leaves room for
	// its own size: the ghost is the block, not a miniature of it. A fixed cap
	// under the column is what made every paragraph drag as a copy of itself.
	maxW, maxH := blockGhostShareW*900, blockGhostShareH*600
	if g.rect.W > maxW+.5 || g.rect.H > maxH+.5 {
		t.Fatalf("the ghost is %vx%v, over the %vx%v cap", g.rect.W, g.rect.H, maxW, maxH)
	}
	if g.scale <= .95 || g.scale > 1 {
		t.Fatalf("an ordinary paragraph shows at scale %v, want its own size", g.scale)
	}
	if math.Abs(float64(g.rect.W-first.w)) > .02*float64(first.w) {
		t.Fatalf("the ghost is %v wide for the block's %v: a column-wide paragraph must not drag as a miniature", g.rect.W, first.w)
	}
	if want, got := first.w/first.h, g.rect.W/g.rect.H; math.Abs(float64(got-want)) > .01*float64(want) {
		t.Fatalf("the ghost is %vx%v, not the block's %vx%v shape", g.rect.W, g.rect.H, first.w, first.h)
	}
	if g.cutH {
		t.Fatal("the ghost of a block that fits the window was cut")
	}

	// Every line the block has: a card of one first line would show one band.
	want := inkedBands(before, source, inkLimit)
	if want < 2 {
		t.Fatalf("the first block shows %d lines: the fixture no longer wraps", want)
	}
	after := h.tt.Image()
	if got := inkedBands(after, g.rect, ghostInkLimit); got != want {
		t.Fatalf("the ghost carries %d lines of text, want the block's %d", got, want)
	}
	if ext := shapesExtent(gripShapes(after, g.rect)); ext.W < .6*g.rect.W {
		t.Fatalf("the ghost's ink spans %v DIP of its %v, want about the block's text: that is a chip's width", ext.W, g.rect.W)
	}

	// It is the block's ink, ghosted: darker than the page, lighter than the
	// document's own text.
	ghostInk, sourceInk := darkestLuma(after, g.rect), darkestLuma(before, source)
	if ghostInk > 190 || ghostInk < sourceInk+30 {
		t.Fatalf("the ghost's darkest pixel is %v, want its text ghosted between the block's %v and the page", ghostInk, sourceInk)
	}

	// The block's own pixels carry no paper and no border, so its corners stay
	// the page's: the card's chrome is not back.
	for _, c := range [][2]int{{1, 1}, {int(g.rect.W) - 2, 1}, {1, int(g.rect.H) - 2}, {int(g.rect.W) - 2, int(g.rect.H) - 2}} {
		if got := luma(after.RGBAAt(int(g.rect.X)+c[0], int(g.rect.Y)+c[1])); got < 240 {
			t.Fatalf("the ghost's corner %v reads %v, want the page: a card's chrome", c, got)
		}
	}
}

// The ghost follows the pointer, keeps the size it was given while it goes, and
// takes no input: what is under it is still the document.
func TestTheGhostFollowsThePointerAndKeepsItsSize(t *testing.T) {
	h := newDropHarness(t, ghostParagraph, Options{FontSize: 16})
	first := h.e.leafAt(0)
	// The ghost's left stands at pointer+12, well inside the window's right
	// margin from here: the move shows whole, nothing clamped.
	pX, pY := h.e.elemRect.X+h.e.colX+20, h.e.elemRect.Y+300
	dragBlockTo(h, first.lineStart, pX, pY)
	g := h.e.blockDrag.ghost
	if g.canvas == nil {
		t.Fatal("the drag shows no ghost")
	}
	start := g.rect
	// Left, because a full-width block's ghost already keeps the window's
	// margin on the right.
	h.tt.MoveTo(ui.Point{X: pX - 30, Y: pY + 60})
	h.tt.Frame()
	moved := h.e.blockDrag.ghost.rect
	if moved.X-start.X != -30 || moved.Y-start.Y != 60 {
		t.Fatalf("the ghost moved from %+v to %+v for a pointer that went -30, 60", start, moved)
	}
	if moved.W != start.W || moved.H != start.H {
		t.Fatalf("the ghost changed size as it moved: %+v, then %+v", start, moved)
	}
	// The block's shape, at the window's share it was shrunk to, not its own
	// size.
	if want, got := first.w/first.h, moved.W/moved.H; math.Abs(float64(got-want)) > .01*float64(want) {
		t.Fatalf("the ghost is %vx%v, not the block's %vx%v shape", moved.W, moved.H, first.w, first.h)
	}
	if maxW, maxH := blockGhostShareW*900, blockGhostShareH*600; moved.W > maxW+.5 || moved.H > maxH+.5 {
		t.Fatalf("the ghost is %vx%v, over the %vx%v cap", moved.W, moved.H, maxW, maxH)
	}

	// A press on the ghost reaches the document under it: the editor's text
	// surface records it, so the ghost itself took nothing.
	pressX, pressY := moved.X+4, moved.Y+4
	h.tt.Press(ui.Point{X: pressX, Y: pressY}, 0)
	h.tt.Frame()
	want := ui.Point{X: pressX - h.e.elemRect.X, Y: pressY - h.e.elemRect.Y + h.e.scroll.Y()}
	if got := (ui.Point{X: h.e.pointerX, Y: h.e.pointerY}); got != want {
		t.Fatalf("a press on the ghost reached the editor as %+v, want the document's %+v", got, want)
	}
}

// A picture's ghost is the picture: its own pixels, in the slot the block
// paints, shrunk whole under the window's share.
func TestTheGhostOfAPictureIsThePicture(t *testing.T) {
	h, hit := pictureDropHarness(t, "![flat](flat.png)\n\nafter\n")
	l := hit.leaf
	dragBlockTo(h, l.lineStart, h.e.elemRect.X+h.e.colX+40, h.e.elemRect.Y+400)
	g := h.e.blockDrag.ghost
	if g.canvas == nil {
		t.Fatal("the drag shows no ghost")
	}
	if maxW, maxH := blockGhostShareW*900, blockGhostShareH*600; g.rect.W > maxW+.5 || g.rect.H > maxH+.5 {
		t.Fatalf("the ghost is %vx%v, over the %vx%v cap", g.rect.W, g.rect.H, maxW, maxH)
	}
	if want, got := l.w/l.h, g.rect.W/g.rect.H; math.Abs(float64(got-want)) > .01*float64(want) {
		t.Fatalf("the ghost is %vx%v, not the picture block's %vx%v shape", g.rect.W, g.rect.H, l.w, l.h)
	}
	if g.cutH {
		t.Fatal("the picture's ghost was cut, not scaled")
	}
	// The flat fixture is a mid grey, so its box in the ghost reads as 60% of
	// that over the page: its pixels, not a placeholder. The box sits in the
	// block at its own scale, which the ghost shrinks from.
	img := h.tt.Image()
	pic := ui.Rect{
		X: g.rect.X + (hit.box.X-l.x)*g.scale,
		Y: g.rect.Y + (hit.box.Y-l.y)*g.scale,
		W: hit.box.W * g.scale, H: hit.box.H * g.scale,
	}
	want := .6*120 + .4*255
	got := meanLuma(img, ui.Rect{X: pic.X + pic.W*.3, Y: pic.Y + pic.H*.3, W: pic.W * .4, H: pic.H * .4})
	if math.Abs(got-want) > 10 {
		t.Fatalf("the picture's pixels in the ghost read %v, want %v", got, want)
	}
}

// A table's ghost is its grid at the table's own size: the rules across it and
// the text in its cells, never shrunk to the window's share. A table is the
// one block whose ghost may leave the window (docs/block-drag-confinement.md).
func TestTheGhostOfATableIsTheGrid(t *testing.T) {
	h := newDropHarness(t, tableDoc+"\npara text\n", Options{FontSize: 16})
	l := h.e.leafAt(0)
	if l == nil || l.kind != kTable {
		t.Fatal("the fixture lost its table")
	}
	dragBlockTo(h, l.lineStart, h.e.elemRect.X+h.e.colX+60, h.e.elemRect.Y+380)
	g := h.e.blockDrag.ghost
	if g.canvas == nil {
		t.Fatal("the drag shows no ghost")
	}
	box, ok := h.e.blockGhostBox()
	if !ok {
		t.Fatal("the table has no ghost box")
	}
	if math.Abs(float64(g.rect.W-box.W)) > .5 || math.Abs(float64(g.rect.H-box.H)) > .5 {
		t.Fatalf("the ghost is %vx%v, want the table's own %vx%v", g.rect.W, g.rect.H, box.W, box.H)
	}
	if g.scale != 1 || g.cutH {
		t.Fatalf("the table's ghost shows at scale %v, cut %v: want its own size, whole", g.scale, g.cutH)
	}
	if want, got := tableViewportWidth(l)/l.h, g.rect.W/g.rect.H; math.Abs(float64(got-want)) > .01*float64(want) {
		t.Fatalf("the ghost is %vx%v, not the table's %vx%v shape", g.rect.W, g.rect.H, tableViewportWidth(l), l.h)
	}
	img := h.tt.Image()
	// The grid's rules cross the whole table, faint at 60% but plainly there:
	// the card this replaces had no line across it.
	rules := 0
	for y := int(g.rect.Y); y < int(g.rect.Y+g.rect.H); y++ {
		if inkAcross(img, g.rect, y) > int(.8*g.rect.W) {
			rules++
		}
	}
	if rules < 3 {
		t.Fatalf("the table's ghost shows %d lines across it, want the grid's rules", rules)
	}
	if darkestLuma(img, g.rect) > 180 {
		t.Fatal("the table's ghost carries no text")
	}
}

// A block cut by the window fades out where it ends: the ghost's last band
// thins to the page, rather than stopping on a line the eye would read as the
// block's own end. The ghost is a block of one colour here, so every change in
// the pixels is the fade's.
func TestACutGhostFadesWhereTheWindowEndsIt(t *testing.T) {
	e := New("", editorTestOptions(Options{FontSize: 16}))
	tester := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(240)).Draw(func(p *ui.Painter, box ui.Rect) {
				if e.blockDrag.ghost.canvas == nil {
					cv := ui.NewCanvas(200, 200)
					cv.Draw(p, func(cp *ui.Painter) { cp.Fill(ui.Rect{W: 200, H: 200}, style.RGBA(0, 0, 0, 1), 0) })
					e.blockDrag.ghost = blockGhost{canvas: cv, rasterW: 200, rasterH: 200, w: 200, h: 200, cutH: true}
				}
				e.paintBlockGhost(p, ui.Rect{X: 20, Y: 20, W: 200, H: 200})
			})
		})
	}, 400, 300)
	tester.Frame()
	img := tester.Image()
	at := func(y int) float64 { return luma(img.RGBAAt(100, y)) }
	// The block is itself down to the fade's band...
	if got := at(150); got > 8 {
		t.Fatalf("the ghost's middle reads %v, want the block's own pixels", got)
	}
	// ...thins out across it...
	if a, b, c := at(200), at(210), at(215); !(a < b && b < c) {
		t.Fatalf("the cut edge does not thin out: %v, %v, %v", a, b, c)
	}
	// ...and ends on the page, not on a line.
	if got := at(219); got < 250 {
		t.Fatalf("the ghost's last row reads %v, want the page: the cut ends on a line", got)
	}
}

// A block taller than the window's share shrinks to it whole: the ghost is the
// block's own shape at the cap, inside the window with its margins, not a crop
// of it.
func TestATallBlocksGhostShrinksToTheCap(t *testing.T) {
	var src strings.Builder
	src.WriteString("```go\n")
	for i := 0; i < 32; i++ {
		fmt.Fprintf(&src, "line %d of a tall code block\n", i)
	}
	src.WriteString("```\n")
	h := newDropHarness(t, src.String(), Options{FontSize: 16})
	var l *leaf
	for _, cand := range h.e.visibleLeaves {
		if cand.kind == kCode {
			l = cand
			break
		}
	}
	if l == nil {
		t.Fatal("the fixture lost its code block")
	}
	if maxH := blockGhostShareH * 600; l.h <= maxH {
		t.Fatalf("the code block is %v tall: the fixture is not taller than the window's %v cap", l.h, maxH)
	}
	x, y := h.e.elemRect.X+h.e.colX+40, h.e.elemRect.Y+l.y+12
	h.tt.MoveTo(ui.Point{X: x, Y: y})
	h.tt.Frame()
	pressGrip(h, theGrip(t, h.e, l.lineStart), h.e.elemRect.X+h.e.colX+60, h.e.elemRect.Y+200)
	h.tt.Frame()
	g := h.e.blockDrag.ghost
	if g.canvas == nil {
		t.Fatal("the drag shows no ghost")
	}
	if g.cutH {
		t.Fatal("the ghost of a block that fits the window was cut")
	}
	if maxH := blockGhostShareH * 600; g.rect.H > maxH+.5 {
		t.Fatalf("the ghost is %v tall, over the %v cap", g.rect.H, maxH)
	}
	if g.rect.H >= l.h {
		t.Fatalf("the ghost is %v tall as the block's %v: it was not scaled", g.rect.H, l.h)
	}
	// The block's shape, not the window's: the width shrank with the height.
	if want, got := l.w/l.h, g.rect.W/g.rect.H; math.Abs(float64(got-want)) > .01*float64(want) {
		t.Fatalf("the ghost is %vx%v, not the block's %vx%v shape", g.rect.W, g.rect.H, l.w, l.h)
	}
	if g.rect.X < blockGhostMargin || g.rect.X+g.rect.W > 900-blockGhostMargin ||
		g.rect.Y < blockGhostMargin || g.rect.Y+g.rect.H > 600-blockGhostMargin {
		t.Fatalf("the ghost %+v leaves the window's margins", g.rect)
	}
}

// A table taller than the window keeps its own size: the whole grid follows
// the hand, unscaled, and is allowed to run past the window's edge. This is the
// table exception, not the rule that bounds every other block's ghost
// (docs/block-drag-confinement.md).
func TestATallTablesGhostKeepsItsOwnSizeAndLeavesTheWindow(t *testing.T) {
	var src strings.Builder
	src.WriteString("| Name | Value |\n| --- | --- |\n")
	for i := 0; i < 36; i++ {
		fmt.Fprintf(&src, "| row %d | value %d |\n", i, i)
	}
	h := newSizedDropHarness(t, src.String(), 900, 1400)
	l := h.e.leafAt(0)
	if l == nil || l.kind != kTable {
		t.Fatal("the fixture lost its table")
	}
	// The table is over the window's share in both axes, so the old rule would
	// have shrunk it: the fixture has to keep that shape. The window is tall
	// enough for the whole ghost, so its last rows can be read below.
	maxW, maxH := blockGhostShareW*900, blockGhostShareH*1400
	if l.w <= maxW || l.h <= maxH {
		t.Fatalf("the table is %vx%v, not over the window's %vx%v cap: the fixture no longer proves anything", l.w, l.h, maxW, maxH)
	}
	px, py := h.e.elemRect.X+h.e.colX+60, h.e.elemRect.Y+100
	dragBlockTo(h, l.lineStart, px, py)
	g := h.e.blockDrag.ghost
	if g.canvas == nil {
		t.Fatal("the drag shows no ghost")
	}
	box, ok := h.e.blockGhostBox()
	if !ok {
		t.Fatal("the table has no ghost box")
	}
	// Its own size, in both axes: no window share, no cut.
	if math.Abs(float64(g.rect.W-box.W)) > .5 || math.Abs(float64(g.rect.H-box.H)) > .5 {
		t.Fatalf("the ghost is %vx%v, want the table's own %vx%v", g.rect.W, g.rect.H, box.W, box.H)
	}
	if g.scale != 1 || g.cutH {
		t.Fatalf("the table's ghost shows at scale %v, cut %v: want its own size, whole", g.scale, g.cutH)
	}
	// It follows the pointer's offset and is not clamped: the table's own size
	// takes it past the window's right and bottom edges.
	if math.Abs(float64(g.rect.X-(px+blockGhostOffsetX))) > .5 || math.Abs(float64(g.rect.Y-(py+blockGhostOffsetY))) > .5 {
		t.Fatalf("the ghost sits at %+v, want pointer %v,%v plus %v,%v", g.rect, px, py, blockGhostOffsetX, blockGhostOffsetY)
	}
	if g.rect.X+g.rect.W <= 900 && g.rect.Y+g.rect.H <= 1400 {
		t.Fatalf("the table's ghost %+v stays inside the window: the table is the one block that may overflow", g.rect)
	}
	// The ghost carries the whole table, not a window-tall crop: its last rows,
	// below the window's share, still show the grid and its text.
	img := h.tt.Image()
	if ink := darkPixels(img, ui.Rect{X: g.rect.X, Y: g.rect.Y + g.rect.H - 80, W: g.rect.W, H: 60}, ghostInkLimit); ink == 0 {
		t.Fatalf("the ghost is blank in its last rows: only the window-tall part was carried")
	}
}

// ghostTableDoc returns a table of cols columns: enough of them to stand wider
// than the page column, so a ghost that copies the grid has columns its slot
// never showed.
func ghostTableDoc(cols int) string {
	var b strings.Builder
	b.WriteString("|")
	for c := 0; c < cols; c++ {
		fmt.Fprintf(&b, " c%d |", c)
	}
	b.WriteString("\n|")
	for c := 0; c < cols; c++ {
		b.WriteString(" --- |")
	}
	b.WriteString("\n|")
	for c := 0; c < cols; c++ {
		fmt.Fprintf(&b, " v%d |", c)
	}
	b.WriteString("\n")
	return b.String()
}

// ghostTableDocLast is ghostTableDoc with a marker in its last column, so a
// test can read a column the slot has scrolled out of sight.
func ghostTableDocLast(cols int, last string) string {
	var b strings.Builder
	b.WriteString("|")
	for c := 0; c < cols-1; c++ {
		fmt.Fprintf(&b, " c%d |", c)
	}
	fmt.Fprintf(&b, " %s |\n|", last)
	for c := 0; c < cols; c++ {
		b.WriteString(" --- |")
	}
	b.WriteString("\n|")
	for c := 0; c < cols-1; c++ {
		fmt.Fprintf(&b, " v%d |", c)
	}
	fmt.Fprintf(&b, " %s |\n", last)
	return b.String()
}

// A table wider than its column drags as the whole grid: the ghost is l.geom.w
// wide, not the width of the slot the table scrolls inside, and it may leave
// the window (docs/block-drag-confinement.md).
func TestAWideTablesGhostIsTheWholeGrid(t *testing.T) {
	const cols = 12
	h := newSizedDropHarness(t, ghostTableDoc(cols), 900, 700)
	l := h.e.leafAt(0)
	if l == nil || l.kind != kTable || l.geom == nil {
		t.Fatal("the fixture lost its table")
	}
	if l.geom.w <= tableViewportWidth(l) || l.geom.w <= 900 {
		t.Fatalf("the table is %v wide in a %v slot: the fixture no longer proves the grid is wider than the viewport", l.geom.w, tableViewportWidth(l))
	}
	px, py := h.e.elemRect.X+h.e.colX+60, h.e.elemRect.Y+300
	dragBlockTo(h, l.lineStart, px, py)
	g := h.e.blockDrag.ghost
	if g.canvas == nil {
		t.Fatal("the drag shows no ghost")
	}
	box, ok := h.e.blockGhostBox()
	if !ok {
		t.Fatal("the table has no ghost box")
	}
	if math.Abs(float64(box.X-tableContentX(l))) > .5 || math.Abs(float64(box.W-l.geom.w)) > .5 || math.Abs(float64(box.H-l.h)) > .5 {
		t.Fatalf("the ghost box is %+v, want the grid at its content origin %v: %vx%v", box, tableContentX(l), l.geom.w, l.h)
	}
	if math.Abs(float64(g.rect.W-l.geom.w)) > .5 || math.Abs(float64(g.rect.H-l.h)) > .5 {
		t.Fatalf("the ghost is %vx%v, want the whole table %vx%v", g.rect.W, g.rect.H, l.geom.w, l.h)
	}
	if g.scale != 1 || g.cutH {
		t.Fatalf("the table's ghost shows at scale %v, cut %v: want the whole grid", g.scale, g.cutH)
	}
	if math.Abs(float64(g.rect.X-(px+blockGhostOffsetX))) > .5 {
		t.Fatalf("the ghost sits at x=%v, want pointer %v plus %v", g.rect.X, px, blockGhostOffsetX)
	}
	if g.rect.X+g.rect.W <= 900 {
		t.Fatalf("the table's ghost ends at %v, inside the 900-wide window: a wide table may overflow it", g.rect.X+g.rect.W)
	}
	// The bitmap covers the whole grid, not the slot's slice of it.
	cw, ch := g.canvas.Size()
	if cw != int(math.Ceil(float64(l.geom.w))) || ch != int(math.Ceil(float64(l.h))) {
		t.Fatalf("the ghost bitmap is %dx%d, want the whole table %vx%v", cw, ch, l.geom.w, l.h)
	}
}

// The ghost copies the columns its slot hid: the frame a wide table painted
// carries them, and the snapshot must not keep the slot's clip. A nine-column
// table is just wider than the 820-DIP column and fits the window when the
// ghost starts near its left edge, so its far edge can be read.
func TestAWideTablesGhostCarriesTheColumnsItsSlotHides(t *testing.T) {
	const cols = 9
	h := newSizedDropHarness(t, ghostTableDocLast(cols, "endmarker"), 900, 700)
	l := h.e.leafAt(0)
	if l == nil || l.kind != kTable || l.geom == nil {
		t.Fatal("the fixture lost its table")
	}
	if l.geom.w <= tableViewportWidth(l) {
		t.Fatalf("the table is %v wide in a %v slot: the fixture no longer proves the slot cuts it", l.geom.w, tableViewportWidth(l))
	}
	// Near the window's left, so the whole ghost is on screen.
	px, py := h.e.elemRect.X+20, h.e.elemRect.Y+300
	dragBlockTo(h, l.lineStart, px, py)
	g := h.e.blockDrag.ghost
	if g.canvas == nil {
		t.Fatal("the drag shows no ghost")
	}
	if g.rect.X+g.rect.W > 900 {
		t.Fatalf("the ghost %+v does not fit the window: the fixture can no longer read its far edge", g.rect)
	}
	// The marker lives in the last column, past the slot's 820-DIP edge. Its
	// ink in the ghost's far strip is what a slot-cut ghost would not have.
	img := h.tt.Image()
	strip := ui.Rect{X: g.rect.X + g.rect.W - 40, Y: g.rect.Y + 34, W: 34, H: g.rect.H - 44}
	if ink := darkPixels(img, strip, ghostInkLimit); ink == 0 {
		t.Fatalf("the ghost is blank in its last 40 DIP (%+v): the columns the slot hid were cut away", strip)
	}
}

// A scrolled table's ghost still starts at the table's content origin and keeps
// the whole grid: the origin is restored from the horizontal offset, not taken
// from the viewport the scroll moved.
func TestATablesGhostStartsAtItsContentOrigin(t *testing.T) {
	h := newSizedDropHarness(t, ghostTableDoc(12), 900, 700)
	l := h.e.leafAt(0)
	if l == nil || l.kind != kTable || l.geom == nil {
		t.Fatal("the fixture lost its table")
	}
	if !h.e.setBlockHorizontal(l, 160) {
		t.Fatal("the table did not take a horizontal offset")
	}
	h.tt.Frame()
	if math.Abs(float64(l.horizontal.Offset-160)) > .5 {
		t.Fatalf("the table scrolled to %v, want 160", l.horizontal.Offset)
	}
	// Start from a part of the table that is still visible: the block's first
	// line has scrolled off to the left with the content.
	fromX, fromY := h.e.elemRect.X+h.e.colX+300, h.e.elemRect.Y+30
	h.tt.MoveTo(ui.Point{X: fromX, Y: fromY})
	h.tt.Frame()
	px, py := h.e.elemRect.X+h.e.colX+300, h.e.elemRect.Y+300
	pressGrip(h, theGrip(t, h.e, l.lineStart), px, py)
	g := h.e.blockDrag.ghost
	if g.canvas == nil {
		t.Fatal("the drag shows no ghost")
	}
	box, ok := h.e.blockGhostBox()
	if !ok {
		t.Fatal("the table has no ghost box")
	}
	if math.Abs(float64(box.X-tableContentX(l))) > .5 {
		t.Fatalf("the ghost box starts at %v, want the content origin %v (viewport x %v)", box.X, tableContentX(l), blockViewport(l).X)
	}
	if math.Abs(float64(g.rect.W-l.geom.w)) > .5 {
		t.Fatalf("the ghost is %v wide, want the whole table %v: the scroll must not cut it", g.rect.W, l.geom.w)
	}
	if g.scale != 1 || g.cutH {
		t.Fatalf("the table's ghost shows at scale %v, cut %v: want the whole grid", g.scale, g.cutH)
	}
}

// A table whose top has scrolled out of the viewport is still carried whole:
// its box starts at the table's top, not at the first row still on screen, and
// the snapshot keeps the rows above the viewport.
func TestATablesGhostStaysWholeWhenItsTopIsScrolledOut(t *testing.T) {
	h := newDropHarness(t, tableDoc+"\npara text\n", Options{FontSize: 16})
	l := h.e.leafAt(0)
	if l == nil || l.kind != kTable {
		t.Fatal("the fixture lost its table")
	}
	dragBlockTo(h, l.lineStart, h.e.elemRect.X+h.e.colX+60, h.e.elemRect.Y+300)
	if h.e.blockDrag.ghost.canvas == nil {
		t.Fatal("the drag shows no ghost")
	}
	// Scroll the table's top out, keeping its last rows in view; the drag is
	// already in flight, as it has to be to reach the block's grip.
	h.e.scroll.ScrollTo(h.e.scroll.X(), 40)
	h.e.blockDrag.ghost.canvas = nil
	h.e.invalidate()
	h.tt.Frame()
	g := h.e.blockDrag.ghost
	if g.canvas == nil {
		t.Fatal("the drag shows no ghost after the scroll")
	}
	box, ok := h.e.blockGhostBox()
	if !ok {
		t.Fatal("the table has no ghost box")
	}
	if math.Abs(float64(box.Y-l.y)) > .5 || math.Abs(float64(box.H-l.h)) > .5 || math.Abs(float64(box.W-l.geom.w)) > .5 {
		t.Fatalf("the ghost box is %+v, want the table from %v, %v tall: the scroll must not crop its top", box, l.y, l.h)
	}
	if math.Abs(float64(g.rect.W-l.geom.w)) > .5 || math.Abs(float64(g.rect.H-l.h)) > .5 {
		t.Fatalf("the ghost is %vx%v, want the whole table %vx%v", g.rect.W, g.rect.H, l.geom.w, l.h)
	}
	if g.scale != 1 || g.cutH {
		t.Fatalf("the table's ghost shows at scale %v, cut %v: the scroll must not shrink or crop it", g.scale, g.cutH)
	}
	if cw, ch := g.canvas.Size(); cw != int(math.Ceil(float64(l.geom.w))) || ch != int(math.Ceil(float64(l.h))) {
		t.Fatalf("the ghost bitmap is %dx%d, want the whole table %vx%v", cw, ch, l.geom.w, l.h)
	}
	// The top of the bitmap is the table's top, above the viewport: the header
	// row's text there proves the snapshot kept what the scroll hid.
	img := h.tt.Image()
	if ink := darkPixels(img, ui.Rect{X: g.rect.X, Y: g.rect.Y, W: g.rect.W, H: 18}, ghostInkLimit); ink == 0 {
		t.Fatal("the ghost's top band is blank: only the rows left in the viewport were carried")
	}
}

// Every block but a table still keeps to the window: its ghost is the size
// blockGhostSize gives it and it is clamped inside the window's margin, however
// far toward the edge the pointer goes. The table's overflow is the exception,
// not a change to how a paragraph or a picture travels.
func TestANonTableGhostStillKeepsToTheWindow(t *testing.T) {
	const winW, winH = 900, 600
	cases := []struct {
		name    string
		src     string
		picture bool
	}{
		{name: "paragraph", src: ghostParagraph},
		{name: "picture", src: "![flat](flat.png)\n\nafter\n", picture: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var h *dropHarness
			var line int
			if tc.picture {
				var hit imageHit
				h, hit = pictureDropHarness(t, tc.src)
				line = hit.leaf.lineStart
			} else {
				h = newDropHarness(t, tc.src, Options{FontSize: 16})
				line = h.e.leafAt(0).lineStart
			}
			// Near the window's bottom-right corner: unclamped, the ghost would
			// run past both edges by the block's own size.
			px, py := h.e.elemRect.X+h.e.elemRect.W-20, h.e.elemRect.Y+h.e.elemRect.H-20
			dragBlockTo(h, line, px, py)
			g := h.e.blockDrag.ghost
			if g.canvas == nil {
				t.Fatal("the drag shows no ghost")
			}
			box, ok := h.e.blockGhostBox()
			if !ok {
				t.Fatal("the block has no ghost box")
			}
			wantW, wantH, wantScale, wantCut := blockGhostSize(box.W, box.H, winW, winH)
			if math.Abs(float64(g.rect.W-wantW)) > .5 || math.Abs(float64(g.rect.H-wantH)) > .5 {
				t.Fatalf("the ghost is %vx%v, want the window's %vx%v", g.rect.W, g.rect.H, wantW, wantH)
			}
			if g.scale != wantScale || g.cutH != wantCut {
				t.Fatalf("the ghost shows at scale %v, cut %v, want %v, %v", g.scale, g.cutH, wantScale, wantCut)
			}
			if g.rect.X < blockGhostMargin-.5 || g.rect.X+g.rect.W > winW-blockGhostMargin+.5 ||
				g.rect.Y < blockGhostMargin-.5 || g.rect.Y+g.rect.H > winH-blockGhostMargin+.5 {
				t.Fatalf("the ghost %+v leaves the %vx%v window or its margins", g.rect, winW, winH)
			}
		})
	}
}

// A block under the cap keeps the size it has: a narrow window gives the ghost
// a cap under the block, and the block is drawn whole, not blown up to it.
func TestABlockUnderTheCapKeepsItsOwnSize(t *testing.T) {
	h := newSizedDropHarness(t, "alpha beta gamma delta\n\nsecond paragraph\n", 240, 400)
	l := h.e.leafAt(0)
	if l == nil {
		t.Fatal("the fixture lost its first block")
	}
	// The column is narrower than the cap this window gives: 160 against 216.
	if maxW := blockGhostShareW * 240; l.w >= maxW {
		t.Fatalf("the block is %v wide, not under the window's %v cap: the fixture no longer proves anything", l.w, maxW)
	}
	dragBlockTo(h, l.lineStart, h.e.elemRect.X+h.e.colX+30, h.e.elemRect.Y+200)
	g := h.e.blockDrag.ghost
	if g.canvas == nil {
		t.Fatal("the drag shows no ghost")
	}
	if g.scale != 1 {
		t.Fatalf("a block under the cap shows at scale %v, want 1", g.scale)
	}
	if math.Abs(float64(g.rect.W-l.w)) > .5 || math.Abs(float64(g.rect.H-l.h)) > .5 {
		t.Fatalf("the ghost is %vx%v, want the block's own %vx%v", g.rect.W, g.rect.H, l.w, l.h)
	}
	if math.Abs(float64(g.rasterW-l.w)) > .5 || math.Abs(float64(g.rasterH-l.h)) > .5 {
		t.Fatalf("the bitmap is %vx%v, want the block's own %vx%v", g.rasterW, g.rasterH, l.w, l.h)
	}
}

// A small window gives the ghost a cap under the block's own width, and the
// ghost still fits inside the window with the margin it keeps from the edge.
// The window's padding is tightened so its column stands over the cap, which
// the default padding of a window this narrow would leave it under.
func TestASmallWindowKeepsTheGhostInsideItsMargins(t *testing.T) {
	const winW, winH = 440, 400
	h := newSizedDropHarnessWith(t, "alpha beta gamma delta\n\nsecond paragraph\n", Options{FontSize: 16, PadX: 20}, winW, winH)
	l := h.e.leafAt(0)
	if l == nil {
		t.Fatal("the fixture lost its first block")
	}
	maxW := blockGhostShareW * winW
	if l.w <= maxW {
		t.Fatalf("the block is %v wide, not over the window's %v cap: the fixture no longer proves the cap gives way", l.w, maxW)
	}
	dragBlockTo(h, l.lineStart, h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+330)
	g := h.e.blockDrag.ghost
	if g.canvas == nil {
		t.Fatal("the drag shows no ghost")
	}
	// The window's share: 396 here, not a constant 560.
	if math.Abs(float64(g.rect.W-maxW)) > .5 {
		t.Fatalf("the ghost is %v wide, want the window's %v cap", g.rect.W, maxW)
	}
	if g.scale <= 0 || g.scale >= 1 {
		t.Fatalf("a block over the cap shows at scale %v, want it shrunk", g.scale)
	}
	if want, got := l.w/l.h, g.rect.W/g.rect.H; math.Abs(float64(got-want)) > .01*float64(want) {
		t.Fatalf("the ghost is %vx%v, not the block's %vx%v shape", g.rect.W, g.rect.H, l.w, l.h)
	}
	if g.cutH {
		t.Fatal("a ghost scaled under the cap was still cut")
	}
	if g.rect.X < blockGhostMargin || g.rect.X+g.rect.W > winW-blockGhostMargin ||
		g.rect.Y < blockGhostMargin || g.rect.Y+g.rect.H > winH-blockGhostMargin {
		t.Fatalf("the ghost %+v leaves the %vx%v window or its margins", g.rect, winW, winH)
	}
}

// A block past the bitmap's cap is rastered whole and shrunk: the bitmap stops
// at the cap, and the ghost is still the whole block, not its top. The window
// is tall enough to reach a block this tall's grip, which sits at its middle.
func TestAHugeBlocksBitmapIsRasteredUnderTheCap(t *testing.T) {
	var src strings.Builder
	src.WriteString("```go\n")
	for i := 0; i < 75; i++ {
		fmt.Fprintf(&src, "line %d of a very tall code block\n", i)
	}
	src.WriteString("```\n")
	h := newSizedDropHarness(t, src.String(), 900, 1400)
	var l *leaf
	for _, cand := range h.e.visibleLeaves {
		if cand.kind == kCode {
			l = cand
			break
		}
	}
	if l == nil {
		t.Fatal("the fixture lost its code block")
	}
	if l.h <= blockGhostRasterCap {
		t.Fatalf("the code block is %v tall, under the %v bitmap cap: the fixture no longer proves anything", l.h, blockGhostRasterCap)
	}
	grip := theGrip(t, h.e, l.lineStart)
	h.tt.MoveTo(ui.Point{X: grip.X + grip.W/2, Y: grip.Y + grip.H/2})
	h.tt.Frame()
	pressGrip(h, grip, h.e.elemRect.X+h.e.colX+60, h.e.elemRect.Y+300)
	h.tt.Frame()
	g := h.e.blockDrag.ghost
	if g.canvas == nil {
		t.Fatal("the drag shows no ghost")
	}
	cw, ch := g.canvas.Size()
	if cw > int(blockGhostRasterCap) || ch > int(blockGhostRasterCap) {
		t.Fatalf("the bitmap is %dx%d, over the %v cap", cw, ch, blockGhostRasterCap)
	}
	if g.rasterH >= l.h {
		t.Fatalf("the bitmap is %v tall for a block of %v: it was not capped", g.rasterH, l.h)
	}
	// The whole block is in it: the ghost keeps the block's shape, and its
	// pixels hold the code's ink rather than a blank.
	if want, got := l.w/l.h, g.rect.W/g.rect.H; math.Abs(float64(got-want)) > .01*float64(want) {
		t.Fatalf("the ghost is %vx%v, not the block's %vx%v shape", g.rect.W, g.rect.H, l.w, l.h)
	}
	if ink := darkestLuma(h.tt.Image(), g.rect); ink > 230 {
		t.Fatalf("the ghost's darkest pixel is %v: the capped bitmap is blank", ink)
	}
}

// A window smaller than the cap and its margins is the one thing still cut: the
// ghost then takes the window's size, and its end fades as it always did.
func TestATinyWindowStillCutsAGhostTooBigForIt(t *testing.T) {
	w, h, scale, cut := blockGhostSize(2000, 3000, 40, 40)
	if !cut {
		t.Fatal("a ghost larger than its window was not cut")
	}
	fit := 40 - 2*blockGhostMargin
	if w > fit || h > fit {
		t.Fatalf("the cut ghost is %vx%v, over the window's %v", w, h, fit)
	}
	if scale <= 0 || scale >= 1 {
		t.Fatalf("the block shows at scale %v, want it shrunk", scale)
	}
	// A window with room for the cap never cuts: the same block fits scaled.
	if w, h, _, cut := blockGhostSize(2000, 3000, 900, 600); cut {
		t.Fatalf("a %vx%v ghost was cut in a 900x600 window", w, h)
	}
}

// A table has the gutter's grip as every block does: it shows on hover, it
// drags the table's whole source as one block, and a click takes the block.
// The table's row and column handles keep their own presses.
func TestATableIsDraggedByItsGutterGrip(t *testing.T) {
	const src = tableDoc + "\npara text\n"
	h := newDropHarness(t, src, Options{FontSize: 16})
	l := h.e.leafAt(0)
	if l == nil || l.kind != kTable {
		t.Fatal("the fixture lost its table")
	}
	// The hovered table shows the handle in the gutter, at its first line.
	box := hoverBlock(h, 0)
	line, ok := h.e.caretRect(l.start)
	if !ok {
		t.Fatal("the table has no first line")
	}
	if want := h.e.elemRect.Y - h.e.scroll.Y() + line.Y + line.H/2; math.Abs(float64(box.Y+box.H/2-want)) > .5 {
		t.Fatalf("the table's grip is centred on %v, want its first line %v", box.Y+box.H/2, want)
	}
	if dots := gripShapes(h.tt.Image(), box); len(dots) != 6 {
		t.Fatalf("the table's grip is %d shapes, want the six dots: %+v", len(dots), dots)
	}

	// The drag carries the whole table: one exact move, one undo step.
	para := h.e.leafAt(len(tableDoc) + 1)
	if para == nil {
		t.Fatal("the fixture lost the paragraph below the table")
	}
	toX := h.e.elemRect.X + h.e.colX + 200
	toY := h.e.elemRect.Y - h.e.scroll.Y() + para.y + para.h + 20
	pressGrip(h, box, toX, toY)
	h.tt.Release(ui.Point{X: toX, Y: toY})
	h.tt.Frame()
	h.tt.Frame()
	want := "para text\n\n" + tableDoc
	if got := h.source(); got != want {
		t.Fatalf("dragging the table wrote %q, want %q", got, want)
	}
	if !h.e.Undo() || h.source() != src {
		t.Fatalf("the table's move was not one undo step: %q", h.source())
	}
	if h.e.Undo() {
		t.Fatal("the table's move took more than one undo step")
	}
	h.tt.Frame()

	// A click on the handle takes the block whole.
	box = hoverBlock(h, 0)
	h.tt.ClickAt(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
	h.tt.Frame()
	if a, z := h.e.selection(); a != 0 || z != len(strings.TrimRight(tableDoc, "\n")) {
		t.Fatalf("the table's grip selected %d..%d, want the whole table 0..%d", a, z, len(strings.TrimRight(tableDoc, "\n")))
	}

	// The table's own handles keep their presses: the grip stood outside them.
	l = h.e.leafAt(0)
	if l == nil || l.geom == nil {
		t.Fatal("the table lost its grid after the moves")
	}
	rowX := h.e.elemRect.X + l.x - 11
	rowY := h.e.elemRect.Y - h.e.scroll.Y() + l.y + (l.geom.rowY[0]+l.geom.rowY[1])/2
	h.tt.Press(ui.Point{X: rowX, Y: rowY}, 0)
	h.tt.Frame()
	if h.e.tableHandleDrag == nil || h.e.blockDrag.from >= 0 {
		t.Fatalf("a press on the table's row handle took table=%v block=%d", h.e.tableHandleDrag != nil, h.e.blockDrag.from)
	}
	h.tt.Release(ui.Point{X: rowX, Y: rowY})
	h.tt.Frame()
	colX := h.e.elemRect.X + l.x + l.geom.colX[1]/2
	colY := h.e.elemRect.Y - h.e.scroll.Y() + l.y - 11
	h.tt.Press(ui.Point{X: colX, Y: colY}, 0)
	h.tt.Frame()
	if h.e.tableHandleDrag == nil {
		t.Fatal("a press on the table's column handle took nothing")
	}
	h.tt.Release(ui.Point{X: colX, Y: colY})
	h.tt.Frame()
}

// A drag always marks the nearest boundary, from its first frame: at the
// block's own place, which still refuses the drop, and at the document's first
// boundary when the pointer is above the first block.
func TestTheBarIsThereFromTheFirstDraggedFrame(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	first := h.e.leafAt(0)
	box := hoverBlock(h, first.lineStart)
	// Over the block's own lines: the drop refuses this boundary.
	toX, toY := h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+first.y+first.h-2
	pressGrip(h, box, toX, toY)
	if bar := h.e.blockDrag.bar; bar.W <= 0 {
		t.Fatal("the drag marks no boundary at the block's own place")
	}
	h.tt.Advance(200 * time.Millisecond)
	bar := h.e.blockDrag.bar
	midX := int(h.e.elemRect.X + bar.X + bar.W/2)
	top := int(h.e.elemRect.Y + bar.Y - h.e.scroll.Y())
	if rows := barRows(h.tt.Image(), midX, top-2, top+int(bar.H)+2, h.e.lk.accent); len(rows) != 2 {
		t.Fatalf("the bar at the block's own place painted rows %v, want two: %v", rows, h.e.lk.accent)
	}

	// Above the first block the bar is clamped to the document's first
	// boundary.
	h2 := newDropHarness(t, proseDoc, Options{FontSize: 16})
	second := h2.e.leafAt(len("first paragraph\n\n"))
	box2 := hoverBlock(h2, second.lineStart)
	pressGrip(h2, box2, h2.e.elemRect.X+h2.e.colX+200, h2.e.elemRect.Y+2)
	want := h2.e.visibleBlocks()[0].top
	if got := h2.e.blockDrag.bar.Y + 1; math.Abs(float64(got-want)) > .5 {
		t.Fatalf("the bar sits at y %v above the first block, want the document's first boundary %v", got, want)
	}
	// The pointer is above the document's text but the drag still marks it.
	h2.tt.Advance(200 * time.Millisecond)
	top2 := int(h2.e.elemRect.Y + h2.e.blockDrag.bar.Y - h2.e.scroll.Y())
	mid2 := int(h2.e.elemRect.X + h2.e.colX + h2.e.colW/2)
	if rows := barRows(h2.tt.Image(), mid2, top2-2, top2+6, h2.e.lk.accent); len(rows) != 2 {
		t.Fatalf("the clamped bar painted rows %v, want two", rows)
	}
}

// The bar is lit: the accent of its line spills a few DIP around it, instead of
// the page colour.
func TestTheBarGlowsAroundItsLine(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	first := h.e.leafAt(0)
	second := h.e.leafAt(len("first paragraph\n\n"))
	box := hoverBlock(h, first.lineStart)
	pressGrip(h, box, h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+second.y+second.h+10)
	h.tt.Advance(200 * time.Millisecond)

	bar := h.e.blockDrag.bar
	img := h.tt.Image()
	accent := h.e.lk.accent
	midX := int(h.e.elemRect.X + bar.X + bar.W/2)
	row := int(h.e.elemRect.Y + bar.Y + 1 - h.e.scroll.Y())
	// The page beside the bar's line, clear of the glow's reach.
	page := img.RGBAAt(int(h.e.elemRect.X)+2, row)
	pageDistance := colorDistance(page, rgba(accent))
	for _, y := range []int{row - 3, row + 4} {
		got := img.RGBAAt(midX, y)
		if got == page {
			t.Fatalf("the pixel %d DIP from the bar is the page colour: the bar does not glow", absInt(y-row))
		}
		if colorDistance(got, rgba(accent)) >= pageDistance {
			t.Fatalf("the pixel %d DIP from the bar is %v, not tinted toward the accent %v", absInt(y-row), got, accent)
		}
	}
}

// The bar moves between boundaries instead of jumping: stepped frame by frame,
// its y passes through values between the two.
func TestTheBarSlidesBetweenBoundaries(t *testing.T) {
	const src = "one\n\ntwo\n\nthree\n\nfour\n"
	h := newDropHarness(t, src, Options{FontSize: 16})
	l0 := h.e.leafAt(0)
	blocks := h.e.visibleBlocks()
	if len(blocks) < 4 {
		t.Fatalf("the fixture is %d blocks, want four", len(blocks))
	}
	box := hoverBlock(h, l0.lineStart)
	// First boundary after the first block: between it and the second.
	pressGrip(h, box, h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+blocks[1].top-1)
	h.tt.Advance(200 * time.Millisecond)
	before := h.e.blockDrag.bar
	img := h.tt.Image()
	midX := int(h.e.elemRect.X + before.X + before.W/2)
	accent := h.e.lk.accent
	lo := int(h.e.elemRect.Y + before.Y - 30)
	hi := int(h.e.elemRect.Y + blocks[3].top + 30)
	y0, ok := brightestBarRow(img, midX, lo, hi, accent)
	if !ok {
		t.Fatal("the bar is not painted at its first boundary")
	}

	// Move the pointer to the boundary above the last block.
	h.tt.MoveTo(ui.Point{X: h.e.elemRect.X + h.e.colX + 200, Y: h.e.elemRect.Y + blocks[3].top - 1})
	h.tt.Frame()
	target := h.e.blockDrag.bar
	if target.Y == before.Y {
		t.Fatalf("the boundary did not change: %v", target)
	}
	wantY := int(h.e.elemRect.Y + target.Y + 1)
	var between []int
	for step := 0; step < 12; step++ {
		h.tt.Advance(20 * time.Millisecond)
		if y, ok := brightestBarRow(h.tt.Image(), midX, lo, hi, accent); ok && y != y0 && y != wantY && (y-y0)*(y-wantY) < 0 {
			between = append(between, y)
		}
	}
	if len(between) == 0 {
		t.Fatalf("the bar jumped from y %d to y %d without an intermediate frame", y0, wantY)
	}
	h.tt.Advance(200 * time.Millisecond)
	final, ok := brightestBarRow(h.tt.Image(), midX, lo, hi, accent)
	if !ok || absInt(final-wantY) > 2 {
		t.Fatalf("the bar settled at y %d, want %d", final, wantY)
	}
}

// assertDragEnded is the state a surface must be in once a drag is over,
// whatever ended it: nothing of the grip, the bar, the card or the drop zone
// left, and the grip back under the pointer.
func assertDragEnded(t *testing.T, h *dropHarness, why string) {
	t.Helper()
	if h.e.blockDrag.from >= 0 || h.e.blockDrag.held || h.e.blockDrag.dragging {
		t.Fatalf("%s left a drag behind: from=%d held=%v dragging=%v", why, h.e.blockDrag.from, h.e.blockDrag.held, h.e.blockDrag.dragging)
	}
	if bar := h.e.blockDrag.bar; bar.W > 0 || bar.H > 0 {
		t.Fatalf("%s left the bar painted: %+v", why, bar)
	}
	if h.e.blockDragLive() {
		t.Fatalf("%s left the drop zone built", why)
	}
	if h.tt.HasText("first paragraph") {
		t.Fatalf("%s left the card drawn", why)
	}
	blocks := h.e.visibleBlocks()
	if len(blocks) == 0 {
		t.Fatalf("%s emptied the document", why)
	}
	// A table shows its own edge handles instead of a grip, so point at a
	// block that does have one.
	last := blocks[0]
	for _, b := range blocks {
		if l := h.e.leafAt(b.start); l != nil && l.kind != kTable {
			last = b
		}
	}
	x, y := h.point(last.start)
	h.tt.MoveTo(ui.Point{X: x, Y: y})
	h.tt.Frame()
	pointer := ui.Point{X: x - h.e.elemRect.X, Y: y - h.e.elemRect.Y + h.e.scroll.Y()}
	if _, l, ok := h.e.blockGrip(pointer); !ok || l == nil || l.lineStart != last.start {
		t.Fatalf("%s left the grip pinned: the handle under the pointer is %v, want the block at %d", why, l, last.start)
	}
}

// assertTheEditorStillTakesInput types and drags again, as a user would after
// a move: text must reach the document and a second drag must work.
func assertTheEditorStillTakesInput(t *testing.T, h *dropHarness, why string) {
	t.Helper()
	h.e.Focus()
	h.tt.Frame()
	before, caret := h.source(), h.e.Caret()
	h.tt.Type("x")
	if h.source() == before || h.e.Caret() == caret {
		t.Fatalf("%s left the document taking no text: source %q, caret %d from %d", why, h.source(), h.e.Caret(), caret)
	}
	typing := h.source()
	blocks := h.e.visibleBlocks()
	if len(blocks) < 2 {
		t.Fatalf("%s left %d blocks", why, len(blocks))
	}
	// The first block, carried past the last one: any document with two blocks
	// moves it.
	box := hoverBlock(h, blocks[0].start)
	// Clear of a table's add-row strip, which is table chrome and takes the
	// pointer for itself.
	toX, toY := h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+blocks[len(blocks)-1].bottom+30
	pressGrip(h, box, toX, toY)
	h.tt.Release(ui.Point{X: toX, Y: toY})
	h.tt.Frame()
	h.tt.Frame()
	if h.source() == typing {
		t.Fatalf("%s left a second drag unable to move a block", why)
	}
	assertDragEnded(t, h, why+" then a second drag")
}

// A block drag can end in places its handle never hears about: the drop zone,
// outside the window, another surface's chrome, or on a table's own handles.
// Every one of them must leave the surface clean, so that the next press and
// the next drag behave as if nothing happened.
func TestAFinishedBlockDragLeavesNothingBehind(t *testing.T) {
	const chrome = "para text\n\n" + tableDoc
	cases := []struct {
		name string
		doc  string
		// start begins the drag; nil presses the grip and carries it to to.
		start func(h *dropHarness, box ui.Rect, to ui.Point)
		end   func(h *dropHarness, box ui.Rect, to ui.Point)
		want  string
	}{
		{
			name: "release over the document",
			doc:  proseDoc,
			end:  func(h *dropHarness, _ ui.Rect, to ui.Point) { h.tt.Release(ui.Point{X: to.X, Y: to.Y}) },
			want: "second paragraph\n\nfirst paragraph\n",
		},
		{
			name: "release on the block's own place",
			doc:  proseDoc,
			end: func(h *dropHarness, _ ui.Rect, _ ui.Point) {
				// Still inside the first block's own lines: the drop refuses.
				h.tt.Release(ui.Point{X: h.e.elemRect.X + h.e.colX + 200, Y: h.e.elemRect.Y + h.e.leafAt(0).y + 4})
			},
			want: proseDoc,
		},
		{
			name: "release outside the window",
			doc:  proseDoc,
			end:  func(h *dropHarness, _ ui.Rect, _ ui.Point) { h.tt.Release(ui.Point{X: -200, Y: 700}) },
			want: proseDoc,
		},
		{
			name: "release over another surface",
			doc:  proseDoc,
			end:  func(h *dropHarness, _ ui.Rect, _ ui.Point) { h.tt.Release(ui.Point{X: 200, Y: 8}) },
			want: proseDoc,
		},
		{
			name: "release over the table's own handles",
			doc:  chrome,
			end: func(h *dropHarness, _ ui.Rect, _ ui.Point) {
				table := h.e.leafAt(len("para text\n\n"))
				h.tt.Release(ui.Point{X: h.e.elemRect.X + table.x - 18 + 7, Y: h.e.elemRect.Y + table.y - h.e.scroll.Y() + 10})
			},
			want: chrome,
		},
		{
			name: "a press that never moved",
			doc:  proseDoc,
			start: func(h *dropHarness, box ui.Rect, _ ui.Point) {
				h.tt.Press(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2}, 0)
			},
			end: func(h *dropHarness, box ui.Rect, _ ui.Point) {
				h.tt.Release(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
			},
			want: proseDoc,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newDropHarness(t, tc.doc, Options{FontSize: 16})
			first := h.e.leafAt(0)
			box := hoverBlock(h, first.lineStart)
			to := ui.Point{X: h.e.elemRect.X + h.e.colX + 200, Y: h.e.elemRect.Y + 400}
			// Somewhere the drop would take the block: past the last block
			// of this document, or over the table.
			blocks := h.e.visibleBlocks()
			to.Y = h.e.elemRect.Y + blocks[len(blocks)-1].bottom + 10
			if tc.doc == chrome {
				to.Y = h.e.elemRect.Y + blocks[1].top + 10
			}
			if tc.start != nil {
				tc.start(h, box, to)
			} else {
				pressGrip(h, box, to.X, to.Y)
			}
			tc.end(h, box, to)
			h.tt.Frame()
			h.tt.Frame()
			if got := h.source(); got != tc.want {
				t.Fatalf("%s wrote %q, want %q", tc.name, got, tc.want)
			}
			assertDragEnded(t, h, tc.name)
			assertTheEditorStillTakesInput(t, h, tc.name)
		})
	}
}

// TestCodeFenceLanguageIsANamedChip: the language word is no longer a paint
// overlay with a generous hit box. It is a real element of the block-action
// family at the block's top-right: 24 DIP high, a name, a tooltip, a Tab stop,
// and the paper plate — and it still toggles the fence's source.
func TestCodeFenceLanguageIsANamedChip(t *testing.T) {
	h := newHarness(t, "```go\nfmt.Println(1)\n```\n")
	h.frame()
	h.frame()
	l := plainCodeLeaf(h)
	if l == nil {
		t.Fatal("the source made no code fence")
	}
	name := "go · " + i18n.EditorSourceAction()
	rect, ok := h.tt.Find(name)
	if !ok {
		t.Fatalf("the language chip is missing by name %q; labels=%v", name, h.tt.Texts())
	}
	info, ok := accessNamed(h.tt, name)
	if !ok {
		t.Fatalf("the language chip has no accessible name; labels=%v", h.tt.Texts())
	}
	if !info.Focusable {
		t.Fatal("the language chip is not a Tab stop")
	}
	if info.Description != name {
		t.Fatalf("language chip tooltip = %q, want %q", info.Description, name)
	}
	if rect.H != actionbutton.DefaultSize {
		t.Fatalf("language chip height = %v, want %v", rect.H, actionbutton.DefaultSize)
	}
	want := ui.Rect{
		X: h.e.elemRect.X + l.x + l.w - blockactions.DefaultPadding - rect.W,
		Y: h.e.elemRect.Y - h.e.scroll.Y() + l.y + blockactions.DefaultPadding,
		W: rect.W, H: actionbutton.DefaultSize,
	}
	if !rectNear(rect, want) {
		t.Fatalf("language chip = %+v, want the block's top-right anchor %+v", rect, want)
	}
	// The chip's visible text is the language itself (§24c: a language is a
	// noun), not an icon.
	if !h.tt.HasText("go") {
		t.Fatalf("the chip does not show the language; texts=%v", h.tt.Texts())
	}
	// It sits in a panel on the page, so it wears the paper plate: the page's
	// paper at 72 % over the panel, not the over-media plate a picture uses.
	fill := rgbaAt(h.tt.Image(), int(rect.X)+2, int(rect.Y+rect.H/2))
	wantFill := theme.Paper(false).Alpha(actionbutton.FillOpacity).Over(h.e.lk.panel)
	if fill != wantFill {
		t.Fatalf("language chip fill = %+v, want the paper plate %+v", fill, wantFill)
	}
	caret := h.e.Caret()
	h.tt.ClickAt(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
	h.frame()
	h.frame()
	if h.e.Caret() != caret {
		t.Fatalf("the chip moved the caret from %d to %d", caret, h.e.Caret())
	}
	l = plainCodeLeaf(h)
	if l == nil || l.view == nil || !strings.Contains(l.view.disp.text, "```") {
		t.Fatal("the language chip did not show the fence's source")
	}
	// The same chip closes it again.
	rect, ok = h.tt.Find(name)
	if !ok {
		t.Fatalf("the language chip is missing in the source view; labels=%v", h.tt.Texts())
	}
	h.tt.ClickAt(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
	h.frame()
	h.frame()
	l = plainCodeLeaf(h)
	if l == nil || l.view == nil || strings.Contains(l.view.disp.text, "```") {
		t.Fatal("the language chip did not bring the code back")
	}
}
