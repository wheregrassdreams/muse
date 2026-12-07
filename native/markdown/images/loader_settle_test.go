package images

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// recordDecodeWidths installs a decode observer that collects the display
// widths of fresh decodes. Tests read it through the returned function.
func recordDecodeWidths(l *Loader) (func() []int, func()) {
	var mu sync.Mutex
	var widths []int
	l.onDecode = func(width int) {
		mu.Lock()
		widths = append(widths, width)
		mu.Unlock()
	}
	reset := func() {
		mu.Lock()
		widths = nil
		mu.Unlock()
	}
	return func() []int {
		mu.Lock()
		defer mu.Unlock()
		return append([]int(nil), widths...)
	}, reset
}

// TestLoaderLazyResizeServesOldPixelsAndDecodesSettledWidthOnce is the Craft
// resize behaviour: a burst of width changes keeps drawing the pixels that
// already exist, and exactly one decode runs for the width the burst settled
// on. The example widths are the production page column moving: 1392, 1344 and
// 1320 are all the same ladder bucket (1440), while 1280 is a narrower column
// and its own bucket, so the settle has a distinct width to decode.
func TestLoaderLazyResizeServesOldPixelsAndDecodesSettledWidthOnce(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(path, pngFixture(t, 2000, 1000), 0o600); err != nil {
		t.Fatal(err)
	}
	const window = 60 * time.Millisecond
	l := NewLoader(16 << 20)
	l.setSettleWindow(window)
	decodedWidths, reset := recordDecodeWidths(l)

	options := func(width int) LoadOptions {
		return LoadOptions{Source: SourceOptions{LocalFiles: testLocalFiles{}}, TargetWidth: width}
	}
	first := loadDisplay(t, l, path, 1392)
	reset()

	var callbacks atomic.Int32
	settled := make(chan struct{}, 4)
	onLoad := func() {
		callbacks.Add(1)
		settled <- struct{}{}
	}
	a := l.Load(path, options(1344), nil, onLoad)
	b := l.Load(path, options(1392), nil, onLoad)
	c := l.Load(path, options(1280), nil, onLoad)
	if a != first || b != first || c != first {
		t.Fatal("a width change inside the settle window did not reuse the decoded asset")
	}
	if first.Loaded() != true || first.Failed() {
		t.Fatal("the reused asset is not drawable")
	}

	select {
	case <-settled:
	case <-time.After(3 * time.Second):
		t.Fatal("the settled width never decoded")
	}
	// Give a wrongly-restarted timer time to produce a second decode.
	time.Sleep(3 * window)
	if got := decodedWidths(); len(got) != 1 || got[0] != DisplayWidthBucket(1280) {
		t.Fatalf("decodes for widths %v, want only %d", got, DisplayWidthBucket(1280))
	}
	if got := callbacks.Load(); got != 1 {
		t.Fatalf("onLoad fired %d times, want once per settled decode", got)
	}

	final := loadDisplay(t, l, path, 1280)
	if final == first {
		t.Fatal("the settled width still serves the old asset after its decode")
	}
	if w, _ := displayFrame(t, final); w != DisplayWidthBucket(1280) {
		t.Fatalf("settled decode is %d wide, want %d", w, DisplayWidthBucket(1280))
	}
}

// TestLoaderLazyResizeDecodesImmediatelyAfterTheWindow: once the surface has
// been still for longer than the window, a new width is a real decode, not a
// stretched old picture.
func TestLoaderLazyResizeDecodesImmediatelyAfterTheWindow(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(path, pngFixture(t, 1000, 500), 0o600); err != nil {
		t.Fatal(err)
	}
	const window = 30 * time.Millisecond
	l := NewLoader(8 << 20)
	l.setSettleWindow(window)
	decodedWidths, reset := recordDecodeWidths(l)
	options := func(width int) LoadOptions {
		return LoadOptions{Source: SourceOptions{LocalFiles: testLocalFiles{}}, TargetWidth: width}
	}

	first := loadDisplay(t, l, path, 1392)
	reset()
	time.Sleep(4 * window)

	second := l.Load(path, options(1280), nil, nil)
	if second == first {
		t.Fatal("a width change after the settle window reused the old asset")
	}
	waitLoaded(t, waitUntilLoaded(second))
	if got := decodedWidths(); len(got) != 1 || got[0] != DisplayWidthBucket(1280) {
		t.Fatalf("decodes for widths %v, want the immediate %d", got, DisplayWidthBucket(1280))
	}
}

// TestLoaderFirstLoadIsNotDelayed: no decoded asset exists, so the loader must
// not sit on a quiet period before starting the first decode.
func TestLoaderFirstLoadIsNotDelayed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(path, pngFixture(t, 300, 200), 0o600); err != nil {
		t.Fatal(err)
	}
	l := NewLoader(4 << 20)
	l.setSettleWindow(time.Hour)
	start := time.Now()
	asset := l.Load(path, LoadOptions{Source: SourceOptions{LocalFiles: testLocalFiles{}}, TargetWidth: 400}, nil, nil)
	waitLoaded(t, waitUntilLoaded(asset))
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("first load waited %v; the settle window must not delay it", elapsed)
	}
}

// TestLoaderStillOnlySeparatesCacheEntries: a still-only decode of an
// animated GIF is a different asset from the editor's animation, retains one
// frame, and never advances.
func TestLoaderStillOnlySeparatesCacheEntries(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "loop.gif")
	if err := os.WriteFile(path, animatedGIFFixture(t, 160, 100, 4), 0o600); err != nil {
		t.Fatal(err)
	}
	l := NewLoader(8 << 20)
	l.setSettleWindow(0)
	options := func(still bool) LoadOptions {
		return LoadOptions{Source: SourceOptions{LocalFiles: testLocalFiles{}}, TargetWidth: 80, StillOnly: still}
	}
	still := l.Load(path, options(true), nil, nil)
	waitLoaded(t, waitUntilLoaded(still))
	animated := l.Load(path, options(false), nil, nil)
	waitLoaded(t, waitUntilLoaded(animated))
	if still == animated {
		t.Fatal("still-only and animated loads shared one cached asset")
	}
	if got := still.FrameCount(); got != 1 {
		t.Fatalf("still-only asset has %d frames, want 1", got)
	}
	if got := animated.FrameCount(); got != 4 {
		t.Fatalf("normal load has %d frames, want the animation's 4", got)
	}
	// The loader decodes at the display-width bucket, so 80 rounds up to 128.
	stillWidth := DisplayWidthBucket(80)
	if w, _ := displayFrame(t, still); w != stillWidth {
		t.Fatalf("still-only frame is %d wide, want the bucket %d", w, stillWidth)
	}
	if stillWeight, animatedWeight := still.ApproxPixelBytes(), animated.ApproxPixelBytes(); stillWeight <= 0 ||
		stillWeight >= animatedWeight {
		t.Fatalf("retained bytes still=%d animated=%d; a still must keep one frame", stillWeight, animatedWeight)
	}
	// The still surface never advances; the editor's asset still animates.
	now := time.Now()
	if wait, changed := animated.Advance(now); !changed || wait <= 0 {
		t.Fatalf("normal load advanced=(%v,%v), want an animation clock", wait, changed)
	}
	still.Advance(now)
	if _, changed := still.Advance(now.Add(time.Second)); changed {
		t.Fatal("still-only asset advanced to another frame")
	}
}

// TestLoaderClassifiesTooLargeAsset: a 16.8 MP PNG is a valid file that the
// document path (width 0) refuses, and the failure must be distinguishable
// from a missing file. The same file is still viewable at a display width.
func TestLoaderClassifiesTooLargeAsset(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "huge.png")
	data := uniformPNG(t, 4200, 4000)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	l := NewLoader(16 << 20)
	l.setSettleWindow(0)
	source := SourceOptions{LocalFiles: testLocalFiles{}}
	page := l.Load(path, LoadOptions{Source: source}, nil, nil)
	waitLoaded(t, waitUntilLoaded(page))
	if !page.Failed() || !page.TooLarge() {
		t.Fatalf("page load failed=%v tooLarge=%v err=%v", page.Failed(), page.TooLarge(), page.Failure())
	}
	if !errors.Is(page.Failure(), ErrImageTooLarge) {
		t.Fatalf("failure %v is not classified as too large", page.Failure())
	}
	if p, ok := page.IntrinsicSize(); !ok || p != image.Pt(4200, 4000) {
		t.Fatalf("too-large asset intrinsic=(%v,%v); the layout still needs dimensions", p, ok)
	}

	card := l.Load(path, LoadOptions{Source: source, TargetWidth: 1000}, nil, nil)
	waitLoaded(t, waitUntilLoaded(card))
	if card.Failed() {
		t.Fatalf("display-width load of the same PNG failed: %v", card.Failure())
	}
	if w, _ := displayFrame(t, card); w != DisplayWidthBucket(1000) {
		t.Fatalf("display-width PNG decoded %d wide, want the bucket %d", w, DisplayWidthBucket(1000))
	}
}

// waitUntilLoaded returns a channel that receives when asset finishes
// loading. The waiter is registered before the loaded check, so a decode that
// completes between the two cannot be missed.
func waitUntilLoaded(asset *Asset) <-chan struct{} {
	ch := make(chan struct{}, 1)
	signal := func() {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	if asset == nil {
		signal()
		return ch
	}
	asset.addWaiters(nil, signal)
	if asset.Loaded() {
		signal()
	}
	return ch
}

// TestLoaderSettleDoesNotServeAChangedFile: the resize debounce is per source
// bytes, so a replaced file must not keep drawing the old picture just because
// the width change arrived inside the window.
func TestLoaderSettleDoesNotServeAChangedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(path, pngFixture(t, 800, 400), 0o600); err != nil {
		t.Fatal(err)
	}
	l := NewLoader(8 << 20)
	l.setSettleWindow(5 * time.Second)
	source := SourceOptions{LocalFiles: testLocalFiles{}}
	first := loadDisplay(t, l, path, 640)

	if err := os.WriteFile(path, pngFixture(t, 300, 600), 0o600); err != nil {
		t.Fatal(err)
	}
	InvalidateLocalMetadata()
	second := l.Load(path, LoadOptions{Source: source, TargetWidth: 448}, nil, nil)
	if second == first {
		t.Fatal("a changed file reused the stale decoded asset inside the settle window")
	}
	waitLoaded(t, waitUntilLoaded(second))
	if p, ok := second.IntrinsicSize(); !ok || p != image.Pt(300, 600) {
		t.Fatalf("changed file intrinsic=(%v,%v), want 300x600", p, ok)
	}
}

// TestLoaderSettleDoesNotPostponeOnRepeatRequests: a surface repainting at the
// pending width while it waits must not restart the quiet period; otherwise a
// continuously repainting UI would never receive the settled decode.
func TestLoaderSettleDoesNotPostponeOnRepeatRequests(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(path, pngFixture(t, 1000, 500), 0o600); err != nil {
		t.Fatal(err)
	}
	const window = 60 * time.Millisecond
	l := NewLoader(8 << 20)
	l.setSettleWindow(window)
	options := func(width int) LoadOptions {
		return LoadOptions{Source: SourceOptions{LocalFiles: testLocalFiles{}}, TargetWidth: width}
	}
	loadDisplay(t, l, path, 1392)

	var looping atomic.Bool
	looping.Store(true)
	settled := make(chan struct{}, 1)
	onLoad := func() {
		if looping.Load() {
			select {
			case settled <- struct{}{}:
			default:
			}
		}
	}
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		l.Load(path, options(1280), nil, onLoad)
		time.Sleep(10 * time.Millisecond)
	}
	looping.Store(false)
	select {
	case <-settled:
	default:
		t.Fatal("repeated same-width requests postponed the settled decode until after the repaint loop")
	}
}

// callbackTally records the order in which one test's size and load callbacks
// ran, so a test can assert both counts and the header-before-pixels order.
type callbackTally struct {
	mu     sync.Mutex
	events []string
}

func (c *callbackTally) mark(event string) {
	c.mu.Lock()
	c.events = append(c.events, event)
	c.mu.Unlock()
}

func (c *callbackTally) snapshot() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.events...)
}

func assertEvents(t *testing.T, tally *callbackTally, want ...string) {
	t.Helper()
	if got := tally.snapshot(); !slices.Equal(got, want) {
		t.Fatalf("callbacks ran %v, want %v", got, want)
	}
}

// TestSettlePublishesThePendingSizeCallback is the resize-overlay regression:
// the loader reuses the old-width pixels immediately, but the request for the
// width the resize stopped at must still receive both callbacks when its
// settled decode lands -- onSize so the editor re-measures and adopts the new
// bitmap, then onLoad. Before this, the settle path carried only onLoad, so the
// settled asset never published its header and the editor kept drawing the
// old-width bitmap.
func TestSettlePublishesThePendingSizeCallback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(path, pngFixture(t, 2000, 1000), 0o600); err != nil {
		t.Fatal(err)
	}
	const window = 60 * time.Millisecond
	l := NewLoader(16 << 20)
	l.setSettleWindow(window)
	decodedWidths, reset := recordDecodeWidths(l)
	options := func(width int) LoadOptions {
		return LoadOptions{Source: SourceOptions{LocalFiles: testLocalFiles{}}, TargetWidth: width}
	}

	var tally callbackTally
	first := l.Load(path, options(1392), func() { tally.mark("A size") }, func() { tally.mark("A load") })
	waitLoaded(t, waitUntilLoaded(first))
	reset()

	settled := make(chan struct{}, 1)
	pendingLoad := func() {
		tally.mark("B load")
		select {
		case settled <- struct{}{}:
		default:
		}
	}
	reused := l.Load(path, options(1280), func() { tally.mark("B size") }, pendingLoad)
	if reused != first {
		t.Fatal("a width change inside the settle window did not reuse the decoded asset")
	}
	// The reused asset is the old width: it must not re-fire either callback
	// for the width the surface is still waiting for.
	if got := tally.snapshot(); !slices.Equal(got, []string{"A size", "A load"}) {
		t.Fatalf("callbacks before the settle: %v, want only the first load's", got)
	}
	select {
	case <-settled:
		t.Fatal("the settled decode published before the quiet period")
	default:
	}

	select {
	case <-settled:
	case <-time.After(3 * time.Second):
		t.Fatal("the settled width never published its callbacks")
	}
	// Give a duplicate timer or callback room to show up.
	time.Sleep(3 * window)

	assertEvents(t, &tally, "A size", "A load", "B size", "B load")
	if got := decodedWidths(); len(got) != 1 || got[0] != DisplayWidthBucket(1280) {
		t.Fatalf("decodes for widths %v, want only %d", got, DisplayWidthBucket(1280))
	}

	final := l.Load(path, options(1280), nil, nil)
	if final == first {
		t.Fatal("the settled width still serves the old-width asset")
	}
	if p, ok := final.IntrinsicSize(); !ok || p != image.Pt(2000, 1000) {
		t.Fatalf("settled asset intrinsic=(%v,%v), want 2000x1000", p, ok)
	}
	if w, _ := displayFrame(t, final); w != DisplayWidthBucket(1280) {
		t.Fatalf("settled decode is %d wide, want %d", w, DisplayWidthBucket(1280))
	}
}

// TestSupersededWidthsOnlyPublishTheLast: a burst of width changes inside the
// quiet period decodes once for the last width, and only that request's
// callbacks run. A superseded request's callbacks must not fire for another
// width's asset.
func TestSupersededWidthsOnlyPublishTheLast(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(path, pngFixture(t, 2000, 1000), 0o600); err != nil {
		t.Fatal(err)
	}
	const window = 80 * time.Millisecond
	l := NewLoader(16 << 20)
	l.setSettleWindow(window)
	decodedWidths, reset := recordDecodeWidths(l)
	options := func(width int) LoadOptions {
		return LoadOptions{Source: SourceOptions{LocalFiles: testLocalFiles{}}, TargetWidth: width}
	}

	var tally callbackTally
	first := l.Load(path, options(1408), func() { tally.mark("A size") }, func() { tally.mark("A load") })
	waitLoaded(t, waitUntilLoaded(first))
	reset()

	settled := make(chan struct{}, 1)
	lastLoad := func() {
		tally.mark("C load")
		select {
		case settled <- struct{}{}:
		default:
		}
	}
	if got := l.Load(path, options(1152), func() { tally.mark("B size") }, func() { tally.mark("B load") }); got != first {
		t.Fatal("the B request did not reuse the decoded asset")
	}
	if got := l.Load(path, options(1024), func() { tally.mark("C size") }, lastLoad); got != first {
		t.Fatal("the C request did not reuse the decoded asset")
	}

	select {
	case <-settled:
	case <-time.After(3 * time.Second):
		t.Fatal("the last pending width never published its callbacks")
	}
	time.Sleep(3 * window)

	assertEvents(t, &tally, "A size", "A load", "C size", "C load")
	if got := decodedWidths(); len(got) != 1 || got[0] != DisplayWidthBucket(1024) {
		t.Fatalf("decodes for widths %v, want only %d", got, DisplayWidthBucket(1024))
	}
}

// TestSettlePublishesFromDecodedCache: the settled width can already be in the
// decoded cache (another loader sharing the cache decoded it while the timer
// was pending). No fresh decode runs, but the pending request still needs its
// size and load callbacks so its surface adopts the cached asset.
func TestSettlePublishesFromDecodedCache(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(path, pngFixture(t, 1600, 800), 0o600); err != nil {
		t.Fatal(err)
	}
	const window = 150 * time.Millisecond
	l := NewLoader(16 << 20)
	l.setSettleWindow(window)
	// The second loader stands in for another surface's loader that shares the
	// decoded LRU: same cache, separate lazy-resize state.
	seeder := NewLoader(16 << 20)
	seeder.setSettleWindow(0)
	seeder.cache = l.cache
	decodedWidths, reset := recordDecodeWidths(l)
	options := func(width int) LoadOptions {
		return LoadOptions{Source: SourceOptions{LocalFiles: testLocalFiles{}}, TargetWidth: width}
	}

	var tally callbackTally
	first := l.Load(path, options(1408), func() { tally.mark("A size") }, func() { tally.mark("A load") })
	waitLoaded(t, waitUntilLoaded(first))
	reset()

	settled := make(chan struct{}, 1)
	pendingLoad := func() {
		tally.mark("B load")
		select {
		case settled <- struct{}{}:
		default:
		}
	}
	if got := l.Load(path, options(1280), func() { tally.mark("B size") }, pendingLoad); got != first {
		t.Fatal("the width change did not reuse the decoded asset")
	}
	// Fill the shared decoded cache with the settled width while the timer is
	// still pending.
	cached := loadDisplay(t, seeder, path, 1280)
	if p, ok := cached.IntrinsicSize(); !ok || p != image.Pt(1600, 800) {
		t.Fatalf("cached settled asset intrinsic=(%v,%v), want 1600x800", p, ok)
	}

	select {
	case <-settled:
	case <-time.After(3 * time.Second):
		t.Fatal("the cached settled width never published its callbacks")
	}
	time.Sleep(3 * window)

	assertEvents(t, &tally, "A size", "A load", "B size", "B load")
	if got := decodedWidths(); len(got) != 0 {
		t.Fatalf("decoded widths %v; the settled width was already in the cache", got)
	}
	if got := l.Load(path, options(1280), nil, nil); got != cached {
		t.Fatal("the settled width did not return the cached settled asset")
	}
}
