//go:build darwin || linux

package editor

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	editormodel "github.com/wheregrassdreams/tarn/editor/core/text/session"
	"sort"
	"strings"
	"testing"
	"time"
)

var (
	testSpanColor  style.Color
	testSpanBool   bool
	testSpanInt    int
	testSpanString string
	testSpanFloat  float32
)

// shows reports whether the leaf at the caret displays text holding s.
func (h *harness) shows(s string) bool {
	h.e.layoutIfNeeded()
	u := h.e.unitAt(h.e.Caret())
	if u == nil || u.view == nil {
		return false
	}
	return strings.Contains(u.view.disp.text, s)
}

func accessNamed(tt *ui.Tester, name string) (ui.AccessInfo, bool) {
	for _, a := range tt.AccessAll() {
		if a.Name == name {
			return a, true
		}
	}
	return ui.AccessInfo{}, false
}

func TestInlineMathRevealsAtCaret(t *testing.T) {
	h := newHarness(t, "公式 $x^2$ 结束")
	h.caretAt(0)
	if h.shows("$") {
		t.Fatal("TeX shows away from the caret")
	}
	h.caretAt(strings.Index(h.e.Source(), "$") + 1)
	if !h.shows("$x^2$") {
		t.Fatalf("TeX hidden at the caret: %q", h.e.leaves[0].view.disp.text)
	}
}

func TestImageKeepsItsPictureAtTheCaret(t *testing.T) {
	h := newHarness(t, "前文\n\n![图](missing.png)\n\n后文")
	h.caretAt(0)
	img := blocks(h.e)[1]
	if strings.Contains(img.view.disp.text, "![") {
		t.Fatalf("image source shows away from the caret: %q", img.view.disp.text)
	}
	// A picture block is its picture wherever the caret is: a caret inside
	// its Markdown keeps the picture, and its source action shows the source
	// (see TestClickingAPictureSelectsTheBlockWithoutOpeningItsSource).
	h.caretAt(strings.Index(h.e.Source(), "图"))
	if strings.Contains(img.view.disp.text, "![") {
		t.Fatalf("image source showed for a caret inside it: %q", img.view.disp.text)
	}
}

func TestCodeInfoString(t *testing.T) {
	h := newHarness(t, "```\nx\n```")
	h.caretAt(strings.Index(h.e.Source(), "x"))
	h.key(0, ui.KeyLeft)
	if h.e.Caret() != 3 {
		t.Fatalf("left from the code went to %d, want the info string at 3", h.e.Caret())
	}
	h.typ("go")
	h.want("```go\nx\n```")
	h.key(0, ui.KeyEnter)
	if h.e.Caret() != strings.Index(h.e.Source(), "x") {
		t.Fatalf("enter in the info string went to %d", h.e.Caret())
	}
}

func TestCodeEnterKeepsIndent(t *testing.T) {
	h := newHarness(t, "```go\nfunc f() {\n\tx := 1\n}\n```")
	h.caretAt(strings.Index(h.e.Source(), "1") + 1)
	h.key(0, ui.KeyEnter)
	h.typ("y")
	h.want("```go\nfunc f() {\n\tx := 1\n\ty\n}\n```")
}

func TestBackspaceEmptyCodeBlockRemovesIt(t *testing.T) {
	h := newHarness(t, "前文\n\n```\n\n```\n\n后文")
	h.caretAt(strings.Index(h.e.Source(), "```\n") + 4)
	h.key(0, ui.KeyBackspace)
	if strings.Contains(h.e.Source(), "```") {
		t.Fatalf("the empty block stayed: %q", h.e.Source())
	}
}

func TestBackspaceListItemBecomesParagraph(t *testing.T) {
	h := newHarness(t, "- one\n- two")
	h.caretAt(strings.Index(h.e.Source(), "two"))
	h.key(0, ui.KeyBackspace)
	h.want("- one\n\ntwo")
}

func TestBackspaceInsideQuoteLiftsParagraph(t *testing.T) {
	h := newHarness(t, "> quoted")
	h.caretAt(2)
	h.key(0, ui.KeyBackspace)
	h.want("quoted")
}

func TestDeleteJoinsNextParagraph(t *testing.T) {
	// Delete takes one break at a time, as it does in the source: the first
	// leaves the two paragraphs on either side of one break, the second
	// joins them.
	h := newHarness(t, "one\n\ntwo")
	h.caretAt(3)
	h.key(0, ui.KeyDelete)
	h.want("one\ntwo")
	h.key(0, ui.KeyDelete)
	h.want("onetwo")
}

func TestTabNestsAndShiftTabLifts(t *testing.T) {
	h := newHarness(t, "- a\n- b")
	h.caretAt(strings.Index(h.e.Source(), "b"))
	h.key(0, ui.KeyTab)
	h.want("- a\n  - b")
	h.key(ui.Shift, ui.KeyTab)
	h.want("- a\n- b")
}

func TestLinkShortcut(t *testing.T) {
	h := newHarness(t, "see docs here")
	h.e.Select(4, 8)
	h.frame()
	h.key(ui.Cmd, ui.KeyK)
	h.want("see [docs]() here")
	h.typ("https://x.io")
	h.want("see [docs](https://x.io) here")
}

func TestPasteInQuoteContinuesIt(t *testing.T) {
	h := newHarness(t, "> start")
	h.caretAt(len("> start"))
	h.clip = transfer.TextData(" one\ntwo")
	h.key(ui.Cmd, ui.KeyV)
	h.want("> start one\n> two")
}

func TestComposeInEmptyDocument(t *testing.T) {
	h := newHarness(t, "")
	h.tt.Compose("zhong", 5)
	h.frame()
	h.want("")
	if h.e.compositionText() != "zhong" {
		t.Fatalf("compose = %q", h.e.compositionText())
	}
	h.tt.Compose("", 0)
	h.tt.Type("中文")
	h.frame()
	h.want("中文")
}

func TestUndoTypingByWords(t *testing.T) {
	h := newHarness(t, "")
	for _, s := range []string{"a", "b", " ", "c", "d"} {
		h.typ(s)
	}
	h.want("ab cd")
	h.key(ui.Cmd, ui.KeyZ)
	h.want("ab ")
	h.key(ui.Cmd, ui.KeyZ)
	h.want("")
}

func TestClickBelowCodeAtEndMakesParagraph(t *testing.T) {
	h := newHarness(t, "```\ncode\n```")
	last := h.e.leaves[len(h.e.leaves)-1]
	h.tt.ClickAt(ui.Point{X: h.e.colX + 20, Y: last.y + last.h + 60})
	h.frame()
	h.typ("after")
	h.want("```\ncode\n```\nafter")
}

func TestSelectionAcrossBlocksDeletes(t *testing.T) {
	h := newHarness(t, "# Head\n\npara one\n\n- item")
	a := strings.Index(h.e.Source(), "ad")
	z := strings.Index(h.e.Source(), "item") + 2
	h.e.Select(a, z)
	h.frame()
	h.key(0, ui.KeyBackspace)
	h.want("# Heem")
}

func TestHeadingEnterAtStartInsertsAbove(t *testing.T) {
	h := newHarness(t, "# Title")
	h.caretAt(2)
	h.key(0, ui.KeyEnter)
	h.typ("intro")
	h.want("intro\n# Title")
}

func TestEnterAtEndPutsCaretOnTheNewLine(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		off  int
	}{
		{"paragraph", "Hello world", 11},
		{"quote", "> Quoted line", 13},
		{"heading", "# A Heading", 11},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.src)
			before, ok := h.e.caretRect(tc.off)
			if !ok {
				t.Fatal("no caret before Enter")
			}
			h.caretAt(tc.off)
			h.key(0, ui.KeyEnter)
			// The line Enter opened is a line of the source, not a phantom.
			if h.e.phantom != nil {
				t.Fatal("Enter at the end left a phantom paragraph")
			}
			if l := h.e.leafAt(h.e.Caret()); l == nil || l.kind != kBlank {
				t.Fatalf("the caret is not on the line Enter opened: %+v", l)
			}
			r, ok := h.e.caretRect(h.e.Caret())
			if !ok {
				t.Fatal("no caret on the new line")
			}
			if r.Y <= before.Y {
				t.Fatalf("caret at %.2f did not move below the line at %.2f", r.Y, before.Y)
			}
		})
	}
}

func TestArrowsLeaveTheLineEnterOpened(t *testing.T) {
	h := newHarness(t, "Hello world")
	h.caretAt(11)
	h.key(0, ui.KeyEnter)
	if got := h.e.Source(); got != "Hello world\n" {
		t.Fatalf("Enter at the end leaves %q", got)
	}
	if h.e.Caret() != 12 {
		t.Fatalf("caret = %d, want the line Enter opened (12)", h.e.Caret())
	}
	h.key(0, ui.KeyLeft)
	if h.e.Caret() != 11 {
		t.Fatalf("Left = %d, want the end of the text (11)", h.e.Caret())
	}
	if r, _ := h.e.caretRect(h.e.Caret()); r.Y > h.e.leaves[0].y+h.e.leaves[0].h {
		t.Fatalf("caret at %.2f is not on the line above", r.Y)
	}

	// Right at the end of the document stays on the last line.
	h = newHarness(t, "Hello world")
	h.caretAt(11)
	h.key(0, ui.KeyEnter)
	h.key(0, ui.KeyRight)
	if h.e.Caret() != 12 {
		t.Fatalf("Right = %d, want to stay on the last line (12)", h.e.Caret())
	}

	// Up enters the line above.
	h = newHarness(t, "Hello world")
	h.caretAt(11)
	h.key(0, ui.KeyEnter)
	h.key(0, ui.KeyUp)
	if h.e.Caret() > 11 {
		t.Fatalf("Up = %d, want the line above", h.e.Caret())
	}
	if r, _ := h.e.caretRect(h.e.Caret()); r.Y > h.e.leaves[0].y+h.e.leaves[0].h {
		t.Fatalf("caret at %.2f is not on the line above", r.Y)
	}
}

// TestClickKeepsThePhantomOnlyOnItsLine: the phantom is a line the source
// does not hold, and a click at the line above it means that line.
func TestClickKeepsThePhantomOnlyOnItsLine(t *testing.T) {
	h := newHarness(t, "```\ncode\n```")
	last := h.e.leaves[len(h.e.leaves)-1]
	h.tt.ClickAt(ui.Point{X: h.e.colX + 20, Y: last.y + last.h + 60})
	h.frame()
	if h.e.phantom == nil {
		t.Fatal("a click below the code block opened no line")
	}
	ph := h.e.phantom.at
	h.e.setCaretAtPoint(last.end, last.y+last.h/2, false)
	if h.e.phantom != nil {
		t.Fatalf("a click on the code's line kept the phantom at %d", ph)
	}
}

func TestTaskEnterContinuesTasks(t *testing.T) {
	h := newHarness(t, "- [ ] one")
	h.caretAt(len("- [ ] one"))
	h.key(0, ui.KeyEnter)
	h.typ("two")
	h.want("- [ ] one\n- [ ] two")
}

func TestAutoPairAndSkip(t *testing.T) {
	h := newHarness(t, "")
	h.typ("(")
	h.want("()")
	h.typ("a")
	h.typ(")")
	h.want("(a)")
	if h.e.Caret() != 3 {
		t.Fatalf("caret = %d after typing the closer", h.e.Caret())
	}
}

func TestPipeInCellIsEscaped(t *testing.T) {
	h := newHarness(t, "| a | b |\n| --- | --- |\n| 1 | 2 |")
	h.caretAt(strings.Index(h.e.Source(), "1") + 1)
	h.typ("|")
	if !strings.Contains(h.e.Source(), `1\|`) {
		t.Fatalf("pipe not escaped: %q", h.e.Source())
	}
}

func TestReplaceAllKeepsUndo(t *testing.T) {
	h := newHarness(t, "one two")
	h.e.ReplaceAll("one 2 two")
	h.frame()
	h.want("one 2 two")
	h.e.Undo()
	h.frame()
	h.want("one two")
}

// TestEnterIsOneLineEverywhere: Enter writes one line break in the source,
// whatever the block is — a paragraph, a heading, a quotation, an item —
// and the containers continue on the line it opens. Shift+Enter writes the
// same break; typing after either does not move the line.
func TestEnterIsOneLineEverywhere(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"para", "para\nnext"},
		{"# head", "# head\nnext"},
		{"> quote", "> quote\n> next"},
		{"- item", "- item\n- next"},
		{"1. item", "1. item\n2. next"},
	} {
		h := newHarness(t, c.src)
		h.caretAt(len(c.src))
		h.key(0, ui.KeyEnter)
		h.typ("next")
		if got := h.e.Source(); got != c.want {
			t.Errorf("%q + Enter + next = %q, want %q", c.src, got, c.want)
		}
	}
	h := newHarness(t, "para")
	h.caretAt(4)
	h.key(ui.Shift, ui.KeyEnter)
	h.typ("next")
	if got := h.e.Source(); got != "para\nnext" {
		t.Errorf("Shift+Enter writes %q, want the same break as Enter", got)
	}
	// The caret is on the line Enter opened, so typing does not move it.
	h2 := newHarness(t, "a")
	h2.caretAt(1)
	h2.key(0, ui.KeyEnter)
	before, _ := h2.e.caretRect(h2.e.Caret())
	h2.typ("x")
	after, _ := h2.e.caretRect(h2.e.Caret())
	// Sub-pixel rounding is not a moved line: the caret's box is a float and
	// the page's own type rounds it.
	if d := after.Y - before.Y; d > 0.5 || d < -0.5 {
		t.Errorf("the line moved %.1f px when typing: the caret was not on it", d)
	}
}

// These benchmarks are the layout gate for the editor's first paint, scroll
// and resize work. They report CPU time, not wall-clock time: the machine
// runs other work while they run, and the question is what the editor does,
// not how long the scheduler kept it off a core.
//
// Run them alone, on a quiet machine:
//
//	GOMAXPROCS=1 go test ./nativeui/workbench/features/editor \
//	    -run '^$' -bench 'BenchmarkEditor(Layout)' -benchtime 30x -count 1

// editorPerfWindow is one benchmark window, in DIPs.
type editorPerfWindow struct{ w, h int }

func editorPerfTester(e *Editor, win editorPerfWindow) *ui.Tester {
	return ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { e.View().Style(style.Grow(1)) })
	}, float32(win.w), float32(win.h))
}

// editorPerfProse builds a text note of paragraphs: one source line each, so
// the layout wraps every paragraph itself instead of taking a source break.
func editorPerfProse(paragraphs int) string {
	return stressContent("prose", paragraphs)
}

func editorPerfWarm() {
	e := New(editorPerfProse(4), Options{FontSize: 16})
	editorPerfTester(e, editorPerfWindow{900, 680}).Frame()
}

func editorPerfPercentiles(samples []time.Duration) (p50, p95 time.Duration) {
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	return samples[len(samples)/2], samples[(len(samples)*95-1)/100]
}

// BenchmarkEditorLayoutFirstPaint measures the first paint of a note, in CPU
// time: New plus the first frame of the window, parse and layout included.
// 129 leaves is 64 prose paragraphs and their blank lines, 513 is 256.
func BenchmarkEditorLayoutFirstPaint(b *testing.B) {
	editorPerfWarm()
	for _, tc := range []struct {
		name  string
		paras int
	}{{"129leaves", 64}, {"513leaves", 256}} {
		b.Run(tc.name, func(b *testing.B) {
			src := editorPerfProse(tc.paras)
			samples := make([]time.Duration, 0, b.N)
			for i := 0; i < b.N; i++ {
				c0, _ := cpuTime()
				e := New(src, Options{FontSize: 16})
				tt := editorPerfTester(e, editorPerfWindow{900, 680})
				c1, _ := cpuTime()
				samples = append(samples, c1-c0)
				if i == 0 {
					b.ReportMetric(float64(len(e.leaves)), "leaves")
					b.ReportMetric(boolFloat(e.virtualLayout()), "virtual")
				}
				_ = tt
			}
			p50, p95 := editorPerfPercentiles(samples)
			b.ReportMetric(float64(p50.Nanoseconds())/1e6, "p50-ms/paint")
			b.ReportMetric(float64(p95.Nanoseconds())/1e6, "p95-ms/paint")
		})
	}
}

// BenchmarkEditorLayoutScrollFrames scrolls a ten-screen prose note a frame
// at a time, as a trackpad or wheel does. Each sample is one display frame,
// in CPU time.
func BenchmarkEditorLayoutScrollFrames(b *testing.B) {
	editorPerfWarm()
	for _, win := range []editorPerfWindow{{900, 680}, {1600, 1000}} {
		b.Run(winName(win), func(b *testing.B) {
			e := New(editorPerfProse(160), Options{FontSize: 16})
			tt := editorPerfTester(e, win)
			tt.Frame()
			// Warm the band around the start of the note before measuring.
			for i := 0; i < 40; i++ {
				e.scroll.ScrollTo(e.scroll.X(), e.scroll.Y()+16)
				tt.Frame()
			}
			e.scroll.ScrollTo(e.scroll.X(), 0)
			tt.Frame()
			samples := make([]time.Duration, 0, b.N)
			for i := 0; i < b.N; i++ {
				e.scroll.ScrollTo(e.scroll.X(), e.scroll.Y()+16)
				c0, _ := cpuTime()
				tt.Frame()
				c1, _ := cpuTime()
				samples = append(samples, c1-c0)
				if i%40 == 0 {
					tt.Frame() // let the headless clock stay at rest between samples
				}
			}
			p50, p95 := editorPerfPercentiles(samples)
			b.ReportMetric(float64(p50.Nanoseconds())/1e6, "p50-ms/frame")
			b.ReportMetric(float64(p95.Nanoseconds())/1e6, "p95-ms/frame")
		})
	}
}

// BenchmarkEditorLayoutVirtualScrollFrames scrolls the same way through a note
// far larger than the exact-layout budget, where the viewport layout shapes a
// band ahead of the screen. It proves the band, not the scroll step, decides
// when a line is shaped.
func BenchmarkEditorLayoutVirtualScrollFrames(b *testing.B) {
	editorPerfWarm()
	for _, win := range []editorPerfWindow{{900, 680}, {1600, 1000}} {
		b.Run(winName(win), func(b *testing.B) {
			e := New(editorPerfProse(1200), Options{FontSize: 16})
			tt := editorPerfTester(e, win)
			tt.Frame()
			for i := 0; i < 40; i++ {
				e.scroll.ScrollTo(e.scroll.X(), e.scroll.Y()+16)
				tt.Frame()
			}
			e.scroll.ScrollTo(e.scroll.X(), 0)
			tt.Frame()
			samples := make([]time.Duration, 0, b.N)
			for i := 0; i < b.N; i++ {
				e.scroll.ScrollTo(e.scroll.X(), e.scroll.Y()+16)
				c0, _ := cpuTime()
				tt.Frame()
				c1, _ := cpuTime()
				samples = append(samples, c1-c0)
			}
			p50, p95 := editorPerfPercentiles(samples)
			b.ReportMetric(float64(p50.Nanoseconds())/1e6, "p50-ms/frame")
			b.ReportMetric(float64(p95.Nanoseconds())/1e6, "p95-ms/frame")
		})
	}
}

// BenchmarkEditorLayoutResize measures what a width change costs. The first
// visit to a column width relayouts the whole exact document once; going back
// to a width already laid out is a cache hit. The 900→1400 window change keeps
// the text column at its 820 DIP cap, so it only moves chrome.
//
// The first-column-change subtest builds a fresh editor per iteration, since
// the point is the cost of a width the editor has not seen; the cached-return
// subtest measures the second visit, which is what resize dragging repeats.
func BenchmarkEditorLayoutResize(b *testing.B) {
	editorPerfWarm()
	b.Run("first-column-change", func(b *testing.B) {
		samples := make([]time.Duration, 0, b.N)
		for i := 0; i < b.N; i++ {
			b.StopTimer()
			e := New(editorPerfProse(160), Options{FontSize: 16})
			tt := editorPerfTester(e, editorPerfWindow{900, 680})
			tt.Frame()
			b.StartTimer()
			c0, _ := cpuTime()
			tt.Resize(700, 680)
			c1, _ := cpuTime()
			samples = append(samples, c1-c0)
		}
		p50, p95 := editorPerfPercentiles(samples)
		b.ReportMetric(float64(p50.Nanoseconds())/1e6, "p50-ms/resize")
		b.ReportMetric(float64(p95.Nanoseconds())/1e6, "p95-ms/resize")
	})
	b.Run("chrome-only-900-1400", func(b *testing.B) {
		e := New(editorPerfProse(160), Options{FontSize: 16})
		tt := editorPerfTester(e, editorPerfWindow{900, 680})
		tt.Frame()
		samples := make([]time.Duration, 0, b.N)
		for i := 0; i < b.N; i++ {
			c0, _ := cpuTime()
			if i%2 == 0 {
				tt.Resize(1400, 680)
			} else {
				tt.Resize(900, 680)
			}
			c1, _ := cpuTime()
			samples = append(samples, c1-c0)
		}
		p50, p95 := editorPerfPercentiles(samples)
		b.ReportMetric(float64(p50.Nanoseconds())/1e6, "p50-ms/resize")
		b.ReportMetric(float64(p95.Nanoseconds())/1e6, "p95-ms/resize")
	})
	b.Run("cached-width-return", func(b *testing.B) {
		e := New(editorPerfProse(160), Options{FontSize: 16})
		tt := editorPerfTester(e, editorPerfWindow{900, 680})
		tt.Frame()
		tt.Resize(700, 680) // learn the second width once
		tt.Resize(900, 680)
		samples := make([]time.Duration, 0, b.N)
		for i := 0; i < b.N; i++ {
			c0, _ := cpuTime()
			if i%2 == 0 {
				tt.Resize(700, 680)
			} else {
				tt.Resize(900, 680)
			}
			c1, _ := cpuTime()
			samples = append(samples, c1-c0)
		}
		p50, p95 := editorPerfPercentiles(samples)
		b.ReportMetric(float64(p50.Nanoseconds())/1e6, "p50-ms/resize")
		b.ReportMetric(float64(p95.Nanoseconds())/1e6, "p95-ms/resize")
	})
	b.Run("same-width-frame", func(b *testing.B) {
		e := New(editorPerfProse(160), Options{FontSize: 16})
		tt := editorPerfTester(e, editorPerfWindow{900, 680})
		tt.Frame()
		samples := make([]time.Duration, 0, b.N)
		for i := 0; i < b.N; i++ {
			c0, _ := cpuTime()
			tt.Resize(900, 680)
			c1, _ := cpuTime()
			samples = append(samples, c1-c0)
		}
		p50, p95 := editorPerfPercentiles(samples)
		b.ReportMetric(float64(p50.Nanoseconds())/1e6, "p50-ms/frame")
		b.ReportMetric(float64(p95.Nanoseconds())/1e6, "p95-ms/frame")
	})
}

func winName(win editorPerfWindow) string {
	return itoa(win.w) + "x" + itoa(win.h)
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

func boolFloat(v bool) float64 {
	if v {
		return 1
	}
	return 0
}

func TestApplyTransactionIsAtomicAndUndoable(t *testing.T) {
	h := newHarness(t, "abcdef")
	before := h.e.Session.Selection()
	tx := editormodel.Transaction{
		Edits: []editormodel.TextEdit{
			{Range: editormodel.TextRange{Start: 1, End: 2}, Text: "XY"},
			{Range: editormodel.TextRange{Start: 4, End: 6}, Text: "!"},
		},
		Before: before,
		After:  editormodel.Selection{Anchor: 4, Head: 4},
	}
	if err := (editorTableHost{editor: h.e}).Apply(tx); err != nil {
		t.Fatal(err)
	}
	if got, want := h.e.Source(), "aXYcd!"; got != want {
		t.Fatalf("source after transaction = %q, want %q", got, want)
	}
	if !h.e.Undo() {
		t.Fatal("transaction was not undoable")
	}
	if got, want := h.e.Source(), "abcdef"; got != want {
		t.Fatalf("source after undo = %q, want %q", got, want)
	}
	if got := h.e.Session.Selection(); got != before {
		t.Fatalf("selection after undo = %+v, want %+v", got, before)
	}
}

func TestApplyTransactionRejectsStaleSelection(t *testing.T) {
	h := newHarness(t, "abc")
	selectBefore := h.e.Session.Selection()
	h.e.Select(1, 2)
	tx := editormodel.Transaction{
		Edits:  []editormodel.TextEdit{{Range: editormodel.TextRange{Start: 1, End: 2}, Text: "X"}},
		Before: selectBefore,
		After:  selectBefore,
	}
	if err := (editorTableHost{editor: h.e}).Apply(tx); err == nil {
		t.Fatal("stale transaction selection was accepted")
	}
	if got, want := h.e.Source(), "abc"; got != want {
		t.Fatalf("source changed after rejected transaction: got %q want %q", got, want)
	}
}

func TestProductionApplyTransactionRejectsInvalidUTF8Atomically(t *testing.T) {
	e := New("🙂x", Options{})
	before := e.Source()
	tests := []struct {
		name string
		tx   editormodel.Transaction
	}{
		{
			name: "range splits source rune",
			tx: editormodel.Transaction{
				Before: editormodel.Selection{}, After: editormodel.Selection{},
				Edits: []editormodel.TextEdit{{Range: editormodel.TextRange{Start: 1, End: 2}, Text: "x"}},
			},
		},
		{
			name: "replacement is invalid utf8",
			tx: editormodel.Transaction{
				Before: editormodel.Selection{}, After: editormodel.Selection{},
				Edits: []editormodel.TextEdit{{Range: editormodel.TextRange{Start: 0, End: 0}, Text: string([]byte{0xff})}},
			},
		},
		{
			name: "result selection splits inserted rune",
			tx: editormodel.Transaction{
				Before: editormodel.Selection{}, After: editormodel.Selection{Anchor: 1, Head: 1},
				Edits: []editormodel.TextEdit{{Range: editormodel.TextRange{Start: 0, End: 0}, Text: "🙂"}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := (editorTableHost{editor: e}).Apply(tt.tx); err == nil {
				t.Fatal("expected transaction to be rejected")
			}
			if got := e.Source(); got != before {
				t.Fatalf("rejected transaction changed source: %q", got)
			}
		})
	}
}
