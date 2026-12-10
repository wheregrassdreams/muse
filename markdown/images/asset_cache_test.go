package images

import (
	"image"
	"testing"
)

func TestAssetCacheEvictsLRUAndEnforcesCompletedWeight(t *testing.T) {
	c := NewAssetCache(10)
	a := &Asset{}
	b := &Asset{}
	c.StoreIfAbsent(&AssetCacheEntry{Key: AssetKey{Kind: AssetFile, Value: "a"}, Asset: a, Weight: 6})
	c.StoreIfAbsent(&AssetCacheEntry{Key: AssetKey{Kind: AssetFile, Value: "b"}, Asset: b, Weight: 6})
	if _, ok := c.Load(AssetKey{Kind: AssetFile, Value: "a"}); ok {
		t.Fatal("least-recently-used entry survived eviction")
	}
	if got, ok := c.Load(AssetKey{Kind: AssetFile, Value: "b"}); !ok || got.Asset != b {
		t.Fatal("most-recently-used entry was evicted")
	}
	if n, w := c.Stats(); n != 1 || w != 6 {
		t.Fatalf("cache stats=(%d,%d), want (1,6)", n, w)
	}

	key := AssetKey{Kind: AssetData, Value: "oversized"}
	large := &Asset{}
	c.StoreIfAbsent(&AssetCacheEntry{Key: key, Asset: large, Weight: 1, Pinned: true, Cacheable: true})
	c.Finish(key, large, 11)
	if _, ok := c.Load(key); ok {
		t.Fatal("completed oversized asset stayed cached")
	}
}

func TestEstimateRetainedBytesIncludesDecodedAndAnimationBudget(t *testing.T) {
	frame := image.NewRGBA(image.Rect(0, 0, 10, 5))
	if got := EstimateRetainedBytes(10, []image.Image{frame}, image.Point{}, nil); got != 10+10*5*4 {
		t.Fatalf("static weight=%d", got)
	}
}

// TestEstimateRetainedBytesChargesDecodedStillAtGoRGBA pins the 4 B/px RGBA
// accounting: a still is charged one Go pixel buffer, not the old 4 B/px Go
// copy plus a renderer copy (the texture budget is imagebitmap's).
func TestEstimateRetainedBytesChargesDecodedStillAtGoRGBA(t *testing.T) {
	frame := image.NewRGBA(image.Rect(0, 0, 100, 50))
	got := EstimateRetainedBytes(10, []image.Image{frame}, image.Point{}, nil)
	if want := int64(10 + 100*50*4); got != want {
		t.Fatalf("still 100x50 weight=%d, want %d (4 B/px plus key bytes)", got, want)
	}
}

// TestAssetCacheFitsTwiceAsManyStillsAsBefore shows the capacity intent of the
// 4 B/px accounting with a page-sized still. 1200x900 RGBA is 4,320,000 bytes;
// under the old 8 B/px estimate each entry weighed 8,640,000, so a 17,280,000
// byte cache held two. At the truthful weight it holds four.
func TestAssetCacheFitsTwiceAsManyStillsAsBefore(t *testing.T) {
	const (
		w, h      = 1200, 900
		oldWeight = int64(w * h * 8)
		newWeight = int64(w * h * 4)
	)
	frame := image.NewRGBA(image.Rect(0, 0, w, h))
	weight := EstimateRetainedBytes(0, []image.Image{frame}, image.Point{}, nil)
	if weight != newWeight {
		t.Fatalf("page still weight=%d, want %d", weight, newWeight)
	}
	if oldWeight != 2*newWeight {
		t.Fatalf("test premise: old weight %d is not twice %d", oldWeight, newWeight)
	}
	// The budget holds four new-weight page stills, or two old-weight ones.
	c := NewAssetCache(4 * newWeight)
	for i := 0; i < 4; i++ {
		asset := &Asset{}
		key := AssetKey{Kind: AssetFile, Value: string(rune('a' + i))}
		c.StoreIfAbsent(&AssetCacheEntry{Key: key, Asset: asset, Weight: newWeight})
	}
	if entries, got := c.Stats(); entries != 4 || got != 4*newWeight {
		t.Fatalf("cache stats=(%d,%d), want (4,%d)", entries, got, 4*newWeight)
	}
	// The same budget at the old charge would hold only two (4*new/2*new).
	if oldFit := (4 * newWeight) / oldWeight; oldFit != 2 {
		t.Fatalf("test premise: old accounting fit %d entries, want 2", oldFit)
	}
}

// TestAssetCacheDropsAnOversizedFinishedAsset: Finish is the policy point for
// the single-entry cap. The asset is still handed back to its caller, but the
// LRU keeps neither it nor its weight, and the entries already retained stay.
func TestAssetCacheDropsAnOversizedFinishedAsset(t *testing.T) {
	c := NewAssetCache(64 << 20)
	small := &Asset{}
	smallKey := AssetKey{Kind: AssetFile, Value: "small"}
	c.StoreIfAbsent(&AssetCacheEntry{Key: smallKey, Asset: small, Weight: 100})

	large := &Asset{}
	largeKey := AssetKey{Kind: AssetFile, Value: "large"}
	entry := &AssetCacheEntry{Key: largeKey, Asset: large, Weight: 1, Pinned: true, Cacheable: true}
	c.StoreIfAbsent(entry)
	if retained := c.Finish(largeKey, large, maxRetainedAssetBytes+1); retained {
		t.Fatal("Finish retained an asset over the single-entry cap")
	}
	if _, ok := c.Load(largeKey); ok {
		t.Fatal("oversized asset stayed in the decoded LRU")
	}
	if entries, weight := c.Stats(); entries != 1 || weight != 100 {
		t.Fatalf("cache stats=(%d,%d), want the small entry untouched at (1,100)", entries, weight)
	}
	if got, ok := c.Load(smallKey); !ok || got.Asset != small {
		t.Fatal("declining the oversized asset evicted a small entry")
	}
}

// TestAssetCacheDropsAnOversizedStillButReturnsUsableAsset: a still large
// enough to cross the single-entry cap is still a complete Asset; the cache
// only declines to retain it. This is the caller-visible contract that keeps a
// large preview drawable while the page's smaller entries stay resident.
func TestAssetCacheDropsAnOversizedStillButReturnsUsableAsset(t *testing.T) {
	const w, h = 2100, 2100
	frame := image.NewRGBA(image.Rect(0, 0, w, h))
	weight := EstimateRetainedBytes(8, []image.Image{frame}, image.Point{}, nil)
	if weight <= maxRetainedAssetBytes {
		t.Fatalf("test premise: still weight %d is under the %d cap", weight, maxRetainedAssetBytes)
	}
	asset := &Asset{loaded: true, current: frame, frames: []image.Image{frame}}
	c := NewAssetCache(64 << 20)
	key := AssetKey{Kind: AssetFile, Value: "large-still"}
	c.StoreIfAbsent(&AssetCacheEntry{Key: key, Asset: asset, Weight: 1, Pinned: true, Cacheable: true})
	if c.Finish(key, asset, weight) {
		t.Fatal("Finish retained a still over the single-entry cap")
	}
	if entries, got := c.Stats(); entries != 0 || got != 0 {
		t.Fatalf("cache stats=(%d,%d), want the oversized still absent", entries, got)
	}
	if !asset.Loaded() || asset.Failed() {
		t.Fatalf("declined asset loaded=%v failed=%v, want a usable asset", asset.Loaded(), asset.Failed())
	}
	if asset.CurrentFrame() != frame {
		t.Fatal("declined asset lost the pixels its caller owns")
	}
}
