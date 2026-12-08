package editor

import (
	"math"
	"testing"
	"time"
)

// TestPictureKeepsItsDecodedAssetAcrossColumnResize: a page decodes a picture
// for its maximum column, not for the column this frame happens to have. The
// box still follows the column, but narrowing the pane must not replace the
// decoded asset: keyed to the live column, every 32 DIP of width crossed a
// 64-device-pixel decode bucket and swapped the picture for an undecoded one,
// painting its skeleton for the length of a decode while the box never moved.
func TestPictureKeepsItsDecodedAssetAcrossColumnResize(t *testing.T) {
	dir, name := writePicture(t, 1600, 1200, pictureInk)
	src := "before\n\n![](" + name + ")\n\nafter the picture, a paragraph long enough to read as the next block"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the picture did not render")
		}
		time.Sleep(2 * time.Millisecond)
	}
	asset := h.e.imageHits[0].obj.asset
	if asset == nil {
		t.Fatal("the picture has no asset")
	}

	// Every width inside the page column derives a different column, and the
	// first five cross a decode bucket at the old per-column policy.
	check := func(width int) {
		t.Helper()
		if len(h.e.imageHits) == 0 || h.e.imageHits[0].obj == nil {
			t.Fatalf("width %d: the picture is not painted", width)
		}
		obj := h.e.imageHits[0].obj
		if obj.asset != asset {
			t.Fatalf("width %d: the picture decoded a new asset instead of reusing the page's", width)
		}
		if obj.bmp == nil {
			t.Fatalf("width %d: the picture fell back to its loading skeleton", width)
		}
		if obj.w <= 0 || obj.h <= 0 {
			t.Fatalf("width %d: the picture's box is %.1fx%.1f", width, obj.w, obj.h)
		}
		if ratio := obj.w / obj.h; math.Abs(float64(ratio-1600.0/1200.0)) > 0.02 {
			t.Fatalf("width %d: the picture's box is %.1fx%.1f, not the source's 4:3", width, obj.w, obj.h)
		}
	}
	for _, width := range []int{1000, 560, 600, 640, 680, 520} {
		h.tt.SetSize(width, 700)
		h.frame()
		check(width)
		h.frame()
		check(width)
	}
}
