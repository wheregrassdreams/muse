package images

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"testing"

	xdraw "golang.org/x/image/draw"
)

// gradientJPEG is a smooth 900x600 picture, so a downscale's error is a
// filter's own and not a JPEG ringing artifact.
func gradientJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(10 + 200*x/max(w-1, 1)),
				G: uint8(20 + 180*y/max(h-1, 1)),
				B: uint8(60 + 100*(x+y)/max(w+h-2, 1)),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestDecodeAtDisplayWidth: a preview's picture is decoded at the width it is
// drawn at, aspect preserved to the nearest pixel.
func TestDecodeAtDisplayWidth(t *testing.T) {
	data := gradientJPEG(t, 1600, 1000)
	decoded, err := DecodeAt(data, 400, nil)
	if err != nil {
		t.Fatal(err)
	}
	b := decoded.Frames[0].Bounds()
	if absInt(b.Dx()-400) > 1 || absInt(b.Dy()-250) > 1 {
		t.Fatalf("decoded %dx%d, want 400x250", b.Dx(), b.Dy())
	}
	if _, ok := decoded.Frames[0].(*image.RGBA); !ok {
		t.Fatalf("decoded frame is %T, want origin RGBA", decoded.Frames[0])
	}
}

// TestDecodeAtNeverUpscales: a source narrower than the request keeps its own
// pixels; a card does not manufacture detail it never had.
func TestDecodeAtNeverUpscales(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 64, 48))); err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeAt(buf.Bytes(), 480, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b := decoded.Frames[0].Bounds(); b.Dx() != 64 || b.Dy() != 48 {
		t.Fatalf("decoded %dx%d, want the source 64x48", b.Dx(), b.Dy())
	}
}

// TestDecodeAtRasterizesSVGAtDisplayWidth: a vector has no source pixels to
// decode, so the saving is the raster itself: fewer rows and columns.
func TestDecodeAtRasterizesSVGAtDisplayWidth(t *testing.T) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="800"><rect width="1200" height="800" fill="red"/></svg>`)
	full, err := DecodeAt(svg, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b := full.Frames[0].Bounds(); b.Dx() != 1200 || b.Dy() != 800 {
		t.Fatalf("full SVG raster %dx%d, want 1200x800", b.Dx(), b.Dy())
	}
	small, err := DecodeAt(svg, 300, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b := small.Frames[0].Bounds(); absInt(b.Dx()-300) > 1 || absInt(b.Dy()-200) > 1 {
		t.Fatalf("display SVG raster %dx%d, want 300x200", b.Dx(), b.Dy())
	}
}

// TestDecodeAtMatchesFullResDownscale: decoding with a target width is the
// same picture as decoding at full size and filtering it down, on average.
// The 16x16 cell means tolerate a filter's edge behaviour, not a different
// image.
func TestDecodeAtMatchesFullResDownscale(t *testing.T) {
	data := gradientJPEG(t, 1200, 800)
	const want = 300
	decoded, err := DecodeAt(data, want, nil)
	if err != nil {
		t.Fatal(err)
	}
	full, err := DecodeAt(data, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	src := full.Frames[0]
	b := src.Bounds()
	reference := image.NewRGBA(image.Rect(0, 0, want, int(float64(b.Dy())*float64(want)/float64(b.Dx()))))
	xdraw.CatmullRom.Scale(reference, reference.Bounds(), src, b, xdraw.Src, nil)

	got, ref := grid16(decoded.Frames[0]), grid16(reference)
	if len(got) != len(ref) {
		t.Fatalf("grids %d and %d cells", len(got), len(ref))
	}
	var worst float64
	for i := range got {
		for ch := 0; ch < 3; ch++ {
			worst = max(worst, math.Abs(got[i][ch]-ref[i][ch]))
		}
	}
	if worst > 8 {
		t.Fatalf("display-width decode differs from the full-res downscale by %.1f/255", worst)
	}
}

// grid16 averages img into a 16x16 grid of channel means.
func grid16(img image.Image) [][3]float64 {
	b := img.Bounds()
	cells := make([]struct {
		n int
		v [3]float64
	}, 16*16)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		cy := min((y-b.Min.Y)*16/max(b.Dy(), 1), 15)
		for x := b.Min.X; x < b.Max.X; x++ {
			cx := min((x-b.Min.X)*16/max(b.Dx(), 1), 15)
			r, g, bl, _ := img.At(x, y).RGBA()
			cell := &cells[cy*16+cx]
			cell.n++
			cell.v[0] += float64(r >> 8)
			cell.v[1] += float64(g >> 8)
			cell.v[2] += float64(bl >> 8)
		}
	}
	out := make([][3]float64, len(cells))
	for i, c := range cells {
		if c.n > 0 {
			out[i] = [3]float64{c.v[0] / float64(c.n), c.v[1] / float64(c.n), c.v[2] / float64(c.n)}
		}
	}
	return out
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
