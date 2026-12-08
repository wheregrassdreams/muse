package markdown

import (
	"container/list"
	"image"
	"sync"
	"time"
	"weak"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/markdown/images"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/imagebitmap"
)

// ImageAsset adapts a feature-owned neutral image Asset to MyGo's Bitmap.
// The image pipeline, source cache, decode budget, and GIF clock live in
// muse/markdown/images; this type only owns the renderer bitmap handle.
type ImageAsset struct {
	core *images.Asset
	// bitmap and version are the renderer bitmap last returned for core and
	// the frame it shows. The shared imagebitmap cache owns its lifetime; the
	// fields let this adapter adopt a bitmap that outlived an eviction instead
	// of building a second one.
	bitmap  *ui.Bitmap
	version uint64
}

const maxImageAssetAdapters = 1024

type imageAssetAdapterRef struct {
	asset   weak.Pointer[images.Asset]
	wrapper weak.Pointer[ImageAsset]
}

var imageAssetAdapters = struct {
	mu      sync.Mutex
	entries map[weak.Pointer[images.Asset]]*list.Element
	lru     list.List
}{entries: make(map[weak.Pointer[images.Asset]]*list.Element)}

func wrapImageAsset(asset *images.Asset) *ImageAsset {
	if asset == nil {
		return nil
	}
	key := weak.Make(asset)
	imageAssetAdapters.mu.Lock()
	if e := imageAssetAdapters.entries[key]; e != nil {
		imageAssetAdapters.lru.MoveToFront(e)
		ref := e.Value.(*imageAssetAdapterRef)
		if wrapper := ref.wrapper.Value(); wrapper != nil && wrapper.core == asset {
			imageAssetAdapters.mu.Unlock()
			return wrapper
		}
		imageAssetAdapters.lru.Remove(e)
		delete(imageAssetAdapters.entries, key)
	}
	wrapper := &ImageAsset{core: asset}
	e := imageAssetAdapters.lru.PushFront(&imageAssetAdapterRef{asset: key, wrapper: weak.Make(wrapper)})
	imageAssetAdapters.entries[key] = e
	if imageAssetAdapters.lru.Len() > maxImageAssetAdapters {
		old := imageAssetAdapters.lru.Back()
		imageAssetAdapters.lru.Remove(old)
		delete(imageAssetAdapters.entries, old.Value.(*imageAssetAdapterRef).asset)
	}
	imageAssetAdapters.mu.Unlock()
	return wrapper
}

// LoadImageAsset returns a stable UI adapter. Source reads and decode are
// asynchronous, with renderer-neutral pixels managed by markdown/images.
func LoadImageAsset(src, baseDir string, onLoad func()) *ImageAsset {
	return LoadImageAssetWithCacheStore(src, baseDir, nil, onLoad)
}

// LoadImageAssetWithCacheStore loads a source using the application's remote
// byte cache store when it is remote.
func LoadImageAssetWithCacheStore(src, baseDir string, store images.CacheStore, onLoad func()) *ImageAsset {
	return LoadImageAssetWithSizeAndCacheStore(src, baseDir, store, nil, onLoad)
}

// LoadImageAssetWithSize calls onSize after intrinsic dimensions are known
// and before pixel decoding finishes.
func LoadImageAssetWithSize(src, baseDir string, onSize, onLoad func()) *ImageAsset {
	return LoadImageAssetWithSizeAndCacheStore(src, baseDir, nil, onSize, onLoad)
}

// LoadImageAssetWithSizeAndCacheStore combines intrinsic-size and completion
// callbacks with an optional application supplied remote cache store.
func LoadImageAssetWithSizeAndCacheStore(src, baseDir string, store images.CacheStore, onSize, onLoad func()) *ImageAsset {
	return LoadImageAssetWithLocalFiles(src, baseDir, nil, store, onSize, onLoad)
}

// LoadImageAssetWithLocalFiles loads through the supplied consumer-owned local
// file capability while keeping remote byte caching and decode in markdown/images.
// It keeps animation: the editor page and the full-window overlay are players.
func LoadImageAssetWithLocalFiles(src, baseDir string, files images.LocalFiles, store images.CacheStore, onSize, onLoad func()) *ImageAsset {
	return loadImageAsset(src, baseDir, files, store, 0, false, onSize, onLoad)
}

// LoadImageAssetForDisplay is LoadImageAssetWithLocalFiles for a still picture
// a preview draws at width device pixels: the decoded plane is reduced to that
// width on the way out, and the shared cache keys it by that width, so a card
// and the same picture at page size do not evict each other. The surface only
// ever asks for one frame, so an animated GIF's remaining frames are not
// decoded or retained (13.4 MB -> 18.8 KB for one eight-frame 800x600 GIF).
func LoadImageAssetForDisplay(src, baseDir string, width int, files images.LocalFiles, store images.CacheStore, onSize, onLoad func()) *ImageAsset {
	return loadImageAsset(src, baseDir, files, store, width, true, onSize, onLoad)
}

// LoadImageAssetForDisplayAnimated is LoadImageAssetForDisplay for a surface
// that plays an animation, such as the full-window image preview. The decoded
// plane is still reduced to width.
func LoadImageAssetForDisplayAnimated(src, baseDir string, width int, files images.LocalFiles, store images.CacheStore, onSize, onLoad func()) *ImageAsset {
	return loadImageAsset(src, baseDir, files, store, width, false, onSize, onLoad)
}

func loadImageAsset(src, baseDir string, files images.LocalFiles, store images.CacheStore, width int, stillOnly bool, onSize, onLoad func()) *ImageAsset {
	asset := images.Load(src, images.LoadOptions{
		Source:      images.SourceOptions{BaseDir: baseDir, LocalFiles: files},
		Store:       store,
		TargetWidth: width,
		StillOnly:   stillOnly,
	}, onSize, onLoad)
	return wrapImageAsset(asset)
}

// Bitmap returns the adapter bitmap for the current neutral frame, if loaded.
// It is the shared bitmap for the feature Asset, so every surface drawing the
// same picture shares one texture.
func (a *ImageAsset) Bitmap() *ui.Bitmap {
	if a == nil || a.core == nil {
		return nil
	}
	a.bitmap, a.version = imagebitmap.Bitmap(a.core, a.bitmap, a.version)
	return a.bitmap
}

// BitmapStill returns the one frame a still surface shows. It publishes a
// picture's first frame when nothing has yet, but never advances an animation:
// a card, a thumbnail or a tab preview is a photograph of a note.
func (a *ImageAsset) BitmapStill() *ui.Bitmap {
	if a == nil || a.core == nil {
		return nil
	}
	a.bitmap, a.version = imagebitmap.Still(a.core, a.bitmap, a.version)
	return a.bitmap
}

// Loaded reports whether loading and decode completed.
func (a *ImageAsset) Loaded() bool { return a != nil && a.core != nil && a.core.Loaded() }

// Failed reports whether source loading or decoding completed with an error.
func (a *ImageAsset) Failed() bool { return a == nil || a.core == nil || a.core.Failed() }

// TooLarge reports whether the failure was the decode budget refusing the
// source, so a surface can say the picture is too large instead of naming it
// missing. A nil asset (a path that did not resolve) is not too large.
func (a *ImageAsset) TooLarge() bool { return a != nil && a.core != nil && a.core.TooLarge() }

// IntrinsicSize reports source dimensions once header inspection completes.
func (a *ImageAsset) IntrinsicSize() (image.Point, bool) {
	if a == nil || a.core == nil {
		return image.Point{}, false
	}
	return a.core.IntrinsicSize()
}

// ApproxPixelBytes estimates feature-owned pixels; MyGo's Bitmap shares the
// feature RGBA backing store, so the adapter adds no second pixel plane.
func (a *ImageAsset) ApproxPixelBytes() int64 {
	if a == nil || a.core == nil {
		return 0
	}
	return a.core.ApproxPixelBytes()
}

// Advance moves the neutral asset to the frame appropriate for now and syncs
// the MyGo bitmap on the caller's UI thread.
func (a *ImageAsset) Advance(now time.Time) (time.Duration, bool) {
	if a == nil || a.core == nil {
		return 0, false
	}
	next, changed := a.core.Advance(now)
	a.bitmap, a.version = imagebitmap.Bitmap(a.core, a.bitmap, a.version)
	return next, changed
}

func (a *ImageAsset) frameIndex() int {
	if a == nil || a.core == nil {
		return 0
	}
	return a.core.FrameIndex()
}
func (a *ImageAsset) frameCount() int {
	if a == nil || a.core == nil {
		return 0
	}
	return a.core.FrameCount()
}
func (a *ImageAsset) currentFrame() image.Image {
	if a == nil || a.core == nil {
		return nil
	}
	return a.core.CurrentFrame()
}
func (a *ImageAsset) frameDelay(index int) time.Duration {
	if a == nil || a.core == nil {
		return 0
	}
	return a.core.FrameDelay(index)
}
func (a *ImageAsset) gifFrameReady(index int) bool {
	if a == nil || a.core == nil {
		return false
	}
	return a.core.FrameReady(index)
}

// ImageAssetCacheStats reports the single feature-owned decoded LRU.
func ImageAssetCacheStats() (int, int64) { return images.CacheStats() }

// ImageDecodeQueueStats reports the feature-owned bounded decode and frame jobs.
func ImageDecodeQueueStats() (int, int) { return images.QueueStats() }
