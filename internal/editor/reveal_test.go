package editor

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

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
	before := h.e.scroll.Y
	caretBefore := h.e.selectionFocus()
	h.e.enter(false)
	h.frame()
	h.frame()
	after := h.e.scroll.Y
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
	h.tt = ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			h.e.View(c).Grow(1)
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
	if h.e.scroll.Y <= 0 {
		t.Fatalf("the view did not scroll to the caret: %v", h.e.scroll.Y)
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
	before := h.e.scroll.Y
	if before <= 0 {
		t.Fatalf("the view was already at the top before the reveal: %v", before)
	}
	return before
}

func TestKeyboardMoveToFirstLineEasesTheViewToTheTop(t *testing.T) {
	h := revealHarness(t, proseSource(40), 200)
	before := walkToTheFirstLine(t, h)

	h.tt.Advance(80 * time.Millisecond)
	mid := h.e.scroll.Y
	if mid <= 0 || mid >= before {
		t.Fatalf("80 ms into the reveal the offset is %v, want it between 0 and %v", mid, before)
	}

	h.tt.Advance(250 * time.Millisecond)
	if got := h.e.scroll.Y; got != 0 {
		t.Fatalf("after the reveal the offset is %v, want 0", got)
	}
	if h.e.scroll.Scrolling() {
		t.Fatal("the reveal never settled")
	}
	// Once at the top, going up again must not start another one.
	h.key(0, ui.KeyUp)
	if h.e.scroll.Scrolling() || h.e.scroll.Y != 0 {
		t.Fatalf("a keyboard move at the top re-fired the reveal: scrolling %v, offset %v", h.e.scroll.Scrolling(), h.e.scroll.Y)
	}
}

func TestWheelTakesOverTheFirstLineReveal(t *testing.T) {
	h := revealHarness(t, proseSource(40), 200)
	walkToTheFirstLine(t, h)
	h.tt.Wheel(500, 300, 0, 12)
	if h.e.scroll.Scrolling() {
		t.Fatal("the wheel did not stop the first-line reveal")
	}
	moved := h.e.scroll.Y
	h.tt.Advance(250 * time.Millisecond)
	if got := h.e.scroll.Y; got == 0 {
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
	h.e.scroll.Y = first.Y - 30
	h.frame()
	y := first.Y + first.H/2 - h.e.scroll.Y
	h.tt.ClickAt(first.X+2, y)
	h.frame()
	if !h.e.onFirstLine(h.e.Caret()) {
		t.Fatalf("the click did not put the caret on the first line: caret %d", h.e.Caret())
	}
	if h.e.scroll.Scrolling() {
		t.Fatal("a mouse click on the first line started the keyboard reveal")
	}
	h.tt.Advance(250 * time.Millisecond)
	if h.e.scroll.Y <= 0 {
		t.Fatalf("a mouse click scrolled the view to the top: %v", h.e.scroll.Y)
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
	h.e.scroll.Y = max(h.e.scroll.Y, 100)
	h.frame()
	before := h.e.scroll.Y
	h.key(0, ui.KeyUp)
	if h.e.onFirstLine(h.e.Caret()) {
		t.Fatal("one Up from paragraph 6 already reached the first line")
	}
	if h.e.scroll.Scrolling() {
		t.Fatal("a mid-document move started the first-line reveal")
	}
	if h.e.scroll.Y != before {
		t.Fatalf("a mid-document move moved the view: %v, want %v", h.e.scroll.Y, before)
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
		e.scroll.Y = max(e.virtualYFor(leaf)-100, 0)
		tt.Frame()
		tt.Frame()
	}
	if len(e.imageHits) == 0 {
		t.Fatal("clicking needs the image painted")
	}
	hit := e.imageHits[0]
	want := min(max(hit.box.Y+hit.box.H/2-e.viewH/2, 0), max(e.docH-e.viewH, 0))
	if float32(math.Abs(float64(e.scroll.Y-want))) < 2 {
		// Clicking an already centred image still asks for the same place;
		// move away first so the assertion sees it travel.
		e.scroll.Y = max(want-220, 0)
		tt.Frame()
	}
	start := e.scroll.Y
	tt.ClickAt(hit.box.X+hit.box.W/2, hit.box.Y+hit.box.H/2-start)
	if !e.scroll.Scrolling() {
		t.Fatal("clicking an image did not start the eased reveal")
	}
	tt.Advance(300 * time.Millisecond)
	if got := e.scroll.Y; float32(math.Abs(float64(got-want))) > 1 {
		t.Fatalf("clicking the image left the view at %v, want it centred at %v", got, want)
	}
}
