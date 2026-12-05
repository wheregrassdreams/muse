// Package navigationrail renders a detached heading-navigation frame and
// owns its transient pointer and animation state. Source lookup and heading
// jumps remain in the editor host and are supplied as typed callbacks.
package navigationrail

import (
	"image/color"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"muse/locales"
	"muse/nativeui/workbench/framework/motion"
	appearance "muse/theme"
)

type Item struct {
	Offset int
	Level  int
}

// ViewportSize is the available editor area used to decide whether the rail
// should be projected into a host frame.
type ViewportSize struct{ Width, Height float32 }

type Frame struct {
	Visible     bool
	Revision    uint64
	Active      int
	Items       []Item
	MarkerColor color.RGBA
	ActiveColor color.RGBA
	HoverColor  color.RGBA
}

type Preview struct {
	Title   string
	Excerpt string
	Level   int
}

// state belongs to one rendered editor surface. Its slices are reused across
// frames; it stores no source model or editor pointer.
type state struct {
	Hover    int
	Active   int
	Revision uint64
	Rect     ui.Rect
	Ys       []float32
	Pitch    float32
	Ticks    []tickMotion
	// Card is the preview card's centre: the house spring, because the card
	// follows the heading under the pointer and must keep its momentum when
	// the pointer crosses to the next one.
	Card   motion.Spring
	CardOn bool
	Anim   bool
	Panel  panelState
}

func newState() state { return state{Hover: -1, Active: -1} }

func (s *state) Reset() {
	if s == nil {
		return
	}
	*s = newState()
}

// ensureTicks keeps one spring bundle per heading. A row that appears with a
// new projection opens already settled: an entrance would read as the rail
// flashing, and the tick must never be seen coming from nothing.
func (s *state) ensureTicks(count int, frame Frame, now time.Time) {
	if len(s.Ticks) > count {
		s.Ticks = s.Ticks[:count]
	}
	for len(s.Ticks) < count {
		i := len(s.Ticks)
		s.Ticks = append(s.Ticks, newTickMotion(tickStyleFor(i == s.Active, false, frame), now))
	}
}

// Draw paints the rail and reports heading jumps through the supplied host
// action. Preview data is requested only for the currently hovered heading.
func (s *state) Draw(ctx *ui.Context, bounds ui.Rect, frame Frame, panel Panel, preview func(int) Preview, jump func(uint64, int)) {
	if s == nil || ctx == nil {
		return
	}
	if !frame.Visible || len(frame.Items) < 2 {
		s.Hover, s.Active = -1, -1
		s.Rect = ui.Rect{}
		s.Ys, s.Ticks = nil, nil
		s.Card, s.CardOn = motion.Spring{}, false
		s.Panel = panelState{}
		return
	}
	if s.Revision != frame.Revision {
		s.Hover = -1
		s.Card, s.CardOn = motion.Spring{}, false
		s.Revision = frame.Revision
	}
	s.Anim = false
	s.Active = frame.Active
	now := ctx.Now()
	still := ctx.Preferences().ReduceMotion
	avail := bounds.H - 2*Inset
	s.Ys = Positions(s.Ys, len(frame.Items), avail, &s.Pitch)
	s.ensureTicks(len(frame.Items), frame, now)
	for i := range s.Ticks {
		style := tickStyleFor(i == s.Active, i == s.Hover, frame)
		if s.Ticks[i].advance(style, now, still) {
			s.Anim = true
		}
	}
	strip := ui.Rect{X: bounds.X + bounds.W - Width - Inset, Y: bounds.Y + Inset, W: Width, H: avail}
	s.Rect = strip
	ui.Overlay(ctx, func() {
		rail := ui.Box(ctx).Absolute().Left(strip.X).Top(strip.Y).Width(strip.W).Height(strip.H).
			Label(locales.EditorHeadingNavigation()).Cursor(ui.CursorPointer).Draw(func(p *ui.Painter, r ui.Rect) {
			drawTicks(p, r, s.Ys, s.Pitch, s.Ticks)
		})
		_, pointerY, over := rail.PointerPosition()
		hover := -1
		// A drag crossing the rail is not a hover: the card would light a
		// heading the hand is not pointing at.
		railHover := over && !ctx.HoverSuppressed()
		if railHover {
			hover = IndexAt(s.Ys, s.Pitch, pointerY)
		}
		if hover != s.Hover {
			s.Hover = hover
			if hover < 0 {
				s.CardOn = false
			}
			ctx.Invalidate()
		}
		if s.Hover >= 0 && s.Hover < len(frame.Items) && rail.Clicked() && jump != nil {
			jump(frame.Revision, frame.Items[s.Hover].Offset)
		}
		s.advancePanel(frame, panel, now, still, railHover)
		// The card is the panel's seed: it holds the rail's read-out while the
		// hand rests, then fades under the surface growing out of it.
		ease := s.Panel.ease()
		if s.Hover >= 0 && s.Hover < len(s.Ys) {
			center := strip.Y + s.Ys[s.Hover]
			if !s.CardOn {
				// The first frame is a placement, not a travel: the card opens
				// on the heading the pointer found, then follows it.
				s.CardOn = true
				s.Card = motion.Spring{Value: center, Target: center, At: now}
			}
			// A new heading only moves the target, so crossing headings carries
			// the card's speed instead of restarting it from the old place.
			s.Card.Target = center
			s.Card.Advance(now)
			if !s.Card.Landed() {
				s.Anim = true
			}
			DrawPreview(ctx, bounds, strip, s.Card.Value, s.Hover, preview, 1-min(1, ease*2.5))
		}
		if s.Panel.draws() {
			s.drawPanel(ctx, bounds, frame, panel, jump)
		}
	})
	// Ask for the earliest frame anyone is waiting on: the panel's dwell or
	// grace deadline, the springs' cadence while they move, or the slow poll
	// that keeps the card under a still pointer.
	wait := s.panelWait(now)
	if s.Anim && (wait <= 0 || tickFrame < wait) {
		wait = tickFrame
	}
	if wait <= 0 && s.Hover >= 0 {
		wait = 80 * time.Millisecond
	}
	if wait > 0 {
		ctx.After(wait)
	}
}

// Snapshot exposes a detached view of the current rail presentation for host
// diagnostics and interaction tests. Mutable animation state remains private.
type Snapshot struct {
	Hover, Active int
	Rect          ui.Rect
	Ys            []float32
	Pitch         float32
	// CardY is the preview card's centre and CardVelocity how fast it is
	// moving, so a test can watch it follow a heading.
	CardY        float32
	CardVelocity float32
	// PanelOn is whether the list panel is open or closing, PanelOpen how far
	// its spring has carried it (0 closed, 1 open), PanelRect its box before
	// the opening clip, and PanelScroll the list's offset, so a test can watch
	// the surface and the row it opened on.
	PanelOn     bool
	PanelOpen   float32
	PanelRect   ui.Rect
	PanelScroll float32
}

// Handle keeps pointer, animation and geometry state private to this package.
type Handle struct{ state *state }

func NewHandle() *Handle {
	state := newState()
	return &Handle{state: &state}
}

func (h *Handle) Reset() {
	if h != nil && h.state != nil {
		h.state.Reset()
	}
}

func (h *Handle) Draw(ctx *ui.Context, bounds ui.Rect, frame Frame, panel Panel, preview func(int) Preview, jump func(uint64, int)) {
	if h != nil && h.state != nil {
		h.state.Draw(ctx, bounds, frame, panel, preview, jump)
	}
}

func (h *Handle) Snapshot() Snapshot {
	if h == nil || h.state == nil {
		return Snapshot{Hover: -1, Active: -1}
	}
	return Snapshot{
		Hover: h.state.Hover, Active: h.state.Active, Rect: h.state.Rect,
		Ys: append([]float32(nil), h.state.Ys...), Pitch: h.state.Pitch,
		CardY: h.state.Card.Value, CardVelocity: h.state.Card.Velocity,
		PanelOn: h.state.Panel.On, PanelOpen: h.state.Panel.ease(),
		PanelRect: h.state.Panel.Rect, PanelScroll: h.state.Panel.Scroll.Y,
	}
}

// tickStyle is one tooth's resting or hovered target: its geometry and the
// resolved ink it will spring toward.
type tickStyle struct {
	Length, Height float32
	Ink            ui.Color
}

// tickStyleFor maps the host's three colours through the package's ink tokens.
// The host names the ink; this function names how little of it may show.
func tickStyleFor(active, hovered bool, frame Frame) tickStyle {
	style := tickStyle{
		Length: TickLength, Height: TickHeight,
		Ink: inkFor(frame.MarkerColor, InactiveInk),
	}
	if active {
		style.Length += ActiveTickStretch
		style.Ink = inkFor(frame.ActiveColor, ActiveInk)
	}
	if hovered {
		style.Length += TickHoverLength
		style.Height += TickHoverHeight
		if active {
			style.Ink = inkFor(frame.ActiveColor, ActiveHoverInk)
		} else {
			style.Ink = inkFor(frame.HoverColor, HoverInk)
		}
	}
	return style
}

// inkFor applies one ink token to one host colour. The host's alpha is kept
// as the ceiling: tokens are fractions of the ink the host already made.
func inkFor(value color.RGBA, token float32) ui.Color {
	return toUI(value).Alpha(token)
}

func toUI(value color.RGBA) ui.Color { return ui.Color{R: value.R, G: value.G, B: value.B, A: value.A} }

// tickRect places one tooth. It is right-aligned and centred on its row, so a
// longer hovered or shorter active mark always grows toward the page, never
// into a neighbour. The pitch caps the height when a document has more
// headings than the column has room for: the comb tightens instead of
// overflowing.
func tickRect(strip ui.Rect, pitch, centerY, length, height float32) ui.Rect {
	if pitch <= 0 || strip.W <= 0 {
		return ui.Rect{}
	}
	length = min(max(length, 1), strip.W)
	height = min(height, pitch)
	if height <= 0 {
		return ui.Rect{}
	}
	return ui.Rect{
		X: strip.X + strip.W - length,
		Y: centerY - height/2,
		W: length,
		H: height,
	}
}

// drawTicks paints one tooth per row. Each mark has its own small springs;
// no tick's rect depends on another tick's state, so hovering one cannot move
// its neighbours.
func drawTicks(p *ui.Painter, r ui.Rect, ys []float32, pitch float32, ticks []tickMotion) {
	if p == nil || pitch <= 0 {
		return
	}
	n := min(len(ys), len(ticks))
	for i := 0; i < n; i++ {
		mark := tickRect(r, pitch, r.Y+ys[i], ticks[i].length.Value, ticks[i].height.Value)
		if mark.W <= 0 || mark.H <= 0 {
			continue
		}
		p.Fill(mark, ticks[i].ink.color(), mark.H/2)
	}
}

// tickMotion is one tooth's length, height and ink. They share the house
// spring, so the mark starts moving on the frame the pointer arrives and
// carries its velocity if the pointer crosses to another heading.
type tickMotion struct {
	length, height motion.Spring
	ink            inkMotion
}

func newTickMotion(style tickStyle, now time.Time) tickMotion {
	return tickMotion{
		length: motion.Spring{Value: style.Length, Target: style.Length, At: now},
		height: motion.Spring{Value: style.Height, Target: style.Height, At: now},
		ink:    newInkMotion(style.Ink, now),
	}
}

// advance moves the tooth toward style and reports whether any axis is still
// travelling. Reduced motion snaps instead, but always onto a non-zero ink:
// the mark can be quiet, never absent.
func (t *tickMotion) advance(style tickStyle, now time.Time, still bool) bool {
	t.length.Target = style.Length
	t.height.Target = style.Height
	if still {
		t.length.Value, t.length.Velocity, t.length.At = style.Length, 0, now
		t.height.Value, t.height.Velocity, t.height.At = style.Height, 0, now
		t.ink.snap(style.Ink, now)
		return false
	}
	t.length.Advance(now)
	t.height.Advance(now)
	t.ink.advance(style.Ink, now)
	return !t.length.Landed() || !t.height.Landed() || !t.ink.landed()
}

// inkMotion springs the four channels of the ink, not only its opacity.
// Hovering changes both the host colour (marker → muted, heading → heading)
// and the token fraction, and a channel-wise spring is what keeps the first
// hovered frame from jumping to the new grey before the fade has begun.
type inkMotion struct {
	r, g, b, a motion.Spring
}

func newInkMotion(c ui.Color, now time.Time) inkMotion {
	return inkMotion{
		r: motion.Spring{Value: float32(c.R), Target: float32(c.R), At: now},
		g: motion.Spring{Value: float32(c.G), Target: float32(c.G), At: now},
		b: motion.Spring{Value: float32(c.B), Target: float32(c.B), At: now},
		a: motion.Spring{Value: float32(c.A), Target: float32(c.A), At: now},
	}
}

func (m *inkMotion) snap(c ui.Color, now time.Time) {
	m.r.Value, m.r.Velocity, m.r.At, m.r.Target = float32(c.R), 0, now, float32(c.R)
	m.g.Value, m.g.Velocity, m.g.At, m.g.Target = float32(c.G), 0, now, float32(c.G)
	m.b.Value, m.b.Velocity, m.b.At, m.b.Target = float32(c.B), 0, now, float32(c.B)
	m.a.Value, m.a.Velocity, m.a.At, m.a.Target = float32(c.A), 0, now, float32(c.A)
}

func (m *inkMotion) advance(c ui.Color, now time.Time) {
	m.r.Target, m.g.Target, m.b.Target, m.a.Target = float32(c.R), float32(c.G), float32(c.B), float32(c.A)
	m.r.Advance(now)
	m.g.Advance(now)
	m.b.Advance(now)
	m.a.Advance(now)
}

func (m *inkMotion) landed() bool {
	return m.r.Landed() && m.g.Landed() && m.b.Landed() && m.a.Landed()
}

func (m *inkMotion) color() ui.Color {
	return ui.Color{
		R: channel(m.r.Value),
		G: channel(m.g.Value),
		B: channel(m.b.Value),
		A: alphaChannel(m.a.Value),
	}
}

func channel(v float32) uint8 {
	return uint8(max(float32(0), min(float32(255), float32(math.Round(float64(v))))))
}

// alphaChannel keeps a travelling ink visible even if a spring undershoots
// its byte target: the token floor is never zero, so neither is the paint.
func alphaChannel(v float32) uint8 {
	if a := channel(v); a > 0 {
		return a
	}
	return 1
}

func Positions(dst []float32, count int, height float32, pitch *float32) []float32 {
	dst = dst[:0]
	if count == 0 || height <= 0 {
		*pitch = 0
		return dst
	}
	*pitch = min(Pitch, height/float32(count))
	top := (height - *pitch*float32(count)) / 2
	for i := 0; i < count; i++ {
		dst = append(dst, top+(float32(i)+0.5)*(*pitch))
	}
	return dst
}

// IndexAt gives every heading a full pitch-tall row even though the mark is
// two DIP: the pointer may arrive anywhere on the tooth's rung, not only on
// the ink. The small end padding lets the first and last row be caught from
// just outside the strip.
func IndexAt(ys []float32, pitch, y float32) int {
	if len(ys) == 0 || pitch <= 0 {
		return -1
	}
	top := ys[0] - pitch/2
	if y < top-2 || y > top+pitch*float32(len(ys))+2 {
		return -1
	}
	return min(max(int((y-top)/pitch), 0), len(ys)-1)
}

// PreviewCardRect places the hover card. Its right edge is the rail column's
// right edge, so the card grows out of the trail and covers the teeth instead
// of floating in a gap beside them; it grows leftwards one card width toward
// the page, clamped to the window, and it is centred on the hovered tooth while
// staying inside the page's height.
func PreviewCardRect(bounds, strip ui.Rect, center float32) ui.Rect {
	const cardHeight = float32(66)
	right := strip.X + strip.W
	left := max(right-min(CardWidth, bounds.W-16), bounds.X+4)
	top := min(max(center-cardHeight/2, bounds.Y+6), max(bounds.Y+bounds.H-6-cardHeight, bounds.Y+6))
	return ui.Rect{X: left, Y: top, W: right - left, H: cardHeight}
}

func DrawPreview(ctx *ui.Context, bounds, strip ui.Rect, center float32, index int, preview func(int) Preview, opacity float32) {
	if preview == nil {
		return
	}
	item := preview(index)
	if item.Title == "" {
		return
	}
	theme := ctx.Theme()
	cardRect := PreviewCardRect(bounds, strip, center)
	shade := ui.RGBA(0, 0, 0, 0.12)
	if theme.Dark {
		shade = ui.RGBA(0, 0, 0, 0.4)
	}
	// The card is the page's own surface lifted a step, not a panel: the same
	// hairline-and-lift the rest of the app uses, so it reads as belonging to
	// the rail rather than as a dialog that happens to be near it.
	card := ui.Box(ctx).Absolute().Left(cardRect.X).Top(cardRect.Y).Width(cardRect.W).Radius(CardRadius).
		Opacity(opacity).
		Padding(10, 14).Background(appearance.Paper(theme.Dark)).
		Border(1, appearance.PaperBorder(theme.Dark)).
		Shadow(0, 8, 24, -2, shade).
		// The card covers the teeth, but the pointer must still reach them:
		// it is a read-out of the rail, not a surface that takes the hand.
		HitTest(func(x, y float32, r ui.Rect) bool { return false })
	card.Children(func() {
		ui.Column(ctx).GapY(2).Children(func() {
			ui.Text(ctx, locales.EditorHeadingLevelLabel(item.Level, item.Title)).FontSize(CardTitleSize).FontWeight(600).
				TextColor(theme.Text).SingleLine().Ellipsis("…")
			if item.Excerpt != "" {
				ui.Text(ctx, item.Excerpt).FontSize(CardExcerptSize).TextColor(theme.TextMuted).MaxLines(2)
			}
		})
	})
}
