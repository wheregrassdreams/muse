// The tab hover card is a tab's page in a dark mat, opened by a rest, kept
// through a leave grace, and travelled between pills as one card.
//
// The component owns the card's whole lifecycle — dwell, grace, mute, motion,
// placement and page snapshots — for one window. It reads no App, no workspace
// and no strip: the host maps its strip's hover into Hover, supplies the page
// and picture through Ports, and keeps one Controller per window.
package tabs

import (
	"math"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
)

// Ports are the host capabilities the card cannot own itself. None is
// required: a missing port draws the card's placeholder instead of content.
type Ports struct {
	// LiveSource resolves the page a tab's own pane is showing, unsaved edits
	// included: its revision, scroll and column, and how to paint it. Called
	// on every build while that tab is under the pointer, so it must be cheap
	// — read the pane, do not lay it out.
	LiveSource func(tabID string) (Source, bool)
	// OpenSource resolves a page whose pane was never built (or is gone): the
	// host reads the file and builds the same page a pane would. It is called
	// only when no live page answers, and may be called on every build of a
	// hover; a host caches by the file's stat and returns the same Source while
	// nothing changed.
	OpenSource func(path string) (Source, bool)
	// LoadPicture decodes an image tab's picture at the card's width in DIPs.
	// A picture still decoding returns Loading true with no bitmap; the card
	// asks for another build shortly.
	LoadPicture func(path string, width float32) Picture
}

// PeekOptions configure one window's card.
type PeekOptions struct {
	Ports Ports
	// Now is the clock the dwell and the leave grace read. Nil reads the
	// window's clock, as a frame's own clock does in production; a test gives
	// the controller and the tester's clock the same base and advances both
	// together.
	Now func() time.Time
}

// PeekController is one window's hover card: its lifecycle, its page snapshots and
// its motion. It is safe to keep as a zero-value field in a window's state and
// to construct outside a frame; Render must be called once while the window's
// view is current.
type PeekController struct {
	opts PeekOptions

	hoverValue Hover
	// hoverSig carries the hover to the build. It is made in Render, where a
	// window is current: the constructor may run before any window exists.
	hoverSig *ui.Signal[Hover]
	// hoverFn, when set, is a live hover source the build follows: a host
	// binds its strip's hover signal here so pointer movement rebuilds the
	// card without the host writing another signal inside an effect.
	hoverFn func() Hover
	// tick asks for one build: every lifecycle deadline and every explicit
	// Refresh bumps it.
	tick *ui.Signal[uint64]
	// timer cancels the one lifecycle timer this build armed, so a rebuild
	// re-arms one wait instead of stacking another.
	timer func()

	state   state
	samples samples
	sample  MainSample
	source  Source
	picture Picture
	motion  *cardMotion

	disabled bool
}

// NewPeekController makes one window's card. It touches no UI: Render installs the
// retained card, so the constructor is safe before a window exists.
func NewPeekController(opts PeekOptions) *PeekController {
	return &PeekController{opts: opts}
}

// SetHover hands the card the pill the strip reports. The host maps its own
// hover into Hover; the card owns no pointer state. It may be called on every
// strip update: an unchanged hover is dropped by the signal, so no build runs.
// It detaches a source bound with BindHover, so the last wiring wins.
func (c *PeekController) SetHover(hover Hover) {
	if c == nil {
		return
	}
	c.hoverValue = hover
	c.hoverFn = nil
	if c.hoverSig != nil {
		c.hoverSig.Set(hover)
	}
}

// BindHover makes the card follow a live hover source. The function runs in
// the card's build, so a signal it reads rebuilds the card when the strip's
// hover changes. It is the host's normal wiring; SetHover remains for a host
// that pushes a value, and for tests.
func (c *PeekController) BindHover(source func() Hover) {
	if c == nil {
		return
	}
	c.hoverFn = source
	c.bump()
}

// Hovered reports the hover the card last received.
func (c *PeekController) Hovered() Hover {
	if c == nil {
		return Hover{}
	}
	return c.hoverValue
}

// SetEnabled selects the hover channel: the card when true, the pill's tooltip
// when false. A card open when the setting flips closes on the next build.
func (c *PeekController) SetEnabled(enabled bool) {
	if c == nil || c.disabled == !enabled {
		return
	}
	c.disabled = !enabled
	c.bump()
}

// Enabled reports whether the card is the hover channel.
func (c *PeekController) Enabled() bool { return c != nil && !c.disabled }

// Mute suppresses the card for the visit that begins with a click on tabID.
// The host calls it when a pill is activated by the pointer.
func (c *PeekController) Mute(tabID string) {
	if c == nil {
		return
	}
	c.state.mute(tabID, c.clock())
	c.bump()
}

// Refresh asks for one build, for a host whose page changed between hovers: the
// card follows an unsaved edit without polling for one.
func (c *PeekController) Refresh() {
	if c != nil {
		c.bump()
	}
}

// Showing reports whether a card is on screen, including its leave grace and
// fade. The strip hides pill tooltips while it is.
func (c *PeekController) Showing() bool {
	return c != nil && (c.state.phase == phaseShown || c.state.phase == phaseClosing)
}

// Card is the card's current view model, read without a frame. It is for the
// host's diagnostics and tests; Render makes the card from the same values.
func (c *PeekController) Card() PeekViewModel {
	if c == nil || c.motion == nil || !c.Showing() {
		return PeekViewModel{}
	}
	return c.viewModel(false)
}

// Snapshot is the card's current page sample. A copy: the controller keeps
// ownership of the canvas and the pending capture.
func (c *PeekController) Snapshot() MainSample {
	if c == nil {
		return MainSample{}
	}
	return c.sample
}

// Picture is the card's current picture content.
func (c *PeekController) Picture() Picture {
	if c == nil {
		return Picture{}
	}
	return c.picture
}

// SnapshotCount is the number of page canvases this window's cache holds.
func (c *PeekController) SnapshotCount() int {
	if c == nil {
		return 0
	}
	return c.samples.len()
}

// SnapshotBytes is the pixels this window's cache holds.
func (c *PeekController) SnapshotBytes() int {
	if c == nil {
		return 0
	}
	return c.samples.bytes()
}

// snapshotBuilds counts the page frames painted into a card across every
// window. It is the snapshot path's one observable: a test holds it against
// the number of hovers and proves a cache hit did not paint the page again.
var snapshotBuilds atomic.Int64

// SnapshotBuilds is the number of page frames painted into cards so far.
func SnapshotBuilds() int { return int(snapshotBuilds.Load()) }

// Render installs the card for this window. It must run once while the
// window's view is current: the card rebuilds from its own tick and hover
// signals, and its motion follows the window's frames.
func (c *PeekController) Render() {
	if c == nil {
		return
	}
	c.ensure()
	ui.Dynamic(func() {
		c.tick.Get()
		c.build()
	})
}

// ensure makes the signals and animated values, once, while a window is
// current.
func (c *PeekController) ensure() {
	if c.hoverSig == nil {
		c.hoverSig = ui.NewSignalFunc(c.hoverValue, func(a, b Hover) bool { return a == b })
	}
	if c.tick == nil {
		c.tick = ui.NewSignal(uint64(0))
	}
	if c.motion == nil {
		c.motion = newCardMotion()
	}
}

// build is one frame of the card: advance the lifecycle, follow the page,
// arm the one deadline, and draw what the lifecycle says to draw.
func (c *PeekController) build() {
	ctx := ui.Current()
	if ctx == nil || c.hoverSig == nil || c.motion == nil {
		return
	}
	now := c.clock()
	if c.disabled {
		// The tooltip is the channel now: no dwell, no timers, and a card that
		// was open when the setting flipped closes on this build.
		if c.state.phase != phaseIdle {
			c.state.clear()
		}
		c.motion.reset()
		c.cancelTimer()
		return
	}

	hover := c.hover()
	c.hoverValue = hover
	windowW := ctx.Size().Get().Width
	ch := c.state.advance(now, hover, windowW)
	c.applyMotion(ch)

	if ch.Entered {
		// A tab the pointer visited before brings its page canvas back: the
		// card is drawn from it at once, and the refresh below only asks for a
		// capture if the page, its place or the card changed.
		c.sample = c.samples.get(c.state.tabID)
		c.picture = Picture{}
		c.source = Source{}
	}

	var due time.Time
	if ch.Showing {
		dark := ctx.Theme().Dark
		innerW, innerH := InnerSize(c.state.target.W)
		if c.state.image {
			c.sample = MainSample{}
			c.state.scroll = 0
			c.refreshPicture(c.state.target.W)
			if c.picture.Loading && c.picture.Bitmap == nil {
				// The picture decodes off the frame's thread: keep asking for
				// the build that shows its first frame, as the page's own
				// images do.
				due = now.Add(16 * time.Millisecond)
			}
		} else {
			c.picture = Picture{}
			if source, ok := c.resolveSource(c.state.tabID, c.state.path); ok {
				c.source = source
				c.state.scroll = max(source.Scroll, 0)
				key := sampleKey{
					tabID: c.state.tabID, path: c.state.path, revision: source.Revision,
					scroll: c.state.scroll, width: innerW, height: innerH,
					column: source.Column, dark: dark, font: ctx.Theme().Font,
				}
				if c.sample.Canvas == nil || !c.sample.match(key) {
					// Keep the previous canvas on screen while the new key waits
					// for the card's paint; the capture replaces its pixels in
					// place.
					c.sample.pending = &key
				}
			}
		}
		c.renderCard(dark)
	}

	if ch.Due.IsZero() || !due.IsZero() && due.Before(ch.Due) {
		ch.Due = due
	}
	c.arm(ch.Due, now)
}

// hover reads this build's hover: the host's live source if bound, else the
// value SetHover pushed.
func (c *PeekController) hover() Hover {
	if c.hoverFn != nil {
		return c.hoverFn()
	}
	return c.hoverSig.Get()
}

// applyMotion moves the card's animated values for what the lifecycle did.
func (c *PeekController) applyMotion(ch change) {
	m := c.motion
	if ch.Opened {
		// Open at the pill's place and at rest: the scale and fade bring the
		// card in, and only a later target change has to travel.
		m.open(c.state.target)
	}
	if ch.Moved {
		m.move(c.state.target)
	}
	if ch.Fade {
		m.fade()
	}
	if ch.Returned {
		m.restore()
	}
	if ch.Dismissed {
		m.reset()
	}
}

// resolveSource follows the tab's page: the live pane's buffer first, and the
// file below only for a tab whose pane was never built.
func (c *PeekController) resolveSource(tabID, path string) (Source, bool) {
	if c.opts.Ports.LiveSource != nil {
		if source, ok := c.opts.Ports.LiveSource(tabID); ok && source.Draw != nil {
			return source, true
		}
	}
	if c.opts.Ports.OpenSource != nil {
		return c.opts.Ports.OpenSource(path)
	}
	return Source{}, false
}

// refreshPicture starts one decode per hovered picture and reuses it while the
// pointer stays. The port decodes at the card's width, the same policy the
// page's pictures use.
func (c *PeekController) refreshPicture(width float32) {
	path := c.state.path
	if c.picture.Path == path && (c.picture.Bitmap != nil || !c.picture.Loading) {
		return
	}
	if c.opts.Ports.LoadPicture == nil {
		c.picture = Picture{Path: path}
		return
	}
	picture := c.opts.Ports.LoadPicture(path, width)
	picture.Path = path
	c.picture = picture
}

// renderCard draws the card from this build's state. The card is inert: the
// mat swallows the pointer and the wheel, and the page inside ignores input.
func (c *PeekController) renderCard(dark bool) {
	RenderPeek(c.viewModel(dark))
}

// viewModel projects the card for Render.
func (c *PeekController) viewModel(dark bool) PeekViewModel {
	m := c.motion
	return PeekViewModel{
		Visible: c.Showing(),
		TabID:   c.state.tabID,
		Path:    c.state.path,
		Title:   c.state.title,
		Dark:    dark,
		At: ui.Rect{
			X: m.x.Peek(), Y: m.y.Peek(),
			W: c.state.target.W, H: c.state.target.H,
		},
		Scale:   m.scale.Peek(),
		Alpha:   m.alpha.Peek(),
		Pose:    &ui.AnimatedPose{X: m.x, Y: m.y, Scale: m.scale},
		Opacity: m.alpha,
		Sample:  &c.sample,
		Picture: c.picture,
		Capture: c.capture,
	}
}

// capture paints the page's pending frame into the card's canvas. It runs
// inside the card's draw callback, on the UI thread, only when a key changed;
// a hit costs one bitmap draw and never touches the page.
func (c *PeekController) capture(p *ui.Painter) {
	s := &c.sample
	// The painter's scale includes the card's own entrance transform. The
	// snapshot's pixels belong to the display's density, not to the 96 % the
	// card is passing through, or every entrance frame would recapture.
	scale := p.Scale()
	if c.motion != nil {
		if cardScale := c.motion.scale.Peek(); cardScale > 0 {
			scale /= cardScale
		}
	}
	if scale <= 0 {
		scale = 1
	}
	// The two transforms are sampled a frame apart at worst, so their ratio
	// carries a little noise. Display densities are eighths (1, 1.25, 1.5,
	// 2, 3), so snap to that grid: an entrance frame must not recapture.
	scale = float32(math.Round(float64(scale)*8)) / 8
	if s.pending == nil && s.Canvas != nil && s.Scale != scale {
		// The display scale belongs with the pixels: moving the window to
		// another screen recaptures rather than stretching the old bitmap.
		stale := s.key()
		s.pending = &stale
	}
	key := s.pending
	if key == nil {
		return
	}
	cw := int(key.width*scale + 0.5)
	ch := int(key.height*scale + 0.5)
	if cw <= 0 || ch <= 0 {
		s.pending = nil
		return
	}
	if s.Canvas == nil || canvasSize(s.Canvas) != [2]int{cw, ch} {
		s.Canvas = ui.NewCanvas(cw, ch)
	}

	start := time.Now()
	drawn := false
	if c.source.Draw != nil {
		drawn = c.source.Draw(p, p.Theme(), key.scroll, key.column, s.Canvas)
	}
	s.LastCapture = time.Since(start)
	if !drawn {
		// Keep the pending key: a pane that appears on a later frame (the tab
		// is activated) gets its capture then. A canvas that already holds a
		// previous frame stays on screen.
		return
	}
	s.TabID, s.Path, s.Revision = key.tabID, key.path, key.revision
	s.Scroll, s.Width, s.Height = key.scroll, key.width, key.height
	s.Column, s.Dark, s.Font = key.column, key.dark, key.font
	s.Scale = scale
	s.MainW = key.column
	s.pending = nil
	s.Captures++
	snapshotBuilds.Add(1)
	// The capture becomes the tab's cache entry: the card keeps showing this
	// canvas, and coming back to the tab finds it instead of the page.
	c.samples.put(*s)
}

// arm re-arms the one lifecycle timer for due. It is an exact deadline, never
// a frame poll: the dwell, the grace and the fade all wake exactly when they
// are due.
func (c *PeekController) arm(due, now time.Time) {
	c.cancelTimer()
	if due.IsZero() {
		return
	}
	wait := due.Sub(now)
	if wait < 0 {
		wait = 0
	}
	ctx := ui.Current()
	if ctx == nil {
		return
	}
	c.timer = ctx.After(wait, func() {
		c.timer = nil
		c.bump()
	})
}

// cancelTimer drops the pending lifecycle timer, if any.
func (c *PeekController) cancelTimer() {
	if c.timer != nil {
		c.timer()
		c.timer = nil
	}
}

// bump asks for one build.
func (c *PeekController) bump() {
	if c != nil && c.tick != nil {
		c.tick.Update(func(n uint64) uint64 { return n + 1 })
	}
}

// clock is the controller's clock: the host's, or the window's, or the wall
// clock outside a frame.
func (c *PeekController) clock() time.Time {
	if c != nil && c.opts.Now != nil {
		return c.opts.Now()
	}
	return windowNow()
}

// windowNow is the current window's clock, or the wall clock when there is no
// window (a bare unit test of the state machine).
func windowNow() time.Time {
	if ctx := currentWindow(); ctx != nil {
		return ctx.Now()
	}
	return time.Now()
}

// currentWindow is ui.Current with a nil contract: outside a window it reports
// nil rather than panicking, so the state machine can be tested alone.
func currentWindow() (ctx *ui.Context) {
	defer func() {
		if recover() != nil {
			ctx = nil
		}
	}()
	return ui.Current()
}
