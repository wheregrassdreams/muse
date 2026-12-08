package editor

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestDrawPreviewPaintsThePagesOwnFrame is the path the tab card uses: the
// page's frame is painted into a canvas through a scale, and the canvas shows
// the page's text, not a second re-composition.
func TestDrawPreviewPaintsThePagesOwnFrame(t *testing.T) {
	src := "# Snapshot title\n\nThe page's own paragraph, long enough to wrap on the column and show its real line breaks.\n\n| head | second |\n| --- | --- |\n| value | data |\n\nA closing line.\n"
	e := New(src, Options{FontSize: 16, MaxWidth: 600, PadX: 20})
	cv := ui.NewCanvas(300, 240)
	blank := color.RGBA{250, 250, 250, 255}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(blank.R, blank.G, blank.B)).Draw(func(p *ui.Painter, r ui.Rect) {
			if !e.DrawPreview(p, p.Theme(), 0, 600, cv) {
				t.Error("DrawPreview drew nothing")
			}
			p.Image(cv.Bitmap(), r, ui.FillBox)
		})
	}, 300, 240)
	tt.Frame()
	img := tt.Image()
	ink := 0
	for y := 0; y < 240; y++ {
		for x := 0; x < 300; x++ {
			if c := img.RGBAAt(x, y); c != blank {
				ink++
			}
		}
	}
	if ink < 500 {
		t.Fatalf("the preview canvas holds %d ink pixels, want the page's text and table", ink)
	}
	if w, h := cv.Size(); w != 300 || h != 240 {
		t.Fatalf("canvas size = %dx%d", w, h)
	}
}
