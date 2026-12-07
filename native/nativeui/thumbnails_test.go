package nativeui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"muse/platform/filesystem/imagecache"
	"muse/platform/filesystem/imagefiles"
)

// TestTheAppReusesPersistedThumbnailsAcrossAppInstances: the composition
// root's ThumbnailCache reaches the store, so a second app over the same
// cache root draws the picture without a cold decode. This is the persistence
// the sidebar and tabs get between launches.
func TestTheAppReusesPersistedThumbnailsAcrossAppInstances(t *testing.T) {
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

	cache := imagecache.NewThumbnailStore(t.TempDir(), 1<<20)
	deps := Dependencies{ImageLocalFiles: imagefiles.New(), ThumbnailCache: cache}
	first := NewWithDependencies(deps)
	deadline := time.Now().Add(5 * time.Second)
	for first.thumbnailFor(path) == nil {
		if time.Now().After(deadline) {
			t.Fatal("the first app never produced a thumbnail")
		}
		time.Sleep(time.Millisecond)
	}
	if got := first.thumbnailStore().Stats().Decodes; got != 1 {
		t.Fatalf("first app cold decodes = %d, want 1", got)
	}

	second := NewWithDependencies(deps)
	deadline = time.Now().Add(5 * time.Second)
	for second.thumbnailFor(path) == nil {
		if time.Now().After(deadline) {
			t.Fatal("the second app never drew the persisted thumbnail")
		}
		time.Sleep(time.Millisecond)
	}
	stats := second.thumbnailStore().Stats()
	if stats.Decodes != 0 || stats.DiskHits != 1 {
		t.Fatalf("second app stats = %+v, want one persistent hit and no cold decode", stats)
	}
}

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
