package media

import (
	"unsafe"

	"github.com/wheregrassdreams/tarn/internal/markdown/images"
)

// DataImageAssets retains non-cacheable data URL assets for one document
// revision. It prevents a view rebuild after asynchronous decode from starting
// another decode of the same large source. The owning editor controls the
// revision boundary and invokes it on the UI thread.
type DataImageAssets struct {
	revision uint64
	items    map[dataImageAssetKey]*images.Asset
}

type dataImageAssetKey struct {
	data *byte
	len  int
	// width is the display-width bucket, the same step the loader caches a
	// decode under: two raw target widths that round to one decode must share
	// one retained asset instead of memorizing the other width's pixels.
	width int
}

// ResetForRevision releases assets retained for the previous source revision.
func (c *DataImageAssets) ResetForRevision(revision uint64) {
	if c == nil || c.revision == revision {
		return
	}
	clear(c.items)
	c.items = nil
	c.revision = revision
}

// Load reuses an asset by source identity, retaining only the string header's
// backing pointer and length rather than another copy of a potentially large
// base64 URL. The source owner must keep src alive for the duration of the
// document revision.
func (c *DataImageAssets) Load(src string, options images.LoadOptions, onSize, onLoad func()) *images.Asset {
	if c == nil {
		return images.Load(src, options, onSize, onLoad)
	}
	key := dataImageAssetKey{
		data:  unsafe.StringData(src),
		len:   len(src),
		width: images.DisplayWidthBucket(options.TargetWidth),
	}
	if asset := c.items[key]; asset != nil {
		return asset
	}
	asset := images.Load(src, options, onSize, onLoad)
	// A width change inside the loader's settle window is served the previous
	// width's pixels until the settled decode publishes. Those pixels are not
	// this width's decode, so memorizing them under key would make every later
	// relayout paint them as if the new width had settled. Leave the width
	// unretained: the next load re-enters the loader, which by then returns the
	// settled asset for this width (in flight or decoded).
	if c.retains(asset) {
		if c.items == nil {
			c.items = make(map[dataImageAssetKey]*images.Asset)
		}
		c.items[key] = asset
	}
	return asset
}

// retains reports whether asset may be memorized for the width being loaded.
// An asset already retained for a different display width can only come from
// the loader's lazy-width reuse, never from a decode of this width.
func (c *DataImageAssets) retains(asset *images.Asset) bool {
	for _, retained := range c.items {
		if retained == asset {
			return false
		}
	}
	return true
}

// Range visits currently retained assets without copying the registry.
func (c *DataImageAssets) Range(visit func(*images.Asset)) {
	if c == nil || visit == nil {
		return
	}
	for _, asset := range c.items {
		visit(asset)
	}
}

// Len reports the number of retained document-local data image assets.
func (c *DataImageAssets) Len() int {
	if c == nil {
		return 0
	}
	return len(c.items)
}
