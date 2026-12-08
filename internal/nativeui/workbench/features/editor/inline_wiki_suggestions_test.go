package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	inlineui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/blocks/inline"
	vaultlinks "github.com/wheregrassdreams/tarn/vault/links"
)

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
	h.e.opts.WikiLinkSuggestionDetails = func(string) []vaultlinks.Suggestion {
		return []vaultlinks.Suggestion{
			{Target: "Projects/Atlas/Overview", Title: "Project Overview", Aliases: []string{"Atlas launch plan"}},
			{Target: "Notes/Other", Title: "Other note"},
		}
	}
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
	h.e.opts.WikiLinkSuggestionDetails = func(string) []vaultlinks.Suggestion {
		return []vaultlinks.Suggestion{{Target: "Projects/Atlas/Overview", Title: "Project Overview"}}
	}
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
	if !h.tt.HasText(i18n.EditorLinkSuggestionCreate("render")) {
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
	h.tt.Move(x, y)
	h.frame()
	if len(events) != 1 || events[0] != "Target" {
		t.Fatalf("hover events = %#v, want Target", events)
	}
	embed := strings.Index(h.e.Source(), "Embedded") + 2
	x, y, ok = h.e.WindowPoint(embed)
	if !ok {
		t.Fatal("could not locate embedded note")
	}
	h.tt.Move(x, y)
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
	if !ok || bounds.W <= 0 || bounds.H <= 0 || !bounds.Contains(x, y) {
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
	h.tt.ClickAt(x, y)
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
	h.e.scroll.Y = 4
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
