// Package navigationrail renders a detached heading-navigation frame and
// owns its transient pointer and animation state. Source lookup and heading
// jumps remain in the editor host and are supplied as typed callbacks.
package navigationrail

import (
	"image/color"
	"math"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/editor/provider"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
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
	Panel    panelState
	bounds   ui.Rect
	frame    Frame
	panel    Panel
	preview  func(int) Preview
	jump     func(uint64, int)
	// wakeSig is the panel clock's alarm: its state is plain Go read while the
	// rail runs, so a pointer handler or a dwell timer that changes it bumps
	// this signal, and the panel Watch runs the clock again. The animated
	// values need none of this: they move themselves and the bindings that read
	// them follow.
	wakeSig *ui.Signal[uint64]
	// hoverSig and activeSig are the pointer's tooth and the frame's active
	// one as signals, so a hover heads the teeth and the wash without the host
	// building the rail again. They mirror Hover and Active for snapshots.
	hoverSig, activeSig *ui.Signal[int]
	// motionPending is a window-owned setup already asked for, and styles are
	// the plain targets the teeth fall back to for the frame before the
	// animated values exist.
	motionPending bool
	styles        []tickStyle
}

func newState() state {
	s := state{Hover: -1, Active: -1}
	s.ensureSignals()
	return s
}

// ensureSignals makes the signals the rail reads reactively: its own build
// requests, the pointer's tooth, the frame's active tooth. A signal carries no
// window, so a zero state may call this anywhere.
func (s *state) ensureSignals() {
	if s.wakeSig == nil {
		s.wakeSig = ui.NewSignal(uint64(0))
	}
	if s.hoverSig == nil {
		s.hoverSig = ui.NewSignal(-1)
	}
	if s.activeSig == nil {
		s.activeSig = ui.NewSignal(-1)
	}
	s.Panel.ensureSignals()
}

func (s *state) Reset() {
	if s == nil {
		return
	}
	*s = newState()
}

// wake asks for the panel clock to run again. The rail's state is plain Go
// read while the rail builds, so a handler or a dwell timer that changes it
// bumps the signal the rail watches; the next run reads the new state and
// heads the animated values with it.
func (s *state) wake() {
	if s == nil || s.wakeSig == nil {
		return
	}
	s.wakeSig.Set(s.wakeSig.Peek() + 1)
}

// ensureTicks keeps one animated bundle per heading. A row that appears with
// a new projection opens already settled: an entrance would read as the rail
// flashing, and the tick must never be seen coming from nothing. The values
// are made while the window is current and kept on the rail's state, so the
// same ones are headed and drawn on later builds.
func (s *state) ensureTicks(count int, frame Frame) {
	if len(s.Ticks) > count {
		s.Ticks = s.Ticks[:count]
	}
	active, hover := s.activeSig.Peek(), s.hoverSig.Peek()
	for len(s.Ticks) < count {
		i := len(s.Ticks)
		s.Ticks = append(s.Ticks, newTickMotion(tickStyleFor(i == active, i == hover, frame)))
	}
}

// Draw paints the rail and reports heading jumps through the supplied host
// action. Preview data is requested only for the currently hovered heading.
//
// The rail is built once per frame the host hands it. What changes between
// those frames — the pointer's tooth, the panel's clock, the values the window
// moves — is reactive: signals and the animated values' own bindings, not a
// rebuild. That keeps the rail's elements (and so the pointer's hover) where
// they are while the panel opens and closes over them.
func (s *state) Draw(bounds ui.Rect, frame Frame, panel Panel, preview func(int) Preview, jump func(uint64, int)) {
	ctx := ui.Current()
	if s == nil || ctx == nil {
		return
	}
	s.ensureSignals()
	if !frame.Visible || len(frame.Items) < 2 {
		s.Hover, s.Active = -1, -1
		s.Rect = ui.Rect{}
		s.Ys, s.Ticks, s.styles = nil, nil, nil
		s.Panel.reset()
		return
	}
	s.bounds, s.frame, s.panel, s.preview, s.jump = bounds, frame, panel, preview, jump
	s.Active = frame.Active
	s.activeSig.Set(frame.Active)
	s.Ys = Positions(s.Ys, len(frame.Items), bounds.H-2*Inset, &s.Pitch)
	// The animated values belong to the window, not to a build: a rail used in
	// an editor pane may be built again (a tab, a resize), and an Animated made
	// inside that build would stop with it. They are made from a timer, which
	// runs as a handler with the window current, and the rail runs again once
	// they are there. Until then the teeth draw their plain targets, which are
	// the values the springs seed with, so the first frame already looks right.
	s.requestMotion()
	s.build()
}

// motionReady reports whether every animated value the current frame needs
// exists, including one bundle per heading and the panel's.
func (s *state) motionReady() bool {
	if len(s.Ticks) != len(s.frame.Items) {
		return false
	}
	if s.panel.Titles != nil && s.Panel.Open == nil {
		return false
	}
	return true
}

// requestMotion asks for the animated values to be made, once: the timer runs
// as a handler, so they outlive the build that asked for them, and the wake it
// sends runs the rail with them in hand.
func (s *state) requestMotion() {
	if s.motionPending || s.motionReady() {
		return
	}
	ctx := ui.Current()
	if ctx == nil {
		return
	}
	s.motionPending = true
	ctx.After(0, func() {
		s.motionPending = false
		s.makeMotion()
		s.wake()
	})
}

// makeMotion makes the animated values of the current frame. It runs with the
// window current and outside any build.
func (s *state) makeMotion() {
	s.ensureTicks(len(s.frame.Items), s.frame)
	if s.panel.Titles != nil {
		s.Panel.ensureMotion()
	}
}

// panelKey is what the panel's clock follows: a new build request, the
// pointer's tooth, the pointer on the panel, and the frame's active heading.
// It is comparable, so a run that changes nothing wakes nothing.
type panelKey struct {
	wake       uint64
	hover      int
	panelHover bool
	active     int
}

// build draws the rail from the state the host and the reactive pieces left.
func (s *state) build() {
	ctx := ui.Current()
	frame, bounds, panel, jump := s.frame, s.bounds, s.panel, s.jump
	_ = s.preview
	avail := bounds.H - 2*Inset
	s.styles = s.styles[:0]
	for i := range frame.Items {
		// The style this build heads each tooth for, and the plain value it
		// draws with until the animated bundle exists. Reduced motion is the
		// animated value's own policy: a spring jumps to its target, and the
		// ink still lands on a visible fraction.
		style := tickStyleFor(i == s.Active, i == s.Hover, frame)
		s.styles = append(s.styles, style)
		if i < len(s.Ticks) {
			s.Ticks[i].target(style)
		}
	}
	strip := ui.Rect{X: bounds.X + bounds.W - Width - Inset, Y: bounds.Y + Inset, W: Width, H: avail}
	s.Rect = strip
	// The rail belongs to the page, not to the window: it is built in the
	// page's own clip box at the rail rung, above the page's scroll edge and
	// under the page's floating header. Drawing it in the window's overlay
	// (as it did before) put the whole column above every page surface,
	// including the header and the card's clip its shadow must respect.
	zlayers.Build(zlayers.MainRail, func() {
		// A drag crossing the rail is not a hover: the card would light a
		// heading the hand is not pointing at. v1 sends unpressed moves to
		// OnPointerMove and press moves to what was pressed, so a drag never
		// enters here and the old HoverSuppressed guard is not needed.
		// The rail's surface is the teeth's band, not the column behind them.
		rail := ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(strip.X), mygostyle.Top(strip.Y), mygostyle.Width(strip.W), mygostyle.Height(strip.H), mygostyle.Cursor(mygostyle.CursorPointer)).Label(panel.Text.EditorHeadingNavigation()).
			OnPointerMove(func(x, y float32) {
				hover := -1
				if InTrigger(s.Ys, y) {
					hover = TriggerIndex(s.Ys, y)
				}
				if hover == s.Hover {
					return
				}
				s.Hover = hover
				s.hoverSig.Set(hover)
			}).OnHover(func(in bool) {
			if !in && s.Hover != -1 {
				s.Hover = -1
				s.hoverSig.Set(-1)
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
				drawTicks(p, r, s.Ys, s.Pitch, s.Ticks, s.styles)
			})
		// The teeth are painted from their animated values, so an Effect reads
		// each one and repaints the rail while any of them travels. It is not
		// a rebuild: the comb is one drawing and the values are what move.
		if len(s.Ticks) > 0 {
			ui.Effect(func() {
				for i := range s.Ticks {
					s.Ticks[i].watch()
				}
				rail.Repaint()
			})
		}
		// A hover or a new active heading heads the teeth for a new style
		// without building the rail again.
		ui.Watch(func() [2]int {
			return [2]int{s.hoverSig.Get(), s.activeSig.Get()}
		}, func(key, _ [2]int) {
			for i := range s.Ticks {
				if i >= len(frame.Items) {
					break
				}
				s.Ticks[i].target(tickStyleFor(i == key[1], i == key[0], frame))
			}
		})
		// The panel's clock runs on the pointer's tooth, the pointer on the
		// panel, the frame's active heading and the dwell and grace timers.
		ui.Watch(func() panelKey {
			return panelKey{
				wake:       s.wakeSig.Get(),
				hover:      s.hoverSig.Get(),
				panelHover: s.Panel.hoverSigValue(),
				active:     s.activeSig.Get(),
			}
		}, func(key, _ panelKey) {
			s.advancePanel(frame, panel, ctx.Now())
		})
		// The surface is drawn while it is open or either of its values is
		// still carrying it: reading Settled here subscribes the run to the
		// rest, so the surface goes when the last value lands, not from a
		// polled clock.
		ui.Watch(s.Panel.drawable, func(draw, _ bool) {
			if !draw {
				s.Panel.reset()
			}
			s.Panel.setVisible(draw)
		})
		// The panel is the rail's only hover surface: the old single-heading
		// card is retired (see DrawPreview).
		ui.Show(s.Panel.visible, func() {
			s.drawPanel(bounds, frame, panel, jump)
		})
	})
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
		PanelRect: panel.Rect, PanelBox: panel.boxAt(openPeek(panel)), PanelVeil: panel.veil(),
		PanelScroll: scroll,
		Wash:        panel.wash(), PanelHoverRow: panel.HoverRow,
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
	// A style.Color literal has no set flag in 1.0 and is ignored by a style
	// attribute; RGBA keeps the host's alpha as the colour's.
	return mygostyle.RGBA(value.R, value.G, value.B, float32(value.A)/255)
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

// drawTicks paints one tooth per row. Each mark has its own animated values;
// no tick's rect depends on another tick's state, so hovering one cannot move
// its neighbours.
func drawTicks(p *ui.Painter, r ui.Rect, ys []float32, pitch float32, ticks []tickMotion, styles []tickStyle) {
	if p == nil || pitch <= 0 {
		return
	}
	n := min(len(ys), len(styles))
	for i := 0; i < n; i++ {
		style := styles[i]
		if i < len(ticks) && ticks[i].length != nil {
			style = ticks[i].shown()
		}
		mark := tickRect(r, pitch, r.Y+ys[i], style.Length, style.Height)
		if mark.W <= 0 || mark.H <= 0 {
			continue
		}
		var ink mygostyle.Color
		if i < len(ticks) && ticks[i].length != nil {
			ink = ticks[i].ink.color()
		} else {
			ink = style.Ink
		}
		p.Fill(mark, ink, mark.H/2)
	}
}

// tickMotion is one tooth's length, height and ink as animated values on the
// house spring, so the mark starts moving on the frame the pointer arrives and
// carries its velocity if the pointer crosses to another heading. The values
// are made while the view builds and kept on the rail's state; a build heads
// them, Draw reads them, and the rail's Effect repaints while they travel.
type tickMotion struct {
	length, height *ui.Animated
	ink            inkMotion
}

func newTickMotion(style tickStyle) tickMotion {
	return tickMotion{
		length: ui.NewAnimated(style.Length, motion.HouseSpring),
		height: ui.NewAnimated(style.Height, motion.HouseSpring),
		ink:    newInkMotion(style.Ink),
	}
}

// target heads the tooth for style. A target naming the style it already heads
// for is left alone, so a repaint retargets nothing.
func (t *tickMotion) target(style tickStyle) {
	t.length.Set(style.Length)
	t.height.Set(style.Height)
	t.ink.target(style.Ink)
}

// shown is the tooth as it is drawn this frame.
func (t *tickMotion) shown() tickStyle {
	return tickStyle{Length: t.length.Peek(), Height: t.height.Peek(), Ink: t.ink.color()}
}

// watch reads the animated values, subscribing the caller so it runs again on
// every frame they move: the rail's Effect uses it to repaint the comb.
func (t *tickMotion) watch() {
	t.length.Get()
	t.height.Get()
	t.ink.watch()
}

// inkMotion is the four channels of the ink, each on the house spring, not
// only the opacity. Hovering changes both the host colour (marker → muted,
// heading → heading) and the token fraction, and a channel-wise spring is what
// keeps the first hovered frame from jumping to the new grey before the fade
// has begun.
type inkMotion struct {
	r, g, b, a *ui.Animated
}

func newInkMotion(c mygostyle.Color) inkMotion {
	return inkMotion{
		r: ui.NewAnimated(float32(c.R), motion.HouseSpring),
		g: ui.NewAnimated(float32(c.G), motion.HouseSpring),
		b: ui.NewAnimated(float32(c.B), motion.HouseSpring),
		a: ui.NewAnimated(float32(c.A), motion.HouseSpring),
	}
}

func (m *inkMotion) target(c mygostyle.Color) {
	m.r.Set(float32(c.R))
	m.g.Set(float32(c.G))
	m.b.Set(float32(c.B))
	m.a.Set(float32(c.A))
}

func (m *inkMotion) watch() {
	m.r.Get()
	m.g.Get()
	m.b.Get()
	m.a.Get()
}

func (m *inkMotion) color() mygostyle.Color {
	// RGBA makes the set flag a literal cannot: a style.Color literal in 1.0
	// is ignored by the attribute it is given to.
	return mygostyle.RGBA(
		channel(m.r.Peek()),
		channel(m.g.Peek()),
		channel(m.b.Peek()),
		float32(alphaChannel(m.a.Peek()))/255,
	)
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
	DrawPreviewWith(bounds, strip, center, index, preview, opacity, provider.Theme{}, provider.Text{})
}

// DrawPreviewWith is DrawPreview using the host's Theme and Text providers.
func DrawPreviewWith(bounds, strip ui.Rect, center float32, index int, preview func(int) Preview, opacity float32, th provider.Theme, tx provider.Text) {
	ctx := ui.Current()
	if preview == nil {
		return
	}
	item := preview(index)
	if item.Title == "" {
		return
	}
	cardRect := PreviewCardRect(bounds, strip, center)
	shade := mygostyle.RGBA(0, 0, 0, 0.12)
	if ctx.Theme().Dark {
		shade = mygostyle.RGBA(0, 0, 0, 0.4)
	}
	// The card is the page's own surface lifted a step, not a panel: the same
	// hairline-and-lift the rest of the app uses, so it reads as belonging to
	// the rail rather than as a dialog that happens to be near it.
	// TODO(mygo 1.0): .Left(cardRect.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(cardRect.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(cardRect.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(cardRect.X), mygostyle.Top(cardRect.Y), mygostyle.Width(cardRect.W), mygostyle.Radius(CardRadius), mygostyle.Opacity(opacity), mygostyle.Padding(10, 14), mygostyle.Background(th.Paper(ctx.Theme().Dark)), mygostyle.BorderWidth(1), mygostyle.BorderColor(th.PaperBorder(ctx.Theme().Dark)), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -2, Color: shade})).
		// The card covers the teeth, but the pointer must still reach them:
		// it is a read-out of the rail, not a surface that takes the hand.
		HitTest(func(x, y float32, r ui.Rect) bool { return false })
	card.Children(func() {
		ui.Column().Style(mygostyle.GapY(2)).Children(func() {
			ui.Text(tx.EditorHeadingLevelLabel(item.Level, item.Title)).Style(mygostyle.FontSize(CardTitleSize), mygostyle.FontWeight(600), mygostyle.TextColor(mygostyle.Palette.
				Text), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if item.Excerpt != "" {
				ui.Text(item.Excerpt).Style(mygostyle.FontSize(CardExcerptSize), mygostyle.TextColor(mygostyle.Palette.TextMuted), mygostyle.MaxLines(2))
			}
		})
	})
}
