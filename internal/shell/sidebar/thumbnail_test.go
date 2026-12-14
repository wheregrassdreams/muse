package sidebar

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
)

func redThumbnail(t *testing.T) *ui.Bitmap {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for y := range 40 {
		for x := range 40 {
			img.SetRGBA(x, y, color.RGBA{R: 232, G: 24, B: 24, A: 255})
		}
	}
	return ui.NewBitmap(img)
}

// TestAnImageRowDrawsItsThumbnailInTheIconSlot: the picture takes the 14 DIP
// square the row's glyph occupied, not a box beside it. The row pads 8 inside
// the panel's 10, so the slot's middle is (10+8+7, 14).
func TestAnImageRowDrawsItsThumbnailInTheIconSlot(t *testing.T) {
	tt := treeTester(t, []TreeRow{{
		Path: "Sunset.png", Title: "Sunset", Thumbnail: redThumbnail(t),
	}}, 320)
	img := tt.Image()
	if img == nil {
		t.Fatal("no frame")
	}
	got := img.RGBAAt(25, 14)
	if got.R < 200 || got.G > 80 || got.B > 80 {
		t.Fatalf("the icon slot is %v, want the red thumbnail", got)
	}
}

// TestARowWithoutAThumbnailKeepsItsIcon: no bitmap means the glyph, drawn
// exactly as before the thumbnail existed.
func TestARowWithoutAThumbnailKeepsItsIcon(t *testing.T) {
	tt := treeTester(t, []TreeRow{{
		Path: "Notes.md", Title: "Notes",
	}}, 320)
	img := tt.Image()
	if img == nil {
		t.Fatal("no frame")
	}
	got := img.RGBAAt(25, 14)
	if got.R > 220 && got.G < 40 && got.B < 40 {
		t.Fatal("a row without a thumbnail painted a red picture")
	}
}
