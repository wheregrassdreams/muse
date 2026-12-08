package markdown

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	texmath "github.com/wheregrassdreams/tarn/internal/markdown/math"
)

// widthOverflow renders the document in a box exactly width DIPs wide, in a
// window wider than that, and reports the rightmost ink outside the box. A
// block that ignores the content width paints there; nothing else can.
func widthOverflow(t *testing.T, doc *Doc, width float32) (float32, bool) {
	t.Helper()
	metrics := PreviewMetricsFor(width, 0, 0)
	const window = 900
	var img *image.RGBA
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(width).Children(func() {
			View(c, doc, Options{
				BodyFontSize: metrics.BodySize(), Padding: 0.01,
				ContentWidth: width, Preview: &metrics, CompactTables: true,
			})
		})
	}, window, 1400)
	tester.Frame()
	img = tester.Image()
	bg := img.RGBAAt(window-1, 1399)
	right := float32(-1)
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := int(width) + 1; x < img.Bounds().Dx(); x++ {
			c := img.RGBAAt(x, y)
			if absRGB(c, bg) > 18 {
				if float32(x) > right {
					right = float32(x)
				}
			}
		}
	}
	return right, right >= 0
}

func absRGB(a, b color.RGBA) int {
	return absInt(int(a.R)-int(b.R)) + absInt(int(a.G)-int(b.G)) + absInt(int(a.B)-int(b.B))
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func TestPreviewMetricsScaleFollowsContentWidth(t *testing.T) {
	cases := []struct {
		width float32
		want  float32
	}{
		{100, PreviewMinScale},
		{PreviewReferenceWidth, 1},
		{480, PreviewMaxScale},
	}
	for _, c := range cases {
		m := PreviewMetricsFor(c.width, 0, 0)
		if diff := m.Scale - c.want; diff > 1e-4 || diff < -1e-4 {
			t.Fatalf("width %.0f: scale %.3f, want %.3f", c.width, m.Scale, c.want)
		}
		if got, want := m.BodySize(), PreviewBodySize*m.Scale; got != want {
			t.Fatalf("width %.0f: body %.3f, want %.3f", c.width, got, want)
		}
	}
	if m := PreviewMetricsFor(200, 0, 0.5); m.Scale > PreviewMaxScale*0.5+1e-4 || m.Scale < PreviewMinScale*0.5-1e-4 {
		t.Fatalf("base scale was not applied: %.3f", m.Scale)
	}
}

func TestFitColumnsSumsToAvailable(t *testing.T) {
	cases := []struct {
		natural []float32
		avail   float32
		min     float32
	}{
		{[]float32{40, 60, 80}, 400, 20},
		{[]float32{140, 260, 420, 90}, 300, 24},
		{[]float32{140, 260}, 40, 24},
		{[]float32{10, 10}, 0, 5},
	}
	for _, c := range cases {
		got := fitColumns(c.natural, c.avail, c.min)
		sum := float32(0)
		for _, w := range got {
			sum += w
			if w <= 0 {
				t.Fatalf("%v: column width %v", c.natural, w)
			}
		}
		if c.avail > 0 && absFloatTest(sum-c.avail) > 0.01 {
			t.Fatalf("%v fitted to %.3f, want %.3f", c.natural, sum, c.avail)
		}
		if c.avail >= c.min*float32(len(got)) {
			for _, w := range got {
				if w < c.min-0.01 {
					t.Fatalf("%v: column %v below the floor %v", c.natural, w, c.min)
				}
			}
		}
	}
}

func absFloatTest(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func TestPreviewBlocksDoNotCrossTheContentWidth(t *testing.T) {
	wideTable := `| Concept | Where it lives | What it decides | Owner | Cadence | Notes |
| --- | --- | --- | --- | --- | --- |
| Preview metrics | notepreview | Every block's size | Design systems | On every card | Must not be edited |
| Table layout | markdown | Column widths | Renderer | Continuously | Wraps long cells |
| Image fit | markdown | Display box | Renderer | On load | Keeps aspect ratio |
`
	long := strings.Repeat("A paragraph with a very long word: ", 3) + "https://example.com/this/is/a/very/long/path/that/must/wrap/in/a/preview\n\n" +
		"```go\nfunc preview() string { return \"a code line far wider than a card's content box\" }\n```\n\n" +
		"```mermaid\nflowchart LR\n  A[Parse] --> B[Measure]\n  B --> C[Draw]\n```\n\n" +
		"$$\\int_{-\\infty}^{\\infty} e^{-x^2}\\,dx = \\sqrt{\\pi}$$\n"
	cases := []struct {
		name string
		doc  *Doc
	}{
		{"table", Parse(wideTable)},
		{"long", Parse(long)},
	}
	for _, tc := range cases {
		for _, width := range []float32{140, 200, 290, 420} {
			if right, over := widthOverflow(t, tc.doc, width); over {
				t.Fatalf("%s at %.0f: ink at x=%.0f, past the content box", tc.name, width, right)
			}
		}
	}
}

// TestPreviewTableHeightEstimateIsOneLineClose checks that the table model
// keeps a multi-row table from collapsing, before the rendered-height test
// holds it to its actual size.
func TestPreviewTableHeightEstimateIsOneLineClose(t *testing.T) {
	doc := Parse(`| a | b | c |
| --- | --- | --- |
| one | two | three |
| four | five | six |
`)
	for _, width := range []float32{140, 200, 290, 420} {
		m := PreviewMetricsFor(width, 0, 0)
		est := EstimateBlocks(doc, m, 0)
		if est <= 0 {
			t.Fatalf("width %.0f: table estimated at %.1f", width, est)
		}
		// The estimate must not collapse a table to nearly nothing; the
		// card-height test holds it to the rendered height.
		if est < 30 {
			t.Fatalf("width %.0f: table estimated at %.1f, too short to hold two rows", width, est)
		}
	}
}

func TestPlanPreviewGivesRoomAndExhaustsIt(t *testing.T) {
	doc := Parse("# Title\n\nA paragraph.\n\n![tall](tall.png)\n\nA closing paragraph.\n")
	m := PreviewMetricsFor(200, 80, 0)
	budgets := PlanPreview(doc, m, 20)
	if len(budgets) != len(doc.Blocks) {
		t.Fatalf("got %d budgets for %d blocks", len(budgets), len(doc.Blocks))
	}
	last := budgets[len(budgets)-1]
	if last != 0 {
		t.Fatalf("the budget at the foot is %.1f, want 0", last)
	}
	for i := 1; i < len(budgets); i++ {
		if budgets[i] > budgets[i-1] {
			t.Fatalf("budget %d grew from %.1f to %.1f", i, budgets[i-1], budgets[i])
		}
	}
	if none := PlanPreview(doc, PreviewMetricsFor(200, 0, 0), 20); none != nil {
		t.Fatalf("an unbounded preview planned budgets: %v", none)
	}
}

func TestEmptyDocumentHasNoHeight(t *testing.T) {
	if h := EstimateBlocks(nil, PreviewMetricsFor(200, 0, 0), 0); h != 0 {
		t.Fatalf("nil doc estimated at %v", h)
	}
	if h := EstimateBlocks(Parse(""), PreviewMetricsFor(200, 0, 0), 0); h != 0 {
		t.Fatalf("empty doc estimated at %v", h)
	}
}

// TestPreviewTableColumnsStayInside is the table's width contract at the
// layout level: the last column's text is laid out inside the content box,
// not merely clipped at its edge. Clipping is what the old equal-column
// floor did, and a card showed half a column instead of a narrower table.
func TestPreviewTableColumnsStayInside(t *testing.T) {
	doc := Parse(`| Concept | Where it lives | What it decides | Owner | Cadence | Notes |
| --- | --- | --- | --- | --- | --- |
| Preview metrics | notepreview | Every block's size | Design systems | On every card | Must not be edited |
| Table layout | markdown | Column widths | Renderer | Continuously | Wraps long cells |
| Image fit | markdown | Display box | Renderer | On load | Keeps aspect ratio |
`)
	lasts := []string{"Notes", "Must not be edited", "Keeps aspect ratio"}
	for _, width := range []float32{140, 200, 290, 420} {
		metrics := PreviewMetricsFor(width, 0, 0)
		var tester *ui.Tester
		tester = ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Width(width).Children(func() {
				View(c, doc, Options{
					BodyFontSize: metrics.BodySize(), Padding: 0.01,
					ContentWidth: width, Preview: &metrics, CompactTables: true,
				})
			})
		}, int(width)+80, 800)
		tester.Frame()
		for _, label := range lasts {
			r, ok := tester.Find(label)
			if !ok {
				t.Fatalf("width %.0f: last-column text %q is not in the layout", width, label)
			}
			if right := r.X + r.W; right > width+1 {
				t.Fatalf("width %.0f: last-column text %q ends at %.0f, past the content box", width, label, right)
			}
		}
	}
}

// TestDensityDefaultsKeepTheEditorsLeading: a caller that does not ask for a
// density keeps the editor's 1.7 and 0.6, and a preview that asks for a
// tighter one gets it from the same options.
func TestDensityDefaultsKeepTheEditorsLeading(t *testing.T) {
	o := Options{}.withDefaults()
	if o.BodyLineHeight != 1.7 || o.ParagraphGap != 0.6 {
		t.Fatalf("default density = %.2f/%.2f, want 1.7/0.6", o.BodyLineHeight, o.ParagraphGap)
	}
	if (PreviewMetrics{}).Leading() != 1.7 || (PreviewMetrics{}).BlockGap() != 0.6 {
		t.Fatal("empty preview metrics must keep the editor's leading and gap")
	}
	tight := Options{BodyLineHeight: 1.4, ParagraphGap: 0.4}.withDefaults()
	if tight.BodyLineHeight != 1.4 || tight.ParagraphGap != 0.4 {
		t.Fatalf("explicit density = %.2f/%.2f, want 1.4/0.4", tight.BodyLineHeight, tight.ParagraphGap)
	}

	doc := Parse("one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen\n")
	metrics := PreviewMetricsFor(200, 0, 1)
	loose := EstimateBlocks(doc, metrics, 0)
	metrics.BodyLineHeight, metrics.ParagraphGap = 1.4, 0.4
	dense := EstimateBlocks(doc, metrics, 0)
	if dense >= loose {
		t.Fatalf("tight density estimates %.1f, not less than the default's %.1f", dense, loose)
	}
}

// TestCardHeadingsAreOptIn keeps the page's heading ratios as the default:
// only a host that asks for a card's headings gets the demoted ratios, so the
// editor and the grid's miniature draw exactly what they always have.
func TestCardHeadingsAreOptIn(t *testing.T) {
	page := PreviewMetricsFor(300, 0, 1)
	page.Scale = 1.44
	if got := page.HeadingSize(1, page.BodySize()); got != HeadingSize(1, page.BodySize()) {
		t.Fatalf("a preview without card headings drew H1 at %.2f, want the page's %.2f",
			got, HeadingSize(1, page.BodySize()))
	}
	card := page
	card.Headings = CardHeadings
	body := card.BodySize()
	for _, tc := range []struct {
		level int
		want  float32
	}{
		{1, 1.8 * body}, {2, 1.45 * body}, {3, 1.25 * body},
	} {
		if got := card.HeadingSize(tc.level, body); absFloatTest(got-tc.want) > 0.001 {
			t.Fatalf("card H%d %.2f DIP, want %.2f DIP", tc.level, got, tc.want)
		}
	}
}

// TestCardMathFollowsTheRamp: inside a card a display formula stands a little
// proud of the body instead of towering over it at the page's 18 DIP
// reference, and its block's room follows the body's line pitch. Inline maths
// stays at the text's own size, and the page's own formula sizing is
// untouched.
func TestCardMathFollowsTheRamp(t *testing.T) {
	card := PreviewMetrics{Scale: 1.44, ContentWidth: 356, BodyLineHeight: 1.4}
	card.MathRatio, card.MathDraw = CardMathRatio, CardMathDraw
	body := card.BodySize()        // 14.4
	pitch := body * card.Leading() // 20.16
	if got := card.MathSize(); absFloatTest(got-CardMathRatio*body) > 0.001 {
		t.Fatalf("card display maths typeset at %.2f, want %.2f (1.4 x body)", got, CardMathRatio*body)
	}
	if band := card.MathBand(); band < 1.2*pitch || band > 1.5*pitch {
		t.Fatalf("card display block %.2f DIP, want 1.2-1.5 x the %.2f DIP line pitch", band, pitch)
	}
	// The formula fits the block it is given, and is not the page's 3.4x box.
	expr := `F_1 = 2 \cdot (P \cdot R)/(P+R)`
	visual := RenderMathVisual(expr, float64(card.MathSize()), false, true, "")
	if visual == nil || visual.Bitmap() == nil {
		t.Fatal("the display formula did not typeset")
	}
	_, h := visual.Bitmap().Size()
	if painted := float32(h) * 72 / texmath.MathDPI * card.MathDraw; painted > card.MathBand()+0.01 {
		t.Fatalf("the formula paints %.2f DIP into a %.2f DIP block", painted, card.MathBand())
	}
	// Inline maths keeps the sentence's own size.
	inline := RenderMathVisual(`O(n \log n)`, float64(body), false, false, "")
	_, ih := inline.Bitmap().Size()
	if painted := float32(ih) * 72 / texmath.MathDPI; painted > body*1.05 {
		t.Fatalf("inline maths paints %.2f DIP at a %.2f DIP body", painted, body)
	}

	// The page keeps the formula it has always drawn.
	page := PreviewMetrics{Scale: 1.6}
	if got := page.MathSize(); absFloatTest(got-18*1.6) > 0.001 {
		t.Fatalf("page display maths %.2f DIP, want the unchanged %.2f", got, 18*1.6)
	}
	if got, want := page.MathBand(), float32(max(previewMathBandRatio*18*1.6, 20)); absFloatTest(got-want) > 0.001 {
		t.Fatalf("page display band %.2f, want the unchanged %.2f", got, want)
	}
}
