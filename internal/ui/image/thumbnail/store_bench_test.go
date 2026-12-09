package thumbnail

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

// fixtureJPEG creates the 4000x3000 source the audit measured: a full-plane
// photo-like JPEG whose decode, not its transfer, dominates a cold thumbnail.
func fixtureJPEG(b testing.TB) []byte {
	b.Helper()
	src := image.NewRGBA(image.Rect(0, 0, 4000, 3000))
	for y := range 3000 {
		for x := range 4000 {
			src.SetRGBA(x, y, color.RGBA{
				R: uint8((x*7 + y*3) % 251),
				G: uint8((x*13 + y*11) % 241),
				B: uint8((x*17 + y*19) % 239),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, &jpeg.Options{Quality: 85}); err != nil {
		b.Fatal(err)
	}
	return buf.Bytes()
}

type fixtureFiles struct{ data []byte }

func (f fixtureFiles) Stat(string) (os.FileInfo, error) { return nil, os.ErrNotExist }
func (f fixtureFiles) ReadFile(string) ([]byte, error)  { return f.data, nil }
func (f fixtureFiles) EvalSymlinks(p string) (string, error) {
	return filepath.Clean(p), nil
}

func BenchmarkColdFullPlaneDecode(b *testing.B) {
	data := fixtureJPEG(b)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := DecodeSquare(data, 28); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWarmEncodedBlobDecode(b *testing.B) {
	img, err := DecodeSquare(fixtureJPEG(b), 28)
	if err != nil {
		b.Fatal(err)
	}
	blob, err := encodeThumbnail(img)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if decodeCachedThumbnail(blob, 28) == nil {
			b.Fatal("cached blob did not decode")
		}
	}
}

// TestMeasureThumbnailPaths is an opt-in report generator; ordinary test runs
// skip it. TARN_THUMB_MEASURE=1 go test ./... -run TestMeasureThumbnailPaths -v
func TestMeasureThumbnailPaths(t *testing.T) {
	if os.Getenv("TARN_THUMB_MEASURE") == "" {
		t.Skip("set TARN_THUMB_MEASURE=1 to run the storage measurements")
	}
	data := fixtureJPEG(t)
	files := fixtureFiles{data: data}
	src := Source{Path: "/vault/measure-photo.jpg", ModTime: time.Unix(1_700_000_000, 0), Size: int64(len(data))}
	edge := edgeFor(SlotSize)

	measure := func(name string, cache CacheStore, decode func(string, int) (image.Image, error)) (time.Duration, uint64) {
		t.Helper()
		ready := make(chan struct{})
		var once sync.Once
		store := NewStore(Options{
			Files:   files,
			Decode:  decode,
			Cache:   cache,
			OnReady: func() { once.Do(func() { close(ready) }) },
		})
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()
		if bmp := store.Thumbnail(src, SlotSize); bmp != nil {
			t.Fatal("the first lookup decoded on the frame path")
		}
		select {
		case <-ready:
		case <-time.After(30 * time.Second):
			t.Fatal(name + " never became ready")
		}
		elapsed := time.Since(start)
		runtime.ReadMemStats(&after)
		if got := store.Thumbnail(src, SlotSize); got == nil {
			t.Fatal(name + " was not ready after its callback")
		}
		return elapsed, after.TotalAlloc - before.TotalAlloc
	}

	decoded, err := DecodeSquare(data, edge)
	if err != nil {
		t.Fatal(err)
	}
	encodeStart := time.Now()
	encoded, err := encodeThumbnail(decoded)
	if err != nil {
		t.Fatal(err)
	}
	encodeTime := time.Since(encodeStart)

	cache := newMemCache()
	cold, coldAlloc := measure("cold", cache, nil)
	key := cache.keys()
	if len(key) != 1 {
		t.Fatalf("cold store wrote %d blobs, want 1", len(key))
	}
	blob, _ := cache.peek(key[0])
	warmDecode := func(string, int) (image.Image, error) {
		t.Error("the warm path decoded the source")
		return nil, nil
	}
	warm, warmAlloc := measure("warm", cache, warmDecode)
	t.Logf("edge=%d source=%d bytes", edge, len(data))
	t.Logf("cold first paint: %v, total alloc %d KiB", cold, coldAlloc>>10)
	t.Logf("warm first paint: %v, total alloc %d KiB", warm, warmAlloc>>10)
	t.Logf("persistent blob: %d bytes", len(blob))
	t.Logf("encode only: %v, %d bytes", encodeTime, len(encoded))
	if warm >= cold {
		t.Fatalf("warm path %v is not faster than cold %v", warm, cold)
	}
}
