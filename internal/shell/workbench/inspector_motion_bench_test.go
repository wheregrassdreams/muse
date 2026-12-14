package workbench

// The inspector-motion bench: it steps the sheet open and closed one refresh
// at a time and records, for every frame, where the sheet's leading edge is
// and whether the card composed at all. It is the measurement the flicker was
// judged on, so it reads the same numbers before and after a fix.
//
// Run it with TARN_INSPECTOR_MOTION_DIR set to also write the frames as PNGs
// and a per-frame CSV:
//
//	TARN_INSPECTOR_MOTION_DIR=/tmp/muse-inspector-motion \
//	  go test ./internal/shell/workbench -run TestInspectorMotionFrames -v
//
// ReduceMotion is off here on purpose: the desktop's animation is the subject.
// The feature stand-in draws whenever the sheet composes it, which is the
// contract renderInspector hands a feature (the shell owns the pane's
// lifetime); the properties host's own side of that contract is measured on
// the real window in nativeui.TestInspectorMotionFrames.

import (
	"encoding/csv"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/layout"
	"github.com/wheregrassdreams/tarn/internal/shell/sidebarhost"
	"github.com/wheregrassdreams/tarn/internal/ui/band"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// inspectorPaper is the bench card's own colour, far from the window's, so a
// frame that painted no card is countable rather than a matter of opinion.
var inspectorPaper = s.RGB(212, 74, 196)

// benchFrame is one sampled frame of the sheet's motion.
type benchFrame struct {
	Step     int
	AtMS     float64
	Open     bool
	SheetX   float32 // the sheet's leading edge (DIP)
	CardX    float32 // the card's leading edge (DIP)
	CardSeen bool    // the card composed in this frame
	Ink      int     // card-coloured pixels in the frame
}

// TestInspectorMotionFrames is the measurement bench. It fails when the motion
// stops being one continuous slide of the content: a frame that draws the card
// before the sheet has a width, a frame that drops it while the sheet still
// has one, or an edge that moves backwards.
func TestInspectorMotionFrames(t *testing.T) {
	open := false
	b := newInspectorMotionBench(t, &open, 1400, 900, true)

	b.warmUp()
	openFrames := b.run(t, "open", true, func() { open = true })
	closeFrames := b.run(t, "close", false, func() { open = false })

	wantOpenX := float32(1400) - (layout.DefaultSeam/2 + 340 + appearance.CanvasInset + band.Window().Right)
	checkInspectorSlide(t, "open", openFrames, true, wantOpenX+layout.DefaultSeam/2)
	checkInspectorSlide(t, "close", closeFrames, false, wantOpenX+layout.DefaultSeam/2)
}

// newInspectorMotionBench builds a layout whose inspector is a magenta card of
// the true sheet width, drawn whenever the sheet composes it.
func newInspectorMotionBench(t *testing.T, open *bool, width, height int, tabsOutside bool) *inspectorMotionBench {
	t.Helper()
	b := &inspectorMotionBench{open: open, width: width, height: height}
	b.layout = NewComposer(ComposerPorts{
		Sidebar: testSidebar(true, 248),
		Frame: func() Frame {
			return Frame{
				TabsOutside: tabsOutside,
				Background:  s.RGB(0, 0, 0), InspectorWidth: 340,
			}
		},
		RenderCanvas: func(_ ui.Rect, _ MainSurface) {
			// The editor card's own trailing edge, as the canvas sees it.
			ui.Box().Label("bench-canvas-edge").Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Width(1), s.Height(1))
		},
		RenderInspector: func() {
			ui.Box().Key("bench-inspector-card").Label("bench-inspector-card").
				Style(s.Width(340), s.Height(s.Fill), s.Background(inspectorPaper))
		},
	})
	b.tester = ui.NewTester(b.layout.Render, float32(width), float32(height))
	return b
}

type inspectorMotionBench struct {
	layout  *Composer
	tester  *ui.Tester
	open    *bool
	width   int
	height  int
	elapsed time.Duration
}

// warmUp settles the closed inspector before the first measurement.
func (b *inspectorMotionBench) warmUp() {
	for i := 0; i < 4; i++ {
		b.tester.Frame()
		b.tester.Advance(60 * time.Millisecond)
	}
	b.tester.Frame()
}

// run flips the state and samples the motion at half a refresh, so no rendered
// frame is skipped even when two land in one step.
func (b *inspectorMotionBench) run(t *testing.T, name string, opening bool, flip func()) []benchFrame {
	t.Helper()
	flip()
	// The trailing host owns the inspector's reveal. The flip retargets it;
	// the clock has not moved, so the sheet is still where it was.
	b.layout.SidebarHost().SetOpen(sidebarhost.Trailing, opening)
	b.tester.Frame()
	b.elapsed = 0
	frames := []benchFrame{b.sample(name, 0, opening)}
	for i := 1; i <= 45; i++ {
		b.tester.Advance(8 * time.Millisecond)
		b.elapsed += 8 * time.Millisecond
		frames = append(frames, b.sample(name, i, opening))
	}
	b.tester.Advance(300 * time.Millisecond)
	b.tester.Frame()
	frames = append(frames, b.sample(name, len(frames), opening))
	b.report(t, name, frames)
	return frames
}

// sample reads the frame on the tester just as the window would show it.
func (b *inspectorMotionBench) sample(name string, step int, opening bool) benchFrame {
	f := benchFrame{Step: step, AtMS: float64(b.elapsed.Milliseconds()), Open: opening}
	if card, ok := b.tester.Find("bench-inspector-card"); ok {
		f.CardSeen = true
		f.CardX = card.X
		f.SheetX = card.X - layout.DefaultSeam/2
	}
	if img := b.tester.Image(); img != nil {
		f.Ink = countInspectorInk(img)
		if dir := os.Getenv("TARN_INSPECTOR_MOTION_DIR"); dir != "" {
			path := filepath.Join(dir, fmt.Sprintf("%s-%03d.png", name, step))
			if err := os.MkdirAll(dir, 0o755); err != nil {
				panic(err)
			}
			file, err := os.Create(path)
			if err != nil {
				panic(err)
			}
			if err := png.Encode(file, img); err != nil {
				panic(err)
			}
			_ = file.Close()
		}
	}
	return f
}

// countInspectorInk counts the pixels the magenta card painted, whatever the
// sheet's opacity blended them with.
func countInspectorInk(img *image.RGBA) int {
	n := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y += 2 {
		row := img.Pix[y*img.Stride:]
		for x := b.Min.X; x < b.Max.X; x += 2 {
			r, g, bl := row[x*4], row[x*4+1], row[x*4+2]
			if r > 20 && bl > 20 && int(r)+int(bl) > 2*int(g)+20 {
				n++
			}
		}
	}
	return n
}

// report prints the samples and, when the environment asks for it, writes the
// CSV the table came from.
func (b *inspectorMotionBench) report(t *testing.T, name string, frames []benchFrame) {
	t.Helper()
	for _, f := range frames {
		t.Logf("%s step=%2d t=%4.0fms card=%v sheetX=%7.2f ink=%d",
			name, f.Step, f.AtMS, f.CardSeen, f.SheetX, f.Ink)
	}
	dir := os.Getenv("TARN_INSPECTOR_MOTION_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(dir, name+".csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	w := csv.NewWriter(file)
	_ = w.Write([]string{"step", "at_ms", "item_open", "card_seen", "sheet_x", "ink_pixels"})
	for _, f := range frames {
		_ = w.Write([]string{strconv.Itoa(f.Step), fmt.Sprintf("%.0f", f.AtMS), fmt.Sprint(f.Open),
			fmt.Sprint(f.CardSeen), fmt.Sprintf("%.2f", f.SheetX), strconv.Itoa(f.Ink)})
	}
	w.Flush()
}

// checkInspectorSlide is the contract the flicker broke: the sheet's edge
// moves one way only, the card is composed for the whole of the motion and
// gone once it is over, and the frame the state flips carries nothing for an
// open (there is no width yet) and the whole card for a close (the width is
// still full).
func checkInspectorSlide(t *testing.T, name string, frames []benchFrame, opening bool, openCardX float32) {
	t.Helper()
	if opening && frames[0].CardSeen {
		// The gesture retargets the host between frames, so the flip frame may
		// already show the first slice of the sheet. What must never happen is
		// the bare card: it has to be clipped at the rim, not standing on its
		// settled open column.
		if frames[0].CardX < openCardX+1 {
			t.Errorf("open: the flip frame composes the card at x=%.1f, already at its open column %.1f: the feature is drawn bare beside the canvas", frames[0].CardX, openCardX)
		}
	}
	if !opening && !frames[0].CardSeen {
		t.Errorf("close: the flip frame drops the card although the sheet still has its full width")
	}
	last := float32(0)
	firstSeen := -1
	ink := 0
	for i, f := range frames {
		if f.CardSeen && firstSeen < 0 {
			firstSeen = i
		}
		if !f.CardSeen {
			if firstSeen >= 0 && i > firstSeen && opening {
				t.Errorf("open step %d: the card vanished after the slide began", f.Step)
			}
			if firstSeen >= 0 && i > firstSeen && !opening && i < len(frames)-1 {
				// Closing, the card goes when the sheet is under a DIP
				// wide: everything after that is the settled window.
				break
			}
			continue
		}
		if last != 0 {
			moved := f.CardX - last
			if (opening && moved > 0.01) || (!opening && moved < -0.01) {
				t.Errorf("%s step %d: the card's edge jumped back from %.1f to %.1f", name, f.Step, last, f.CardX)
			}
		}
		last = f.CardX
		ink = max(ink, f.Ink)
	}
	if firstSeen < 0 {
		t.Fatalf("%s: the card never composed", name)
	}
	if opening && firstSeen > 4 {
		t.Errorf("open: the card only appeared at sample %d, after the slide had begun", firstSeen)
	}
	if ink == 0 {
		t.Errorf("%s: no frame painted the card", name)
	}
	if opening {
		if absBench(last-openCardX) > 0.6 {
			t.Errorf("%s: the card settled at %.1f, want %.1f", name, last, openCardX)
		}
	} else if last < openCardX+300 {
		t.Errorf("close: the card was last seen at %.1f, not at the window's edge", last)
	}
}

func absBench(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
