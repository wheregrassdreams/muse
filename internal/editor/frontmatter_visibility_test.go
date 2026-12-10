package editor

import (
	"math"
	"strings"
	"testing"

	"github.com/wheregrassdreams/tarn/document/frontmatter"
)

// TestHiddenFrontmatterRendersLikeTheBodyAlone: hiding the metadata must leave
// the page the body alone would have, line for line. Measured before this test
// was written: one leading blank line puts the H1 at 38.4 px (the blank line
// plus its heading margin) both with hidden metadata and with no metadata at
// all. The earlier expectation of one line per blank (24 px) encoded a margin
// rule that never held for a body, and the hidden prefix did not cause it.
func TestHiddenFrontmatterRendersLikeTheBodyAlone(t *testing.T) {
	for _, blanks := range []int{0, 1, 2} {
		body := strings.Repeat("\n", blanks) + "# Body\n"
		src := "---\ntitle: preserved\n---\n" + body
		h := newHarness(t, src)
		opts := h.e.Options()
		opts.HideFrontmatter = true
		h.e.SetOptions(opts)
		h.frame()
		plain := newHarness(t, body)
		plain.frame()
		if h.e.Source() != src {
			t.Fatalf("%d body blanks: hiding changed the source to %q", blanks, h.e.Source())
		}
		if len(h.e.leaves) != len(plain.e.leaves) {
			t.Fatalf("%d body blanks: hidden page has %d leaves, the body alone has %d", blanks, len(h.e.leaves), len(plain.e.leaves))
		}
		for i := range h.e.leaves {
			a, b := h.e.leaves[i], plain.e.leaves[i]
			if a.kind != b.kind || a.level != b.level ||
				math.Abs(float64(a.y-b.y)) > .1 || math.Abs(float64(a.h-b.h)) > .1 {
				t.Fatalf("%d body blanks, leaf %d: hidden = %+v, body alone = %+v", blanks, i, a, b)
			}
		}
	}
}

func TestVisibleFrontmatterUsesPlainEditorText(t *testing.T) {
	h := newHarness(t, "---\ntitle: note\n---\nBody\n")
	for _, l := range h.e.leaves {
		if !l.frontMatter {
			continue
		}
		view := h.e.view(l, 700, false, 0)
		if view.panel || view.tx != 0 {
			t.Fatalf("frontmatter is styled as a code panel: %+v", view)
		}
		return
	}
	t.Fatal("fixture did not produce a visible frontmatter leaf")
}

func TestHideFrontmatterKeepsSourceOffsetsAndBodyCaret(t *testing.T) {
	src := "---\ntitle: note\ntags: [one]\n---\n# Body\nText.\n"
	e := New(src, Options{})
	if e.p.FrontmatterEnd() == 0 || !hasFrontmatterLeaf(e.leaves) {
		t.Fatal("frontmatter should be visible by default")
	}

	e.SetOptions(Options{HideFrontmatter: true})
	fm := e.p.FrontmatterEnd()
	if e.Source() != src {
		t.Fatal("changing visibility changed the source")
	}
	if hasFrontmatterLeaf(e.leaves) {
		t.Fatal("hidden frontmatter still has a display leaf")
	}
	if e.Caret() < fm || lineStartAt(src, e.Caret()) < fm {
		t.Fatalf("caret = %d, want a body offset at or after frontmatter end %d", e.Caret(), fm)
	}

	caret := e.Caret()
	at := strings.Index(e.Source(), "title: note")
	e.Replace(at, at+len("title: note"), "title: longer note")
	delta := len("title: longer note") - len("title: note")
	if e.Caret() != caret+delta {
		t.Fatalf("caret after metadata edit = %d, want %d", e.Caret(), caret+delta)
	}
	if hasFrontmatterLeaf(e.leaves) {
		t.Fatal("metadata edit exposed the hidden frontmatter")
	}

	e.Undo()
	if e.Source() != src || e.Caret() != caret {
		t.Fatalf("undo source/caret = (%q, %d), want original source and caret %d", e.Source(), e.Caret(), caret)
	}
	if hasFrontmatterLeaf(e.leaves) {
		t.Fatal("undo exposed the hidden frontmatter")
	}

	e.SetOptions(Options{})
	if !hasFrontmatterLeaf(e.leaves) || e.Source() != src || e.Caret() != caret {
		t.Fatal("showing frontmatter did not preserve source and body caret")
	}
}

func TestHideFrontmatterLeavesCaretAtEmptyBody(t *testing.T) {
	src := "---\ntitle: note\n---\n"
	e := New(src, Options{HideFrontmatter: true})
	if hasFrontmatterLeaf(e.leaves) {
		t.Fatal("hidden frontmatter still has a display leaf")
	}
	if e.Caret() < e.p.FrontmatterEnd() {
		t.Fatalf("caret = %d, want an empty body offset at or after %d", e.Caret(), e.p.FrontmatterEnd())
	}
	if len(e.leaves) != 1 {
		t.Fatalf("empty body has %d leaves, want one editable line", len(e.leaves))
	}
	if !e.leaves[0].isLine() || e.leaves[0].start < e.p.FrontmatterEnd() || e.Caret() != e.leaves[0].start {
		t.Fatalf("empty body leaf/caret = (%+v, %d), want one editable line at or after %d", e.leaves[0], e.Caret(), e.p.FrontmatterEnd())
	}
}

// TestEmptyFrontmatterIsCanonicalAndMapsBodyCaret: the empty pair is
// frontmatter (SpanOf), so the page never paints it as two thematic breaks and
// the parser masks it. Hiding it then leaves the body where it was.
func TestEmptyFrontmatterIsCanonicalAndMapsBodyCaret(t *testing.T) {
	src := "---\n---\n# Body\n"
	plain := New(src, Options{})
	if !hasFrontmatterLeaf(plain.leaves) || countRuleLeaves(plain.leaves) != 0 {
		t.Fatalf("empty frontmatter is not canonical: leaves=%+v rules=%d", plain.leaves, countRuleLeaves(plain.leaves))
	}

	e := New(src, Options{})
	e.SetOptions(Options{HideFrontmatter: true})
	if len(e.leaves) == 0 || e.leaves[0].kind != kHeading || e.leaves[0].level != 1 {
		t.Fatalf("first visible leaf = %#v, want the body heading", e.leaves)
	}
	if e.Caret() < len("---\n---\n") || lineStartAt(src, e.Caret()) < len("---\n---\n") {
		t.Fatalf("caret = %d, want body offset after empty frontmatter", e.Caret())
	}
}

func TestHideEmptyFrontmatterWithEmptyBody(t *testing.T) {
	src := "---\n---\n"
	e := New(src, Options{})
	e.SetOptions(Options{HideFrontmatter: true})
	if len(e.leaves) != 1 || !e.leaves[0].isLine() {
		t.Fatalf("empty body leaves = %#v, want one editable line", e.leaves)
	}
	if e.Caret() != len(src) || e.leaves[0].start != len(src) {
		t.Fatalf("empty body caret/leaf = %d/%d, want source end %d", e.Caret(), e.leaves[0].start, len(src))
	}
}

func TestFrontmatterParseErrorKeepsSourceVisible(t *testing.T) {
	invalid := "---\ntitle: [unterminated\n---\n# Body\n"
	parsed := frontmatter.Parse(invalid)
	if parsed.Err == nil {
		t.Fatal("fixture should have invalid YAML")
	}
	e := New(invalid, Options{HideFrontmatter: parsed.Err == nil})
	if !hasFrontmatterLeaf(e.leaves) {
		t.Fatal("parse error should keep frontmatter source visible")
	}

	unclosed := "---\ntitle: note\n# Body\n"
	parsed = frontmatter.Parse(unclosed)
	if parsed.Err == nil {
		t.Fatal("fixture should have an unclosed frontmatter error")
	}
	e = New(unclosed, Options{HideFrontmatter: true})
	if e.Source() != unclosed || len(e.leaves) == 0 || e.leaves[0].lineStart != 0 {
		t.Fatal("unclosed frontmatter source should remain visible")
	}
}

func hasFrontmatterLeaf(leaves []*leaf) bool {
	for _, l := range leaves {
		if l.frontMatter {
			return true
		}
	}
	return false
}

func countRuleLeaves(leaves []*leaf) int {
	n := 0
	for _, l := range leaves {
		if l.kind == kRule {
			n++
		}
	}
	return n
}

func TestHiddenFrontmatterDoesNotLeaveVerticalGap(t *testing.T) {
	src := "---\ntitle: note\ntags: [one]\nstatus: draft\ndate: 2026-11-10\n---\n# Body\n"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.HideFrontmatter = true
	h.e.SetOptions(opts)
	h.frame()
	if len(h.e.leaves) == 0 {
		t.Fatal("missing body")
	}
	if gap := h.e.leaves[0].y - h.e.padTop; gap > h.e.lk.size*2 {
		t.Fatalf("hidden YAML left %.1fpx gap", gap)
	}
}
