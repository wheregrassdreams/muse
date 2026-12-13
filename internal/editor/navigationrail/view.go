// Package navigationrail renders a detached heading-navigation frame and
// owns its transient pointer and animation state. Source lookup and heading
// jumps remain in the editor host and are supplied as typed callbacks.
package navigationrail

import (
	"image/color"
	"math"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/zlayers"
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
	Anim     bool
	Panel    panelState
	// rail is the last element drawn for the column: a delayed repaint (the
	// panel's dwell or grace) paints it without rebuilding the view.
	rail ui.Element
}

func newState() state { return state{Hover: -1, Active: -1} }

// paintRail repaints the column without rebuilding it: the host's frame loop
// advances the springs, and a deadline only asks for the next paint.
func (s *state) paintRail() {
	if s != nil {
		s.rail.Repaint()
	}
}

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
func (s *state) Draw(bounds ui.Rect, frame Frame, panel Panel, preview func(int) Preview, jump func(uint64, int)) {
	ctx := ui.Current()
	if s == nil || ctx == nil {
		return
	}
	if !frame.Visible || len(frame.Items) < 2 {
		s.Hover, s.Active = -1, -1
		s.Rect = ui.Rect{}
		s.Ys, s.Ticks = nil, nil
		s.Panel = panelState{}
		return
	}
	if s.Revision != frame.Revision {
		s.Hover = -1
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
	// The rail belongs to the page, not to the window: it is built in the
	// page's own clip box at the rail rung, above the page's scroll edge and
	// under the page's floating header. Drawing it in the window's overlay
	// (as it did before) put the whole column above every page surface,
	// including the header and the card's clip its shadow must respect.
	zlayers.Build(zlayers.PageRail, func() {
		// TODO(mygo 1.0): .Left(strip.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(strip.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Width(strip.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(strip.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// A drag crossing the rail is not a hover: the card would light a
		// heading the hand is not pointing at. v1 sends unpressed moves to
		// OnPointerMove and press moves to what was pressed, so a drag never
		// enters here and the old HoverSuppressed guard is not needed.
		// The rail's surface is the teeth's band, not the column behind them.
		var rail ui.Element
		rail = ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(strip.X), mygostyle.Top(strip.Y), mygostyle.Width(strip.W), mygostyle.Height(strip.H), mygostyle.Cursor(mygostyle.CursorPointer)).Label(i18n.EditorHeadingNavigation()).
			OnPointerMove(func(x, y float32) {
				hover := -1
				if InTrigger(s.Ys, y) {
					hover = TriggerIndex(s.Ys, y)
				}
				if hover == s.Hover {
					return
				}
				s.Hover = hover
				// The ticks advance in Draw: a hover asks the rail to paint
				// again, and the host's frame loop carries the springs.
				rail.Repaint()
			}).OnHover(func(in bool) {
			if !in && s.Hover != -1 {
				s.Hover = -1
				rail.Repaint()
			}
		}).OnClick(func() {
			// While the panel is open it owns every press in its own box;
			// this is only for the moment before it appears.
			if s.Panel.On || s.Hover < 0 || s.Hover >= len(frame.Items) || jump == nil {
				return
			}
			jump(frame.Revision, frame.Items[s.Hover].Offset)
		}).
			Draw(func(p *ui.Painter, r ui.Rect) {
				drawTicks(p, r, s.Ys, s.Pitch, s.Ticks)
			})
		railHover := s.Hover >= 0
		s.rail = rail
		s.advancePanel(frame, panel, now, still, railHover)
		// The panel is the rail's only hover surface: the old single-heading
		// card is retired (see DrawPreview), so nothing is painted here until
		// the surface itself is drawn below.
		if s.Panel.draws(now) {
			s.drawPanel(bounds, frame, panel, jump, now)
		}
	})
	// Ask for the earliest frame anyone is waiting on: a display frame while
	// the panel's springs or the ticks move, or the panel's dwell or grace
	// deadline.
	wait, moving := s.panelWait(now)
	motion.Frame(moving)
	if wait > 0 {
		// The dwell or grace deadline paints the rail again when it lands;
		// the springs themselves ask for frames through motion.Frame.
		ctx.After(wait, func() { s.paintRail() })
	}
}

// RailSnapshot exposes a detached view of the current rail presentation for host
// diagnostics and interaction tests. Mutable animation state remains private.
type RailSnapshot struct {
	Hover, Active int
	Rect          ui.Rect
	Ys            []float32
	Pitch         float32
	// PanelOn is whether the list panel is open or closing, PanelOpen how far
	// its spring has carried it (0 closed, 1 open), PanelRect its full box,
	// PanelBox the box as it is drawn on this frame, PanelVeil the content's
	// opacity, and PanelScroll the list's offset, so a test can watch the
	// surface and the row it opened on.
	PanelOn     bool
	PanelOpen   float32
	PanelRect   ui.Rect
	PanelBox    ui.Rect
	PanelVeil   float32
	PanelScroll float32
	// Wash is the floating selection rectangle in the list's content space and
	// PanelHoverRow the row under the pointer, so a test can watch the mark
	// travel and settle on the active row.
	Wash          ui.Rect
	PanelHoverRow int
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

func (h *Handle) Draw(bounds ui.Rect, frame Frame, panel Panel, preview func(int) Preview, jump func(uint64, int)) {
	if h != nil && h.state != nil {
		h.state.Draw(bounds, frame, panel, preview, jump)
	}
}

func (h *Handle) Snapshot() RailSnapshot {
	if h == nil || h.state == nil {
		return RailSnapshot{Hover: -1, Active: -1}
	}
	panel := &h.state.Panel
	scroll := float32(0)
	if panel.Scroll != nil {
		scroll = panel.Scroll.Y()
	}
	return RailSnapshot{
		Hover: h.state.Hover, Active: h.state.Active, Rect: h.state.Rect,
		Ys: append([]float32(nil), h.state.Ys...), Pitch: h.state.Pitch,
		PanelOn: panel.On, PanelOpen: panel.ease(),
		PanelRect: panel.Rect, PanelBox: panel.Box, PanelVeil: panel.Veil,
		PanelScroll: scroll,
		Wash:        panel.Wash.Value, PanelHoverRow: panel.HoverRow,
	}
}

// tickStyle is one tooth's resting or hovered target: its geometry and the
// resolved ink it will spring toward.
type tickStyle struct {
	Length, Height float32
	Ink            mygostyle.Color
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
func inkFor(value color.RGBA, token float32) mygostyle.Color {
	return toUI(value).Alpha(token)
}

func toUI(value color.RGBA) mygostyle.Color {
	// TODO(mygo 1.0): style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex
	return mygostyle.Color{R: value.R, G: value.G, B: value.B, A: value.A}
}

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

func newInkMotion(c mygostyle.Color, now time.Time) inkMotion {
	return inkMotion{
		r: motion.Spring{Value: float32(c.R), Target: float32(c.R), At: now},
		g: motion.Spring{Value: float32(c.G), Target: float32(c.G), At: now},
		b: motion.Spring{Value: float32(c.B), Target: float32(c.B), At: now},
		a: motion.Spring{Value: float32(c.A), Target: float32(c.A), At: now},
	}
}

func (m *inkMotion) snap(c mygostyle.Color, now time.Time) {
	m.r.Value, m.r.Velocity, m.r.At, m.r.Target = float32(c.R), 0, now, float32(c.R)
	m.g.Value, m.g.Velocity, m.g.At, m.g.Target = float32(c.G), 0, now, float32(c.G)
	m.b.Value, m.b.Velocity, m.b.At, m.b.Target = float32(c.B), 0, now, float32(c.B)
	m.a.Value, m.a.Velocity, m.a.At, m.a.Target = float32(c.A), 0, now, float32(c.A)
}

func (m *inkMotion) advance(c mygostyle.Color, now time.Time) {
	m.r.Target, m.g.Target, m.b.Target, m.a.Target = float32(c.R), float32(c.G), float32(c.B), float32(c.A)
	m.r.Advance(now)
	m.g.Advance(now)
	m.b.Advance(now)
	m.a.Advance(now)
}

func (m *inkMotion) landed() bool {
	return m.r.Landed() && m.g.Landed() && m.b.Landed() && m.a.Landed()
}

func (m *inkMotion) color() mygostyle.Color {
	// TODO(mygo 1.0): style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex
	return mygostyle.Color{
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

// TriggerPad is how near a tooth's ink the pointer may rest and still count as
// aiming at the rail. The column is tall and empty above and below the comb:
// without this the whole page-edge band opened the panel.
const TriggerPad = float32(4)

// InTrigger reports whether y is in the teeth's band: the marks plus
// TriggerPad above the first and below the last. It is the rail's pointer
// surface, not its column.
func InTrigger(ys []float32, y float32) bool {
	if len(ys) == 0 {
		return false
	}
	top := ys[0] - TickHeight/2 - TriggerPad
	bottom := ys[len(ys)-1] + TickHeight/2 + TriggerPad
	return y >= top && y <= bottom
}

// TriggerIndex is the tooth the pointer would pick at y: the nearest one, while
// y is inside the teeth's band, and nothing outside it.
func TriggerIndex(ys []float32, y float32) int {
	if !InTrigger(ys, y) {
		return -1
	}
	best := 0
	for i := range ys {
		if abs32(ys[i]-y) < abs32(ys[best]-y) {
			best = i
		}
	}
	return best
}

// toothAt maps a window point to a tooth in the rail's strip, using the same
// band the pointer trigger uses.
func toothAt(strip ui.Rect, ys []float32, x, y float32) (int, bool) {
	if strip.W <= 0 || !strip.Contains(ui.Point{X: x, Y: y}) {
		return 0, false
	}
	i := TriggerIndex(ys, y-strip.Y)
	if i < 0 || i >= len(ys) {
		return 0, false
	}
	return i, true
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// IndexAt gives every heading a full pitch-tall row even though the mark is
// two DIP: the pointer may arrive anywhere on the tooth's rung, not only on
// the ink. The small end padding lets the first and last row be caught from
// just outside the strip. It is the row's index without the band test, which
// TriggerIndex applies on top.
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
	right := strip.X + strip.W
	left := max(right-min(CardWidth, bounds.W-16), bounds.X+4)
	top := min(max(center-CardHeight/2, bounds.Y+6), max(bounds.Y+bounds.H-6-CardHeight, bounds.Y+6))
	return ui.Rect{X: left, Y: top, W: right - left, H: CardHeight}
}

// DrawPreview is retired. The rail's hover surface is now the list panel
// (panel.go): one surface, one anchor, one active heading. The card remains
// here, with PreviewCardRect, because its geometry is the panel's seed and the
// user asked for the code to be kept for reference — do not re-wire it beside
// the panel: two hover surfaces opened by the same pointer was the defect.
//
// Its right edge sat on the rail column's right edge (the panel's anchor too),
// so this is the one place to read what the card used to be.
func DrawPreview(bounds, strip ui.Rect, center float32, index int, preview func(int) Preview, opacity float32) {
	ctx := ui.Current()
	if preview == nil {
		return
	}
	item := preview(index)
	if item.Title == "" {
		return
	}
	theme := ctx.Theme()
	cardRect := PreviewCardRect(bounds, strip, center)
	shade := mygostyle.RGBA(0, 0, 0, 0.12)
	if theme.Dark {
		shade = mygostyle.RGBA(0, 0, 0, 0.4)
	}
	// The card is the page's own surface lifted a step, not a panel: the same
	// hairline-and-lift the rest of the app uses, so it reads as belonging to
	// the rail rather than as a dialog that happens to be near it.
	// TODO(mygo 1.0): .Left(cardRect.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(cardRect.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(cardRect.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(cardRect.X), mygostyle.Top(cardRect.Y), mygostyle.Width(cardRect.W), mygostyle.Radius(CardRadius), mygostyle.Opacity(opacity), mygostyle.Padding(10, 14), mygostyle.Background(appearance.Paper(theme.Dark)), mygostyle.BorderWidth(1), mygostyle.BorderColor(appearance.PaperBorder(theme.Dark)), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -2, Color: shade})).
		// The card covers the teeth, but the pointer must still reach them:
		// it is a read-out of the rail, not a surface that takes the hand.
		HitTest(func(x, y float32, r ui.Rect) bool { return false })
	card.Children(func() {
		ui.Column().Style(mygostyle.GapY(2)).Children(func() {
			ui.Text(i18n.EditorHeadingLevelLabel(item.Level, item.Title)).Style(mygostyle.FontSize(CardTitleSize), mygostyle.FontWeight(600), mygostyle.TextColor(mygostyle.Palette.
				Text), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if item.Excerpt != "" {
				ui.Text(item.Excerpt).Style(mygostyle.FontSize(CardExcerptSize), mygostyle.TextColor(mygostyle.Palette.TextMuted), mygostyle.MaxLines(2))
			}
		})
	})
}
