package nativeui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/workspace"
)

// TestTabPreviewSnapshotCost is the snapshot's budget, measured on the real
// path rather than estimated: what the opening frame pays (a cold page layout
// plus one canvas paint), what a warm miss costs, what a hit costs, and the
// pixels the cache holds.
//
// The numbers are logged, not asserted against a wall-clock threshold: a CI
// machine is not this machine. What is asserted is the shape — a hit never
// paints the page, the canvas is the card's pixels at the display scale, and
// the cache stays inside its bound.
func TestTabPreviewSnapshotCost(t *testing.T) {
	const innerW, innerH = 267, 212
	src := tabScrollNote("COST")
	a, root := windowTestApp(t, map[string]string{
		"alpha-note.md": src,
		"beta-note.md":  tabScrollNote("BETA"),
	})
	e := a.newTabPreviewPage("alpha-note.md", tabScrollNote("COST"))
	if e == nil {
		t.Fatal("no page editor for the cost fixture")
	}
	st := &tabPreviewState{snapshot: tabPreviewSnapshot{detached: e}}
	key := func(scroll float32) *tabPreviewSnapshotKey {
		return &tabPreviewSnapshotKey{
			tabID: "alpha", path: "alpha-note.md", rev: "cost", scroll: scroll,
			width: innerW, height: innerH, font: "sans-serif", column: 700,
		}
	}
	// One tester for every measurement: its constructor draws a frame of its
	// own, and that warm-up must not be timed as a capture.
	draws := 0
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
			draws++
			a.captureTabPreview(p, st)
		})
	}, innerW, innerH)
	frame := func() (time.Duration, int) {
		before := draws
		start := time.Now()
		tt.Frame()
		return time.Since(start), draws - before
	}
	schedule := func(scroll float32) {
		st.snapshot.pending = key(scroll)
	}

	// The frame the card opens on: the page has never been laid out and the
	// canvas does not exist yet.
	schedule(0)
	openCost, openFrames := frame()
	firstCapture := st.snapshot.lastCapture
	if st.snapshot.canvas == nil {
		t.Fatal("the opening frame drew no canvas")
	}
	if cw, ch := st.snapshot.canvas.Size(); cw != innerW || ch != innerH {
		t.Fatalf("canvas = %dx%d, want the card's %dx%d at 1x", cw, ch, innerW, innerH)
	}

	// A warm miss: the same page, scrolled. The layout exists; only the band
	// and the canvas paint are new.
	schedule(1600)
	missCost, missFrames := frame()
	warmCapture := st.snapshot.lastCapture
	if st.snapshot.key.scroll != 1600 {
		t.Fatalf("the warm miss left the key at %.0f", st.snapshot.key.scroll)
	}

	// A hit: no pending key, so the page is not touched at all.
	builds := tabPreviewSnapshotBuilds
	hitTotal := time.Duration(0)
	const hits = 20
	for i := 0; i < hits; i++ {
		cost, _ := frame()
		hitTotal += cost
	}
	if tabPreviewSnapshotBuilds != builds {
		t.Fatalf("a hit painted the page %d times", tabPreviewSnapshotBuilds-builds)
	}

	// Cache size: one canvas for the card, and the bound holds when more tabs
	// are captured.
	oneCanvas := a.tabPreviewSnapshots.bytes()
	if oneCanvas != innerW*innerH*4 {
		t.Fatalf("cache holds %d bytes for one canvas, want %d", oneCanvas, innerW*innerH*4)
	}
	entries := a.tabPreviewSnapshots.len()
	for i := 0; i < tabPreviewSnapshotLimit+2; i++ {
		other := &tabPreviewState{snapshot: tabPreviewSnapshot{detached: a.newTabPreviewPage(
			"beta-note.md", tabScrollNote("BETA"))}}
		other.snapshot.pending = &tabPreviewSnapshotKey{
			tabID: workspace.TabID(string(rune('a' + i))), path: "beta-note.md",
			rev: "cost", scroll: 0, width: innerW, height: innerH, column: 700,
		}
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) { a.captureTabPreview(p, other) })
		}, innerW, innerH)
		tt.Frame()
	}
	if got := a.tabPreviewSnapshots.len(); got > tabPreviewSnapshotLimit {
		t.Fatalf("cache grew to %d entries, limit %d", got, tabPreviewSnapshotLimit)
	}
	if got := a.tabPreviewSnapshots.bytes(); got > tabPreviewSnapshotLimit*innerW*innerH*4 {
		t.Fatalf("cache holds %d bytes, over the %d-entry bound", got, tabPreviewSnapshotLimit)
	}

	// The shipped case is a retina card: the canvas is the card at 2x, and
	// the text rasterizes at the size it shows.
	retina := &tabPreviewState{snapshot: tabPreviewSnapshot{
		detached: a.newTabPreviewPage("alpha-note.md", src)}}
	retinaTT := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) { a.captureTabPreview(p, retina) })
	}, innerW, innerH)
	retinaTT.SetScale(2)
	retinaTT.Frame()
	retina.snapshot.pending = key(0)
	start := time.Now()
	retinaTT.Frame()
	retinaCost := time.Since(start)
	retinaCapture := retina.snapshot.lastCapture
	rcw, rch := retina.snapshot.canvas.Size()
	if rcw != innerW*2 || rch != innerH*2 {
		t.Fatalf("the 2x canvas = %dx%d, want %dx%d", rcw, rch, innerW*2, innerH*2)
	}

	t.Logf("tab preview snapshot: open frame %v over %d frames (capture %v), warm miss frame %v over %d frames (capture %v), hit frame %v, canvas %dx%d = %d KB, cache %d entries <= %d = %d KB, 2x capture %v (frame %v, %d KB), fixture %s",
		openCost, openFrames, firstCapture, missCost, missFrames, warmCapture, hitTotal/hits,
		innerW, innerH, oneCanvas/1024,
		entries, tabPreviewSnapshotLimit, tabPreviewSnapshotLimit*innerW*innerH*4/1024,
		retinaCapture, retinaCost, rcw*rch*4/1024,
		root)
}
