package thumbnail

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/icons"
)

func solid(w, h int, c color.RGBA) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// banded is three equal bands along the longer axis: green, red, blue. A
// centre crop is red; a squash that squeezed the whole source into the square
// would keep all three.
func banded(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	horizontal := w >= h
	long := max(w, h)
	for y := range h {
		for x := range w {
			at := y
			if horizontal {
				at = x
			}
			third := long / 3
			c := color.RGBA{R: 0, G: 180, B: 0, A: 255}
			switch {
			case at >= third && at < 2*third:
				c = color.RGBA{R: 220, G: 20, B: 20, A: 255}
			case at >= 2*third:
				c = color.RGBA{R: 20, G: 20, B: 220, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// countDecode is a loader that counts its calls and hands back a solid picture.
type countDecode struct {
	calls atomic.Int64
	pic   image.Image
	block chan struct{} // when set, a call waits for it to close
}

func (d *countDecode) decode(string, int) (image.Image, error) {
	d.calls.Add(1)
	if d.block != nil {
		<-d.block
	}
	return d.pic, nil
}

// waitCalls waits for the loader's call count to reach at least want.
func waitCalls(t *testing.T, d *countDecode, want int64) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for d.calls.Load() < want {
		if time.Now().After(deadline) {
			t.Fatalf("loader calls = %d, want %d", d.calls.Load(), want)
		}
		time.Sleep(time.Millisecond)
	}
}

// waitThumbnail asks again as a frame would until the picture is ready.
func waitThumbnail(t *testing.T, s *Store, src Source, size float32) *ui.Bitmap {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if bmp := s.Thumbnail(src, size); bmp != nil {
			return bmp
		}
		if time.Now().After(deadline) {
			t.Fatal("the thumbnail never became ready")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestThumbnailIsAskedOncePerPathAndModTime(t *testing.T) {
	decoder := &countDecode{pic: solid(40, 40, color.RGBA{R: 220, G: 30, B: 30, A: 255})}
	s := NewStore(Options{Decode: decoder.decode, Revalidate: -1})
	t1 := time.Unix(1_700_000_000, 0)
	src := Source{Path: "/vault/one.png", ModTime: t1, Size: 10}

	if bmp := s.Thumbnail(src, SlotSize); bmp != nil {
		t.Fatal("the first frame decoded on the frame path")
	}
	bmp := waitThumbnail(t, s, src, SlotSize)
	if bmp == nil {
		t.Fatal("no thumbnail")
	}
	// Every later frame is a cache hit: the loader is still asked once.
	for range 100 {
		if got := s.Thumbnail(src, SlotSize); got != bmp {
			t.Fatal("a cache hit returned a different bitmap")
		}
	}
	if got := decoder.calls.Load(); got != 1 {
		t.Fatalf("loader called %d times for one path+modtime, want 1", got)
	}
	// A new modification time is a new version and must decode again.
	t2 := t1.Add(time.Second)
	changed := src
	changed.ModTime = t2
	if got := s.Thumbnail(changed, SlotSize); got != nil {
		// The old picture may still be shown while the new one decodes only
		// when the key has not changed; a changed key falls back to the icon.
		t.Fatal("a changed file drew the old thumbnail")
	}
	waitThumbnail(t, s, changed, SlotSize)
	if got := decoder.calls.Load(); got != 2 {
		t.Fatalf("loader called %d times after a change, want 2", got)
	}
}

func TestFallbackWhileLoadingThenThePicture(t *testing.T) {
	release := make(chan struct{})
	decoder := &countDecode{
		pic:   solid(40, 40, color.RGBA{R: 230, G: 30, B: 30, A: 255}),
		block: release,
	}
	s := NewStore(Options{Decode: decoder.decode, Revalidate: -1})
	src := Source{Path: "/vault/red.png", ModTime: time.Unix(1_700_000_000, 0), Size: 10}

	// v1 views run once: the slot reads a signal so the test can remake it
	// when the store reports the picture, as a host's OnReady redraw does.
	redraw := ui.NewSignal(0)
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Children(func() {
			ui.Dynamic(func() {
				redraw.Get()
				Draw(Request{Bitmap: s.Thumbnail(src, SlotSize), Size: SlotSize,
					Fallback: icons.Note(), Tint: style.RGB(0, 0, 0)}).Style(style.Position(style.Absolute), style.Left(10), style.Top(10))
			})
		})
	}, 48, 48)
	tt.SetScale(1)
	img := tt.Image()
	if img == nil {
		t.Fatal("no frame")
	}
	// While the loader is in flight the middle of the slot is paper or ink,
	// never a grey placeholder.
	middle := img.RGBAAt(17, 17)
	if middle.R > 200 && middle.G > 200 && middle.B > 200 {
		t.Fatal("the loading slot is empty: the fallback icon was not drawn")
	}
	for range 50 {
		s.Thumbnail(src, SlotSize)
	}
	waitCalls(t, decoder, 1)
	time.Sleep(5 * time.Millisecond)
	if got := decoder.calls.Load(); got != 1 {
		t.Fatalf("loader called %d times while one decode was in flight, want 1", got)
	}

	close(release)
	waitThumbnail(t, s, src, SlotSize)
	redraw.Set(1)
	tt.Frame()
	img = tt.Image()
	middle = img.RGBAAt(17, 17)
	if middle.R < 180 || middle.G > 80 || middle.B > 80 {
		t.Fatalf("the loaded slot is %v, want the red picture", middle)
	}
}

func checkSquare(t *testing.T, img image.Image, edge int, want color.RGBA) {
	t.Helper()
	if img == nil {
		t.Fatal("no crop")
	}
	if b := img.Bounds(); b.Dx() != edge || b.Dy() != edge {
		t.Fatalf("crop is %dx%d, want %dx%d", b.Dx(), b.Dy(), edge, edge)
	}
	for _, p := range [][2]int{{0, 0}, {edge - 1, 0}, {0, edge - 1}, {edge - 1, edge - 1}, {edge / 2, edge / 2}} {
		r, g, b, _ := img.At(p[0], p[1]).RGBA()
		if absInt(int(r>>8)-int(want.R)) > 10 || absInt(int(g>>8)-int(want.G)) > 10 || absInt(int(b>>8)-int(want.B)) > 10 {
			t.Fatalf("pixel %v is (%d,%d,%d), want %v", p, r>>8, g>>8, b>>8, want)
		}
	}
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func TestSquareCropTakesTheCentreOfAWideSource(t *testing.T) {
	checkSquare(t, Square(banded(120, 40), 28), 28, color.RGBA{R: 220, G: 20, B: 20, A: 255})
}

func TestSquareCropTakesTheCentreOfATallSource(t *testing.T) {
	checkSquare(t, Square(banded(40, 120), 28), 28, color.RGBA{R: 220, G: 20, B: 20, A: 255})
}

func TestDecodeSquareFollowsTheSourceAspect(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, banded(240, 80)); err != nil {
		t.Fatal(err)
	}
	cropped, err := DecodeSquare(buf.Bytes(), 28)
	if err != nil {
		t.Fatal(err)
	}
	checkSquare(t, cropped, 28, color.RGBA{R: 220, G: 20, B: 20, A: 255})
}

func TestRenameReusesTheDecodedThumbnail(t *testing.T) {
	decoder := &countDecode{pic: solid(40, 40, color.RGBA{R: 220, G: 30, B: 30, A: 255})}
	s := NewStore(Options{Decode: decoder.decode, Revalidate: -1})
	mod := time.Unix(1_700_000_000, 0)
	first := waitThumbnail(t, s, Source{Path: "/vault/before.png", ModTime: mod, Size: 99}, SlotSize)
	renamed := s.Thumbnail(Source{Path: "/vault/after.png", ModTime: mod, Size: 99}, SlotSize)
	if renamed == nil {
		t.Fatal("a rename fell back to the icon")
	}
	if renamed != first {
		t.Fatal("a rename built a second bitmap")
	}
	if got := decoder.calls.Load(); got != 1 {
		t.Fatalf("loader called %d times after a rename, want 1", got)
	}
}

func TestCacheEvictsTheOldestEntry(t *testing.T) {
	decoder := &countDecode{pic: solid(40, 40, color.RGBA{R: 220, G: 30, B: 30, A: 255})}
	s := NewStore(Options{Decode: decoder.decode, MaxEntries: 2, Revalidate: -1})
	base := time.Unix(1_700_000_000, 0)
	for i := range 3 {
		waitThumbnail(t, s, Source{Path: "/vault/" + string(rune('a'+i)) + ".png", ModTime: base.Add(time.Duration(i) * time.Second), Size: 10}, SlotSize)
	}
	if got := s.Stats().Entries; got != 2 {
		t.Fatalf("cache holds %d entries, want the 2-entry cap", got)
	}
}

func TestConcurrentPathsShareOneDecode(t *testing.T) {
	release := make(chan struct{})
	decoder := &countDecode{pic: solid(40, 40, color.RGBA{R: 220, G: 30, B: 30, A: 255}), block: release}
	s := NewStore(Options{Decode: decoder.decode, Revalidate: -1})
	mod := time.Unix(1_700_000_000, 0)
	var wg sync.WaitGroup
	for _, path := range []string{"/vault/a.png", "/vault/b.png"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				s.Thumbnail(Source{Path: path, ModTime: mod, Size: 10}, SlotSize)
			}
		}()
	}
	wg.Wait()
	waitCalls(t, decoder, 1)
	time.Sleep(5 * time.Millisecond)
	if got := decoder.calls.Load(); got != 1 {
		t.Fatalf("loader called %d times for one identity, want 1", got)
	}
	close(release)
}

// localFiles is the real filesystem behind the tests that stat a path.
type localFiles struct{}

func (localFiles) Stat(path string) (fs.FileInfo, error)    { return os.Stat(path) }
func (localFiles) ReadFile(path string) ([]byte, error)     { return os.ReadFile(path) }
func (localFiles) EvalSymlinks(path string) (string, error) { return filepath.EvalSymlinks(path) }

func TestAChangedFileIsInvalidatedByItsModTime(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "picture.png")
	if err := os.WriteFile(path, []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}
	decoder := &countDecode{pic: solid(40, 40, color.RGBA{R: 220, G: 30, B: 30, A: 255})}
	s := NewStore(Options{Files: localFiles{}, Decode: decoder.decode, Revalidate: time.Millisecond})
	src := Source{Path: path}
	waitThumbnail(t, s, src, SlotSize)
	if got := decoder.calls.Load(); got != 1 {
		t.Fatalf("loader called %d times, want 1", got)
	}

	if err := os.WriteFile(path, []byte("second version"), 0o600); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for decoder.calls.Load() < 2 {
		s.Thumbnail(src, SlotSize)
		if time.Now().After(deadline) {
			t.Fatal("a rewritten file was not decoded again")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestARenameKeepsTheDecodedThumbnail(t *testing.T) {
	dir := t.TempDir()
	before := filepath.Join(dir, "before.png")
	if err := os.WriteFile(before, []byte("picture"), 0o600); err != nil {
		t.Fatal(err)
	}
	decoder := &countDecode{pic: solid(40, 40, color.RGBA{R: 220, G: 30, B: 30, A: 255})}
	s := NewStore(Options{Files: localFiles{}, Decode: decoder.decode, Revalidate: time.Hour})
	first := waitThumbnail(t, s, Source{Path: before}, SlotSize)
	after := filepath.Join(dir, "after.png")
	if err := os.Rename(before, after); err != nil {
		t.Fatal(err)
	}
	got := waitThumbnail(t, s, Source{Path: after}, SlotSize)
	if got != first {
		t.Fatal("a rename built a second bitmap")
	}
	if calls := decoder.calls.Load(); calls != 1 {
		t.Fatalf("loader called %d times after a rename, want 1", calls)
	}
}

func TestVectorAndNoteKeepTheirIcon(t *testing.T) {
	decoder := &countDecode{pic: solid(40, 40, color.RGBA{R: 220, G: 30, B: 30, A: 255})}
	s := NewStore(Options{Decode: decoder.decode, Revalidate: -1})
	mod := time.Unix(1_700_000_000, 0)
	for _, path := range []string{"/vault/diagram.svg", "/vault/note.md", "/vault/paper.pdf"} {
		if bmp := s.Thumbnail(Source{Path: path, ModTime: mod, Size: 10}, SlotSize); bmp != nil {
			t.Fatalf("%s produced a thumbnail", path)
		}
	}
	if calls := decoder.calls.Load(); calls != 0 {
		t.Fatalf("loader asked %d times for non-raster files", calls)
	}
}

// TestAnExplicitInvalidationDecodesAReplacedPicture: a watcher event on a file
// whose content changed starts the new decode even when the periodic
// revalidation interval has not elapsed.
func TestAnExplicitInvalidationDecodesAReplacedPicture(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "picture.png")
	if err := os.WriteFile(path, []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}
	decoder := &countDecode{pic: solid(40, 40, color.RGBA{R: 220, G: 30, B: 30, A: 255})}
	s := NewStore(Options{Files: localFiles{}, Decode: decoder.decode, Revalidate: time.Hour})
	src := Source{Path: path}
	waitThumbnail(t, s, src, SlotSize)

	if err := os.WriteFile(path, []byte("second version"), 0o600); err != nil {
		t.Fatal(err)
	}
	changed := time.Now().Add(time.Second)
	if err := os.Chtimes(path, changed, changed); err != nil {
		t.Fatal(err)
	}
	s.Invalidate()
	// The watcher's event only marks the path stale; the next frame's lookup
	// starts the re-stat that finds the replacement.
	if bmp := s.Thumbnail(src, SlotSize); bmp == nil {
		t.Fatal("the old picture disappeared while the replacement was stat'ed")
	}
	waitCalls(t, decoder, 2)
}

func TestAnExplicitInvalidationRechecksWithoutDroppingThePicture(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "picture.png")
	if err := os.WriteFile(path, []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}
	decoder := &countDecode{pic: solid(40, 40, color.RGBA{R: 220, G: 30, B: 30, A: 255})}
	s := NewStore(Options{Files: localFiles{}, Decode: decoder.decode, Revalidate: time.Hour})
	src := Source{Path: path}
	first := waitThumbnail(t, s, src, SlotSize)

	// A watcher event: the next frame asks the filesystem again but still
	// draws the picture while it waits.
	s.Invalidate()
	if got := s.Thumbnail(src, SlotSize); got != first {
		t.Fatal("the picture disappeared while its stat was in flight")
	}
	// Give the stat a frame to finish; the content did not change, so no
	// decode.
	deadline := time.Now().Add(2 * time.Second)
	for s.Stats().Resolves == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the invalidation did not start a stat")
		}
		time.Sleep(time.Millisecond)
	}
	time.Sleep(5 * time.Millisecond)
	if calls := decoder.calls.Load(); calls != 1 {
		t.Fatalf("an unchanged file was decoded %d times, want 1", calls)
	}
}

func TestInFlightDecodesAreBounded(t *testing.T) {
	release := make(chan struct{})
	decoder := &countDecode{pic: solid(40, 40, color.RGBA{R: 220, G: 30, B: 30, A: 255}), block: release}
	s := NewStore(Options{Decode: decoder.decode, MaxInflight: 2, Revalidate: -1})
	mod := time.Unix(1_700_000_000, 0)
	for i := range 6 {
		s.Thumbnail(Source{Path: "/vault/" + string(rune('a'+i)) + ".png", ModTime: mod, Size: int64(i)}, SlotSize)
	}
	waitCalls(t, decoder, 2)
	time.Sleep(10 * time.Millisecond)
	if got := decoder.calls.Load(); got != 2 {
		t.Fatalf("%d decodes started, want the 2-decode budget", got)
	}
	close(release)
}
