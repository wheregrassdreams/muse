package tableui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/floattoolbar"
)

// TestHandleExitForDecidesFromTheRestingState is the rule in one table: the
// transition is chosen from where the pointer came to rest, not from the
// animation that happened to be running. A handle only shrinks into a bar the
// resting position still shows; otherwise it vanishes in one step.
func TestHandleExitForDecidesFromTheRestingState(t *testing.T) {
	cases := []struct {
		name       string
		restingHit bool
		expanded   bool
		want       handleExit
	}{
		{"leaves towards its bar", true, true, handleShrink},
		{"rests on its bar", true, false, handleStay},
		{"leaves towards no bar", false, true, handleVanish},
		{"never opened, no bar", false, false, handleNothing},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := handleExitFor(tc.restingHit, tc.expanded); got != tc.want {
				t.Fatalf("handleExitFor(%v, %v) = %d, want %d", tc.restingHit, tc.expanded, got, tc.want)
			}
		})
	}
}

// TestHandleClockReversesFromTheGrowthItReached: turning back mid-transition
// starts from where the mark is, so re-entering a shrinking handle grows it
// from its current size rather than snapping it shut and reopening.
func TestHandleClockReversesFromTheGrowthItReached(t *testing.T) {
	var clock HandleClock
	const key = "row"
	start := time.Unix(0, 0)
	clock.Phase(key, HandleExpanded, start)
	mid := start.Add(handleOpen / 2)
	grown := clock.Growth(key, mid)
	if grown <= 0 || grown >= 1 {
		t.Fatalf("growth halfway open = %v, want between 0 and 1", grown)
	}

	since, from := clock.Phase(key, HandleRest, mid)
	if !since.Equal(mid) || from != grown {
		t.Fatalf("reversal started at %v from %v, want %v from %v", since, from, mid, grown)
	}
	if got := clock.Growth(key, mid); got != from {
		t.Fatalf("growth the instant after reversing = %v, want the %v it had", got, from)
	}

	turnedAt := mid.Add(handleClose / 2)
	turned := clock.Growth(key, turnedAt)
	if turned <= 0 || turned >= from {
		t.Fatalf("growth halfway back = %v, want between 0 and %v", turned, from)
	}
	if _, again := clock.Phase(key, HandleExpanded, turnedAt); again != turned {
		t.Fatalf("re-entering mid-shrink starts from %v, want the %v on screen", again, turned)
	}
}

// clockHost keeps the real HandleClock so a frame strip can watch the
// animation the editor would run, with the tester's clock in place of
// Context.Now.
type clockHost struct {
	frame Frame
	clock HandleClock
	key   string
	// grow and target are the row handle's state in the last built frame.
	grow   float32
	target HandleTarget
}

func (h *clockHost) Frame() Frame                                      { return h.frame }
func (h *clockHost) Dispatch(Action) (Result, error)                   { return Result{}, nil }
func (h *clockHost) EdgeAction(Action) (Result, error)                 { return Result{}, nil }
func (*clockHost) Focus()                                              {}
func (*clockHost) MenuInput(int, ui.Rect, ui.Rect, ui.InputEvent) bool { return false }

func (h *clockHost) HandleGrowth(key string, now time.Time) float32 {
	return h.clock.Growth(key, now)
}

func (h *clockHost) HandlePhase(key string, target HandleTarget, now time.Time) (time.Time, float32) {
	if key == h.key {
		h.target = target
	}
	return h.clock.Phase(key, target, now)
}

// ToolbarPhase reports the toolbar already where it is going: the clock tests
// below are about the handles.
func (*clockHost) ToolbarPhase(string, ui.Rect, bool, floattoolbar.Model, time.Time, bool) (ui.Rect, float32, bool) {
	return ui.Rect{}, 0, false
}

// ToolbarBar is nothing here either.
func (*clockHost) ToolbarBar() floattoolbar.Model { return floattoolbar.Model{} }

// InsertMark stands no pair here, and ClearInsertMark spends none: the
// clock tests are about the handles.
func (*clockHost) InsertMark(int) (tablemodel.Axis, int, bool) { return 0, 0, false }
func (*clockHost) ClearInsertMark()                            {}

// handleFrameStrip is the area a row handle lives in, in window DIPs: the
// plate (135,148)-(145,172) with page around it to read the change. The
// boundary dots now stand on the same edge, at the row's top and bottom
// boundaries (y≈140 and y≈180), so the strip keeps to the band between them
// and measures only the handle's own mark.
var handleFrameStrip = image.Rect(116, 145, 164, 175)

// TestLeavingToTheBarShrinksAndLeavingToNoBarVanishes is the two frame strips
// side by side in assertions: the same handle, the same first frame expanded,
// then two resting positions. Towards its bar the mark keeps shrinking and
// stays visible; towards no bar it is already gone on the leaving frame, with
// no shrink sample in between.
func TestLeavingToTheBarShrinksAndLeavingToNoBarVanishes(t *testing.T) {
	withBar := sampleHandleLeave(t, "keeps-bar", 220, 160, previewPoint(220, 160))
	if got := withBar[0]; got < 22 {
		t.Fatalf("the expanded frame shows %d DIP of mark, want the plate", got)
	}
	for i, span := range withBar[1:] {
		if span == 0 {
			t.Fatalf("frame %d towards the bar has no mark at all: %v", i+1, withBar)
		}
		if i > 0 && span > withBar[i] {
			t.Fatalf("the mark grew on its way back to the bar: %v", withBar)
		}
	}
	if last := withBar[len(withBar)-1]; last < 16 || last > 21 {
		t.Fatalf("the mark settled at %d DIP, want the bar's 18-19: %v", last, withBar)
	}

	// The two ways out of the block read the same at this point: a scroll
	// region's pointer and a window's leave both arrive as a pointer outside
	// the bar's trigger area with the handle not under it.
	for _, tc := range []struct {
		name string
		x, y float32
		at   ui.Point
	}{
		{"no-bar", 700, 380, previewPoint(700, 380)},
		{"window", -20, -20, ui.Point{X: -1, Y: -1}},
	} {
		spans := sampleHandleLeave(t, tc.name, tc.x, tc.y, tc.at)
		if got := spans[0]; got < 22 {
			t.Fatalf("%s: the expanded frame before vanishing shows %d DIP of mark, want the plate", tc.name, got)
		}
		for i, span := range spans[1:] {
			if span != 0 {
				t.Fatalf("%s: frame %d towards no bar still shows %d DIP of mark: %v", tc.name, i+1, span, spans)
			}
		}
	}
}

// sampleHandleLeave expands a row handle, leaves it towards (x, y), and
// captures one frame every 40 ms. The strip is written under
// TABLE_HANDLE_SHOTS when it is set.
func sampleHandleLeave(t *testing.T, name string, x, y float32, at ui.Point) []int {
	t.Helper()
	theme := ui.LightTheme()
	host := &clockHost{frame: previewFrame(nil)}
	host.key = handlePhaseKey(host.frame.ScopeID, 3, tablemodel.Rows, 0)
	component := New(host)
	pointer := previewPoint(140, 160)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, theme).Fill().Background(theme.Background).Children(func() {
			component.SelectionHandles(c, previewViewport, pointer, host.frame, 16, theme.Accent, false)
			host.grow = host.clock.Growth(host.key, c.Now())
		})
	}, 900, 400)
	tt.SetScale(2)

	// Take the handle to its plate first.
	tt.Move(140, 160)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	if host.grow != 1 {
		t.Fatalf("the handle did not reach its plate: grow = %v", host.grow)
	}

	frames := []*image.RGBA{cropFrame(tt.Image(), scaledRect(handleFrameStrip, 2))}
	spans := []int{blueSpan(tt.Image(), 140, 146, 174)}
	log := fmt.Sprintf("%-9s target=%s grow=%.2f mark=%d DIP", "expanded", targetName(host.target), host.grow, spans[0])

	// Leave: the frame that chooses the transition, then five samples.
	tt.Move(x, y)
	pointer = at
	tt.Frame()
	record := func(label string) {
		img := tt.Image()
		frames = append(frames, cropFrame(img, scaledRect(handleFrameStrip, 2)))
		span := blueSpan(img, 140, 146, 174)
		spans = append(spans, span)
		log += "\n" + fmt.Sprintf("%-9s target=%s grow=%.2f mark=%d DIP", label, targetName(host.target), host.grow, span)
	}
	record("leaves")
	for i := 1; i <= 5; i++ {
		tt.Advance(40 * time.Millisecond)
		record(fmt.Sprintf("+%dms", 40*i))
	}
	t.Logf("\n%s", log)

	if dir := os.Getenv("TABLE_HANDLE_SHOTS"); dir != "" {
		writeStrip(t, filepath.Join(dir, name+"-strip.png"), frames)
		for i, f := range frames {
			writePNG(t, filepath.Join(dir, fmt.Sprintf("%s-%02d.png", name, i)), f)
		}
	}
	return spans
}

// previewPoint turns a window point into the editor-canvas point the chrome
// reads, with no scroll.
func previewPoint(x, y float32) ui.Point {
	return ui.Point{X: x - previewViewport.X, Y: y - previewViewport.Y}
}

// scaledRect scales a 1x window rectangle into the tester's device pixels.
func scaledRect(r image.Rectangle, scale int) image.Rectangle {
	return image.Rect(r.Min.X*scale, r.Min.Y*scale, r.Max.X*scale, r.Max.Y*scale)
}

// cropFrame copies one window area out of a rendered frame.
func cropFrame(img *image.RGBA, r image.Rectangle) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Bounds(), img, r.Min, draw.Src)
	return out
}

// blueSpan is the vertical run of accent ink at x: the handle's height as it
// shrinks from the 24 DIP plate to the 18 DIP bar, and zero once it is gone.
// It reads the half-strength bar as well as the full plate.
func blueSpan(img *image.RGBA, x, y0, y1 int) int {
	first, last := -1, -1
	for y := y0; y <= y1; y++ {
		c := img.RGBAAt(x*2, y*2)
		if int(c.B)-int(c.R) > 40 && c.B > 200 {
			if first < 0 {
				first = y
			}
			last = y
		}
	}
	if first < 0 {
		return 0
	}
	return last - first + 1
}

func targetName(target HandleTarget) string {
	switch target {
	case HandleExpanded:
		return "expanded"
	case HandleRest:
		return "rest"
	default:
		return "hidden"
	}
}

// writeStrip lays the sampled frames out left to right with a gap, so one
// look shows the whole transition.
func writeStrip(t *testing.T, path string, frames []*image.RGBA) {
	t.Helper()
	const gap = 8
	w, h := gap, 0
	for _, f := range frames {
		w += f.Bounds().Dx() + gap
		h = max(h, f.Bounds().Dy())
	}
	strip := image.NewRGBA(image.Rect(0, 0, w, h+2*gap))
	draw.Draw(strip, strip.Bounds(), &image.Uniform{C: color.RGBA{R: 232, G: 232, B: 232, A: 255}}, image.Point{}, draw.Src)
	x := gap
	for _, f := range frames {
		draw.Draw(strip, image.Rect(x, gap, x+f.Bounds().Dx(), gap+f.Bounds().Dy()), f, image.Point{}, draw.Src)
		x += f.Bounds().Dx() + gap
	}
	writePNG(t, path, strip)
}

func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
