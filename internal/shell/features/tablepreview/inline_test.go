package tablepreview

import (
	"reflect"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/preview/viewer"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/markdown/render"
)

func joinSpanTexts(spans []inlineSpan) string {
	var b strings.Builder
	for _, span := range spans {
		b.WriteString(span.text)
	}
	return b.String()
}

// shapedWidth is the width the renderer would actually shape for one line, at
// content scale 1. It is the pixel-facing companion to the layout's own
// measurement and does not trust line.rect.W.
func shapedWidth(t *testing.T, lay *tableLayout, cell tableCell, line cellLine) float32 {
	t.Helper()
	spans := lay.lineSpans(cell, line, 1, nil, false)
	// Shape the whole line the way the renderer does, but take the fallback
	// base font from the line's own first span so a headless build without a
	// shaper (which measures spans at the base font) does not resize code.
	font := lay.font.spanFont(cell.weight, line.spans[0].style)
	// TODO(mygo 1.0): ui.ShapeRichText takes style attributes in place of a ui.Font in 1.0: s.Of(s.Font(family), s.FontSize(size), s.FontWeight(weight), s.Italic(…), s.FontFeatures(…), s.LineHeight(…))
	w, _ := ui.ShapeRichText(spans, font, 0).Size()
	return w
}

func selectAll(layer *viewer.TextLayer) viewer.Selection {
	last := layer.Runs[len(layer.Runs)-1]
	return viewer.Selection{
		Active: true,
		Anchor: viewer.Caret{Run: 0},
		Focus:  viewer.Caret{Run: len(layer.Runs) - 1, Offset: runeLen(last.Text)},
	}
}

func TestInlineStylesReachTheRuns(t *testing.T) {
	linkURL := "https://example.test/docs"
	snapshot := TableSnapshot{Cells: [][]string{{
		"**bold**", "*italic*", "~~strike~~", "`code`", "[label](" + linkURL + ")",
	}}}
	lay := newTableLayout(snapshot, testFont())

	type want struct {
		text  string
		style inlineStyle
	}
	wants := []want{
		{text: "bold", style: inlineStyle{bold: true}},
		{text: "italic", style: inlineStyle{italic: true}},
		{text: "strike", style: inlineStyle{strike: true}},
		{text: "code", style: inlineStyle{code: true}},
		{text: "label", style: inlineStyle{link: linkURL}},
	}
	for col, expected := range wants {
		cell := lay.cells[col]
		line := cell.lines[0]
		if len(line.spans) == 0 {
			t.Fatalf("column %d line has no spans", col)
		}
		if got := joinSpanTexts(line.spans); got != expected.text {
			t.Fatalf("column %d painted text = %q, want %q (spans %+v)", col, got, expected.text, line.spans)
		}
		if len(line.spans) != 1 {
			t.Fatalf("column %d spans = %+v, want one styled run", col, line.spans)
		}
		if got := line.spans[0].style; got != expected.style {
			t.Fatalf("column %d style = %+v, want %+v", col, got, expected.style)
		}
		if line.draw != expected.text || cell.text != expected.text {
			t.Fatalf("column %d draw %q text %q, want %q", col, line.draw, cell.text, expected.text)
		}
		// What the renderer shapes is the spans, never the source line, so a
		// marker can only reach the glass by leaking into a span.
		painted := lay.lineSpans(cell, line, 1, nil, false)
		var b strings.Builder
		for _, span := range painted {
			b.WriteString(span.Text)
		}
		if got := b.String(); got != expected.text {
			t.Fatalf("column %d renderer paints %q, want %q", col, got, expected.text)
		}
		// The drawing layer must consume the style flags, not just the text.
		u := painted[0]
		switch col {
		case 0:
			if u.Weight != boldWeight {
				t.Fatalf("bold paint weight = %d, want %d", u.Weight, boldWeight)
			}
		case 1:
			if !u.Italic {
				t.Fatal("italic paint span is not italic")
			}
		case 2:
			if !u.Strikethrough {
				t.Fatal("strike paint span has no strikethrough")
			}
		case 3:
			if u.Font != monoFamily || u.Background == (s.Color{}) {
				t.Fatalf("code paint span = %+v, want mono + background", u)
			}
		case 4:
			if !u.Underline || u.Color != theme.From(s.Color{}, false).Link {
				t.Fatalf("link paint span = %+v, want link ink + underline", u)
			}
		}
		for _, marker := range []string{"**", "~~", "`", "]("} {
			if strings.Contains(b.String(), marker) {
				t.Fatalf("column %d painted marker %q in %q", col, marker, b.String())
			}
		}
	}

	const wantCopy = "bold\titalic\tstrike\tcode\tlabel"
	if got := lay.layer.SelectedText(selectAll(lay.layer)); got != wantCopy {
		t.Fatalf("copy = %q, want %q", got, wantCopy)
	}
}

func TestNestedAndEscapedEmphasis(t *testing.T) {
	snapshot := TableSnapshot{Cells: [][]string{{
		"**a *b* c**",
		`\*not italic\*`,
		"`a *b* _c_`",
		"***both***",
	}}}
	lay := newTableLayout(snapshot, testFont())

	nested := lay.cells[0].lines[0]
	if got := nested.draw; got != "a b c" {
		t.Fatalf("nested draw = %q, want %q", got, "a b c")
	}
	type part struct {
		text         string
		bold, italic bool
	}
	wantParts := []part{
		{text: "a ", bold: true},
		{text: "b", bold: true, italic: true},
		{text: " c", bold: true},
	}
	if len(nested.spans) != len(wantParts) {
		t.Fatalf("nested spans = %+v, want %d parts", nested.spans, len(wantParts))
	}
	for i, expected := range wantParts {
		got := nested.spans[i]
		if got.text != expected.text || got.style.bold != expected.bold || got.style.italic != expected.italic {
			t.Fatalf("nested span %d = %+v, want %+v", i, got, expected)
		}
	}

	escaped := lay.cells[1].lines[0]
	if got := escaped.draw; got != "*not italic*" {
		t.Fatalf("escaped draw = %q, want literal asterisks", got)
	}
	for _, span := range escaped.spans {
		if span.style.italic {
			t.Fatalf("escaped asterisks became italic: %+v", span)
		}
	}

	code := lay.cells[2].lines[0]
	if len(code.spans) != 1 || !code.spans[0].style.code {
		t.Fatalf("code spans = %+v, want one code run", code.spans)
	}
	if got := code.spans[0].text; got != "a *b* _c_" {
		t.Fatalf("code content = %q, want it verbatim", got)
	}
	if code.spans[0].style.italic || code.spans[0].style.bold || code.spans[0].style.strike {
		t.Fatalf("code span interpreted inner markers: %+v", code.spans[0])
	}

	both := lay.cells[3].lines[0]
	if len(both.spans) != 1 || !both.spans[0].style.bold || !both.spans[0].style.italic {
		t.Fatalf("***both*** = %+v, want one bold+italic run", both.spans)
	}
}

func TestCodeSpanBreaksInsteadOfOverflowing(t *testing.T) {
	code := strings.Repeat("a*b*c;", 120)
	lay := newTableLayout(TableSnapshot{Cells: [][]string{{"`" + code + "`"}}}, testFont())
	cell := lay.cells[0]
	if len(cell.lines) < 2 {
		t.Fatalf("long code fitted on %d line, want wrapping", len(cell.lines))
	}
	var joined strings.Builder
	for i, line := range cell.lines {
		if len(line.spans) == 0 {
			t.Fatalf("line %d has no spans", i)
		}
		for _, span := range line.spans {
			if !span.style.code {
				t.Fatalf("line %d span %+v lost the code style", i, span)
			}
			if span.style.italic || span.style.bold || span.style.strike {
				t.Fatalf("line %d span %+v interpreted markers inside code", i, span)
			}
		}
		// The shaped line and the layout's own box both stay inside the
		// column: no code background or glyph may spill into a neighbour.
		if w := shapedWidth(t, lay, cell, line); w > cell.textRect.W+1 {
			t.Fatalf("line %d shaped width %v > column %v (%q)", i, w, cell.textRect.W, line.draw)
		}
		if line.rect.W > cell.textRect.W+1 {
			t.Fatalf("line %d box width %v > column %v", i, line.rect.W, cell.textRect.W)
		}
		joined.WriteString(line.text)
	}
	if got := joined.String(); got != code {
		t.Fatalf("wrapped code joined = %d bytes, want the %d-byte span verbatim", len(got), len(code))
	}
}

func TestLinkRendersTextNotMarkers(t *testing.T) {
	url := "https://example.test/a/very/long/path?with=query"
	snapshot := TableSnapshot{Cells: [][]string{{
		"[Muse docs](" + url + ")",
		"[**bold** label](https://example.test/other)",
	}}}
	lay := newTableLayout(snapshot, testFont())

	first := lay.cells[0]
	line := first.lines[0]
	if got := line.draw; got != "Muse docs" {
		t.Fatalf("link draw = %q, want the label only", got)
	}
	if strings.Contains(line.draw, "http") || strings.Contains(line.draw, "](") {
		t.Fatalf("link painted its target: %q", line.draw)
	}
	if len(line.spans) != 1 || line.spans[0].style.link != url {
		t.Fatalf("link spans = %+v, want label with target %q", line.spans, url)
	}
	if first.text != "Muse docs" {
		t.Fatalf("copy text = %q, want %q", first.text, "Muse docs")
	}
	// The URL is carried only for a future tooltip; no tooltip is painted in
	// a table cell today, so it must not become visible text.
	painted := lay.lineSpans(first, line, 1, nil, false)
	if len(painted) != 1 || painted[0].Underline != true {
		t.Fatalf("link paint spans = %+v, want an underlined label", painted)
	}

	second := lay.cells[1].lines[0]
	if got := second.draw; got != "bold label" {
		t.Fatalf("styled link label = %q", got)
	}
	if len(second.spans) != 2 {
		t.Fatalf("styled link spans = %+v, want bold and plain runs", second.spans)
	}
	for _, span := range second.spans {
		if span.style.link != "https://example.test/other" {
			t.Fatalf("span %+v lost the link target", span)
		}
	}
	if !second.spans[0].style.bold {
		t.Fatalf("first link label span = %+v, want bold", second.spans[0])
	}
}

func TestSelectionCopyAcrossStyledCellsIsPlainText(t *testing.T) {
	snapshot := TableSnapshot{Cells: [][]string{
		{"**Alpha**", "*Beta*"},
		{"`Gamma`", "[Delta](https://example.test)"},
	}}
	lay := newTableLayout(snapshot, testFont())
	if got, want := lay.layer.SelectedText(selectAll(lay.layer)), "Alpha\tBeta\nGamma\tDelta"; got != want {
		t.Fatalf("whole-table copy = %q, want %q", got, want)
	}

	// A selection that begins and ends inside differently styled runs must
	// still slice the displayed characters, not the marker source.
	partial := viewer.Selection{
		Active: true,
		Anchor: viewer.Caret{Run: 0, Offset: 2},
		Focus:  viewer.Caret{Run: 2, Offset: 3},
	}
	if got, want := lay.layer.SelectedText(partial), "pha\tBeta\nGam"; got != want {
		t.Fatalf("partial copy = %q, want %q", got, want)
	}
}

func TestWrappedStyledLinesCopyOnce(t *testing.T) {
	words := strings.Repeat("bold word ", 40)
	source := "**" + strings.TrimSuffix(words, " ") + "**"
	lay := newTableLayout(TableSnapshot{Cells: [][]string{{source}}}, testFont())
	cell := lay.cells[0]
	if len(cell.lines) < 2 {
		t.Fatalf("styled cell fitted on %d line, want wrapping", len(cell.lines))
	}
	last := lay.layer.Runs[len(lay.layer.Runs)-1]
	sel := viewer.Selection{
		Active: true,
		Anchor: viewer.Caret{Run: 0},
		Focus:  viewer.Caret{Run: len(lay.layer.Runs) - 1, Offset: runeLen(last.Text)},
	}
	got := lay.layer.SelectedText(sel)
	want := plainText(source)
	if got != want {
		t.Fatalf("wrapped copy = %q, want %q", got, want)
	}
	if n := strings.Count(got, "bold"); n != 40 {
		t.Fatalf("copy repeats the cell text across lines: %d words, want 40 (%q)", n, got)
	}
	for _, marker := range []string{"**", "`"} {
		if strings.Contains(got, marker) {
			t.Fatalf("copy carries marker %q: %q", marker, got)
		}
	}
}

func TestMixedCJKEmojiAndMarkerOnlyCellsDegradeSafely(t *testing.T) {
	snapshot := TableSnapshot{Cells: [][]string{{
		"日本語**太字**です 🚀",
		"**",
		"~~",
		"``",
		`\*`,
		"😀*emoji*",
		"==highlight==",
		"$x^2$",
		"![alt text](img.png)",
		`a \| b`,
	}}}
	lay := newTableLayout(snapshot, testFont())
	if len(lay.cells) != 10 {
		t.Fatalf("cells = %d, want 10", len(lay.cells))
	}
	for _, cell := range lay.cells {
		if len(cell.lines) == 0 {
			t.Fatalf("cell %d/%d has no line", cell.row, cell.col)
		}
	}
	if got := lay.cells[0].text; got != "日本語太字です 🚀" {
		t.Fatalf("CJK/emoji cell = %q", got)
	}
	var sawBold bool
	for _, span := range lay.cells[0].lines[0].spans {
		if span.style.bold && span.text == "太字" {
			sawBold = true
		}
	}
	if !sawBold {
		t.Fatalf("CJK bold span missing: %+v", lay.cells[0].lines[0].spans)
	}
	emoji := lay.cells[5].lines[0].spans
	if len(emoji) != 2 || emoji[0].text != "😀" || emoji[1].text != "emoji" || !emoji[1].style.italic {
		t.Fatalf("emoji/italic spans = %+v", emoji)
	}
	// Lone delimiters are not emphasis: they stay literal, without crashing
	// or consuming the cell.
	for _, col := range []int{1, 2, 3} {
		if got := lay.cells[col].text; got == "" {
			t.Fatalf("marker-only cell %d vanished", col)
		}
	}
	if got := lay.cells[4].text; got != "*" {
		t.Fatalf("escaped asterisk = %q, want %q", got, "*")
	}
	if got := lay.cells[6].text; got != "highlight" {
		t.Fatalf("highlight cell = %q, want delimiters hidden", got)
	}
	if got := lay.cells[7].text; got != "x²" {
		t.Fatalf("math cell = %q, want its readable fallback", got)
	}
	if got := lay.cells[8].text; got != "alt text" {
		t.Fatalf("image cell = %q, want the alt text without markers", got)
	}
	if got := lay.cells[9].text; got != "a | b" {
		t.Fatalf("escaped pipe cell = %q, want the literal pipe", got)
	}
}

// TestStyledCellsPaintThroughTheRenderer drives the real draw path in both
// themes: the renderer emits one paint per laid-out line from the stored
// spans, and none of the painted text carries a source marker.
func TestStyledCellsPaintThroughTheRenderer(t *testing.T) {
	snapshot := TableSnapshot{Cells: [][]string{
		{"**bold**", "*italic*", "`code`", "[link](https://example.test/x)"},
		{"~~gone~~", "日本語**太**", "![alt](img.png)", "==hi=="},
	}}
	lay := newTableLayout(snapshot, testFont())
	var painted []string
	lay.paintLine = func(cell tableCell, line cellLine, _ ui.Rect) {
		painted = append(painted, line.draw)
	}
	const want = "bold\titalic\tcode\tlink\tgone\t日本語太\talt\thi"
	for _, dark := range []bool{false, true} {
		tt := ui.NewTester(func() {
			// A frame may paint while it settles; ask what one paint emits.
			c := ui.Current()
			painted = nil
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				lay.draw(p, ui.Rect{X: 20, Y: 20, W: lay.width, H: lay.height}, 1, c.Theme())
			})
		}, 1100, 700)
		tt.SetDark(dark)
		tt.Frame()
		if got := strings.Join(painted, "\t"); got != want {
			t.Fatalf("dark=%v painted lines = %q, want %q", dark, got, want)
		}
	}
}

// neutralSpan is the style model the preview and the document renderer share:
// text plus the inline flags and link target, with no preview-only fields.
type neutralSpan struct {
	text         string
	bold, italic bool
	code, strike bool
	link         string
}

func mergeNeutral(spans []neutralSpan) []neutralSpan {
	out := make([]neutralSpan, 0, len(spans))
	for _, span := range spans {
		if n := len(out); n > 0 && out[n-1].bold == span.bold && out[n-1].italic == span.italic &&
			out[n-1].code == span.code && out[n-1].strike == span.strike && out[n-1].link == span.link {
			out[n-1].text += span.text
			continue
		}
		out = append(out, span)
	}
	return out
}

// TestInlineSpansMatchTheDocumentRenderer proves the cell parse is the
// document renderer's inline parse: for a normal cell line the same source
// yields the same span text and style flags as a document paragraph. The only
// preview additions are the block-syntax shield (proved separately) and the
// deferred image/math projections.
func TestInlineSpansMatchTheDocumentRenderer(t *testing.T) {
	cases := []string{
		"**bold** and *em* and ~~strike~~",
		"`code` and [label](https://example.test/x)",
		"**a *b* c**",
		`\*not italic\*`,
		"snake_case_name and 2 * 3 * 4",
		"日本語**太字**です 🚀",
		"__strong _both_ tail__",
	}
	for _, source := range cases {
		got := make([]neutralSpan, 0)
		for _, span := range parseInlineLine(source) {
			got = append(got, neutralSpan{
				text: span.text, bold: span.style.bold, italic: span.style.italic,
				code: span.style.code, strike: span.style.strike, link: span.style.link,
			})
		}
		// RenderDocument is the projection the page renderer draws from; it
		// shares syntax.Span slices with the parser, so this compares against
		// the document renderer's actual inline model.
		projected := markdown.Parse(source + "\n").RenderDocument()
		want := make([]neutralSpan, 0)
		for _, block := range projected.Blocks {
			for _, span := range block.Inlines {
				want = append(want, neutralSpan{
					text: span.Text, bold: span.Bold, italic: span.Italic,
					code: span.Code, strike: span.Strike, link: span.Link,
				})
			}
		}
		if diff := mergeNeutral(got); !reflect.DeepEqual(diff, mergeNeutral(want)) {
			t.Fatalf("parseInlineLine(%q) = %+v, document renderer = %+v", source, diff, mergeNeutral(want))
		}
	}
}

// TestCellIsInlineNotBlockContext pins the one difference from a document
// paragraph: a cell never opens a heading, list, quote or rule.
func TestCellIsInlineNotBlockContext(t *testing.T) {
	for _, source := range []string{"# heading", "- item", "1. item", "> quote", "---", "```go"} {
		if got := plainText(source); got != source {
			t.Fatalf("plainText(%q) = %q, want literal cell text", source, got)
		}
	}
}
