package tabpeek

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSamplesKeepTheRecentSnapshotsOnly(t *testing.T) {
	var cache samples
	tab := func(i int) string { return string(rune('a' + i)) }
	put := func(i int) {
		cache.put(MainSample{Canvas: ui.NewCanvas(10, 10), TabID: tab(i)})
	}
	for i := 0; i < SnapshotLimit+2; i++ {
		put(i)
	}
	if got := cache.len(); got != SnapshotLimit {
		t.Fatalf("cache holds %d snapshots, want the bound %d", got, SnapshotLimit)
	}
	if got := cache.get(tab(0)); got.Canvas != nil {
		t.Fatal("the cache kept the snapshot evicted first")
	}
	if got := cache.get(tab(SnapshotLimit + 1)); got.Canvas == nil {
		t.Fatal("the cache dropped the snapshot it just captured")
	}
	// Reading the oldest survivor marks it as the most recent: the next
	// capture evicts its neighbour, not it.
	oldest := tab(2)
	if got := cache.get(oldest); got.Canvas == nil {
		t.Fatal("the oldest survivor was already evicted")
	}
	put(SnapshotLimit + 2)
	if got := cache.get(oldest); got.Canvas == nil {
		t.Fatal("a snapshot read since the last capture was evicted before its neighbour")
	}
	if got := cache.get(tab(3)); got.Canvas != nil {
		t.Fatal("the least recently used snapshot survived a capture over the bound")
	}
}

func TestSamplesReplaceOneTabInPlace(t *testing.T) {
	var cache samples
	cache.put(MainSample{Canvas: ui.NewCanvas(10, 10), TabID: "alpha", Revision: "r1"})
	cache.put(MainSample{Canvas: ui.NewCanvas(10, 10), TabID: "beta"})
	cache.put(MainSample{Canvas: ui.NewCanvas(10, 10), TabID: "alpha", Revision: "r2"})
	if got := cache.len(); got != 2 {
		t.Fatalf("cache holds %d entries, want one per tab", got)
	}
	if got := cache.get("alpha"); got.Revision != "r2" {
		t.Fatalf("alpha's entry = %q, want the newest revision", got.Revision)
	}
	// A capture is stored current: no pending key survives the put.
	cache.put(MainSample{Canvas: ui.NewCanvas(10, 10), TabID: "gamma", pending: &sampleKey{tabID: "gamma"}})
	if got := cache.get("gamma"); got.pending != nil {
		t.Fatal("the cache stored a pending capture")
	}
}

func TestMainSampleKeyIgnoresDisplayScaleOnly(t *testing.T) {
	base := MainSample{
		TabID: "alpha", Path: "alpha.md", Revision: "r1", Scroll: 120,
		Width: 267, Height: 212, Column: 700, Dark: false, Font: "sans-serif",
	}
	key := base.key()
	if !base.match(key) {
		t.Fatal("a sample did not match its own key")
	}
	// The display scale is checked separately: it alone is not a key miss.
	scaled := base
	scaled.Scale = 2
	if !scaled.match(key) {
		t.Fatal("the display scale was compared as a key")
	}
	for name, change := range map[string]func(*MainSample){
		"tab":      func(s *MainSample) { s.TabID = "beta" },
		"path":     func(s *MainSample) { s.Path = "beta.md" },
		"revision": func(s *MainSample) { s.Revision = "r2" },
		"scroll":   func(s *MainSample) { s.Scroll = 121 },
		"width":    func(s *MainSample) { s.Width = 266 },
		"height":   func(s *MainSample) { s.Height = 211 },
		"column":   func(s *MainSample) { s.Column = 640 },
		"dark":     func(s *MainSample) { s.Dark = true },
		"font":     func(s *MainSample) { s.Font = "serif" },
	} {
		changed := base
		change(&changed)
		if changed.match(key) {
			t.Errorf("a %s change was a cache hit", name)
		}
	}
}

func TestPictureCaption(t *testing.T) {
	for _, tc := range []struct {
		picture Picture
		want    string
	}{
		{Picture{Path: "photo.png", Width: 320, Height: 200}, "320 × 200 · PNG"},
		{Picture{Path: "photo.JPG", Width: 1, Height: 2}, "1 × 2 · JPG"},
		{Picture{Path: "photo.png"}, "PNG"},
		{Picture{Path: "photo.png", Width: 320, Height: 0}, "PNG"},
		{Picture{}, ""},
	} {
		if got := tc.picture.Caption(); got != tc.want {
			t.Errorf("Caption(%+v) = %q, want %q", tc.picture, got, tc.want)
		}
	}
}
