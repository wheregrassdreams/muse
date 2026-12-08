package editor

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// gatedFiles holds every read until the test opens the gate, so the page can
// be painted in the state a slow disk or a busy decode queue leaves it in.
type gatedFiles struct {
	gate chan struct{}
}

func (g gatedFiles) Stat(path string) (fs.FileInfo, error) { return os.Stat(path) }
func (g gatedFiles) ReadFile(path string) ([]byte, error) {
	<-g.gate
	return os.ReadFile(path)
}
func (g gatedFiles) EvalSymlinks(path string) (string, error) { return filepath.EvalSymlinks(path) }

// TestAPendingPictureShowsASkeletonInItsBox: while a picture loads, its block
// keeps room for it and draws the quiet skeleton the previews draw, with the
// loading label, instead of an empty line. The box itself settles from the
// source's header as soon as it arrives (see
// TestLayoutStabilityPictureBoxIgnoresBitmap); this test holds that header back
// too, so it only pins the loading state's paint.
func TestAPendingPictureShowsASkeletonInItsBox(t *testing.T) {
	dir, name := writePicture(t, 300, 200, pictureInk)
	src := "before\n\n![](" + name + ")\n\nafter"
	h := newHarness(t, src)
	gate := make(chan struct{})
	opts := h.e.Options()
	opts.BaseDir, opts.ImageLocalFiles = dir, gatedFiles{gate: gate}
	h.e.SetOptions(opts)
	h.frame()

	if len(h.e.imageHits) == 0 {
		t.Fatal("the loading picture has no box")
	}
	hit := h.e.imageHits[0]
	if hit.obj == nil || hit.obj.asset == nil || hit.obj.asset.Loaded() || hit.obj.bmp != nil {
		t.Fatalf("the picture is not in its loading state: asset=%v bitmap=%v", hit.obj != nil && hit.obj.asset != nil, hit.obj != nil && hit.obj.bmp != nil)
	}
	if hit.box.W <= 0 || hit.box.H <= 0 {
		t.Fatalf("the loading picture reserved no layout: %+v", hit.box)
	}

	// Four points inside the rounded box, clear of the centred label: they
	// are one skeleton fill, and it is not the slot's own paper.
	img := h.tt.Image()
	at := func(dx, dy float32) (uint32, uint32, uint32) {
		x, y := int(h.e.elemRect.X+hit.box.X+dx), int(h.e.elemRect.Y+hit.box.Y+dy)
		r, g, b, _ := img.RGBAAt(x, y).RGBA()
		return r, g, b
	}
	r0, g0, b0 := at(hit.box.W-20, 4)
	for _, p := range [][2]float32{{20, 4}, {20, hit.box.H - 4}, {hit.box.W - 20, hit.box.H - 4}} {
		r, g, b := at(p[0], p[1])
		if r != r0 || g != g0 || b != b0 {
			t.Fatalf("the loading box is not one skeleton fill: (%d,%d,%d) vs (%d,%d,%d)", r, g, b, r0, g0, b0)
		}
	}
	// The picture replaces the skeleton when it lands.
	close(gate)
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the picture never arrived")
		}
		time.Sleep(2 * time.Millisecond)
	}
	after := h.e.imageHits[0].obj
	if after == nil || after.bmp == nil {
		t.Fatal("the picture did not replace its loading state")
	}
	if after.w <= 0 || after.h <= 0 {
		t.Fatalf("the landed picture has no box: %.1fx%.1f", after.w, after.h)
	}
	// The picture itself, not the skeleton, is on screen now.
	if _, ok := inkBounds(h.tt.Image(), ui.RGB(pictureInk.R, pictureInk.G, pictureInk.B)); !ok {
		t.Fatal("the loaded picture is not painted")
	}
}
