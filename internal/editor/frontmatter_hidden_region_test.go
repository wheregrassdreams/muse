package editor

import (
	"strings"
	"testing"
)

// These tests pin bug fm-001: when HideFrontmatter removes the YAML block
// from the layout, the block is still inside the caret's and the selection's
// domain. Navigation that uses firstStop (Home, Cmd+Home, Up out of the first
// body line) clamps correctly; the paths below do not.

const fm001Source = "---\naliases:\n  - Atlas Overview\n---\n# Atlas Overview\n\nBody\n"

func hiddenFrontmatterEditor(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, fm001Source)
	opts := h.e.Options()
	opts.HideFrontmatter = true
	h.e.SetOptions(opts)
	h.frame()
	if n := len(h.e.leaves); n == 0 || h.e.leaves[0].frontMatter {
		t.Fatalf("fixture: hid the frontmatter but the first leaf is still it (%d leaves)", n)
	}
	if body := h.e.firstStop(); body <= len("---\naliases:\n") {
		t.Fatalf("fixture: firstStop = %d, want a body offset", body)
	}
	return h
}

func TestFM001VimGGLandsInsideTheHiddenFrontmatter(t *testing.T) {
	h := hiddenFrontmatterEditor(t)
	bodyStart := h.e.frontmatter.BodyStart
	bodyLine := lineStartAt(fm001Source, h.e.firstStop())
	if bodyStart <= 0 || bodyLine < bodyStart {
		t.Fatalf("fixture: body starts at %d, first line at %d", bodyStart, bodyLine)
	}
	h.caretAt(len(fm001Source) - 2)
	h.e.SetKeymap("vim")
	h.frame()

	sendVim(h, "gg")

	got := h.e.Caret()
	if got < bodyStart || lineStartAt(fm001Source, got) != bodyLine {
		t.Fatalf("bug fm-001: gg put the caret at %d (line start %d), not on the body's first line at %d (body starts at %d)",
			got, lineStartAt(fm001Source, got), bodyLine, bodyStart)
	}
	if _, ok := h.e.caretRect(got); !ok {
		t.Fatalf("bug fm-001: the caret at %d has no rectangle, so nothing is painted there", got)
	}
}

func TestFM001SelectAllSelectsTheHiddenFrontmatter(t *testing.T) {
	h := hiddenFrontmatterEditor(t)
	h.e.SelectAll()
	h.frame()
	if strings.HasPrefix(h.e.SelectedText(), "---\n") {
		t.Fatalf("bug fm-001: select-all selected the hidden frontmatter: %q", h.e.SelectedText())
	}
}

func TestFM001VimSearchFindsTheHiddenFrontmatter(t *testing.T) {
	h := hiddenFrontmatterEditor(t)
	h.e.SetKeymap("vim")
	h.frame()
	at, ok := h.e.modalSearch("Atlas Overview", 1, 1, h.e.firstStop())
	if !ok {
		t.Fatal("fixture: the alias text is not in the source")
	}
	if at < h.e.firstStop() {
		t.Fatalf("bug fm-001: a search for body text matched at %d, inside the hidden frontmatter; the body starts at %d", at, h.e.firstStop())
	}
}

// gg lands on the body's first line for every shape the span rule defines:
// a normal block, the empty pair, a BOM, CRLF, and a note without frontmatter.
func TestFM001VimGGOnEveryFrontmatterShape(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{"frontmatter", fm001Source},
		{"empty pair", "---\n---\n# Body\n\ntext\n"},
		{"bom", "\ufeff---\nstatus: draft\n---\n# Body\n\ntext\n"},
		{"crlf", "---\r\nstatus: draft\r\n---\r\n# Body\r\n\r\ntext\r\n"},
		{"no frontmatter", "# Body\n\ntext\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.src)
			opts := h.e.Options()
			opts.HideFrontmatter = true
			h.e.SetOptions(opts)
			h.frame()
			bodyStart := h.e.BodyStart()
			wantLine := 0
			if bodyStart > 0 {
				wantLine = lineStartAt(tc.src, bodyStart)
			}
			h.caretAt(len(tc.src) - 2)
			h.e.SetKeymap("vim")
			h.frame()
			sendVim(h, "gg")
			got := h.e.Caret()
			if got < bodyStart || lineStartAt(tc.src, got) != wantLine {
				t.Fatalf("gg put the caret at %d (line %d), want the body's first line %d (body starts %d)",
					got, lineStartAt(tc.src, got), wantLine, bodyStart)
			}
			if _, ok := h.e.caretRect(got); !ok {
				t.Fatalf("the caret at %d is not painted", got)
			}
		})
	}
}

// Navigation and selection entry points cannot enter the hidden block either.
func TestFM001NavigationCannotEnterTheHiddenFrontmatter(t *testing.T) {
	h := hiddenFrontmatterEditor(t)
	start := h.e.BodyStart()
	h.e.setCaret(0, false)
	if got := h.e.Caret(); got < start {
		t.Fatalf("setCaret(0) = %d, inside the hidden frontmatter (body starts %d)", got, start)
	}
	h.e.NavigateToRange(2, 9)
	if sel := h.e.Session.Selection(); sel.Head < start || sel.Anchor < start {
		t.Fatalf("NavigateToRange(2,9) selected %+v, inside the hidden frontmatter (body starts %d)", sel, start)
	}
	h.e.Select(1, 5)
	if sel := h.e.Session.Selection(); sel.Head < start || sel.Anchor < start {
		t.Fatalf("Select(1,5) selected %+v, inside the hidden frontmatter (body starts %d)", sel, start)
	}
}

// The two edge shapes the old scanners disagreed about: the empty pair is
// frontmatter and is never painted as two rules; the unterminated fence stays
// Markdown, and its opening line is painted as a rule, not as raw "---" text.
func TestFM001EmptyPairAndUnterminatedFencePaintNoRawDelimiter(t *testing.T) {
	empty := newHarness(t, "---\n---\n# Body\n\ntext\n")
	opts := empty.e.Options()
	opts.HideFrontmatter = true
	empty.e.SetOptions(opts)
	empty.frame()
	if hasFrontmatterLeaf(empty.e.leaves) || countRuleLeaves(empty.e.leaves) != 0 {
		t.Fatalf("empty pair still paints its delimiters: %+v", empty.e.leaves)
	}
	if len(empty.e.leaves) == 0 || empty.e.leaves[0].kind != kHeading {
		t.Fatalf("empty pair did not leave the body first: %+v", empty.e.leaves)
	}

	unterminated := newHarness(t, "---\nstatus: draft\n# Body\n\ntext\n")
	opts = unterminated.e.Options()
	opts.HideFrontmatter = true
	unterminated.e.SetOptions(opts)
	unterminated.frame()
	if unterminated.e.BodyStart() != 0 {
		t.Fatalf("an unterminated fence was treated as hidden frontmatter: BodyStart = %d", unterminated.e.BodyStart())
	}
	if hasFrontmatterLeaf(unterminated.e.leaves) {
		t.Fatal("an unterminated fence built a frontmatter leaf")
	}
	if len(unterminated.e.leaves) == 0 || unterminated.e.leaves[0].kind != kRule {
		t.Fatalf("the opening --- of an unterminated fence is not the thematic break it is: %+v", unterminated.e.leaves)
	}
	for _, l := range unterminated.e.leaves {
		if l.kind == kPara && strings.HasPrefix(strings.TrimSpace(unterminated.e.Source()[l.lineStart:l.end]), "---") {
			t.Fatalf("the delimiter is painted as prose: %+v", l)
		}
	}
}
