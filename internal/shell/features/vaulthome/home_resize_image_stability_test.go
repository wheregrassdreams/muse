package vaulthome

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"github.com/wheregrassdreams/tarn/internal/ui/preview/peek"
	"github.com/wheregrassdreams/tarn/markdown/images"
	"github.com/wheregrassdreams/tarn/platform"
)

// homeResizePaneInset is what a window spends before the overview page gets
// its width: the sidebar and the page's own 24-DIP margins either side. At a
// 1512-DIP window the grid is handed 1200 and its band draws 186-DIP cards; at
// 1200 it is handed 888 and draws 209-DIP ones. That is the measured band the
// card family's one decode width has to cover.
const homeResizePaneInset = float32(264 + 48)

// homeResizeFills are the four notes' solid picture colours, one per card so a
// frame can tell which card still holds its picture.
var homeResizeFills = []color.RGBA{
	{R: 255, G: 20, B: 20, A: 255},
	{R: 20, G: 220, B: 20, A: 255},
	{R: 20, G: 20, B: 255, A: 255},
	{R: 255, G: 140, B: 10, A: 255},
}

// homeResizePNG writes one solid picture a test can find in the frame, so the
// ink a card paints can be counted exactly.
func homeResizePNG(t *testing.T, dir string, i int, fill color.RGBA) {
	t.Helper()
	const w, h = 400, 300
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, fill)
		}
	}
	f, err := os.Create(filepath.Join(dir, fmt.Sprintf("card-%d.png", i)))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// homeResizeInk counts the frames' picture pixels: exact colour, sampled every
// other pixel. A card that has no bitmap draws a skeleton or the paper, so its
// ink drops out; the sample is only ever compared with itself.
func homeResizeInk(img *image.RGBA) int {
	n := 0
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y += 2 {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x += 2 {
			c := img.RGBAAt(x, y)
			if c.A != 255 {
				continue
			}
			for _, f := range homeResizeFills {
				if c.R == f.R && c.G == f.G && c.B == f.B {
					n++
					break
				}
			}
		}
	}
	return n
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// homeResizePage is the overview at a window width: the host hands the page the
// pane's width, so the grid lays out against the production geometry and a
// window resize is the reflow a reader drags.
type homeResizePage struct {
	tester *ui.Tester
	model  ViewModel
	scroll ui.ScrollState
	grid   GridState
}

func newHomeResizePage(t *testing.T, dir string, windowW, windowH int, scale float32) *homeResizePage {
	t.Helper()
	files := platform.NewLocalImageFiles()
	cards := make([]Card, len(homeResizeFills))
	for i, fill := range homeResizeFills {
		homeResizePNG(t, dir, i, fill)
		src := fmt.Sprintf("# Note %d\n\n![picture](card-%d.png)\n", i+1, i)
		cards[i] = Card{
			Path:  fmt.Sprintf("note-%d.md", i+1),
			Title: fmt.Sprintf("Note %d", i+1),
			Doc:   markdownui.Parse(src),
			Preview: markdownui.Options{
				BaseDir: dir, AssetRoot: dir, LocalFiles: files,
			},
		}
	}
	imagebitmap.SetDeviceScale(scale)
	p := &homeResizePage{}
	p.model = ViewModel{
		Title: "All notes", Mode: Grid, Cards: cards,
		Scroll: &p.scroll, Grid: &p.grid,
	}
	p.tester = ui.NewTester(func() {
		c := ui.Current()
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		w, _ := c.Size()
		// The app's own layout: pane less the overview page's margins.
		p.model.Width = max(w-homeResizePaneInset, 0)
		Render(p.model, nil)
	}, windowW, windowH)
	p.tester.SetScale(scale)
	return p
}

// settleHomeResize frames until the pictures are decoded and painted, so the
// baseline frame holds the ink later frames must keep.
func settleHomeResize(t *testing.T, p *homeResizePage) *image.RGBA {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	idle := 0
	for {
		p.tester.Frame()
		pending, active := markdownui.ImageDecodeQueueStats()
		if pending == 0 && active == 0 && homeResizeInk(p.tester.Image()) > 0 {
			if idle++; idle >= 2 {
				return p.tester.Image()
			}
		} else {
			idle = 0
		}
		if time.Now().After(deadline) {
			t.Fatalf("the cards' pictures never painted: ink=%d pending=%d active=%d",
				homeResizeInk(p.tester.Image()), pending, active)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// TestHomeResizeKeepsCardImages is the overview's resize contract: dragging the
// window from 1512 to 1200 reflows the columns (186-DIP cards become 209), and
// the pictures must not be thrown away for it. Card pictures decode for one
// width per card family — the content box of a card at the grid's stretch cap
// (peek.ContentWidthAt, then the shared ladder) — so the reflow's first
// request is the cache key the frames before it already used:
//
//   - every frame keeps at least half the baseline picture ink (no skeleton,
//     no blank card while a decode runs);
//   - the loader's miss counter does not move across the reflow (before the
//     fix it grew by one decode per picture: four here, the diagnosis' eight
//     for its eight pictures);
//   - the cards still show the same parsed documents: a reflow is a layout
//     change, not a reload of the notes.
//
// Both device scales are covered: 192 px at 1x becomes 384 at 2x, the bucket
// above the widest 1x drawn box (see cardImageDecodeWidth).
func TestHomeResizeKeepsCardImages(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		t.Run(fmt.Sprintf("%gx", scale), func(t *testing.T) {
			defer imagebitmap.SetDeviceScale(imagebitmap.DefaultDeviceScale)
			p := newHomeResizePage(t, t.TempDir(), 1512, 900, scale)

			baseline := settleHomeResize(t, p)
			baseInk := homeResizeInk(baseline)
			if baseInk == 0 {
				t.Fatal("the settled cards painted no picture ink")
			}
			docs := make([]*markdownui.Doc, len(p.model.Cards))
			for i := range p.model.Cards {
				docs[i] = p.model.Cards[i].Doc
			}
			_, missesBefore := images.CacheHitStats()
			startW := p.grid.CardWidth()
			decodeW := cardImageDecodeWidth()
			drawnW := float32(peek.ContentWidthAt(startW, peek.GridSurface))
			if float32(decodeW) < drawnW*scale {
				t.Fatalf("a %.1f DIP card draws %.0f px but its family decodes %d", startW, drawnW*scale, decodeW)
			}
			t.Logf("baseline: card %.1f DIP, decode %d px, ink %d, misses %d (+%.1f%% width over the narrowest drawn box)",
				startW, decodeW, baseInk, missesBefore, 100*(float64(decodeW)/(float64(drawnW)*float64(scale))-1))

			// Drag the edge over eight frames: the columns hold their width
			// while the window moves.
			for i := 0; i < 8; i++ {
				w := 1512 - (1512-1200)*(i+1)/8
				p.tester.SetSize(w, 900)
				p.tester.Advance(16 * time.Millisecond)
				p.tester.Frame()
				if ink := homeResizeInk(p.tester.Image()); ink < baseInk/2 {
					t.Fatalf("drag frame %d at %d DIP: picture ink %d, below half the baseline %d",
						i, w, ink, baseInk)
				}
			}
			if got := p.grid.CardWidth(); abs32(got-startW) > 0.5 {
				t.Fatalf("the grid reflowed mid-drag: card %.1f, was %.1f", got, startW)
			}
			if _, misses := images.CacheHitStats(); misses != missesBefore {
				t.Fatalf("the drag decoded %d pictures, want none", misses-missesBefore)
			}

			// Past the loader's settle window, as the grid's own 200 ms
			// settle already is, so a width change would be a fresh decode.
			time.Sleep(180 * time.Millisecond)
			p.tester.Advance(240 * time.Millisecond)
			p.tester.Frame()
			settledW := p.grid.CardWidth()
			if settledW <= startW+10 {
				t.Fatalf("the grid did not reflow: card %.1f, was %.1f", settledW, startW)
			}
			if ink := homeResizeInk(p.tester.Image()); ink < baseInk/2 {
				t.Fatalf("the reflow frame: picture ink %d, below half the baseline %d", ink, baseInk)
			}
			// Let any decode a width change would have started land, then
			// read the loader's counters: the pictures must have been reused.
			time.Sleep(200 * time.Millisecond)
			for i := 0; i < 3; i++ {
				p.tester.Frame()
			}
			afterInk := homeResizeInk(p.tester.Image())
			if afterInk < baseInk/2 {
				t.Fatalf("after the reflow settled: picture ink %d, below half the baseline %d", afterInk, baseInk)
			}
			if _, misses := images.CacheHitStats(); misses != missesBefore {
				t.Fatalf("the reflow decoded %d pictures (missing %d before, %d after); a column change must reuse the family's decode",
					misses-missesBefore, missesBefore, misses)
			}
			for i := range docs {
				if p.model.Cards[i].Doc != docs[i] {
					t.Fatalf("card %d's document was replaced across the reflow", i)
				}
			}
			wide := float32(peek.ContentWidthAt(settledW, peek.GridSurface))
			overhead := 100 * (float64(decodeW)/(float64(wide)*float64(scale)) - 1)
			t.Logf("reflow: card %.1f DIP, ink %d -> %d, decode %d px (%+.1f%% width over the widest drawn box), misses %d -> 0 new",
				settledW, baseInk, afterInk, decodeW, overhead, missesBefore)
		})
	}
}
