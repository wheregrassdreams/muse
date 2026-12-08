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
// Bitmap, Advance and the path fallbacks must be called on the UI thread, as
// drawing is.
package imagebitmap

import (
	"container/list"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/markdown/images"
)

// budgetBytes bounds the pixels the shared bitmaps keep reachable. It is the
// page's own working set: a few display-width pictures, a card's thumbnails,
// and the same picture at one or two widths, so switching surfaces does not
// evict the texture that is still on screen.
const budgetBytes = 64 << 20

// DefaultDeviceScale is the density a picture is decoded for before the
// window's first measured frame, and in headless surfaces that never report
// one. Two keeps the common Retina display at its native resolution; the
// shell replaces it with the window's own scale as soon as a frame draws.
const DefaultDeviceScale float32 = 2

// The scale is clamped to the displays the app runs on: below 1 the decoder
// would discard pixels a 1x display still shows, and above 4 no shipped
// display draws more.
const (
	minDeviceScale float32 = 1
	maxDeviceScale float32 = 4
)

// deviceScale holds the device pixels one DIP is decoded for, as float32
// bits. It is atomic because a draw frame writes it while preview workers may
// read it; the UI thread is still the only reader in practice.
var deviceScale atomic.Uint32

func init() { deviceScale.Store(math.Float32bits(DefaultDeviceScale)) }

// DeviceScale returns the device pixels one DIP is decoded for.
func DeviceScale() float32 { return math.Float32frombits(deviceScale.Load()) }

// SetDeviceScale tells the cache how many device pixels a DIP covers on the
// window that is drawing, clamped to the range displays use. It returns
// whether the value changed: a caller that redraws on a change must ignore the
// unchanged answer, or a window that draws at 2x would repaint every frame.
// Changes smaller than 0.01 are ignored so a scale reported with float noise
// cannot start a decode.
func SetDeviceScale(scale float32) bool {
	if !(scale > 0) {
		return false
	}
	scale = min(max(scale, minDeviceScale), maxDeviceScale)
	previous := DeviceScale()
	if math.Abs(float64(scale-previous)) < 0.01 {
		return false
	}
	deviceScale.Store(math.Float32bits(scale))
	return true
}

// TargetWidth returns the device-pixel decode width for a picture drawn in a
// dipWidth-DIP box. It is the single display-width policy for page pictures,
// cards and previews: decode what can be shown, never the source's plane. The
// density is the window's scale, so a 1x display decodes a quarter of the
// pixels a hardcoded 2x did, and a 3x display stops being soft.
//
// The answer is one canonical ladder bucket (images.DisplayWidthBucket), not
// the box's exact pixels: two surfaces at nearly the same width — a hover card
// and a tab preview, the editor page and an image document — then decode once
// and share the loader's cache entry. The bucket is never narrower than the
// box, so drawing never upscales. Zero stays zero, the source size, which only
// "view original" asks for.
func TargetWidth(dipWidth float32) int {
	if dipWidth <= 0 {
		return 0
	}
	return images.DisplayWidthBucket(int(math.Ceil(float64(dipWidth) * float64(DeviceScale()))))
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

// fallbackBudgetBytes bounds the last-good pictures kept per path. A fallback
// pins the same renderer texture the asset cache may already hold, not a copy,
// so this budget is about how long a picture may outlive its asset, not about
// extra pixels. It is a variable so tests can exercise the eviction with small
// pictures instead of allocating the production working set.
var fallbackBudgetBytes int64 = 32 << 20

type fallbackEntry struct {
	path   string
	bitmap *ui.Bitmap
	bytes  int64
	elem   *list.Element
}

var shared = struct {
	sync.Mutex
	entries map[*images.Asset]*entry
	lru     list.List
	bytes   int64
	// fallbacks remembers the last pixels painted for a resolved picture path.
	// The asset cache is keyed by asset, and a width or scale change makes a
	// new one, so it cannot answer "what did this file look like a moment
	// ago?"; a page keeping its last good picture until the replacement
	// arrives is exactly that question.
	fallbacks     map[string]*fallbackEntry
	fallbackLRU   list.List
	fallbackBytes int64
}{
	entries:   make(map[*images.Asset]*entry),
	fallbacks: make(map[string]*fallbackEntry),
}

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

// RememberFallback records bitmap as the last pixels painted for path. A
// surface calls it when it shows a bitmap, so a later frame whose asset is
// pending at a new decode width can keep drawing the old picture instead of
// its skeleton. The path is the resolved source, so a fallback can only ever
// be drawn for the picture that produced it. Recording the same bitmap again
// is one map lookup and a list move; it is not an upload or an allocation.
func RememberFallback(path string, bitmap *ui.Bitmap) {
	if path == "" || bitmap == nil {
		return
	}
	weight := bitmapBytes(bitmap)
	if weight == 0 || weight > maxEntryBytes {
		return
	}
	shared.Lock()
	defer shared.Unlock()
	if e := shared.fallbacks[path]; e != nil {
		if e.bitmap == bitmap {
			shared.fallbackLRU.MoveToFront(e.elem)
			return
		}
		shared.fallbackBytes += weight - e.bytes
		e.bitmap, e.bytes = bitmap, weight
		shared.fallbackLRU.MoveToFront(e.elem)
	} else {
		e := &fallbackEntry{path: path, bitmap: bitmap, bytes: weight}
		e.elem = shared.fallbackLRU.PushFront(e)
		shared.fallbacks[path] = e
		shared.fallbackBytes += weight
	}
	evictFallbackLocked()
}

// Fallback returns the last bitmap shown for path, or nil when the picture has
// not been painted yet. The bitmap is borrowed: the caller draws it and does
// not own or modify it. Reading it keeps the entry warm, so a page that is
// resizing pins the pictures it is drawing.
func Fallback(path string) *ui.Bitmap {
	if path == "" {
		return nil
	}
	shared.Lock()
	defer shared.Unlock()
	e := shared.fallbacks[path]
	if e == nil {
		return nil
	}
	shared.fallbackLRU.MoveToFront(e.elem)
	return e.bitmap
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

// evictFallbackLocked bounds the last-good pictures. It keeps at least one,
// like the asset cache does: the picture being replaced is the one the page is
// drawing right now.
func evictFallbackLocked() {
	for shared.fallbackBytes > fallbackBudgetBytes && shared.fallbackLRU.Len() > 1 {
		back := shared.fallbackLRU.Back()
		e := back.Value.(*fallbackEntry)
		shared.fallbackLRU.Remove(back)
		delete(shared.fallbacks, e.path)
		shared.fallbackBytes -= e.bytes
	}
}
