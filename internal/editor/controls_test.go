package editor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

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
			h.e.scroll.Y = target.y - 25
			if c.name == "picture-tag" {
				for _, l := range h.e.leaves {
					if h.e.pictureBlock(l) {
						h.e.scroll.Y = l.y - 100
						break
					}
				}
			}
			h.frame()
			caret, scroll := h.e.Caret(), h.e.scroll.Y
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
				if h.e.scroll.Y != scroll {
					t.Fatalf("press %d scrolled the view: %.1f -> %.1f", i+1, scroll, h.e.scroll.Y)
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
			h.tt.ClickAt(x, l.y+h.e.lk.size*0.8-h.e.scroll.Y)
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
	h.tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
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
	h.tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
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
	h.tt.Move(l.x+40, l.y+20-h.e.scroll.Y)
	h.frame()
	r, ok := h.tt.Find(i18n.EditorSourceAction())
	if !ok {
		return false
	}
	h.tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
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
		h.tt.Move(hit.box.X+hit.box.W/2, hit.box.Y+hit.box.H/2-h.e.scroll.Y)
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
	h.tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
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
