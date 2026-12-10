package editor

import (
	"runtime"
	"testing"
	"time"
)

// TestTwoPlacementsOfAPictureShareOneBitmap: the same picture shown twice on a
// page is one decoded asset and one renderer bitmap, so opening the page uploads
// one texture, not one per placement. A layout rebuild after a load or a GC must
// reuse that bitmap too.
func TestTwoPlacementsOfAPictureShareOneBitmap(t *testing.T) {
	dir, name := writePicture(t, 160, 80, pictureInk)
	src := "![first](" + name + ")\n\n![second](" + name + ")\n"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)

	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) >= 2 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil &&
			h.e.imageHits[1].obj != nil && h.e.imageHits[1].obj.bmp != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the two pictures did not paint: hits=%d", len(h.e.imageHits))
		}
		time.Sleep(2 * time.Millisecond)
	}
	first, second := h.e.imageHits[0].obj, h.e.imageHits[1].obj
	if first.asset == nil || first.asset != second.asset {
		t.Fatal("the two placements decoded two assets")
	}
	if first.bmp != second.bmp {
		t.Fatal("the two placements built two renderer bitmaps")
	}
	bitmap := first.bmp

	// A view rebuilt after the picture landed, and a collected adapter, must
	// still draw the texture that is already on screen.
	runtime.GC()
	h.frame()
	again := h.e.imageHits[0].obj
	if again == nil || again.bmp != bitmap {
		t.Fatal("a rebuilt view built a second bitmap for the same picture")
	}
}
