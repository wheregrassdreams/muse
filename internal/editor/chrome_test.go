package editor

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	paragraphui "github.com/wheregrassdreams/tarn/internal/editor/blocks/paragraph"
	"github.com/wheregrassdreams/tarn/internal/editor/feedback"
	"github.com/wheregrassdreams/tarn/internal/editor/render"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCursorOverTasksAndLinks checks the pointer's shape where it rests: a
// hand over a task's check box and over a link, an I-beam over plain text.
func TestCursorOverTasksAndLinks(t *testing.T) {
	h := newHarness(t, "- [ ] todo\n\n[link](https://example.com) text")

	task := h.e.leaves[0]
	tx := h.e.colX + h.e.lk.size*itemIndent - h.e.lk.size*0.9
	ty := task.y + h.e.lk.size*0.8
	h.tt.MoveTo(ui.Point{X: tx, Y: ty})
	h.frame()
	if got := h.tt.Cursor(); got != s.CursorPointer {
		t.Fatalf("cursor over the check box = %v, want pointer", got)
	}

	para := blocks(h.e)[1]
	lx, ly := h.e.colX+20, para.y+10
	if h.e.linkAt(h.e.hitTest(lx, ly)) == "" {
		t.Fatal("the test's pointer is not on the link")
	}
	h.tt.MoveTo(ui.Point{X: lx, Y: ly})
	h.frame()
	if got := h.tt.Cursor(); got != s.CursorPointer {
		t.Fatalf("cursor over the link = %v, want pointer", got)
	}

	h.tt.MoveTo(ui.Point{X: h.e.colX + 700, Y: ly})
	h.frame()
	if got := h.tt.Cursor(); got != s.CursorText {
		t.Fatalf("cursor over the text = %v, want text", got)
	}
}

// TestGutterColumnNumbers pins the one column's arithmetic: where it starts,
// how wide it is, the fixed slot gap, and the exact x each slot gets.
func TestGutterColumnNumbers(t *testing.T) {
	e := &Editor{}
	e.colX = 240
	e.lk.size = 16
	column := e.gutterColumn()
	foldSize := paragraphui.ChevronSize(16)
	wantWidth := foldSize + gutterSlotGap + blockGripW
	if column.W != wantWidth {
		t.Fatalf("column width = %v, want fold %v + gap %v + handle %v = %v",
			column.W, foldSize, gutterSlotGap, blockGripW, wantWidth)
	}
	wantX := float32(math.Round(float64(240 - gutterTextGap - wantWidth)))
	if column.X != wantX {
		t.Fatalf("column x = %v, want %v", column.X, wantX)
	}
	if column.Gap != gutterSlotGap {
		t.Fatalf("column gap = %v, want %v", column.Gap, gutterSlotGap)
	}
	slots := column.slots(120, foldSize)
	if slots.Handle.X != column.X || slots.Handle.W != blockGripW || slots.Handle.H != blockGripH {
		t.Fatalf("handle slot = %+v, want x %v, %vx%v", slots.Handle, column.X, blockGripW, blockGripH)
	}
	if slots.Fold.X != column.X+blockGripW+column.Gap || slots.Fold.W != foldSize || slots.Fold.H != foldSize {
		t.Fatalf("fold slot = %+v, want x %v, %vx%v", slots.Fold, column.X+blockGripW+column.Gap, foldSize, foldSize)
	}
	t.Logf("column x=%.1f width=%.1f gap=%.1f; handle x=%.1f..%.1f; fold x=%.1f..%.1f (DIP)",
		column.X, column.W, column.Gap,
		slots.Handle.X, slots.Handle.X+slots.Handle.W,
		slots.Fold.X, slots.Fold.X+slots.Fold.W)
}

// TestGutterSlotsNeverOverlap: whatever the anchor line or the fold size, the
// fold keeps the inner slot and the handle the outer one, with the column's
// fixed gap between their boxes and one shared vertical centre.
func TestGutterSlotsNeverOverlap(t *testing.T) {
	e := &Editor{}
	e.colX = 900
	for _, body := range []float32{8, 16, 24} {
		e.lk.size = body
		column := e.gutterColumn()
		foldSize := paragraphui.ChevronSize(body)
		for _, anchor := range []float32{0, 7.25, 120, 1099.5} {
			for _, size := range []float32{foldSize * 0.5, foldSize} {
				slots := column.slots(anchor, size)
				if slots.Handle.X+slots.Handle.W > slots.Fold.X {
					t.Fatalf("body %v anchor %v size %v: handle %+v reaches the fold %+v", body, anchor, size, slots.Handle, slots.Fold)
				}
				if got := slots.Fold.X - (slots.Handle.X + slots.Handle.W); got < column.Gap || (size == foldSize && math.Abs(float64(got-column.Gap)) > 0.001) {
					t.Fatalf("body %v anchor %v size %v: slot gap = %v, want %v at the fold's own size and never less", body, anchor, size, got, column.Gap)
				}
				if hc, fc := slots.Handle.Y+slots.Handle.H/2, slots.Fold.Y+slots.Fold.H/2; hc != anchor || fc != anchor {
					t.Fatalf("body %v anchor %v size %v: centres = %v and %v, want both on the anchor", body, anchor, size, hc, fc)
				}
				if slots.Handle.X < column.X || slots.Fold.X+slots.Fold.W > column.X+column.W {
					t.Fatalf("body %v anchor %v size %v: slots %+v and %+v leave the column %+v", body, anchor, size, slots.Handle, slots.Fold, column)
				}
			}
		}
	}
}

func handleColumnDoc() (string, map[string]int) {
	at := map[string]int{}
	var b strings.Builder
	b.WriteString("# Heading\n\n")
	at["heading"] = 0
	b.WriteString("paragraph text\n\n")
	at["paragraph"] = b.Len() - len("paragraph text\n\n")
	b.WriteString("- list one\n- list two\n\n")
	at["list"] = b.Len() - len("- list one\n- list two\n\n")
	b.WriteString("| a | b |\n| --- | --- |\n| c | d |\n\n")
	at["table"] = b.Len() - len("| a | b |\n| --- | --- |\n| c | d |\n\n")
	b.WriteString("```go\ncode line\n```\n")
	at["code"] = b.Len() - len("```go\ncode line\n```\n")
	at["codeText"] = at["code"] + len("```go\n")
	return b.String(), at
}

// TestEveryBlockUsesTheOneColumn: a heading, a paragraph, an indented list, a
// table and a code fence all take their handle x from the published column,
// even though their own left edges and indents differ.
func TestEveryBlockUsesTheOneColumn(t *testing.T) {
	src, at := handleColumnDoc()
	h := newDropHarness(t, src, Options{FontSize: 16})
	column := h.e.gutterColumn()
	if column.X < 0 {
		t.Fatalf("fixture has no column: %+v", column)
	}
	seen := map[string]ui.Rect{}
	for _, name := range []string{"heading", "paragraph", "list", "table", "code"} {
		l := h.e.blockLeafAt(at[name])
		if l == nil {
			t.Fatalf("%s: no leaf at %d", name, at[name])
		}
		r, ok := h.e.blockGripRect(l)
		if !ok {
			t.Fatalf("%s: no handle", name)
		}
		if r.X != column.X || r.W != blockGripW {
			t.Fatalf("%s: handle = %+v, want x %v width %v from the column", name, r, column.X, blockGripW)
		}
		seen[name] = r
	}
	if h.e.leafAt(at["list"]).x <= h.e.colX {
		t.Fatalf("the list is not indented, so the fixture proves nothing")
	}
	if h.e.leafAt(at["table"]).x != h.e.colX {
		t.Fatalf("the table is not on the text column")
	}
	// The heading's fold and handle share the column, fold inside, handle out.
	heading := h.e.blockLeafAt(at["heading"])
	fx, _, fw, ok := h.e.foldChevronRect(heading)
	if !ok {
		t.Fatal("the heading has no fold control")
	}
	handle := seen["heading"]
	if got := fx - (handle.X + handle.W); math.Abs(float64(got-column.Gap)) > 0.001 {
		t.Fatalf("fold x %v clears the handle by %v, want the column gap %v", fx, got, column.Gap)
	}
	if fx+fw != column.X+column.W {
		t.Fatalf("fold right = %v, want the column's inner edge %v", fx+fw, column.X+column.W)
	}
}

// TestCompactColumnYieldsTheHandleToTheFold: in a window too narrow for both
// slots, a foldable heading keeps the fold and suppresses its handle, so the
// fold can never be drawn over. A block that cannot fold keeps its handle in
// the same compact column.
func TestCompactColumnYieldsTheHandleToTheFold(t *testing.T) {
	src := "# Head\n\nbody text\n"
	h := newSizedDropHarnessWith(t, src, Options{FontSize: 16, PadX: 20}, 440, 220)
	column := h.e.gutterColumn()
	if !column.Compact {
		t.Fatalf("fixture's column is not compact: %+v", column)
	}
	heading := h.e.blockLeafAt(0)
	if heading == nil || heading.kind != kHeading {
		t.Fatal("fixture lost its heading")
	}
	if _, _, _, ok := h.e.foldChevronRect(heading); !ok {
		t.Fatal("the foldable heading lost its fold in the compact column")
	}
	if _, ok := h.e.blockGripRect(heading); ok {
		t.Fatal("the compact column drew a handle over the heading's fold")
	}
	body := h.e.blockLeafAt(strings.Index(src, "body text"))
	if body == nil {
		t.Fatal("fixture lost its body paragraph")
	}
	r, ok := h.e.blockGripRect(body)
	if !ok {
		t.Fatal("a non-folding block lost its handle in the compact column")
	}
	if r.X != column.X || r.W != blockGripW {
		t.Fatalf("compact handle = %+v, want x %v width %v", r, column.X, blockGripW)
	}
}

func controlDoc() string {
	var b strings.Builder
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&b, "第 %d 段，用来把控件推到下面去。\n\n", i)
	}
	b.WriteString("```go\nfmt.Println(\"hi\")\n```\n\n")
	b.WriteString("```mermaid\ngraph TD\n  A --> B\n```\n\n")
	b.WriteString("- [ ] 一件事\n\n| 甲 | 乙 |\n| --- | --- |\n| a | b |\n\n![图](a.png)\n\n")
	for i := 0; i < 8; i++ {
		fmt.Fprintf(&b, "尾段 %d，给控件下面留出余地：块缩小不该是移动视图的那个原因。\n\n", i)
	}
	return b.String()
}

// TestBlockControlsLeaveTheCaretAndTheViewAlone: the controls a block
// carries — a task's box, a diagram's source, a table's or a picture's tag —
// change what the block shows, and nothing else. They do not move the caret,
// they do not scroll the view back to it, and pressing one twice leaves the
// block as it was found.
//
// This is the mistake this package made three times: a control that acts on
// a block ends up moving the text's caret, because the caret is the one
// piece of state every path reaches for (see docs/editor-model.md §6).
func TestBlockControlsLeaveTheCaretAndTheViewAlone(t *testing.T) {
	src := controlDoc()
	for _, c := range []struct {
		name    string
		press   func(h *harness) bool
		on, off func(h *harness) bool
		// entersText is the one control whose effect is text: a picture's
		// source action puts the caret on the block's Markdown line.
		entersText bool
	}{
		{"task-box", pressTaskBox, hasChecked, hasUnchecked, false},
		{"code-label", pressCodeLabel, codeShowsSource, codeHidesSource, false},
		{"diagram-source", pressDiagram, diagramShowsSource, diagramDrawn, false},
		{"table-tag", pressTableTag, tableShowsSource, tableDraws, false},
		{"picture-tag", pressPictureTag, pictureShowsSource, pictureDraws, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t, src)
			h.caretAt(0)
			h.frame()
			// The view goes where the controls are, with room below them
			// (a block that shrinks must not be what moves the view), and
			// the caret stays at the top, off the screen: that is where a
			// person's eyes are when they click one.
			target := blockOfKind(h, kCode)
			if c.name == "diagram-source" {
				target = mermaidLeaf(h)
			}
			h.e.scroll.ScrollTo(h.e.scroll.X(), target.y-25)
			if c.name == "picture-tag" {
				for _, l := range h.e.leaves {
					if h.e.pictureBlock(l) {
						h.e.scroll.ScrollTo(h.e.scroll.X(), l.y-100)
						break
					}
				}
			}
			h.frame()
			caret, scroll := h.e.Caret(), h.e.scroll.Y()
			for i, want := range []func(*harness) bool{c.on, c.off} {
				if !c.press(h) {
					t.Fatal("no control to press")
				}
				h.frame()
				h.frame()
				if c.entersText {
					// The control opens the block's own text: the caret goes
					// onto its line and stays there, rather than away.
					if l := pictureLeaf(h); l == nil || h.e.Caret() < l.lineStart || h.e.Caret() > l.end {
						t.Fatalf("press %d put the caret at %d, outside the block it entered", i+1, h.e.Caret())
					}
				} else if h.e.Caret() != caret {
					t.Fatalf("press %d moved the caret: %d -> %d", i+1, caret, h.e.Caret())
				}
				if h.e.scroll.Y() != scroll {
					t.Fatalf("press %d scrolled the view: %.1f -> %.1f", i+1, scroll, h.e.scroll.Y())
				}
				if !want(h) {
					t.Fatalf("press %d did not change what the block shows", i+1)
				}
			}
		})
	}
}

func pressTaskBox(h *harness) bool {
	for _, l := range h.e.leaves {
		if it, ok := l.innerItem(); ok && it.task != 0 {
			x := h.e.colX + h.e.indentOf(l.conts) - h.e.lk.size*0.9
			h.tt.ClickAt(ui.Point{X: x, Y: l.y + h.e.lk.size*0.8 - h.e.scroll.Y()})
			return true
		}
	}
	return false
}

func pressCodeLabel(h *harness) bool {
	l := plainCodeLeaf(h)
	if l == nil {
		return false
	}
	name := l.language() + " · " + i18n.EditorSourceAction()
	r, ok := h.tt.Find(name)
	if !ok {
		return false
	}
	h.tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	return true
}

// codeShowsSource: the block shows its fence and its lines.
func codeShowsSource(h *harness) bool {
	l := plainCodeLeaf(h)
	return l != nil && l.view != nil && strings.Contains(l.view.disp.text, "```")
}

func codeHidesSource(h *harness) bool {
	l := plainCodeLeaf(h)
	return l != nil && l.view != nil && !strings.Contains(l.view.disp.text, "```")
}

// plainCodeLeaf is the document's non-Mermaid fence: the one whose language
// chip is its source control.
func plainCodeLeaf(h *harness) *leaf {
	for _, l := range h.e.leaves {
		if l.kind == kCode && l.fenced && !isMermaid(l) {
			return l
		}
	}
	return nil
}

// mermaidLeaf is the document's Mermaid fence.
func mermaidLeaf(h *harness) *leaf {
	for _, l := range h.e.leaves {
		if isMermaid(l) {
			return l
		}
	}
	return nil
}

func pressDiagram(h *harness) bool {
	if mermaidLeaf(h) == nil {
		return false
	}
	label := "mermaid · " + i18n.EditorSourceAction()
	if h.e.sourceOpen(mermaidLeaf(h)) {
		label = "mermaid · " + i18n.EditorChartAction()
	}
	r, ok := h.tt.Find(label)
	if !ok {
		return false
	}
	h.tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	return true
}

func pressTableTag(h *harness) bool {
	l := blockOfKind(h, kTable)
	if l == nil {
		// Open already: the block is a block of lines, found by its line.
		if i := h.e.blockAt(h.e.sourceAt); h.e.sourceOK && i >= 0 {
			l = h.e.leaves[i]
		}
	}
	if l == nil {
		return false
	}
	h.tt.MoveTo(ui.Point{X: l.x + 40, Y: l.y + 20 - h.e.scroll.Y()})
	h.frame()
	r, ok := h.tt.Find(i18n.EditorSourceAction())
	if !ok {
		return false
	}
	h.tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	return true
}

// pictureSourceAction hovers the drawn picture and returns the window box of
// its source action, which the shared row shows only while the picture is under
// the pointer.
func pictureSourceAction(h *harness, p *leaf) (ui.Rect, bool) {
	for _, hit := range h.e.imageHits {
		if hit.leaf == nil || hit.leaf.lineStart != p.lineStart {
			continue
		}
		h.tt.MoveTo(ui.Point{X: hit.box.X + hit.box.W/2, Y: hit.box.Y + hit.box.H/2 - h.e.scroll.Y()})
		h.frame()
		return h.tt.Find(i18n.EditorSourceAction())
	}
	return ui.Rect{}, false
}

// pictureLeaf returns the document's picture block, if it has one.
func pictureLeaf(h *harness) *leaf {
	var p *leaf
	for _, l := range h.e.leaves {
		if h.e.pictureBlock(l) {
			p = l
		}
	}
	return p
}

func pressPictureTag(h *harness) bool {
	p := pictureLeaf(h)
	if p == nil {
		return false
	}
	// The picture carries the shared action row in both states: when its
	// source shows, the drawing below the tag keeps the row as the way back.
	r, ok := pictureSourceAction(h, p)
	if !ok {
		return false
	}
	h.tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	return true
}

func hasChecked(h *harness) bool   { return strings.Contains(h.e.Source(), "[x] 一件事") }
func hasUnchecked(h *harness) bool { return strings.Contains(h.e.Source(), "[ ] 一件事") }

func diagramShowsSource(h *harness) bool {
	l := mermaidLeaf(h)
	return l != nil && l.view != nil && l.view.diagramModel == nil && strings.Contains(l.view.disp.text, "```")
}

func diagramDrawn(h *harness) bool {
	l := mermaidLeaf(h)
	return l != nil && l.view != nil && l.view.diagramModel != nil
}

func tableShowsSource(h *harness) bool {
	for _, l := range h.e.leaves {
		if l.kind == kRaw && strings.HasPrefix(strings.TrimSpace(h.e.Source()[l.start:l.end]), "|") {
			return true
		}
	}
	return false
}

func tableDraws(h *harness) bool {
	l := blockOfKind(h, kTable)
	return l != nil && l.tab != nil
}

func pictureShowsSource(h *harness) bool {
	for _, l := range h.e.leaves {
		if h.e.pictureBlock(l) && l.view != nil && strings.Contains(l.view.disp.text, "![") {
			return true
		}
	}
	return false
}

func pictureDraws(h *harness) bool {
	n := 0
	for _, l := range h.e.leaves {
		if h.e.pictureBlock(l) && l.view != nil && l.view.disp.text == objectRune {
			n++
		}
	}
	return n == 1
}

// quietFocusDoc puts a table and a picture well down a long document, so a
// press on either can only leave the view alone if the focus it gives back
// does not also reveal the editor (mygo #1629, #1660).
func quietFocusDoc(t *testing.T) (*dropHarness, int, int) {
	t.Helper()
	dir, name := writePicture(t, 160, 80, color.RGBA{R: 90, G: 120, B: 150, A: 255})
	var b strings.Builder
	for i := 0; i < 24; i++ {
		fmt.Fprintf(&b, "第 %d 段，用来把表格推到下面去。\n\n", i)
	}
	tableAt := b.Len()
	b.WriteString("| 甲 | 乙 |\n| --- | --- |\n| a | b |\n| c | d |\n\n")
	for i := 0; i < 6; i++ {
		fmt.Fprintf(&b, "表后 %d 段，给控件下面留出余地。\n\n", i)
	}
	imageAt := b.Len()
	b.WriteString("![图](" + name + ")\n\n")
	for i := 0; i < 16; i++ {
		fmt.Fprintf(&b, "尾段 %d，给控件下面留出余地。\n\n", i)
	}
	h := newDropHarness(t, b.String(), Options{FontSize: 16, BaseDir: dir})
	quietCaret(h, 0)
	h.tt.Frame()
	return h, tableAt, imageAt
}

// quietCaret puts the caret at off, as a click would, and lets the view reveal
// it before a test scrolls somewhere else.
func quietCaret(h *dropHarness, off int) {
	h.e.dropPhantom()
	h.e.setSessionSelection(off, off)
	h.e.wantReveal = true
	h.tt.Frame()
}

// quietScroll puts the document at y and lets two frames settle it: the first
// reads the new offset, the second the one the layout made from it.
func quietScroll(h *dropHarness, y float32) float32 {
	h.e.scroll.ScrollTo(h.e.scroll.X(), y)
	h.tt.Frame()
	h.tt.Frame()
	return h.e.scroll.Y()
}

// quietLeaf is the leaf starting at off, laid out by the last frame.
func quietLeaf(t *testing.T, h *dropHarness, off int) *leaf {
	t.Helper()
	l := h.e.leafAt(off)
	if l == nil {
		t.Fatalf("no leaf at %d", off)
	}
	return l
}

// TestAPressOnTheAddRowControlKeepsTheView: the plus under a table's last row
// gives the keyboard back without scrolling the page to the editor's top.
func TestAPressOnTheAddRowControlKeepsTheView(t *testing.T) {
	h, tableAt, _ := quietFocusDoc(t)
	tab := quietLeaf(t, h, tableAt)
	if tab.kind != kTable {
		t.Fatalf("the fixture's table is a %v leaf", tab.kind)
	}
	quietCaret(h, tableAt)
	h.tt.Frame()
	before := quietScroll(h, tab.y+5)
	if before < 500 {
		t.Fatalf("the test window is not scrolled well down: %.1f", before)
	}
	x := h.e.elemRect.X + tab.x + 20
	y := h.e.elemRect.Y + tab.y + tab.h + 8
	h.tt.ClickAt(ui.Point{X: x, Y: y})
	h.tt.Frame()
	h.tt.Frame()
	if h.e.scroll.Y() != before {
		t.Fatalf("the add-row control scrolled the view: %.1f -> %.1f", before, h.e.scroll.Y())
	}
	if got := h.e.Caret(); got < tab.lineStart || got > blockEnd(h.e.Source(), tab) {
		t.Fatalf("the add-row control left the caret at %d, outside the table at %d", got, tab.lineStart)
	}
	if !strings.Contains(h.e.Source(), "|   |   |") {
		t.Fatalf("the add-row control did not add a row: %q", h.e.Source())
	}
}

// TestAPressOnARowHandleKeepsTheView: a table's row handle selects the row by
// a press, and the press must not carry the page to the editor's top.
func TestAPressOnARowHandleKeepsTheView(t *testing.T) {
	h, tableAt, _ := quietFocusDoc(t)
	tab := quietLeaf(t, h, tableAt)
	quietCaret(h, tableAt)
	h.tt.Frame()
	before := quietScroll(h, tab.y+5)
	if before < 500 {
		t.Fatalf("the test window is not scrolled well down: %.1f", before)
	}
	x := h.e.elemRect.X + tab.x - 18 + 7
	y := h.e.elemRect.Y + tab.y + (tab.geom.rowY[0]+tab.geom.rowY[1])/2
	h.tt.Press(ui.Point{X: x, Y: y}, 0)
	h.tt.Frame()
	if h.e.tableHandleDrag == nil {
		t.Fatal("the row handle took no press")
	}
	if h.e.scroll.Y() != before {
		t.Fatalf("the row handle scrolled the view: %.1f -> %.1f", before, h.e.scroll.Y())
	}
	h.tt.Release(ui.Point{X: x, Y: y})
	h.tt.Frame()
	if h.e.scroll.Y() != before {
		t.Fatalf("releasing the row handle scrolled the view: %.1f -> %.1f", before, h.e.scroll.Y())
	}
	if got := h.e.Caret(); got < tab.lineStart || got > blockEnd(h.e.Source(), tab) {
		t.Fatalf("the row handle left the caret at %d, outside the table at %d", got, tab.lineStart)
	}
}

// TestAPressOnTheGutterGripKeepsTheView: the grip takes the block whole, and
// the press that starts it leaves the page where the person was reading.
func TestAPressOnTheGutterGripKeepsTheView(t *testing.T) {
	h, tableAt, _ := quietFocusDoc(t)
	tab := quietLeaf(t, h, tableAt)
	before := quietScroll(h, tab.y+200)
	if before < 500 {
		t.Fatalf("the test window is not scrolled well down: %.1f", before)
	}
	target := quietVisibleBlock(t, h)
	px, py := quietBlockPoint(t, h, target.lineStart)
	h.tt.MoveTo(ui.Point{X: px, Y: py})
	h.tt.Frame()
	box, ok := h.e.blockGripRect(target)
	if !ok {
		t.Fatal("the visible block has no grip")
	}
	gx := h.e.elemRect.X + box.X + box.W/2
	gy := h.e.elemRect.Y + box.Y + box.H/2

	h.tt.Press(ui.Point{X: gx, Y: gy}, 0)
	h.tt.Frame()
	if h.e.scroll.Y() != before {
		t.Fatalf("pressing the grip scrolled the view: %.1f -> %.1f", before, h.e.scroll.Y())
	}
	h.tt.Release(ui.Point{X: gx, Y: gy})
	h.tt.Frame()
	h.tt.Frame()
	if h.e.scroll.Y() != before {
		t.Fatalf("clicking the grip scrolled the view: %.1f -> %.1f", before, h.e.scroll.Y())
	}
	if !h.e.blockSelected(target) {
		t.Fatal("clicking the grip did not take its block whole")
	}
	if got := h.e.Caret(); got < target.lineStart || got > blockEnd(h.e.Source(), target) {
		t.Fatalf("the grip's click left the caret at %d, outside the block at %d", got, target.lineStart)
	}
}

// TestAClickThatSelectsABlockKeepsTheView: a press on a picture's body is the
// block-select click, and it must not scroll the page to the block it took.
func TestAClickThatSelectsABlockKeepsTheView(t *testing.T) {
	h, _, imageAt := quietFocusDoc(t)
	pic := quietLeaf(t, h, imageAt)
	if !h.e.pictureBlock(pic) {
		t.Fatal("the fixture's picture is not a picture block")
	}
	before := quietScroll(h, pic.y-100)
	if before < 500 {
		t.Fatalf("the test window is not scrolled well down: %.1f", before)
	}
	if len(h.e.imageHits) == 0 {
		t.Fatal("the picture has no painted hit box")
	}
	hit := h.e.imageHits[0]
	x := h.e.elemRect.X + hit.box.X + hit.box.W/2
	y := h.e.elemRect.Y + hit.box.Y + hit.box.H/2
	h.tt.ClickAt(ui.Point{X: x, Y: y})
	h.tt.Frame()
	h.tt.Frame()
	if h.e.scroll.Y() != before {
		t.Fatalf("selecting the block scrolled the view: %.1f -> %.1f", before, h.e.scroll.Y())
	}
	if !h.e.blockSelected(pic) {
		t.Fatal("a press on the picture did not select its block")
	}
	if got := h.e.Caret(); got < pic.lineStart || got > blockEnd(h.e.Source(), pic) {
		t.Fatalf("the block-select click left the caret at %d, outside the block at %d", got, pic.lineStart)
	}
}

// quietVisibleBlock is the first block whose first line the view shows with
// room around it, so its grip is on screen.
func quietVisibleBlock(t *testing.T, h *dropHarness) *leaf {
	t.Helper()
	for _, l := range h.e.leaves {
		if l.y <= h.e.scroll.Y()+100 || l.y+l.h >= h.e.scroll.Y()+h.e.viewH-100 {
			continue
		}
		if l.tab != nil {
			continue
		}
		return l
	}
	t.Fatal("no block is visible below the table")
	return nil
}

// quietBlockPoint is where the block's first line sits in the window.
func quietBlockPoint(t *testing.T, h *dropHarness, off int) (float32, float32) {
	t.Helper()
	r, ok := h.e.caretRect(off)
	if !ok {
		t.Fatalf("no caret geometry at %d", off)
	}
	return h.e.elemRect.X + r.X + 2, h.e.elemRect.Y + r.Y + r.H/2
}

// caretPaintAlphaAt paints a frame and returns the opacity the caret was
// drawn at, and whether it was drawn at all. It finds the caret's own fill by
// the accent it is painted in and the box the caret reports, so it reads the
// paint, not a second copy of the policy.
func (h *harness) caretPaintAlphaAt(off int) (float32, bool) {
	h.t.Helper()
	h.frame()
	r, ok := h.e.caretRect(off)
	if !ok {
		return 0, false
	}
	w, height := float32(1.75), r.H
	if h.e.blockCaret() {
		block := h.e.blockCaretRect(r)
		w, height = block.W, block.H
	}
	for i := len(h.e.renderScratch.inFront) - 1; i >= 0; i-- {
		ov := h.e.renderScratch.inFront[i]
		if ov.Kind != render.FillOverlay {
			continue
		}
		if ov.Color.R != h.e.lk.caret.R || ov.Color.G != h.e.lk.caret.G || ov.Color.B != h.e.lk.caret.B {
			continue
		}
		if math.Abs(float64(ov.Bounds.H-height)) > .01 {
			continue
		}
		// A block caret's width is the glyph's, and a travelling one
		// interpolates it; the bar caret's width is always the same.
		if !h.e.blockCaret() && math.Abs(float64(ov.Bounds.W-w)) > .01 {
			continue
		}
		return float32(ov.Color.A) / 255, true
	}
	// The smooth cursor's retained overlay flushes its caret directly and
	// clears its scratch entries, so that path has to read the pixels. The
	// document path keeps its scratch as the authority.
	if h.e.smoothCursorOverlayEnabled() {
		return h.caretPixelAlphaAt(off)
	}
	return 0, false
}

// caretPixelAlphaAt is the rendered-pixel fallback for drawings that paint
// directly instead of leaving their overlays in the frame scratch, as the
// smooth cursor's retained overlay does. It reads the caret's ink from the
// painted image around the visual caret box (the interpolated box while a
// smooth move is in flight) and checks the whole viewport for a stray caret
// when the box is empty.
func (h *harness) caretPixelAlphaAt(off int) (float32, bool) {
	h.t.Helper()
	r, ok := h.e.caretRect(off)
	if !ok {
		return 0, false
	}
	transition := h.e.feedbackState.CursorState()
	if transition.Active && transition.RectsSet {
		from := ui.Rect{X: transition.FromRect.X, Y: transition.FromRect.Y, W: transition.FromRect.W, H: transition.FromRect.H}
		to := ui.Rect{X: transition.ToRect.X, Y: transition.ToRect.Y, W: transition.ToRect.W, H: transition.ToRect.H}
		if visual, active := feedback.InterpolateSmoothCursor(transition.Started, h.e.frameClock, feedback.Rect{X: from.X, Y: from.Y, W: from.W, H: from.H}, feedback.Rect{X: to.X, Y: to.Y, W: to.W, H: to.H}); active {
			r = ui.Rect{X: visual.X, Y: visual.Y, W: visual.W, H: visual.H}
		}
	}
	var expected ui.Rect
	if h.e.blockCaret() && h.e.compositionText() == "" {
		block := h.e.blockCaretRect(r)
		expected = ui.Rect{X: h.e.elemRect.X + block.X, Y: h.e.elemRect.Y + block.Y, W: block.W, H: block.H}
	} else {
		expected = ui.Rect{X: h.e.elemRect.X + r.X - .75, Y: h.e.elemRect.Y + r.Y, W: 1.75, H: r.H}
	}
	img := h.tt.Image()
	scan := expandRect(expected, 2)
	if view := h.e.scrollHandle.Bounds(); view.W > 0 && view.H > 0 {
		scan = intersectRect(scan, expandRect(view, 2))
		if outside := countCaretPixels(img, view, h.e.lk.caret) - countCaretPixels(img, scan, h.e.lk.caret); outside != 0 {
			return 1, true
		}
	}
	if countCaretPixels(img, scan, h.e.lk.caret) > 0 {
		return 1, true
	}
	return 0, false
}

func TestCaretStaysSolidWhileTyping(t *testing.T) {
	h := newHarness(t, "")
	const step = 16 * time.Millisecond
	samples := int(3*feedback.CaretBlinkPeriod) / int(step)
	for i := 0; i < samples; i++ {
		h.tt.Type("a")
		h.tt.Advance(step)
		if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); !drawn || alpha != 1 {
			t.Fatalf("typing sample %d at %s: caret alpha=%v drawn=%v, want solid",
				i, time.Duration(i)*step, alpha, drawn)
		}
	}
}

func TestCaretIsSolidForAPeriodAfterAKeyThenBlinks(t *testing.T) {
	h := newHarness(t, "hello world")
	h.e.SetKeymap("default")
	opts := h.e.Options()
	opts.CursorFade = true
	h.e.SetOptions(opts)
	h.caretAt(0)
	h.key(0, ui.KeyRight)
	if h.e.Caret() == 0 {
		t.Fatal("the key did not move the caret")
	}
	// The whole period after the move is solid.
	for elapsed := time.Duration(0); elapsed+16*time.Millisecond < feedback.CaretBlinkPeriod; elapsed += 16 * time.Millisecond {
		h.tt.Advance(16 * time.Millisecond)
		if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); !drawn || alpha != 1 {
			t.Fatalf("at %s after the move: caret alpha=%v drawn=%v, want solid", elapsed+16*time.Millisecond, alpha, drawn)
		}
	}
	// The first blink edge then hides it.
	h.tt.Advance(140 * time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); drawn || alpha != 0 {
		t.Fatalf("past the first blink edge: caret alpha=%v drawn=%v, want hidden", alpha, drawn)
	}
	// The next cycle fades it back in: a partial opacity, not a jump.
	h.tt.Advance(450 * time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); !drawn || alpha <= 0 || alpha >= 1 {
		t.Fatalf("mid fade-in: caret alpha=%v drawn=%v, want a partial fade", alpha, drawn)
	}
	// Away from the edges it is fully visible again.
	h.tt.Advance(82 * time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); !drawn || alpha != 1 {
		t.Fatalf("next visible half: caret alpha=%v drawn=%v, want solid", alpha, drawn)
	}
}

func TestAPressOnTheCaretsOwnSpotRestartsTheSolidPeriod(t *testing.T) {
	h := newHarness(t, "hello world")
	h.e.SetKeymap("default")
	off := 5
	h.caretAt(off)
	// Let the blink hide it first.
	h.tt.Advance(feedback.CaretBlinkPeriod + feedback.CaretFadeDuration + 32*time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(off); drawn || alpha != 0 {
		t.Fatalf("before the press: caret alpha=%v drawn=%v, want hidden", alpha, drawn)
	}
	before, ok := h.e.caretRect(off - 1)
	if !ok {
		t.Fatal("no glyph before the caret")
	}
	after, ok := h.e.caretRect(off)
	if !ok {
		t.Fatal("the caret has no geometry")
	}
	// The right half of the glyph before the caret is the boundary after it,
	// so the press lands on the offset the caret already has.
	x, y := (before.X+after.X)/2+.25, after.Y+after.H/2
	if got := h.e.hitTest(x, y); got != off {
		t.Fatalf("press point maps to offset %d, want %d", got, off)
	}
	h.e.input(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Clicks: 1, X: x, Y: y})
	h.e.input(ui.InputEvent{Kind: ui.InputPointerUp, Button: 0, X: x, Y: y})
	h.frame()
	if got := h.e.Caret(); got != off {
		t.Fatalf("the press moved the caret to %d, want %d", got, off)
	}
	if alpha, drawn := h.caretPaintAlphaAt(off); !drawn || alpha != 1 {
		t.Fatalf("after a press on its own spot: caret alpha=%v drawn=%v, want solid", alpha, drawn)
	}
	// It is still solid a period later, and only then starts to blink.
	h.tt.Advance(feedback.CaretBlinkPeriod + feedback.CaretFadeDuration + 32*time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(off); drawn || alpha != 0 {
		t.Fatalf("a period after the press: caret alpha=%v drawn=%v, want hidden", alpha, drawn)
	}
}

func TestVimBlockSlideIsSolidDuringAndAfterThenBlinks(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 120, 1000, VimWalkOneStop)
	moveVimIntoPicture(t, h, imageAt, VimWalkOneStop)
	// Put the frame clock ahead of wall time, so the slide's timeline is the
	// tester's and every sample lands at a known progress.
	h.tt.Advance(time.Second)
	h.frame()
	sendVim(h, "j")
	destination := h.e.Caret()
	if destination == imageAt {
		t.Fatal("j did not leave the single stop")
	}
	if !h.e.vimSlideActive(time.Now()) {
		t.Fatal("leaving the single stop did not start a slide")
	}
	for h.e.vimSlideActive(time.Now()) {
		if alpha, drawn := h.caretPaintAlphaAt(destination); !drawn || alpha != 1 {
			t.Fatalf("mid-slide: caret alpha=%v drawn=%v, want solid", alpha, drawn)
		}
		h.tt.Advance(8 * time.Millisecond)
	}
	// The frame that lands it is still solid, as is the rest of the period.
	if alpha, drawn := h.caretPaintAlphaAt(destination); !drawn || alpha != 1 {
		t.Fatalf("just landed: caret alpha=%v drawn=%v, want solid", alpha, drawn)
	}
	h.tt.Advance(feedback.CaretBlinkPeriod / 2)
	if alpha, drawn := h.caretPaintAlphaAt(destination); !drawn || alpha != 1 {
		t.Fatalf("half a period after landing: caret alpha=%v drawn=%v, want solid", alpha, drawn)
	}
	h.tt.Advance(feedback.CaretBlinkPeriod/2 + feedback.CaretFadeDuration + 32*time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(destination); drawn || alpha != 0 {
		t.Fatalf("a period after landing: caret alpha=%v drawn=%v, want hidden", alpha, drawn)
	}
}

func TestUnfocusedCaretIsNotPaintedAndReturnsSolid(t *testing.T) {
	h := newHarness(t, "hello")
	h.caretAt(2)
	h.tt.Advance(feedback.CaretBlinkPeriod + feedback.CaretFadeDuration + 32*time.Millisecond)
	if _, drawn := h.caretPaintAlphaAt(2); drawn {
		t.Fatal("a focused, blinking caret should be hidden here")
	}
	h.tt.SetFocused(false)
	if h.e.focused {
		t.Fatal("the editor kept the keyboard focus")
	}
	if _, drawn := h.caretPaintAlphaAt(2); drawn {
		t.Fatal("an unfocused editor painted a caret")
	}
	h.tt.SetFocused(true)
	h.e.Focus()
	if alpha, drawn := h.caretPaintAlphaAt(2); !drawn || alpha != 1 {
		t.Fatalf("on regaining focus: caret alpha=%v drawn=%v, want solid", alpha, drawn)
	}
}

func TestSmoothCursorTravelIsSolidThenBlinks(t *testing.T) {
	h := newHarness(t, "alpha\nbeta\ngamma")
	opts := h.e.Options()
	opts.SmoothCursor = true
	h.e.SetOptions(opts)
	h.e.SetKeymap("vim")
	h.caretAt(0)
	h.frame()
	from := h.e.Caret()
	sendVim(h, "j")
	if !h.e.feedbackState.CursorState().Active {
		t.Fatal("the motion did not start a smooth-cursor travel")
	}
	// The animation starts from wall time when a key arrives; give it the
	// Tester's deterministic frame clock so Advance moves the travel and the
	// follow-up blink is repeatable.
	h.e.feedbackState.BeginCursor(from, h.e.Caret(), h.e.frameClock)
	samples := 0
	for i := 0; i < 30 && h.e.feedbackState.CursorState().Active; i++ {
		samples++
		if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); !drawn || alpha != 1 {
			t.Fatalf("smooth-cursor travel sample %d: caret alpha=%v drawn=%v, want solid", i, alpha, drawn)
		}
		h.tt.Advance(8 * time.Millisecond)
	}
	if samples == 0 {
		t.Fatal("the smooth-cursor travel had no sample")
	}
	if h.e.feedbackState.CursorState().Active {
		t.Fatal("the smooth-cursor travel did not settle")
	}
	if h.e.Caret() == from {
		t.Fatal("the travel did not land")
	}
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); !drawn || alpha != 1 {
		t.Fatalf("just landed: caret alpha=%v drawn=%v, want solid", alpha, drawn)
	}
	h.tt.Advance(feedback.CaretBlinkPeriod + feedback.CaretFadeDuration + 32*time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); drawn || alpha != 0 {
		t.Fatalf("a period after the travel: caret alpha=%v drawn=%v, want hidden", alpha, drawn)
	}
}

func TestReduceMotionStillKeepsTheCaretSolidWhileTyping(t *testing.T) {
	h := newHarness(t, "")
	h.tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	for i := 0; i < 20; i++ {
		h.tt.Type("a")
		h.tt.Advance(16 * time.Millisecond)
		if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); !drawn || alpha != 1 {
			t.Fatalf("typing sample %d with reduced motion: caret alpha=%v drawn=%v, want solid", i, alpha, drawn)
		}
	}
	// Blinking is the state of rest, and reduced motion does not remove it.
	h.tt.Advance(feedback.CaretBlinkPeriod + feedback.CaretFadeDuration + 32*time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); drawn || alpha != 0 {
		t.Fatalf("at rest with reduced motion: caret alpha=%v drawn=%v, want hidden", alpha, drawn)
	}
}

func TestScrollKeepsTheCaretSolid(t *testing.T) {
	h := newHarness(t, strings.Repeat("line\n", 60))
	h.e.SetKeymap("default")
	h.caretAt(len("line\n") * 20)
	// Let the caret blink away first, so the scroll is the only thing that
	// can make it solid again.
	h.tt.Advance(feedback.CaretBlinkPeriod + feedback.CaretFadeDuration + 32*time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); drawn || alpha != 0 {
		t.Fatalf("before the scroll: caret alpha=%v drawn=%v, want hidden", alpha, drawn)
	}
	before := h.e.scroll.Y()
	h.tt.Scroll(ui.Point{X: 200, Y: 200}, 0, 100)
	h.frame()
	if h.e.scroll.Y() == before {
		t.Fatal("the scroll did not move the page")
	}
	// The content box did not move; only the viewport did. The caret is still
	// moving across the screen, so it is solid.
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); !drawn || alpha != 1 {
		t.Fatalf("after the scroll: caret alpha=%v drawn=%v, want solid", alpha, drawn)
	}
	h.tt.Advance(feedback.CaretBlinkPeriod / 2)
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); !drawn || alpha != 1 {
		t.Fatalf("half a period after the scroll: caret alpha=%v drawn=%v, want solid", alpha, drawn)
	}
	h.tt.Advance(feedback.CaretBlinkPeriod/2 + feedback.CaretFadeDuration + 32*time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); drawn || alpha != 0 {
		t.Fatalf("a period after the scroll: caret alpha=%v drawn=%v, want hidden", alpha, drawn)
	}
}

// TestHandleColumnShots renders the one column at two device pixels per DIP:
// the document at rest, one hover per block type, a composite that puts all
// five handles on the column's guide line, and a close-up of a heading whose
// fold and handle are both showing. It is inert without HANDLE_COLUMN_SHOTS.
func TestHandleColumnShots(t *testing.T) {
	dir := os.Getenv("HANDLE_COLUMN_SHOTS")
	if dir == "" {
		t.Skip("HANDLE_COLUMN_SHOTS is unset; the handle-column shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	const scale = 2
	src, at := handleColumnDoc()
	h := newDropHarness(t, src, Options{FontSize: 16})
	h.tt.SetScale(scale)
	h.tt.Frame()
	h.tt.Frame()

	column := h.e.gutterColumn()
	if column.X < 0 {
		t.Fatalf("fixture has no handle column: %+v", column)
	}
	base := cloneRGBA(h.tt.Image())
	var headingFrame *image.RGBA
	var foldRect, handleRect ui.Rect
	handles := map[string]ui.Rect{}
	for _, name := range []string{"heading", "paragraph", "list", "table", "code"} {
		off := at[name]
		pointer := off
		if name == "code" {
			// A fence's own opening line has no caret geometry; hover its
			// first code line, the block's face.
			pointer = at["codeText"]
		}
		x, y := h.point(pointer)
		h.tt.MoveTo(ui.Point{X: x, Y: y})
		h.tt.Frame()
		h.tt.Frame()
		l := h.e.blockLeafAt(off)
		if l == nil {
			t.Fatalf("%s: no block at %d", name, off)
		}
		r, ok := h.e.blockGripRect(l)
		if !ok {
			t.Fatalf("%s: no handle", name)
		}
		if r.X != column.X {
			t.Fatalf("%s: handle x = %v, want the column at %v", name, r.X, column.X)
		}
		handles[name] = r
		img := h.tt.Image()
		box := windowRect(h, r)
		copyPixels(base, img, pixels(box, scale))
		if name == "heading" {
			headingFrame = cloneRGBA(img)
			handleRect = box
			fx, fy, fw, _, ok := foldBox(h)
			if !ok {
				t.Fatal("heading: no fold control")
			}
			foldRect = ui.Rect{X: fx, Y: fy, W: fw, H: fw}
			copyPixels(base, img, pixels(foldRect, scale))
		}
		if err := savePNG(filepath.Join(dir, "hover-"+name+"-2x.png"), img); err != nil {
			t.Fatal(err)
		}
		// The hovered block's handle ink must sit inside its own box, and all
		// blocks must read the same x.
		if got := (r.X + r.W/2); math.Abs(float64(got-(column.X+blockGripW/2))) > 0.001 {
			t.Fatalf("%s: handle centre x = %v, want the column centre", name, got)
		}
	}
	if headingFrame == nil {
		t.Fatal("no heading frame")
	}
	// Both controls show together on the heading: the fold inside, the handle
	// outside, one fixed gap between their boxes and no touching.
	if handleRect.X+handleRect.W >= foldRect.X {
		t.Fatalf("handle %+v touches fold %+v", handleRect, foldRect)
	}
	// A guide at the handle column's centre makes the one line visible.
	guideX := int(math.Round(float64((h.e.elemRect.X + column.X + blockGripW/2) * scale)))
	for y := base.Bounds().Min.Y; y < base.Bounds().Max.Y; y++ {
		for dx := 0; dx < 2; dx++ {
			if x := guideX + dx; x >= base.Bounds().Min.X && x < base.Bounds().Max.X {
				base.SetRGBA(x, y, color.RGBA{R: 0x2e, G: 0xcc, B: 0x71, A: 0xff})
			}
		}
	}
	if err := savePNG(filepath.Join(dir, "handles-one-line-2x.png"), base); err != nil {
		t.Fatal(err)
	}
	// The same pixels narrowed to the handle's slot alone: all five handles,
	// with the guide through their centre. The close-up below shows the fold
	// beside the handle; keeping this crop to the handle excludes the table's
	// own row handles, which are block-specific chrome inside the table.
	strip := ui.Rect{
		X: column.X - 2, Y: 0,
		W: blockGripW + 4, H: float32(base.Bounds().Dy()) / scale,
	}
	if err := savePNG(filepath.Join(dir, "handles-column-strip-2x.png"), crop(base, pixels(strip, scale))); err != nil {
		t.Fatal(err)
	}
	// Close up on the heading's two slots: the fold and the handle, with the
	// gap between them, at two device pixels per DIP.
	zoom := ui.Rect{
		X: min(foldRect.X, handleRect.X) - 14,
		Y: min(foldRect.Y, handleRect.Y) - 14,
		W: foldRect.X + foldRect.W - min(foldRect.X, handleRect.X) + 28,
		H: max(foldRect.Y+foldRect.H, handleRect.Y+handleRect.H) - min(foldRect.Y, handleRect.Y) + 28,
	}
	if err := savePNG(filepath.Join(dir, "fold-handle-close-2x.png"), crop(headingFrame, pixels(zoom, scale))); err != nil {
		t.Fatal(err)
	}
	t.Logf("column x=%.1f width=%.1f gap=%.1f; handle slot x=%.1f..%.1f; fold slot x=%.1f..%.1f (DIP)",
		column.X, column.W, column.Gap,
		handles["heading"].X, handles["heading"].X+handles["heading"].W,
		foldRect.X, foldRect.X+foldRect.W)
}

// windowRect puts a document rect in the window, the scroll applied.
func windowRect(h *dropHarness, r ui.Rect) ui.Rect {
	return ui.Rect{
		X: h.e.elemRect.X + r.X,
		Y: h.e.elemRect.Y + r.Y - h.e.scroll.Y(),
		W: r.W, H: r.H,
	}
}

// foldBox is the heading's fold box in window DIPs.
func foldBox(h *dropHarness) (x, y, size float32, centre ui.Point, ok bool) {
	l := h.e.blockLeafAt(0)
	if l == nil {
		return 0, 0, 0, ui.Point{}, false
	}
	fx, fy, fw, ok := h.e.foldChevronRect(l)
	if !ok {
		return 0, 0, 0, ui.Point{}, false
	}
	return h.e.elemRect.X + fx, h.e.elemRect.Y + fy - h.e.scroll.Y(), fw, ui.Point{}, true
}

// pixels turns a window-DIP box into device pixels at scale.
func pixels(r ui.Rect, scale int) image.Rectangle {
	return image.Rect(
		int(math.Round(float64(r.X*float32(scale)))),
		int(math.Round(float64(r.Y*float32(scale)))),
		int(math.Round(float64((r.X+r.W)*float32(scale)))),
		int(math.Round(float64((r.Y+r.H)*float32(scale)))),
	)
}

func cloneRGBA(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Src)
	return dst
}

func copyPixels(dst, src *image.RGBA, r image.Rectangle) {
	r = r.Intersect(dst.Bounds()).Intersect(src.Bounds())
	if r.Empty() {
		return
	}
	draw.Draw(dst, r, src, r.Min, draw.Src)
}

func crop(src *image.RGBA, r image.Rectangle) *image.RGBA {
	r = r.Intersect(src.Bounds())
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Bounds(), src, r.Min, draw.Src)
	return out
}

func savePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

// rawSourceScrollHarness opens a table whose first row is rowWords words long,
// in a 600-wide column, then shows its Markdown source.
func rawSourceScrollHarness(t *testing.T, rowWords int) (h *harness, raw *leaf, beforeAfterY float32, afterAt int) {
	t.Helper()
	long := strings.Repeat("word ", rowWords)
	src := "before\n\n| head | other |\n| --- | --- |\n| " + long + " | b |\n| short | row |\n\nafter the table\n\nlast line"
	h = newHarness(t, src)
	opts := h.e.Options()
	opts.MaxWidth = 600
	h.e.SetOptions(opts)
	h.frame()
	h.frame()
	if h.e.colW > 700 {
		t.Fatalf("the fixture's column is %.0f wide, want about 600", h.e.colW)
	}
	tableAt := strings.Index(src, "| head")
	table := h.e.leafAt(tableAt)
	if table == nil || table.kind != kTable {
		t.Fatalf("the fixture did not start with a table: %+v", table)
	}
	afterAt = strings.Index(src, "after the table")
	beforeAfterY = h.e.leafAt(afterAt).y
	h.e.toggleSource(table)
	h.frame()
	h.frame()
	raw = rawTableLeaf(h, tableAt)
	if raw == nil || raw.kind != kRaw || !h.e.tableSourceOpen(raw) {
		t.Fatalf("the table did not open as raw source: %+v", raw)
	}
	return h, raw, beforeAfterY, afterAt
}

// rawLineBand is the window band a raw source line is painted in.
func rawLineBand(h *harness, raw *leaf, i int) (top, bottom float32) {
	lines := raw.view.layout.Lines()
	if i >= len(lines) || i < 0 {
		return 0, 0
	}
	y := h.e.elemRect.Y + raw.y + raw.view.ty + lines[i].Rect.Y
	return y, y + lines[i].Rect.H
}

// inkRightmost is the rightmost dark pixel of a window band: where the last
// glyph of a line ends. The slot's surface is light, so the source text is the
// dark thing in it; the slot's own rounded edge is light too and does not count.
func inkRightmost(img *image.RGBA, x0, x1 int, top, bottom int) int {
	right := -1
	for y := max(top, img.Bounds().Min.Y); y < min(bottom, img.Bounds().Max.Y); y++ {
		for x := max(x0, img.Bounds().Min.X); x < min(x1, img.Bounds().Max.X); x++ {
			c := rgbaAt(img, x, y)
			if int(c.R)+int(c.G)+int(c.B) < 3*140 {
				right = max(right, x)
			}
		}
	}
	return right
}

func TestRawTableSourceKeepsOneLinePerSourceLine(t *testing.T) {
	h, raw, beforeAfterY, afterAt := rawSourceScrollHarness(t, 80)
	lines := raw.view.layout.Lines()
	source := raw.codeLines()
	if len(source) < 4 {
		t.Fatalf("the fixture's source has %d lines, want a header, a rule and two rows", len(source))
	}
	if len(lines) != len(source) {
		t.Fatalf("the raw source wrapped: %d laid out lines for %d source lines", len(lines), len(source))
	}
	// The long row is wider than the column, so the slot has room to scroll.
	if got, box := blockContentWidth(raw), blockViewport(raw); got <= box.W {
		t.Fatalf("the raw source is not wider than its slot: %.0f in %.0f", got, box.W)
	}
	// The slot hugs the lines it holds, not the wrapped count or the grid.
	slot := h.e.tableSourceSlot(raw, raw.view)
	pad := h.e.lk.size * slotPaddingEm
	if want := raw.view.h + 2*pad; abs(slot.H-want) > .5 {
		t.Fatalf("the raw slot is %.1f tall, want the %d lines' %.1f", slot.H, len(lines), want)
	}
	if after := h.e.leafAt(afterAt).y; after != beforeAfterY {
		t.Fatalf("opening the raw source moved the block below it: %v -> %v", beforeAfterY, after)
	}
}

func TestRawTableSourceIsClippedAtTheSlotEdge(t *testing.T) {
	h, raw, _, _ := rawSourceScrollHarness(t, 80)
	slot := h.e.painterBox(h.e.tableSourceSlot(raw, raw.view))
	top, bottom := rawLineBand(h, raw, 2) // the long row
	img := h.tt.Image()
	mid := int((top + bottom) / 2)
	if mid <= 0 || mid >= 700 {
		t.Fatalf("the long row is not in view: band %.0f..%.0f", top, bottom)
	}
	// The page stays page just beyond the slot: the long line is cut at the
	// slot's right edge rather than drawn into the margin.
	page := rgbaAt(img, int(h.e.elemRect.X)+4, mid)
	for x := int(slot.X+slot.W) + 3; x < int(slot.X+slot.W)+12; x++ {
		if got := rgbaAt(img, x, mid); got != page {
			t.Fatalf("the raw source paints past its slot at x=%d: %+v, page %+v (slot %+v)", x, got, page, slot)
		}
	}
	// And inside the slot the long row is text, not wrapped into the next
	// row's band: the band holds ink beyond the column's middle.
	if inkRightmost(img, int(slot.X), int(slot.X+slot.W), int(top), int(bottom)) < int(slot.X+slot.W/2) {
		t.Fatalf("the long row does not reach across the slot: slot %+v band %.0f..%.0f", slot, top, bottom)
	}
}

func TestRawTableSourceScrollsAcrossWithTheWheel(t *testing.T) {
	h, raw, beforeAfterY, afterAt := rawSourceScrollHarness(t, 80)
	last := len(raw.codeLines()) - 1
	top, bottom := rawLineBand(h, raw, last)
	slot := h.e.painterBox(h.e.tableSourceSlot(raw, raw.view))
	before := inkRightmost(h.tt.Image(), int(slot.X), int(slot.X+slot.W), int(top), int(bottom))
	// A caret inside the block, not on its edge: the block boundary belongs
	// to the table's own caret, which does not scroll with the raw lines.
	caretAt := raw.codeLines()[0].off + len(raw.codeLines()[0].text) + 1
	caretBefore, ok := h.e.caretRect(caretAt)
	if !ok {
		t.Fatal("the raw source has no caret")
	}

	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	scrolled := h.e.scrollBlock(ui.ScrollEvent{X: raw.x + 10, Y: raw.y + 10, DX: 40})
	h.frame()
	if !scrolled {
		t.Fatal("the wheel over the raw source did not scroll it across")
	}
	if got := raw.horizontal.Offset; abs(got-40) > .5 {
		t.Fatalf("the raw source's content offset = %.1f, want 40", got)
	}
	caretAfter, _ := h.e.caretRect(caretAt)
	if got := caretBefore.X - caretAfter.X; abs(got-40) > .5 {
		t.Fatalf("the caret moved %.1f across, want 40", got)
	}
	after := inkRightmost(h.tt.Image(), int(slot.X), int(slot.X+slot.W), int(top), int(bottom))
	if got := float32(before - after); abs(got-40) > 2 {
		t.Fatalf("the last raw line moved %.1f px across, want 40 (ink %d -> %d)", got, before, after)
	}
	// Scrolling the source across is not a vertical reflow.
	if after := h.e.leafAt(afterAt).y; after != beforeAfterY {
		t.Fatalf("scrolling the raw source moved the block below it: %v -> %v", beforeAfterY, after)
	}
}

func TestRawTableSourceCaretStillLandsInItsLines(t *testing.T) {
	h, raw, _, _ := rawSourceScrollHarness(t, 80)
	long := raw.codeLines()[2]
	top, bottom := rawLineBand(h, raw, 2)
	x := h.e.elemRect.X + raw.x + 6
	y := (top + bottom) / 2
	h.tt.ClickAt(ui.Point{X: x, Y: y})
	h.frame()
	got := h.e.Caret()
	if got < long.off || got > long.off+len(long.text) {
		t.Fatalf("a click in the raw source landed at %d, outside line %d..%d", got, long.off, long.off+len(long.text))
	}
	// A selection over the line reads the source it shows.
	h.e.setSessionSelection(long.off, long.off+7)
	h.frame()
	if got, want := h.e.SelectedText(), long.text[:7]; got != want {
		t.Fatalf("selecting inside the raw source gave %q, want %q", got, want)
	}
}

func TestAPictureSlotStillWrapsAndDoesNotScroll(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 160, 80, VimWalkLines)
	leaf := h.e.leafAt(imageAt)
	if got := h.e.slotOverflow(leaf); got != SlotWrap {
		t.Fatalf("the picture slot asks for overflow %v, want SlotWrap", got)
	}
	if got, box := blockContentWidth(leaf), blockViewport(leaf); got != box.W {
		t.Fatalf("the picture slot's content is %.0f wide in a %.0f slot: it would scroll", got, box.W)
	}
	if h.e.tableSourceOpen(leaf) {
		t.Fatal("a picture leaf reads as an open table source")
	}
}

func TestFirstPaintUsesResolvedWidthForColumnPadding(t *testing.T) {
	e := New("# Heading\n", Options{MaxWidth: 820, PadX: 40})
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { e.View().Style(s.Grow(1)) })
		// Reproduce the initial frame where the scroll handle reports no size
		// during View, but the draw callback receives the resolved bounds.
		e.elemW, e.colX, e.colW = 0, 0, 720
		e.leavesLaid = true
	}, 1000, 700)

	tester.Frame()

	width := e.elemW
	wantColumnWidth := max(min(float32(820), width-2*40), float32(120))
	wantColumnX := max((width-wantColumnWidth)/2, float32(0))
	if width <= 0 || e.colW != wantColumnWidth || e.colX != wantColumnX || e.colX <= 0 {
		t.Fatalf("first paint geometry = width %.1f, column x %.1f/width %.1f; want x %.1f/width %.1f with visible side padding", width, e.colX, e.colW, wantColumnX, wantColumnWidth)
	}
}
