package imagepreview

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestLightboxShots renders the full-window preview at two device pixels per
// DIP in both appearances, at rest and at the zoom floor, so the shared row and
// the spent zoom-out can be looked at beside the page's row. It is inert
// without TARN_SHOT_DIR.
func TestLightboxShots(t *testing.T) {
	dir := os.Getenv("TARN_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_SHOT_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../../../../../testdata/vault-fixture/Attachments/landscape.webp")
	if err != nil {
		t.Fatal(err)
	}
	bmp, err := ui.DecodeBitmap(data)
	if err != nil {
		t.Fatal(err)
	}
	save := func(t *testing.T, name string, img *image.RGBA) {
		t.Helper()
		out := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
		draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Over)
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, out); err != nil {
			t.Fatal(err)
		}
	}
	for _, dark := range []bool{false, true} {
		appearance := "light"
		if dark {
			appearance = "dark"
		}
		for _, shot := range []struct {
			name string
			zoom float32
		}{{"lightbox-rest", 1}, {"lightbox-zoom-min", 0.1}} {
			vm := ViewModel{
				Open: true, Source: "Attachments/landscape.webp", Label: "landscape.webp",
				Bitmap: bmp, Zoom: shot.zoom, BaseZoom: 1,
			}
			tt := ui.NewTester(func(c *ui.Context) {
				Render(c, vm, nil)
			}, 1400, 900)
			tt.SetScale(2)
			tt.SetDark(dark)
			tt.Frame()
			tt.Frame()
			save(t, shot.name+"-"+appearance, tt.Image())
		}
	}
}
