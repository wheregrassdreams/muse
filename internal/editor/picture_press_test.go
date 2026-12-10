package editor

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// assertSelectedPictureSlot pins the paints a selected picture block wears:
// the accent tint on its slot and the accent outline around it.
func assertSelectedPictureSlot(t *testing.T, h *harness, at int) {
	t.Helper()
	_, slot, _, ok := h.e.pictureGeometry(h.e.leafAt(at))
	if !ok {
		t.Fatalf("the picture block has no slot")
	}
	s := screenBox(h, slot)
	img := h.tt.Image()
	wantFill := over(h.e.lk.accent.Alpha(imageSlotSelectionFill), theme.Slot(h.e.lk.dark))
	if got := rgbaAt(img, int(s.X)+8, int(s.Y+s.H/2)); !nearColor(got, wantFill, 3) {
		t.Fatalf("the selected slot's fill = %+v, want %+v (slot %+v)", got, wantFill, s)
	}
	wantBorder := over(h.e.lk.accent.Alpha(imageSlotSelectionBorder), theme.Slot(h.e.lk.dark))
	found := false
	for x := int(math.Round(float64(s.X))) - 1; x <= int(math.Round(float64(s.X)))+2; x++ {
		if nearColor(rgbaAt(img, x, int(s.Y+s.H/2)), wantBorder, 12) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("no accent outline on the picture slot %+v, want %+v", s, wantBorder)
	}
}

// TestAPictureBlockSelectsWhateverItsPixels: the block's face is a press on
// it, whatever its bitmap is doing. A pending decode, a failed asset, a
// missing file and a format nothing decodes all select the block, and the
// preview stays a deliberate double-click.
func TestAPictureBlockSelectsWhateverItsPixels(t *testing.T) {
	broken := []byte("this is not a picture")
	for _, tc := range []struct {
		name    string
		embed   string
		file    string
		data    []byte
		pending bool
	}{
		{"pending animated gif", "![[animation.gif]]", "", nil, true},
		{"failed decode", "![broken](broken.png)", "broken.png", broken, false},
		{"missing file", "![[missing.png]]", "", nil, false},
		{"heic", "![[a.heic]]", "a.heic", broken, false},
		{"tiff", "![[a.tiff]]", "a.tiff", broken, false},
		{"ico", "![[a.ico]]", "a.ico", broken, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.pending {
				dir, _ = writeAnimatedGIF(t, 160, 80, 3, pictureInk)
			} else if tc.file != "" {
				if err := os.WriteFile(filepath.Join(dir, tc.file), tc.data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			src := "before\n\n" + tc.embed + "\n\nafter"
			var previewed string
			h := newHarness(t, src)
			opts := h.e.Options()
			opts.BaseDir = dir
			opts.OnImagePreview = func(path string) { previewed = path }
			h.e.SetOptions(opts)
			h.frame()
			h.frame()
			if len(h.e.imageHits) == 0 {
				t.Fatalf("the picture is not painted; source=%q", src)
			}
			at := strings.Index(src, tc.embed)
			hit := h.e.imageHits[0]
			if tc.pending {
				// The decode queue has not composed the first frame yet.
				hit.obj.bmp = nil
				if hit.obj.mediaImage != nil {
					hit.obj.mediaImage.Bitmap = nil
				}
			}
			x, y := h.e.elemRect.X+hit.box.X+hit.box.W/2, h.e.elemRect.Y+hit.box.Y+hit.box.H/2
			h.tt.ClickAt(x, y)
			h.frame()
			if previewed != "" {
				t.Fatalf("a press opened the preview %q instead of selecting", previewed)
			}
			if !h.e.blockSelected(h.e.leafAt(at)) {
				t.Fatalf("a press did not select the picture block; source=%q", src)
			}
			assertSelectedPictureSlot(t, h, at)

			// The second click of a double-click is the preview's way in; the
			// toolkit counts it, the editor asks for it.
			hit = h.e.imageHits[0]
			x, y = h.e.elemRect.X+hit.box.X+hit.box.W/2, h.e.elemRect.Y+hit.box.Y+hit.box.H/2
			h.tt.ClickAt(x, y)
			h.frame()
			if previewed != hit.obj.imagePath {
				t.Fatalf("double-click opened %q, want %q", previewed, hit.obj.imagePath)
			}
			if h.e.Source() != src {
				t.Fatalf("previewing changed the source: %q", h.e.Source())
			}
		})
	}
}
