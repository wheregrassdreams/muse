package images

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// loadDisplay loads path at width and waits for the decode.
func loadDisplay(t *testing.T, l *Loader, path string, width int) *Asset {
	t.Helper()
	loaded := make(chan struct{}, 1)
	asset := l.Load(path, LoadOptions{
		Source:      SourceOptions{LocalFiles: testLocalFiles{}},
		TargetWidth: width,
	}, nil, func() { loaded <- struct{}{} })
	if asset.Loaded() {
		// A cache hit is complete before Load returns; the completion
		// callback only runs for a decode that is still in flight.
		if asset.Failed() {
			t.Fatalf("load %s at %d: %v", path, width, asset.Failure())
		}
		return asset
	}
	waitLoaded(t, loaded)
	return asset
}

func displayFrame(t *testing.T, asset *Asset) (w, h int) {
	t.Helper()
	asset.Advance(time.Now())
	frame := asset.CurrentFrame()
	if frame == nil {
		t.Fatal("asset has no frame")
	}
	b := frame.Bounds()
	return b.Dx(), b.Dy()
}

// TestDisplayWidthCacheReusesAndInvalidates: a second card asking for the same
// picture at the same width gets the same decoded asset, and a new width or a
// new mtime is a different entry.
func TestDisplayWidthCacheReusesAndInvalidates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.jpg")
	if err := os.WriteFile(path, gradientJPEG(t, 1600, 1000), 0o600); err != nil {
		t.Fatal(err)
	}
	l := NewLoader(32 << 20)
	// This test pins the width-keyed cache itself, so opt out of the lazy
	// resize debounce; loader_settle_test covers that behaviour.
	l.setSettleWindow(0)

	first := loadDisplay(t, l, path, 400)
	// The cache decodes at the bucket's width so every request inside the
	// bucket keeps its own pixels.
	bucket := DisplayWidthBucket(400)
	if w, h := displayFrame(t, first); w != bucket || h != bucket*1000/1600 {
		t.Fatalf("first decode %dx%d, want %dx%d", w, h, bucket, bucket*1000/1600)
	}
	second := loadDisplay(t, l, path, 400)
	if second != first {
		t.Fatal("the same width decoded a second asset instead of reusing the cached one")
	}
	if w, h := displayFrame(t, second); w != bucket || h != bucket*1000/1600 {
		t.Fatalf("cached decode %dx%d, want %dx%d", w, h, bucket, bucket*1000/1600)
	}
	if hits, misses := l.HitStats(); hits != 1 || misses != 1 {
		t.Fatalf("hits/misses=%d/%d after two requests, want 1/1", hits, misses)
	}

	// A wider box is another bucket: another decode, and the old pixels stay.
	wide := loadDisplay(t, l, path, 800)
	if wide == first {
		t.Fatal("a wider target reused the narrower decoded asset")
	}
	wideBucket := DisplayWidthBucket(800)
	if w, h := displayFrame(t, wide); w != wideBucket || h != wideBucket*1000/1600 {
		t.Fatalf("wide decode %dx%d, want %dx%d", w, h, wideBucket, wideBucket*1000/1600)
	}

	// Touching the file invalidates both widths by mtime.
	later := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	replaced := loadDisplay(t, l, path, 400)
	if replaced == first {
		t.Fatal("a changed mtime reused the stale decoded asset")
	}
	if hits, misses := l.HitStats(); hits != 1 || misses != 3 {
		t.Fatalf("hits/misses=%d/%d after one reuse and three decodes, want 1/3", hits, misses)
	}
}

// TestDisplayWidthBucketSharesNearbyWidths: a card's content width moves with
// the window, so nearby widths are one decode, rounded up to stay sharp.
func TestDisplayWidthBucketSharesNearbyWidths(t *testing.T) {
	if got := DisplayWidthBucket(0); got != 0 {
		t.Fatalf("bucket(0)=%d, want 0 (source size)", got)
	}
	if got := DisplayWidthBucket(400); got != 448 {
		t.Fatalf("bucket(400)=%d, want 448", got)
	}
	if DisplayWidthBucket(400) != DisplayWidthBucket(430) {
		t.Fatal("widths inside one bucket are separate decodes")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.jpg")
	if err := os.WriteFile(path, gradientJPEG(t, 1600, 1000), 0o600); err != nil {
		t.Fatal(err)
	}
	l := NewLoader(32 << 20)
	first := loadDisplay(t, l, path, 400)
	if second := loadDisplay(t, l, path, 430); second != first {
		t.Fatal("widths inside one bucket decoded twice")
	}
}

// TestDisplayWidthCacheSecondPassIsAllHits: the grid's first pass decodes each
// picture once; a rebuild asks for the same buckets and hits for every one.
func TestDisplayWidthCacheSecondPassIsAllHits(t *testing.T) {
	dir := t.TempDir()
	var paths []string
	for _, w := range []int{320, 400, 512, 640} {
		path := filepath.Join(dir, "photo-"+strconv.Itoa(w)+".jpg")
		if err := os.WriteFile(path, gradientJPEG(t, w*3, w*2), 0o600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	l := NewLoader(32 << 20)
	for i, w := range []int{320, 400, 512, 640} {
		loadDisplay(t, l, paths[i], w)
	}
	if hits, misses := l.HitStats(); hits != 0 || misses != int64(len(paths)) {
		t.Fatalf("first pass hits/misses=%d/%d, want 0/%d", hits, misses, len(paths))
	}
	for i, w := range []int{320, 400, 512, 640} {
		loadDisplay(t, l, paths[i], w)
	}
	if hits, misses := l.HitStats(); hits != int64(len(paths)) || misses != int64(len(paths)) {
		t.Fatalf("second pass hits/misses=%d/%d, want %d/%d", hits, misses, len(paths), len(paths))
	}
}
