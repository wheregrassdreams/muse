package images

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
	"time"
)

// largeJPEG paints a smooth-ish w x h raster without a per-pixel Set call and
// encodes it, so a test can exercise a real 24 MP source cheaply enough.
func largeJPEG(t testing.TB, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		row := img.Pix[y*img.Stride:]
		for x := 0; x < w; x++ {
			row[4*x] = byte(x >> 4)
			row[4*x+1] = byte(y >> 4)
			row[4*x+2] = byte((x ^ y) >> 5)
			row[4*x+3] = 255
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// uniformPNG is a large, highly compressible PNG. Its pixel content is
// irrelevant; its dimensions are what the budget policy reads.
func uniformPNG(t testing.TB, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// syntheticJPEGHeader is a JPEG with a valid SOF (dimensions and sampling
// factors) and SOS header but no scan data. DecodeConfig accepts it, which is
// all the budget policy reads; it never reaches the pixel decoder.
func syntheticJPEGHeader(t testing.TB, w, h int, sampling byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	buf.Write([]byte{0xff, 0xd8})
	// SOF0: marker, length, precision, height, width, components.
	sof := make([]byte, 2+2+1+2+2+1+9)
	sof[0], sof[1] = 0xff, 0xc0
	binary.BigEndian.PutUint16(sof[2:], uint16(len(sof)-2))
	sof[4] = 8
	binary.BigEndian.PutUint16(sof[5:], uint16(h))
	binary.BigEndian.PutUint16(sof[7:], uint16(w))
	sof[9] = 3
	sof[10], sof[11], sof[12] = 1, sampling, 0
	sof[13], sof[14], sof[15] = 2, 0x11, 1
	sof[16], sof[17], sof[18] = 3, 0x11, 1
	buf.Write(sof)
	// Minimal SOS header; configOnly stops here.
	buf.Write([]byte{0xff, 0xda, 0, 12, 3, 1, 0, 2, 0x11, 3, 0x11, 0, 63, 0})
	buf.Write([]byte{0xff, 0xd9})
	return buf.Bytes()
}

// TestDecodeAtLargeStillUsesDisplayWidth: 6000x4000 is 24 MP, above the 16 MP
// document bound, and must be viewable at a card's display width. The header
// reports the source size before pixels, the plane is never upscaled, and the
// width==0 document policy still refuses the full plane.
func TestDecodeAtLargeStillUsesDisplayWidth(t *testing.T) {
	data := largeJPEG(t, 6000, 4000)
	var hinted image.Point
	decoded, err := DecodeAt(data, 1392, func(p image.Point) { hinted = p })
	if err != nil {
		t.Fatalf("24 MP JPEG at width 1392: %v", err)
	}
	if hinted != image.Pt(6000, 4000) {
		t.Fatalf("header reported %v, want 6000x4000", hinted)
	}
	frame := decoded.Frames[0]
	b := frame.Bounds()
	if b.Dx() != 1392 || absInt(b.Dy()-928) > 1 {
		t.Fatalf("decoded %dx%d, want 1392x928 at display width", b.Dx(), b.Dy())
	}
	if pixels := int64(b.Dx()) * int64(b.Dy()); pixels > maxInlineImagePixels {
		t.Fatalf("display plane has %d pixels, over the inline budget %d", pixels, maxInlineImagePixels)
	}
	if _, ok := frame.(*image.RGBA); !ok {
		t.Fatalf("decoded frame is %T, want origin RGBA", frame)
	}

	// The full-plane policy is deliberately unchanged: a 24 MP source is not a
	// document-page decode.
	if _, err := Decode(data, nil); !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("width 0 decode of 24 MP error = %v, want ErrImageTooLarge", err)
	}
	if _, err := DecodeDocument(data, nil); !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("document decode of 24 MP error = %v, want ErrImageTooLarge", err)
	}
}

// TestDisplayBudgetAdmits48MPAndRefuses108MP pins the documented bound with
// header-only fixtures: 8000x6000 at 4:2:0 is admitted for a display width,
// 12000x9000 is classified as too large with its dimensions and budget in the
// error.
func TestDisplayBudgetAdmits48MPAndRefuses108MP(t *testing.T) {
	admitted := syntheticJPEGHeader(t, 8000, 6000, 0x22)
	if err := checkDisplayRasterDecodeBudget(admitted, 1392); err != nil {
		t.Fatalf("48 MP 4:2:0 source was refused at a display width: %v", err)
	}
	estimate := displayDecodeBytes(admitted, 1392)
	if estimate <= 0 || estimate > maxDisplayDecodeTransientBytes {
		t.Fatalf("48 MP estimate = %d bytes, want within (0,%d]", estimate, maxDisplayDecodeTransientBytes)
	}
	if p, ok := IntrinsicSize(admitted); !ok || p != image.Pt(8000, 6000) {
		t.Fatalf("48 MP intrinsic=(%v,%v), want 8000x6000", p, ok)
	}
	if err := checkRasterDecodePixelBudget(admitted); !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("width==0 budget error = %v, want ErrImageTooLarge", err)
	}
	// It is admitted, so the failure is the (missing) scan data, not a budget
	// refusal.
	if _, err := DecodeAt(admitted, 1392, nil); errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("48 MP source was refused by the display budget: %v", err)
	}

	refused := syntheticJPEGHeader(t, 12000, 9000, 0x22)
	if p, ok := IntrinsicSize(refused); !ok || p != image.Pt(12000, 9000) {
		t.Fatalf("108 MP intrinsic=(%v,%v), want 12000x9000", p, ok)
	}
	_, err := DecodeAt(refused, 1392, nil)
	if !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("108 MP display decode error = %v, want ErrImageTooLarge", err)
	}
	var too *ImageTooLargeError
	if !errors.As(err, &too) || too.Width != 12000 || too.Height != 9000 ||
		too.ByteBudget != maxDisplayDecodeTransientBytes || too.Estimate <= too.ByteBudget {
		t.Fatalf("too-large detail = %+v", too)
	}
	if _, err := Decode(refused, nil); !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("108 MP width==0 error = %v, want ErrImageTooLarge", err)
	}
}

// TestDecodeAtLargePNGUsesScaledPath: a non-interlaced PNG above the document
// bound decodes through the streaming scaled decoder at a display width instead
// of being rejected, while width 0 keeps the full-plane policy.
func TestDecodeAtLargePNGUsesScaledPath(t *testing.T) {
	data := uniformPNG(t, 4200, 4000)
	if !nonInterlacedPNG(data) {
		t.Fatal("fixture is not a non-interlaced PNG")
	}
	decoded, err := DecodeAt(data, 1000, nil)
	if err != nil {
		t.Fatalf("16.8 MP PNG at width 1000: %v", err)
	}
	b := decoded.Frames[0].Bounds()
	if b.Dx() != 1000 || absInt(b.Dy()-952) > 1 {
		t.Fatalf("scaled PNG decoded %dx%d, want 1000x952", b.Dx(), b.Dy())
	}
	if _, err := Decode(data, nil); !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("width 0 decode of 16.8 MP PNG error = %v, want ErrImageTooLarge", err)
	}
}

// TestJPEGSamplingEstimate: the estimate must follow the SOF sampling factors,
// because 48 MP at 4:2:0 fits while the same pixels at 4:4:4 do not.
func TestJPEGSamplingEstimate(t *testing.T) {
	cases := []struct {
		sampling byte
		want     float64
	}{
		{0x22, 1.5},
		{0x21, 2},
		{0x11, 3},
	}
	for _, tc := range cases {
		data := syntheticJPEGHeader(t, 1000, 1000, tc.sampling)
		if got := jpegSamplingBytesPerPixel(data); got != tc.want {
			t.Fatalf("sampling %#x evaluated to %v bytes/pixel, want %v", tc.sampling, got, tc.want)
		}
	}
	if err := checkDisplayRasterDecodeBudget(syntheticJPEGHeader(t, 8000, 6000, 0x11), 1392); !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("48 MP 4:4:4 (144 MiB source plane) error = %v, want ErrImageTooLarge", err)
	}
}

// TestByteGateSerializesLargeWeights: two weights that do not fit together
// cannot both be live, while two that do share the gate.
func TestByteGateSerializesLargeWeights(t *testing.T) {
	gate := newByteGate(100)
	first := gate.acquire(80)
	acquired := make(chan func(), 1)
	go func() { acquired <- gate.acquire(80) }()
	select {
	case second := <-acquired:
		second()
		t.Fatal("two 80-byte reservations shared a 100-byte gate")
	case <-time.After(20 * time.Millisecond):
	}
	first()
	select {
	case second := <-acquired:
		second()
	case <-time.After(2 * time.Second):
		t.Fatal("the waiting reservation did not proceed after release")
	}

	a, b := gate.acquire(40), gate.acquire(40)
	if a == nil || b == nil {
		t.Fatal("two 40-byte reservations did not fit a 100-byte gate")
	}
	a()
	b()
}
