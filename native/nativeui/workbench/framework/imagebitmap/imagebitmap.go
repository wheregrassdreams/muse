// Package imagebitmap owns the two image-resource policies every surface
// shares: the device density a picture is decoded for, and the one MyGo bitmap
// per decoded image asset that every view of it draws.
//
// Decoding already runs off the UI thread (markdown/images), but a bitmap is a
// renderer resource: ui.NewBitmap converts the frame and the renderer uploads a
// texture the first time the UI thread draws it. A bitmap built per view made a
// page upload one texture for each placement of the same picture, made a view
// rebuilt after a load put the picture on the GPU again, and made a preview
// card whose adapter was collected between frames upload its picture again
// after every GC. This cache keeps the bitmap across frames, bounded by the
// pixels it keeps reachable, so a rebuild reuses the texture.
//
// Bitmap and Advance must be called on the UI thread, as drawing is.
package imagebitmap

import (
	"container/list"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"muse/markdown/images"
)

// budgetBytes bounds the pixels the shared bitmaps keep reachable. It is the
// page's own working set: a few display-width pictures, a card's thumbnails,
// and the same picture at one or two widths, so switching surfaces does not
// evict the texture that is still on screen.
const budgetBytes = 64 << 20

// DevicePixelsPerDIP is the density a picture is decoded for. It is the one
// place the app states the assumption; a surface that actually knows the
// window's scale should pass its own width instead of reading this.
const DevicePixelsPerDIP = 2

// TargetWidth returns the device-pixel width a picture drawn in a dipWidth-DIP
// box needs. It is the single display-width policy for page pictures, cards
// and thumbnails: decode what can be shown, never the source's plane.
func TargetWidth(dipWidth float32) int {
	if dipWidth <= 0 {
		return 0
	}
	return int(math.Ceil(float64(dipWidth) * DevicePixelsPerDIP))
}

// levelShare accounts for the halved levels ui.Bitmap makes when it draws a
// picture smaller: together they add at most a third of the base pixels.
const levelShare = 4

// maxEntryBytes keeps one unusually large picture from evicting every card's
// thumbnail and from lingering after the surface that showed it closes. Such a
// bitmap is still returned to the caller that holds it; only the shared cache
// declines to own it.
const maxEntryBytes = 32 << 20

type entry struct {
	asset   *images.Asset
	bitmap  *ui.Bitmap
	version uint64
	bytes   int64
	elem    *list.Element
}

var shared = struct {
	sync.Mutex
	entries map[*images.Asset]*entry
	lru     list.List
	bytes   int64
}{entries: make(map[*images.Asset]*entry)}

// Bitmap returns the bitmap showing asset's current frame. current, when the
// caller already holds a bitmap for this asset, is adopted instead of building
// a second one; that keeps a view that outlives an eviction from re-uploading
// its picture. It returns nil before a frame is published.
func Bitmap(asset *images.Asset, current *ui.Bitmap, currentVersion uint64) (*ui.Bitmap, uint64) {
	if asset == nil {
		return nil, 0
	}
	version := asset.FrameVersion()
	if version == 0 {
		return nil, 0
	}
	shared.Lock()
	if e := shared.entries[asset]; e != nil {
		if e.version == version {
			shared.lru.MoveToFront(e.elem)
			bitmap := e.bitmap
			shared.Unlock()
			return bitmap, version
		}
		shared.Unlock()
	} else {
		shared.Unlock()
	}
	// A caller that already holds this frame (a view that outlived an
	// eviction, or a picture too large for the cache) keeps its bitmap.
	if current != nil && currentVersion == version {
		return current, version
	}
	frame := asset.CurrentFrame()
	if frame == nil {
		return nil, version
	}
	bitmap := current
	if bitmap == nil {
		bitmap = ui.NewBitmap(frame)
	} else {
		bitmap.Update(frame)
	}
	weight := bitmapBytes(bitmap)
	if weight > maxEntryBytes {
		forget(asset)
		return bitmap, version
	}
	shared.Lock()
	if e := shared.entries[asset]; e != nil {
		shared.bytes += weight - e.bytes
		e.bitmap, e.version, e.bytes = bitmap, version, weight
		shared.lru.MoveToFront(e.elem)
	} else {
		e := &entry{asset: asset, bitmap: bitmap, version: version, bytes: weight}
		e.elem = shared.lru.PushFront(e)
		shared.entries[asset] = e
		shared.bytes += e.bytes
	}
	evictLocked()
	shared.Unlock()
	return bitmap, version
}

// forget drops an asset's cache entry, if any.
func forget(asset *images.Asset) {
	shared.Lock()
	defer shared.Unlock()
	if e := shared.entries[asset]; e != nil {
		shared.lru.Remove(e.elem)
		delete(shared.entries, asset)
		shared.bytes -= e.bytes
	}
}

// Advance publishes the first frame of a still picture, or moves an animation
// to the frame due at now, and returns its bitmap.
func Advance(asset *images.Asset, current *ui.Bitmap, currentVersion uint64, now time.Time) (*ui.Bitmap, uint64, time.Duration) {
	if asset == nil {
		return nil, 0, 0
	}
	next, _ := asset.Advance(now)
	bitmap, version := Bitmap(asset, current, currentVersion)
	return bitmap, version, next
}

// Still publishes the one frame a still surface shows: the first frame of a
// picture, without moving an animation's clock. A card, a thumbnail or a tab
// preview is a photograph of a note, not a player.
func Still(asset *images.Asset, current *ui.Bitmap, currentVersion uint64) (*ui.Bitmap, uint64) {
	if asset == nil {
		return nil, 0
	}
	if asset.CurrentFrame() == nil {
		asset.Advance(time.Now())
	}
	return Bitmap(asset, current, currentVersion)
}

// Stats reports the shared bitmaps and the pixels they keep reachable.
func Stats() (entries int, bytes int64) {
	shared.Lock()
	defer shared.Unlock()
	return shared.lru.Len(), shared.bytes
}

func bitmapBytes(bitmap *ui.Bitmap) int64 {
	if bitmap == nil {
		return 0
	}
	w, h := bitmap.Size()
	if w <= 0 || h <= 0 {
		return 0
	}
	return int64(w) * int64(h) * 4 * levelShare / 3
}

func evictLocked() {
	for shared.bytes > budgetBytes && shared.lru.Len() > 1 {
		back := shared.lru.Back()
		e := back.Value.(*entry)
		shared.lru.Remove(back)
		delete(shared.entries, e.asset)
		shared.bytes -= e.bytes
	}
}
