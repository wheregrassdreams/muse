package nativeui

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor"
	noteeditor "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/surface"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/workspace"
)

// The tab preview is the page's own snapshot, not a second miniature of it.
//
// The editor already builds a detached render.Frame of the visible page (the
// same frame it paints, and the same one a block drag copies). On a cache miss
// the card has that frame painted once into a ui.Canvas, through a scale, and
// then shows the canvas bitmap: tables, pictures, code, callouts, math and
// diagrams keep the page's own layout, line breaks and scroll. The card only
// supplies the mat, the paper, the crop and the shadow.
const (
	// The mat is a photo mount: 8 DIP of dark board on every side, with a
	// 1 DIP hairline on the outer edge. The page keeps its own corner radius
	// inside it.
	tabPreviewMatInset    float32 = 8
	tabPreviewMatHairline float32 = 1
	tabPreviewMatRadius   float32 = 12
	tabPreviewPageRadius  float32 = 4

	// tabPreviewSnapshotLimit bounds the number of page canvases kept across
	// tab changes. One card shows one; the rest are recent tabs that may be
	// returned to without a fresh capture.
	tabPreviewSnapshotLimit = 4
)

// tabPreviewMat is the mount's fill: near black in both appearances. Unlike
// the paper cards, a mat is deliberately dark — it is the frame around a
// sheet, and the sheet's own paper stays light or dark with the theme.
var tabPreviewMat = ui.Hex("#0B0B0C")

// tabPreviewMatBorder is the hairline where the mount meets what is behind
// it: white 10% on dark, and a quiet black 12% in the light appearance.
func tabPreviewMatBorder(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.10)
	}
	return ui.RGBA(0, 0, 0, 0.12)
}

// tabPreviewSnapshotKey is everything a page snapshot depends on. A change in
// any field is a miss: the canvas is repainted from the page's frame, never
// stretched from a stale one.
type tabPreviewSnapshotKey struct {
	tabID  workspace.TabID
	path   string
	rev    string
	scroll float32
	// width and height are the card's inner box in DIPs; the canvas is that
	// at the display's scale.
	width, height float32
	// scale is the display scale the canvas was captured at, filled in by the
	// capture. Zero until then.
	scale float32
	dark  bool
	font  string
	// column is the page column the snapshot lays out, in DIPs.
	column float32
}

// match reports whether two keys describe the same page at the same place,
// ignoring the display scale (a capture checks that separately).
func (k tabPreviewSnapshotKey) match(other tabPreviewSnapshotKey) bool {
	k.scale, other.scale = 0, 0
	return k == other
}

// tabPreviewSnapshot is the card's page canvas and the key it was drawn for.
type tabPreviewSnapshot struct {
	canvas *ui.Canvas
	key    tabPreviewSnapshotKey
	// pending is the key the next paint must capture. Nil means the canvas is
	// current.
	pending *tabPreviewSnapshotKey
	// pageW is the page column the canvas holds, for the aspect and tests.
	pageW float32
	// detached is the page editor of a tab whose pane was never built. One is
	// kept per card and recreated when the file or its revision changes.
	detached     *editor.Editor
	detachedPath string
	detachedRev  string
	detachedSrc  string
	// lastCapture is how long the last canvas repaint took on the UI thread.
	lastCapture time.Duration
	captures    int
}

// tabPreviewSnapshotBuilds counts the page frames painted into a card. It is
// the one observable of the snapshot path: a test can hold it against the
// number of hovers, and prove a cache hit did not paint the page again.
var tabPreviewSnapshotBuilds int

// tabPreviewSnapshots is the card's snapshot cache: the tab under the pointer
// and the few it just left, newest last. The bound is the point — a canvas is
// a page-sized texture, so the cache must not grow with the tabs a session
// visits. The card's own snapshot is an entry too, so its bytes are counted
// once.
type tabPreviewSnapshots struct {
	entries []tabPreviewSnapshot
}

// get returns the tab's snapshot and marks it as the most recently used. A
// zero snapshot means the tab was never captured (or was evicted).
func (c *tabPreviewSnapshots) get(tabID workspace.TabID) tabPreviewSnapshot {
	for i := range c.entries {
		if c.entries[i].key.tabID != tabID {
			continue
		}
		entry := c.entries[i]
		copy(c.entries[i:], c.entries[i+1:])
		c.entries[len(c.entries)-1] = entry
		return entry
	}
	return tabPreviewSnapshot{}
}

// put records a capture, replacing the tab's previous entry, and evicts the
// least recently used entry beyond the limit.
func (c *tabPreviewSnapshots) put(snapshot tabPreviewSnapshot) {
	snapshot.pending = nil
	for i := range c.entries {
		if c.entries[i].key.tabID == snapshot.key.tabID {
			copy(c.entries[i:], c.entries[i+1:])
			c.entries = c.entries[:len(c.entries)-1]
			break
		}
	}
	c.entries = append(c.entries, snapshot)
	if len(c.entries) > tabPreviewSnapshotLimit {
		c.entries = c.entries[len(c.entries)-tabPreviewSnapshotLimit:]
	}
}

// bytes is the pixels the cache holds: one canvas per entry, four bytes a
// pixel. A test reads it to hold the cache to its bound.
func (c *tabPreviewSnapshots) bytes() int {
	total := 0
	for i := range c.entries {
		if c.entries[i].canvas == nil {
			continue
		}
		w, h := c.entries[i].canvas.Size()
		total += w * h * 4
	}
	return total
}

// len is the number of pages the cache holds.
func (c *tabPreviewSnapshots) len() int { return len(c.entries) }

// tabPreviewInnerSize is the page's window inside the mat, in DIPs, for a
// card of cardW DIPs.
func tabPreviewInnerSize(cardW float32) (w, h float32) {
	return max(cardW-2*(tabPreviewMatHairline+tabPreviewMatInset), 0),
		max(tabPreviewHeight-2*(tabPreviewMatHairline+tabPreviewMatInset), 0)
}

// refreshTabPreviewSnapshot follows the tab's page: its live revision, where
// its pane is scrolled, and the card's current box and appearance. It requests
// a capture only when one of those changed; the capture itself happens in the
// card's paint, never on a hover tick.
func (a *App) refreshTabPreviewSnapshot(c *ui.Context, st *tabPreviewState, tabID workspace.TabID, path string) {
	windowW, _ := c.Size()
	innerW, innerH := tabPreviewInnerSize(tabPreviewCardWidth(windowW))
	snapshot := &st.snapshot

	source, scroll, live := a.tabPreviewLivePane(tabID)
	rev := tabPreviewSourceRev(source)
	var (
		column float32
		editor *editor.Editor
	)
	if live {
		// The pane's own column and revision: the card must break lines where
		// the page under the tab does, not where a fixed 700 DIP column would.
		column = a.tabPreviewLiveColumn(tabID)
		// A pane the session has built is the page now: a detached editor the
		// card kept for the same tab must not shadow it.
		snapshot.detached = nil
	} else {
		// A tab whose pane was never built has no live column. Its identity is
		// the file's stat, so the note is read and laid out only when it
		// changed — never once per frame of a hover.
		rev = a.tabPreviewFileRev(path, snapshot.detachedRev)
		scroll = 0
		if snapshot.detached == nil || snapshot.detachedPath != path || snapshot.detachedRev != rev {
			source = a.tabPreviewFileSource(path)
			snapshot.detached = a.newTabPreviewPage(path, source)
			snapshot.detachedPath, snapshot.detachedRev, snapshot.detachedSrc = path, rev, source
		}
		editor = snapshot.detached
		if editor != nil {
			column = editor.PreviewWidth()
		}
	}
	st.scroll = max(scroll, 0)
	st.dark = c.Theme().Dark

	key := tabPreviewSnapshotKey{
		tabID: tabID, path: path, rev: rev, scroll: st.scroll,
		width: innerW, height: innerH,
		dark: c.Theme().Dark, font: c.Theme().Font, column: column,
	}
	if snapshot.canvas != nil && snapshot.key.match(key) {
		return
	}
	// Keep the previous canvas on screen while the new key waits for the
	// card's paint; the capture replaces its pixels in place.
	snapshot.pending = &key
	st.snapshot = *snapshot
}

// tabPreviewLiveColumn reads the hovered tab's page column. It is the column
// the page itself lays out, so the card's line breaks are the page's.
func (a *App) tabPreviewLiveColumn(tabID workspace.TabID) float32 {
	if a == nil || a.workspaceHost == nil || a.windows == nil {
		return 0
	}
	tab, ok := a.tabByID(tabID)
	if !ok {
		return 0
	}
	handle := a.workspaceHost.PaneHandle(tab.ActivePaneID)
	if handle.IsZero() {
		return 0
	}
	var width float32
	_ = noteeditor.WithCommands(a.windows, handle, func(commands noteeditor.Commands) error {
		if preview := commands.PreviewCommands(); preview != nil {
			width = preview.PreviewWidth()
		}
		return nil
	})
	if width <= 0 {
		// A pane that has never been painted has no column yet: the page's
		// standard one is still the page's own measure.
		width = a.editorOptionsFor("", "").MaxWidth
	}
	return width
}

// newTabPreviewPage is the page editor of a tab with no live pane. It is the
// same editor and the same options a pane would build; only the header strip is
// left out, since the card has its own chrome.
func (a *App) newTabPreviewPage(path, source string) *editor.Editor {
	if a == nil {
		return nil
	}
	options := a.editorOptionsFor(path, source)
	options.Header = nil
	options.HeaderHeight = 0
	options.TopInset = 0
	return editor.New(source, options)
}

// captureTabPreview paints the page's pending frame into the card's canvas.
// It runs inside the card's draw callback, on the UI thread, only when a key
// changed; a hit costs one bitmap draw and never touches the page.
func (a *App) captureTabPreview(p *ui.Painter, st *tabPreviewState) {
	snapshot := &st.snapshot
	if snapshot.pending == nil && snapshot.canvas != nil && snapshot.key.scale != p.Scale() {
		// The display scale belongs with the pixels: moving the window to
		// another screen recaptures rather than stretching the old bitmap.
		stale := snapshot.key
		snapshot.pending = &stale
	}
	key := snapshot.pending
	if key == nil {
		return
	}
	scale := p.Scale()
	if scale <= 0 {
		scale = 1
	}
	cw := int(key.width*scale + 0.5)
	ch := int(key.height*scale + 0.5)
	if cw <= 0 || ch <= 0 {
		snapshot.pending = nil
		return
	}
	if snapshot.canvas == nil || canvasSize(snapshot.canvas) != [2]int{cw, ch} {
		snapshot.canvas = ui.NewCanvas(cw, ch)
	}

	start := time.Now()
	drawn := false
	if live, ok := a.tabPreviewPreviewSource(key.tabID); ok {
		// The pane's own page first: a tab whose pane was built after the card
		// kept a detached editor must be painted from the real page.
		drawn = live.DrawPreview(p, p.Theme(), key.scroll, key.column, snapshot.canvas)
	} else if snapshot.detached != nil {
		drawn = snapshot.detached.DrawPreview(p, p.Theme(), key.scroll, key.column, snapshot.canvas)
	}
	snapshot.lastCapture = time.Since(start)
	if !drawn {
		// Keep the pending key: a pane that appears on a later frame (the tab
		// is activated) gets its capture then. A canvas that already holds a
		// previous frame stays on screen.
		return
	}
	snapshot.key = *key
	snapshot.key.scale = scale
	snapshot.pageW = key.column
	snapshot.pending = nil
	snapshot.captures++
	tabPreviewSnapshotBuilds++
	if a != nil {
		// The capture becomes the tab's cache entry: the card keeps showing
		// this canvas, and coming back to the tab finds it instead of the page.
		a.tabPreviewSnapshots.put(*snapshot)
	}
}

// tabPreviewPreviewSource resolves a live pane's preview capability for the
// frame that paints the card.
func (a *App) tabPreviewPreviewSource(tabID workspace.TabID) (noteeditor.PreviewCommands, bool) {
	if a == nil || a.workspaceHost == nil || a.windows == nil || tabID == "" {
		return nil, false
	}
	tab, ok := a.tabByID(tabID)
	if !ok {
		return nil, false
	}
	handle := a.workspaceHost.PaneHandle(tab.ActivePaneID)
	if handle.IsZero() {
		return nil, false
	}
	var preview noteeditor.PreviewCommands
	_ = noteeditor.WithCommands(a.windows, handle, func(commands noteeditor.Commands) error {
		preview = commands.PreviewCommands()
		return nil
	})
	return preview, preview != nil
}

func canvasSize(canvas *ui.Canvas) [2]int {
	if canvas == nil {
		return [2]int{}
	}
	w, h := canvas.Size()
	return [2]int{w, h}
}

// tabPreviewFileRev is the identity of a page read from disk: its modified
// time and size. It costs a stat, so a hover can ask every frame whether the
// file changed without reading it; previous keeps a deleted or unreadable file
// on the page the card already holds.
func (a *App) tabPreviewFileRev(path, previous string) string {
	if a == nil || a.root == "" || path == "" {
		return previous
	}
	absolute, ok := a.absoluteVaultPath(path)
	if !ok {
		return previous
	}
	info, err := os.Stat(filepath.Clean(absolute))
	if err != nil {
		return previous
	}
	return fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size())
}

// tabPreviewSourceRev is the identity of a file-backed preview page: the
// source itself, hashed. It changes exactly when the page's content does.
func tabPreviewSourceRev(source string) string {
	const offset64 = 1469598103934665603
	const prime64 = 1099511628211
	hash := uint64(offset64)
	for i := 0; i < len(source); i++ {
		hash ^= uint64(source[i])
		hash *= prime64
	}
	return fmt.Sprintf("%x", hash)
}

// renderTabPreviewCard draws the card: the dark mat, its hairline, and the
// page's snapshot clipped inside. It swallows the pointer and the wheel without
// acting on them, so a move or a click over the card cannot reach the page
// underneath; the snapshot ignores input, so nothing in it activates.
func renderTabPreviewCard(c *ui.Context, st *tabPreviewState, dark bool, alpha float32, at ui.Rect, capture func(*ui.Painter)) {
	card := ui.Box(c).Key("tab-preview").Absolute().Left(at.X).Top(at.Y).
		Width(at.W).Height(at.H).Radius(tabPreviewMatRadius).Opacity(alpha).ZIndex(40).
		Background(tabPreviewMat).Border(tabPreviewMatHairline, tabPreviewMatBorder(dark)).
		Shadow(0, 6, 22, 0, ui.RGBA(0, 0, 0, 0.16)).Clip().
		HandleInput(func(ui.InputEvent) bool { return true })
	card.Padding(tabPreviewMatInset).Children(func() {
		innerW, innerH := tabPreviewInnerSize(at.W)
		inner := ui.Box(c).Fill().Radius(tabPreviewPageRadius).
			Background(theme.Paper(dark)).Clip()
		inner.Children(func() {
			if innerW <= 0 || innerH <= 0 {
				return
			}
			// The page's canvas is the card's content: one image on a hit, one
			// page repaint on a miss. The capture happens here, in paint, and
			// the bitmap below it shows the frame the capture just drew.
			ui.Box(c).Key("tab-preview-page").Fill().IgnoreInput(true).
				Draw(func(p *ui.Painter, r ui.Rect) {
					if capture != nil {
						capture(p)
					}
					if st != nil && st.snapshot.canvas != nil {
						w, h := st.snapshot.canvas.Size()
						p.ImageRegion(st.snapshot.canvas.Bitmap(),
							ui.Rect{W: float32(w), H: float32(h)},
							ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H},
							ui.ImageOptions{})
						return
					}
					drawTabPreviewPlaceholder(p, r, dark)
				})
		})
	})
}

// drawTabPreviewPlaceholder is the card's one frame without a page: the first
// line's worth of quiet bars on the page's own column, so the card still reads
// as a sheet while the snapshot is being painted.
func drawTabPreviewPlaceholder(p *ui.Painter, r ui.Rect, dark bool) {
	line := ui.Rect{X: r.X + r.W*0.08, Y: r.Y + r.H*0.10, W: r.W * 0.55, H: 7}
	if line.H < 1 {
		return
	}
	ink := theme.PaperBorder(dark).Alpha(0.55)
	p.Fill(line, ink, 3)
	line.Y += 16
	line.W = r.W * 0.72
	p.Fill(line, ink, 3)
	line.Y += 16
	line.W = r.W * 0.64
	p.Fill(line, ink, 3)
}

// tabPreviewFileSource reads a note from disk for a tab with no live pane.
func (a *App) tabPreviewFileSource(path string) string {
	if a == nil || a.root == "" || path == "" {
		return ""
	}
	absolute, ok := a.absoluteVaultPath(path)
	if !ok {
		return ""
	}
	data, err := os.ReadFile(filepath.Clean(absolute))
	if err != nil {
		return ""
	}
	return string(data)
}
