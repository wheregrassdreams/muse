package editor

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	media "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/blocks/media"
)

// The image resize handle is one L: two arms of the same length, joined by a
// rounded elbow, a little inside the image's lower-right corner. Two rectangles
// butted together leave a notch at the joint, which the pixels here refuse.
func TestTheImageResizeGripIsOneRoundedL(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "flat.png")
	page := color.RGBA{R: 120, G: 120, B: 120, A: 255}
	flat := image.NewRGBA(image.Rect(0, 0, 160, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 160; x++ {
			flat.Set(x, y, page)
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, flat); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	h := newHarness(t, "![flat](flat.png)")
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	// The bitmap arrives asynchronously, and the image's box follows its
	// decoded size: the mark is only in the place this test measures once the
	// picture is in.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		h.frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if len(h.e.imageHits) == 0 || h.e.imageHits[0].obj == nil || h.e.imageHits[0].obj.bmp == nil {
		t.Fatal("the fixture's image did not render")
	}
	h.tt.Move(h.e.imageHits[0].box.X+h.e.imageHits[0].box.W/2, h.e.imageHits[0].box.Y+h.e.imageHits[0].box.H/2)
	h.frame()
	if len(h.e.imageHits) == 0 {
		t.Fatal("the hovered image is not drawn")
	}

	// The mark's centreline: ten DIP in from the corner of the grip's box, its
	// own half thickness in from the mark's outer edge.
	const (
		arm   = 10
		inset = 6
		bend  = 4
	)
	grip := media.GripRect(h.e.imageHits[0].box, h.e.lk.size)
	x := float64(h.e.elemRect.X + grip.X + grip.W - inset - 1)
	y := float64(h.e.elemRect.Y + grip.Y - h.e.scroll.Y + grip.H - inset - 1)
	img := h.tt.Image()
	inked := func(px, py int) bool {
		c := img.RGBAAt(px, py)
		return absInt(int(c.R)-int(page.R))+absInt(int(c.G)-int(page.G))+absInt(int(c.B)-int(page.B)) > 12
	}
	nearInk := func(px, py float64) bool {
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if inked(int(math.Round(px))+dx, int(math.Round(py))+dy) {
					return true
				}
			}
		}
		return false
	}

	// The bracket is continuous: every point of the path the mark is drawn as
	// has ink, the elbow's included.
	samples := make([][2]float64, 0, 64)
	for sy := y - arm; sy <= y-bend; sy += .5 {
		samples = append(samples, [2]float64{x, sy})
	}
	for i := 0; i <= 12; i++ {
		a := float64(i) * math.Pi / 24
		samples = append(samples, [2]float64{x - bend + bend*math.Cos(a), y - bend + bend*math.Sin(a)})
	}
	for sx := x - bend; sx >= x-arm; sx -= .5 {
		samples = append(samples, [2]float64{sx, y})
	}
	for _, s := range samples {
		if !nearInk(s[0], s[1]) {
			t.Fatalf("the mark has no ink at %.1f,%.1f: the bracket is not continuous", s[0], s[1])
		}
	}

	// The two arm midpoints and the elbow are inked; the corner's inside, where
	// a gap or a notch would show, is not.
	if !inked(int(x), int(y-arm/2)) {
		t.Fatalf("the vertical arm has no ink at %d,%d", int(x), int(y-arm/2))
	}
	if !inked(int(x-arm/2), int(y)) {
		t.Fatalf("the horizontal arm has no ink at %d,%d", int(x-arm/2), int(y))
	}
	if !nearInk(x-bend+bend*0.707, y-bend+bend*0.707) {
		t.Fatal("the elbow is not inked")
	}
	if inked(int(x-bend), int(y-bend)) {
		t.Fatalf("the inside of the corner is inked at %d,%d: the elbow is not rounded", int(x-bend), int(y-bend))
	}
	// The outermost corner is empty for the same reason: a rounded corner never
	// reaches the box two square arms would meet in.
	if inked(int(x), int(y)) {
		t.Fatalf("the mark's corner is inked at %d,%d: it is square, not rounded", int(x), int(y))
	}

	// The arms are the same length within one DIP, so the mark reads as one
	// bracket and not as two ticks.
	top, left := math.MaxInt, math.MaxInt
	for py := int(y) - 2*arm; py <= int(y); py++ {
		for px := int(x) - 2; px <= int(x); px++ {
			if inked(px, py) {
				top = min(top, py)
			}
		}
	}
	for px := int(x) - 2*arm; px <= int(x); px++ {
		for py := int(y) - 2; py <= int(y); py++ {
			if inked(px, py) {
				left = min(left, px)
			}
		}
	}
	up, across := float64(y)-float64(top), float64(x)-float64(left)
	if math.Abs(up-across) > 1 {
		t.Fatalf("the arms are %.1f and %.1f DIP long, want one length", up, across)
	}
	if up < arm || across < arm {
		t.Fatalf("the arms are %.1f and %.1f DIP long, want about %d", up, across, arm)
	}
}
