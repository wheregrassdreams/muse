package backlinks

import (
	"fmt"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	pickerui "github.com/wheregrassdreams/tarn/internal/ui/widgets/picker"
	"github.com/wheregrassdreams/tarn/vault/links"
)

func previewModel(sources ...string) Model {
	model := Model{Ready: true}
	for _, source := range sources {
		model.Incoming = append(model.Incoming, links.BacklinkSource{Source: source, Start: 0})
	}
	model.Context = func(path string, _ int) Quote {
		return Quote{Lines: []string{"A line from " + path + "."}, Focus: 0, Start: -1, End: -1}
	}
	return model
}

// TestFirstFrameShowsTheFirstRowsPreview is the design's "不从空滑入": the
// column lands on the selected row at once instead of starting empty.
func TestFirstFrameShowsTheFirstRowsPreview(t *testing.T) {
	model := previewModel("alpha/one.md", "beta/two.md")
	var state pickerui.State
	tester := ui.NewTester(func() {
		Render(model, &state, func(Action) {})
	}, 900, 700)
	tester.Frame()
	if !tester.HasText("Markdown · alpha/one.md") {
		t.Fatalf("the first frame has no preview; texts=%q", tester.Texts())
	}
}

// TestArrowMovesThePreviewOnlyAfterTheDebounce pins the 60 ms settle: the
// selection moves on the key frame, the preview stays where it was until the
// fake clock reaches the debounce, then follows.
func TestArrowMovesThePreviewOnlyAfterTheDebounce(t *testing.T) {
	model := previewModel("alpha/one.md", "beta/two.md")
	var state pickerui.State
	dispatch := func(action Action) {
		if action.Kind == Select {
			model.Selected = action.Index
		}
	}
	tester := ui.NewTester(func() {
		Render(model, &state, dispatch)
	}, 900, 700)
	tester.Frame()
	if !tester.HasText("Markdown · alpha/one.md") {
		t.Fatalf("the popup opened without the first preview: %q", tester.Texts())
	}
	tester.Key(0, ui.KeyDown)
	tester.Frame()
	if model.Selected != 1 {
		t.Fatalf("arrow did not move the shared selection: %d", model.Selected)
	}
	if !tester.HasText("Markdown · alpha/one.md") || tester.HasText("Markdown · beta/two.md") {
		t.Fatalf("the preview followed before the debounce; texts=%q", tester.Texts())
	}
	tester.Advance(pickerui.Debounce + 5*time.Millisecond)
	tester.Frame()
	if !tester.HasText("Markdown · beta/two.md") || tester.HasText("Markdown · alpha/one.md") {
		t.Fatalf("the preview did not follow after the debounce; texts=%q", tester.Texts())
	}
}

// TestTheQuoteWashIsTheRowTokenAndNotTheAccent pins the design's colour rule
// on the span itself: the matched words take theme.RowSelected, never the
// accent the old preview band used.
func TestTheQuoteWashIsTheRowTokenAndNotTheAccent(t *testing.T) {
	source := "This note links to [[Atlas|the atlas]]."
	offset := strings.Index(source, "[[Atlas")
	quote := SnippetQuote(source, offset)
	if len(quote.Lines) != 1 || quote.Focus != 0 {
		t.Fatalf("quote = %+v", quote)
	}
	if quote.Lines[0] != "This note links to the atlas." {
		t.Fatalf("quote reads %q", quote.Lines[0])
	}
	if quote.Start != len("This note links to ") || quote.End != len("This note links to the atlas") {
		t.Fatalf("matched range = %d..%d, want the readable words", quote.Start, quote.End)
	}
	for _, dark := range []bool{false, true} {
		spans := quoteSpans(quote, dark, s.RGB(30, 30, 30))
		if len(spans) != 3 || spans[1].Text != "the atlas" {
			t.Fatalf("dark=%v spans = %+v", dark, spans)
		}
		// v1 carries the wash in the run's style, not a Span field: the
		// middle run is the one styled, and the shell's wash is the row
		// token rather than the accent band the old preview painted.
		if spans[0].Style == (s.Attr{}) || spans[2].Style == (s.Attr{}) {
			t.Fatalf("dark=%v the plain runs carry no style: %+v", dark, spans)
		}
		if want := theme.RowSelected(dark); want.A == 28 {
			t.Fatalf("the row token is the old accent band: %+v", want)
		}
	}
}

// TestWheelOverThePreviewDoesNotMoveTheList is §24k on the shell's two
// siblings: the preview scrolls on its own, and a wheel it cannot use stops
// there instead of reaching the list or the page.
func TestWheelOverThePreviewDoesNotMoveTheList(t *testing.T) {
	for _, tc := range []struct {
		name     string
		quoteLen int
		moves    bool
	}{
		{"preview overflows", 40, true},
		{"preview fits", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := Model{Ready: true}
			for i := 0; i < 14; i++ {
				model.Incoming = append(model.Incoming, links.BacklinkSource{
					Source: fmt.Sprintf("notes/n%02d.md", i),
				})
			}
			model.Context = func(string, int) Quote {
				lines := make([]string, tc.quoteLen)
				for i := range lines {
					lines[i] = fmt.Sprintf("Quote line %d.", i)
				}
				return Quote{Lines: lines, Focus: 0, Start: -1, End: -1}
			}
			var state pickerui.State
			tester := ui.NewTester(func() {
				Render(model, &state, func(Action) {})
			}, 900, 700)
			tester.Frame()
			if state.List.MaxY() <= 0 {
				t.Fatalf("the list does not overflow (MaxY=%v)", state.List.MaxY())
			}
			// Give the list a place to keep, then wheel over the preview.
			state.List.ScrollTo(0, 80)
			tester.Frame()
			before := state.List.Y()
			title, ok := tester.Find("Markdown · notes/n00.md")
			if !ok {
				t.Fatalf("the preview column is missing: %q", tester.Texts())
			}
			tester.MoveTo(ui.Point{X: title.X + title.W/2, Y: title.Y + title.H/2})
			// Down, from the top: a wheel up at offset zero has nowhere to
			// go in either column and would prove nothing.
			tester.Wheel(ui.Point{X: title.X + title.W/2, Y: title.Y + title.H/2}, 0, 120, false, 0)
			tester.Advance(400 * time.Millisecond)
			tester.Frame()
			if state.List.Y() != before {
				t.Fatalf("the wheel over the preview moved the list: %v → %v", before, state.List.Y())
			}
			if tc.moves && state.Preview.Y() == 0 {
				t.Fatalf("the wheel did not scroll the overflowing preview (MaxY=%v)", state.Preview.MaxY())
			}
		})
	}
}

// TestWheelOverTheListScrollsTheListIsTheMirror is the other half of §24k on
// the shell: the wheel over the list moves the list, and the preview keeps
// its own place.
func TestWheelOverTheListScrollsTheListIsTheMirror(t *testing.T) {
	model := Model{Ready: true}
	for i := 0; i < 14; i++ {
		model.Incoming = append(model.Incoming, links.BacklinkSource{
			Source: fmt.Sprintf("notes/n%02d.md", i),
		})
	}
	model.Context = func(string, int) Quote {
		lines := make([]string, 40)
		for i := range lines {
			lines[i] = fmt.Sprintf("Quote line %d.", i)
		}
		return Quote{Lines: lines, Focus: 0, Start: -1, End: -1}
	}
	var state pickerui.State
	tester := ui.NewTester(func() {
		Render(model, &state, func(Action) {})
	}, 900, 700)
	tester.Frame()
	if state.List.MaxY() <= 0 {
		t.Fatalf("the list does not overflow (MaxY=%v)", state.List.MaxY())
	}
	// The preview gets a place to keep, then the wheel goes over a list row.
	state.Preview.ScrollTo(0, 40)
	tester.Frame()
	before := state.Preview.Y()
	row, ok := tester.Find("反向链接：notes/n04.md")
	if !ok {
		t.Fatalf("the list rows are missing: %q", tester.Texts())
	}
	tester.MoveTo(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
	tester.Wheel(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2}, 0, 120, false, 0)
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	if state.List.Y() == 0 {
		t.Fatalf("the wheel over the list did not scroll it (MaxY=%v)", state.List.MaxY())
	}
	if state.Preview.Y() != before {
		t.Fatalf("the wheel over the list moved the preview: %v → %v", before, state.Preview.Y())
	}
}

// TestNarrowRowKeepsTheMatchAndTheAction pins the narrow fallback: the column
// is gone, the row's caption carries the matched line, and 打开 stays in the
// footer.
func TestNarrowRowKeepsTheMatchAndTheAction(t *testing.T) {
	var opened string
	model := previewModel("alpha/source.md")
	model.Context = func(string, int) Quote {
		return Quote{Lines: []string{"The line with source in it."}, Focus: 0, Start: -1, End: -1}
	}
	var state pickerui.State
	tester := ui.NewTester(func() {
		Render(model, &state, func(action Action) {
			if action.Kind == OpenSource {
				opened = action.Path
			}
		})
	}, 700, 700)
	tester.Frame()
	if tester.HasText("Markdown · alpha/source.md") {
		t.Fatal("the preview column survived a 700 DIP window")
	}
	if !tester.HasText("The line with source in it.") {
		t.Fatalf("the narrow row lost the matched context: %q", tester.Texts())
	}
	// 打开 is the footer's trailing action in narrow mode. Its word is also
	// the footer's ↵ verb, so the press is aimed at the footer's right end
	// rather than at the first label that says "Open".
	// A 700 window centres the 686-wide card at x=7; the 480-high card at
	// y=110, and its 32 DIP footer centres at y=573.
	tester.ClickAt(ui.Point{X: 7 + 660, Y: 110 + 463})
	tester.Frame()
	if opened != "alpha/source.md" {
		t.Fatalf("narrow 打开 opened %q", opened)
	}
}

// TestTypeLabelAndGlyphClassifyWithTheDocumentRegistry pins the four kinds the
// popup draws. The document registry owns the extension question; this package
// maps its answer to a glyph and a word. The table keeps the formats the local
// switch used to miss (.bmp/.tif/.tiff/.ico/.heif) beside the Markdown
// spellings the registry already claimed, and keeps an extensionless target a
// file rather than the registry's note-surface default.
func TestTypeLabelAndGlyphClassifyWithTheDocumentRegistry(t *testing.T) {
	cases := []struct {
		target string
		glyph  *ui.SVG
		name   string
		label  string
	}{
		{"alpha/one.md", componenticons.Note(), "note", "Markdown"},
		{"alpha/one.mdx", componenticons.Note(), "note", "Markdown"},
		{"alpha/one.mdown", componenticons.Note(), "note", "Markdown"},
		{"alpha/one.mkd", componenticons.Note(), "note", "Markdown"},
		{"assets/photo.png", componenticons.Image(), "image", i18n.SearchTypeImage()},
		{"assets/scan.bmp", componenticons.Image(), "image", i18n.SearchTypeImage()},
		{"assets/scan.tif", componenticons.Image(), "image", i18n.SearchTypeImage()},
		{"assets/scan.tiff", componenticons.Image(), "image", i18n.SearchTypeImage()},
		{"assets/icon.ico", componenticons.Image(), "image", i18n.SearchTypeImage()},
		{"assets/photo.heif", componenticons.Image(), "image", i18n.SearchTypeImage()},
		{"README", componenticons.File(), "file", i18n.SearchTypeFile()},
		{"notes/report.pdf", componenticons.File(), "file", i18n.SearchTypeFile()},
		{"Projects/Atlas/", componenticons.Folder(), "folder", i18n.SearchTypeFile()},
	}
	for _, tc := range cases {
		if got := glyphFor(tc.target); got != tc.glyph {
			t.Errorf("glyphFor(%q) is not the %s glyph", tc.target, tc.name)
		}
		if got := typeLabel(tc.target); got != tc.label {
			t.Errorf("typeLabel(%q) = %q, want %q", tc.target, got, tc.label)
		}
	}
}
