package images

import (
	"io/fs"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"
)

const (
	// DefaultAssetCacheBytes is the single decoded-image retention budget.
	DefaultAssetCacheBytes = 64 << 20
	// MaxCachedDataSourceBytes bounds retained embedded data URL keys.
	MaxCachedDataSourceBytes = 1 << 20
)

// LoadOptions supplies renderer-neutral source resolution and remote storage.
type LoadOptions struct {
	Source SourceOptions
	Store  CacheStore
	// TargetWidth is the display width, in pixels, a still picture is decoded
	// for. Zero keeps the source resolution, which the document and editor
	// surfaces ask for; a preview card asks for its content box times the
	// display's scale and gets pixels it can draw without a second scaling.
	TargetWidth int
}

// Loader coalesces source reads/decodes and retains one bounded decoded LRU.
// hits and misses count requests, not cache lookups, so their ratio is the
// hit rate a caller sees.
type Loader struct {
	cache        *AssetCache
	sources      *sourceCache
	hits, misses atomic.Int64
}

// NewLoader creates a loader with one decoded LRU of maxCachedBytes. The cache
// weight uses the same estimates as the built-in 64MiB global loader.
func NewLoader(maxCachedBytes int64) *Loader {
	return &Loader{cache: NewAssetCache(maxCachedBytes), sources: newSourceCache(SourceCacheBytes)}
}

var defaultLoader = NewLoader(DefaultAssetCacheBytes)

// Load returns a stable feature Asset. Source reads and decoding begin
// asynchronously; callbacks run on worker goroutines and should publish only
// thread-safe state or request invalidation.
func Load(src string, options LoadOptions, onSize, onLoad func()) *Asset {
	return defaultLoader.Load(src, options, onSize, onLoad)
}

// CacheStats reports entries and estimated retained bytes for this loader.
func (l *Loader) CacheStats() (int, int64) {
	if l == nil {
		return 0, 0
	}
	return l.cache.Stats()
}

// EncodedCacheStats reports the source bytes retained for other display
// widths: entries and bytes. It is the counterpart to CacheStats' decoded
// pixels. The package-level function reports the default loader's cache.
func EncodedCacheStats() (entries int, bytes int64) {
	if defaultLoader == nil {
		return 0, 0
	}
	return defaultLoader.EncodedCacheStats()
}

// EncodedCacheStats reports the source bytes retained for other display
// widths: entries and bytes. It is the counterpart to CacheStats' decoded
// pixels.
func (l *Loader) EncodedCacheStats() (entries int, bytes int64) {
	if l == nil {
		return 0, 0
	}
	return l.sources.Stats()
}

// HitStats reports requests that reused a decoded asset and ones that had to
// read and decode it.
func (l *Loader) HitStats() (hits, misses int64) {
	if l == nil {
		return 0, 0
	}
	return l.hits.Load(), l.misses.Load()
}

func (l *Loader) hit()  { l.hits.Add(1) }
func (l *Loader) miss() { l.misses.Add(1) }

// Load returns a stable feature Asset from this loader's cache.
func (l *Loader) Load(src string, options LoadOptions, onSize, onLoad func()) *Asset {
	if l == nil {
		l = defaultLoader
	}
	src = strings.TrimSpace(src)
	if src == "" {
		return failedAsset(fs.ErrInvalid)
	}
	width := DisplayWidthBucket(options.TargetWidth)
	var key AssetKey
	var identity SourceIdentity
	var path string
	var mod time.Time
	var size int64
	cacheable := true
	switch {
	case isRemote(src):
		key = AssetKey{Kind: AssetRemote, Value: src, Width: width}
	case strings.HasPrefix(src, "data:"):
		identity = SourceIdentity{Data: unsafe.StringData(src), Length: len(src), Width: width}
		if old, ok := l.cache.LoadSource(identity); ok {
			l.hit()
			old.Asset.addWaiters(onSize, onLoad)
			return old.Asset
		}
		key = AssetKey{Kind: AssetData, Value: src, Width: width}
		cacheable = len(src) <= MaxCachedDataSourceBytes
		if cacheable {
			key.Value = strings.Clone(src)
		}
	default:
		if options.Source.LocalFiles == nil {
			return failedAsset(ErrLocalFilesRequired)
		}
		path = ResolveSource(src, options.Source)
		if path == "" {
			return failedAsset(fs.ErrNotExist)
		}
		absPath, err := filepath.Abs(path)
		if err != nil {
			return failedAsset(err)
		}
		path = absPath
		st, err := statLocal(options.Source.LocalFiles, path)
		if err != nil || !st.Mode().IsRegular() {
			if err == nil {
				err = fs.ErrInvalid
			}
			return failedAsset(err)
		}
		mod, size = st.ModTime(), st.Size()
		key = AssetKey{Kind: AssetFile, Value: path, Width: width}
	}
	if old, ok := l.cache.Load(key); ok {
		if key.Kind != AssetFile || old.ModTime == mod.UnixNano() && old.Size == size {
			l.hit()
			old.Asset.addWaiters(onSize, onLoad)
			return old.Asset
		}
	}
	a := &Asset{cache: l.cache, cacheKey: key, sizeWaiters: nonNilWaiters(onSize), loadWaiters: nonNilWaiters(onLoad)}
	e := &AssetCacheEntry{Key: key, Asset: a, ModTime: mod.UnixNano(), Size: size, Weight: int64(len(key.Value)), Pinned: true, Cacheable: cacheable, Source: identity}
	if key.Kind == AssetFile {
		if old, ok := l.cache.Load(key); ok && (old.ModTime != mod.UnixNano() || old.Size != size) {
			l.cache.Replace(e)
		} else if got, exists := l.cache.StoreIfAbsent(e); exists {
			l.hit()
			got.Asset.addWaiters(onSize, onLoad)
			return got.Asset
		}
	} else if got, exists := l.cache.StoreIfAbsent(e); exists {
		l.hit()
		got.Asset.addWaiters(onSize, onLoad)
		return got.Asset
	}
	l.miss()
	loadPath := path
	if key.Kind == AssetRemote || key.Kind == AssetData {
		loadPath = src
	}
	modNanos := mod.UnixNano()
	if key.Kind == AssetFile && l.sources != nil {
		if data, ok := l.sources.get(path, modNanos, size); ok {
			SubmitDecode(func() {
				// A width that reuses these bytes is a new Asset: publish its
				// header here too, or the layout would wait for the pixels.
				if intrinsic, ok := IntrinsicSize(data); ok {
					a.publishIntrinsicSize(intrinsic)
				}
				decoded, decodeErr := DecodeAt(data, width, nil)
				a.finish(decoded, decodeErr)
			})
			return a
		}
	}
	LoadSourceBytes(loadPath, SourceOptions{LocalFiles: options.Source.LocalFiles}, options.Store, func(data []byte, err error) {
		if err != nil {
			a.fail(err)
			return
		}
		// Publish the source's dimensions from the bytes this read already
		// holds, before the pixel job waits for a decode slot. A page with
		// several pictures then reserves every box while the first pixels are
		// still decoding, instead of growing a line at a time.
		if intrinsic, ok := IntrinsicSize(data); ok {
			a.publishIntrinsicSize(intrinsic)
		}
		if key.Kind == AssetFile && l.sources != nil {
			l.sources.put(path, modNanos, size, data)
		}
		SubmitDecode(func() {
			// Decode at the bucket's width, not the requested one: every
			// request inside the bucket then draws from at least its own
			// pixels, so a window drag never softens a picture. The header
			// was published above, so the decode reports no size of its own.
			decoded, decodeErr := DecodeAt(data, width, nil)
			data = nil
			a.finish(decoded, decodeErr)
		})
	})
	return a
}

func failedAsset(err error) *Asset { return &Asset{loaded: true, failed: true, err: err} }

func nonNilWaiters(fn func()) []func() {
	if fn == nil {
		return nil
	}
	return []func(){fn}
}

// CacheStats reports entries and estimated retained bytes in the global loader.
func CacheStats() (int, int64) { return defaultLoader.cache.Stats() }

// CacheHitStats reports decoded-asset requests that hit the global loader and
// ones that had to decode.
func CacheHitStats() (hits, misses int64) { return defaultLoader.HitStats() }
