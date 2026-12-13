package shell

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// scrollThumbRun returns the longest dark run in one column, the drawn
// scrollbar thumb of the pane at x: its top and length in window pixels.
func scrollThumbRun(img image.Image, x, y0, y1 int) (top, length int) {
	bestTop, bestLen, run, start := -1, 0, 0, -1
	for y := y0; y < y1; y++ {
		r, g, b, _ := img.At(x, y).RGBA()
		dark := r < 60000 && g < 60000 && b < 60000
		if dark {
			if run == 0 {
				start = y
			}
			run++
			continue
		}
		if run > bestLen {
			bestTop, bestLen = start, run
		}
		run = 0
	}
	if run > bestLen {
		bestTop, bestLen = start, run
	}
	return bestTop, bestLen
}

// scrollThumbColumn finds the column of the editor's content scrollbar in the
// pane's right edge band. It is the column with the longest dark run: the
// thumb is hundreds of pixels tall, while text and chrome there are not. A
// window/card border is a full-height run and is left out.
func scrollThumbColumn(img image.Image, x0, x1, y0, y1 int) (int, int) {
	bestX, bestLen := -1, 0
	maxLen := (y1 - y0) - 80
	for x := x0; x <= x1; x++ {
		_, n := scrollThumbRun(img, x, y0, y1)
		if n > bestLen && n <= maxLen {
			bestX, bestLen = x, n
		}
	}
	if bestLen < 24 {
		return -1, 0
	}
	return bestX, bestLen
}

// scrollbarFixture writes a long note with text, tables and pictures into the
// vault fixture and opens it, so the editor's own bar is the one sampled.
func scrollbarFixture(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	source := t.TempDir()
	if err := os.CopyFS(source, os.DirFS("../../testdata/vault-fixture")); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("# Long note\n\n")
	for i := 0; i < 80; i++ {
		fmt.Fprintf(&b, "Paragraph %d has enough words to wrap onto another line in the editor column and keep the page tall enough to scroll.\n\n", i)
		if i%10 == 5 {
			b.WriteString("| a | b | c |\n| --- | --- | --- |\n| one | two | three |\n| four | five | six |\n\n")
		}
		if i%10 == 0 {
			fmt.Fprintf(&b, "![landscape %d](Attachments/landscape.webp)\n\n", i)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "Home.md"), []byte(b.String()), 0644); err != nil {
		t.Fatal(err)
	}
	a, tt, _ := runtimeFixtureCopy(t, source)
	waitDocument(t, tt, func() bool {
		return a.noteEditor() != nil && a.noteEditor().MemorySnapshot().LoadedImageAssets > 0
	})
	for i := 0; i < 20; i++ {
		tt.Frame()
	}
	return a, tt
}

// TestEditorScrollbarThumbMovesMonotonicallyWhileScrolling is the app-level
// regression for the jittering bar. It opens a real vault note at the app's
// window size, scrolls the pane with mouse-wheel notches, and samples the
// pixels of the editor's content bar after every frame.
//
// The bug it pins: a wheel event changes the scroll container between two
// paints, and ScrollState is only written after present. The bar was placed
// from the draw-time scrolled bounds, so the frame painted before that write
// put the thumb a scroll delta above its real place; alternating frames drew
// the thumb dozens of pixels apart, and the viewport clip turned one of them
// into a stub. The bar now takes its box from the laid-out viewport and its
// offset from the live scrolled bounds.
func TestEditorScrollbarThumbMovesMonotonicallyWhileScrolling(t *testing.T) {
	a, tt := scrollbarFixture(t)
	pane := a.panelState.paneRect
	if pane.W <= 0 || pane.H <= 0 {
		t.Fatalf("the pane has no box: %+v", pane)
	}
	nav := a.noteEditor().NavigationCommands()
	point := ui.Point{X: pane.X + pane.W/2, Y: pane.Y + pane.H/2}
	y0, y1 := int(pane.Y)+95, int(pane.Y+pane.H)-10
	find := func() (int, int) {
		return scrollThumbColumn(tt.Image(), int(pane.X+pane.W)-20, int(pane.X+pane.W)-9, y0, y1)
	}

	// The bar only shows after the view moves; the first wheel brings it in.
	tt.Wheel(point, 0, 120, false, 0)
	tt.Frame()
	x, height := find()
	for tries := 0; x < 0 && tries < 10; tries++ {
		tt.Frame()
		x, height = find()
	}
	if x < 0 {
		t.Fatalf("no editor scrollbar thumb in the pane's right band (pane=%+v, longest run=%d)", pane, height)
	}

	sample := func(i int) (top, h int, offset float32) {
		t.Helper()
		top, h = scrollThumbRun(tt.Image(), x, y0, y1)
		offset = nav.ScrollY()
		if h <= 24 {
			t.Fatalf("frame %d: the thumb is not drawn: top=%d height=%d offset=%.1f", i, top, h, offset)
		}
		return top, h, offset
	}

	prevTop, prevHeight, prevOffset := sample(-1)
	for i := 0; i < 40; i++ {
		tt.Wheel(point, 0, 120, false, 0)
		top, h, offset := sample(i)
		if offset < prevOffset-0.5 {
			t.Fatalf("frame %d: the scroll offset reversed: %.2f -> %.2f", i, prevOffset, offset)
		}
		if top < prevTop-1 {
			t.Fatalf("frame %d: the thumb reversed while the content scrolled down: offset %.2f -> %.2f, thumb top %d -> %d, height %d -> %d",
				i, prevOffset, offset, prevTop, top, prevHeight, h)
		}
		if math.Abs(float64(h-prevHeight)) > 4 {
			t.Fatalf("frame %d: the thumb height changed while scrolling: %d -> %d at offset %.2f", i, prevHeight, h, offset)
		}
		prevTop, prevHeight, prevOffset = top, h, offset
	}
}
