package tableui

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// TestTheAddRowPlusIsTheRegisteredMark: the add-row control used to paint two
// hand-drawn rects; it now draws the family's registered plus-mark at 12 DIP,
// so its strokes are Lucide's grid and weight rather than a local drawing.
func TestTheAddRowPlusIsTheRegisteredMark(t *testing.T) {
	frame := previewFrame(nil)
	component := New(&testHost{frame: frame})
	x, y := addRowPlus()
	pointer := contentPoint(x, y)
	tt := quietTester(t, func(c *ui.Context) {
		component.EdgesView(c, previewViewport, pointer, frame, false)
	})
	tt.Move(x, y)
	tt.Frame()
	img := tt.Image()

	const glyph = 12
	asset := icons.PlusMark().Image(glyph, glyph, color.Black)
	background, _ := tableControlColors(false)
	ink := theme.SidebarIconQuiet(false)

	// The 12 DIP mark is centred on the 14 DIP plate, one pixel in either
	// direction for its fractional position. Each asset pixel composites the
	// ink at its own coverage, so a partial stroke pixel is not compared with
	// a full one.
	left, top := int(x)-glyph/2, int(y)-glyph/2
	best, bestCoverage := 0, 0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			matched, coverage := 0, 0
			for gy := 0; gy < glyph; gy++ {
				for gx := 0; gx < glyph; gx++ {
					a := asset.RGBAAt(gx, gy).A
					if a == 0 {
						continue
					}
					coverage++
					want := ink.Alpha(float32(a) / 255).Over(background)
					c := quietPixel(img, float32(left+gx+dx), float32(top+gy+dy))
					if abs8(c.R, want.R) <= 12 && abs8(c.G, want.G) <= 12 && abs8(c.B, want.B) <= 12 {
						matched++
					}
				}
			}
			if matched > best {
				best, bestCoverage = matched, coverage
			}
		}
	}
	if bestCoverage == 0 {
		t.Fatal("the plus-mark asset has no coverage at 12 DIP")
	}
	if best*10 < bestCoverage*8 {
		t.Fatalf("%d of %d registered plus pixels are painted, want at least 80%%", best, bestCoverage)
	}
}

func abs8(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
