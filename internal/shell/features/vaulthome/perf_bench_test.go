package vaulthome

import (
	"fmt"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
)

// The stress harness for the collection home: a page of note cards like the
// "All notes" overview, scrolled and resized frame by frame. It measures what
// a frame costs, not what a still page costs, and it keeps the numbers of a
// regression visible as a test.
//
// A frame is reported twice: as the wall time it took, which is what a user
// feels, and as the CPU time the process spent on it, which is what the page
// costs: the wall time of a loaded machine says more about the machine than
// about the page. The CPU time counts the software rendering the tester does
// in place of the window's GPU as well, so it is an upper bound of the work a
// window's frame does on the main thread.

// singleCore runs a benchmark on one CPU. The tester's software renderer
// splits its work over cores when it can, and then a frame's CPU time
// depends on how many it gets; on one core the time is the work itself, and
// it repeats.
func singleCore(b *testing.B) {
	b.Helper()
	prev := runtime.GOMAXPROCS(1)
	b.Cleanup(func() { runtime.GOMAXPROCS(prev) })
}

// perfDocSources builds the note bodies of the harness: headings, paragraphs,
// lists, a code block and a table, at the size real notes reach.
func perfDocSources(n int) []string {
	paragraphs := []string{
		"The collection view keeps every note as a sheet of paper, and the sheet shows the note itself rather than a summary someone wrote about it. A reader recognizes a page by its shape, its first lines and the way its paragraphs fall.",
		"A preview is only useful while it stays cheap enough to scroll. Each card parses its note once, keeps the parsed document across frames, and draws only what the paper can show, so a long note costs no more than a short one on screen.",
		"Typography carries most of the resemblance: a title a little larger than the body, quiet margins, and a body size small enough that ten lines of prose still read as ten lines of prose rather than as a texture.",
		"Lists in a preview keep their rhythm without showing a bullet the size of the body text, and code blocks keep their monospaced shape, clipped at the same fade every other block meets at the foot of the card.",
		"Images sit inside the preview at a size that never pushes the following paragraph out of the card, and a missing image leaves a quiet placeholder rather than a broken frame.",
	}
	var out []string
	for i := 0; i < n; i++ {
		var b strings.Builder
		fmt.Fprintf(&b, "# Note %d\n\n", i+1)
		b.WriteString(paragraphs[(i*3)%len(paragraphs)])
		b.WriteString("\n\n")
		fmt.Fprintf(&b, "## Notes on note %d\n\n", i+1)
		b.WriteString(paragraphs[(i*2+1)%len(paragraphs)])
		b.WriteString("\n\n- one detail worth keeping\n- another detail, a little longer than the first\n- a third\n\n")
		b.WriteString(paragraphs[(i+4)%len(paragraphs)])
		b.WriteString("\n\n```go\nfunc preview() string {\n\treturn \"clipped at the foot\"\n}\n```\n\n")
		b.WriteString("| key | value |\n| --- | --- |\n| paper | warm |\n| border | one |\n\n")
		b.WriteString(paragraphs[(i+2)%len(paragraphs)])
		b.WriteString("\n\n")
		b.WriteString(paragraphs[(i+1)%len(paragraphs)])
		b.WriteString("\n")
		// Every fourth note runs long, as the notes a vault accumulates do:
		// the card shows its opening, never the whole page.
		if i%4 == 0 {
			for j := 0; j < 24; j++ {
				b.WriteString("\n")
				b.WriteString(paragraphs[(i+j)%len(paragraphs)])
				b.WriteString("\n")
			}
		}
		out = append(out, b.String())
	}
	return out
}

// perfCards is the harness's card set: parsed once, as the application keeps
// them across frames.
func perfCards(n int) []Card {
	sources := perfDocSources(n)
	cards := make([]Card, 0, n)
	for i, src := range sources {
		cards = append(cards, Card{
			Path:  fmt.Sprintf("notes/note-%02d.md", i),
			Title: fmt.Sprintf("Note %d", i+1),
			Doc:   markdownui.Parse(src),
			Meta:  "Projects/Atlas",
		})
	}
	return cards
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// perfPage is one frame of the stress: the collection home at a size, with
// its scroll and grid state kept between frames.
type perfPage struct {
	tester *ui.Tester
	model  ViewModel
	scroll ui.ScrollState
	grid   GridState
	width  int
	height int
}

func newPerfPage(w, h, cards int) *perfPage {
	p := &perfPage{width: w, height: h}
	p.model = ViewModel{
		Title: "All notes", CountLabel: fmt.Sprintf("%d notes", cards),
		Mode: Grid, Cards: perfCards(cards),
		Scroll: &p.scroll, Grid: &p.grid,
		ScrollEdge: true,
	}
	p.tester = ui.NewTester(func() {
		Render(p.model, nil)
	}, w, h)
	return p
}

// sample is one frame's cost, in milliseconds.
type sample struct {
	wall, cpu float64
}

// measure renders one frame and returns what it cost.
func (p *perfPage) measure(frame func()) sample {
	c0, w0 := cpuSeconds(), time.Now()
	frame()
	return sample{wall: float64(time.Since(w0)) / 1e6, cpu: (cpuSeconds() - c0) * 1e3}
}

// frame renders one frame of the same page.
func (p *perfPage) frame() sample { return p.measure(p.tester.Frame) }

// settle renders the page at rest: the header fade, the cards' first places
// and the text and image caches are warmed before any number is taken.
func (p *perfPage) settle() {
	for i := 0; i < 10; i++ {
		p.tester.Advance(16 * time.Millisecond)
		p.tester.Frame()
	}
}

// scrollBy moves the overview as a wheel or a trackpad would, by dy DIPs.
func (p *perfPage) scrollBy(dy float32) {
	p.scroll.Y = min(max(p.scroll.Y+dy, 0), p.scroll.MaxY)
}

func percentile(samples []float64, q float64) float64 {
	if len(samples) == 0 {
		return 0
	}
	i := int(float64(len(samples)-1) * q)
	return samples[i]
}

func sorted(samples []float64) []float64 {
	out := append([]float64(nil), samples...)
	sort.Float64s(out)
	return out
}

// reportFrameStats logs a run and reports its CPU time: the median, the 95th
// percentile and the slowest frame.
func reportFrameStats(b *testing.B, runs []sample) {
	b.Helper()
	if len(runs) == 0 {
		return
	}
	wall, cpu := make([]float64, len(runs)), make([]float64, len(runs))
	for i, r := range runs {
		wall[i], cpu[i] = r.wall, r.cpu
	}
	wall, cpu = sorted(wall), sorted(cpu)
	b.Logf("frames=%d wall p50=%.2fms p95=%.2fms max=%.2fms | cpu p50=%.2fms p95=%.2fms max=%.2fms",
		len(runs),
		percentile(wall, 0.50), percentile(wall, 0.95), wall[len(wall)-1],
		percentile(cpu, 0.50), percentile(cpu, 0.95), cpu[len(cpu)-1])
	b.ReportMetric(percentile(cpu, 0.50), "ms/frame-p50")
	b.ReportMetric(percentile(cpu, 0.95), "ms/frame-p95")
	b.ReportMetric(cpu[len(cpu)-1], "ms/frame-max")
}

// scrollFrames scrolls the page for n frames, down to the foot and back to the
// top, so every card enters and leaves the window within the run. The step
// heads down first; at a bound it turns — the old signs had the page clamped
// at the top forever, and every "scroll" bench measured a still page.
func (p *perfPage) scrollFrames(n int) []sample {
	runs := make([]sample, 0, n)
	step := float32(26)
	for i := 0; i < n; i++ {
		if p.scroll.Y >= p.scroll.MaxY-0.5 {
			step = -26
		}
		if p.scroll.Y <= 0.5 {
			step = 26
		}
		p.scrollBy(step)
		runs = append(runs, p.frame())
	}
	return runs
}

const (
	perfSmallW, perfSmallH = 900, 680
	perfLargeW, perfLargeH = 1600, 1000
	perfCardCount          = 30
)

// BenchmarkHomeScroll is the steady scroll of the All-notes page.
func BenchmarkHomeScroll(b *testing.B) {
	for _, size := range []struct {
		name string
		w, h int
	}{{"900x680", perfSmallW, perfSmallH}, {"1600x1000", perfLargeW, perfLargeH}} {
		b.Run(size.name, func(b *testing.B) {
			singleCore(b)
			p := newPerfPage(size.w, size.h, perfCardCount)
			p.settle()
			b.ResetTimer()
			runs := p.scrollFrames(b.N)
			b.StopTimer()
			reportFrameStats(b, runs)
		})
	}
}

// BenchmarkHomeScrollMany scrolls a collection of 120 notes: the cost a page
// that builds every card carries even though only a handful show.
func BenchmarkHomeScrollMany(b *testing.B) {
	singleCore(b)
	p := newPerfPage(perfSmallW, perfSmallH, 120)
	p.settle()
	b.ResetTimer()
	runs := p.scrollFrames(b.N)
	b.StopTimer()
	reportFrameStats(b, runs)
}

// BenchmarkHomeResize animates the window width while the cards reflow: the
// grid changes its column count twice on the way out and twice on the way
// back, and the cards slide to their new places throughout. Each sample is
// the frame Advance renders at the next refresh, the one the cards' After
// asked for.
func BenchmarkHomeResize(b *testing.B) {
	singleCore(b)
	p := newPerfPage(perfSmallW, perfSmallH, perfCardCount)
	p.settle()
	b.ResetTimer()
	runs := make([]sample, 0, b.N)
	for i := 0; i < b.N; i++ {
		// A triangle over 120 frames: 900 -> 1400 -> 900.
		phase := float64(i%120) / 120
		var k float64
		if phase < 0.5 {
			k = phase * 2
		} else {
			k = (1 - phase) * 2
		}
		w := int(float64(perfSmallW) + k*float64(1400-perfSmallW))
		p.tester.SetSize(w, perfSmallH)
		runs = append(runs, p.measure(func() { p.tester.Advance(16 * time.Millisecond) }))
	}
	b.StopTimer()
	reportFrameStats(b, runs)
}

// BenchmarkCardPreviewShaping measures one card's preview alone: the page
// holds a single card whose width changes every frame, so the note's text is
// laid out anew each frame, as it is while a window is resized. The
// title-only card, whose preview draws no text, is the floor the difference
// is read against.
func BenchmarkCardPreviewShaping(b *testing.B) {
	singleCore(b)
	src := perfDocSources(1)[0]
	for _, tc := range []struct {
		name string
		doc  *markdownui.Doc
	}{
		{"note", markdownui.Parse(src)},
		{"title only", nil},
	} {
		b.Run(tc.name, func(b *testing.B) {
			// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
			var scroll ui.ScrollState
			var grid GridState
			model := ViewModel{
				Title: "All notes", Mode: Grid,
				Cards:  []Card{{Path: "notes/one.md", Title: "Note 1", Doc: tc.doc, Meta: "Projects/Atlas"}},
				Scroll: &scroll, Grid: &grid,
			}
			tt := ui.NewTester(func() { Render(model, nil) }, 400, 500)
			for i := 0; i < 5; i++ {
				tt.Advance(16 * time.Millisecond)
				tt.Frame()
			}
			b.ResetTimer()
			runs := make([]sample, 0, b.N)
			for i := 0; i < b.N; i++ {
				tt.SetSize(380+i%40, 500)
				runs = append(runs, sample{})
				c0, w0 := cpuSeconds(), time.Now()
				tt.Frame()
				runs[len(runs)-1] = sample{wall: float64(time.Since(w0)) / 1e6, cpu: (cpuSeconds() - c0) * 1e3}
			}
			b.StopTimer()
			reportFrameStats(b, runs)
		})
	}
}

// BenchmarkHomeList is the compact list of the same collection, for a frame
// cost that does not start with the cards' shadows and previews.
func BenchmarkHomeList(b *testing.B) {
	singleCore(b)
	p := newPerfPage(perfSmallW, perfSmallH, perfCardCount)
	p.model.Mode = List
	p.settle()
	b.ResetTimer()
	runs := p.scrollFrames(b.N)
	b.StopTimer()
	reportFrameStats(b, runs)
}

// BenchmarkHomeLayoutLargeNoteCount is the overview at the sizes a real vault
// reaches. The frame a scroll draws must cost the same at ten thousand notes
// as at two hundred: the masonry is cached, the band is laid out from a
// checkpoint, and only the cards the window shows are built. It also reports
// the first layout, which is placed a slice a frame, and its allocations.
func BenchmarkHomeLayoutLargeNoteCount(b *testing.B) {
	for _, n := range []int{200, 2000, 10000} {
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			singleCore(b)
			p := newPerfPage(perfSmallW, perfSmallH, n)
			// The tester's construction drew the unmeasured-width frame;
			// these are the measured layout's slices.
			frames, start := 0, time.Now()
			for !p.grid.layout.done {
				p.tester.Frame()
				frames++
				if frames > 1000 {
					b.Fatal("the first layout never finished")
				}
			}
			firstMs := float64(time.Since(start).Microseconds()) / 1e3
			p.settle()
			b.ResetTimer()
			runs := p.scrollFrames(b.N)
			b.StopTimer()
			reportFrameStats(b, runs)

			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			const nframes = 20
			for i := 0; i < nframes; i++ {
				p.scrollBy(24)
				p.frame()
			}
			runtime.ReadMemStats(&after)
			b.ReportMetric(float64(after.Mallocs-before.Mallocs)/nframes, "allocs/frame")
			b.ReportMetric(float64(after.TotalAlloc-before.TotalAlloc)/nframes/1e3, "kB/frame")
			b.ReportMetric(float64(frames), "frames/first-layout")
			b.ReportMetric(firstMs, "ms/first-layout")
		})
	}
}
