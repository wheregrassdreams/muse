package editor

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/zlayers"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var clipCanvas = color.RGBA{210, 214, 220, 255}

// clipRowScene renders a table taller than the page, scrolled so a row's
// handle sits above the page's top edge while the pointer is still inside the
// row. withLayer false is the window before the page clip: the handle is an
// unclipped overlay and paints into the strip above the page.
func clipRowScene(t *testing.T, withLayer bool) (*ui.Tester, ui.Rect, float32) {
	t.Helper()
	src := "intro\n\n| head | second |\n| --- | --- |\n" + strings.Repeat("| value | data |\n", 30)
	e := New(src, Options{FontSize: 16, MaxWidth: 600, PadX: 20, PageRadius: 11})
	tt := ui.NewTester(func() {
		// TODO(mygo 1.0): .Background(s.RGB(clipCanvas.R, clipCanvas.G, clipCanvas.B)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(clipCanvas.R, clipCanvas.G, clipCanvas.B))).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(80, 40, 20, 40)).Children(func() {
				if withLayer {
					zlayers.Begin()
					defer zlayers.End()
				}
				e.View().Style(s.Grow(1))
			})
		})
	}, 700, 500)
	tt.SetScale(2)
	tt.Frame()
	tt.Frame()

	table := func() *leaf {
		for _, l := range e.leaves {
			if l.kind == kTable && l.geom != nil && len(l.geom.rowY) > 3 {
				return l
			}
		}
		return nil
	}()
	if table == nil {
		t.Fatal("the fixture has no table")
	}
	r := 2
	rowStart := table.y + table.geom.rowY[r]
	rowEnd := table.y + table.geom.rowY[r+1]
	// The row's centre is 6 DIP above the page's top edge, so its handle is
	// half in the strip; the pointer 2 DIP inside the page is still in the
	// row, which is what makes the handle show.
	scroll := (rowStart+rowEnd)/2 + 6
	if !e.RestorePosition(0, scroll) {
		t.Fatal("the editor could not take the scroll")
	}
	tt.Frame()
	tt.Frame()

	for _, l := range e.leaves {
		if l.kind == kTable && l.geom != nil {
			table = l
			break
		}
	}
	viewport := e.ViewportBounds()
	tt.MoveTo(ui.Point{X: viewport.X + table.x + 2, Y: viewport.Y + 2})
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	return tt, ui.Rect{X: viewport.X, Y: viewport.Y, W: viewport.W, H: viewport.H}, viewport.X + table.x
}

// TestPageClipKeepsAScrolledRowHandleInsideThePage is the structural test: the
// row and its handle have scrolled past the page's top, and the handle must be
// cut at the page edge rather than paint into the strip above it. The whole
// strip is scanned, so row ink that escaped would fail the test too.
func TestPageClipKeepsAScrolledRowHandleInsideThePage(t *testing.T) {
	beforeTT, beforePage, beforeX := clipRowScene(t, false)
	afterTT, page, x := clipRowScene(t, true)
	if beforeX != x || page != beforePage {
		t.Fatalf("the two scenes differ: handle x %v/%v page %+v/%+v", beforeX, x, beforePage, page)
	}
	if os.Getenv("TARN_SHOTS") != "" {
		for name, tt := range map[string]*ui.Tester{"zlayers-row-handle-before": beforeTT, "zlayers-row-handle": afterTT} {
			f, err := os.Create(filepath.Join(os.Getenv("TARN_SHOTS"), name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, tt.Image()); err != nil {
				f.Close()
				t.Fatal(err)
			}
			f.Close()
		}
	}
	// The render is 2x.
	at := func(tt *ui.Tester, x, y int) color.RGBA { return tt.Image().RGBAAt(x*2, y*2) }
	y := int(page.Y) - 4
	if got := at(beforeTT, int(x), y); got == clipCanvas {
		t.Fatalf("before the clip, the handle did not paint in the strip: %v", got)
	}
	if got := at(afterTT, int(x), y); got != clipCanvas {
		t.Fatalf("after the clip, the handle paints in the strip: %v", got)
	}
	if got := at(afterTT, int(x), int(page.Y)+2); int(got.B)-int(got.R) < 40 {
		t.Fatalf("after the clip, the handle inside the page is gone: %v", got)
	}
	img := afterTT.Image()
	for py := 0; py < int(page.Y); py++ {
		for px := int(page.X); px < int(page.X+page.W); px++ {
			if got := img.RGBAAt(px*2, py*2); got != clipCanvas {
				t.Fatalf("block-owned paint above the page at %d,%d: %v", px, py, got)
			}
		}
	}
}

// testChromeInset stands in for the app's editorHeaderH: the strip of window
// chrome the note scrolls under.
const testChromeInset float32 = 44

// testMetadataRowHeight mirrors the properties row above a note. The fixture
// below only needs its height (properties' own tests pin the row's contents);
// importing the properties host here would point the editor's tests back into
// the app layer.
const testMetadataRowHeight float32 = 24

// pageRhythm is a note with the workbench's metadata row above it.
type pageRhythm struct {
	h   *harness
	row ui.Rect
}

// newPageRhythm runs a note in a frame with a metadata row header. Without
// metadata the header draws no row at all, exactly as the properties host
// does for a note with no type, backlinks or summary.
func newPageRhythm(t *testing.T, src string, withMetadata bool) *pageRhythm {
	t.Helper()
	h := newHarness(t, src)
	// TODO(mygo 1.0): ui.Element is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
	var headerRow ui.Element
	var row ui.Rect
	opts := h.e.Options()
	opts.TopInset = testChromeInset
	opts.HeaderHeight = testMetadataRowHeight
	opts.Header = func() {
		row = headerRow.Bounds()
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		ui.Column().Ref(&headerRow).Children(func() {
			if !withMetadata {
				return
			}
			ui.Row().Style(s.Height(testMetadataRowHeight), s.NoShrink(true), s.Width(s.Fill), s.Gap(8), s.Align(s.Center))
		})
	}
	h.e.SetOptions(opts)
	for i := 0; i < 3; i++ {
		h.frame()
	}
	return &pageRhythm{h: h, row: row}
}

// pageInsetTop is where the page's first ink starts: the page inset below
// the chrome the note scrolls under.
func (p *pageRhythm) pageInsetTop() float32 {
	return p.h.e.viewport.Y + testChromeInset + pageInset
}

func (p *pageRhythm) rowTop() float32    { return p.row.Y + p.h.e.scroll.Y() }
func (p *pageRhythm) rowBottom() float32 { return p.rowTop() + p.row.H }

func (p *pageRhythm) title() *leaf {
	return p.leafWhere(func(l *leaf) bool { return l.kind == kHeading })
}

// body is the first paragraph after the title, below any blank lines.
func (p *pageRhythm) body() *leaf {
	seenTitle := false
	return p.leafWhere(func(l *leaf) bool {
		if l.kind == kHeading {
			seenTitle = true
			return false
		}
		return seenTitle && l.kind == kPara
	})
}

func (p *pageRhythm) leafWhere(match func(*leaf) bool) *leaf {
	for _, l := range p.h.e.leaves {
		if match(l) {
			return l
		}
	}
	return nil
}

// TestPageStartsAtTheInset: the page's first ink, the metadata row, sits the
// page inset below the chrome it scrolls under — not a fifth of a window.
func TestPageStartsAtTheInset(t *testing.T) {
	p := newPageRhythm(t, "# The title\n\nBody paragraph here.\n", true)
	if got := p.rowTop() - p.pageInsetTop(); math.Abs(float64(got)) > 2 {
		t.Fatalf("metadata row starts %.1f DIP from the page inset, want within 2 (row top %.1f, inset %.1f)", got, p.rowTop(), p.pageInsetTop())
	}
	if p.row.H != testMetadataRowHeight {
		t.Fatalf("metadata row is %.1f high, want %v", p.row.H, testMetadataRowHeight)
	}
}

// TestPageRhythm: the metadata row, the title and the body keep one rhythm:
// the title starts metadataToTitle below the row, the body titleToBody below
// the title, with the title's own top margin dropped.
func TestPageRhythm(t *testing.T) {
	p := newPageRhythm(t, "# The title\n\nBody paragraph here.\n", true)
	title, body := p.title(), p.body()
	if title == nil || body == nil {
		t.Fatalf("the fixture has no title or body: %d leaves", len(p.h.e.leaves))
	}
	if title.y != p.h.e.padTop {
		t.Fatalf("title starts at %.1f, want the page padTop %.1f with no stacked margin", title.y, p.h.e.padTop)
	}
	if got := title.y - p.rowBottom(); math.Abs(float64(got-metadataToTitle)) > 1 {
		t.Fatalf("metadata row bottom to the title's first line top = %.1f, want %v ±1", got, metadataToTitle)
	}
	if got := body.y - (title.y + title.h); math.Abs(float64(got-titleToBody)) > 2 {
		t.Fatalf("title's last line bottom to the body's first line top = %.1f, want %v ±2", got, titleToBody)
	}
}

// TestPageWithoutMetadataStartsAtTheInset: a note with no type, backlinks or
// summary shows no row and starts with its title at the same page inset.
func TestPageWithoutMetadataStartsAtTheInset(t *testing.T) {
	p := newPageRhythm(t, "# The title\n\nBody paragraph here.\n", false)
	if p.row.H != 0 {
		t.Fatalf("an empty metadata model drew a %.1f high row", p.row.H)
	}
	title := p.title()
	if title == nil {
		t.Fatal("the fixture has no title")
	}
	if want := float32(testChromeInset + pageInset); math.Abs(float64(title.y-p.h.e.viewport.Y-want)) > 2 {
		t.Fatalf("title starts at %.1f, want the page inset %.1f ±2", title.y-p.h.e.viewport.Y, want)
	}
}

// TestDeepScrollKeepsThePageRhythm: scrolling must not add or drop padding:
// the row, the title and the body keep their document-space rhythm.
func TestDeepScrollKeepsThePageRhythm(t *testing.T) {
	src := "# The title\n\n"
	for i := 0; i < 60; i++ {
		src += "A paragraph that gives the page room to scroll.\n\n"
	}
	p := newPageRhythm(t, src, true)
	title, body := p.title(), p.body()
	titleY, bodyY := title.y, body.y
	rowBottom := p.rowBottom()
	padTop := p.h.e.padTop
	p.h.tt.Wheel(ui.Point{X: 500, Y: 400}, 0, 900, false, 0)
	p.h.tt.Advance(300 * time.Millisecond)
	p.h.frame()
	p.h.frame()
	if p.h.e.scroll.Y() < 200 {
		t.Fatalf("the fixture did not scroll: y=%.1f", p.h.e.scroll.Y())
	}
	if p.h.e.padTop != padTop {
		t.Fatalf("scrolling changed padTop from %.1f to %.1f", padTop, p.h.e.padTop)
	}
	if title.y != titleY || body.y != bodyY {
		t.Fatalf("scrolling moved the page: title %.1f→%.1f body %.1f→%.1f", titleY, title.y, bodyY, body.y)
	}
	if got := title.y - rowBottom; math.Abs(float64(got-metadataToTitle)) > 1 {
		t.Fatalf("metadata row bottom to the title's first line top = %.1f after scrolling, want %v ±1", got, metadataToTitle)
	}
	if got := body.y - (title.y + title.h); math.Abs(float64(got-titleToBody)) > 2 {
		t.Fatalf("title's last line bottom to the body's first line top = %.1f after scrolling, want %v ±2", got, titleToBody)
	}
}

// noteAroundTheCodeBlocks is the shape of the note where pressing Enter on the
// blank line after a short paragraph scrolled the page by about a screen: a
// fenced block, a paragraph, a blank line, a long paragraph.
const noteAroundTheCodeBlocks = "# 通过一个开关熟悉整个流程\n\n" +
	"这是我们要找的入口\n\n" +
	"在主页面下面的channel栏里点击一个item，它会弹出一个小窗口\n\n" +
	"我们可以通过搜索 `Channel Enable` 这个文本找到 \n" +
	"```text\n" +
	"business_software/src/dca/gui/dialog/channel_setup_dialog.cpp:220\n" +
	"```\n" +
	"这个位置\n\n" +
	"这里文件名中`channel_setup`和我们点开的小窗口的标题`Channel Setup`对上了，而`dialog`表明这个文件对应一个弹出窗口，就是我们看到的这个窗口\n\n" +
	"这个文件结构分为四块：\n"

// TestEnterOnTheBlankLineKeepsThePageStill: pressing Enter must reveal at most
// the line it added, never scroll to somewhere else in the note.
func TestEnterOnTheBlankLineKeepsThePageStill(t *testing.T) {
	h := newHarness(t, noteAroundTheCodeBlocks)
	blank := strings.Index(noteAroundTheCodeBlocks, "这个位置\n\n") + len("这个位置\n")
	h.caretAt(blank)
	h.frame()
	before := h.e.scroll.Y()
	caretBefore := h.e.selectionFocus()
	h.e.enter(false)
	h.frame()
	h.frame()
	after := h.e.scroll.Y()
	line := h.e.lk.size * h.e.lk.lh
	t.Logf("caret %d -> %d, scroll %.1f -> %.1f, line %.1f, docH %.1f",
		caretBefore, h.e.selectionFocus(), before, after, line, h.e.docH)
	if jump := after - before; jump > line*3 {
		t.Fatalf("the page jumped %.1f for a one-line insertion (line %.1f)", jump, line)
	}
}

// revealHarness opens a long note whose first line sits below a tall top
// inset, the band a keyboard move to the first line has to reveal.
func revealHarness(t *testing.T, src string, topInset float32) *harness {
	t.Helper()
	h := &harness{t: t}
	h.e = New(src, editorTestOptions(Options{FontSize: 16, TopInset: topInset}))
	h.tt = ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			h.e.View().Style(s.Grow(1))
		})
	}, 1000, 700)
	h.tt.Frame()
	h.tt.Frame()
	h.focus()
	return h
}

func TestRevealOffsetCentresAndClamps(t *testing.T) {
	cases := []struct {
		name         string
		y, h, viewH  float32
		maxY, margin float32
		align        revealAlign
		want         float32
	}{
		{"centre", 1000, 200, 600, 5000, 0, revealCenter, 800},
		{"centre above the top", 100, 200, 600, 5000, 0, revealCenter, 0},
		{"centre beyond the end", 6000, 200, 600, 5000, 0, revealCenter, 5000},
		{"centre of a short document", 100, 200, 600, 0, 0, revealCenter, 0},
		{"top with the outline margin", 1000, 200, 600, 5000, 32, revealTop, 968},
		{"top of the document", 0, 200, 600, 5000, 32, revealTop, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := revealOffset(tc.y, tc.h, tc.viewH, tc.maxY, tc.margin, tc.align)
			if got != tc.want {
				t.Fatalf("revealOffset = %v, want %v", got, tc.want)
			}
		})
	}
}

// walkToTheFirstLine moves the caret up with the keyboard until it rests on
// the first line, and returns the offset the view had when the reveal started.
func walkToTheFirstLine(t *testing.T, h *harness) float32 {
	t.Helper()
	if h.e.padTop < 200 {
		t.Fatalf("the fixture has no top inset to reveal: padTop %v", h.e.padTop)
	}
	// Put the caret in the middle of the note, which scrolls the view down.
	h.caretAt(len(h.e.Source()) / 2)
	if h.e.scroll.Y() <= 0 {
		t.Fatalf("the view did not scroll to the caret: %v", h.e.scroll.Y())
	}
	for i := 0; i < 200 && !h.e.onFirstLine(h.e.Caret()); i++ {
		h.key(0, ui.KeyUp)
	}
	if !h.e.onFirstLine(h.e.Caret()) {
		t.Fatalf("the keyboard never reached the first line: caret %d", h.e.Caret())
	}
	if !h.e.scroll.Scrolling() {
		t.Fatal("a keyboard move to the first line did not start the eased reveal")
	}
	before := h.e.scroll.Y()
	if before <= 0 {
		t.Fatalf("the view was already at the top before the reveal: %v", before)
	}
	return before
}

func TestKeyboardMoveToFirstLineEasesTheViewToTheTop(t *testing.T) {
	h := revealHarness(t, proseSource(40), 200)
	before := walkToTheFirstLine(t, h)

	h.tt.Advance(80 * time.Millisecond)
	mid := h.e.scroll.Y()
	if mid <= 0 || mid >= before {
		t.Fatalf("80 ms into the reveal the offset is %v, want it between 0 and %v", mid, before)
	}

	h.tt.Advance(250 * time.Millisecond)
	if got := h.e.scroll.Y(); got != 0 {
		t.Fatalf("after the reveal the offset is %v, want 0", got)
	}
	if h.e.scroll.Scrolling() {
		t.Fatal("the reveal never settled")
	}
	// Once at the top, going up again must not start another one.
	h.key(0, ui.KeyUp)
	if h.e.scroll.Scrolling() || h.e.scroll.Y() != 0 {
		t.Fatalf("a keyboard move at the top re-fired the reveal: scrolling %v, offset %v", h.e.scroll.Scrolling(), h.e.scroll.Y())
	}
}

func TestWheelTakesOverTheFirstLineReveal(t *testing.T) {
	h := revealHarness(t, proseSource(40), 200)
	walkToTheFirstLine(t, h)
	h.tt.Wheel(ui.Point{X: 500, Y: 300}, 0, 12, false, 0)
	if h.e.scroll.Scrolling() {
		t.Fatal("the wheel did not stop the first-line reveal")
	}
	moved := h.e.scroll.Y()
	h.tt.Advance(250 * time.Millisecond)
	if got := h.e.scroll.Y(); got == 0 {
		t.Fatalf("the wheel stopped the reveal at %v, then it went on to the top", moved)
	}
}

func TestMousePlacementOnTheFirstLineDoesNotRevealTheTop(t *testing.T) {
	src := proseSource(40)
	h := revealHarness(t, src, 200)
	first, ok := h.e.caretRect(h.e.firstStop())
	if !ok {
		t.Fatal("the first line has no geometry")
	}
	// Scroll down but leave the first line in the viewport, then click it.
	h.e.scroll.ScrollTo(h.e.scroll.X(), first.Y-30)
	h.frame()
	y := first.Y + first.H/2 - h.e.scroll.Y()
	h.tt.ClickAt(ui.Point{X: first.X + 2, Y: y})
	h.frame()
	if !h.e.onFirstLine(h.e.Caret()) {
		t.Fatalf("the click did not put the caret on the first line: caret %d", h.e.Caret())
	}
	if h.e.scroll.Scrolling() {
		t.Fatal("a mouse click on the first line started the keyboard reveal")
	}
	h.tt.Advance(250 * time.Millisecond)
	if h.e.scroll.Y() <= 0 {
		t.Fatalf("a mouse click scrolled the view to the top: %v", h.e.scroll.Y())
	}
}

func TestMidDocumentKeyboardMoveDoesNotRevealTheTop(t *testing.T) {
	src := proseSource(40)
	h := revealHarness(t, src, 200)
	off := strings.Index(src, "Paragraph 6:")
	h.e.dropPhantom()
	h.e.setSessionSelection(off, off)
	h.e.wantReveal = true
	h.frame()
	h.e.scroll.ScrollTo(h.e.scroll.X(), max(h.e.scroll.Y(), 100))
	h.frame()
	before := h.e.scroll.Y()
	h.key(0, ui.KeyUp)
	if h.e.onFirstLine(h.e.Caret()) {
		t.Fatal("one Up from paragraph 6 already reached the first line")
	}
	if h.e.scroll.Scrolling() {
		t.Fatal("a mid-document move started the first-line reveal")
	}
	if h.e.scroll.Y() != before {
		t.Fatalf("a mid-document move moved the view: %v, want %v", h.e.scroll.Y(), before)
	}
}

func TestClickingAnImageCentresItInTheViewport(t *testing.T) {
	dir := t.TempDir()
	imageMarkdown := stressImagesSized(dir, 1, 160, 240)
	var b strings.Builder
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&b, "Paragraph %d: the quick brown fox jumps over the lazy dog.\n\n", i)
	}
	b.WriteString(imageMarkdown)
	b.WriteString("\n")
	for i := 40; i < 80; i++ {
		fmt.Fprintf(&b, "Paragraph %d: the quick brown fox jumps over the lazy dog.\n\n", i)
	}
	e := New(b.String(), editorTestOptions(Options{
		FontSize: 16, BaseDir: dir, AssetRoot: dir, CurrentPath: filepath.Join(dir, "note.md"),
	}))
	tt := stressTester(e)
	tt.Frame()
	tt.Frame()

	if len(e.imageHits) == 0 {
		// The image starts out below the first frame's viewport; scroll its
		// leaf into view.
		imageOffset := strings.Index(b.String(), "![[")
		leaf := e.leafAt(imageOffset)
		if leaf == nil {
			t.Fatal("the image has no leaf")
		}
		e.scroll.ScrollTo(e.scroll.X(), max(e.virtualYFor(leaf)-100, 0))
		tt.Frame()
		tt.Frame()
	}
	if len(e.imageHits) == 0 {
		t.Fatal("clicking needs the image painted")
	}
	hit := e.imageHits[0]
	want := min(max(hit.box.Y+hit.box.H/2-e.viewH/2, 0), max(e.docH-e.viewH, 0))
	if float32(math.Abs(float64(e.scroll.Y()-want))) < 2 {
		// Clicking an already centred image still asks for the same place;
		// move away first so the assertion sees it travel.
		e.scroll.ScrollTo(e.scroll.X(), max(want-220, 0))
		tt.Frame()
	}
	start := e.scroll.Y()
	tt.ClickAt(ui.Point{X: hit.box.X + hit.box.W/2, Y: hit.box.Y + hit.box.H/2 - start})
	if !e.scroll.Scrolling() {
		t.Fatal("clicking an image did not start the eased reveal")
	}
	tt.Advance(300 * time.Millisecond)
	if got := e.scroll.Y(); float32(math.Abs(float64(got-want))) > 1 {
		t.Fatalf("clicking the image left the view at %v, want it centred at %v", got, want)
	}
}

func TestVirtualScrollShapesEveryVisibleProseLeafAfterLargeScrolls(t *testing.T) {
	const paragraph = "这是一个用于检查虚拟滚动布局是否漏掉可见内容的中文段落。连续滚动时，屏幕里的每一段都应该及时完成布局并绘制出来。\n\n"
	e := New(strings.Repeat(paragraph, 1000), Options{FontSize: 16})
	tt := stressTester(e)
	tt.Frame()
	tt.Frame()

	// Reproduce ordinary scrolling followed by a larger jump that crosses the
	// cached layout band, then scroll back across the same boundary.
	for _, delta := range []float32{500, 500, 900, -300, 10000, -800} {
		tt.Scroll(ui.Point{X: 600, Y: 400}, 0, delta)
		tt.Frame()

		top, bottom := e.scroll.Y(), e.scroll.Y()+e.viewH
		for i, leaf := range e.visibleLeaves {
			y := leaf.y
			if e.virtualIndex.Ready(len(e.visibleLeaves)) {
				y = e.virtualY(i)
			}
			if leaf.kind == kPara && y+leaf.h > top && y < bottom && leaf.view == nil {
				t.Fatalf("visible paragraph %d at y=%.1f h=%.1f is still estimated after scroll to %.1f (viewport %.1f..%.1f)",
					i, y, leaf.h, e.scroll.Y(), top, bottom)
			}
		}

		img := tt.Image()
		for y := 50; y < int(e.viewH)-25; y += 100 {
			ink := 0
			for row := y; row < min(y+100, img.Bounds().Dy()); row++ {
				for x := 40; x < 900; x++ {
					r, g, b, _ := img.At(x, row).RGBA()
					if r < 30000 && g < 30000 && b < 30000 {
						ink++
					}
				}
			}
			if ink == 0 {
				t.Fatalf("rendered viewport has a blank 100px band at y=%d after scroll to %.1f", y, e.scroll.Y())
			}
		}
	}
}

// proseSource returns n paragraphs, each a leaf of its own, so that a
// document of it is large enough to be laid out virtually.
func proseSource(n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "Paragraph %d: the quick brown fox jumps over the lazy dog.\n\n", i)
	}
	return b.String()
}

// paragraphLeaf returns the leaf of "Paragraph n", the blank lines between
// paragraphs shifting the indexes.
func paragraphLeaf(t *testing.T, e *Editor, n int) *leaf {
	t.Helper()
	want := fmt.Sprintf("Paragraph %d:", n)
	for _, l := range e.leaves {
		if l.kind == kPara && strings.HasPrefix(e.Source()[l.start:], want) {
			return l
		}
	}
	t.Fatalf("no paragraph %d", n)
	return nil
}

// shapedLeaves returns how many leaves have a view: those the layout has
// shaped at some point.
func shapedLeaves(e *Editor) int {
	n := 0
	for _, l := range e.leaves {
		if !l.isLine() && l.view != nil {
			n++
		}
	}
	return n
}

// TestVirtualLayoutFirstFrame checks that a large document opened before
// the window showed anything does not shape all of its leaves: the first
// frame has no viewport yet, but a document of thousands of leaves already
// knows that most of them are far below the top.
func TestVirtualLayoutFirstFrame(t *testing.T) {
	ed := New(proseSource(1200), Options{FontSize: 16})
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ed.View().Style(s.Grow(1))
		})
	}, 1000, 700)
	tt.Frame()
	tt.Frame()

	if len(ed.leaves) < virtualLayoutCeiling {
		t.Fatalf("%d leaves, want at least %d", len(ed.leaves), virtualLayoutCeiling)
	}
	if n, total := shapedLeaves(ed), len(ed.leaves); n > total/4 {
		t.Fatalf("the first frame shaped %d of %d leaves, want only those near the top", n, total)
	}
	if ed.leaves[0].view == nil {
		t.Fatal("the first leaf is not shaped, though it is at the top of the document")
	}
	if l := blocks(ed)[len(blocks(ed))-1]; l.view != nil {
		t.Fatalf("the last leaf is shaped, though it is far below the viewport: %q", l.view.disp.text)
	}
}

func TestVirtualLayoutKeepsMediumNoteExact(t *testing.T) {
	// An ordinary note of a few screens is laid out whole: exact positions
	// make scrolling shift nothing, and there is no shaped band to refresh.
	ed := New(proseSource(80), Options{FontSize: 16})
	if ed.virtualLayout() {
		t.Fatal("an 80-paragraph note should be laid out exactly")
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { ed.View().Style(s.Grow(1)) })
	}, 1000, 700)
	tt.Frame()
	tt.Frame()
	total := 0
	for _, l := range ed.leaves {
		if !l.isLine() {
			total++
		}
	}
	if n := shapedLeaves(ed); n < total {
		t.Fatalf("first frame shaped only %d of %d blocks in a medium note", n, total)
	}
	if paragraphLeaf(t, ed, 0).view == nil || paragraphLeaf(t, ed, 79).view == nil {
		t.Fatal("a medium note was not laid out whole")
	}
}

func TestVirtualLayoutKeepsVeryShortNoteExact(t *testing.T) {
	ed := New("# Short\n\nOne paragraph.\n", Options{})
	if ed.virtualLayout() {
		t.Fatal("a short note should retain exact whole-document layout")
	}
}

func TestVirtualLayoutReusesShapedBandForSmallScroll(t *testing.T) {
	e := New(proseSource(1200), Options{FontSize: 16})
	e.viewH = 700
	e.colW = 720
	e.layoutIfNeeded()
	if !e.virtualLayout() {
		t.Fatal("large document did not use virtual layout")
	}
	coverageTop, coverageBottom := e.viewTop, e.viewBottom
	if coverageBottom <= coverageTop {
		t.Fatalf("invalid shaped band [%v, %v]", coverageTop, coverageBottom)
	}

	e.scroll.ScrollTo(e.scroll.X(), 100)
	e.layoutIfNeeded()
	if e.laidKey.scrollY != e.scroll.Y() {
		t.Fatalf("cached layout scroll key is %v, want %v", e.laidKey.scrollY, e.scroll.Y())
	}
	if e.viewTop != coverageTop || e.viewBottom != coverageBottom {
		t.Fatalf("small scroll rebuilt layout band to [%v, %v], want reuse of [%v, %v]", e.viewTop, e.viewBottom, coverageTop, coverageBottom)
	}

	e.scroll.ScrollTo(e.scroll.X(), coverageBottom)
	e.layoutIfNeeded()
	if e.viewBottom == coverageBottom {
		t.Fatalf("viewport outside shaped band did not trigger relayout: bottom remains %v", e.viewBottom)
	}
}

func TestVirtualLayoutPrunesStaleOffscreenViews(t *testing.T) {
	h := newHarness(t, "")
	h.e.SetSource(proseSource(1200))
	h.frame()

	stale := paragraphLeaf(t, h.e, 1)
	if stale.view == nil {
		t.Fatal("nearby paragraph was not shaped")
	}
	stale.view.used = 0

	far := paragraphLeaf(t, h.e, 900)
	h.e.ScrollToOffset(far.start)
	for i := 0; i < 4; i++ {
		h.frame()
	}
	if far.view == nil {
		t.Fatal("scrolled-to paragraph was not shaped")
	}

	h.e.frame = 360
	h.e.pruneViews()
	if stale.view != nil {
		t.Fatal("stale offscreen paragraph still retains its shaped view")
	}
	if far.view == nil {
		t.Fatal("pruning detached a view in the current viewport")
	}
}

// TestVirtualLayoutHeightChange checks that a taller window shapes the
// leaves its new viewport brings in. A window that only grows taller
// does not change the column's width, so nothing but the viewport itself
// asks for another layout.
func TestVirtualLayoutHeightChange(t *testing.T) {
	h := newHarness(t, "")
	h.e.SetSource(proseSource(1200))
	h.frame()
	mid := h.e.leaves[len(h.e.leaves)/2]
	h.e.ScrollToOffset(mid.start)
	for i := 0; i < 3; i++ {
		h.frame()
	}

	// A leaf below what the window shows now, but within the taller one.
	var target *leaf
	low := h.e.viewBottom
	for _, l := range h.e.leaves {
		if l.kind != kPara {
			continue
		}
		if l.y > low+40 && l.y < low+500 {
			target = l
			break
		}
	}
	if target == nil {
		t.Fatalf("no leaf between %.0f and %.0f below the viewport", low+40, low+500)
	}
	if target.view != nil {
		t.Fatalf("leaf at y=%.0f is already shaped, below the viewport ending at %.0f", target.y, low)
	}

	h.tt.Resize(1000, 1400)
	h.frame()
	h.frame()

	if target.view == nil {
		t.Fatalf("leaf at y=%.0f unshaped after the window grew, though the viewport now ends at %.0f",
			target.y, h.e.viewBottom)
	}
	if !strings.Contains(target.view.disp.text, "Paragraph") {
		t.Fatalf("shaped leaf shows %q, want a paragraph", target.view.disp.text)
	}
}

// TestVirtualLayoutScroll checks that scrolling shapes the leaves the new
// viewport shows, without shaping the ones between the old and the new
// position.
func TestVirtualLayoutScroll(t *testing.T) {
	h := newHarness(t, "")
	h.e.SetSource(proseSource(1200))
	h.frame()

	target := paragraphLeaf(t, h.e, 700)
	at := 0
	for i, l := range h.e.leaves {
		if l == target {
			at = i
		}
	}
	if target.view != nil {
		t.Fatalf("leaf %d is shaped before scrolling to it", at)
	}
	h.e.ScrollToOffset(target.start)
	for i := 0; i < 4; i++ {
		h.frame()
	}

	if h.e.scroll.Y() <= 0 {
		t.Fatalf("the scroll stayed at the top, want the target's offset")
	}
	if target.view == nil {
		t.Fatalf("the leaf scrolled to is not shaped")
	}
	if !strings.Contains(target.view.disp.text, "Paragraph 700") {
		t.Fatalf("the scrolled-to leaf shows %q", target.view.disp.text)
	}
	// The leaves just below it are on screen too, and the layout shapes a
	// screen above and below for the scroll that follows.
	below := h.e.leaves[at+1 : min(at+4, len(h.e.leaves))]
	for _, l := range below {
		if l.kind != kPara {
			continue
		}
		if l.view == nil {
			t.Fatalf("the leaf at y=%.0f just below the target is not shaped, though it is on screen", l.y)
		}
	}
	if l := h.e.leaves[at/2]; l.view != nil {
		t.Fatalf("leaf %d is shaped, though it is far above the viewport", at/2)
	}
	if n, total := shapedLeaves(h.e), len(h.e.leaves); n > total/4 {
		t.Fatalf("scrolling shaped %d of %d leaves", n, total)
	}
	// The scrolled-to leaf is inside the viewport, not merely shaped.
	if target.y+target.h < h.e.scroll.Y() || target.y > h.e.scroll.Y()+h.e.viewH {
		t.Fatalf("the target is at y=%.0f h=%.0f, outside the viewport [%.0f, %.0f]",
			target.y, target.h, h.e.scroll.Y(), h.e.scroll.Y()+h.e.viewH)
	}
}

// TestVirtualLayoutTyping checks that typing in a scrolled-to leaf updates
// its view: the leaves the document still holds views of have to be the
// ones the new source shows.
func TestVirtualLayoutTyping(t *testing.T) {
	h := newHarness(t, "")
	h.e.SetSource(proseSource(1200))
	h.frame()
	target := paragraphLeaf(t, h.e, 700)
	h.e.ScrollToOffset(target.start)
	for i := 0; i < 3; i++ {
		h.frame()
	}
	h.typ("x")

	if got := h.e.Source(); !strings.Contains(got, "xParagraph 700") {
		t.Fatal("the typed character was not inserted at the caret")
	}
	// The parse after the edit builds new leaves: the leaf the test held is
	// the one of the source before.
	l := h.e.leafAt(h.e.Caret())
	if l == nil || l.view == nil {
		t.Fatal("the caret's leaf is not shaped after typing")
	}
	if got := l.view.disp.text; !strings.Contains(got, "xParagraph 700") {
		t.Fatalf("the caret's leaf shows %q, want the typed text", got)
	}
	if l.y+l.h < h.e.scroll.Y() || l.y > h.e.scroll.Y()+h.e.viewH {
		t.Fatalf("the caret's leaf is outside the viewport after typing")
	}
}

// TestVirtualLayoutReestimatesAfterResize checks that the leaves a
// narrower column leaves unshaped are measured again: their text wraps
// more, so the heights the old width gave them would put everything
// below them in the wrong place.
func TestVirtualLayoutReestimatesAfterResize(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 1200; i++ {
		fmt.Fprintf(&b, "Paragraph %d: %s\n\n", i,
			strings.Repeat("the quick brown fox jumps over the lazy dog. ", 8))
	}
	h := newHarness(t, "")
	h.e.SetSource(b.String())
	h.frame()

	var target *leaf
	for _, l := range h.e.leaves {
		if l.kind == kPara && l.view == nil {
			target = l
			break
		}
	}
	if target == nil {
		t.Fatal("every leaf is shaped; none is left to estimate")
	}
	before := target.h
	if before <= 0 {
		t.Fatalf("the unshaped leaf has height %.1f", before)
	}

	h.tt.Resize(600, 700)
	h.frame()
	h.frame()

	if target.view != nil {
		t.Fatal("the leaf was shaped, though it is still below the viewport")
	}
	if target.h <= before {
		t.Fatalf("the leaf's height is %.1f after the column narrowed from its %.1f", target.h, before)
	}
}

// TestVirtualLayoutTable checks that a table the caret is scrolled to is
// laid out in a virtual document: its cells positioned and shaped, and
// the cell typed in shows the new text.
func TestVirtualLayoutTable(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 600; i++ {
		fmt.Fprintf(&b, "Paragraph %d: the quick brown fox jumps over the lazy dog.\n\n", i)
	}
	b.WriteString("| left | right |\n| --- | --- |\n| one | two |\n\n")
	for i := 600; i < 1200; i++ {
		fmt.Fprintf(&b, "Paragraph %d: the quick brown fox jumps over the lazy dog.\n\n", i)
	}

	h := newHarness(t, "")
	h.e.SetSource(b.String())
	h.frame()
	var table *leaf
	for _, l := range h.e.leaves {
		if l.kind == kTable {
			table = l
		}
	}
	if table == nil {
		t.Fatal("no table in the document")
	}
	cell := table.tab.rows[1][0]
	if cell.view != nil {
		t.Fatal("the table is laid out before it is scrolled to")
	}

	h.e.ScrollToOffset(table.start)
	for i := 0; i < 4; i++ {
		h.frame()
	}
	if table.h <= 0 || table.geom == nil {
		t.Fatal("the table the caret is scrolled to is not laid out")
	}
	if cell.view == nil {
		t.Fatal("a cell of the table on screen is not shaped")
	}
	if got := cell.view.disp.text; !strings.Contains(got, "one") {
		t.Fatalf("the cell shows %q, want its text", got)
	}

	h.e.Select(cell.start, cell.start)
	h.frame()
	h.frame()
	h.typ("z")
	if got := h.e.Source(); !strings.Contains(got, "| zone |") {
		t.Fatalf("the typed character is not in the table: %q", got)
	}
	// The edit built new leaves and cells: look them up again.
	table = nil
	for _, l := range h.e.leaves {
		if l.kind == kTable {
			table = l
		}
	}
	if table == nil {
		t.Fatal("no table after the edit")
	}
	cell = table.tab.rows[1][0]
	if got := cell.view.disp.text; !strings.Contains(got, "zone") {
		t.Fatalf("the cell shows %q after typing, want %q", got, "zone")
	}
}

// TestSmallDocumentIsLaidOutWhole checks that a document below the
// threshold keeps exact positions: every leaf is shaped, wherever the
// viewport is.
func TestSmallDocumentIsLaidOutWhole(t *testing.T) {
	h := newHarness(t, proseSource(20))
	// Twenty paragraphs, and the blank lines between them.
	if n := len(blocks(h.e)); n != 20 {
		t.Fatalf("%d blocks, want 20", n)
	}
	if n, want := len(h.e.leaves), 2*20+1; n != want {
		t.Fatalf("%d leaves, want %d", n, want)
	}
	if n, want := shapedLeaves(h.e), len(blocks(h.e)); n != want {
		t.Fatalf("%d of %d blocks shaped, want them all", n, want)
	}
}
