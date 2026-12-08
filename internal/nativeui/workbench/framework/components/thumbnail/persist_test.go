package thumbnail

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wheregrassdreams/tarn/platform"
)

// memCache is a disk-free CacheStore for the component tests. The platform
// store's own tests cover atomic writes, permissions, and quota.
type memCache struct {
	mu      sync.Mutex
	blobs   map[string][]byte
	reads   int
	writes  int
	deletes int
	fail    bool
}

func newMemCache() *memCache { return &memCache{blobs: make(map[string][]byte)} }

func (c *memCache) Read(key string) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reads++
	if c.fail {
		return nil, errors.New("cache unavailable")
	}
	data, ok := c.blobs[key]
	if !ok {
		return nil, os.ErrNotExist
	}
	return append([]byte(nil), data...), nil
}

func (c *memCache) Write(key string, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.writes++
	if c.fail {
		return errors.New("cache unavailable")
	}
	c.blobs[key] = append([]byte(nil), data...)
	return nil
}

func (c *memCache) Delete(key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.deletes++
	if c.fail {
		return errors.New("cache unavailable")
	}
	delete(c.blobs, key)
	return nil
}

func (c *memCache) size() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.blobs)
}

func (c *memCache) keys() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	keys := make([]string, 0, len(c.blobs))
	for key := range c.blobs {
		keys = append(keys, key)
	}
	return keys
}

func (c *memCache) peek(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	data, ok := c.blobs[key]
	return append([]byte(nil), data...), ok
}

func (c *memCache) put(key string, data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.blobs[key] = append([]byte(nil), data...)
}

// photo is opaque with many colours, so the format policy must choose JPEG.
func photo(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x*7 + y*3) % 251),
				G: uint8((x*13 + y*11) % 241),
				B: uint8((x*17 + y*19) % 239),
				A: 255,
			})
		}
	}
	return img
}

// screenshot is opaque but has very few colours: white paper, black text-like
// bars, and one blue control. JPEG would ring along every bar; PNG is smaller.
func screenshot(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{250, 250, 250, 255}
			if y%(max(2, h/12)) < max(1, h/24) && x > w/10 && x < w*9/10 {
				c = color.RGBA{32, 32, 32, 255}
			}
			if x > w*6/10 && x < w*9/10 && y > h*6/10 && y < h*9/10 {
				c = color.RGBA{40, 100, 230, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// translucent is a round gradient with a genuinely translucent edge.
func translucent(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			dx := x - w/2
			dy := y - h/2
			if dx*dx+dy*dy > (w/2)*(w/2) {
				continue
			}
			img.SetRGBA(x, y, color.RGBA{R: 220, G: 40, B: 90, A: uint8(240 - x*3)})
		}
	}
	return img
}

// TestRealDiskStoreIsReusedByASecondStore exercises the full path: the
// component's key and encode on one Store instance, an atomic file on disk,
// and a warm hit from a second Store instance built over the same directory.
func TestRealDiskStoreIsReusedByASecondStore(t *testing.T) {
	root := t.TempDir()
	cache := platform.NewThumbnailStore(root, 1<<20)
	src := Source{Path: filepath.Join(t.TempDir(), "photo.jpg"), ModTime: time.Unix(1_700_000_000, 0), Size: 4096}

	firstDecoder := &countDecode{pic: photo(96, 96)}
	first := NewStore(Options{Decode: firstDecoder.decode, Cache: cache, Revalidate: -1})
	waitThumbnail(t, first, src, SlotSize)
	if got := firstDecoder.calls.Load(); got != 1 {
		t.Fatalf("cold decode calls = %d, want 1", got)
	}

	secondDecoder := &countDecode{pic: solid(40, 40, color.RGBA{A: 255})}
	second := NewStore(Options{Decode: secondDecoder.decode, Cache: cache, Revalidate: -1})
	if bmp := waitThumbnail(t, second, src, SlotSize); bmp == nil {
		t.Fatal("second store drew no thumbnail from the disk blob")
	}
	if got := secondDecoder.calls.Load(); got != 0 {
		t.Fatalf("second store decoded the source %d times, want 0", got)
	}
	if got := second.Stats().Decodes; got != 0 {
		t.Fatalf("second store reports %d cold source decodes, want 0", got)
	}
	entries, err := os.ReadDir(filepath.Join(root, platform.ThumbnailDirName))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("thumbnail directory has %d files, want 1", len(entries))
	}
	name := entries[0].Name()
	if len(name) != 64 {
		t.Fatalf("thumbnail filename %q is not a 64-character digest", name)
	}
	if strings.Contains(name, "photo") || strings.Contains(name, string(filepath.Separator)) {
		t.Fatalf("thumbnail filename %q leaks the source path", name)
	}
}

func TestEncodedThumbnailIsReusedByASecondStore(t *testing.T) {
	cache := newMemCache()
	firstDecoder := &countDecode{pic: photo(96, 96)}
	src := Source{Path: filepath.Join(t.TempDir(), "photo.jpg"), ModTime: time.Unix(1_700_000_000, 0), Size: 4096}
	first := NewStore(Options{Decode: firstDecoder.decode, Cache: cache, Revalidate: -1})
	if bmp := waitThumbnail(t, first, src, SlotSize); bmp == nil {
		t.Fatal("first store produced no thumbnail")
	}
	if got := firstDecoder.calls.Load(); got != 1 {
		t.Fatalf("cold decode calls = %d, want 1", got)
	}
	if got := cache.writes; got != 1 {
		t.Fatalf("persistent writes = %d, want 1", got)
	}
	if got := cache.size(); got != 1 {
		t.Fatalf("persistent blobs = %d, want 1", got)
	}

	secondDecoder := &countDecode{pic: solid(40, 40, color.RGBA{R: 1, G: 2, B: 3, A: 255})}
	second := NewStore(Options{Decode: secondDecoder.decode, Cache: cache, Revalidate: -1})
	if bmp := waitThumbnail(t, second, src, SlotSize); bmp == nil {
		t.Fatal("second store drew no thumbnail from the persistent blob")
	}
	if got := secondDecoder.calls.Load(); got != 0 {
		t.Fatalf("warm store decoded the source %d times, want 0", got)
	}
	stats := second.Stats()
	if stats.DiskHits != 1 || stats.DiskMisses != 0 {
		t.Fatalf("second store disk stats = %+v, want one hit and no miss", stats)
	}
	if stats.Decodes != 0 {
		t.Fatalf("second store reports %d cold source decodes, want 0", stats.Decodes)
	}
}

func TestPersistentKeyChangesWithSourceStamp(t *testing.T) {
	cache := newMemCache()
	decoder := &countDecode{pic: photo(48, 48)}
	s := NewStore(Options{Decode: decoder.decode, Cache: cache, Revalidate: -1})
	first := Source{Path: "/vault/photo.jpg", ModTime: time.Unix(1_700_000_000, 0), Size: 100}
	waitThumbnail(t, s, first, SlotSize)
	if got := cache.size(); got != 1 {
		t.Fatalf("persistent blobs = %d, want 1", got)
	}

	// A different modification stamp is a different file version: the key
	// changes and the source is decoded again even though both stamps could
	// have come from a coarse filesystem.
	changed := first
	changed.ModTime = first.ModTime.Add(time.Second)
	waitThumbnail(t, s, changed, SlotSize)
	if got := decoder.calls.Load(); got != 2 {
		t.Fatalf("decode calls after a modification = %d, want 2", got)
	}
	if got := cache.size(); got != 2 {
		t.Fatalf("persistent blobs after a modification = %d, want 2 distinct keys", got)
	}
	// Size alone is also part of the identity.
	resized := first
	resized.Size = first.Size + 1
	waitThumbnail(t, s, resized, SlotSize)
	if got := decoder.calls.Load(); got != 3 {
		t.Fatalf("decode calls after a size change = %d, want 3", got)
	}
	if got := cache.size(); got != 3 {
		t.Fatalf("persistent blobs after a size change = %d, want 3", got)
	}
}

// TestAReplacedFileReDecodesDespiteThePersistentCache: the file's new mtime
// changes the persistent key, so the old blob cannot mask the replacement.
func TestAReplacedFileReDecodesDespiteThePersistentCache(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "picture.png")
	write := func(c color.RGBA) {
		t.Helper()
		img := solid(40, 40, c)
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	write(color.RGBA{R: 220, G: 30, B: 30, A: 255})
	cache := newMemCache()
	s := NewStore(Options{Files: localFiles{}, Cache: cache, Revalidate: time.Hour})
	src := Source{Path: path}
	waitThumbnail(t, s, src, SlotSize)
	if got := s.Stats().Decodes; got != 1 {
		t.Fatalf("decode count = %d, want 1", got)
	}

	write(color.RGBA{R: 30, G: 30, B: 220, A: 255})
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	s.Invalidate()
	deadline := time.Now().Add(3 * time.Second)
	for s.Stats().Decodes < 2 {
		s.Thumbnail(src, SlotSize)
		if time.Now().After(deadline) {
			t.Fatal("a replaced file was served from the old persistent blob")
		}
		time.Sleep(time.Millisecond)
	}
	deadline = time.Now().Add(3 * time.Second)
	for cache.size() < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("persistent blobs after replacement = %d, want 2", cache.size())
		}
		time.Sleep(time.Millisecond)
	}
}

func TestCorruptPersistentBlobFallsBackAndIsReplaced(t *testing.T) {
	cache := newMemCache()
	src := Source{Path: "/vault/corrupt.jpg", ModTime: time.Unix(1_700_000_000, 0), Size: 55}
	firstDecoder := &countDecode{pic: photo(64, 64)}
	first := NewStore(Options{Decode: firstDecoder.decode, Cache: cache, Revalidate: -1})
	waitThumbnail(t, first, src, SlotSize)
	keys := cache.keys()
	if len(keys) != 1 {
		t.Fatalf("persistent keys = %v, want one", keys)
	}
	cache.put(keys[0], []byte("this is not an image"))

	secondDecoder := &countDecode{pic: photo(64, 64)}
	second := NewStore(Options{Decode: secondDecoder.decode, Cache: cache, Revalidate: -1})
	if bmp := waitThumbnail(t, second, src, SlotSize); bmp == nil {
		t.Fatal("corrupt blob left the thumbnail undrawable")
	}
	if got := secondDecoder.calls.Load(); got != 1 {
		t.Fatalf("full decode after a corrupt blob = %d, want 1", got)
	}
	replaced, ok := cache.peek(keys[0])
	if !ok {
		t.Fatal("corrupt blob was removed but not replaced")
	}
	if _, _, err := image.Decode(bytes.NewReader(replaced)); err != nil {
		t.Fatalf("replacement blob is still corrupt: %v", err)
	}
	if got := second.Stats().DiskMisses; got != 1 {
		t.Fatalf("disk misses after corrupt blob = %d, want 1", got)
	}
}

func TestEncodingPolicyMatchesContent(t *testing.T) {
	jpegMagic := []byte{0xff, 0xd8}
	pngMagic := []byte{0x89, 'P', 'N', 'G'}
	cases := []struct {
		name string
		img  image.Image
		path string
		want []byte
	}{
		{"photo", photo(64, 64), "/vault/photo.jpg", jpegMagic},
		{"screenshot", screenshot(64, 64), "/vault/screenshot.png", pngMagic},
		{"opaque-png-photo", photo(64, 64), "/vault/photo.png", jpegMagic},
		{"jpeg-named-graphic", screenshot(64, 64), "/vault/shot.jpeg", pngMagic},
		{"translucent", translucent(64, 64), "/vault/logo.jpg", pngMagic},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			blob, err := encodeThumbnail(tc.img)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.HasPrefix(blob, tc.want) {
				t.Fatalf("encoded %s starts with % x, want % x", tc.path, blob[:min(8, len(blob))], tc.want)
			}
			if _, _, err := image.Decode(bytes.NewReader(blob)); err != nil {
				t.Fatalf("encoded blob does not decode: %v", err)
			}
		})
	}
}

func TestEncodedBlobSizesStayWithinBudget(t *testing.T) {
	for _, edge := range []int{28, 48, 56, 64} {
		jpegBlob, err := encodeThumbnail(photo(edge, edge))
		if err != nil {
			t.Fatal(err)
		}
		pngBlob, err := encodeThumbnail(screenshot(edge, edge))
		if err != nil {
			t.Fatal(err)
		}
		alphaBlob, err := encodeThumbnail(translucent(edge, edge))
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%d px: photo JPEG %d B, screenshot PNG %d B, alpha PNG %d B", edge, len(jpegBlob), len(pngBlob), len(alphaBlob))
		limit := 6 << 10
		if edge == 28 {
			limit = 3 << 10
		}
		if len(jpegBlob) > limit {
			t.Fatalf("%d px photo JPEG = %d B, want <= %d", edge, len(jpegBlob), limit)
		}
		if len(pngBlob) > limit {
			t.Fatalf("%d px screenshot PNG = %d B, want <= %d", edge, len(pngBlob), limit)
		}
		if edge <= 56 && len(alphaBlob) > limit {
			t.Fatalf("%d px alpha PNG = %d B, want <= %d", edge, len(alphaBlob), limit)
		}
		if edge == 64 && len(alphaBlob) > 8<<10 {
			t.Fatalf("%d px alpha PNG = %d B, want <= 8 KiB", edge, len(alphaBlob))
		}
	}
}

func TestUnavailableCacheFallsBackToDecode(t *testing.T) {
	cache := &memCache{blobs: make(map[string][]byte), fail: true}
	decoder := &countDecode{pic: photo(48, 48)}
	s := NewStore(Options{Decode: decoder.decode, Cache: cache, Revalidate: -1})
	src := Source{Path: "/vault/photo.jpg", ModTime: time.Unix(1_700_000_000, 0), Size: 10}
	if bmp := waitThumbnail(t, s, src, SlotSize); bmp == nil {
		t.Fatal("an unavailable cache prevented the thumbnail")
	}
	if got := decoder.calls.Load(); got != 1 {
		t.Fatalf("decode calls with an unavailable cache = %d, want 1", got)
	}
	if got := s.Stats().DiskWrites; got != 0 {
		t.Fatalf("disk writes with an unavailable cache = %d, want 0", got)
	}
}

func TestConcurrentRequestsShareOnePersistentWrite(t *testing.T) {
	cache := newMemCache()
	release := make(chan struct{})
	decoder := &countDecode{pic: photo(64, 64), block: release}
	s := NewStore(Options{Decode: decoder.decode, Cache: cache, Revalidate: -1})
	src := Source{Path: "/vault/photo.jpg", ModTime: time.Unix(1_700_000_000, 0), Size: 10}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 40 {
				s.Thumbnail(src, SlotSize)
			}
		}()
	}
	wg.Wait()
	waitCalls(t, decoder, 1)
	time.Sleep(5 * time.Millisecond)
	if got := decoder.calls.Load(); got != 1 {
		t.Fatalf("single-flight decodes = %d, want 1", got)
	}
	close(release)
	waitThumbnail(t, s, src, SlotSize)
	if got := cache.writes; got != 1 {
		t.Fatalf("persistent writes for one key = %d, want 1", got)
	}
}

func TestPersistentKeyDoesNotContainTheSourcePath(t *testing.T) {
	s := NewStore(Options{})
	src := "/home/alice/private/secret-photo.jpg"
	digest := s.cacheKey(src, key{mod: 1, size: 2, edge: 28})
	if len(digest) != 64 {
		t.Fatalf("cache key = %q, want 64 hex characters", digest)
	}
	for _, r := range digest {
		if !strings.ContainsRune("0123456789abcdef", r) {
			t.Fatalf("cache key %q contains a non-hash character", digest)
		}
	}
	for _, fragment := range []string{"alice", "private", "secret", "photo", "jpg", string(filepath.Separator)} {
		if strings.Contains(digest, fragment) {
			t.Fatalf("cache key %q leaks %q", digest, fragment)
		}
	}
	if got := s.cacheKey("data:image/png;base64,"+strings.Repeat("A", 1024), key{mod: 1, size: 2, edge: 28}); got != "" {
		t.Fatal("a data URL was used as a persistent key")
	}
}

func TestPersistentKeyIncludesThePixelBox(t *testing.T) {
	s := NewStore(Options{})
	path := "/vault/photo.jpg"
	a := s.cacheKey(path, key{mod: 1, size: 2, edge: 28})
	b := s.cacheKey(path, key{mod: 1, size: 2, edge: 80})
	if a == b {
		t.Fatal("different pixel boxes share one persistent key")
	}
}

func TestDecodeCachedThumbnailRejectsWrongPolicy(t *testing.T) {
	// An opaque all-white 128 px PNG is valid, but a blob that decodes to an
	// image larger than the decode width is treated as legacy rather than
	// scaled into a thumbnail.
	big := image.NewRGBA(image.Rect(0, 0, maxDecodeWidth+1, 8))
	var buf bytes.Buffer
	if err := png.Encode(&buf, big); err != nil {
		t.Fatal(err)
	}
	if got := decodeCachedThumbnail(buf.Bytes(), 28); got != nil {
		t.Fatal("oversized cached blob was accepted")
	}
	var jpegBuf bytes.Buffer
	if err := jpeg.Encode(&jpegBuf, screenshot(28, 28), nil); err != nil {
		t.Fatal(err)
	}
	if got := decodeCachedThumbnail(jpegBuf.Bytes(), 28); got == nil {
		t.Fatal("valid cached JPEG was rejected")
	}
}
