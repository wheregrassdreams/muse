package editor

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/zlayers"
)

var clipCanvas = color.RGBA{210, 214, 220, 255}

// clipRowScene renders a table taller than the page, scrolled so a row's
// handle sits above the page's top edge while the pointer is still inside the
// row. withLayer false is the window before the page clip: the handle is an
// unclipped overlay and paints into the strip above the page.
func clipRowScene(t *testing.T, withLayer bool) (*ui.Tester, ui.Rect, float32) {
	t.Helper()
	src := "intro\n\n| head | second |\n| --- | --- |\n" + strings.Repeat("| value | data |\n", 30)
	e := New(src, Options{FontSize: 16, MaxWidth: 600, PadX: 20, PageRadius: 11})
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(clipCanvas.R, clipCanvas.G, clipCanvas.B)).Children(func() {
			ui.Column(c).Fill().Padding(80, 40, 20, 40).Children(func() {
				if withLayer {
					zlayers.Begin(c)
					defer zlayers.End()
				}
				e.View(c).Grow(1)
			})
		})
	}, 700, 500)
	tt.SetScale(2)
	tt.Frame()
	tt.Frame()

	table := func() *leaf {
		for _, l := range e.leaves {
			if l.kind == kTable && l.geom != nil && len(l.geom.rowY) > 3 {
				return l
			}
		}
		return nil
	}()
	if table == nil {
		t.Fatal("the fixture has no table")
	}
	r := 2
	rowStart := table.y + table.geom.rowY[r]
	rowEnd := table.y + table.geom.rowY[r+1]
	// The row's centre is 6 DIP above the page's top edge, so its handle is
	// half in the strip; the pointer 2 DIP inside the page is still in the
	// row, which is what makes the handle show.
	scroll := (rowStart+rowEnd)/2 + 6
	if !e.RestorePosition(0, scroll) {
		t.Fatal("the editor could not take the scroll")
	}
	tt.Frame()
	tt.Frame()

	for _, l := range e.leaves {
		if l.kind == kTable && l.geom != nil {
			table = l
			break
		}
	}
	viewport := e.ViewportBounds()
	tt.Move(viewport.X+table.x+2, viewport.Y+2)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	return tt, ui.Rect{X: viewport.X, Y: viewport.Y, W: viewport.W, H: viewport.H}, viewport.X + table.x
}

// TestPageClipKeepsAScrolledRowHandleInsideThePage is the structural test: the
// row and its handle have scrolled past the page's top, and the handle must be
// cut at the page edge rather than paint into the strip above it. The whole
// strip is scanned, so row ink that escaped would fail the test too.
func TestPageClipKeepsAScrolledRowHandleInsideThePage(t *testing.T) {
	beforeTT, beforePage, beforeX := clipRowScene(t, false)
	afterTT, page, x := clipRowScene(t, true)
	if beforeX != x || page != beforePage {
		t.Fatalf("the two scenes differ: handle x %v/%v page %+v/%+v", beforeX, x, beforePage, page)
	}
	if os.Getenv("TARN_SHOTS") != "" {
		for name, tt := range map[string]*ui.Tester{"zlayers-row-handle-before": beforeTT, "zlayers-row-handle": afterTT} {
			f, err := os.Create(filepath.Join(os.Getenv("TARN_SHOTS"), name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, tt.Image()); err != nil {
				f.Close()
				t.Fatal(err)
			}
			f.Close()
		}
	}
	// The render is 2x.
	at := func(tt *ui.Tester, x, y int) color.RGBA { return tt.Image().RGBAAt(x*2, y*2) }
	y := int(page.Y) - 4
	if got := at(beforeTT, int(x), y); got == clipCanvas {
		t.Fatalf("before the clip, the handle did not paint in the strip: %v", got)
	}
	if got := at(afterTT, int(x), y); got != clipCanvas {
		t.Fatalf("after the clip, the handle paints in the strip: %v", got)
	}
	if got := at(afterTT, int(x), int(page.Y)+2); int(got.B)-int(got.R) < 40 {
		t.Fatalf("after the clip, the handle inside the page is gone: %v", got)
	}
	img := afterTT.Image()
	for py := 0; py < int(page.Y); py++ {
		for px := int(page.X); px < int(page.X+page.W); px++ {
			if got := img.RGBAAt(px*2, py*2); got != clipCanvas {
				t.Fatalf("block-owned paint above the page at %d,%d: %v", px, py, got)
			}
		}
	}
}
