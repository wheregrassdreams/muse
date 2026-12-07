package images

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
)

// animatedGIFFixture is a small multi-frame GIF whose frames all fill the
// logical screen, so the still and animated paths differ only in policy.
func animatedGIFFixture(t testing.TB, w, h, frames int) []byte {
	t.Helper()
	palette := color.Palette{color.RGBA{A: 255}, color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}}
	g := &gif.GIF{Config: image.Config{ColorModel: palette, Width: w, Height: h}}
	for i := 0; i < frames; i++ {
		frame := image.NewPaletted(image.Rect(0, 0, w, h), palette)
		for p := range frame.Pix {
			frame.Pix[p] = uint8(i % len(palette))
		}
		g.Image = append(g.Image, frame)
		g.Delay = append(g.Delay, 5)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestDecodeStillAtDecodesOnlyGIFsFirstFrame: StillOnly at width W publishes
// exactly one bounded frame, retains no animation, and the normal decoder path
// still returns the animation.
func TestDecodeStillAtDecodesOnlyGIFsFirstFrame(t *testing.T) {
	data := animatedGIFFixture(t, 160, 100, 4)
	const width = 80
	normal, err := DecodeAt(data, width, nil)
	if err != nil {
		t.Fatal(err)
	}
	if normal.Animation == nil || len(normal.Animation.Image) != 4 || len(normal.Delays) != 4 {
		t.Fatalf("normal GIF decode animation=%v delays=%d", normal.Animation, len(normal.Delays))
	}
	still, err := DecodeStillAt(data, width, nil)
	if err != nil {
		t.Fatal(err)
	}
	if still.Animation != nil {
		t.Fatal("still-only GIF decode retained the animation")
	}
	if len(still.Frames) != 1 || len(still.Delays) != 0 {
		t.Fatalf("still-only decode frames=%d delays=%d, want one frame and no delays", len(still.Frames), len(still.Delays))
	}
	b := still.Frames[0].Bounds()
	if b.Dx() != width || b.Dy() != 50 {
		t.Fatalf("still-only frame is %dx%d, want 80x50", b.Dx(), b.Dy())
	}
	if _, ok := still.Frames[0].(*image.RGBA); !ok {
		t.Fatalf("still-only frame is %T, want origin RGBA", still.Frames[0])
	}

	stillWeight := EstimateRetainedBytes(0, still.Frames, image.Point{}, still.Animation)
	normalWeight := EstimateRetainedBytes(0, normal.Frames, image.Point{}, normal.Animation)
	if stillWeight <= 0 || stillWeight >= normalWeight {
		t.Fatalf("retained weight still=%d normal=%d; the still must keep one frame", stillWeight, normalWeight)
	}
	// One 80x50 RGBA frame, with the estimate's documented 8 bytes per pixel.
	if limit := int64(width*50) * 8; stillWeight > limit {
		t.Fatalf("still-only retained %d bytes, over one frame's %d", stillWeight, limit)
	}
}

// TestDecodeStillSourceSize: StillOnly at width 0 keeps the source frame size
// without retaining the animation.
func TestDecodeStillSourceSize(t *testing.T) {
	data := animatedGIFFixture(t, 64, 48, 3)
	decoded, err := DecodeStill(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Animation != nil || len(decoded.Frames) != 1 {
		t.Fatalf("DecodeStill frames=%d animation=%v", len(decoded.Frames), decoded.Animation)
	}
	if b := decoded.Frames[0].Bounds(); b.Dx() != 64 || b.Dy() != 48 {
		t.Fatalf("source-size still is %dx%d, want 64x48", b.Dx(), b.Dy())
	}
}
