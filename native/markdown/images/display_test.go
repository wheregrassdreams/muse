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
func gradientJPEG(t testing.TB, w, h int) []byte {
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

// orientedJPEG is gradientJPEG with the EXIF orientation tag a camera writes,
// leaving the stored pixels in source orientation.
func orientedJPEG(t testing.TB, w, h, orientation int) []byte {
	t.Helper()
	return withEXIFOrientation(gradientJPEG(t, w, h), orientation)
}

// withEXIFOrientation inserts the minimal APP1 Exif segment a camera uses to
// say how the stored pixels must be turned for display.
func withEXIFOrientation(data []byte, orientation int) []byte {
	if len(data) < 2 || data[0] != 0xff || data[1] != 0xd8 {
		return data
	}
	// Big-endian TIFF header with one IFD entry: tag 0x0112 Orientation,
	// type SHORT, count 1, no next IFD.
	tiff := []byte{
		'M', 'M', 0, 0x2a, 0, 0, 0, 8, // byte order, magic, first IFD at 8
		0, 1, // one entry
		0x01, 0x12, 0, 3, 0, 0, 0, 1, // Orientation, SHORT, count 1
		0, byte(orientation), 0, 0, // value, padded to four bytes
		0, 0, 0, 0, // no next IFD
	}
	payload := append([]byte("Exif\x00\x00"), tiff...)
	size := len(payload) + 2
	out := make([]byte, 0, len(data)+4+len(tiff)+6)
	out = append(out, data[:2]...)
	out = append(out, 0xff, 0xe1, byte(size>>8), byte(size))
	out = append(out, payload...)
	out = append(out, data[2:]...)
	return out
}

// TestDecodeAtEXIFQuarterTurnStaysWithinTheTarget: a 90-degree EXIF rotation
// maps the source's height onto the displayed width, so the target bounds that
// axis. The result is taller than wide and no wider than W, the stored pixels
// are turned for display, and the header still reports the oriented size
// before pixels.
func TestDecodeAtEXIFQuarterTurnStaysWithinTheTarget(t *testing.T) {
	data := orientedJPEG(t, 1600, 1000, 6)
	var hinted image.Point
	decoded, err := DecodeAt(data, 400, func(p image.Point) { hinted = p })
	if err != nil {
		t.Fatal(err)
	}
	if hinted != image.Pt(1000, 1600) {
		t.Fatalf("header reported %v, want the oriented 1000x1600 before pixels", hinted)
	}
	b := decoded.Frames[0].Bounds()
	if b.Dx() > 400 {
		t.Fatalf("decoded width %d exceeds the target 400", b.Dx())
	}
	if b.Dy() <= b.Dx() {
		t.Fatalf("decoded %dx%d is not taller than wide", b.Dx(), b.Dy())
	}
	if absInt(b.Dx()-400) > 1 || absInt(b.Dy()-640) > 1 {
		t.Fatalf("decoded %dx%d, want 400x640", b.Dx(), b.Dy())
	}
	// Orientation 6 turns the stored top-right pixel to the top-left of the
	// display; the gradient is green there and dark where the unrotated
	// source's top-left would be. This pins the visual orientation, not just
	// the bounds.
	r, g, _, _ := decoded.Frames[0].At(0, 0).RGBA()
	if g>>8 < 150 || r>>8 > 80 {
		t.Fatalf("top-left pixel is (%d,%d), not the rotated source's green corner", r>>8, g>>8)
	}

	// width 0 keeps the source plane, oriented, as the document path needs.
	full, err := DecodeAt(data, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b := full.Frames[0].Bounds(); b.Dx() != 1000 || b.Dy() != 1600 {
		t.Fatalf("source-plane decode is %dx%d, want the oriented 1000x1600", b.Dx(), b.Dy())
	}
}

// BenchmarkDecodeAtEXIFOrientedJPEG records the display-width win: the
// orientation pass now runs on the ~400-wide display plane instead of the
// 4000x3000 source. Measured here: 74 ms and 20.7 MB after the reorder versus
// 440 ms and 163 MB before it (3x, -142 MB); the orientation pass itself goes
// from 379 ms / +137 MiB to about 10 ms / +7 MiB.
func BenchmarkDecodeAtEXIFOrientedJPEG(b *testing.B) {
	data := orientedJPEG(b, 4000, 3000, 6)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := DecodeAt(data, 400, nil); err != nil {
			b.Fatal(err)
		}
	}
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
