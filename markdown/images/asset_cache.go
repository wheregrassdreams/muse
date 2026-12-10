package images

import (
	"container/list"
	"image"
	"image/gif"
	"sync"
)

// AssetKeyKind identifies a normalized image source for decoded asset reuse.
type AssetKeyKind uint8

const (
	AssetFile AssetKeyKind = iota + 1
	AssetRemote
	AssetData
)

// AssetKey identifies a local, remote, or embedded image source. Width is the
// display-width bucket the pixels were decoded for, zero for source size, so
// a card's picture and the same picture on a document page are separate
// entries instead of evicting each other. StillOnly separates a card's
// one-frame decode of an animated GIF from the editor's full animation.
type AssetKey struct {
	Kind      AssetKeyKind
	Value     string
	Width     int
	StillOnly bool
}

// SourceIdentity coalesces concurrent data URL requests without cloning large
// Markdown substrings into cache keys.
type SourceIdentity struct {
	Data      *byte
	Length    int
	Width     int
	StillOnly bool
}

// AssetCacheEntry is an opaque decoded asset retained by the feature cache.
// Value is intentionally renderer-neutral to avoid a dependency on MyGo.
type AssetCacheEntry struct {
	Key       AssetKey
	Asset     *Asset
	ModTime   int64
	Size      int64
	Weight    int64
	Pinned    bool
	Cacheable bool
	Source    SourceIdentity
}

// maxRetainedAssetBytes is the largest single asset the shared decoded LRU
// keeps. The LRU's budget is a working set (a page column, a few cards), not
// one picture: a 2x page image is ~6 MiB of RGBA, a 3x page image ~13 MiB, but
// a full-window preview can be 18-25 MiB and would evict every page entry to
// stay resident. A preview that is larger than this is still returned to the
// caller that decoded it; only the shared cache declines to own it, so it
// re-decodes when reopened instead of pushing several page images out. The
// matching renderer-texture policy lives in imagebitmap (maxEntryBytes).
const maxRetainedAssetBytes = 16 << 20

// AssetCache is a bounded LRU shared by image renderers. In-flight entries may
// be pinned; completion updates their estimated retained pixel weight.
type AssetCache struct {
	mu          sync.Mutex
	max, weight int64
	entries     map[AssetKey]*list.Element
	sources     map[SourceIdentity]*list.Element
	lru         list.List
}

func NewAssetCache(maxBytes int64) *AssetCache {
	return &AssetCache{max: maxBytes, entries: make(map[AssetKey]*list.Element), sources: make(map[SourceIdentity]*list.Element)}
}

func (c *AssetCache) Load(key AssetKey) (*AssetCacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	c.lru.MoveToFront(e)
	return e.Value.(*AssetCacheEntry), true
}
func (c *AssetCache) LoadSource(key SourceIdentity) (*AssetCacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.sources[key]
	if !ok {
		return nil, false
	}
	c.lru.MoveToFront(e)
	return e.Value.(*AssetCacheEntry), true
}
func (c *AssetCache) StoreIfAbsent(entry *AssetCacheEntry) (*AssetCacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.entries[entry.Key]; ok {
		c.lru.MoveToFront(e)
		return e.Value.(*AssetCacheEntry), true
	}
	e := c.lru.PushFront(entry)
	c.entries[entry.Key] = e
	if entry.Source.Data != nil {
		c.sources[entry.Source] = e
	}
	c.weight += entry.Weight
	c.evictLocked()
	return entry, false
}
func (c *AssetCache) Replace(entry *AssetCacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.entries[entry.Key]; ok {
		old := e.Value.(*AssetCacheEntry)
		c.weight -= old.Weight
		if old.Source.Data != nil {
			delete(c.sources, old.Source)
		}
		e.Value = entry
		c.lru.MoveToFront(e)
	} else {
		e := c.lru.PushFront(entry)
		c.entries[entry.Key] = e
	}
	if entry.Source.Data != nil {
		c.sources[entry.Source] = c.entries[entry.Key]
	}
	c.weight += entry.Weight
	c.evictLocked()
}

// Finish settles a pinned in-flight entry with its decoded weight. It reports
// whether the entry stayed in the shared LRU. A false result means the caller
// still owns asset (it is loaded and usable) but the cache is not retaining it:
// the source was not cacheable, the entry was superseded, or one asset's weight
// exceeded maxRetainedAssetBytes. The oversized check runs before the weight is
// applied so declining the entry cannot evict the entries already retained.
func (c *AssetCache) Finish(key AssetKey, asset *Asset, weight int64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok {
		return false
	}
	entry := e.Value.(*AssetCacheEntry)
	if entry.Asset != asset {
		return false
	}
	if entry.Source.Data != nil {
		delete(c.sources, entry.Source)
		entry.Source = SourceIdentity{}
	}
	if !entry.Cacheable || weight > maxRetainedAssetBytes {
		c.removeLocked(e)
		return false
	}
	c.weight += weight - entry.Weight
	entry.Weight, entry.Pinned = weight, false
	c.evictLocked()
	e, ok = c.entries[key]
	return ok && e.Value.(*AssetCacheEntry).Asset == asset
}
func (c *AssetCache) Delete(key AssetKey) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.entries[key]; ok {
		c.removeLocked(e)
	}
}
func (c *AssetCache) Stats() (int, int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries), c.weight
}

func (c *AssetCache) evictLocked() {
	for c.weight > c.max {
		var victim *list.Element
		for e := c.lru.Back(); e != nil; e = e.Prev() {
			if !e.Value.(*AssetCacheEntry).Pinned {
				victim = e
				break
			}
		}
		if victim == nil {
			return
		}
		c.removeLocked(victim)
	}
}
func (c *AssetCache) removeLocked(e *list.Element) {
	entry := e.Value.(*AssetCacheEntry)
	delete(c.entries, entry.Key)
	if entry.Source.Data != nil {
		delete(c.sources, entry.Source)
	}
	c.weight -= entry.Weight
	c.lru.Remove(e)
}

// EstimateRetainedBytes estimates a decoded source's retained weight for the
// decoded-asset LRU. It counts only memory the decoded Asset owns: still frames
// are canonicalRGBA pixel buffers at 4 bytes per pixel, and an animated GIF
// keeps its indexed source frames plus the compositor's canvases (20 bytes per
// logical-screen pixel, five RGBA canvas-equivalents). Renderer textures are a
// separate budget: imagebitmap accounts the GPU bitmap's 4/3 bytes per pixel
// and must not be added here, or one decoded picture is charged twice.
// bitmapSize is an explicit extra allocation for a caller that models one; the
// loader passes the zero point, so the decoded cache charges Go pixels only.
func EstimateRetainedBytes(encodedKeyBytes int, frames []image.Image, bitmapSize image.Point, animation *gif.GIF) int64 {
	weight := int64(encodedKeyBytes)
	if bitmapSize.X > 0 && bitmapSize.Y > 0 {
		weight += int64(bitmapSize.X) * int64(bitmapSize.Y) * 4
	}
	if animation != nil {
		var indexed int64
		for _, f := range animation.Image {
			if f != nil {
				b := f.Bounds()
				indexed += int64(b.Dx()) * int64(b.Dy())
			}
		}
		return weight + indexed + int64(animation.Config.Width)*int64(animation.Config.Height)*20
	}
	for _, f := range frames {
		if f != nil {
			b := f.Bounds()
			weight += int64(b.Dx()) * int64(b.Dy()) * 4
		}
	}
	return weight
}
