package images

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestLoaderDoesNotRetainAnAssetOverTheSingleEntryCap is the large-preview
// case: a decoded asset over maxRetainedAssetBytes is returned loaded and
// usable, but the shared decoded LRU does not own it. Existing page entries
// stay, and asking for the same preview again is a miss by design -- reopening
// it decodes again, which is cheaper than evicting several page images.
//
// A still is clamped to maxInlineImagePixels (2 MP, 8 MiB at 4 B/px), so the
// loader-level oversized asset here is an animation: its indexed frames plus
// the compositor canvases exceed the cap. The still accounting itself is
// pinned by TestAssetCacheDropsAnOversizedStillButReturnsUsableAsset.
func TestLoaderDoesNotRetainAnAssetOverTheSingleEntryCap(t *testing.T) {
	dir := t.TempDir()
	smallPath := filepath.Join(dir, "page.png")
	largePath := filepath.Join(dir, "preview.gif")
	if err := os.WriteFile(smallPath, pngFixture(t, 40, 30), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(largePath, animatedGIFFixture(t, 1200, 900, 2), 0o600); err != nil {
		t.Fatal(err)
	}
	// The animation's weight is indexed frames (2*1200*900) plus 20 B/px of
	// compositor canvases (1200*900*20); that must be over the cap.
	if weight := int64(2*1200*900) + int64(1200*900*20); weight <= maxRetainedAssetBytes {
		t.Fatalf("test premise: fixture weight %d is under the %d cap", weight, maxRetainedAssetBytes)
	}
	l := NewLoader(DefaultAssetCacheBytes)
	l.setSettleWindow(0)
	options := LoadOptions{Source: SourceOptions{LocalFiles: testLocalFiles{}}}

	small := loadDisplay(t, l, smallPath, 0)
	if small.Failed() {
		t.Fatalf("small page image failed: %v", small.Failure())
	}
	smallEntries, smallWeight := l.CacheStats()

	loaded := make(chan struct{}, 1)
	large := l.Load(largePath, options, nil, func() { loaded <- struct{}{} })
	waitLoaded(t, loaded)
	if !large.Loaded() || large.Failed() {
		t.Fatalf("large preview loaded=%v failed=%v err=%v", large.Loaded(), large.Failed(), large.Failure())
	}
	if w, h := displayFrame(t, large); w != 1200 || h != 900 {
		t.Fatalf("large preview frame is %dx%d, want 1200x900", w, h)
	}
	if entries, weight := l.CacheStats(); entries != smallEntries || weight != smallWeight {
		t.Fatalf("large preview changed cache stats: (%d,%d), want (%d,%d)", entries, weight, smallEntries, smallWeight)
	}
	if got := loadDisplay(t, l, smallPath, 0); got != small {
		t.Fatal("the large preview evicted the page asset")
	}

	// Not retained means the next request starts a fresh decode: a miss and a
	// new Asset. That is the documented trade for not evicting the page set.
	_, misses := l.HitStats()
	againLoaded := make(chan struct{}, 1)
	again := l.Load(largePath, options, nil, func() { againLoaded <- struct{}{} })
	waitLoaded(t, againLoaded)
	if again == large {
		t.Fatal("the oversized preview was served from the shared cache")
	}
	if _, got := l.HitStats(); got != misses+1 {
		t.Fatalf("reloading the oversized preview recorded %d misses, want %d", got, misses+1)
	}
	if !again.Loaded() || again.Failed() {
		t.Fatalf("re-decoded preview loaded=%v failed=%v", again.Loaded(), again.Failed())
	}
}

// TestLoaderCoalescesAnInFlightOversizedAsset: the cap is applied at Finish,
// so a second request that arrives while the oversized asset is still decoding
// still attaches to the pinned entry and receives its load callback. Removing
// the entry afterwards must not strand the waiter.
func TestLoaderCoalescesAnInFlightOversizedAsset(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "preview.gif")
	if err := os.WriteFile(path, animatedGIFFixture(t, 1200, 900, 2), 0o600); err != nil {
		t.Fatal(err)
	}
	l := NewLoader(DefaultAssetCacheBytes)
	l.setSettleWindow(0)
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	l.onDecode = func(int) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
	}
	options := LoadOptions{Source: SourceOptions{LocalFiles: testLocalFiles{}}}

	first := l.Load(path, options, nil, nil)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the large decode never started")
	}
	loaded := make(chan struct{}, 1)
	second := l.Load(path, options, nil, func() { loaded <- struct{}{} })
	if second != first {
		t.Fatal("a request during the oversized decode did not join the pinned asset")
	}
	close(release)
	waitLoaded(t, loaded)
	if !first.Loaded() || first.Failed() {
		t.Fatalf("joined oversized asset loaded=%v failed=%v", first.Loaded(), first.Failed())
	}
	if entries, weight := l.CacheStats(); entries != 0 || weight != 0 {
		t.Fatalf("oversized asset was retained after its waiters ran: stats=(%d,%d)", entries, weight)
	}
}

// TestLoaderSettleKeepsAnOversizedAssetUsable: a width change inside the
// settle window still returns the caller's original pixels and publishes the
// settled asset's size and load callbacks even though the large original was
// never retained. No callback may be lost just because Finish declined the
// cache entry.
func TestLoaderSettleKeepsAnOversizedAssetUsable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "preview.gif")
	if err := os.WriteFile(path, animatedGIFFixture(t, 1200, 900, 2), 0o600); err != nil {
		t.Fatal(err)
	}
	const window = 200 * time.Millisecond
	l := NewLoader(DefaultAssetCacheBytes)
	l.setSettleWindow(window)
	options := func(width int) LoadOptions {
		return LoadOptions{Source: SourceOptions{LocalFiles: testLocalFiles{}}, TargetWidth: width}
	}

	var tally callbackTally
	first := l.Load(path, options(0), func() { tally.mark("A size") }, func() { tally.mark("A load") })
	waitLoaded(t, waitUntilLoaded(first))
	if first.Failed() {
		t.Fatalf("large first load failed: %v", first.Failure())
	}
	if entries, weight := l.CacheStats(); entries != 0 || weight != 0 {
		t.Fatalf("oversized first load was retained: stats=(%d,%d)", entries, weight)
	}

	settled := make(chan struct{}, 1)
	pendingLoad := func() {
		tally.mark("B load")
		select {
		case settled <- struct{}{}:
		default:
		}
	}
	reused := l.Load(path, options(1024), func() { tally.mark("B size") }, pendingLoad)
	if reused != first {
		t.Fatal("the width change inside the settle window did not return the original asset")
	}
	if !reused.Loaded() || reused.Failed() {
		t.Fatalf("the reused large asset is not usable: loaded=%v failed=%v", reused.Loaded(), reused.Failed())
	}
	if w, h := displayFrame(t, reused); w != 1200 || h != 900 {
		t.Fatalf("the reused asset is %dx%d, want the original 1200x900", w, h)
	}

	select {
	case <-settled:
	case <-time.After(5 * time.Second):
		t.Fatal("the settled width never published its callbacks")
	}
	time.Sleep(2 * window)
	assertEvents(t, &tally, "A size", "A load", "B size", "B load")
	// The settled decode is also over the cap, so the next request cannot be a
	// cache hit; it must still return a usable asset (a fresh decode of the
	// same source, at the source's width because the GIF is not upscaled).
	got := loadDisplay(t, l, path, 1024)
	if got == first {
		t.Fatal("the settled width served the original oversized asset from the cache")
	}
	if w, _ := displayFrame(t, got); w != 1200 {
		t.Fatalf("settled asset is %d wide, want the 1200 px source width", w)
	}
}
