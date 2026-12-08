package tabs

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"

	icons "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/icons"
)

func redBitmap(t *testing.T) *ui.Bitmap {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for y := range 40 {
		for x := range 40 {
			img.SetRGBA(x, y, color.RGBA{R: 232, G: 24, B: 24, A: 255})
		}
	}
	return ui.NewBitmap(img)
}

func redPixels(t *testing.T, tt *ui.Tester) int {
	t.Helper()
	img := tt.Image()
	if img == nil {
		t.Fatal("no frame")
	}
	count := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.R > 200 && c.G < 80 && c.B < 80 {
				count++
			}
		}
	}
	return count
}

// TestAnImageTabDrawsItsThumbnailAsTheLeadingIcon: the picture takes the same
// 14 DIP slot the note glyph takes, and a tab without one keeps the glyph.
func TestAnImageTabDrawsItsThumbnailAsTheLeadingIcon(t *testing.T) {
	model := ViewModel{
		Mode: Card,
		Tabs: []Tab{{ID: "sunset", Title: "Sunset", Active: true, Path: "Sunset.png", Thumbnail: redBitmap(t)}},
	}
	withPicture := newTester(model, nil, 600, 80, false)
	withPicture.Frame()
	if got := redPixels(t, withPicture); got == 0 {
		t.Fatal("the tab has no picture in its icon slot")
	}

	model.Tabs[0].Thumbnail = nil
	fallback := newTester(model, nil, 600, 80, false)
	fallback.Frame()
	if got := redPixels(t, fallback); got != 0 {
		t.Fatalf("a tab without a thumbnail painted %d red pixels", got)
	}
}

// TestATabWithoutAThumbnailKeepsItsOwnGlyph: the image tab's loading slot is
// the image marker, not the note marker, so a picture never reads as a note
// before its pixels arrive.
func TestATabWithoutAThumbnailKeepsItsOwnGlyph(t *testing.T) {
	if got := tabLeadingIcon(Tab{Image: true, Type: "media"}); got != icons.WikiImage() {
		t.Fatal("a media tab without a thumbnail does not fall back to the registered media mark")
	}
	if got := tabLeadingIcon(Tab{Type: "markdown"}); got != icons.Note() {
		t.Fatal("a note tab without a thumbnail does not fall back to the note glyph")
	}
	if icons.WikiImage() == icons.Note() {
		t.Fatal("the media mark and the note mark are the same shape")
	}
}
