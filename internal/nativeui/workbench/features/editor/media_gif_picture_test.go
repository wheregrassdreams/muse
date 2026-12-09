package editor

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/blockcaps"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// writeAnimatedGIF writes a flat-colour animated GIF and returns its folder
// and file name. Every frame is the fixture's picture colour, so a selected
// GIF's slot must paint exactly the pixels a PNG's does.
func writeAnimatedGIF(t *testing.T, w, h, frames int, c color.RGBA) (dir, name string) {
	t.Helper()
	dir, name = t.TempDir(), "animation.gif"
	palette := color.Palette{c}
	animation := gif.GIF{}
	for i := 0; i < frames; i++ {
		frame := image.NewPaletted(image.Rect(0, 0, w, h), palette)
		animation.Image = append(animation.Image, frame)
		animation.Delay = append(animation.Delay, 4)
	}
	var data bytes.Buffer
	if err := gif.EncodeAll(&data, &animation); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, name
}

// gifPictureHarness opens a document whose only picture is an animated GIF and
// returns the harness, the picture's source offset and its hit region.
func gifPictureHarness(t *testing.T, onPreview func(string)) (*harness, int, imageHit) {
	t.Helper()
	dir, name := writeAnimatedGIF(t, 160, 80, 3, pictureInk)
	src := "before\n\n![[" + name + "]]\n\nafter"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir, opts.OnImagePreview = dir, onPreview
	h.e.SetOptions(opts)
	h.frame()
	if len(h.e.imageHits) == 0 {
		t.Fatal("the GIF block is not painted as a picture")
	}
	return h, strings.Index(src, "![["), h.e.imageHits[0]
}

// waitForPictureBitmap lets the toolkit decode and paint the picture.
func waitForPictureBitmap(t *testing.T, h *harness) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the picture's bitmap did not arrive")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// TestAnAnimatedGIFBlockIsAPictureBlock pins that an animated GIF is the same
// picture block a PNG is, from the predicates the press and the paint ask down
// to the pixels the selected slot wears.
func TestAnAnimatedGIFBlockIsAPictureBlock(t *testing.T) {
	var previewed string
	h, imageAt, hit := gifPictureHarness(t, func(path string) { previewed = path })
	leaf := h.e.leafAt(imageAt)
	if leaf == nil {
		t.Fatal("the GIF block has no leaf")
	}
	if !h.e.pictureBlock(leaf) {
		t.Fatalf("the GIF block is not a picture block: view %+v, inlines %+v", leaf.view, h.e.viewInlines(leaf))
	}
	if got := h.e.clickActionAt(leaf.lineStart); got != blockcaps.ClickSelect {
		t.Fatalf("a press on the GIF block means %v, want %v", got, blockcaps.ClickSelect)
	}

	// An animated GIF composes its first frame on the decode queue, so the
	// block is a picture without a bitmap until that frame arrives. A press
	// there is still a press on the block: it selects, and the image preview
	// stays the action row's job.
	hit.obj.bmp, hit.obj.mediaImage.Bitmap = nil, nil
	h.tt.ClickAt(h.e.elemRect.X+hit.box.X+hit.box.W/2, h.e.elemRect.Y+hit.box.Y+hit.box.H/2)
	h.frame()
	if previewed != "" {
		t.Fatalf("a press on the GIF block opened the image preview %q instead of selecting it", previewed)
	}
	if !h.e.blockSelected(h.e.leafAt(imageAt)) {
		t.Fatal("a press on the GIF block did not select it before its first frame arrived")
	}

	// Once the animation runs, the selected slot paints exactly what a PNG's
	// does: the picture at its centre and the tint beside it.
	waitForPictureBitmap(t, h)
	h.frame()
	if !h.e.blockSelected(h.e.leafAt(imageAt)) {
		t.Fatal("the running animation dropped the block's selection")
	}
	gifSlot, ok := h.e.pictureSlotBox(h.e.leafAt(imageAt))
	if !ok {
		t.Fatal("the selected GIF block has no slot")
	}
	gifImg := h.tt.Image()
	gifCentre := rgbaAt(gifImg, int(gifSlot.X+gifSlot.W/2), int(gifSlot.Y+gifSlot.H/2))
	gifEdge := rgbaAt(gifImg, int(gifSlot.X)+8, int(gifSlot.Y+gifSlot.H/2))

	png, pngAt := pictureBlockHarness(t, 160, 80, VimWalkLines)
	pngHit := png.e.imageHits[0]
	png.tt.ClickAt(png.e.elemRect.X+pngHit.box.X+pngHit.box.W/2, png.e.elemRect.Y+pngHit.box.Y+pngHit.box.H/2)
	png.frame()
	pngSlot, ok := png.e.pictureSlotBox(png.e.leafAt(pngAt))
	if !ok {
		t.Fatal("the selected PNG block has no slot")
	}
	pngImg := png.tt.Image()
	pngCentre := rgbaAt(pngImg, int(pngSlot.X+pngSlot.W/2), int(pngSlot.Y+pngSlot.H/2))
	pngEdge := rgbaAt(pngImg, int(pngSlot.X)+8, int(pngSlot.Y+pngSlot.H/2))

	if gifCentre != pngCentre || gifCentre != ui.RGB(pictureInk.R, pictureInk.G, pictureInk.B) {
		t.Fatalf("the selected GIF paints its centre %+v, the PNG %+v, the picture %+v", gifCentre, pngCentre, pictureInk)
	}
	wantTint := over(png.e.lk.accent.Alpha(imageSlotSelectionFill), theme.Slot(png.e.lk.dark))
	if gifEdge != pngEdge || !nearColor(gifEdge, wantTint, 2) {
		t.Fatalf("the selected GIF paints its slot edge %+v, the PNG %+v, want the tint %+v", gifEdge, pngEdge, wantTint)
	}
}
