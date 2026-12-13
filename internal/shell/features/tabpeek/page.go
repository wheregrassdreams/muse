package tabpeek

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// Source is one tab's page as the card can paint it: the state a snapshot
// depends on, and the way to paint a frame of it.
//
// The component never parses or reads a note. The host resolves the page — a
// live pane's buffer with its unsaved edits, or a detached page built from the
// file — and hands it over as this value. Revision must change exactly when
// the page's text does; Scroll is the pane's own offset in DIPs and Column the
// measure it lays out, so the card breaks lines where the page does.
type Source struct {
	Path     string
	Revision string
	Scroll   float32
	Column   float32
	// Draw paints the page's preview frame at scroll into canvas and reports
	// whether it drew. It runs inside the card's paint, on the UI thread, only
	// when the sample's key changed.
	Draw func(p *ui.Painter, theme *ui.Theme, scroll, column float32, canvas *ui.Canvas) bool
}

// MainSample is one captured page frame: the canvas, the key it was painted
// for, and how the capture went. Zero means the tab has never been captured.
//
// The key fields are exported so a host or a test can see what a hit compared:
// any change in tab, path, revision, scroll, card box, appearance, font or
// column is a miss and repaints the page; a display-scale change recaptures
// too rather than stretching the old bitmap.
type MainSample struct {
	Canvas *ui.Canvas

	TabID    string
	Path     string
	Revision string
	Scroll   float32
	Width    float32
	Height   float32
	// Scale is the display scale the canvas was captured at. Zero until the
	// first capture.
	Scale float32
	Dark  bool
	Font  string
	// Column is the page column the snapshot lays out, in DIPs.
	Column float32
	// MainW is the page column the canvas holds.
	MainW float32

	// LastCapture is how long the last canvas repaint took on the UI thread.
	LastCapture time.Duration
	// Captures counts the frames this sample has painted.
	Captures int

	// pending is the key the next paint must capture. Nil means the canvas is
	// current.
	pending *sampleKey
}

// sampleKey is everything a page snapshot depends on. A change in any field
// is a miss: the canvas is repainted from the page's frame, never stretched
// from a stale one.
type sampleKey struct {
	tabID    string
	path     string
	revision string
	scroll   float32
	width    float32
	height   float32
	column   float32
	dark     bool
	font     string
}

// match reports whether s was captured for k, ignoring the display scale (the
// capture checks that separately).
func (s MainSample) match(k sampleKey) bool {
	return s.TabID == k.tabID && s.Path == k.path && s.Revision == k.revision &&
		s.Scroll == k.scroll && s.Width == k.width && s.Height == k.height &&
		s.Column == k.column && s.Dark == k.dark && s.Font == k.font
}

// key is the key a captured sample belongs to.
func (s MainSample) key() sampleKey {
	return sampleKey{
		tabID: s.TabID, path: s.Path, revision: s.Revision, scroll: s.Scroll,
		width: s.Width, height: s.Height, column: s.Column, dark: s.Dark, font: s.Font,
	}
}

// canvasSize is a canvas's pixel size, or zero for a nil canvas.
func canvasSize(canvas *ui.Canvas) [2]int {
	if canvas == nil {
		return [2]int{}
	}
	w, h := canvas.Size()
	return [2]int{w, h}
}

// samples is one window's page-snapshot cache: the tab under the pointer and
// the few it just left, newest last. The bound is the point — a canvas is a
// page-sized texture, so the cache must not grow with the tabs a session
// visits. The card's own sample is an entry too, so its bytes are counted
// once.
type samples struct {
	entries []MainSample
}

// get returns the tab's sample and marks it as the most recently used. A zero
// sample means the tab was never captured (or was evicted).
func (c *samples) get(tabID string) MainSample {
	for i := range c.entries {
		if c.entries[i].TabID != tabID {
			continue
		}
		entry := c.entries[i]
		copy(c.entries[i:], c.entries[i+1:])
		c.entries[len(c.entries)-1] = entry
		return entry
	}
	return MainSample{}
}

// put records a capture, replacing the tab's previous entry, and evicts the
// least recently used entry beyond the limit.
func (c *samples) put(sample MainSample) {
	sample.pending = nil
	for i := range c.entries {
		if c.entries[i].TabID == sample.TabID {
			copy(c.entries[i:], c.entries[i+1:])
			c.entries = c.entries[:len(c.entries)-1]
			break
		}
	}
	c.entries = append(c.entries, sample)
	if len(c.entries) > SnapshotLimit {
		c.entries = c.entries[len(c.entries)-SnapshotLimit:]
	}
}

// len is the number of pages the cache holds.
func (c *samples) len() int { return len(c.entries) }

// bytes is the pixels the cache holds: one canvas per entry, four bytes a
// pixel. A test reads it to hold the cache to its bound.
func (c *samples) bytes() int {
	total := 0
	for i := range c.entries {
		if c.entries[i].Canvas == nil {
			continue
		}
		w, h := c.entries[i].Canvas.Size()
		total += w * h * 4
	}
	return total
}

// Picture is one image tab's card content: the picture decoded for the card's
// own box, not the strip's 14 DIP thumbnail upscaled and not the file parsed
// as a document. Width and Height are the picture's intrinsic size, published
// before its pixels arrive, so the caption can say what it is while it loads.
type Picture struct {
	Path   string
	Bitmap *ui.Bitmap
	Width  int
	Height int
	// Loading says the host has an asset that has not published its first
	// frame yet. The controller asks for a build again shortly instead of
	// waiting for a frame that may never come.
	Loading bool
}

// Caption is the line under the picture: the source dimensions and the
// format, which are the two facts a picture's own tab cannot otherwise say.
// Both survive a still-loading picture, because the size is published before
// the pixels.
func (p Picture) Caption() string {
	parts := make([]string, 0, 2)
	if p.Width > 0 && p.Height > 0 {
		parts = append(parts, fmt.Sprintf("%d × %d", p.Width, p.Height))
	}
	if format := strings.TrimPrefix(filepath.Ext(p.Path), "."); format != "" {
		parts = append(parts, strings.ToUpper(format))
	}
	return strings.Join(parts, " · ")
}
