package images

import (
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

const (
	// DefaultAssetCacheBytes is the single decoded-image retention budget.
	DefaultAssetCacheBytes = 64 << 20
	// MaxCachedDataSourceBytes bounds retained embedded data URL keys.
	MaxCachedDataSourceBytes = 1 << 20

	// displayWidthSettleWindow is how long a width change may settle before
	// the loader decodes for it. While a card or window resizes, the surface
	// keeps drawing the already-decoded pixels at the previous width (stretched
	// by the renderer); only after this quiet period does one decode start for
	// the width the resize actually stopped at. This is Craft's lazy resize:
	// a drag across a hundred pixel widths costs one decode, not one per
	// bucket, and the UI never shows an empty box because pixels it can draw
	// are always returned immediately.
	//
	// 140 ms is long enough for a continuous drag to coalesce and shorter than
	// the pause after a user lets go, so the settled picture arrives before it
	// reads as a delay. Tests shorten it through Loader.setSettleWindow.
	displayWidthSettleWindow = 140 * time.Millisecond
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
	// StillOnly decodes only an animated GIF's first frame at the target
	// width. Card, thumbnail and tab-preview surfaces that call imagebitmap's
	// Still policy should set it: they never advance the animation, so
	// retaining every frame wastes the cache's weight. Measured: one 800x600
	// eight-frame GIF at a 56 px card width retains 13,440,000 bytes with the
	// animation and 18,816 bytes with StillOnly. APNG and other formats are
	// unaffected because their decode path already yields one frame.
	StillOnly bool
}

// Loader coalesces source reads/decodes and retains one bounded decoded LRU.
// hits and misses count requests, not cache lookups, so their ratio is the
// hit rate a caller sees.
type Loader struct {
	cache   *AssetCache
	sources *sourceCache
	settle  *widthSettler
	// onDecode, when set by a test, observes the display width of each fresh
	// decode before it runs. It is nil in production.
	onDecode     func(int)
	hits, misses atomic.Int64
}

// NewLoader creates a loader with one decoded LRU of maxCachedBytes. The cache
// weight uses the same estimates as the built-in 64MiB global loader.
func NewLoader(maxCachedBytes int64) *Loader {
	return &Loader{
		cache:   NewAssetCache(maxCachedBytes),
		sources: newSourceCache(SourceCacheBytes),
		settle:  newWidthSettler(displayWidthSettleWindow),
	}
}

var defaultLoader = NewLoader(DefaultAssetCacheBytes)

// Load returns a stable feature Asset. Source reads and decoding begin
// asynchronously; callbacks run on worker goroutines and should publish only
// thread-safe state or request invalidation.
//
// onSize runs when the source's header dimensions are known and onLoad when
// pixels land, so a layout can reserve the box before the decode finishes. A
// request served by the lazy-width settle path gets both callbacks once the
// settled decode publishes, in that same order: the settled asset is a new
// decode (or a cache hit) that the caller has not seen yet, even though the
// reused old-width pixels were returned immediately.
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
	return l.load(src, options, onSize, onLoad, true, nil)
}

// load is Load plus the two internal controls: allowSettle=false runs a decode
// the settle timer already decided on, and claim ties that decode to the
// generation that scheduled it so a superseded timer cannot cancel a newer
// pending width.
func (l *Loader) load(src string, options LoadOptions, onSize, onLoad func(), allowSettle bool, claim *settleClaim) *Asset {
	if l == nil {
		l = defaultLoader
	}
	src = strings.TrimSpace(src)
	if src == "" {
		return failedAsset(fs.ErrInvalid)
	}
	if claim != nil && !l.claimCurrent(claim) {
		return nil
	}
	width := DisplayWidthBucket(options.TargetWidth)
	stillOnly := options.StillOnly
	var key AssetKey
	var identity SourceIdentity
	var path string
	var mod time.Time
	var size int64
	cacheable := true
	switch {
	case isRemote(src):
		key = AssetKey{Kind: AssetRemote, Value: src, Width: width, StillOnly: stillOnly}
	case strings.HasPrefix(src, "data:"):
		identity = SourceIdentity{Data: unsafe.StringData(src), Length: len(src), Width: width, StillOnly: stillOnly}
		if old, ok := l.cache.LoadSource(identity); ok {
			l.hit()
			l.noteResolved(settleSourceKeyOf(key), old.Asset, width, src, options, claim, 0, 0)
			l.adoptHit(claim, old.Asset, onSize, onLoad)
			return old.Asset
		}
		key = AssetKey{Kind: AssetData, Value: src, Width: width, StillOnly: stillOnly}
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
		key = AssetKey{Kind: AssetFile, Value: path, Width: width, StillOnly: stillOnly}
	}
	skey := settleSourceKeyOf(key)
	modNanos := mod.UnixNano()
	if old, ok := l.cache.Load(key); ok {
		if key.Kind != AssetFile || old.ModTime == mod.UnixNano() && old.Size == size {
			l.hit()
			l.noteResolved(skey, old.Asset, width, src, options, claim, modNanos, size)
			l.adoptHit(claim, old.Asset, onSize, onLoad)
			return old.Asset
		}
	}
	if allowSettle {
		if old := l.reuseSettled(skey, width, onSize, onLoad, src, options, modNanos, size); old != nil {
			l.hit()
			return old
		}
	}
	a := &Asset{cache: l.cache, cacheKey: key, sizeWaiters: nonNilWaiters(onSize), loadWaiters: nonNilWaiters(onLoad)}
	e := &AssetCacheEntry{Key: key, Asset: a, ModTime: mod.UnixNano(), Size: size, Weight: int64(len(key.Value)), Pinned: true, Cacheable: cacheable, Source: identity}
	if key.Kind == AssetFile {
		if old, ok := l.cache.Load(key); ok && (old.ModTime != mod.UnixNano() || old.Size != size) {
			l.cache.Replace(e)
		} else if got, exists := l.cache.StoreIfAbsent(e); exists {
			l.hit()
			l.noteResolved(skey, got.Asset, width, src, options, claim, modNanos, size)
			l.adoptHit(claim, got.Asset, onSize, onLoad)
			return got.Asset
		}
	} else if got, exists := l.cache.StoreIfAbsent(e); exists {
		l.hit()
		l.noteResolved(skey, got.Asset, width, src, options, claim, modNanos, size)
		l.adoptHit(claim, got.Asset, onSize, onLoad)
		return got.Asset
	}
	l.miss()
	l.noteResolved(skey, a, width, src, options, claim, modNanos, size)
	loadPath := path
	if key.Kind == AssetRemote || key.Kind == AssetData {
		loadPath = src
	}
	requestStart := time.Now()
	if key.Kind == AssetFile && l.sources != nil {
		if data, ok := l.sources.get(path, modNanos, size); ok {
			// A width that reuses these bytes is a new Asset: publish its
			// header here too, or the layout would wait for the pixels.
			if intrinsic, ok := IntrinsicSize(data); ok {
				a.publishIntrinsicSize(intrinsic)
			}
			l.submitDecode(skey, a, width, stillOnly, requestStart, modNanos, size, data)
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
		l.submitDecode(skey, a, width, stillOnly, requestStart, modNanos, size, data)
	})
	return a
}

// adoptHit registers a request's callbacks on an asset the cache already
// holds. A loaded asset takes no waiters, so a settle timer's claim -- which is
// owed a notification for a decode it never saw start -- delivers the
// callbacks itself here, header before pixels, exactly as a fresh decode does.
// An in-flight asset whose header already landed gets only the missing size
// notification from that same claim; its load callback fires from finish.
func (l *Loader) adoptHit(claim *settleClaim, asset *Asset, onSize, onLoad func()) {
	if asset == nil {
		return
	}
	loaded, measured := asset.addWaiters(onSize, onLoad)
	if claim == nil {
		return
	}
	if loaded {
		if measured && onSize != nil {
			onSize()
		}
		if onLoad != nil {
			onLoad()
		}
		return
	}
	if measured && onSize != nil {
		onSize()
	}
}

func (l *Loader) submitDecode(skey settleSourceKey, a *Asset, width int, stillOnly bool, requestStart time.Time, modNanos, size int64, data []byte) {
	SubmitDecode(func() {
		if l.onDecode != nil {
			l.onDecode(width)
		}
		var decoded Decoded
		var err error
		if stillOnly {
			decoded, err = DecodeStillAt(data, width, nil)
		} else {
			decoded, err = DecodeAt(data, width, nil)
		}
		data = nil
		a.finish(decoded, err)
		if err == nil && !a.Failed() {
			l.recordDecoded(skey, a, width, requestStart, modNanos, size)
		}
	})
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

// setSettleWindow changes this loader's lazy-resize quiet period. Tests use it
// to shorten the debounce (or set it to zero to opt out) and keep the suite
// fast; production loaders keep displayWidthSettleWindow.
func (l *Loader) setSettleWindow(window time.Duration) {
	if l == nil {
		return
	}
	if l.settle == nil {
		l.settle = newWidthSettler(window)
		return
	}
	l.settle.mu.Lock()
	l.settle.window = window
	l.settle.mu.Unlock()
}

// settleSourceKey identifies a source without its display width: the lazy
// resize state is per source, and a still-only request never reuses an
// animated decode.
type settleSourceKey struct {
	kind      AssetKeyKind
	value     string
	stillOnly bool
}

func settleSourceKeyOf(key AssetKey) settleSourceKey {
	return settleSourceKey{kind: key.Kind, value: key.Value, stillOnly: key.StillOnly}
}

// settleClaim ties one settled decode to the timer generation that started it.
type settleClaim struct {
	key        settleSourceKey
	generation uint64
}

type settleEntry struct {
	// decoded is the asset a surface can draw right now, at decodedWidth.
	decoded      *Asset
	decodedWidth int
	// decodedAt is when that width was last asked for (or decoded). The reuse
	// window slides with requests, so a continuous resize keeps drawing the
	// same pixels until it pauses.
	decodedAt time.Time
	// decodedRequest is when the request that produced decoded started. A
	// slow completion must not replace pixels a newer request is serving.
	decodedRequest time.Time
	// modNanos and size identify a file source's bytes. A changed file must
	// not serve its old pixels through the settle path.
	modNanos, size int64

	pendingWidth int
	// pendingOnSize and pendingOnLoad belong to the request for pendingWidth.
	// Both travel with the width through the timer and the deferred load, so
	// the settled asset publishes its header size and its pixels to the
	// surface that is actually waiting for it, not just the old-width asset
	// that was reused in the meantime.
	pendingOnSize, pendingOnLoad func()
	timer                        *time.Timer
	generation                   uint64

	src     string
	options LoadOptions
}

type widthSettler struct {
	mu      sync.Mutex
	window  time.Duration
	entries map[settleSourceKey]*settleEntry
}

func newWidthSettler(window time.Duration) *widthSettler {
	return &widthSettler{window: window, entries: make(map[settleSourceKey]*settleEntry)}
}

// reuseSettled returns the already-decoded asset at another width when the
// switch is still within the quiet period, and schedules exactly one decode of
// width for after the period. It returns nil when the caller must decode now
// (first load, no decoded asset, or a change after the window).
func (l *Loader) reuseSettled(skey settleSourceKey, width int, onSize, onLoad func(), src string, options LoadOptions, modNanos, size int64) *Asset {
	s := l.settle
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.window <= 0 {
		return nil
	}
	e := s.entries[skey]
	if e == nil {
		return nil
	}
	now := time.Now()
	sameFile := skey.kind != AssetFile || e.modNanos == modNanos && e.size == size
	reusable := sameFile && e.decoded != nil && e.decoded.Loaded() && !e.decoded.Failed() &&
		e.decodedWidth != width && now.Sub(e.decodedAt) <= s.window
	if !reusable {
		if e.pendingWidth != 0 {
			l.cancelPendingLocked(e)
		}
		return nil
	}
	// Repeating the pending width (a surface repainting while it waits) must
	// not restart the quiet period, or a decode would be postponed forever.
	// A non-nil callback replaces the earlier one, so only the last request
	// that is interested fires; nil leaves the earlier waiter in place
	// because a repaint that only wants invalidation must not drop the size
	// notification the pending resize still needs.
	if e.pendingWidth == width {
		if onSize != nil {
			e.pendingOnSize = onSize
		}
		if onLoad != nil {
			e.pendingOnLoad = onLoad
		}
		e.decodedAt = now
		return e.decoded
	}
	// A different width supersedes whatever was pending: the settled width is
	// always the last one a surface asked for.
	l.cancelPendingLocked(e)
	e.src, e.options = src, options
	e.modNanos, e.size = modNanos, size
	e.pendingWidth = width
	if onSize != nil {
		e.pendingOnSize = onSize
	}
	if onLoad != nil {
		e.pendingOnLoad = onLoad
	}
	e.generation++
	generation := e.generation
	e.timer = time.AfterFunc(s.window, func() { l.settleFired(skey, generation) })
	e.decodedAt = now
	return e.decoded
}

// settleFired runs after the quiet period. It drops the pending width when the
// surface already has pixels for it, and otherwise starts the one decode the
// whole resize asked for.
func (l *Loader) settleFired(skey settleSourceKey, generation uint64) {
	s := l.settle
	if s == nil {
		return
	}
	s.mu.Lock()
	e := s.entries[skey]
	if e == nil || e.generation != generation || e.pendingWidth == 0 {
		s.mu.Unlock()
		return
	}
	width, onSize, onLoad := e.pendingWidth, e.pendingOnSize, e.pendingOnLoad
	src, options := e.src, e.options
	e.pendingWidth, e.pendingOnSize, e.pendingOnLoad, e.timer = 0, nil, nil, nil
	if e.decoded != nil && e.decoded.Loaded() && !e.decoded.Failed() && e.decodedWidth == width {
		decoded := e.decoded
		s.mu.Unlock()
		l.adoptHit(&settleClaim{key: skey, generation: generation}, decoded, onSize, onLoad)
		return
	}
	s.mu.Unlock()
	if src == "" {
		return
	}
	l.load(src, options, onSize, onLoad, false, &settleClaim{key: skey, generation: generation})
}

func (l *Loader) claimCurrent(claim *settleClaim) bool {
	s := l.settle
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.entries[claim.key]
	return e != nil && e.generation == claim.generation
}

// noteResolved records that a request for width resolved to asset, cancelling
// any pending decode it supersedes. A claim-bearing (settled) request only
// records the source options, and only while its generation is current.
func (l *Loader) noteResolved(skey settleSourceKey, asset *Asset, width int, src string, options LoadOptions, claim *settleClaim, modNanos, size int64) {
	s := l.settle
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.entries[skey]
	if claim != nil {
		if e == nil || e.generation != claim.generation {
			return
		}
		e.src, e.options = src, options
		e.modNanos, e.size = modNanos, size
		return
	}
	if e == nil {
		e = &settleEntry{}
		s.entries[skey] = e
	}
	l.cancelPendingLocked(e)
	e.src, e.options = src, options
	e.modNanos, e.size = modNanos, size
	if asset != nil && asset.Loaded() {
		if asset.Failed() {
			if e.decoded == asset {
				e.decoded = nil
			}
		} else {
			e.decoded, e.decodedWidth = asset, width
			e.decodedAt, e.decodedRequest = time.Now(), time.Now()
		}
	}
	s.pruneLocked()
}

// recordDecoded remembers a freshly decoded asset for the next width change.
// A completion older than the asset currently being served is ignored so a
// slow decode cannot replace pixels a newer request already reuses.
func (l *Loader) recordDecoded(skey settleSourceKey, asset *Asset, width int, requestStart time.Time, modNanos, size int64) {
	s := l.settle
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.entries[skey]
	if e == nil {
		e = &settleEntry{}
		s.entries[skey] = e
	}
	if !requestStart.Before(e.decodedRequest) {
		e.decoded, e.decodedWidth = asset, width
		e.decodedAt, e.decodedRequest = time.Now(), requestStart
		e.modNanos, e.size = modNanos, size
	}
	s.pruneLocked()
}

func (l *Loader) cancelPendingLocked(e *settleEntry) {
	if e.timer != nil {
		e.timer.Stop()
		e.timer = nil
	}
	e.pendingWidth = 0
	e.pendingOnSize, e.pendingOnLoad = nil, nil
	e.generation++
}

// pruneLocked bounds the per-source resize state. Entries age out only after
// they have no pending decode and have not served a width change for a while,
// so the map tracks the surfaces currently resizing, not every picture ever
// loaded.
func (s *widthSettler) pruneLocked() {
	if len(s.entries) <= 64 {
		return
	}
	retention := 8 * s.window
	if retention < time.Second {
		retention = time.Second
	}
	now := time.Now()
	for key, e := range s.entries {
		if e.timer == nil && e.pendingWidth == 0 && now.Sub(e.decodedAt) > retention {
			delete(s.entries, key)
		}
	}
}
