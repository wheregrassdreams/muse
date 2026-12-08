package thumbnail

import (
	"bytes"
	"container/list"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"

	_ "golang.org/x/image/bmp"  // DecodeConfig for a BMP thumbnail
	_ "golang.org/x/image/webp" // DecodeConfig for a WebP thumbnail
	_ "image/gif"               // DecodeConfig for a GIF thumbnail
	_ "image/jpeg"              // DecodeConfig for a JPEG thumbnail
	_ "image/png"               // DecodeConfig for a PNG thumbnail

	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/internal/markdown/images"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/imagebitmap"
)

const (
	// DefaultMaxEntries bounds the number of thumbnails the store keeps. A
	// folder of a few hundred pictures keeps the ones around the viewport; the
	// oldest is evicted first, so a long scroll re-decodes the top of the list
	// rather than growing without bound.
	DefaultMaxEntries = 256
	// DefaultMaxPixels bounds the retained pixels. A 14 DIP slot decodes to
	// 28x28 = 784 pixels, so 256 entries normally fit well under this; the
	// pixel cap is what keeps a larger caller's thumbnails from crowding out
	// the small ones.
	DefaultMaxPixels int64 = 2 << 20
	// DefaultMaxInflight bounds decodes submitted but not finished. A long
	// folder would otherwise queue one decode for every image the tree draws,
	// including the rows far below the viewport; the rest wait for a slot and
	// are started by a later frame.
	DefaultMaxInflight = 4
	// DefaultRevalidate is how long a path's stat answer is trusted. The vault
	// watcher already invalidates on its own events; this only bounds a missed
	// one. Checks run on a worker, never on the frame path.
	DefaultRevalidate = 2 * time.Second

	// maxDecodeWidth bounds the width a still picture is decoded at. A square
	// slot needs at least edge pixels on the shorter axis; a wide source is
	// decoded wider so its shorter axis can still supply that. Beyond this the
	// crop is allowed to soften rather than let one panorama dominate a decode
	// slot.
	maxDecodeWidth = 512
	minEdge        = 16
	maxEdge        = 128

	// encodedThumbnailVersion is part of every persistent key. Bump it when
	// the encoded bytes or their meaning change (a new quality, colour policy,
	// or crop rule), so an older launch's blobs are misses rather than being
	// decoded as if they followed the current rule.
	encodedThumbnailVersion = "muse-thumbnail-v1"
	// jpegQuality is the persistent JPEG quality. At 28 px a photograph is
	// ~0.9 KB at q85; a lower quality is visibly blocky even at icon size and
	// a higher one spends bytes the slot cannot show.
	jpegQuality = 85
	// pngColorLimit decides when an opaque thumbnail is encoded as PNG: a
	// picture with at most this many colours at icon size is graphic/text,
	// where JPEG ringing is visible, and PNG is also smaller (a screenshot is
	// ~0.2 KB against ~1.3 KB JPEG at 64 px). Above it, an opaque picture is a
	// photo and JPEG q85 wins by several times.
	pngColorLimit = 256
	// maxEncodedThumbnailBytes bounds one blob read from the cache. Even a
	// 128 px RGBA PNG is far below this; a larger file is corrupt or legacy
	// and must fall back to the source instead of being loaded into memory.
	maxEncodedThumbnailBytes = 512 << 10
)

// Source names one version of a picture. Path is what is read; ModTime and
// Size identify the file's contents. Leaving ModTime zero asks the store to
// stat the path (once per revalidation, on a worker); supplying them keeps
// callers that already hold file metadata off the filesystem entirely and
// makes cache behaviour deterministic in tests.
//
// The cache key is the content identity, not the path: two sources with the
// same ModTime and Size share one thumbnail, so renaming a file does not
// decode it again.
type Source struct {
	Path    string
	ModTime time.Time
	Size    int64
}

// CacheStore persists encoded thumbnails between launches and memory-LRU
// evictions. Keys are 64 hexadecimal characters and contain no source path;
// implementations own the directory, permissions, atomic write, and quota.
// A nil Cache disables persistence, leaving the in-memory store unchanged.
type CacheStore interface {
	Read(key string) ([]byte, error)
	Write(key string, data []byte) error
	Delete(key string) error
}

// Options configure a Store.
type Options struct {
	// Files is the consumer-owned local filesystem capability. Required when a
	// Source leaves ModTime zero; a Store without it returns no thumbnails.
	Files images.LocalFiles
	// Decode makes a square picture of edge pixels from path. It runs on a
	// worker. Nil uses DecodeSquare with Files.
	Decode func(path string, edge int) (image.Image, error)
	// Cache persists the encoded thumbnail for a content key. It is read and
	// written on the decode worker, never on the frame path. Nil keeps the
	// store in memory only.
	Cache CacheStore
	// OnReady is called after a thumbnail becomes drawable, so the host can
	// request the frame that shows it. It may run on a worker goroutine.
	OnReady func()
	// MaxEntries and MaxPixels bound the cache. Zero uses the defaults; the
	// oldest entry is evicted first.
	MaxEntries int
	MaxPixels  int64
	// MaxInflight bounds decodes in flight. Zero uses DefaultMaxInflight.
	MaxInflight int
	// Revalidate is how long a path is trusted before it is stat'ed again.
	// Zero uses DefaultRevalidate; negative disables revalidation.
	Revalidate time.Duration
}

// Store is a bounded, content-addressed cache of square thumbnails. Thumbnail
// is safe to call from the UI thread once per row per frame; it never reads,
// stats or decodes there. Decoding and stat work run on workers.
type Store struct {
	files       images.LocalFiles
	decode      func(path string, edge int) (image.Image, error)
	cache       CacheStore
	onReady     func()
	maxEntries  int
	maxPixels   int64
	maxInflight int
	revalidate  time.Duration

	mu         sync.Mutex
	paths      map[string]*pathState
	entries    map[key]*entry
	lru        list.List
	pixels     int64
	inflight   int
	decodes    int64
	resolves   int64
	hits       int64
	requests   int64
	diskHits   int64
	diskMisses int64
	diskWrites int64
	diskBytes  int64
}

type key struct {
	mod  int64
	size int64
	ino  uint64
	edge int
}

// pathState is what the store remembers about one path between frames.
type pathState struct {
	key     key
	known   bool
	checked time.Time
	busy    bool
	failed  bool
}

// entry is one decoded picture, shared by every path with the same identity.
type entry struct {
	key     key
	frame   image.Image // decoded square, before the renderer bitmap
	bitmap  *ui.Bitmap
	pixels  int64
	started bool
	failed  bool
}

// NewStore creates a thumbnail cache.
func NewStore(opts Options) *Store {
	s := &Store{
		files:       opts.Files,
		decode:      opts.Decode,
		cache:       opts.Cache,
		onReady:     opts.OnReady,
		maxEntries:  opts.MaxEntries,
		maxPixels:   opts.MaxPixels,
		maxInflight: opts.MaxInflight,
		revalidate:  opts.Revalidate,
		paths:       make(map[string]*pathState),
		entries:     make(map[key]*entry),
	}
	if s.maxEntries <= 0 {
		s.maxEntries = DefaultMaxEntries
	}
	if s.maxPixels <= 0 {
		s.maxPixels = DefaultMaxPixels
	}
	if s.maxInflight <= 0 {
		s.maxInflight = DefaultMaxInflight
	}
	switch {
	case opts.Revalidate == 0:
		s.revalidate = DefaultRevalidate
	case opts.Revalidate < 0:
		s.revalidate = 0
	}
	if s.decode == nil {
		s.decode = s.decodeFile
	}
	return s
}

// thumbnailable reports whether a path is a raster picture. A vector (SVG) and
// a PDF keep their own icon: a 14 DIP thumbnail of a diagram or a page is not
// the document's mark, and rasterizing one per row is the cost the icon avoids.
func thumbnailable(path string) bool {
	if !doctypes.IsImagePath(path) {
		return false
	}
	return !strings.EqualFold(filepath.Ext(path), ".svg")
}

// Invalidate asks every path to be stat'ed again before its next answer. It
// keeps the pictures already decoded, so the frame after a vault refresh still
// draws them: a path whose content did not change is simply confirmed, and a
// path whose content did is decoded again. The store does this by itself every
// revalidation interval; the host calls this when its watcher already knows a
// file changed, which closes the interval between a change and the next frame.
func (s *Store) Invalidate() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ps := range s.paths {
		ps.checked = time.Time{}
	}
}

// Stats reports the cache's size and the work it has done.
type Stats struct {
	// Entries and Pixels are what the cache retains now. Ready counts entries
	// with pixels the next frame can draw (failed and still-loading ones are
	// not ready).
	Entries int
	Pixels  int64
	Ready   int
	// Decodes counts cold source decodes, one per content key that had to be
	// read and decoded. A memory hit and a persistent-blob hit do not add to
	// it, which is what makes "asked once per path+modtime" observable.
	Decodes int64
	// Resolves counts stat rounds started by a Source without a ModTime.
	Resolves int64
	// Hits counts requests answered with a cached bitmap.
	Hits int64
	// Requests counts every Thumbnail call, including one for a path the
	// store cannot thumbnail: a caller that must not ask (a Markdown row)
	// is visible here even though it starts no work and leaves no entry.
	Requests int64
	// DiskHits and DiskMisses count persistent-cache lookups made on workers.
	// A miss need not start a full decode: another path may already share the
	// content key in memory. DiskWrites counts encoded blobs stored, and
	// DiskBytes is the encoded size of those writes, not the retained pixels.
	DiskHits   int64
	DiskMisses int64
	DiskWrites int64
	DiskBytes  int64
}

// Stats returns a snapshot of the store's counters.
func (s *Store) Stats() Stats {
	if s == nil {
		return Stats{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ready := 0
	for _, e := range s.entries {
		if e.bitmap != nil || e.frame != nil {
			ready++
		}
	}
	return Stats{
		Entries: len(s.entries), Pixels: s.pixels, Ready: ready,
		Decodes: s.decodes, Resolves: s.resolves, Hits: s.hits, Requests: s.requests,
		DiskHits: s.diskHits, DiskMisses: s.diskMisses,
		DiskWrites: s.diskWrites, DiskBytes: s.diskBytes,
	}
}

// Thumbnail returns the ready thumbnail for src at a slot of size DIP, or nil
// while there is none. It starts at most one stat/decode per content key; the
// next frame after OnReady draws the picture.
func (s *Store) Thumbnail(src Source, size float32) *ui.Bitmap {
	if s == nil || strings.TrimSpace(src.Path) == "" {
		return nil
	}
	s.mu.Lock()
	s.requests++
	s.mu.Unlock()
	if !thumbnailable(src.Path) {
		return nil
	}
	edge := edgeFor(size)
	s.mu.Lock()
	ps := s.paths[src.Path]
	if ps == nil {
		ps = &pathState{}
		s.paths[src.Path] = ps
	}

	if !src.ModTime.IsZero() {
		k := key{mod: src.ModTime.UnixNano(), size: src.Size, edge: edge}
		if !ps.known || ps.key != k {
			ps.key, ps.known, ps.failed, ps.checked = k, true, false, time.Now()
		}
		bmp, hit := s.readyLocked(src.Path, ps)
		if hit {
			s.hits++
		}
		s.mu.Unlock()
		return bmp
	}

	if !ps.known || s.revalidate > 0 && time.Since(ps.checked) > s.revalidate {
		if !ps.busy && s.files != nil {
			ps.busy = true
			ps.checked = time.Now()
			s.resolves++
			go s.resolve(src.Path, edge)
		}
		// A stale thumbnail keeps showing until its replacement is ready: no
		// icon flash while the stat is in flight.
		bmp, _ := s.readyLocked(src.Path, ps)
		s.mu.Unlock()
		return bmp
	}
	bmp, hit := s.readyLocked(src.Path, ps)
	if hit {
		s.hits++
	}
	s.mu.Unlock()
	return bmp
}

// readyLocked answers from the cache, publishing a renderer bitmap for a
// decoded frame the first time it is drawn. It starts a decode when the key is
// known but its entry was evicted or has not been loaded yet.
func (s *Store) readyLocked(path string, ps *pathState) (*ui.Bitmap, bool) {
	if !ps.known || ps.failed {
		return nil, false
	}
	e := s.entries[ps.key]
	if e == nil {
		e = &entry{key: ps.key}
		s.addLocked(e)
		s.startDecode(path, e)
		return nil, false
	}
	if e.failed {
		return nil, false
	}
	if !e.started {
		s.startDecode(path, e)
	}
	s.touchLocked(e)
	if e.bitmap != nil {
		return e.bitmap, true
	}
	if e.frame != nil {
		e.bitmap = ui.NewBitmap(e.frame)
		e.frame = nil
		return e.bitmap, true
	}
	return nil, false
}

// resolve stats one path on a worker and starts a decode for its current
// content if the store does not have it yet.
func (s *Store) resolve(path string, edge int) {
	info, err := s.files.Stat(path)
	s.mu.Lock()
	ps := s.paths[path]
	if ps == nil {
		s.mu.Unlock()
		return
	}
	ps.busy = false
	ps.checked = time.Now()
	if err != nil || info == nil || !info.Mode().IsRegular() {
		ps.known, ps.failed = false, true
		s.mu.Unlock()
		s.wake()
		return
	}
	k := key{mod: info.ModTime().UnixNano(), size: info.Size(), ino: fileID(info), edge: edge}
	if ps.known && ps.key == k {
		s.mu.Unlock()
		s.wake()
		return
	}
	ps.key, ps.known, ps.failed = k, true, false
	if s.entries[k] == nil {
		e := &entry{key: k}
		s.addLocked(e)
		s.startDecode(path, e)
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	s.wake()
}

// startDecode runs one loader call on a worker. The entry is already in the
// map, so a second path with the same identity joins the decode instead of
// asking the loader again.
func (s *Store) startDecode(path string, e *entry) {
	if e.started || s.inflight >= s.maxInflight {
		// The next frame retries: a finished decode wakes the host, and the
		// row that is still waiting starts then.
		return
	}
	e.started = true
	s.inflight++
	// One bounded decode queue, shared with the editor's pictures: a folder of
	// images arriving at once must not start a decode per file.
	images.SubmitDecode(func() {
		defer func() {
			s.mu.Lock()
			s.inflight--
			s.mu.Unlock()
			s.wake()
		}()
		img, err := s.load(path, e.key)
		s.mu.Lock()
		current := s.entries[e.key]
		if current != e {
			// The entry was evicted while the decoder worked; the result is
			// useful to nobody, so drop it.
			s.mu.Unlock()
			return
		}
		if err != nil || img == nil {
			e.failed = true
			s.mu.Unlock()
			s.wake()
			return
		}
		b := img.Bounds()
		e.frame = img
		e.pixels = int64(b.Dx()) * int64(b.Dy())
		s.pixels += e.pixels
		s.evictLocked(e)
		s.mu.Unlock()
		s.wake()
	})
}

func (s *Store) addLocked(e *entry) {
	s.entries[e.key] = e
	s.lru.PushFront(e)
}

func (s *Store) touchLocked(e *entry) {
	for elem := s.lru.Front(); elem != nil; elem = elem.Next() {
		if elem.Value == e {
			s.lru.MoveToFront(elem)
			return
		}
	}
}

// evictLocked drops the oldest entries until both caps hold. keep is allowed
// to stay even when it alone exceeds the pixel cap, so a large caller's first
// thumbnail is still drawable.
func (s *Store) evictLocked(keep *entry) {
	for (len(s.entries) > s.maxEntries || s.pixels > s.maxPixels) && s.lru.Len() > 1 {
		back := s.lru.Back()
		if back.Value == keep {
			// The entry being admitted is not the victim of its own
			// admission; move it out of the way of the oldest.
			s.lru.MoveToFront(back)
			back = s.lru.Back()
		}
		e := back.Value.(*entry)
		s.lru.Remove(back)
		delete(s.entries, e.key)
		s.pixels -= e.pixels
	}
}

func (s *Store) wake() {
	if s.onReady != nil {
		s.onReady()
	}
}

// edgeFor is the decoded square's side in device pixels. It is a canonical
// display width (imagebitmap.TargetWidth, which rounds up the DIP slot at the
// window's density onto the shared ladder), clamped to the store's tiny
// budget: 14 DIP draws 28 px at 2x and decodes exactly 28, so a thumbnail
// stays a 3 KB square rather than following the ladder's next step.
//
// The clamp is the one place a drawn edge can exceed its decode: at 4x a 40
// DIP search row draws 160 px and the 128 px cap softens it (a deliberate
// storage trade, see maxEdge). The key stores this same bucketed edge, so a
// policy or density change misses the persistent blob instead of drawing a
// square that is not its own.
func edgeFor(size float32) int {
	if size <= 0 {
		size = SlotSize
	}
	edge := imagebitmap.TargetWidth(size)
	return min(max(edge, minEdge), maxEdge)
}

// decodeFile reads and decodes one local picture.
func (s *Store) decodeFile(path string, edge int) (image.Image, error) {
	if s.files == nil {
		return nil, images.ErrLocalFilesRequired
	}
	data, err := s.files.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return DecodeSquare(data, edge)
}

// load resolves one content key from the persistent cache or the source. It
// always runs on a decode worker, so neither the disk read nor the cold
// full-plane decode touches the frame path. On a cold miss the encoded blob
// is written before the entry is published; the write is part of this worker
// turn rather than a second goroutine whose lifetime the store would have to
// own. At 28 px the whole encode+write is well under a millisecond against a
// 70-100 ms source decode.
func (s *Store) load(path string, k key) (image.Image, error) {
	cacheKey := ""
	if s.cache != nil {
		cacheKey = s.cacheKey(path, k)
	}
	if cacheKey != "" {
		if data, err := s.cache.Read(cacheKey); err == nil {
			if img := decodeCachedThumbnail(data, k.edge); img != nil {
				s.mu.Lock()
				s.diskHits++
				s.mu.Unlock()
				return img, nil
			}
			// A truncated, corrupt, or older-policy blob must never be drawn
			// or keep shadowing the source; replace it with a fresh encode.
			_ = s.cache.Delete(cacheKey)
		}
		s.mu.Lock()
		s.diskMisses++
		s.mu.Unlock()
	}
	s.mu.Lock()
	s.decodes++
	s.mu.Unlock()
	img, err := s.decode(path, k.edge)
	if err != nil || img == nil {
		return img, err
	}
	if cacheKey != "" {
		// The key names an edge×edge square. A custom decoder is expected to
		// return one already; normalise rather than store a blob whose box
		// would be rejected as legacy on the next launch.
		stored := img
		if b := img.Bounds(); b.Dx() != k.edge || b.Dy() != k.edge {
			stored = Square(img, k.edge)
		}
		if blob, err := encodeThumbnail(stored); err == nil && len(blob) <= maxEncodedThumbnailBytes {
			if err := s.cache.Write(cacheKey, blob); err == nil {
				s.mu.Lock()
				s.diskWrites++
				s.diskBytes += int64(len(blob))
				s.mu.Unlock()
			}
		}
	}
	return img, nil
}

// cacheKey hashes the source identity, its modification stamp, the requested
// pixel box, and the encoding policy. It is deliberately not a hash of the
// file bytes: hashing a 4000x3000 JPEG per request would cost more than the
// decode the cache exists to avoid, and mtime+size already change when a file
// is replaced. The resolved path keeps two files with identical stamps apart
// (on a filesystem that only records whole seconds, for example), while
// EvalSymlinks keeps a symlink and its target on one key. A data URL is
// skipped rather than copied into a key; remote URLs are hashed as their own
// identity, even though this store's decoder is local-only.
func (s *Store) cacheKey(path string, k key) string {
	identity := strings.TrimSpace(path)
	if identity == "" {
		return ""
	}
	lower := strings.ToLower(identity)
	if strings.HasPrefix(lower, "data:") {
		return ""
	}
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		if abs, err := filepath.Abs(identity); err == nil {
			identity = abs
		}
		identity = filepath.Clean(identity)
		if s.files != nil {
			if resolved, err := s.files.EvalSymlinks(identity); err == nil && resolved != "" {
				identity = filepath.Clean(resolved)
			}
		}
	}
	h := sha256.New()
	h.Write([]byte(encodedThumbnailVersion))
	var word [8]byte
	writeUint64 := func(v uint64) {
		binary.BigEndian.PutUint64(word[:], v)
		h.Write(word[:])
	}
	writeUint64(uint64(len(identity)))
	h.Write([]byte(identity))
	writeUint64(uint64(k.mod))
	writeUint64(uint64(k.size))
	writeUint64(uint64(k.edge))
	return hex.EncodeToString(h.Sum(nil))
}

// decodeCachedThumbnail decodes one small square blob. image.Decode returns
// the first frame of an animated GIF, matching the still-only source rule. A
// blob whose box differs from the requested edge is legacy or stale, not a
// thumbnail under this key, so the caller deletes it and re-decodes the source.
func decodeCachedThumbnail(data []byte, edge int) image.Image {
	if len(data) == 0 || len(data) > maxEncodedThumbnailBytes {
		return nil
	}
	// Validate the header before decoding: a corrupt file must not turn into a
	// decompression bomb just because it is in the cache directory.
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 ||
		config.Width > maxDecodeWidth || config.Height > maxDecodeWidth {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil || img == nil {
		return nil
	}
	b := img.Bounds()
	if b.Dx() != edge || b.Dy() != edge {
		return nil
	}
	// The blob is already the requested square. Avoid the resampler's scratch
	// buffers; only the RGBA upload copy remains.
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba
	}
	dst := image.NewRGBA(image.Rect(0, 0, edge, edge))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return dst
}

// encodeThumbnail chooses the smallest lossless-or-near-lossless encoding for
// one square:
//
//   - any translucent pixel -> PNG, because JPEG has no alpha;
//   - an opaque picture with at most pngColorLimit colours -> PNG, which is
//     both smaller and free of ringing around text and UI edges;
//   - anything else -> JPEG q85, where a photo costs ~0.9 KB at 28 px and
//     ~1.6 KB at 64 px.
//
// The rule depends on the decoded pixels, not the file extension, so a
// screenshot saved as JPEG still gets PNG and an opaque PNG photo gets JPEG.
// Counting colours stays well under a millisecond once per cold miss, against
// the tens of milliseconds the source decode already spent.
//
// Measured at 28/48/56/64/80 px with synthetic content: smooth photo JPEG
// 0.9/1.2/1.5/1.6/2.0 KB (a high-frequency test photo is 1.2/1.9/2.7/3.0 KB
// at 28/48/56/64); screenshot PNG 0.14/0.18/0.19/0.22/0.24 KB; alpha gradient
// PNG 1.8/4.4/5.9/7.3/10.4 KB, a flat alpha logo 0.4/0.6/0.7/0.8 KB. A 64 px
// alpha gradient is the one case above the 6 KB target; PNG is still the only
// lossless alpha option in the stdlib and remains well below the 16 KB raw
// RGBA square.
func encodeThumbnail(img image.Image) ([]byte, error) {
	if img == nil {
		return nil, errors.New("thumbnail: no picture to encode")
	}
	var buf bytes.Buffer
	if usePNG(img) {
		encoder := png.Encoder{CompressionLevel: png.BestCompression}
		if err := encoder.Encode(&buf, img); err != nil {
			return nil, err
		}
	} else if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func usePNG(img image.Image) bool {
	if imageHasAlpha(img) {
		return true
	}
	return distinctColors(img, pngColorLimit) <= pngColorLimit
}

// imageHasAlpha scans the decoded square. At most 128*128 pixels, so the scan
// is a few microseconds and far cheaper than carrying alpha state through the
// decode pipeline.
func imageHasAlpha(img image.Image) bool {
	if img == nil {
		return false
	}
	b := img.Bounds()
	if rgba, ok := img.(*image.RGBA); ok {
		for y := b.Min.Y; y < b.Max.Y; y++ {
			row := rgba.Pix[(y-b.Min.Y)*rgba.Stride:]
			for x := 0; x < b.Dx(); x++ {
				if row[x*4+3] != 0xff {
					return true
				}
			}
		}
		return false
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0xffff {
				return true
			}
		}
	}
	return false
}

// distinctColors stops counting once limit+1 colours are known. It only runs
// for opaque non-JPEG sources, where the count decides PNG versus JPEG.
func distinctColors(img image.Image, limit int) int {
	if img == nil || limit < 0 {
		return 0
	}
	seen := make(map[uint32]struct{}, min(limit+1, 512))
	b := img.Bounds()
	if rgba, ok := img.(*image.RGBA); ok {
		for y := b.Min.Y; y < b.Max.Y; y++ {
			row := rgba.Pix[(y-b.Min.Y)*rgba.Stride:]
			for x := 0; x < b.Dx(); x++ {
				i := x * 4
				c := uint32(row[i])<<24 | uint32(row[i+1])<<16 | uint32(row[i+2])<<8 | uint32(row[i+3])
				if _, ok := seen[c]; !ok {
					seen[c] = struct{}{}
					if len(seen) > limit {
						return len(seen)
					}
				}
			}
		}
		return len(seen)
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			c := uint32(r>>8)<<24 | uint32(g>>8)<<16 | uint32(bl>>8)<<8 | uint32(a>>8)
			if _, ok := seen[c]; !ok {
				seen[c] = struct{}{}
				if len(seen) > limit {
					return len(seen)
				}
			}
		}
	}
	return len(seen)
}

// DecodeSquare decodes data into a square edge×edge cover crop of the
// picture's centre. It is exported for tests and for a host that already holds
// the bytes; the Store's own loader calls it.
//
// The decode width follows the source's aspect: a wide picture is decoded
// wider so its shorter axis still supplies edge pixels, and a tall one is
// decoded only edge pixels wide. maxDecodeWidth bounds the wide case. The
// retained picture is the square, never the source's plane. Only the first
// frame is decoded: a thumbnail is a still, and decoding a GIF's whole
// animation would cost transient megabytes the store never advances.
func DecodeSquare(data []byte, edge int) (image.Image, error) {
	if len(data) == 0 {
		return nil, errors.New("thumbnail: empty image")
	}
	if edge <= 0 {
		edge = edgeFor(SlotSize)
	}
	width := edge
	if config, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil &&
		config.Width > 0 && config.Height > 0 {
		if config.Width >= config.Height {
			width = int(math.Ceil(float64(edge) * float64(config.Width) / float64(config.Height)))
		}
	} else {
		// SVG and formats without a header the standard decoder knows: the
		// rasterizer needs a width, and four times the slot leaves a wide
		// vector enough of its shorter axis to crop.
		width = edge * 4
	}
	width = min(max(width, edge), maxDecodeWidth)
	// A thumbnail is one still square: decoding only a GIF's first frame keeps
	// the store from paying to compose an animation it can never draw.
	decoded, err := images.DecodeStillAt(data, width, nil)
	if err != nil {
		return nil, err
	}
	if len(decoded.Frames) == 0 || decoded.Frames[0] == nil {
		return nil, errors.New("thumbnail: image has no frame")
	}
	return Square(decoded.Frames[0], edge), nil
}

// Square returns the centre edge×edge crop of img, scaled with its aspect
// preserved: cover, never squash. A source smaller than edge is enlarged, not
// padded.
func Square(img image.Image, edge int) image.Image {
	if img == nil || edge <= 0 {
		return nil
	}
	b := img.Bounds()
	side := min(b.Dx(), b.Dy())
	if side <= 0 {
		return nil
	}
	sx := b.Min.X + (b.Dx()-side)/2
	sy := b.Min.Y + (b.Dy()-side)/2
	src := image.Rect(sx, sy, sx+side, sy+side)
	dst := image.NewRGBA(image.Rect(0, 0, edge, edge))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, src, xdraw.Src, nil)
	return dst
}
