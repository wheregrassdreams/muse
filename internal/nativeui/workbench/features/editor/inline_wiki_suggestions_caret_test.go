package editor

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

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
	if box.Y < h.e.scroll.Y-1 || box.Y+box.H > h.e.scroll.Y+h.e.viewH+1 {
		h.t.Fatalf("caret box Y=%.1f..%.1f is outside the viewport %.1f..%.1f",
			box.Y, box.Y+box.H, h.e.scroll.Y, h.e.scroll.Y+h.e.viewH)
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
			src, h.e.Caret(), h.e.BodyStart(), box, ok, h.e.scroll.Y)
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
	scrolled := h.e.scroll.Y
	// Near the page's left edge, clear of the panel the caret opened.
	h.tt.Wheel(60, 120, 0, -600)
	h.tt.Advance(300 * time.Millisecond)
	h.frame()
	if h.e.scroll.Y >= scrolled {
		t.Fatalf("the wheel did not scroll the page: %.1f -> %.1f", scrolled, h.e.scroll.Y)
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
