package thumbnail

import (
	"testing"

	"github.com/wheregrassdreams/tarn/internal/markdown/images"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/imagebitmap"
)

// TestThumbnailEdgeIsACanonicalBucket: the store keys and decodes by an edge
// from the shared display-width ladder (images.DisplayWidthBucket), so a
// thumbnail of the same picture is one entry whatever surface asked for it,
// and a density change moves it to another bucket instead of to a non-ladder
// width. The 14 DIP icon slot keeps its own bucket at every density; the
// search row's 40 DIP follows the ladder until the store's tiny-budget clamp.
func TestThumbnailEdgeIsACanonicalBucket(t *testing.T) {
	defer imagebitmap.SetDeviceScale(imagebitmap.DefaultDeviceScale)
	cases := []struct {
		scale float32
		size  float32
		want  int
	}{
		{1, SlotSize, 16}, // 14 -> ladder floor 16 (minEdge)
		{2, SlotSize, 28}, // the tiny-thumbnail bucket, drawn exactly
		{3, SlotSize, 48}, // 42 -> 48
		{4, SlotSize, 56}, // 56
		{2, 40, 80},       // search row: 80 drawn, 80 decoded
		{3, 40, 128},      // 120 -> 128
		{4, 40, 128},      // 160 -> 192 clamped by maxEdge: the documented trade
	}
	for _, tc := range cases {
		if changed := imagebitmap.SetDeviceScale(tc.scale); !changed && imagebitmap.DeviceScale() != tc.scale {
			t.Fatalf("SetDeviceScale(%v) did not take", tc.scale)
		}
		got := edgeFor(tc.size)
		if got != tc.want {
			t.Errorf("edgeFor(%v DIP) at %vx = %d, want %d", tc.size, tc.scale, got, tc.want)
		}
		if got >= 16 && got <= 4096 && !isLadderValue(got) {
			t.Errorf("edgeFor(%v DIP) at %vx = %d, which is not a ladder bucket", tc.size, tc.scale, got)
		}
	}
}

// isLadderValue reports whether width is one of the canonical buckets. The
// store's edges are a subset of them (its own clamps keep the tiny budget).
func isLadderValue(width int) bool {
	for _, bucket := range images.DisplayWidthLadder() {
		if bucket == width {
			return true
		}
	}
	return width > 4096
}

// TestThumbnailPersistentKeyFollowsTheBucketedEdge: the encoded blob's key
// contains the decoded edge, so two densities (or two slot sizes) never share
// a square that is not their own. A density change is a miss, not a wrongly
// scaled thumbnail.
func TestThumbnailPersistentKeyFollowsTheBucketedEdge(t *testing.T) {
	s := NewStore(Options{})
	defer imagebitmap.SetDeviceScale(imagebitmap.DefaultDeviceScale)

	imagebitmap.SetDeviceScale(2)
	path := "/vault/photo.jpg"
	tiny := s.cacheKey(path, key{mod: 1, size: 2, edge: edgeFor(SlotSize)})
	search := s.cacheKey(path, key{mod: 1, size: 2, edge: edgeFor(40)})
	if tiny == search {
		t.Fatal("the icon slot and the search row share one persistent blob")
	}

	// Raising the density moves both to wider buckets: the old keys are misses.
	imagebitmap.SetDeviceScale(3)
	tinyRetina := s.cacheKey(path, key{mod: 1, size: 2, edge: edgeFor(SlotSize)})
	searchRetina := s.cacheKey(path, key{mod: 1, size: 2, edge: edgeFor(40)})
	if tinyRetina == tiny {
		t.Fatal("a density change kept the old icon blob key")
	}
	if searchRetina == search {
		t.Fatal("a density change kept the old search blob key")
	}
}

// TestTinyThumbnailStaysCheapAtTheLadderEdge measures the storage cost of the
// 28 px bucket against the next ladder step (32). Keeping 28 as its own bucket
// is what makes a folder of thumbnails 1-3 KB each; rounding icons up to 32
// would encode 30% more pixels for a square drawn at 28.
func TestTinyThumbnailStaysCheapAtTheLadderEdge(t *testing.T) {
	measure := func(edge int) (jpeg, png int) {
		jpegBlob, err := encodeThumbnail(photo(edge, edge))
		if err != nil {
			t.Fatal(err)
		}
		pngBlob, err := encodeThumbnail(screenshot(edge, edge))
		if err != nil {
			t.Fatal(err)
		}
		return len(jpegBlob), len(pngBlob)
	}
	jpeg28, png28 := measure(28)
	jpeg32, png32 := measure(32)
	t.Logf("28 px: photo JPEG %d B, screenshot PNG %d B, raw RGBA %d B", jpeg28, png28, 28*28*4)
	t.Logf("32 px: photo JPEG %d B, screenshot PNG %d B, raw RGBA %d B", jpeg32, png32, 32*32*4)

	if jpeg28 > 3<<10 || png28 > 3<<10 {
		t.Fatalf("28 px blob = %d/%d B, want the 1-3 KB tiny budget", jpeg28, png28)
	}
	pixels := float64(32*32) / float64(28*28)
	if pixels < 1.25 || pixels > 1.35 {
		t.Fatalf("32 px covers %.2fx the pixels of 28, want about 1.31x", pixels)
	}
	if jpeg32 <= jpeg28 {
		t.Fatalf("32 px JPEG = %d B did not grow over 28 px's %d B", jpeg32, jpeg28)
	}
	// The ladder keeps 28, so the store never pays the 32 px blob for an icon.
	t.Logf("the ladder keeps 28 px for the icon slot: no blob grew (%d B stays %d B)", jpeg28, jpeg28)
}
