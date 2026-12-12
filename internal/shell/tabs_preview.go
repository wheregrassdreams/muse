package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/internal/editor"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
	"github.com/wheregrassdreams/tarn/internal/shell/features/tabs"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/markdown/images"
	"github.com/wheregrassdreams/tarn/workspace"
)

// ---- Card state, hover and motion ----

// A tab's preview follows the house hover-card rules: the pointer rests for the
// same dwell the wiki-link preview uses, a leave keeps the card alive for the
// same grace, and the card is the note's page in a mat, not a tooltip.
const (
	tabPreviewDwell = 700 * time.Millisecond
	// tabPreviewUnmuteAfter is how long the pointer must stay off the pill a
	// click settled before that pill may preview again.
	tabPreviewUnmuteAfter = 250 * time.Millisecond
	tabPreviewLeave       = 220 * time.Millisecond
	tabPreviewIn          = 120 * time.Millisecond
	tabPreviewOut         = 110 * time.Millisecond
	tabPreviewFrame       = 16 * time.Millisecond

	// tabPreviewInScale is where the entrance starts: the card arrives at 96 %
	// of its box, so its appearance is a short scale and fade and the position
	// spring never has to carry the whole arrival.
	tabPreviewInScale float32 = 0.96

	// tabPreviewWidth and tabPreviewHeight are the card's box, eye-tuned
	// against Craft's preview: a little more square than the old 340 x 240.
	// The mat insets it and the page miniature's scale follows what is left;
	// a narrow window narrows the card — never the type: the page keeps its
	// scale floor and the mat crops instead.
	tabPreviewWidth  float32 = 285
	tabPreviewHeight float32 = 230
	tabPreviewGap    float32 = 6
	// tabPreviewWindowMargin keeps the card off the window's edge.
	tabPreviewWindowMargin float32 = 8
)

// tabPreviewState is one window's tab preview: where it is, where it is going,
// and which note it is showing.
type tabPreviewState struct {
	shown   bool
	closing time.Time
	opened  time.Time

	// muted is the pill a click just settled, and mutedSeen the last frame the
	// pointer was still on it. The visit that began with a click raises no
	// card. The mute lifts when the pointer rests on another pill, or when it
	// has been off this one long enough that coming back is a new visit — not
	// on a single frame without a hover, because switching windows produces
	// exactly one such frame and used to lift the mute immediately.
	muted     string
	mutedSeen time.Time

	// target is the rect the hovered pill reports; at is the card's own rect,
	// driven by the house spring (internal/ui/motion) so the frame
	// follows the pointer from the first frame and keeps its momentum when a
	// new pill moves the target. vel is that momentum in DIP/s per axis, and
	// stepped is the last time the spring advanced, so a step integrates the
	// time that really passed.
	target  ui.Rect
	at      ui.Rect
	vel     ui.Rect
	stepped time.Time

	tabID, path string
	dark        bool
	snapshot    tabPreviewSnapshot
	// picture is an image tab's card content. An image never reaches the page
	// above: its bytes are not Markdown, and parsing them would cost a large
	// file's whole decode for a card that cannot show text anyway.
	picture tabPreviewPicture
	// scroll is the hovered tab's own pane offset, in page DIPs: the card
	// shows what switching to that tab would show, not the top of the file.
	scroll float32
}

// tabPreviewCardEnabled is the user's choice of hover affordance: the page
// miniature, or the pill's tooltip. The card is the default.
func (a *App) tabPreviewCardEnabled() bool {
	if a == nil || a.features.settings == nil {
		return true
	}
	return a.features.settings.Runtime().Appearance.TabPreviewCard
}

// updateTabPreview advances the dwell, the slide and the leave grace from the
// hover the strip reported this frame.
func (a *App) updateTabPreview() {
	c := ui.Current()
	if !a.tabPreviewCardEnabled() {
		// The tooltip is the channel now: no dwell, no timers, and a card
		// that was open when the setting flipped closes on this frame.
		if a.tabs.preview.tabID != "" || a.tabs.preview.shown {
			a.tabs.preview = tabPreviewState{}
		}
		return
	}
	now := c.Now()
	st := &a.tabs.preview
	hover := a.tabs.hover
	// A pill the pointer just clicked is not asking for a preview: the click
	// already did what the card would describe. The mute lifts as soon as the
	// pointer rests on another pill, or leaves this one, so the card is only
	// suppressed for the visit that began with a click — an active pill whose
	// title is truncated can still be previewed by coming back to it.
	if st.muted != "" {
		switch {
		case hover.Valid && hover.TabID != st.muted:
			st.muted = ""
		case hover.Valid:
			st.mutedSeen = now
		case now.Sub(st.mutedSeen) > tabPreviewUnmuteAfter:
			st.muted = ""
		}
	}
	if hover.Valid && hover.TabID == st.muted {
		hover = tabs.Hover{}
	}

	if hover.Valid {
		if hover.TabID != st.tabID {
			wasShown := st.shown
			st.tabID, st.path = hover.TabID, hover.Path
			// A tab the pointer visited before brings its page canvas back:
			// the card is drawn from it at once, and refresh below only asks
			// for a new capture if the page, its place or the card changed.
			st.snapshot = a.tabs.snapshots.get(workspace.TabID(hover.TabID))
			st.picture = tabPreviewPicture{}
			if !wasShown {
				st.opened = now
			}
			st.closing = time.Time{}
		}
		st.dark = c.Theme().Dark
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		windowW, _ := c.Size()
		if doctypes.IsImagePath(hover.Path) {
			// A picture tab's card is the picture, not its bytes read as a
			// page: the viewer's own loader decodes it at the card's width,
			// and the caption below carries the facts a reader wants.
			st.snapshot = tabPreviewSnapshot{}
			st.scroll = 0
			st.picture = a.refreshTabPreviewPicture(st.picture, hover.Path, tabPreviewCardWidth(windowW))
		} else {
			// The pane is read every frame: its buffer covers unsaved edits and
			// its scroll is the place switching to the tab would land on. The
			// page itself is painted only when its revision, place or card
			// changed; the rest of the time the card is one image.
			st.picture = tabPreviewPicture{}
			a.refreshTabPreviewSnapshot(st, workspace.TabID(hover.TabID), hover.Path)
		}
		st.target = ui.Rect{
			X: hover.Rect.X,
			Y: hover.Rect.Y + hover.Rect.H + tabPreviewGap,
			W: tabPreviewCardWidth(windowW),
			H: tabPreviewHeight,
		}
		if !st.shown && now.Sub(st.opened) >= tabPreviewDwell {
			st.shown = true
			// Open at the pill's place and at rest: the scale and fade bring
			// the card in, and only a later target change has to travel.
			st.at, st.vel, st.stepped = st.target, ui.Rect{}, now
		}
		if st.shown {
			motion.Frame(true)
		} else {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(tabPreviewDwell - now.Sub(st.opened))
		}
	} else if st.tabID != "" {
		if !st.shown {
			// The pointer left before the dwell finished, so no card ever
			// opened: there is nothing to fade, and the state must not linger
			// as a card that shows up after the pointer is gone.
			st.resetKeepMute()
			return
		}
		if st.closing.IsZero() {
			st.closing = now.Add(tabPreviewLeave)
		}
		if now.Before(st.closing) {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(tabPreviewFrame)
		} else if now.Sub(st.closing) < tabPreviewOut {
			motion.Frame(true) // the fade-out is still drawing
		} else {
			st.resetKeepMute()
		}
	}
}

// slideTabPreview advances the card's position spring by the time that has
// really passed since the last advance. The primitive owns the integrator and
// the tokens; the card hands it its state and takes it back, so a resting card
// is exactly the target and a retarget keeps the velocity it had.
// resetKeepMute clears the card's state but keeps the pill a click muted, so
// the reset that ends a cancelled dwell cannot also cancel the mute and let the
// card appear a dwell later on the same visit.
func (st *tabPreviewState) resetKeepMute() {
	muted, seen := st.muted, st.mutedSeen
	*st = tabPreviewState{muted: muted, mutedSeen: seen}
}

func (st *tabPreviewState) slideTabPreview(now time.Time) {
	spring := motion.RectSpring{Value: st.at, Velocity: st.vel, Target: st.target, At: st.stepped}
	spring.Advance(now)
	st.at, st.vel, st.stepped = spring.Value, spring.Velocity, spring.At
}

// tabPreviewScale is the card's entrance: it grows from 96 % of its box to the
// whole of it over tabPreviewIn, on its own clock, so the position spring is
// free to carry the card between pills while the appearance arrives.
func (st *tabPreviewState) tabPreviewScale(now time.Time) float32 {
	if !st.shown || !st.closing.IsZero() {
		return 1
	}
	return motion.Tween{
		From: tabPreviewInScale, To: 1, Start: st.opened,
		Duration: tabPreviewIn, Curve: ui.EaseOut,
	}.At(now)
}

// tabPreviewEntranceRect shrinks a card's box about its centre for that scale.
// Scaling the rect keeps the whole appearance — mat, crop, miniature — on the
// entrance's curve; at 96 % the 8 DIP mount still reads as itself.
func tabPreviewEntranceRect(at ui.Rect, scale float32) ui.Rect {
	if scale >= 1 {
		return at
	}
	scale = max(scale, 0)
	insetX := at.W * (1 - scale) / 2
	insetY := at.H * (1 - scale) / 2
	return ui.Rect{X: at.X + insetX, Y: at.Y + insetY, W: at.W - 2*insetX, H: at.H - 2*insetY}
}

// tabPreviewAlpha is the card's opacity: it fades in when it opens and out
// through the leave grace.
func (st *tabPreviewState) tabPreviewAlpha(now time.Time) float32 {
	if st.shown && st.closing.IsZero() {
		return motion.Tween{From: 0, To: 1, Start: st.opened, Duration: tabPreviewIn}.At(now)
	}
	if !st.closing.IsZero() && now.After(st.closing) {
		return motion.Tween{From: 1, To: 0, Start: st.closing, Duration: tabPreviewOut}.At(now)
	}
	return 1
}

// tabPreviewCardWidth keeps the card inside a narrow window: the type never
// shrinks for it — the scale floor and the mat's crop absorb the loss.
func tabPreviewCardWidth(windowW float32) float32 {
	return min(tabPreviewWidth, max(windowW-2*tabPreviewWindowMargin, 1))
}

// tabPreviewLivePane reads the hovered tab's own pane: the text it is editing,
// unsaved included, and where it is scrolled. A tab whose pane was never built
// has no live buffer; the caller falls back to the file on disk.
func (a *App) tabPreviewLivePane(tabID workspace.TabID) (source string, scroll float32, live bool) {
	if a == nil || a.workspace.host == nil || a.windowing.windows == nil {
		return "", 0, false
	}
	tab, ok := a.tabByID(tabID)
	if !ok {
		return "", 0, false
	}
	panes := tab.Panes()
	pane := tab.ActivePaneID
	if pane == "" && len(panes) > 0 {
		pane = panes[0].ID
	}
	handle := a.workspace.host.PaneHandle(pane)
	if pane == "" || handle.IsZero() {
		return "", 0, false
	}
	err := noteeditor.WithCommands(a.windowing.windows, handle, func(commands noteeditor.Commands) error {
		source, live = commands.Source(), true
		if navigation := commands.NavigationCommands(); navigation != nil {
			scroll = max(navigation.ScrollY(), 0)
		}
		return nil
	})
	return source, scroll, live && err == nil
}

// tabPreviewCardX keeps the card fully on screen: a pill near either end of
// the strip nudges the frame inward rather than letting it hang off the window.
func tabPreviewCardX(x, width, windowW float32) float32 {
	margin := tabPreviewWindowMargin
	return min(max(x, margin), max(windowW-width-margin, margin))
}

// renderTabPreview draws the card above the page.
func (a *App) renderTabPreview() {
	c := ui.Current()
	st := &a.tabs.preview
	if !a.tabPreviewCardEnabled() || !st.shown || st.tabID == "" || st.at.W <= 0 || st.at.H <= 0 {
		return
	}
	now := c.Now()
	st.slideTabPreview(now)
	alpha := st.tabPreviewAlpha(now)
	if alpha <= 0 {
		return
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	windowW, _ := c.Size()
	x := tabPreviewCardX(st.at.X, st.at.W, windowW)
	card := ui.Rect{X: x, Y: st.at.Y, W: st.at.W, H: st.at.H}
	at := tabPreviewEntranceRect(card, st.tabPreviewScale(now))
	if st.picture.path != "" {
		renderTabPreviewPictureCard(st.picture, st.dark, alpha, at)
		return
	}
	renderTabPreviewCard(st, st.dark, alpha, at, func(p *ui.Painter) {
		a.captureTabPreview(p, st)
	})
}

// ---- Pill press ----

// A pill's press is a squeeze along the strip: it compresses while the pointer
// holds it and springs back with a small overshoot when it is let go, so a
// press reads as a physical touch rather than a click animation that plays
// after the fact.
const (
	tabPressDown = 90 * time.Millisecond
	tabPressUp   = 200 * time.Millisecond
	// tabPressDepth is the strip's share of the shared press depth: the same
	// squeeze a lifted card takes (theme.PressDepth), so a held press reads
	// as one gesture everywhere.
	tabPressDepth = theme.PressDepth
)

type tabPressState struct {
	id       string
	at       time.Time
	released time.Time
}

// updateTabPress advances the squeeze from the pill the strip reported.
func (a *App) updateTabPress() {
	c := ui.Current()
	now := c.Now()
	// Valid is authoritative: the strip reports the hold, and a TabID left
	// over from an earlier frame must not keep the pill squeezed.
	held := ""
	if a.tabs.pressed.Valid {
		held = a.tabs.pressed.TabID
	}
	if held != "" {
		if a.tabs.hold.id != held {
			a.tabs.hold = tabPressState{id: held, at: now}
		}
		a.tabs.press = tabs.Press{ID: held, ScaleX: pressDepth(now.Sub(a.tabs.hold.at))}
		motion.Frame(true)
		return
	}
	if a.tabs.press.ID == "" {
		return
	}
	if a.tabs.hold.released.IsZero() {
		a.tabs.hold.released = now
	}
	if scale, live := pressRelease(now.Sub(a.tabs.hold.released)); live {
		a.tabs.press.ScaleX = scale
		motion.Frame(true)
		return
	}
	a.tabs.press, a.tabs.hold = tabs.Press{}, tabPressState{}
}

// pressDepth is the squeeze a hold has reached: it eases in over tabPressDown
// and then stays put, which is what a held press looks like.
func pressDepth(since time.Duration) float32 {
	t := float32(since) / float32(tabPressDown)
	t = min(max(t, 0), 1)
	return 1 - tabPressDepth*ui.EaseOut(t)
}

// pressRelease is the spring back: past 1 a hair, then settled.
func pressRelease(since time.Duration) (float32, bool) {
	t := float32(since) / float32(tabPressUp)
	switch {
	case t < 0.35:
		return 1 - tabPressDepth + tabPressDepth*1.33*ui.EaseOut(t/0.35), true
	case t < 1:
		return 1 + tabPressDepth*0.33*(1-ui.EaseInOut((t-0.35)/0.65)), true
	}
	return 1, false
}

// ---- Page snapshot cache ----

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
var tabPreviewMat = s.Hex("#0B0B0C")

// tabPreviewMatBorder is the hairline where the mount meets what is behind
// it: white 10% on dark, and a quiet black 12% in the light appearance.
func tabPreviewMatBorder(dark bool) s.Color {
	if dark {
		return s.RGBA(255, 255, 255, 0.10)
	}
	return s.RGBA(0, 0, 0, 0.12)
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
func (a *App) refreshTabPreviewSnapshot(st *tabPreviewState, tabID workspace.TabID, path string) {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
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
	if a == nil || a.workspace.host == nil || a.windowing.windows == nil {
		return 0
	}
	tab, ok := a.tabByID(tabID)
	if !ok {
		return 0
	}
	handle := a.workspace.host.PaneHandle(tab.ActivePaneID)
	if handle.IsZero() {
		return 0
	}
	var width float32
	_ = noteeditor.WithCommands(a.windowing.windows, handle, func(commands noteeditor.Commands) error {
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
		a.tabs.snapshots.put(*snapshot)
	}
}

// tabPreviewPreviewSource resolves a live pane's preview capability for the
// frame that paints the card.
func (a *App) tabPreviewPreviewSource(tabID workspace.TabID) (noteeditor.PreviewCommands, bool) {
	if a == nil || a.workspace.host == nil || a.windowing.windows == nil || tabID == "" {
		return nil, false
	}
	tab, ok := a.tabByID(tabID)
	if !ok {
		return nil, false
	}
	handle := a.workspace.host.PaneHandle(tab.ActivePaneID)
	if handle.IsZero() {
		return nil, false
	}
	var preview noteeditor.PreviewCommands
	_ = noteeditor.WithCommands(a.windowing.windows, handle, func(commands noteeditor.Commands) error {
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
func renderTabPreviewCard(st *tabPreviewState, dark bool, alpha float32, at ui.Rect, capture func(*ui.Painter)) {
	// TODO(mygo 1.0): .Left(at.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(at.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(at.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(at.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tabPreviewMatBorder(dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	card := ui.Box().Key("tab-preview").Style(s.Position(s.Absolute), s.Left(at.X), s.Top(at.Y), s.Width(at.W), s.Height(at.H), s.Radius(tabPreviewMatRadius), s.Opacity(alpha), s.ZIndex(40), s.Background(tabPreviewMat), s.BorderWidth(tabPreviewMatHairline), s.BorderColor(tabPreviewMatBorder(dark)), s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 22, Spread: 0, Color: s.RGBA(0, 0, 0, 0.16)}), s.Overflow(s.Clip)).
		HandleInput(func(ui.InputEvent) bool { return true })
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	card.Padding(tabPreviewMatInset).Children(func() {
		innerW, innerH := tabPreviewInnerSize(at.W)
		inner := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(tabPreviewPageRadius), s.Background(theme.Paper(dark)), s.Overflow(s.Clip))
		inner.Children(func() {
			if innerW <= 0 || innerH <= 0 {
				return
			}
			// The page's canvas is the card's content: one image on a hit, one
			// page repaint on a miss. The capture happens here, in paint, and
			// the bitmap below it shows the frame the capture just drew.
			ui.Box().Key("tab-preview-page").Style(s.Width(s.Fill), s.Height(s.Fill)).IgnoreInput(true).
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

// ---- Picture card ----

// tabPreviewPicture is one image tab's card: the picture decoded for the
// card's own box, not the tab's 14 DIP thumbnail upscaled and not the file
// read as a document. The asset publishes its source dimensions before the
// pixels arrive, so the caption can say what the picture is while it loads.
type tabPreviewPicture struct {
	path  string
	asset *images.Asset
}

// refreshTabPreviewPicture starts one decode per hovered picture and reuses it
// while the pointer stays. TargetWidth is the card's content box at the
// display's density, the same policy the page's pictures use, so a large
// photograph is decoded once at the size it can show rather than at its
// source plane.
func (a *App) refreshTabPreviewPicture(picture tabPreviewPicture, path string, width float32) tabPreviewPicture {
	if picture.path == path && picture.asset != nil {
		return picture
	}
	if a == nil || a.storage.imageFiles == nil || path == "" {
		return tabPreviewPicture{path: path}
	}
	absolute, ok := a.absoluteVaultPath(path)
	if !ok {
		return tabPreviewPicture{path: path}
	}
	asset := images.Load(absolute, images.LoadOptions{
		Source:      images.SourceOptions{LocalFiles: a.storage.imageFiles},
		Store:       a.storage.imageCache,
		TargetWidth: imagebitmap.TargetWidth(width),
		// The card draws one still frame, so it must not retain an animation.
		StillOnly: true,
	}, nil, a.invalidate)
	if asset == nil {
		return tabPreviewPicture{path: path}
	}
	return tabPreviewPicture{path: path, asset: asset}
}

// bitmap is the picture the card can draw now, nil until the asset publishes
// its first frame. Still is the card's policy — it publishes a still picture's
// one frame without starting an animation's clock, as a hover card should.
// It must be asked on the UI thread, as drawing is.
func (p tabPreviewPicture) bitmap() *ui.Bitmap {
	if p.asset == nil {
		return nil
	}
	bitmap, _ := imagebitmap.Still(p.asset, nil, 0)
	return bitmap
}

// caption is the line under the picture: the source dimensions and the
// format, which are the two facts a picture's own tab cannot otherwise say.
// Both survive a still-loading asset, because the loader publishes the size
// before the pixels.
func (p tabPreviewPicture) caption() string {
	parts := make([]string, 0, 2)
	if p.asset != nil {
		if size, ok := p.asset.IntrinsicSize(); ok && size.X > 0 && size.Y > 0 {
			parts = append(parts, fmt.Sprintf("%d × %d", size.X, size.Y))
		}
	}
	if format := strings.TrimPrefix(filepath.Ext(p.path), "."); format != "" {
		parts = append(parts, strings.ToUpper(format))
	}
	return strings.Join(parts, " · ")
}

const (
	// tabPreviewCaptionBand is the line the dimensions and format sit on. It
	// is part of the mount, not of the picture: the picture keeps the rest of
	// the inside.
	tabPreviewCaptionBand float32 = 24
	// tabPreviewPicturePad is the mount's own reveal around the picture, so a
	// photograph never bleeds into the mat's hairline.
	tabPreviewPicturePad float32 = 6
)

// renderTabPreviewPictureCard draws an image tab's card as the page card's
// sibling: the same dark mat and outer hairline, but the sheet inside is the
// picture itself, centred and fitted, with its dimensions and format on the
// band below. It swallows the pointer and the wheel without acting on them,
// exactly as the page card does.
func renderTabPreviewPictureCard(picture tabPreviewPicture, dark bool, alpha float32, at ui.Rect) {
	// TODO(mygo 1.0): .Left(at.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(at.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(at.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(at.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tabPreviewMatBorder(dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	card := ui.Box().Key("tab-preview").Style(s.Position(s.Absolute), s.Left(at.X), s.Top(at.Y), s.Width(at.W), s.Height(at.H), s.Radius(tabPreviewMatRadius), s.Opacity(alpha), s.ZIndex(40), s.Background(tabPreviewMat), s.BorderWidth(tabPreviewMatHairline), s.BorderColor(tabPreviewMatBorder(dark)), s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 22, Spread: 0, Color: s.RGBA(0, 0, 0, 0.16)}), s.Overflow(s.Clip)).
		HandleInput(func(ui.InputEvent) bool { return true })
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	card.Padding(tabPreviewMatInset).Children(func() {
		innerW := max(at.W-2*(tabPreviewMatHairline+tabPreviewMatInset), 0)
		innerH := max(at.H-2*(tabPreviewMatHairline+tabPreviewMatInset), 0)
		inner := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(tabPreviewPageRadius), s.Background(theme.Paper(dark)), s.Overflow(s.Clip))
		inner.Children(func() {
			if innerW <= 0 || innerH <= 0 {
				return
			}
			caption := picture.caption()
			band := float32(0)
			if caption != "" {
				band = tabPreviewCaptionBand
			}
			viewH := max(innerH-band, 0)
			if bitmap := picture.bitmap(); bitmap != nil {
				bw, bh := ui.ImageSize(bitmap)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if bw > 0 && bh > 0 {
					fit := min((innerW-2*tabPreviewPicturePad)/bw, (viewH-2*tabPreviewPicturePad)/bh)
					fit = max(fit, 0)
					// TODO(mygo 1.0): .Width(innerW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Height(viewH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Key("tab-preview-picture").Style(s.Position(s.Absolute), s.Width(innerW), s.Height(viewH)).
						Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								// TODO(mygo 1.0): .Size(bw * fit) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Image(bitmap).Key("tab-preview-image").Style(s.Width(bw*fit), s.Height(bh*fit))
							})
						})
				}
			}
			if caption != "" {
				// TODO(mygo 1.0): .Top(viewH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Width(innerW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key("tab-preview-caption").Style(s.Position(s.Absolute), s.Top(viewH), s.Width(innerW), s.Height(band), s.Padding(0, 8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(caption).Style(s.FontSize(10.5), s.FontWeight(500), s.TextColor(theme.TextMuted(dark)), s.SingleLine(true), s.Ellipsis("…"))
				})
			}
		})
	})
}
