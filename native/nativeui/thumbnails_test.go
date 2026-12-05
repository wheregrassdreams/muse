package nativeui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"muse/platform/filesystem/imagefiles"
)

// TestTheAppCachesOneThumbnailPerImagePath: the sidebar and the tabs share the
// store, and a plain note never asks it for a picture.
func TestTheAppCachesOneThumbnailPerImagePath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "picture.png")
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for y := range 40 {
		for x := range 40 {
			img.SetRGBA(x, y, color.RGBA{R: 220, G: 30, B: 30, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	a := New()
	a.imageLocalFiles = imagefiles.New()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if a.thumbnailFor(path) != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the app never produced a thumbnail")
		}
		time.Sleep(time.Millisecond)
	}
	store := a.thumbnailStore()
	if store == nil || store.Stats().Decodes != 1 {
		t.Fatalf("store stats = %+v, want one decode", store.Stats())
	}
	if bmp := a.thumbnailFor(filepath.Join(dir, "note.md")); bmp != nil {
		t.Fatal("a Markdown note produced a thumbnail")
	}
	if got := store.Stats().Decodes; got != 1 {
		t.Fatalf("a non-image asked the loader: %d decodes", got)
	}
}
