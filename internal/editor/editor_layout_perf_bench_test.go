//go:build darwin || linux

package editor

import (
	"sort"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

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
	return ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { e.View(c).Grow(1) })
	}, win.w, win.h)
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
				e.scroll.Y += 16
				tt.Frame()
			}
			e.scroll.Y = 0
			tt.Frame()
			samples := make([]time.Duration, 0, b.N)
			for i := 0; i < b.N; i++ {
				e.scroll.Y += 16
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
				e.scroll.Y += 16
				tt.Frame()
			}
			e.scroll.Y = 0
			tt.Frame()
			samples := make([]time.Duration, 0, b.N)
			for i := 0; i < b.N; i++ {
				e.scroll.Y += 16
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
			tt.SetSize(700, 680)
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
				tt.SetSize(1400, 680)
			} else {
				tt.SetSize(900, 680)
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
		tt.SetSize(700, 680) // learn the second width once
		tt.SetSize(900, 680)
		samples := make([]time.Duration, 0, b.N)
		for i := 0; i < b.N; i++ {
			c0, _ := cpuTime()
			if i%2 == 0 {
				tt.SetSize(700, 680)
			} else {
				tt.SetSize(900, 680)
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
			tt.SetSize(900, 680)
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
