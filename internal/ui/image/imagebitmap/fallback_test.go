package imagebitmap

import (
	"image"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// solidBitmap builds a bitmap without decoding a picture.
func solidBitmap(w, h int) *ui.Bitmap {
	return ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, w, h)))
}

// clearFallbacks empties the path fallbacks so a test sees only its own.
func clearFallbacks() {
	shared.Lock()
	defer shared.Unlock()
	shared.fallbacks = make(map[string]*fallbackEntry)
	shared.fallbackLRU.Init()
	shared.fallbackBytes = 0
}

func TestFallbackReturnsTheLastBitmapShownForAPath(t *testing.T) {
	clearFallbacks()
	first, second := solidBitmap(40, 30), solidBitmap(80, 60)
	RememberFallback("/notes/a.png", first)
	if got := Fallback("/notes/a.png"); got != first {
		t.Fatalf("the path's first pixels were not remembered: %v", got)
	}
	RememberFallback("/notes/a.png", second)
	if got := Fallback("/notes/a.png"); got != second {
		t.Fatalf("a replacement did not become the path's last pixels: %v", got)
	}
	// A path that was never shown has no pixels: this is the first-load case
	// the grey skeleton is for.
	if got := Fallback("/notes/b.png"); got != nil {
		t.Fatalf("an unseen path returned %v", got)
	}
	if got := Fallback(""); got != nil {
		t.Fatalf("an empty path returned %v", got)
	}
	RememberFallback("", first)
	RememberFallback("/notes/c.png", nil)
	if got := Fallback("/notes/c.png"); got != nil {
		t.Fatalf("a nil bitmap was remembered as pixels: %v", got)
	}
}

func TestRememberingTheSameBitmapDoesNotGrowTheFallback(t *testing.T) {
	clearFallbacks()
	bitmap := solidBitmap(48, 32)
	for i := 0; i < 5; i++ {
		RememberFallback("/notes/still.png", bitmap)
	}
	shared.Lock()
	entries, bytes := shared.fallbackLRU.Len(), shared.fallbackBytes
	shared.Unlock()
	if entries != 1 || bytes != bitmapBytes(bitmap) {
		t.Fatalf("remembering one bitmap %d times left %d entries, %d bytes", 5, entries, bytes)
	}
}

func TestFallbackRespectsItsByteBudget(t *testing.T) {
	clearFallbacks()
	restore := fallbackBudgetBytes
	defer func() { fallbackBudgetBytes = restore }()
	bitmap := solidBitmap(100, 100)
	weight := bitmapBytes(bitmap)
	if weight <= 0 {
		t.Fatalf("the test bitmap weighs %d bytes", weight)
	}
	// Room for exactly one picture: remembering a second evicts the first,
	// so the budget can never hold more than it was given.
	fallbackBudgetBytes = weight + weight/2
	for i, path := range []string{"/notes/one.png", "/notes/two.png", "/notes/three.png"} {
		RememberFallback(path, bitmap)
		shared.Lock()
		bytes := shared.fallbackBytes
		shared.Unlock()
		if bytes > fallbackBudgetBytes {
			t.Fatalf("after %d pictures the fallbacks keep %d bytes of a %d budget", i+1, bytes, fallbackBudgetBytes)
		}
	}
	if got := Fallback("/notes/three.png"); got != bitmap {
		t.Fatal("the newest picture did not survive the budget")
	}
}

func TestFallbackDeclinesAPictureTooLargeForTheCache(t *testing.T) {
	clearFallbacks()
	// One entry over maxEntryBytes would pin a screen-sized picture for a
	// path the asset cache already declined to own.
	bitmap := solidBitmap(2600, 2600)
	if bitmapBytes(bitmap) <= maxEntryBytes {
		t.Fatalf("the fixture is only %d bytes, under the %d entry limit", bitmapBytes(bitmap), maxEntryBytes)
	}
	RememberFallback("/notes/huge.png", bitmap)
	if got := Fallback("/notes/huge.png"); got != nil {
		t.Fatalf("an oversized picture was pinned as a fallback: %v", got)
	}
}

func TestDeviceScaleFollowsTheWindow(t *testing.T) {
	defer SetDeviceScale(DefaultDeviceScale)
	// The want values are ladder buckets (images.DisplayWidthBucket), not the
	// raw dip x scale product: 600 -> 704, 900 -> 1024, 1400 and 1800 -> the
	// next canonical decode width.
	cases := []struct {
		scale float32
		dip   float32
		want  int
	}{
		{1, 600, 704},
		{1.5, 600, 1024},
		{2, 700, 1440},
		{3, 600, 2048},
	}
	for _, tc := range cases {
		if changed := SetDeviceScale(tc.scale); !changed {
			t.Fatalf("SetDeviceScale(%v) reported no change", tc.scale)
		}
		if got := DeviceScale(); got != tc.scale {
			t.Fatalf("DeviceScale() = %v after setting %v", got, tc.scale)
		}
		if got := TargetWidth(tc.dip); got != tc.want {
			t.Errorf("TargetWidth(%v) at %vx = %d, want %d", tc.dip, tc.scale, got, tc.want)
		}
	}
}

func TestDeviceScaleIsClampedAndIgnoresNoise(t *testing.T) {
	defer SetDeviceScale(DefaultDeviceScale)
	for _, tc := range []struct {
		set  float32
		want float32
	}{
		{0.25, 1},
		{1, 1},
		{4, 4},
		{9, 4},
		{float32(math.NaN()), 4},
	} {
		SetDeviceScale(tc.set)
		if got := DeviceScale(); got != tc.want {
			t.Errorf("SetDeviceScale(%v) left the scale at %v, want %v", tc.set, got, tc.want)
		}
	}
	SetDeviceScale(2)
	if changed := SetDeviceScale(2.005); changed {
		t.Fatal("a 0.005 change asked for a decode")
	}
	if got := DeviceScale(); got != 2 {
		t.Fatalf("noise moved the scale to %v", got)
	}
	if changed := SetDeviceScale(2); changed {
		t.Fatal("setting the same scale asked for a decode")
	}
}
