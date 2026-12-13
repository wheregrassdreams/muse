package editor

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/markdown/source"
	"github.com/wheregrassdreams/muse-editor/markdown/syntax"
	"github.com/wheregrassdreams/tarn/document/frontmatter"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestDocumentHeaderScrollsWithPage(t *testing.T) {
	e := New(strings.Repeat("body paragraph\n\n", 80), Options{HeaderHeight: 60})
	// TODO(mygo 1.0): ui.Element is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
	var h ui.Element
	var headerY float32
	opts := e.Options()
	opts.Header = func() {
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		ui.Text("Page title").Ref(&h)
		headerY = h.Bounds().Y
	}
	e.SetOptions(opts)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { e.View().Style(s.Grow(1)) })
	}, 800, 600)
	tt.Frame()
	tt.Frame()
	before := headerY
	tt.Wheel(ui.Point{X: 500, Y: 400}, 0, 180, false, 0)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	if e.scroll.Y() <= 0 || headerY >= before-20 {
		t.Fatalf("header fixed: before=%v after=%v scroll=%v", before, headerY, e.scroll.Y())
	}
}

// TestRandomKeysKeepTheDocumentSound presses keys at random and checks what
// must hold after every one of them: the caret is a byte of the source, the
// leaves are whole, they come in order, no two lines share an offset, and
// what the view shows is text.
//
// It is the shape of the model, not the behaviour of a key, so it holds for
// every edit — which is what a bug in the model breaks.
func TestRandomKeysKeepTheDocumentSound(t *testing.T) {
	seeds := []string{
		"",
		"\n",
		"\n\n\n",
		"   \n",
		"a",
		"a\n\nb",
		"%%注释%% 正文",
		"正文前 %%这是注释%% 正文后",
		"> quote\n>\n> more",
		"- item\n\n- two",
		"# head\n\npara",
		"```\ncode\n```",
		"%%a%%\n%%b%%",
		"%%\n块注释\n%%\n后文",
		"| a | b |\n| --- | --- |\n| %%c%% x | y |",
		"---\ntitle: x\n---\n\n正文",
		"- %%c%% x\n\n  y",
		"正文\r\n第二行\r\n",
		"> > %%c%% 引用\n> >\n> > 更多",
	}
	rng := rand.New(rand.NewPCG(11, 12))
	for _, src := range seeds {
		h := newHarness(t, src)
		for step := 0; step < 120; step++ {
			switch rng.IntN(11) {
			case 0:
				h.key(0, ui.KeyEnter)
			case 1:
				h.key(0, ui.KeyBackspace)
			case 2:
				h.key(0, ui.KeyDelete)
			case 3:
				h.key(0, ui.KeyLeft)
			case 4:
				h.key(0, ui.KeyRight)
			case 5:
				h.key(0, ui.KeyUp)
			case 6:
				h.key(0, ui.KeyDown)
			case 7:
				h.key(ui.Cmd, ui.KeyZ)
			case 8:
				h.typ("中")
			case 9:
				h.typ("%")
			default:
				h.typ("x")
			}
			checkSound(t, seedName(src), step, h.e)
		}
	}
}

// seedName names a seed by its first line, for the failure message.
func seedName(src string) string {
	if src == "" {
		return "(empty)"
	}
	if len(src) > 16 {
		return src[:16] + "…"
	}
	return src
}

// checkSound checks the invariants of the document as it stands.
func checkSound(t *testing.T, name string, step int, e *Editor) {
	t.Helper()
	if e.Caret() < 0 || e.Caret() > len(e.Source()) || e.Session.Selection().Anchor < 0 || e.Session.Selection().Anchor > len(e.Source()) {
		t.Fatalf("%s step %d: caret %d .. anchor %d of %d bytes", name, step, e.Caret(), e.Session.Selection().Anchor, len(e.Source()))
	}
	// The empty document is the one line the source does not hold.
	if e.Source() == "" && e.phantom == nil {
		t.Fatalf("%s step %d: an empty document with no line for the caret", name, step)
	}
	// What the parser reads, the comments and the parse itself are derived
	// from the source: the fast path an edit takes has to keep them equal to
	// what reading the whole source again gives.
	if e.p.Source() != e.Source() {
		t.Fatalf("%s step %d: the parser holds another source", name, step)
	}
	if got, want := e.p.Comments(), source.CommentsFor(e.Source()); !slices.Equal(got, want) {
		t.Fatalf("%s step %d: comments %v, want %v", name, step, got, want)
	}
	want := source.New(exts, source.ParserText)
	fmEnd := source.FrontmatterEnd(e.Source())
	var imageOnly []syntax.IncrementalInline
	if fmEnd == 0 {
		imageOnly, _ = syntax.LargeDataImageOnlySource(e.Source())
	}
	want.Set(e.Source(), fmEnd, imageOnly)
	if got, wantMask := e.p.MaskedSource(), want.MaskedSource(); got != wantMask {
		t.Fatalf("%s step %d: the parser's source is %q, want %q", name, step, got, wantMask)
	}
	prev := -1
	seen := map[int]bool{}
	for i, l := range e.leaves {
		if l.start < 0 || l.end < l.start || l.end > len(e.Source()) {
			t.Fatalf("%s step %d: leaf %d is %d..%d of %d", name, step, i, l.start, l.end, len(e.Source()))
		}
		if !onRuneStart(e.Source(), l.start) || !onRuneStart(e.Source(), l.end) {
			t.Fatalf("%s step %d: leaf %d %d..%d splits a character", name, step, i, l.start, l.end)
		}
		if l.start < prev {
			t.Fatalf("%s step %d: leaf %d starts at %d, before the leaf above it (%d)", name, step, i, l.start, prev)
		}
		prev = l.start
		if l.isLine() {
			if seen[l.start] {
				t.Fatalf("%s step %d: two lines at %d", name, step, l.start)
			}
			seen[l.start] = true
		}
		if l.view != nil && !utf8.ValidString(l.view.disp.text) {
			t.Fatalf("%s step %d: leaf %d shows broken text: %q", name, step, i, l.view.disp.text)
		}
	}
}

// onRuneStart reports whether b is the start of a character, or the end of
// the source.
func onRuneStart(src string, b int) bool {
	return b == 0 || b == len(src) || b > 0 && b < len(src) && utf8.RuneStart(src[b])
}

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
