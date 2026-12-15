package viewer

import (
	"errors"
	"image"
	"math"
	"reflect"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	tablemodel "github.com/wheregrassdreams/tarn/editor/core/markdown/table"
	"github.com/wheregrassdreams/tarn/i18n"
	hosting "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	uiviewer "github.com/wheregrassdreams/tarn/internal/ui/preview/viewer"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/markdown/render"
)

const (
	tableWindowW = 900
	tableWindowH = 600
)

func gridSnapshot() TableSnapshot {
	return TableSnapshot{
		Cells:      [][]string{{"A", "B"}, {"C", "D"}},
		HeaderRows: 1,
	}
}

type tableControls struct {
	closeCount int
	focusCount int
}

func (f *tableControls) CloseSelf() { f.closeCount++ }
func (f *tableControls) FocusSelf() { f.focusCount++ }

// renderTable drives the preview as the host does. The adapter applies the
// shared viewer's actions itself, so gestures and selection persist between
// frames exactly as in the app.
func renderTable(t *testing.T, snapshot TableSnapshot) (*ui.Tester, *TableContent, *tableControls) {
	t.Helper()
	content := NewTableContent(snapshot, testFont(), nil)
	controls := &tableControls{}
	content.Bind(controls)
	tt := ui.NewTester(func() {
		content.Render()
	}, tableWindowW, tableWindowH)
	tt.SetDark(false)
	tt.SetScale(1)
	tt.Frame()
	return tt, content, controls
}

func colorAt(img *image.RGBA, x, y int) s.Color {
	c := img.RGBAAt(x, y)
	return s.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

func closeColor(a, b s.Color) bool {
	diff := func(x, y uint8) int {
		if x > y {
			return int(x - y)
		}
		return int(y - x)
	}
	return diff(a.R, b.R) <= 2 && diff(a.G, b.G) <= 2 && diff(a.B, b.B) <= 2
}

func tableFrame(content *TableContent) uiviewer.Frame {
	return content.previewModel().Frame(tableWindowW, tableWindowH)
}

// runPoint is the window point at the left/middle/right of a content-local run.
func runPoint(content *TableContent, run uiviewer.Run, fraction float32) (float32, float32) {
	frame := tableFrame(content)
	return frame.Rect.X + (run.Rect.X+run.Rect.W*fraction)*frame.Scale,
		frame.Rect.Y + (run.Rect.Y+run.Rect.H/2)*frame.Scale
}

func TestPreviewRendersTitleAndChromeLikeTheImagePreview(t *testing.T) {
	tt, content, _ := renderTable(t, testSnapshot())
	if !tt.HasText(i18n.TablePreviewTitle()) {
		t.Fatalf("preview texts = %q, want the localized title", tt.Texts())
	}
	if !tt.HasText("3 × 3") {
		t.Fatalf("preview texts = %q, want the row × column subtitle", tt.Texts())
	}
	for _, label := range []string{
		i18n.ImageZoomOut(), i18n.ImageResetZoom(), i18n.ImageZoomIn(),
		i18n.ImageFitWindow(), i18n.CommonClose(),
	} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("shared chrome has no %q: %q", label, tt.Texts())
		}
	}
	model := content.previewModel()
	if model.Key != "table-preview" || model.Policy.NoFit || model.Policy.KeepOpenOnBackdrop || !model.Policy.Fades {
		t.Fatalf("preview model = key %q policy %+v, want fitted, fades, backdrop closes", model.Key, model.Policy)
	}
	if w, h := content.Size(); w <= 0 || h <= 0 {
		t.Fatalf("content size = (%v,%v)", w, h)
	}
}

func TestPlateIsAnOpaquePaperSheetUnderTheTransparentTable(t *testing.T) {
	tt, content, _ := renderTable(t, testSnapshot())
	model := content.previewModel()
	rect, plate, ok := model.PlateRect(tableWindowW, tableWindowH)
	if !ok {
		t.Fatal("the table reported no plate")
	}
	if !tableNearly(plate.PadX, 16) || !tableNearly(plate.PadY, 12) || !tableNearly(plate.Radius, theme.CardRadius) {
		t.Fatalf("plate = %+v", plate)
	}
	frame := model.Frame(tableWindowW, tableWindowH)
	want := ui.Rect{
		X: frame.Rect.X - 16*frame.Scale, Y: frame.Rect.Y - 12*frame.Scale,
		W: frame.Rect.W + 32*frame.Scale, H: frame.Rect.H + 24*frame.Scale,
	}
	if !tableNearly(rect.X, want.X) || !tableNearly(rect.Y, want.Y) || !tableNearly(rect.W, want.W) || !tableNearly(rect.H, want.H) {
		t.Fatalf("plate rect = %+v, want %+v", rect, want)
	}

	img := tt.Image()
	paper := theme.Paper(false)
	// A pixel in the plate's padding, outside the table's own content: it is
	// the opaque paper the viewer draws behind transparent content.
	padding := colorAt(img, int(rect.X)+2, int(rect.Y+rect.H/2))
	if padding.A != 255 {
		t.Fatalf("plate padding pixel = %+v, want an opaque sheet", padding)
	}
	if !closeColor(padding, paper) {
		t.Fatalf("plate padding pixel = %+v, want paper %+v", padding, paper)
	}
	// The dark backdrop beside it is not paper: the sheet exists only under
	// the table and its padding.
	if backdrop := colorAt(img, 40, tableWindowH-40); closeColor(backdrop, paper) {
		t.Fatalf("backdrop pixel = %+v, as bright as the plate", backdrop)
	}
}

func TestTableDrawsGridAndTextOnThePlate(t *testing.T) {
	tt, content, _ := renderTable(t, testSnapshot())
	frame := tableFrame(content)
	img := tt.Image()
	paper := theme.Paper(false)
	var ink int
	for y := int(frame.Rect.Y); y < int(frame.Rect.Y+frame.Rect.H); y++ {
		for x := int(frame.Rect.X); x < int(frame.Rect.X+frame.Rect.W); x++ {
			if !closeColor(colorAt(img, x, y), paper) {
				ink++
			}
		}
	}
	if ink < 20 {
		t.Fatalf("table area holds %d non-paper pixels, want grid and glyphs", ink)
	}
	// The grid's hairline is table rule ink, darker or lighter than the body
	// fill but never the plate's paper.
	rule := uiColor(theme.MarkdownColors(false).TableRule)
	found := false
	for y := int(frame.Rect.Y); y < int(frame.Rect.Y+frame.Rect.H) && !found; y++ {
		for x := int(frame.Rect.X); x < int(frame.Rect.X+frame.Rect.W); x++ {
			if closeColor(colorAt(img, x, y), rule) {
				found = true
				break
			}
		}
	}
	if !found {
		t.Fatal("no table rule pixel found inside the table")
	}
}

func TestDragAcrossCellsSelectsThemAndCopyIsTabAndNewlineShaped(t *testing.T) {
	tt, content, controls := renderTable(t, gridSnapshot())
	layer := content.Selectable()
	if layer == nil || len(layer.Runs) != 4 {
		t.Fatalf("text layer = %+v", layer)
	}
	startX, startY := runPoint(content, layer.Runs[0], 0)
	endX, endY := runPoint(content, layer.Runs[3], 1.2)
	tt.PressButton(ui.Point{X: startX, Y: startY}, 0, 1)
	tt.MoveTo(ui.Point{X: endX, Y: endY})
	tt.ReleaseButton(ui.Point{X: endX, Y: endY}, 0)
	tt.Frame()
	if got, want := layer.SelectedText(content.Selection), "A\tB\nC\tD"; got != want {
		t.Fatalf("selected text = %q, want %q", got, want)
	}
	if content.Selection.Empty() {
		t.Fatal("the drag left no selection")
	}
	if controls.closeCount != 0 {
		t.Fatalf("selecting closed the preview %d times", controls.closeCount)
	}

	tt.RightClickAt(ui.Point{X: startX, Y: startY})
	tt.Frame()
	if err := tt.ChooseMenuItem(i18n.CommonCopyAction()); err != nil {
		t.Fatalf("choose copy: %v", err)
	}
	tt.Frame()
	if got, want := tt.Clipboard(), "A\tB\nC\tD"; got != want {
		t.Fatalf("clipboard = %q, want %q", got, want)
	}
}

func TestSelectionRunsStayHittableAfterZoom(t *testing.T) {
	tt, content, _ := renderTable(t, gridSnapshot())
	content.View().Zoom = 2
	content.Selection = uiviewer.Selection{}
	content.Touch()
	tt.Frame()
	frame := tableFrame(content)
	if !tableNearly(frame.Scale, 2) {
		t.Fatalf("zoomed frame scale = %v, want 2", frame.Scale)
	}
	layer := content.Selectable()
	startX, startY := runPoint(content, layer.Runs[1], 0)
	endX, endY := runPoint(content, layer.Runs[2], 1)
	tt.PressButton(ui.Point{X: startX, Y: startY}, 0, 1)
	tt.MoveTo(ui.Point{X: endX, Y: endY})
	tt.ReleaseButton(ui.Point{X: endX, Y: endY}, 0)
	tt.Frame()
	if got, want := layer.SelectedText(content.Selection), "B\nC"; got != want {
		t.Fatalf("zoomed selection = %q, want %q", got, want)
	}
}

func TestClickOnThePlateDoesNotDismissAndBackdropClickDoes(t *testing.T) {
	tt, content, controls := renderTable(t, testSnapshot())
	model := content.previewModel()
	plate, _, ok := model.PlateRect(tableWindowW, tableWindowH)
	if !ok {
		t.Fatal("no plate")
	}
	tt.ClickAt(ui.Point{X: plate.X + 2, Y: plate.Y + plate.H/2})
	tt.Frame()
	if controls.closeCount != 0 {
		t.Fatalf("a click on the plate closed the preview %d times", controls.closeCount)
	}

	tt.ClickAt(ui.Point{X: 40, Y: tableWindowH - 40})
	tt.Frame()
	if controls.closeCount != 1 {
		t.Fatalf("a backdrop click closed the preview %d times, want once", controls.closeCount)
	}
}

func TestBackdropDragPansWithoutClosing(t *testing.T) {
	tt, content, controls := renderTable(t, testSnapshot())
	tt.PressButton(ui.Point{X: 40, Y: tableWindowH - 40}, 0, 1)
	tt.MoveTo(ui.Point{X: 80, Y: tableWindowH - 20})
	tt.ReleaseButton(ui.Point{X: 80, Y: tableWindowH - 20}, 0)
	tt.Frame()
	if !tableNearly(content.View().X, 40) || !tableNearly(content.View().Y, 20) {
		t.Fatalf("pan = (%v,%v), want the 40/20 DIP drag", content.View().X, content.View().Y)
	}
	if controls.closeCount != 0 {
		t.Fatalf("a pan closed the preview %d times", controls.closeCount)
	}
}

func TestToolbarZoomAndEscapeCloseWork(t *testing.T) {
	tt, content, controls := renderTable(t, gridSnapshot())
	before := content.View().Zoom
	if err := tt.Click(i18n.ImageZoomIn()); err != nil {
		t.Fatalf("click zoom in: %v", err)
	}
	tt.Frame()
	if content.View().Zoom <= before {
		t.Fatalf("toolbar zoom left zoom at %v", content.View().Zoom)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if controls.closeCount != 1 {
		t.Fatalf("Escape closed the preview %d times", controls.closeCount)
	}
}

func TestCloseReleasesAndStopsDrawing(t *testing.T) {
	tt, content, _ := renderTable(t, testSnapshot())
	closes := 0
	content.onClose = func() { closes++ }
	content.Close()
	content.Close()
	if closes != 1 {
		t.Fatalf("Close reported %d times, want once", closes)
	}
	if w, h := content.Size(); w != 0 || h != 0 {
		t.Fatalf("closed content size = (%v,%v)", w, h)
	}
	if content.Selectable() != nil {
		t.Fatal("closed content still reports selectable text")
	}
	tt.Frame()
	if tt.HasText(i18n.TablePreviewTitle()) {
		t.Fatal("a closed content still painted the preview")
	}
}

func controllerOptions(manager *hosting.Manager) TableOptions {
	return TableOptions{
		Windows: manager,
		Placement: hosting.Placement{
			Host: "main", Layer: hosting.ModalOverlay,
		},
		Font: func() Font { return testFont() },
	}
}

func hostedContent(t *testing.T, manager *hosting.Manager, handle hosting.Handle) *TableContent {
	t.Helper()
	var content *TableContent
	if err := manager.WithContent(handle, func(c hosting.Content) error {
		var ok bool
		content, ok = c.(*TableContent)
		if !ok {
			t.Fatalf("hosted content type = %T, want *TableContent", c)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return content
}

func TestTableControllerHostsReplacesAndClosesPreview(t *testing.T) {
	manager := hosting.NewManager(nil)
	invalidations := 0
	options := controllerOptions(manager)
	options.Invalidate = func() { invalidations++ }
	controller := NewTableHost(options)

	if err := controller.Open(gridSnapshot()); err != nil {
		t.Fatal(err)
	}
	first := controller.Handle()
	if first.IsZero() || !controller.IsOpen() || !manager.HasModal() {
		t.Fatalf("first preview state handle=%v open=%v modal=%v", first, controller.IsOpen(), manager.HasModal())
	}
	firstContent := hostedContent(t, manager, first)

	if err := controller.Open(testSnapshot()); err != nil {
		t.Fatal(err)
	}
	if !firstContent.Closed() || !controller.IsOpen() || controller.Handle() == first {
		t.Fatalf("replacement lifecycle closed=%v open=%v handle=%v", firstContent.Closed(), controller.IsOpen(), controller.Handle())
	}
	controller.Close()
	controller.Close()
	if controller.IsOpen() || manager.HasModal() || !controller.Handle().IsZero() {
		t.Fatal("Close did not clear the hosted preview")
	}
	if invalidations < 3 {
		t.Fatalf("invalidate count = %d, want open/replacement/close notifications", invalidations)
	}
}

func TestControllerCopiesTheSnapshotAndEscClosesTheHostedPreview(t *testing.T) {
	manager := hosting.NewManager(nil)
	controller := NewTableHost(controllerOptions(manager))
	snapshot := gridSnapshot()
	if err := controller.Open(snapshot); err != nil {
		t.Fatal(err)
	}
	content := hostedContent(t, manager, controller.Handle())
	// Editing the caller's snapshot after Open must not reach the preview.
	snapshot.Cells[0][0] = "changed"
	if got := content.Selectable().Runs[0].Text; got != "A" {
		t.Fatalf("preview cell = %q, want the snapshot taken at Open", got)
	}

	tester := ui.NewTester(func() {
		manager.Render(hosting.HostID("main"), hosting.ModalOverlay)
	}, tableWindowW, tableWindowH)
	tester.Frame()
	if !tester.HasText(i18n.TablePreviewTitle()) {
		t.Fatalf("hosted preview texts = %q", tester.Texts())
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if controller.IsOpen() || manager.HasModal() {
		t.Fatal("Escape left the hosted preview open")
	}
}

func TestTableControllerReportsHostOpenFailure(t *testing.T) {
	manager := hosting.NewManager(nil)
	if _, err := manager.Open(tableHostedStub{}, hosting.Placement{Host: "main", Layer: hosting.ModalOverlay}); err != nil {
		t.Fatal(err)
	}
	var reported error
	options := controllerOptions(manager)
	options.OnError = func(err error) { reported = err }
	controller := NewTableHost(options)
	if err := controller.Open(gridSnapshot()); !errors.Is(err, hosting.ErrModalAlreadyOpen) {
		t.Fatalf("Open error = %v, want modal conflict", err)
	}
	if !errors.Is(reported, hosting.ErrModalAlreadyOpen) || controller.IsOpen() {
		t.Fatalf("reported error=%v controller open=%v", reported, controller.IsOpen())
	}
}

func TestControllerIgnoresAnEmptySnapshot(t *testing.T) {
	controller := NewTableHost(controllerOptions(hosting.NewManager(nil)))
	if err := controller.Open(TableSnapshot{}); err != nil || controller.IsOpen() {
		t.Fatalf("Open empty snapshot error=%v open=%v; want no-op", err, controller.IsOpen())
	}
}

type tableHostedStub struct{}

func (tableHostedStub) Render() {}
func (tableHostedStub) Close()  {}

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
	w := ui.ShapeRichText(spans, font.attr(), 0).Width
	return w
}

func selectAll(layer *uiviewer.TextLayer) uiviewer.Selection {
	last := layer.Runs[len(layer.Runs)-1]
	return uiviewer.Selection{
		Active: true,
		Anchor: uiviewer.Caret{Run: 0},
		Focus:  uiviewer.Caret{Run: len(layer.Runs) - 1, Offset: runeLen(last.Text)},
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
		u := s.Resolve(painted[0].Style)
		switch col {
		case 0:
			if u.FontWeight() != s.Weight(boldWeight) {
				t.Fatalf("bold paint weight = %d, want %d", u.FontWeight(), boldWeight)
			}
		case 1:
			if !u.Italic() {
				t.Fatal("italic paint span is not italic")
			}
		case 2:
			if !u.Strikethrough() {
				t.Fatal("strike paint span has no strikethrough")
			}
		case 3:
			if u.Font() != monoFamily || u.Background() == (s.Color{}) {
				t.Fatalf("code paint span = %+v, want mono + background", u)
			}
		case 4:
			if !u.Underline() || u.TextColor() != theme.From(s.Color{}, false).Link {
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
	if len(painted) != 1 || s.Resolve(painted[0].Style).Underline() != true {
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
	partial := uiviewer.Selection{
		Active: true,
		Anchor: uiviewer.Caret{Run: 0, Offset: 2},
		Focus:  uiviewer.Caret{Run: 2, Offset: 3},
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
	sel := uiviewer.Selection{
		Active: true,
		Anchor: uiviewer.Caret{Run: 0},
		Focus:  uiviewer.Caret{Run: len(lay.layer.Runs) - 1, Offset: runeLen(last.Text)},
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
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				painted = nil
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

func invariantSnapshot() TableSnapshot {
	return TableSnapshot{
		Cells: [][]string{
			{"Name", "Kind", "Attribution / source"},
			{"a very long cell that must wrap inside its own column without crossing any border",
				"日本語のテキストはここで折り返します",
				"https://example.test/a/very/long/path?with=query&and=more"},
			{"", "", ""},
			{"ragged row"},
		},
		Alignments: []tablemodel.Alignment{tablemodel.AlignmentLeft, tablemodel.AlignmentCenter, tablemodel.AlignmentRight},
		HeaderRows: 1,
	}
}

func measuredWidth(t *testing.T, text string, weight int) float32 {
	t.Helper()
	w := ui.ShapeRichText([]ui.Span{{Text: text}}, testFont().attrs(weight), 0).Width
	return w
}

// TestTableRunsStayInsideTheirCells is the structural guard against the two
// renderer faults a user sees at once: a run laid out at the wrong origin and
// a line allowed past its column. Every run's box, and the text it draws, must
// sit inside its own cell's content rectangle, and no run may cross a column
// edge.
func TestTableRunsStayInsideTheirCells(t *testing.T) {
	snapshot := invariantSnapshot()
	lay := newTableLayout(snapshot, testFont())
	if len(lay.cells) != snapshot.Rows()*snapshot.Columns() {
		t.Fatalf("cells = %d, want %d", len(lay.cells), snapshot.Rows()*snapshot.Columns())
	}
	run := 0
	for _, cell := range lay.cells {
		if cell.textRect.W <= 0 || cell.textRect.H <= 0 {
			t.Fatalf("cell %d/%d has an empty text rect %+v", cell.row, cell.col, cell.textRect)
		}
		if !tableNearly(cell.textRect.X, lay.colX[cell.col]+lay.padX) ||
			!tableNearly(cell.textRect.Y, lay.rowY[cell.row]+lay.padY) {
			t.Fatalf("cell %d/%d text box %+v, want the column/row padding", cell.row, cell.col, cell.textRect)
		}
		if !tableNearly(cell.lines[0].rect.Y, cell.textRect.Y) {
			t.Fatalf("cell %d/%d first line at y %v, want the cell padding %v", cell.row, cell.col, cell.lines[0].rect.Y, cell.textRect.Y)
		}
		for _, line := range cell.lines {
			if run >= len(lay.layer.Runs) {
				t.Fatal("more lines than runs")
			}
			r := lay.layer.Runs[run]
			if r.Row != cell.row+1 || r.Cell != cell.col+1 {
				t.Fatalf("run %d belongs to %d/%d, want %d/%d", run, r.Row, r.Cell, cell.row+1, cell.col+1)
			}
			if line.rect.X < cell.textRect.X-1 || line.rect.Y < cell.textRect.Y-1 {
				t.Fatalf("cell %d/%d line %q starts outside its box: line %+v cell %+v", cell.row, cell.col, line.draw, line.rect, cell.textRect)
			}
			if line.rect.X+line.rect.W > cell.textRect.X+cell.textRect.W+1 {
				t.Fatalf("cell %d/%d line %q overflows its column: right %v > %v", cell.row, cell.col, line.draw, line.rect.X+line.rect.W, cell.textRect.X+cell.textRect.W)
			}
			if line.rect.Y+line.rect.H > cell.textRect.Y+cell.textRect.H+1 {
				t.Fatalf("cell %d/%d line %q overflows its row: bottom %v > %v", cell.row, cell.col, line.draw, line.rect.Y+line.rect.H, cell.textRect.Y+cell.textRect.H)
			}
			if w := measuredWidth(t, line.draw, cell.weight); w > cell.textRect.W+1 {
				t.Fatalf("cell %d/%d line %q measures %v, wider than its %v column", cell.row, cell.col, line.draw, w, cell.textRect.W)
			}
			for c := 1; c < len(lay.colX)-1; c++ {
				edge := lay.colX[c]
				if line.rect.X < edge-1 && line.rect.X+line.rect.W > edge+1 {
					t.Fatalf("line %q crosses the column edge at %v: %+v", line.draw, edge, line.rect)
				}
			}
			run++
		}
	}
	if run != len(lay.layer.Runs) {
		t.Fatalf("runs = %d, lines = %d", len(lay.layer.Runs), run)
	}
}

type drawnLine struct {
	row, col int
	text     string
	rect     ui.Rect
}

func TestEachCellIsDrawnOnce(t *testing.T) {
	lay := newTableLayout(invariantSnapshot(), testFont())
	var drawn []drawnLine
	lay.paintLine = func(cell tableCell, line cellLine, painted ui.Rect) {
		drawn = append(drawn, drawnLine{row: cell.row, col: cell.col, text: line.draw, rect: painted})
	}

	want := 0
	for _, cell := range lay.cells {
		want += len(cell.lines)
	}
	for _, zoom := range []float32{1, 2} {
		tt := ui.NewTester(func() {
			// A frame may paint more than once while it settles; this test
			// asks what one paint emits, so the record starts with each paint.
			c := ui.Current()
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				drawn = nil
				lay.draw(p, ui.Rect{X: 20, Y: 20, W: lay.width * zoom, H: lay.height * zoom}, zoom, c.Theme())
			})
		}, 1100, 700)
		tt.SetDark(false)
		tt.Frame()
		tt.Frame()

		if len(drawn) != want {
			t.Fatalf("zoom %v: renderer emitted %d lines, layout holds %d", zoom, len(drawn), want)
		}
		counts := map[[3]int]int{}
		// Key by cell and line box: a duplicated draw of the header row would
		// repeat the same cell/line rectangle, and a stray second header in
		// the body would add a cell outside the snapshot.
		for _, line := range drawn {
			key := [3]int{line.row, line.col, int(line.rect.Y*100 + line.rect.X)}
			counts[key]++
		}
		// The painted box is the line's own content-local box at this zoom,
		// offset by the content origin: a renderer that forgets a cell's
		// text origin (the overlap a user sees) fails here rather than in a
		// screenshot review. Emission order is row, column, line, the same
		// order as the layout, so the two lists pair up.
		expected := 0
		for _, cell := range lay.cells {
			for _, line := range cell.lines {
				got := drawn[expected]
				want := ui.Rect{
					X: 20 + line.rect.X*zoom, Y: 20 + line.rect.Y*zoom,
					W: line.rect.W * zoom, H: line.rect.H * zoom,
				}
				if got.row != cell.row || got.col != cell.col || !tableNearly(got.rect.X, want.X) || !tableNearly(got.rect.Y, want.Y) ||
					!tableNearly(got.rect.W, want.W) || !tableNearly(got.rect.H, want.H) {
					t.Fatalf("zoom %v: cell %d/%d line %q painted at %+v, want %+v at its own origin",
						zoom, cell.row, cell.col, line.draw, got.rect, want)
				}
				expected++
			}
		}
		for key, n := range counts {
			if n != 1 {
				t.Fatalf("zoom %v: cell %d/%d line at key %v drawn %d times, want once", zoom, key[0], key[1], key, n)
			}
		}
		// Within one cell, lines stack in one column and never share a
		// baseline.
		for _, cell := range lay.cells {
			var ys []float32
			for _, line := range drawn {
				if line.row != cell.row || line.col != cell.col {
					continue
				}
				ys = append(ys, line.rect.Y)
			}
			for i := 1; i < len(ys); i++ {
				if ys[i] < ys[i-1]+lay.lineHeight-0.01 {
					t.Fatalf("zoom %v: cell %d/%d lines overlap: y %v then %v", zoom, cell.row, cell.col, ys[i-1], ys[i])
				}
			}
		}
		// Exactly one header row, at the top.
		headerRows := map[int]bool{}
		for _, line := range drawn {
			if line.rect.Y >= 20+(lay.rowY[1]-0.01)*zoom {
				continue
			}
			headerRows[line.row] = true
		}
		if len(headerRows) != 1 || !headerRows[0] {
			t.Fatalf("zoom %v: header ink spans rows %v, want only row 0", zoom, headerRows)
		}
	}
}

func TestRenderedGridMatchesSnapshot(t *testing.T) {
	snapshot := invariantSnapshot()
	lay := newTableLayout(snapshot, testFont())
	if len(lay.rows) != snapshot.Rows() {
		t.Fatalf("rows = %d, want %d", len(lay.rows), snapshot.Rows())
	}
	if len(lay.columns) != snapshot.Columns() {
		t.Fatalf("columns = %d, want %d", len(lay.columns), snapshot.Columns())
	}
	total := float32(0)
	for _, h := range lay.rows {
		total += h
	}
	if !tableNearly(lay.height, total) {
		t.Fatalf("table height = %v, sum of rows %v", lay.height, total)
	}
	if lay.rowY[len(lay.rowY)-1] != lay.height || len(lay.rowY) != len(lay.rows)+1 {
		t.Fatalf("row edges %v do not close the table", lay.rowY)
	}
	// The ragged last row is padded with empty cells, never extra rows.
	for c := 1; c < snapshot.Columns(); c++ {
		cell := lay.cells[(snapshot.Rows()-1)*snapshot.Columns()+c]
		if cell.row != snapshot.Rows()-1 || cell.col != c || cell.text != "" {
			t.Fatalf("ragged row cell %d/%d = %+v, want an empty padded cell", cell.row, cell.col, cell)
		}
	}
	if len(lay.cells) != snapshot.Rows()*snapshot.Columns() {
		t.Fatalf("cells = %d, want %d", len(lay.cells), snapshot.Rows()*snapshot.Columns())
	}
}

func TestWrappedTextRespectsColumnWidth(t *testing.T) {
	long := strings.Repeat("long unbroken text with spaces ", 20)
	lay := newTableLayout(TableSnapshot{
		Cells: [][]string{
			{"Header", "日本語のとても長いテキストがここにあります"},
			{long, "https://example.test/" + strings.Repeat("segment/", 30)},
		},
		HeaderRows: 1,
	}, testFont())
	var single float32 = 15 * 1.5
	for _, cell := range lay.cells {
		if cell.row != 1 {
			continue
		}
		if len(cell.lines) < 2 {
			t.Fatalf("cell %d/%d holds %d line(s), want wrapping", cell.row, cell.col, len(cell.lines))
		}
		for _, line := range cell.lines {
			if line.rect.W > cell.textRect.W+1 {
				t.Fatalf("wrapped line %q = %v wide, column text box %v", line.draw, line.rect.W, cell.textRect.W)
			}
			if measuredWidth(t, line.draw, cell.weight) > cell.textRect.W+1 {
				t.Fatalf("wrapped line %q measures wider than its column", line.draw)
			}
		}
	}
	if lay.rows[1] <= single+2*lay.padY+1 {
		t.Fatalf("wrapped body row = %v, want it taller than one line %v", lay.rows[1], single+2*lay.padY)
	}
}

func TestOpaquePlateCoversTheTableInBothThemes(t *testing.T) {
	for _, dark := range []bool{false, true} {
		tt, content, _ := renderTable(t, invariantSnapshot())
		tt.SetDark(dark)
		content.Touch()
		tt.Frame()
		model := content.previewModel()
		plateRect, plate, ok := model.PlateRect(tableWindowW, tableWindowH)
		if !ok {
			t.Fatal("no plate")
		}
		frame := model.Frame(tableWindowW, tableWindowH)
		want := ui.Rect{
			X: frame.Rect.X - plate.PadX*frame.Scale, Y: frame.Rect.Y - plate.PadY*frame.Scale,
			W: frame.Rect.W + 2*plate.PadX*frame.Scale, H: frame.Rect.H + 2*plate.PadY*frame.Scale,
		}
		if !tableNearly(plateRect.X, want.X) || !tableNearly(plateRect.Y, want.Y) || !tableNearly(plateRect.W, want.W) || !tableNearly(plateRect.H, want.H) {
			t.Fatalf("dark=%v plate rect = %+v, want content plus padding %+v", dark, plateRect, want)
		}
		img := tt.Image()
		paper := theme.Paper(dark)
		scrim := colorAt(img, 20, tableWindowH-20)
		// Every pixel of the sheet is opaque and none is the scrim: the
		// transparent page behind the overlay cannot show through. The
		// corners inside the radius belong to the rounded sheet, so the
		// sample starts past the radius.
		inset := int(plate.Radius) + 1
		for y := int(plateRect.Y) + inset; y < int(plateRect.Y+plateRect.H)-inset; y++ {
			for x := int(plateRect.X) + inset; x < int(plateRect.X+plateRect.W)-inset; x++ {
				c := colorAt(img, x, y)
				if c.A != 255 {
					t.Fatalf("dark=%v plate pixel (%d,%d) = %+v, not opaque", dark, x, y, c)
				}
				if closeColor(c, scrim) {
					t.Fatalf("dark=%v scrim shows through the plate at (%d,%d): %+v", dark, x, y, c)
				}
			}
		}
		// The padding is the theme's paper exactly, and the table's own
		// content is drawn on top of it.
		padding := colorAt(img, int(plateRect.X)+3, int(plateRect.Y+plateRect.H/2))
		if !closeColor(padding, paper) {
			t.Fatalf("dark=%v plate padding = %+v, want paper %+v", dark, padding, paper)
		}
		rule := uiColor(theme.MarkdownColors(dark).TableRule)
		ink, rulePixels := 0, 0
		for y := int(frame.Rect.Y); y < int(frame.Rect.Y+frame.Rect.H); y++ {
			for x := int(frame.Rect.X); x < int(frame.Rect.X+frame.Rect.W); x++ {
				c := colorAt(img, x, y)
				if closeColor(c, rule) {
					rulePixels++
				} else if !closeColor(c, paper) {
					ink++
				}
			}
		}
		if rulePixels == 0 {
			t.Fatalf("dark=%v no grid rule inside the plate", dark)
		}
		if ink == 0 {
			t.Fatalf("dark=%v no content differs from the plate paper", dark)
		}
	}
}

func TestSelectionCopyMatchesTheSnapshotGrid(t *testing.T) {
	snapshot := TableSnapshot{
		Cells: [][]string{
			{"A", "B", "C"},
			{"D"},
			{"G", "H", "I"},
		},
		HeaderRows: 1,
	}
	for _, zoom := range []float32{1, 2} {
		_, content, _ := renderTable(t, snapshot)
		content.View().Zoom = zoom
		// renderTable already painted once; repaint against the new zoom.
		tt := ui.NewTester(func() { content.Render() }, tableWindowW, tableWindowH)
		tt.SetDark(false)
		tt.Frame()
		layer := content.Selectable()
		startX, startY := runPoint(content, layer.Runs[0], 0)
		last := layer.Runs[len(layer.Runs)-1]
		endX, endY := runPoint(content, last, 1.2)
		tt.PressButton(ui.Point{X: startX, Y: startY}, 0, 1)
		tt.MoveTo(ui.Point{X: endX, Y: endY})
		tt.ReleaseButton(ui.Point{X: endX, Y: endY}, 0)
		tt.Frame()
		const want = "A\tB\tC\nD\t\t\nG\tH\tI"
		if got := layer.SelectedText(content.Selection); got != want {
			t.Fatalf("zoom %v selected %q, want the %d×%d grid %q", zoom, got, snapshot.Rows(), snapshot.Columns(), want)
		}
		if got := strings.Count(layer.SelectedText(content.Selection), "\n") + 1; got != snapshot.Rows() {
			t.Fatalf("zoom %v copy has %d rows, want %d", zoom, got, snapshot.Rows())
		}
	}
}

func TestPreviewAtTwiceDeviceScaleKeepsGeometryAndSelection(t *testing.T) {
	content := NewTableContent(gridSnapshot(), testFont(), nil)
	controls := &tableControls{}
	content.Bind(controls)
	tt := ui.NewTester(func() { content.Render() }, tableWindowW, tableWindowH)
	tt.SetDark(false)
	tt.SetScale(2)
	tt.Frame()
	frame := tableFrame(content)
	if frame.Scale <= 0 {
		t.Fatalf("frame scale = %v", frame.Scale)
	}
	layer := content.Selectable()
	startX, startY := runPoint(content, layer.Runs[0], 0)
	endX, endY := runPoint(content, layer.Runs[3], 1.2)
	tt.PressButton(ui.Point{X: startX, Y: startY}, 0, 1)
	tt.MoveTo(ui.Point{X: endX, Y: endY})
	tt.ReleaseButton(ui.Point{X: endX, Y: endY}, 0)
	tt.Frame()
	if got, want := layer.SelectedText(content.Selection), "A\tB\nC\tD"; got != want {
		t.Fatalf("2x device scale selected %q, want %q", got, want)
	}
	// Device scale changes pixels, not content-local geometry.
	if w, h := content.Size(); !tableNearly(w, newTableLayout(gridSnapshot(), testFont()).width) || !tableNearly(h, newTableLayout(gridSnapshot(), testFont()).height) {
		t.Fatalf("content size moved with device scale: (%v,%v)", w, h)
	}
}

// TestCellInkNeverBleedsIntoItsNeighbour is the pixel-level companion to the
// run invariant. It is guarded: this headless environment can lack a text
// shaper (no glyphs at all), so the test only asserts the leak when the first
// cell actually paints ink.
func TestCellInkNeverBleedsIntoItsNeighbour(t *testing.T) {
	snapshot := TableSnapshot{Cells: [][]string{{"MMMMMMMM", ""}}, HeaderRows: 0}
	tt, content, _ := renderTable(t, snapshot)
	tt.Frame()
	lay := content.layout
	img := tt.Image()
	paper := theme.Paper(false)
	frame := tableFrame(content)
	windowCell := func(c tableCell) ui.Rect {
		return ui.Rect{
			X: frame.Rect.X + (c.textRect.X+3)*frame.Scale,
			Y: frame.Rect.Y + (c.textRect.Y+3)*frame.Scale,
			W: max((c.textRect.W-6)*frame.Scale, 1),
			H: max((c.textRect.H-6)*frame.Scale, 1),
		}
	}
	countInk := func(box ui.Rect) int {
		n := 0
		for y := int(box.Y); y < int(box.Y+box.H); y++ {
			for x := int(box.X); x < int(box.X+box.W); x++ {
				if !closeColor(colorAt(img, x, y), paper) {
					n++
				}
			}
		}
		return n
	}
	first, second := windowCell(lay.cells[0]), windowCell(lay.cells[1])
	if first.W < 4 || second.W < 4 {
		t.Skip("cells too small to sample at this device scale")
	}
	if countInk(first) == 0 {
		t.Skip("text shaping is unavailable here, so there is no glyph ink to trace")
	}
	if n := countInk(second); n != 0 {
		t.Fatalf("%d ink pixels from the first cell appear in the empty neighbour", n)
	}
}

func testFont() Font { return Font{Size: 15, LineHeight: 1.5} }

func tableNearly(a, b float32) bool { return math.Abs(float64(a-b)) <= 0.01 }

func testSnapshot() TableSnapshot {
	return TableSnapshot{
		Cells: [][]string{
			{"Name", "Value", "Notes"},
			{"alpha", "1", "first"},
			{"bravo", "22", "second"},
		},
		Alignments: []tablemodel.Alignment{tablemodel.AlignmentLeft, tablemodel.AlignmentCenter, tablemodel.AlignmentRight},
		HeaderRows: 1,
	}
}

func TestLayoutIsIntrinsicAndPadsCellsLikeTheEditor(t *testing.T) {
	lay := newTableLayout(testSnapshot(), testFont())
	if len(lay.columns) != 3 || len(lay.rows) != 3 {
		t.Fatalf("layout shape = %d columns, %d rows", len(lay.columns), len(lay.rows))
	}
	if lay.width >= MaxContentWidth {
		t.Fatalf("a small table measured %v wide, want its natural width under %v", lay.width, MaxContentWidth)
	}
	if !tableNearly(lay.padX, 15*cellPadXEm) || !tableNearly(lay.padY, 15*cellPadYEm) {
		t.Fatalf("cell padding = (%v,%v)", lay.padX, lay.padY)
	}
	for c, w := range lay.columns {
		if w < 15*minColumnEm {
			t.Fatalf("column %d = %v, under the editor's six-em floor", c, w)
		}
	}
	for r, h := range lay.rows {
		if h < 15*1.5+2*lay.padY-0.01 {
			t.Fatalf("row %d = %v, under one line plus padding", r, h)
		}
	}
	if lay.height < 3*15*1.5 {
		t.Fatalf("layout height %v is shorter than three body lines", lay.height)
	}
	// The header row keeps the editor's header weight; body cells do not.
	if !lay.cells[0].header || lay.cells[0].weight != headerWeight {
		t.Fatalf("header cell = %+v", lay.cells[0])
	}
	if lay.cells[3].header || lay.cells[3].weight != 0 {
		t.Fatalf("body cell = %+v", lay.cells[3])
	}
}

func TestLayoutWrapsAColumnPastMaxContentWidth(t *testing.T) {
	long := strings.Repeat("A long cell that must wrap. ", 40)
	lay := newTableLayout(TableSnapshot{
		Cells:      [][]string{{"Header"}, {long}},
		Alignments: []tablemodel.Alignment{tablemodel.AlignmentLeft},
		HeaderRows: 1,
	}, testFont())
	if !tableNearly(lay.width, MaxContentWidth) {
		t.Fatalf("wrapped table width = %v, want the %v ceiling", lay.width, MaxContentWidth)
	}
	if len(lay.cells) < 2 || len(lay.cells[1].lines) < 2 {
		t.Fatalf("long cell lines = %d, want wrapping", len(lay.cells[len(lay.cells)-1].lines))
	}
	if lay.rows[1] <= 15*1.5+2*lay.padY+1 {
		t.Fatalf("wrapped row height = %v, want more than one line", lay.rows[1])
	}
}

func TestLayoutAlignsCellsInsideTheirColumns(t *testing.T) {
	lay := newTableLayout(TableSnapshot{
		Cells:      [][]string{{"L", "C", "R"}},
		Alignments: []tablemodel.Alignment{tablemodel.AlignmentLeft, tablemodel.AlignmentCenter, tablemodel.AlignmentRight},
	}, testFont())
	col := func(c int) tableCell { return lay.cells[c] }
	inner := func(c int) (float32, float32) {
		return lay.colX[c] + lay.padX, lay.columns[c] - 2*lay.padX
	}
	for c, want := range []string{"left", "center", "right"} {
		cell := col(c)
		line := cell.lines[0]
		start, width := inner(c)
		var got string
		switch {
		case tableNearly(line.rect.X, start):
			got = "left"
		case tableNearly(line.rect.X, start+width-line.rect.W):
			got = "right"
		case tableNearly(line.rect.X, start+(width-line.rect.W)/2):
			got = "center"
		}
		if got != want {
			t.Fatalf("column %d alignment = %s (x=%v inner=%v..%v w=%v), want %s", c, got, line.rect.X, start, start+width, line.rect.W, want)
		}
	}
}

func TestLayoutRunsFollowRowThenColumnAndCopyAsATable(t *testing.T) {
	snapshot := testSnapshot()
	lay := newTableLayout(snapshot, testFont())
	runs := lay.layer.Runs
	if len(runs) != 9 {
		t.Fatalf("runs = %d, want one per cell", len(runs))
	}
	for i, run := range runs {
		row, col := i/3+1, i%3+1
		if run.Row != row || run.Cell != col {
			t.Fatalf("run %d = row %d cell %d, want %d/%d", i, run.Row, run.Cell, row, col)
		}
	}
	for _, cell := range lay.cells {
		for i := 1; i < len(cell.lines); i++ {
			prev, next := cell.lines[i-1].rect, cell.lines[i].rect
			if next.Y < prev.Y+prev.H-0.01 {
				t.Fatalf("cell %d/%d lines overlap: %+v then %+v", cell.row, cell.col, prev, next)
			}
		}
	}
	last := len(runs) - 1
	sel := uiviewer.Selection{Active: true, Anchor: uiviewer.Caret{Run: 0}, Focus: uiviewer.Caret{Run: last, Offset: runeLen(runs[last].Text)}}
	const want = "Name\tValue\tNotes\nalpha\t1\tfirst\nbravo\t22\tsecond"
	if got := lay.layer.SelectedText(sel); got != want {
		t.Fatalf("selected table = %q, want %q", got, want)
	}
}

func TestLayoutHandlesRaggedEmptyAndWideCells(t *testing.T) {
	lay := newTableLayout(TableSnapshot{
		Cells: [][]string{
			{"H1", "H2", "H3"},
			{"only one"},
			{"", "中间", "日本語のセル"},
		},
		HeaderRows: 1,
	}, testFont())
	if len(lay.cells) != 9 {
		t.Fatalf("cells = %d, want every cell of a rectangular layout", len(lay.cells))
	}
	var empty, cjk []tableCell
	for _, cell := range lay.cells {
		if cell.row == 2 && cell.col == 0 {
			empty = append(empty, cell)
		}
		if cell.row == 2 && cell.col >= 1 {
			cjk = append(cjk, cell)
		}
	}
	if len(empty) != 1 || len(empty[0].lines) != 1 || empty[0].lines[0].text != "" {
		t.Fatalf("empty cell = %+v, want one empty run", empty)
	}
	for _, cell := range cjk {
		if cell.lines[0].text == "" || cell.lines[0].rect.W <= 0 {
			t.Fatalf("CJK cell %d/%d = %+v", cell.row, cell.col, cell.lines[0])
		}
	}
}

func runeLen(s string) int { return len([]rune(s)) }

func TestPlainTextStripsSupportedInlineMarkers(t *testing.T) {
	cases := []struct{ in, want string }{
		{`a \| b`, "a | b"},
		{"**bold** and *em*", "bold and em"},
		{"__strong__ _em_ ~~gone~~", "strong em gone"},
		{"`code` and [label](https://example.test)", "code and label"},
		{"![alt](img.png)", "alt"},
		{"snake_case_name stays", "snake_case_name stays"},
		{`\*literal\*`, "*literal*"},
		{"2 * 3 * 4", "2 * 3 * 4"},
		{"unclosed **marker", "unclosed **marker"},
	}
	for _, tc := range cases {
		if got := plainText(tc.in); got != tc.want {
			t.Errorf("plainText(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
