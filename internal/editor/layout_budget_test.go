//go:build darwin || linux

package editor

import (
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/editor/textlayout"
)

// shapedTexts records the paragraphs one frame shaped. A paragraph shaped in
// two frames is a paragraph laid out twice: the thing the band exists to stop.
type shapedTexts map[string]bool

func observeShapedTexts() (*shapedTexts, func()) {
	seen := shapedTexts{}
	textlayout.ShapeObserver = func(spans []ui.Span, shape ui.TextShape) {
		var b strings.Builder
		for _, sp := range spans {
			b.WriteString(sp.Text)
		}
		b.WriteString("|")
		b.WriteString(itoa(int(shape.Width)))
		if shape.Justify {
			b.WriteString("|justify")
		}
		seen[b.String()] = true
	}
	return &seen, func() { textlayout.ShapeObserver = nil }
}

func (s *shapedTexts) reset() {
	for k := range *s {
		delete(*s, k)
	}
}

// TestExactNoteScrollNeverShapes checks the ordinary case: a note that fits
// the exact-layout budget keeps exact positions, and scrolling it shapes no
// text at all.
func TestExactNoteScrollNeverShapes(t *testing.T) {
	e := New(editorPerfProse(120), Options{FontSize: 16})
	tt := editorPerfTester(e, editorPerfWindow{900, 680})
	tt.Frame()
	if e.virtualLayout() {
		t.Fatalf("a %d-leaf prose note was virtualized", len(e.leaves))
	}
	shaped, stop := observeShapedTexts()
	defer stop()
	for i := 0; i < 120; i++ {
		e.scroll.ScrollTo(e.scroll.X(), e.scroll.Y()+16)
		tt.Frame()
	}
	if len(*shaped) != 0 {
		t.Fatalf("scrolling an exact note shaped %d texts", len(*shaped))
	}
}

// TestVirtualScrollNeverReshapesLaidOutText scrolls a large note through
// several shaped bands and fails if a paragraph shaped in one frame is shaped
// again in a later one. Newly exposed text may shape; already visited text
// may not.
func TestVirtualScrollNeverReshapesLaidOutText(t *testing.T) {
	e := New(editorPerfProse(1200), Options{FontSize: 16})
	tt := editorPerfTester(e, editorPerfWindow{900, 680})
	tt.Frame()
	if !e.virtualLayout() {
		t.Fatalf("a %d-leaf note was laid out exactly", len(e.leaves))
	}
	shaped, stop := observeShapedTexts()
	defer stop()
	laidOut := shapedTexts{}
	for frame := 0; frame < 400; frame++ {
		e.scroll.ScrollTo(e.scroll.X(), e.scroll.Y()+16)
		shaped.reset()
		tt.Frame()
		for text := range *shaped {
			if laidOut[text] {
				t.Fatalf("frame %d reshaped text laid out by an earlier frame: %.40q", frame, text)
			}
			laidOut[text] = true
		}
	}
	if len(laidOut) == 0 {
		t.Fatal("the scroll never shaped the newly exposed band")
	}
}

// TestResizeCachesHeightsAtSameWidth checks that a width change is one
// relayout, and that frames at the same width (or a height-only resize) shape
// nothing: the leaf views and their heights survive.
func TestResizeCachesHeightsAtSameWidth(t *testing.T) {
	e := New(editorPerfProse(120), Options{FontSize: 16})
	tt := editorPerfTester(e, editorPerfWindow{900, 680})
	tt.Frame()
	shaped, stop := observeShapedTexts()
	defer stop()

	tt.Resize(900, 680)
	if len(*shaped) != 0 {
		t.Fatalf("a same-width frame shaped %d texts", len(*shaped))
	}
	tt.Resize(900, 900)
	if len(*shaped) != 0 {
		t.Fatalf("a height-only resize shaped %d texts", len(*shaped))
	}

	shaped.reset()
	tt.Resize(700, 680)
	if len(*shaped) == 0 {
		t.Fatal("a column width change shaped nothing")
	}
	// One relayout, not a storm: a paragraph may be shaped by both lanes
	// (a justified attempt and the measure), but not laid out twice.
	perBody := map[string]int{}
	for text := range *shaped {
		perBody[strings.SplitN(text, "|", 2)[0]]++
	}
	for body, n := range perBody {
		if n > 2 {
			t.Fatalf("a width change shaped one paragraph %d times: %.40q", n, body)
		}
	}
	shaped.reset()
	tt.Resize(700, 680)
	if len(*shaped) != 0 {
		t.Fatalf("the frame after a width change shaped %d texts", len(*shaped))
	}
	shaped.reset()
	tt.Resize(700, 900)
	if len(*shaped) != 0 {
		t.Fatalf("a height-only resize at a new width shaped %d texts", len(*shaped))
	}
}

// TestLayoutFirstPaintBudget is the timing gate: 129 parser leaves (64 prose
// paragraphs and their blank lines) within 15 ms of CPU time, 513 leaves
// within 40 ms, and 513 leaves must stay virtual.
//
// It is a timing test on a shared machine, so it runs when asked for:
//
//	TARN_PERF=1 go test ./nativeui/workbench/features/editor -run TestLayoutFirstPaintBudget -v
func TestLayoutFirstPaintBudget(t *testing.T) {
	if os.Getenv("TARN_PERF") == "" && os.Getenv("CI") == "" {
		t.Skip("a timing gate: run it with TARN_PERF=1")
	}
	editorPerfWarm()
	for _, tc := range []struct {
		name   string
		paras  int
		budget time.Duration
	}{
		{"129leaves", 64, 15 * time.Millisecond},
		{"513leaves", 256, 40 * time.Millisecond},
	} {
		src := editorPerfProse(tc.paras)
		var best time.Duration
		for round := 0; round < 3; round++ {
			samples := make([]time.Duration, 0, 7)
			for i := 0; i < 7; i++ {
				c0, _ := cpuTime()
				e := New(src, Options{FontSize: 16})
				editorPerfTester(e, editorPerfWindow{900, 680})
				c1, _ := cpuTime()
				samples = append(samples, c1-c0)
				if tc.paras == 256 && !e.virtualLayout() {
					t.Fatalf("%d leaves were laid out exactly", len(e.leaves))
				}
			}
			sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
			median := samples[len(samples)/2]
			if round == 0 || median < best {
				best = median
			}
		}
		if best > tc.budget {
			t.Fatalf("%s first paint took %v of CPU time, budget %v", tc.name, best, tc.budget)
		}
		t.Logf("%s first paint %v of CPU time, budget %v", tc.name, best, tc.budget)
	}
}

// TestSixScreenNoteStaysExact scrolls a six-screen note and checks that every
// leaf keeps the y it had: an exact layout cannot shift under the viewport,
// and no text is shaped again on the way.
func TestSixScreenNoteStaysExact(t *testing.T) {
	e := New(editorPerfProse(60), Options{FontSize: 16})
	tt := editorPerfTester(e, editorPerfWindow{900, 680})
	tt.Frame()
	if e.virtualLayout() {
		t.Fatalf("a six-screen note of %d leaves was virtualized", len(e.leaves))
	}
	if screens := e.docH / e.viewH; screens < 5 {
		t.Fatalf("fixture is only %.1f screens tall", screens)
	}
	before := make([]float32, len(e.leaves))
	for i, l := range e.leaves {
		before[i] = l.y
		if l.kind != kBlank && l.view == nil {
			t.Fatalf("leaf %d at y=%.1f was not laid out exactly", i, l.y)
		}
	}
	docH := e.docH
	shaped, stop := observeShapedTexts()
	defer stop()
	for i := 0; i < 120; i++ {
		e.scroll.ScrollTo(e.scroll.X(), e.scroll.Y()+16)
		tt.Frame()
	}
	for i, l := range e.leaves {
		if l.y != before[i] {
			t.Fatalf("leaf %d moved from y=%.2f to %.2f while scrolling", i, before[i], l.y)
		}
	}
	if e.docH != docH {
		t.Fatalf("document height changed from %.2f to %.2f while scrolling", docH, e.docH)
	}
	if len(*shaped) != 0 {
		t.Fatalf("scrolling the six-screen note shaped %d texts", len(*shaped))
	}
}
