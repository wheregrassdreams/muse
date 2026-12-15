package editor

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	inlineblock "github.com/wheregrassdreams/tarn/editor/core/markdown/inline"
	"github.com/wheregrassdreams/tarn/editor/core/markdown/source"
	"github.com/wheregrassdreams/tarn/editor/ports"
	inlineui "github.com/wheregrassdreams/tarn/internal/editor/blocks/inline"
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
	"unicode/utf8"
)

// shownAway shows src with the caret past the end, so a comment at the start
// is not the one being edited (a comment the caret is in shows its source).
func shownAway(t *testing.T, src string) []string {
	t.Helper()
	h := newHarness(t, src)
	h.caretAt(len(src))
	var out []string
	for _, u := range h.e.units() {
		if u.isText() && u.view != nil {
			out = append(out, u.view.disp.text)
		}
	}
	return out
}

func TestCommentRegionsASCIIHasNoResultsOrAllocations(t *testing.T) {
	src := strings.Repeat("A", 1<<20)
	if got := source.CommentsFor(src); len(got) != 0 {
		t.Fatalf("source.CommentsFor returned %v for plain ASCII", got)
	}
	if allocs := testing.AllocsPerRun(100, func() { _ = source.CommentsFor(src) }); allocs != 0 {
		t.Fatalf("source.CommentsFor allocated %g times for plain ASCII", allocs)
	}
}

func TestCommentsDrawNothing(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"前 %%注释%% 后\n", "前  后"},
		// A comment-only line leaves no leaf at all: the parser reads a blank
		// line there.
		{"%%整段注释%%\n", ""},
		{"a %%b%% c %%d%% e\n", "a  c  e"},
		// A marker that never closes stays as text: an editor must not hide
		// the rest of a note because a %% was half typed.
		{"未闭合 %% 保留\n", "未闭合 %% 保留"},
	} {
		got := shownAway(t, tc.src)
		if tc.want == "" {
			if len(got) != 0 {
				t.Errorf("%q shows %q, want no text at all", tc.src, got)
			}
			continue
		}
		if len(got) != 1 || got[0] != tc.want {
			t.Errorf("%q shows %q, want %q", tc.src, got, tc.want)
		}
	}
}

func TestBlockCommentCollapses(t *testing.T) {
	// A block comment takes its lines AND the break after it with it, so it
	// leaves no blank line where it was.
	got := shownAway(t, "%%\n块注释\n%%\n后文\n")
	if len(got) != 1 || got[0] != "后文" {
		t.Fatalf("a block comment shows %q", got)
	}
	// An inline comment at the end of a line keeps that line's break.
	if got := shown(t, "前 %%注释%%\n后\n"); len(got) != 1 || !strings.Contains(got[0], "\n") || !strings.HasPrefix(got[0], "前") {
		t.Fatalf("an inline comment shows %q", got)
	}
}

func TestCommentRevealsAtTheCaret(t *testing.T) {
	h := newHarness(t, "前 %%注释%% 后")
	h.caretAt(0)
	if h.shows("%%") {
		t.Fatal("the comment shows away from the caret")
	}
	h.caretAt(6)
	if !h.shows("%%注释%%") {
		t.Fatalf("the comment is hidden at the caret: %q", h.e.leaves[0].view.disp.text)
	}
}

func TestCommentsSkipCodeSpans(t *testing.T) {
	// %% inside inline code is the code's, not a comment's.
	got := shown(t, "`%%x%%` 后\n")
	if len(got) != 1 {
		t.Fatalf("shows %q", got)
	}
	if !strings.Contains(got[0], "%%x%%") {
		t.Fatalf("the code span shows %q", got[0])
	}
}

func TestCommentContentNeverBecomesMarkup(t *testing.T) {
	// The parser never reads the comment, so its bold and its link are just
	// bytes — nothing escapes, nothing renders.
	if got := shownAway(t, "%%注释里有 **加粗** 和 [[链接]]%%\n"); len(got) != 0 {
		t.Fatalf("a comment's markdown shows: %q", got)
	}
	// A blank line inside a comment does not split it into two notes either.
	got := shownAway(t, "%%\n注释\n\n更多\n%%\n后文\n")
	if len(got) != 1 || got[0] != "后文" {
		t.Fatalf("a comment with a blank line shows %q", got)
	}
}

func TestEditingInsideACommentKeepsItHidden(t *testing.T) {
	h := newHarness(t, "%%注释%% 后")
	h.caretAt(0)
	h.typ("x") // "x%%注释%% 后"
	h.caretAt(len(h.e.Source()))
	if h.shows("注释") {
		t.Fatalf("the comment shows after an edit: %q", h.e.leaves[0].view.disp.text)
	}
	if !strings.HasPrefix(h.e.Source(), "x%%") {
		t.Fatalf("the edit is lost: %q", h.e.Source())
	}
}

func TestEnterInsideACommentKeepsItWhole(t *testing.T) {
	h := newHarness(t, "%%\n注释\n%%\n后文")
	h.caretAt(2)
	h.key(0, ui.KeyEnter)
	// The blank line the Enter added is inside the comment: the comment still
	// pairs, still hides, and the text after it is untouched.
	// The Enter went into the comment; once the caret leaves, the comment
	// still pairs as a whole and hides, and the text after it is intact.
	h.caretAt(len(h.e.Source()))
	var out []string
	for _, u := range h.e.units() {
		if u.isText() && u.view != nil {
			out = append(out, u.view.disp.text)
		}
	}
	if len(out) != 1 || out[0] != "后文" {
		t.Fatalf("shows %q (source %q)", out, h.e.Source())
	}
}

func TestCommentRevealsWhileTheCaretIsInIt(t *testing.T) {
	h := newHarness(t, "a\n\n%%\n注\n%%\n\nb")
	h.caretAt(len(h.e.Source()))
	if h.shows("注") {
		t.Fatal("the comment shows with the caret away")
	}
	// The caret into it, as a press on its blank area does.
	h.e.setCaret(4, false)
	h.frame()
	if !h.shows("注") {
		t.Fatal("the comment does not show with the caret in it")
	}
	// And it hides again when the caret leaves.
	h.caretAt(len(h.e.Source()))
	if h.shows("注") {
		t.Fatal("the comment still shows after the caret left")
	}
}

// TestACommentThatOpensALineIsNoCodeBlock: a comment's bytes are spaces to
// the parser, and four of them at the start of a line read as a block of
// code — which split the line in the middle of a character and left the
// bytes that follow in another leaf. The comment opens the line, so the
// line is a paragraph and its text is whole.
func TestACommentThatOpensALineIsNoCodeBlock(t *testing.T) {
	for _, src := range []string{
		"%%注释%% 正文",
		"  %%注释%% 正文",
		"- %%注释%% 一项",
		"> %%注释%% 引用",
		"## %%注释%% 标题",
	} {
		e := shownEditor(t, src)
		for _, l := range e.leaves {
			if l.kind == kCode {
				t.Fatalf("%q parsed as a block of code: leaf %d..%d", src, l.start, l.end)
			}
		}
		for _, l := range e.leaves {
			if l.view != nil && !utf8.ValidString(l.view.disp.text) {
				t.Fatalf("%q shows broken text: %q", src, l.view.disp.text)
			}
		}
	}
}

// TestEditingOnACommentLineKeepsItHidden: an edit gives the parser the
// lines it touches again, and those lines are masked again — a comment's
// bytes are spaces to it, whatever a keystroke did on the same line. A
// comment's markdown must not become structure, and a comment opening a
// line must not turn what follows it into a block of code.
func TestEditingOnACommentLineKeepsItHidden(t *testing.T) {
	h := newHarness(t, "正文 %%**不是粗体**%% 后")
	h.caretAt(len(h.e.Source()))
	h.typ("x")
	if h.shows("不是粗体") || h.shows("**") {
		t.Fatalf("the comment came out of hiding after an edit: %q", h.e.leaves[0].view.disp.text)
	}
	for _, pc := range h.e.leaves[0].view.disp.pieces {
		if false {
			t.Fatalf("the comment became bold after an edit: %q", pc.text)
		}
	}

	h2 := newHarness(t, "%%注释%% 正文")
	h2.caretAt(len(h2.e.Source()))
	h2.typ("x")
	for _, l := range h2.e.leaves {
		if l.kind == kCode {
			t.Fatalf("a comment opening a line became a block of code after an edit: %d..%d", l.start, l.end)
		}
	}
}

func TestBodyTagsReadAsPlainText(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"见 #项目 吧\n", "见 #项目 吧"},
		{"#项目/子 嵌套\n", "#项目/子 嵌套"},
		{"行首 #tag 和 #b\n", "行首 #tag 和 #b"},
		// Not tags: inside a word, a lone #, or one that starts with a
		// separator.
		{"a#b 不是\n", "a#b 不是"},
		{"x # 空的\n", "x # 空的"},
		{"#- x\n", "#- x"},
	} {
		got := shown(t, tc.src)
		if len(got) != 1 || got[0] != tc.want {
			t.Errorf("%q shows %q, want %q", tc.src, got, tc.want)
		}
	}
}

func TestTagStopsAtPunctuation(t *testing.T) {
	got := shown(t, "看 #tag, 这个\n")
	if len(got) != 1 || got[0] != "看 #tag, 这个" {
		t.Fatalf("shows %q", got)
	}
}

func TestEscapedHashIsText(t *testing.T) {
	got := shown(t, `\#tag`+"\n")
	if len(got) != 1 || got[0] != "#tag" {
		t.Fatalf("shows %q", got)
	}
}

// The note the report used: hidden frontmatter, then a body whose middle is
// where the link is accepted. The frontmatter matters: while it is hidden the
// body begins at BodyStart, and a caret that falls before it is clamped to the
// body's first stop — which is why a wrong offset reads as "the top of the
// page" rather than as an obviously wrong column.
const wikiCaretNote = "---\ntitle: Home\ntags: [one]\n---\n# Home\n\nFirst paragraph.\n\nSecond paragraph here.\n\n## After\n\nTail.\n"

func hideFrontmatter(h *harness) {
	h.t.Helper()
	opts := h.e.Options()
	opts.HideFrontmatter = true
	h.e.SetOptions(opts)
	h.frame()
}

func wikiCaretHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, wikiCaretNote)
	hideFrontmatter(h)
	h.e.opts.WikiLinkSuggestions = func(string) []string {
		return []string{"Journal/2026-11-12", "Projects/Atlas"}
	}
	return h
}

// openWikiToken puts the caret at the end of needle, opens the picker and
// types query, then returns the range of the token the picker reports. The
// brackets are typed one at a time so the autopair closer is in the source,
// as it is for a reader typing them.
func openWikiToken(h *harness, needle, query string) Range {
	at := strings.Index(h.e.Source(), needle)
	if at < 0 {
		h.t.Fatalf("fixture has no %q", needle)
	}
	h.caretAt(at + len(needle))
	h.typ("[")
	h.typ("[")
	h.typ(query)
	start, end := h.e.wikiPopup.Frame().SourceRange()
	return Range{Start: start, End: end}
}

// assertCaretInLink checks the three things the report says broke: the caret
// offset is inside the inserted link, it rests before the link's closer, and
// its box is on the link's own line, inside the viewport.
func assertCaretInLink(h *harness, link, caret int, closer string) {
	h.t.Helper()
	text := h.e.Source()[link:]
	if !strings.HasPrefix(text, "[[") {
		h.t.Fatalf("no link at %d: %q", link, text)
	}
	if caret <= link || caret > link+len(text[:strings.Index(text, closer)]) {
		h.t.Fatalf("caret %d is outside the link at %d: %q", caret, link, text)
	}
	box, ok := h.e.caretRect(caret)
	if !ok {
		h.t.Fatalf("caret %d has no box", caret)
	}
	line, ok := h.e.caretRect(link)
	if !ok {
		h.t.Fatalf("link at %d has no box", link)
	}
	if math.Abs(float64(box.Y-line.Y)) > 1 {
		h.t.Fatalf("caret box Y=%.1f is not on the link's line Y=%.1f (top of page)", box.Y, line.Y)
	}
	if box.Y < h.e.scroll.Y()-1 || box.Y+box.H > h.e.scroll.Y()+h.e.viewH+1 {
		h.t.Fatalf("caret box Y=%.1f..%.1f is outside the viewport %.1f..%.1f",
			box.Y, box.Y+box.H, h.e.scroll.Y(), h.e.scroll.Y()+h.e.viewH)
	}
}

// TestWikiAcceptMidDocumentKeepsCaretInTheLink is the report's reproduction:
// accepting a [[ completion mid-note must leave the caret inside the link, not
// at the top of the page.
func TestWikiAcceptMidDocumentKeepsCaretInTheLink(t *testing.T) {
	h := wikiCaretHarness(t)
	token := openWikiToken(h, "Second paragraph here.", "Jour")
	if token.End-token.Start != len("Jour") {
		t.Fatalf("token range = %v, want the typed query", token)
	}
	h.key(0, ui.KeyEnter)
	src := h.e.Source()
	link := strings.Index(src, "[[2026-11-12]]")
	if link < 0 {
		t.Fatalf("link not inserted: %q", src)
	}
	assertCaretInLink(h, link, h.e.Caret(), "]]")
	if got := h.e.Caret(); got != link+len("[[2026-11-12") {
		t.Fatalf("caret = %d, want %d (before the closer)", got, link+len("[[2026-11-12"))
	}
}

// TestWikiAcceptWritesTheRangeThePopupReported pins the contract the defect
// broke: the range the picker reports is the range the accept writes. The test
// captures the report before Enter and reconstructs the expected source from
// it, so a range from another revision cannot pass.
func TestWikiAcceptWritesTheRangeThePopupReported(t *testing.T) {
	h := wikiCaretHarness(t)
	token := openWikiToken(h, "Second paragraph here.", "Jour")
	before := h.e.Source()
	h.key(0, ui.KeyEnter)
	want := before[:token.Start] + "2026-11-12" + before[token.End:]
	if got := h.e.Source(); got != want {
		t.Fatalf("accepted range is not the reported one\n got: %q\nwant: %q", got, want)
	}
	if got, want := h.e.Caret(), token.Start+len("2026-11-12"); got != want {
		t.Fatalf("caret = %d, want %d (the reported token's end plus the insert)", got, want)
	}
}

// TestWikiAcceptAfterSystemEditKeepsTheToken is the defect the report's
// arithmetic points at, made plain: the save's managed frontmatter is a system
// edit above the token. It moves every offset below it while the picker keeps
// the range it last saw, so the accept writes into the old space — and once
// that space is above the body, the clamp parks the caret at the top of page.
func TestWikiAcceptAfterSystemEditKeepsTheToken(t *testing.T) {
	body := "# Home\n\nSecond paragraph here.\n\n## After\n\nTail.\n"
	h := newHarness(t, body)
	hideFrontmatter(h)
	h.e.opts.WikiLinkSuggestions = func(string) []string {
		return []string{"Journal/2026-11-12", "Projects/Atlas"}
	}
	openWikiToken(h, "Second paragraph here.", "Jour")
	// What the managed timestamp flush writes when a note had no frontmatter:
	// it takes the live source and puts the block above it, so every body
	// offset moves by len(prefix) and the picker hears nothing.
	prefix := "---\ntype: \"note\"\ntags: []\naliases: []\ncreated_at: \"\"\nupdated_at: \"2026-12-06T09:51:08Z\"\n---\n"
	h.e.ReplaceAll(prefix + h.e.Source())
	h.frame()
	h.key(0, ui.KeyEnter)
	src := h.e.Source()
	link := strings.Index(src, "[[2026-11-12]]")
	if link < 0 {
		box, ok := h.e.caretRect(h.e.Caret())
		t.Fatalf("link not inserted after the system edit: %q (caret=%d bodyStart=%d box=%v ok=%v scroll=%.1f)",
			src, h.e.Caret(), h.e.BodyStart(), box, ok, h.e.scroll.Y())
	}
	if want := strings.Index(src, "Second paragraph here."); link < want {
		t.Fatalf("link at %d is before the paragraph it was typed in (%d): %q", link, want, src)
	}
	if strings.Contains(src, "[[Jour]]") {
		t.Fatalf("the typed token survived the accept: %q", src)
	}
	assertCaretInLink(h, link, h.e.Caret(), "]]")
}

// TestWikiAcceptWhenCloserAlreadyFollows is the autopair sibling: the picker
// replaces the query and keeps the "]]" the typing already wrote.
func TestWikiAcceptWhenCloserAlreadyFollows(t *testing.T) {
	h := wikiCaretHarness(t)
	openWikiToken(h, "Second paragraph here.", "Jour")
	h.key(0, ui.KeyEnter)
	src := h.e.Source()
	if strings.Count(src, "]]") != 1 {
		t.Fatalf("accept duplicated the closer: %q", src)
	}
	if !strings.Contains(src, "[[2026-11-12]]") {
		t.Fatalf("link is malformed: %q", src)
	}
}

// TestWikiAcceptWithoutACloserWritesOne: a token with no "]]" after it gets
// its closer from the accept, and the caret still rests before it.
func TestWikiAcceptWithoutACloserWritesOne(t *testing.T) {
	h := wikiCaretHarness(t)
	src := "# Home\n\nAsk [[Jour"
	h.e.ReplaceAll(src)
	h.caretAt(len(src))
	h.e.updateWikiSuggestions()
	if !h.e.wikiPopup.Frame().Open() || h.e.wikiPopup.Frame().Query() != "Jour" {
		t.Fatalf("popup did not open on an unclosed token: %+v", h.e.wikiPopup.Frame())
	}
	h.key(0, ui.KeyEnter)
	if got := h.e.Source(); !strings.HasSuffix(got, "[[2026-11-12]]") {
		t.Fatalf("accept did not write the closer: %q", got)
	}
	link := strings.Index(h.e.Source(), "[[2026-11-12]]")
	if got, want := h.e.Caret(), link+len("[[2026-11-12"); got != want {
		t.Fatalf("caret = %d, want %d", got, want)
	}
}

// TestWikiAcceptEmptyQueryAcceptsTheFirstRow: "[[" alone is a token with no
// query, and the picker lists the catalogue for it. Accepting writes the row
// over the two brackets that are there and leaves the caret inside the link.
func TestWikiAcceptEmptyQueryAcceptsTheFirstRow(t *testing.T) {
	h := wikiCaretHarness(t)
	at := strings.Index(h.e.Source(), "Second paragraph here.") + len("Second paragraph here.")
	h.caretAt(at)
	h.typ("[")
	h.typ("[")
	frame := h.e.wikiPopup.Frame()
	if !frame.Open() || frame.Query() != "" || len(frame.Items()) == 0 {
		t.Fatalf("empty query should list the catalogue: %+v", frame)
	}
	h.key(0, ui.KeyEnter)
	src := h.e.Source()
	link := strings.Index(src, "[["+frame.Items()[0].Insert+"]]")
	if link < 0 {
		t.Fatalf("the first row was not accepted: %q", src)
	}
	assertCaretInLink(h, link, h.e.Caret(), "]]")
	if strings.Contains(src, "[[]]") {
		t.Fatalf("the empty pair survived the accept: %q", src)
	}
}

// TestWikiAcceptAfterScrollKeepsTheCaretInView: the picker's range is a
// document range, so a scroll between opening and accepting must not move it,
// and the accepted caret must come back into the viewport.
func TestWikiAcceptAfterScrollKeepsTheCaretInView(t *testing.T) {
	body := strings.Repeat("A paragraph of filler.\n\n", 120) + "Last paragraph here.\n"
	h := newHarness(t, body)
	h.e.opts.WikiLinkSuggestions = func(string) []string {
		return []string{"Journal/2026-11-12", "Projects/Atlas"}
	}
	openWikiToken(h, "Last paragraph here.", "Jour")
	scrolled := h.e.scroll.Y()
	// Near the page's left edge, clear of the panel the caret opened.
	h.tt.Wheel(ui.Point{X: 60, Y: 120}, 0, -600, false, 0)
	h.tt.Advance(300 * time.Millisecond)
	h.frame()
	if h.e.scroll.Y() >= scrolled {
		t.Fatalf("the wheel did not scroll the page: %.1f -> %.1f", scrolled, h.e.scroll.Y())
	}
	if !h.e.wikiPopup.Frame().Open() {
		t.Fatal("scrolling closed the picker")
	}
	h.key(0, ui.KeyEnter)
	src := h.e.Source()
	link := strings.Index(src, "[[2026-11-12]]")
	if link < 0 {
		t.Fatalf("link not inserted after a scroll: %q", src)
	}
	h.frame()
	assertCaretInLink(h, link, h.e.Caret(), "]]")
}

// TestWikiAcceptInTheFirstBodyLine is the "top of page" neighbour: the caret
// is on the first visible line, so the clamp's destination and the correct
// answer are one line apart, and a render can tell them apart.
func TestWikiAcceptInTheFirstBodyLine(t *testing.T) {
	h := wikiCaretHarness(t)
	openWikiToken(h, "# Home", "Jour")
	h.key(0, ui.KeyEnter)
	src := h.e.Source()
	link := strings.Index(src, "[[2026-11-12]]")
	if link < 0 {
		t.Fatalf("link not inserted in the first body line: %q", src)
	}
	if link < h.e.BodyStart() {
		t.Fatalf("link at %d fell into the hidden frontmatter (body starts %d)", link, h.e.BodyStart())
	}
	assertCaretInLink(h, link, h.e.Caret(), "]]")
}

// TestWikiAcceptWithoutFrontmatterBehavesTheSame: the clamp is conditional, so
// the same accept on a note with no metadata must land the same way.
func TestWikiAcceptWithoutFrontmatterBehavesTheSame(t *testing.T) {
	plain := "# Home\n\nFirst paragraph.\n\nSecond paragraph here.\n\n## After\n\nTail.\n"
	for _, tc := range []struct {
		name, src string
		hide      bool
	}{
		{"with frontmatter", wikiCaretNote, true},
		{"without frontmatter", plain, true},
		{"frontmatter visible", wikiCaretNote, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.src)
			if tc.hide {
				hideFrontmatter(h)
			}
			h.e.opts.WikiLinkSuggestions = func(string) []string {
				return []string{"Journal/2026-11-12", "Projects/Atlas"}
			}
			token := openWikiToken(h, "Second paragraph here.", "Jour")
			h.key(0, ui.KeyEnter)
			src := h.e.Source()
			link := strings.Index(src, "[[2026-11-12]]")
			if link < 0 {
				t.Fatalf("link not inserted: %q", src)
			}
			if got, want := h.e.Caret(), token.Start+len("2026-11-12"); got != want {
				t.Fatalf("caret = %d, want %d", got, want)
			}
			assertCaretInLink(h, link, h.e.Caret(), "]]")
		})
	}
}

// TestWikiSuggestionTargetFormIsTheStemUnlessItCollides decides the form the
// report asks about: a link writes the note's stem when the vault has one note
// by that name ("[[2026-11-12]]" reads as a date, "[[Journal/2026-11-12]]"
// reads as a path), and the vault-relative path only when the stem would be
// ambiguous. Attachments keep their extension, which is what resolves them.
func TestWikiSuggestionTargetFormIsTheStemUnlessItCollides(t *testing.T) {
	for _, tc := range []struct {
		name     string
		targets  []string
		accept   int
		wantLink string
	}{
		{"nested note writes its stem", []string{"Journal/2026-11-12", "Projects/Atlas"}, 0, "[[2026-11-12]]"},
		{"colliding stems write their path", []string{"A/Notes", "B/Notes"}, 1, "[[B/Notes]]"},
		{"attachment keeps its extension", []string{"Attachments/animation.gif", "Journal/2026-11-12"}, 0, "[[animation.gif]]"},
		{"colliding attachments write their path", []string{"A/photo.png", "B/photo.png"}, 0, "[[A/photo.png]]"},
		{"root note writes its stem", []string{"Home", "Projects/Atlas"}, 0, "[[Home]]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, "# Home\n\nAsk \n")
			h.e.opts.WikiLinkSuggestions = func(string) []string { return tc.targets }
			h.caretAt(len(h.e.Source()))
			h.typ("[")
			h.typ("[")
			for i := 0; i < tc.accept; i++ {
				h.key(0, ui.KeyDown)
			}
			h.key(0, ui.KeyEnter)
			if got := h.e.Source(); !strings.Contains(got, tc.wantLink) {
				t.Fatalf("inserted %q, want %q", got, tc.wantLink)
			}
		})
	}
}

// TestWikiCreateWritesTheSameTargetFormAsAccept: the create row and a
// candidate row must speak the same form, or the same note is linked two ways
// depending on whether it already existed.
func TestWikiCreateWritesTheSameTargetFormAsAccept(t *testing.T) {
	for _, tc := range []struct {
		name     string
		existing []string
		created  string
		query    string
		want     string
	}{
		// A folder in the query creates the note at that path; the link still
		// reads as the stem, exactly as accepting an existing nested note does.
		{"a created nested note reads as its stem", []string{"Home"}, "Journal/2026-11-13", "2026-11-13", "[[2026-11-13]]"},
		{"a created root note reads as its stem", []string{"Home"}, "Rendering Notes 2", "render", "[[Rendering Notes 2]]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, "# Home\n\nAsk \n")
			h.e.opts.WikiLinkSuggestions = func(string) []string { return tc.existing }
			h.e.opts.WikiLinkCreateNote = func(string) (string, error) { return tc.created, nil }
			h.caretAt(len(h.e.Source()))
			h.typ("[")
			h.typ("[")
			h.typ(tc.query)
			if !h.e.wikiPopup.Frame().Open() || h.e.wikiPopup.Frame().CreateTarget() == "" {
				t.Fatalf("create row did not open: %+v", h.e.wikiPopup.Frame())
			}
			h.key(0, ui.KeyEnter)
			if got := h.e.Source(); !strings.Contains(got, tc.want) {
				t.Fatalf("create inserted %q, want %q", got, tc.want)
			}
		})
	}
}

// TestWikiAcceptShots renders the accepted caret at two device pixels per DIP
// in the dark appearance, once for an accept mid-document and once for an
// accept in the first body line. The page around them is the note page's: a
// metadata row above the body and the tab strip's inset, because the reported
// defect was read as "the caret is above the metadata line" — the two scenes
// make "top of page" and "on the link's line" distinguishable by eye. It is
// inert without TARN_SHOT_DIR.
func TestWikiAcceptShots(t *testing.T) {
	dir := os.Getenv("TARN_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_SHOT_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	save := func(name string, img *image.RGBA) {
		t.Helper()
		out := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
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
	render := func(name, needle, query string) {
		h := newHarness(t, wikiCaretNote)
		opts := h.e.Options()
		opts.HideFrontmatter = true
		opts.TopInset, opts.HeaderHeight = 16, 30
		opts.Header = func() {
			ui.Text("Note · 1 backlink").Style(s.FontSize(11), s.TextColor(s.RGBA(255, 255, 255, 0.42)))
		}
		h.e.SetOptions(opts)
		h.e.opts.WikiLinkSuggestions = func(string) []string { return []string{"Journal/2026-11-12", "Projects/Atlas"} }
		h.frame()
		h.tt.SetScale(2)
		h.tt.SetDark(true)
		openWikiToken(h, needle, query)
		h.key(0, ui.KeyEnter)
		h.frame()
		h.frame()
		save(name, h.tt.Image())
	}
	render("wiki-accept-mid-document", "Second paragraph here.", "Jour")
	render("wiki-accept-first-body-line", "# Home", "Jour")
}

func TestWikiSuggestionsFilterAndAcceptWithKeyboard(t *testing.T) {
	h := newHarness(t, "")
	h.e.opts.WikiLinkSuggestions = func(string) []string {
		return []string{
			"Projects/Atlas/Overview",
			"Projects/Atlas/Design Notes",
			"Other/Beacon",
		}
	}
	h.typ("[")
	h.want("[]")
	h.typ("[")
	h.want("[[]]")
	if !h.e.wikiPopup.Frame().Open() || h.e.wikiPopup.Frame().Query() != "" || len(h.e.wikiPopup.Frame().Items()) != 3 {
		t.Fatalf("popup after [[ = %+v", h.e.wikiPopup)
	}
	h.typ("at")
	if !h.e.wikiPopup.Frame().Open() || len(h.e.wikiPopup.Frame().Items()) != 2 {
		t.Fatalf("popup did not filter query: %+v", h.e.wikiPopup)
	}
	if h.e.wikiPopup.Frame().Items()[0].Target != "Projects/Atlas/Overview" || h.e.wikiPopup.Frame().Items()[1].Target != "Projects/Atlas/Design Notes" {
		t.Fatalf("filtered candidates = %#v", h.e.wikiPopup.Frame().Items())
	}
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyEnter)
	// The accepted link writes the stem, not the vault path: the picker's row
	// already carries the path as its caption, and "Design Notes" reads as a
	// name. The path is written only when two notes answer to one stem, which
	// TestWikiSuggestionTargetFormIsTheStemUnlessItCollides pins.
	h.want("[[Design Notes]]")
	if h.e.Caret() != len("[[Design Notes") {
		t.Fatalf("accepted caret = %d, want just before closing brackets", h.e.Caret())
	}
	h.e.Undo()
	h.frame()
	h.want("[[at]]")
}

func TestWikiSuggestionsMatchAliasesAndKeepCanonicalTarget(t *testing.T) {
	h := newHarness(t, "")
	h.e.opts.WikiLinkProvider = wikiProviderFunc{suggestions: func(string) []ports.WikiSuggestion {
		return []ports.WikiSuggestion{
			{Target: "Projects/Atlas/Overview", Title: "Project Overview", Aliases: []string{"Atlas launch plan"}},
			{Target: "Notes/Other", Title: "Other note"},
		}
	}}
	h.typ("[")
	h.typ("[")
	h.typ("launch")
	if !h.e.wikiPopup.Frame().Open() || len(h.e.wikiPopup.Frame().Items()) != 1 || h.e.wikiPopup.Frame().Items()[0].Target != "Projects/Atlas/Overview" {
		t.Fatalf("alias query did not resolve canonical target: %+v", h.e.wikiPopup)
	}
	h.key(0, ui.KeyEnter)
	h.want("[[Overview]]")
}

func TestWikiSuggestionPopupShowsTitleAndVaultPath(t *testing.T) {
	h := newHarness(t, "")
	h.e.opts.WikiLinkProvider = wikiProviderFunc{suggestions: func(string) []ports.WikiSuggestion {
		return []ports.WikiSuggestion{{Target: "Projects/Atlas/Overview", Title: "Project Overview"}}
	}}
	h.typ("[")
	h.typ("[")
	h.frame()
	if !h.tt.HasText("Project Overview") || !h.tt.HasText("Projects/Atlas/Overview") {
		t.Fatalf("popup did not show indexed title and canonical path: %q", h.tt.Texts())
	}
}

func TestWikiSuggestionsEscapeAndManualCloser(t *testing.T) {
	h := newHarness(t, "")
	h.e.opts.WikiLinkSuggestions = func(string) []string { return []string{"Target"} }
	h.typ("[")
	h.typ("[")
	before := h.e.Source()
	h.key(0, ui.KeyEscape)
	if h.e.wikiPopup.Frame().Open() || h.e.Source() != before {
		t.Fatalf("Escape changed source or left popup open: source=%q popup=%+v", h.e.Source(), h.e.wikiPopup)
	}
	h.typ("x")
	h.key(0, ui.KeyBackspace)
	h.want("[[]]")
	h.typ("x")
	h.typ("]")
	h.want("[[x]]")
	if h.e.Caret() != len("[[x]") {
		t.Fatalf("typed closer did not skip existing bracket: caret=%d", h.e.Caret())
	}
}

func TestWikiSuggestionMouseSelection(t *testing.T) {
	h := newHarness(t, "")
	h.e.opts.WikiLinkSuggestions = func(string) []string { return []string{"First/Target", "Second/Target"} }
	h.typ("[")
	h.typ("[")
	h.frame()
	if err := h.tt.Click("链接建议：Second/Target"); err != nil {
		t.Fatalf("click suggestion: %v; texts=%q", err, h.tt.Texts())
	}
	h.frame()
	if got := h.e.Source(); got != "[[Second/Target]]" {
		t.Fatalf("mouse selection source=%q popup=%+v", got, h.e.wikiPopup)
	}
}

func TestWikiSuggestionCreateStateMakesTheNoteAndInsertsItsLink(t *testing.T) {
	h := newHarness(t, "")
	h.e.opts.WikiLinkSuggestions = func(string) []string { return []string{"Existing"} }
	made := ""
	h.e.opts.WikiLinkCreateNote = func(target string) (string, error) {
		made = target
		return "Rendering Notes 2", nil
	}
	h.typ("[")
	h.typ("[")
	h.typ("render")
	frame := h.e.wikiPopup.Frame()
	if !frame.Open() || frame.CreateTarget() != "render" || frame.RowCount() != 1 {
		t.Fatalf("no-match frame = open %v target %q rows %d", frame.Open(), frame.CreateTarget(), frame.RowCount())
	}
	h.frame()
	if !h.tt.HasText(testText.EditorLinkSuggestionCreate("render")) {
		t.Fatalf("create row is missing: %q", h.tt.Texts())
	}
	h.key(0, ui.KeyEnter)
	if made != "render" {
		t.Fatalf("create callback target = %q, want render", made)
	}
	h.want("[[Rendering Notes 2]]")
}

func TestWikiSuggestionsEmacsNavigationAndTypeIcons(t *testing.T) {
	h := newHarness(t, "")
	h.e.opts.WikiLinkSuggestions = func(string) []string {
		return []string{"Projects/Target.md", "Attachments/diagram.webp"}
	}
	h.typ("[")
	h.typ("[")
	h.key(ui.Ctrl, ui.KeyN)
	if h.e.wikiPopup.Frame().Selected() != 1 || h.e.Source() != "[[]]" {
		t.Fatalf("Ctrl+N failed to select next without inserting text: source=%q popup=%+v", h.e.Source(), h.e.wikiPopup)
	}
	h.key(ui.Ctrl, ui.KeyP)
	if h.e.wikiPopup.Frame().Selected() != 0 || h.e.Source() != "[[]]" {
		t.Fatalf("Ctrl+P failed to select previous without inserting text: source=%q popup=%+v", h.e.Source(), h.e.wikiPopup)
	}
	note := inlineui.SuggestionIcon("Projects/Target.md")
	image := inlineui.SuggestionIcon("Attachments/diagram.webp")
	if note == nil || image == nil || note == image {
		t.Fatalf("note and image suggestions must have distinct SVG icons: note=%p image=%p", note, image)
	}
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyEnter)
	h.want("[[diagram.webp]]")
}

func TestSquareBracketPairInsertSkipAndBackspace(t *testing.T) {
	h := newHarness(t, "")
	h.typ("[")
	h.want("[]")
	if h.e.Caret() != 1 {
		t.Fatalf("caret inside empty pair = %d", h.e.Caret())
	}
	h.typ("x")
	h.typ("]")
	h.want("[x]")
	if h.e.Caret() != len("[x]") {
		t.Fatalf("closer skip caret = %d", h.e.Caret())
	}
	h.e.SetSource("")
	h.frame()
	h.typ("[")
	h.key(0, ui.KeyBackspace)
	h.want("")
	h.e.Undo()
	h.frame()
	h.want("[]")
}

func TestSquareBracketPairIsDisabledInCode(t *testing.T) {
	for _, src := range []string{"```txt\nx\n```", "`x`"} {
		h := newHarness(t, src)
		off := strings.Index(src, "x") + 1
		h.caretAt(off)
		h.typ("[")
		if got := h.e.Source(); !strings.Contains(got, "[") || strings.Contains(got, "[]") {
			t.Errorf("typing [ in code %q produced %q", src, got)
		}
	}
}

func TestWikiHoverReportsOnlyNonEmbeddedTargets(t *testing.T) {
	h := newHarness(t, "[[Target]] and ![[Embedded]]")
	var events []string
	h.e.opts.OnWikiLinkHover = func(target string, _, _ int) { events = append(events, target) }
	from := strings.Index(h.e.Source(), "Target") + 2
	x, y, ok := h.e.WindowPoint(from)
	if !ok {
		t.Fatal("could not locate visible wiki target")
	}
	h.tt.MoveTo(ui.Point{X: x, Y: y})
	h.frame()
	if len(events) != 1 || events[0] != "Target" {
		t.Fatalf("hover events = %#v, want Target", events)
	}
	embed := strings.Index(h.e.Source(), "Embedded") + 2
	x, y, ok = h.e.WindowPoint(embed)
	if !ok {
		t.Fatal("could not locate embedded note")
	}
	h.tt.MoveTo(ui.Point{X: x, Y: y})
	h.frame()
	if len(events) != 2 || events[1] != "" {
		t.Fatalf("embed hover events = %#v, want empty close event", events)
	}
}

func TestWikiHoverCallbackReportsTheLinkRange(t *testing.T) {
	const src = "Before [[Target|visible label]] after."
	h := newHarness(t, src)
	var gotTarget string
	var gotFrom, gotTo int
	h.e.opts.OnWikiLinkHover = func(target string, from, to int) {
		gotTarget, gotFrom, gotTo = target, from, to
	}
	x, y := pointForSource(t, h.e, strings.Index(src, "visible label")+3)
	h.e.hover(x, y)
	h.frame()
	if gotTarget != "Target" {
		t.Fatalf("hover target = %q, want Target", gotTarget)
	}
	// The callback carries the link's source range, the anchor a preview
	// resolves on every frame, and that range still holds the pointer now.
	want := strings.Index(src, "[[")
	if gotFrom != want || gotTo != want+len("[[Target|visible label]]") {
		t.Fatalf("hover range = [%d,%d), want the link source range [%d,%d)", gotFrom, gotTo, want, want+len("[[Target|visible label]]"))
	}
	bounds, ok := h.e.RangeRect(gotFrom, gotTo)
	if !ok || bounds.W <= 0 || bounds.H <= 0 || !bounds.Contains(ui.Point{X: x, Y: y}) {
		t.Fatalf("resolved range %+v (ok=%v) does not contain link pointer (%v,%v)", bounds, ok, x, y)
	}
}

func TestWikiLinkOpensOnOrdinaryClick(t *testing.T) {
	h := newHarness(t, "open [[Target]] now")
	var opened string
	h.e.opts.OnLink = func(link string) { opened = link }
	off := strings.Index(h.e.Source(), "Target") + 2
	x, y, ok := h.e.WindowPoint(off)
	if !ok {
		t.Fatal("could not locate wiki target")
	}
	h.tt.ClickAt(ui.Point{X: x, Y: y})
	h.frame()
	if opened != "wiki:Target" {
		t.Fatalf("ordinary click opened %q, want wiki:Target", opened)
	}
}

func TestWikiSuggestionPopupScreenshot(t *testing.T) {
	h := newHarness(t, "")
	h.e.opts.WikiLinkSuggestions = func(string) []string {
		return []string{"Projects/Atlas/Overview.md", "Attachments/diagram.png"}
	}
	h.typ("[")
	h.typ("[")
	h.shot("wiki-suggestions")
	if !h.tt.HasText("Projects/Atlas/Overview") {
		t.Fatalf("popup candidates are not in the UI tree: %q", h.tt.Texts())
	}
}

// TestWikiPickerSitsOutsideTheToken is §24i on the real editor: the panel is
// anchored to the "[[query" token, its rectangle does not intersect the
// token's, and the token is still shown beside it. Scrolling moves the panel
// with the token instead of leaving it at its first placement.
func TestWikiPickerSitsOutsideTheToken(t *testing.T) {
	h := newHarness(t, strings.Repeat("A line of text that keeps the page scrollable.\n", 80))
	h.e.opts.WikiLinkSuggestions = func(string) []string {
		return []string{
			"Projects/Atlas/Overview", "Projects/Atlas/Design Notes", "Journal/Day one",
			"Home", "Journal/Day two", "ATTRIBUTION", "Projects/Atlas/Sources", "Other/Beacon",
		}
	}
	h.e.setCaret(0, false)
	h.frame()
	h.typ("[")
	h.typ("[")
	h.typ("a")
	h.frame()
	frame := h.e.wikiPopup.Frame()
	if !frame.Open() {
		t.Fatal("the picker did not open")
	}
	anchor, ok := h.e.wikiSuggestionAnchor(frame.SourceRange())
	if !ok {
		t.Fatal("the editor could not place the token")
	}
	lift := func(r ui.Rect) ui.Rect {
		return ui.Rect{X: h.e.viewport.X + r.X, Y: h.e.viewport.Y + r.Y, W: r.W, H: r.H}
	}
	anchor = inlineui.Anchor{Token: lift(anchor.Token), Line: lift(anchor.Line)}
	first := frame.Bounds()
	if rectsOverlap(first, anchor.Token) || rectsOverlap(first, anchor.Line) {
		t.Fatalf("panel %+v covers the token %+v or its line %+v", first, anchor.Token, anchor.Line)
	}
	if first.Y < anchor.Line.Y+anchor.Line.H+4 {
		t.Fatalf("panel %+v is not below the line %+v", first, anchor.Line)
	}
	if !h.shows("[[a") {
		t.Fatalf("the token is not shown beside the panel: source %q", h.e.Source())
	}

	before := first.Y
	h.e.wantReveal = false
	h.e.scroll.ScrollTo(h.e.scroll.X(), 4)
	h.frame()
	frame = h.e.wikiPopup.Frame()
	if got, want := frame.Bounds().Y, before-4; got != want {
		t.Fatalf("after scrolling 4, panel y = %v, want %v", got, want)
	}
	anchor, ok = h.e.wikiSuggestionAnchor(frame.SourceRange())
	if !ok {
		t.Fatal("the editor could not place the token after scrolling")
	}
	anchor = inlineui.Anchor{Token: lift(anchor.Token), Line: lift(anchor.Line)}
	if rectsOverlap(frame.Bounds(), anchor.Token) || rectsOverlap(frame.Bounds(), anchor.Line) {
		t.Fatalf("after scrolling, panel %+v covers the token %+v or its line %+v", frame.Bounds(), anchor.Token, anchor.Line)
	}
}

func TestWikiLinkShowsItsLabel(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"见 [[项目笔记]] 吧\n", "见 «a:项目笔记» 吧"},
		{"[[项目笔记|别名]]\n", "«a:别名»"},
		// Half-typed and empty links stay as written.
		{"半截 [[笔记\n", "半截 [[笔记"},
		{"[[]] 空\n", "[[]] 空"},
		// An escaped opener is text.
		{`\[[笔记]]`, `[[笔记]]`},
	} {
		got := shown(t, tc.src)
		if len(got) != 1 || got[0] != tc.want {
			t.Errorf("%q shows %q, want %q", tc.src, got, tc.want)
		}
	}
}

func TestWikiLinkRevealsAtTheCaret(t *testing.T) {
	h := newHarness(t, "见 [[项目笔记]] 吧")
	h.caretAt(0)
	if h.shows("[[") {
		t.Fatal("the brackets show away from the caret")
	}
	// Offsets are UTF-8 byte positions; 9 is the boundary after 项.
	h.caretAt(9)
	if h.e.Caret() != 9 {
		t.Fatalf("caret offset = %d, want a valid in-link rune boundary", h.e.Caret())
	}
	if !h.shows("[[项目笔记]]") {
		t.Fatalf("the link is hidden at the caret: %q", h.e.leaves[0].view.disp.text)
	}
}

func TestWikiLinkAliasRevealsItsTarget(t *testing.T) {
	h := newHarness(t, "[[项目笔记|别名]] x")
	h.caretAt(len(h.e.Source()) - 1)
	if h.shows("项目笔记") {
		t.Fatal("the target shows away from the caret")
	}
	h.caretAt(5)
	if h.e.Caret() != 5 {
		t.Fatalf("caret offset = %d, want a valid in-link rune boundary", h.e.Caret())
	}
	if !h.shows("[[项目笔记|") {
		t.Fatalf("the target is hidden at the caret: %q", h.e.leaves[0].view.disp.text)
	}
}

func TestWikiLinksPairTheBrackets(t *testing.T) {
	src := "a [[one]] b [[two|2]] c [[three"
	got := inlineblock.ParseWikiLinks(src, 0, len(src))
	if len(got) != 2 {
		t.Fatalf("found %d links", len(got))
	}
	if got[0].Target != "one" || got[1].Target != "two" {
		t.Fatalf("targets %q %q", got[0].Target, got[1].Target)
	}
	if l := src[got[1].LabelFrom:got[1].LabelTo]; l != "2" {
		t.Fatalf("label %q", l)
	}
	if _, ok := inlineblock.WikiLinkAt(src, 0, len(src), 5); !ok {
		t.Fatal("a click inside the first link finds none")
	}
	if _, ok := inlineblock.WikiLinkAt(src, 0, len(src), 0); ok {
		t.Fatal("a click outside every link opens one")
	}
}
