package tabs

import (
	"image/color"
	"testing"
	"time"

	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---- Fake clock and harness ----

// fakeClock is the host's clock in tests. The harness advances it with the
// tester's own clock, so a timer due in 700 ms and a state deadline 700 ms
// away meet on the same frame.
type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func (c *fakeClock) step(d time.Duration) { c.t = c.t.Add(d) }

// harness is one window running one card.
type harness struct {
	t     *testing.T
	clock *fakeClock
	card  *PeekController
	tt    *ui.Tester
}

func newHarness(t *testing.T, ports Ports) *harness {
	t.Helper()
	h := &harness{t: t, clock: &fakeClock{t: time.Unix(1_700_000_000, 0)}}
	h.card = NewPeekController(PeekOptions{Ports: ports, Now: h.clock.now})
	h.tt = ui.NewTester(func() { h.card.Render() }, 640, 400)
	return h
}

// frame advances both clocks by one tester frame and builds.
func (h *harness) frame() {
	h.t.Helper()
	h.clock.step(16 * time.Millisecond)
	h.tt.Frame()
}

// advance lets d pass for both clocks, then builds one frame at the new time.
// The tester's Advance runs its own frames on the way; the catch-up frame is
// what makes the card see the same instant the tester does.
func (h *harness) advance(d time.Duration) {
	h.t.Helper()
	h.tt.Advance(d)
	h.clock.step(d + 16*time.Millisecond)
	// The tester's frames on the way ran with the clock still behind; ask for
	// one build at the instant both clocks share.
	h.card.Refresh()
	h.frame()
}

func (h *harness) hover(hover Hover) {
	h.t.Helper()
	h.card.SetHover(hover)
	h.frame()
}

func (h *harness) hide() {
	h.t.Helper()
	h.card.SetHover(Hover{})
	h.frame()
}

// ---- Fake pages ----

// fakeSource is one page behind a port. Draw fills the canvas with fill, so a
// pixel test can tell a captured page from the mat.
type fakeSource struct {
	revision string
	scroll   float32
	column   float32
	fill     color.RGBA
	draws    int
	lastAt   float32
}

func (f *fakeSource) source() Source {
	return Source{
		Revision: f.revision,
		Scroll:   f.scroll,
		Column:   f.column,
		Draw: func(p *ui.Painter, _ *ui.Theme, scroll, column float32, canvas *ui.Canvas) bool {
			f.draws++
			f.lastAt = scroll
			w, h := canvas.Size()
			canvas.Draw(p, func(cp *ui.Painter) {
				cp.Fill(ui.Rect{W: float32(w), H: float32(h)}, sty.RGBA(f.fill.R, f.fill.G, f.fill.B, 1), 0)
			})
			return true
		},
	}
}

func testHover(tabID, path string, x, y, w, h float32) Hover {
	return Hover{TabID: tabID, Title: tabID, Path: path, Valid: true,
		Rect: ui.Rect{X: x, Y: y, W: w, H: h}}
}

// ---- Direct rendering fixture ----

// solidCanvas paints a canvas of one colour in a frame of its own, the way a
// page's DrawPreview leaves one.
func solidCanvas(w, h int, fill color.RGBA) *ui.Canvas {
	cv := ui.NewCanvas(w, h)
	tt := ui.NewTester(func() {
		ui.Box().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			cv.Draw(p, func(cp *ui.Painter) {
				cp.Fill(ui.Rect{W: float32(w), H: float32(h)}, sty.RGBA(fill.R, fill.G, fill.B, 1), 0)
			})
		})
	}, float32(w), float32(h))
	tt.Frame()
	return cv
}

func sampleFor(w, h int, fill color.RGBA) MainSample {
	return MainSample{
		Canvas:   solidCanvas(w, h, fill),
		TabID:    "alpha",
		Path:     "alpha.md",
		Revision: "r1",
		Width:    float32(w),
		Height:   float32(h),
		Column:   700,
		Scale:    1,
	}
}

var (
	testMat   = color.RGBA{11, 11, 12, 255}
	testPaper = color.RGBA{251, 251, 251, 255}
	testInk   = color.RGBA{51, 102, 153, 255}
)

func cardImage(t *testing.T, vm PeekViewModel, w, h int) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func() {
		ui.Box().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			RenderPeek(vm)
		})
	}, float32(w), float32(h))
	tt.Frame()
	return tt
}
