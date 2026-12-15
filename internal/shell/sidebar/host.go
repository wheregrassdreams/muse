// Package sidebar owns one window's sidebars: whether each side is open,
// the width it keeps for that open state, the animated width the frame draws
// (Reveal), the surface the leading sidebar shows, and the one divider drag
// machine both sides share.
//
// It is the LayoutModel for the panel (docs/mygo-v1-ui-architecture.md 20.6):
// the geometry comes from layout.Output, the frame's body is exactly the
// animated reveal, and the only state the application keeps is persistence.
// There is deliberately no second target/width pair anywhere else: a drag
// moves the host's own state and the column follows it through the animated
// binding, so a body can never be wider than the column that clips it.
//
// Values move with ui.Animated, never with manual timers: a retained view has
// to follow a reveal at paint time, without rebuilding the panel per frame.
// State changes (open, width, drag, a keyboard step) happen in handlers and
// effects, outside the view's build.
package sidebar

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/shell/contract"
	"github.com/wheregrassdreams/tarn/internal/shell/layout"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/grip"
)

// Side identifies one of the window's two sidebars. Leading is the left
// sidebar (files, outline, search, agent); Trailing is the right one.
type Side uint8

const (
	// Leading is the left-hand sidebar.
	Leading Side = iota + 1
	// Trailing is the right-hand sidebar.
	Trailing
)

func (s Side) String() string {
	if s == Trailing {
		return "trailing"
	}
	return "leading"
}

// Limits are one sidebar's constants. A zero field takes its documented
// default, so a caller only states the numbers it cares about.
//
// There is one floor (Min), one ceiling (Max), and one opening width
// (Default): the old panel had five floors, four defaults and two handles, and
// every one of them was a place for the width to disagree with itself.
type Limits struct {
	// Min and Max bound the open width, and the drag.
	Min, Max float32
	// FoldAt folds the open sidebar when a drag pulls its edge narrower than
	// this; OpenAt reopens a folded one when a reverse drag pushes past it, at
	// Min.
	FoldAt, OpenAt float32
	// Default is the width a new window opens at, and what a double click on
	// the divider resets to.
	Default float32
	// DividerHit is the width of the divider's hit target. It is never below
	// layout.DefaultDividerHit: a 2 DIP line is not a target.
	DividerHit float32
}

// defaultLimits are the last-resort values for a zero Limits. The leading
// limits are the panel's shipped numbers; the trailing limits are the
// inspector's, kept here so both sides have one shape.
func defaultLimits(side Side) Limits {
	if side == Trailing {
		return Limits{Min: 240, Max: 640, FoldAt: 160, OpenAt: 48, Default: 340, DividerHit: 12}
	}
	return Limits{Min: 216, Max: 440, FoldAt: 120, OpenAt: 36, Default: 268, DividerHit: 12}
}

func (l Limits) withDefaults(side Side) Limits {
	d := defaultLimits(side)
	if l.Min <= 0 {
		l.Min = d.Min
	}
	if l.Max <= 0 {
		l.Max = d.Max
	}
	if l.Max < l.Min {
		l.Max = l.Min
	}
	if l.FoldAt <= 0 {
		l.FoldAt = d.FoldAt
	}
	if l.FoldAt > l.Min {
		l.FoldAt = l.Min
	}
	if l.OpenAt <= 0 {
		l.OpenAt = d.OpenAt
	}
	if l.OpenAt > l.FoldAt {
		l.OpenAt = l.FoldAt
	}
	if l.Default <= 0 {
		l.Default = d.Default
	}
	l.Default = clampWidth(l, l.Default)
	if l.DividerHit < layout.DefaultDividerHit {
		l.DividerHit = layout.DefaultDividerHit
	}
	return l
}

// State is one sidebar as this frame sees it. Width is the target the open
// sidebar keeps; Reveal is the animated width this frame's body has. They are
// equal at rest and differ only while a reveal is in flight, which is exactly
// why callers must not use Width to size a frame.
type State struct {
	Open    bool
	Width   float32
	Reveal  float32
	Surface any
}

// Persisted is what outlives the window: whether the sidebar is open and the
// width it keeps. It carries no reveal and no surface.
type Persisted struct {
	Open  bool
	Width float32
}

// Config is the host's configuration. A zero Leading/Trailing takes the
// shipped limits and a zero Motion takes DefaultMotion. A zero Default is
// "no preference yet": the sidebar opens and Fit gives it the window's width.
// Any other Default is applied as stated, including a closed one with no
// width, which Fit then fills in for the reopen while staying closed.
type Config struct {
	Leading  Limits
	Trailing Limits
	Motion   ui.Animation
	Default  Persisted
	// OnChange is called once per completed user gesture, not per move: a
	// drag's fifty moves are one persisted change, a toggle is one, a keyboard
	// step is one.
	OnChange func(Side, State)
}

// DefaultMotion is the one reveal motion both sides use: 180 ms ease-out, the
// panel's shipped curve.
var DefaultMotion = ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}

// Divider geometry. The strip keeps the panel's shipped rest pixel: it starts
// below the sidebar's 44 DIP identity row, inside the sidebar's own trailing
// edge, so the capsule does not move when the divider changes hands. The hit
// strip still spans the body once a drag is possible.
const (
	dividerTop = 88
	// arrowStep is how far a divider arrow key moves the width: the toolkit's
	// split step, so a keyboard resize reads like a dragged one.
	arrowStep float32 = 10
)

// Grip sizes, lifted from the pre-host handle: a 2x8 capsule at rest, wider
// and taller on hover, and taller still while held.
const (
	gripRestWidth   float32 = 2
	gripRestHeight  float32 = 8
	gripHoverWidth  float32 = 3
	gripHoverHeight float32 = 40
	gripHeldWidth   float32 = 4
	gripHeldHeight  float32 = 56
)

// gripSpring is the hold's size motion: the capsule opens with the same little
// bounce the shipped handle had.
var gripSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.16}}

// fitShare is how much of the window an unconfigured sidebar opens at. It is
// clamped to [Min, Default], so a narrow window does not open with a panel a
// fifth of its width and a wide one does not open a third.
const fitShare float32 = 0.22

// Host is one window's sidebars. It is not safe for concurrent use: a window's
// build, input handlers and effects all run on the window's thread.
type Host struct {
	cfg      Config
	leading  sideState
	trailing sideState
	drag     *dragState
	fitted   bool
}

type sideState struct {
	side    Side
	lim     Limits
	open    bool
	width   float32
	reveal  float32
	surface any
	// openSig is the open flag as a binding reads it: the chrome toggle's icon
	// and tooltip follow it, so a toggle changes the control without a body
	// rebuild. It is made on the first build with the animated value.
	openSig *ui.Signal[bool]
	anim    *ui.Animated
	// grip is the divider's hover, hold and capsule sizes. It is made with the
	// animated reveal, on the first build, because 1.0 animates values rather
	// than keying elements.
	grip *gripState
}

type gripState struct {
	hover *ui.Signal[bool]
	held  *ui.Signal[bool]
	w, h  *ui.Animated
}

// dragState is the one drag machine both sides share: only one divider can be
// under the pointer, and sharing the machine is what keeps the two sides from
// growing separate thresholds.
type dragState struct {
	side    Side
	pointer float32
	// width follows the pointer one DIP for one DIP in the sidebar's own
	// direction; it is not clamped until it is drawn, so a fold keeps the
	// number a reverse drag has to cross back over.
	width float32
	// startWidth is the width target the gesture began from, restored when
	// the pointer cancels the drag.
	startWidth float32
	open       bool
	// moved tells that the pointer actually moved, so a press or a double
	// click on an inserted content does not emit a drag change.
	moved bool
}

// New makes a window's sidebar host. The leading side takes cfg.Default; the
// trailing side starts closed. Call Fit in the window's first build to give an
// unconfigured width the window's share.
func New(cfg Config) *Host {
	if cfg.Motion.Duration <= 0 && cfg.Motion.Spring.Duration <= 0 {
		cfg.Motion = DefaultMotion
	}
	h := &Host{cfg: cfg}
	h.leading = sideState{side: Leading, lim: cfg.Leading.withDefaults(Leading)}
	h.trailing = sideState{side: Trailing, lim: cfg.Trailing.withDefaults(Trailing)}
	// A zero Persisted is no preference: open, with Fit choosing the width.
	// Anything else is applied as stated; a closed one keeps its width when it
	// has one, and Fit fills in the width it would reopen at when it has none.
	if cfg.Default == (Persisted{}) {
		h.leading.open = true
	} else {
		h.leading.open = cfg.Default.Open
		if cfg.Default.Width > 0 {
			h.leading.width = clampWidth(h.leading.lim, cfg.Default.Width)
			h.fitted = true
		}
		h.leading.reveal = h.leading.restReveal()
	}
	return h
}

// side returns the state for s.
func (h *Host) side(s Side) *sideState {
	if s == Trailing {
		return &h.trailing
	}
	return &h.leading
}

// State reports one sidebar as this frame sees it. Width is always a real
// width: a sidebar closed before its first fit still reports the width it
// would open at, so a closed gesture can be persisted without a zero losing
// the fact that it was closed.
func (h *Host) State(s Side) State {
	st := h.side(s)
	return State{Open: st.open, Width: st.restWidth(), Reveal: revealPeek(st), Surface: st.surface}
}

// Limits reports one sidebar's resolved constants.
func (h *Host) Limits(s Side) Limits { return h.side(s).lim }

// Surface reports the value a sidebar was last asked to show. The host owns
// it: there is no second copy in the application, and a surface switch is a
// host call rather than a frame field.
func (h *Host) Surface(s Side) any { return h.side(s).surface }

// Persist returns what outlives the window. The width is always a real width:
// a sidebar closed before it ever fitted still persists the value it would
// open at, so a reload cannot turn a closed preference into an open default.
func (h *Host) Persist() Persisted {
	return Persisted{Open: h.leading.open, Width: h.leading.restWidth()}
}

// Width returns the leading/trailing frame width as a reader: bindings follow
// it as the reveal moves, and nothing has to rebuild to read it.
func (h *Host) Width(s Side) ui.Reader[float32] {
	if anim := h.side(s).anim; anim != nil {
		return anim
	}
	return hostFixedWidth(revealPeek(h.side(s)))
}

// OpenReader reports one sidebar's open flag as a binding reads it. The band's
// toggle reads this, so its icon and tooltip turn with the host's state while
// the sidebar body and the canvas stay retained.
func (h *Host) OpenReader(s Side) ui.Reader[bool] {
	return sideOpen{h: h, side: s}
}

type sideOpen struct {
	h    *Host
	side Side
}

func (r sideOpen) Get() bool {
	if r.h == nil {
		return false
	}
	st := r.h.side(r.side)
	if st.openSig != nil {
		return st.openSig.Get()
	}
	return st.open
}

func (r sideOpen) Peek() bool {
	if r.h == nil {
		return false
	}
	return r.h.side(r.side).open
}

// SetRestWidth configures the width an open sidebar keeps, without reporting a
// gesture: the shell states a derived width (the inspector's card plus its
// seams) and the host carries it. A width that did not change does nothing.
func (h *Host) SetRestWidth(s Side, width float32) {
	st := h.side(s)
	w := clampWidth(st.lim, width)
	if w == st.width {
		return
	}
	st.width = w
	if st.open {
		h.jump(st, st.restReveal())
	}
}

type hostFixedWidth float32

func (w hostFixedWidth) Get() float32  { return float32(w) }
func (w hostFixedWidth) Peek() float32 { return float32(w) }

// Fit gives a sidebar with no configured width the window's share. It is
// idempotent and runs at the top of the frame: it never starts a motion and
// never writes a signal.
func (h *Host) Fit(windowW float32) {
	if !h.fitted {
		if h.leading.width <= 0 {
			h.leading.width = fitWidth(h.leading.lim, windowW)
		}
		h.leading.reveal = h.leading.restReveal()
		h.fitted = true
	}
	if h.trailing.width <= 0 && h.trailing.open {
		h.trailing.width = h.trailing.lim.Default
	}
}

// ensure makes the animated values and the grip's signals on the first build.
// NewAnimated belongs to the window whose view is running, so this is called
// from Render (a build) and nowhere else.
func (h *Host) ensure() {
	for _, st := range []*sideState{&h.leading, &h.trailing} {
		if st.anim == nil {
			st.anim = ui.NewAnimated(st.restReveal(), h.cfg.Motion)
			st.reveal = st.restReveal()
		}
		if st.openSig == nil {
			st.openSig = ui.NewSignal(st.open)
		}
		if st.grip == nil {
			st.grip = &gripState{
				hover: ui.NewSignal(false),
				held:  ui.NewSignal(false),
				w:     ui.NewAnimated(gripRestWidth, gripSpring),
				h:     ui.NewAnimated(gripRestHeight, gripSpring),
			}
		}
	}
}

// Restore applies a persisted sidebar as the leading side's state. A corrupt
// or oversized width is clamped to the limits rather than trusted; a width
// below the floor opens at the floor.
func (h *Host) Restore(p Persisted) {
	st := &h.leading
	st.open = p.Open
	if st.openSig != nil {
		st.openSig.Set(p.Open)
	}
	if p.Width > 0 {
		st.width = clampWidth(st.lim, p.Width)
	} else {
		st.width = st.lim.Default
	}
	h.fitted = true
	if st.anim != nil {
		st.anim.Jump(st.restReveal())
	}
	st.reveal = st.restReveal()
}

// SetOpen opens or folds a sidebar. A fold keeps the open width, so reopening
// (by toggle or by a drag) returns to the width the user chose rather than to
// a default.
func (h *Host) SetOpen(s Side, open bool) {
	st := h.side(s)
	if st.open == open {
		return
	}
	h.setOpen(st, open)
	h.notify(s)
}

// Toggle flips one sidebar.
func (h *Host) Toggle(s Side) {
	st := h.side(s)
	h.setOpen(st, !st.open)
	h.notify(s)
}

func (h *Host) setOpen(st *sideState, open bool) {
	st.open = open
	if st.openSig != nil {
		st.openSig.Set(open)
	}
	if open && st.width <= 0 {
		st.width = st.lim.Default
	}
	h.retarget(st)
}

// SetWidth sets the open width. A keyboard step or a programmatic change is
// immediate: the divider's edge is where the control says it is, not 180 ms
// behind it.
func (h *Host) SetWidth(s Side, width float32) {
	st := h.side(s)
	st.width = clampWidth(st.lim, width)
	if st.open {
		h.jump(st, st.width)
	}
	h.notify(s)
}

// SelectPanel brings a surface forward and opens the sidebar. The surface is
// carried for the surface host of the next phase; the open state is this
// host's.
func (h *Host) SelectPanel(surface any) {
	h.leading.surface = surface
	if !h.leading.open {
		h.setOpen(&h.leading, true)
		h.notify(Leading)
	}
}

// TogglePanel flips the leading sidebar, as the app's one toggle does.
func (h *Host) TogglePanel() { h.Toggle(Leading) }

// SetSurface records the surface the leading sidebar shows. Surface ownership
// is the next phase; the host only carries the value a surface host will read.
func (h *Host) SetSurface(s Side, surface any) {
	h.side(s).surface = surface
}

// retarget heads the reveal for the side's state with the shared motion.
func (h *Host) retarget(st *sideState) {
	target := st.restReveal()
	if st.anim != nil {
		st.anim.Animate(target, h.cfg.Motion)
	} else {
		st.reveal = target
	}
}

// jump puts the reveal where the state says at once.
func (h *Host) jump(st *sideState, v float32) {
	if st.anim != nil {
		st.anim.Jump(v)
	} else {
		st.reveal = v
	}
}

// notify reports a completed gesture with the state it settled on.
func (h *Host) notify(s Side) {
	if h.cfg.OnChange != nil {
		h.cfg.OnChange(s, h.State(s))
	}
}

func fitWidth(l Limits, windowW float32) float32 {
	if windowW <= 0 {
		return l.Default
	}
	return clamp(windowW*fitShare, l.Min, l.Default)
}

// restReveal is the width this side rests at: its open width, else zero.
func (st *sideState) restReveal() float32 {
	if !st.open {
		return 0
	}
	return st.restWidth()
}

// restWidth is the width an open side keeps, never a zero target.
func (st *sideState) restWidth() float32 {
	if st.width > 0 {
		return clampWidth(st.lim, st.width)
	}
	return clampWidth(st.lim, st.lim.Default)
}

// revealOf reads the reveal as a binding reads it, subscribing what is being
// bound so a style, a Show or a divider position follows it frame by frame.
func revealOf(st *sideState) float32 {
	if st.anim != nil {
		return max(st.anim.Get(), 0)
	}
	return max(st.reveal, 0)
}

// revealPeek reads the reveal without subscribing: layout maths, drag maths
// and state reads must not make the frame follow a value they only measure.
func revealPeek(st *sideState) float32 {
	if st.anim != nil {
		return max(st.anim.Peek(), 0)
	}
	return max(st.reveal, 0)
}

func clampWidth(l Limits, v float32) float32 {
	if math.IsNaN(float64(v)) {
		return l.Default
	}
	return clamp(v, l.Min, l.Max)
}

func clamp(v, lo, hi float32) float32 {
	if hi < lo {
		hi = lo
	}
	return min(max(v, lo), hi)
}

// BeginDrag starts a drag at a window x. The width it starts from is the
// current reveal, so the edge follows the hand with no jump; a folded sidebar
// starts from zero.
func (h *Host) BeginDrag(s Side, x float32) {
	if h.drag != nil {
		return
	}
	st := h.side(s)
	startWidth := st.width
	if startWidth <= 0 {
		startWidth = st.restWidth()
	}
	h.drag = &dragState{side: s, pointer: x, open: st.open, startWidth: startWidth}
	if st.open {
		h.drag.width = revealPeek(st)
	}
}

// DragTo moves the active drag to a window x. It does not notify: a drag is
// one gesture, and persistence is written when it ends.
func (h *Host) DragTo(x float32) {
	d := h.drag
	if d == nil {
		return
	}
	st := h.side(d.side)
	dx := x - d.pointer
	d.pointer = x
	if dx != 0 {
		d.moved = true
	}
	if d.side == Trailing {
		// Dragging the trailing edge right makes that sidebar narrower.
		dx = -dx
	}
	d.width += dx
	h.applyDrag(st, d, dx)
}

// applyDrag is the fold/reopen machine. Fold and reopen are thresholds on the
// drag's own width, not on the drawn one: a reopen at OpenAt starts the width
// at Min, so reversing the hand immediately does not fold it again.
//
// delta is the move in the sidebar's own direction (positive widens). A folded
// sidebar may only reopen on a widening move that reaches OpenAt: continuing
// to drag narrower past FoldAt keeps it folded even while the tracked width is
// still above OpenAt.
func (h *Host) applyDrag(st *sideState, d *dragState, delta float32) {
	if st.open && d.width < st.lim.FoldAt {
		st.open = false
		h.setOpenSignal(st, false)
		h.jump(st, 0)
		return
	}
	if !st.open {
		if delta <= 0 || d.width < st.lim.OpenAt {
			h.jump(st, 0)
			return
		}
		st.open = true
		h.setOpenSignal(st, true)
		st.width = st.lim.Min
		d.width = st.lim.Min
	}
	st.width = clampWidth(st.lim, d.width)
	h.jump(st, st.width)
}

// setOpenSignal keeps a built open-reader in step with a direct state change,
// as a drag's fold, reopen or cancel.
func (h *Host) setOpenSignal(st *sideState, open bool) {
	if st != nil && st.openSig != nil {
		st.openSig.Set(open)
	}
}

// EndDrag finishes the active drag and reports it once. The width it settles
// on is the one the edge was drawn at.
func (h *Host) EndDrag() {
	d := h.drag
	if d == nil {
		return
	}
	h.drag = nil
	st := h.side(d.side)
	if st.open {
		st.width = clampWidth(st.lim, d.width)
		if st.anim != nil && math.Abs(float64(st.anim.Peek()-st.width)) > 0.01 {
			h.jump(st, st.width)
		}
	}
	// A press that never moved is not a gesture: it is the focus click that
	// lets the divider take arrow keys.
	if !d.moved {
		return
	}
	h.notify(d.side)
}

// CancelDrag ends a drag without persisting it, putting the edge back where
// the gesture started.
func (h *Host) CancelDrag() {
	d := h.drag
	if d == nil {
		return
	}
	h.drag = nil
	st := h.side(d.side)
	// A cancelled gesture leaves the sidebar as it found it, fold, width and
	// open-reader included.
	st.open = d.open
	st.width = d.startWidth
	h.setOpenSignal(st, d.open)
	h.retarget(st)
}

// Dragging reports whether a divider is held.
func (h *Host) Dragging() bool { return h.drag != nil }

// step moves one sidebar's width by delta DIPs and reports one change.
func (h *Host) step(s Side, delta float32) {
	st := h.side(s)
	if !st.open {
		if delta <= 0 {
			return
		}
		st.open = true
		st.width = st.lim.Min
	} else {
		st.width = clampWidth(st.lim, revealPeek(st)+delta)
	}
	h.jump(st, st.width)
	h.notify(s)
}

// reset puts a sidebar back at Default and opens it: the divider's double
// click, one gesture and one change.
func (h *Host) reset(s Side) {
	st := h.side(s)
	st.open = true
	st.width = st.lim.Default
	h.jump(st, st.width)
	h.notify(s)
}

// Render draws one sidebar's column in the current parent, with the animated
// reveal as its width, and then its divider. content builds the sidebar body
// inside a frame whose width is that same reveal, so the body can never be
// wider than the column that clips it.
func (h *Host) Render(side Side, out layout.Output, content func(contract.ComponentFrame)) {
	st := h.side(side)
	h.ensure()
	rect := column(side, out)
	opacityFor := st.width
	if opacityFor <= 0 {
		opacityFor = st.lim.Default
	}
	columnEl := ui.Column().Key("shell-sidebar-"+side.String()).Label("侧栏列").Style(
		s.NoShrink(true), s.Height(s.Fill),
		s.Width(func() float32 { return max(revealOf(st), 0) }),
	)
	columnEl.Children(func() {
		// The body exists at every reveal, including zero: ui.Show only builds
		// its content while there is a width to show, and the body element
		// itself is what a geometry test measures against the reveal.
		bodyWidth := func() float32 { return max(revealOf(st), 0) }
		ui.Show(func() bool { return revealOf(st) > 0.5 }, func() {
			ui.Column().Key("shell-sidebar-body-"+side.String()).Label("侧栏正文").Style(
				s.Width(bodyWidth), s.Height(s.Fill), s.Overflow(s.Clip),
				s.Opacity(func() float32 {
					return min(revealOf(st)/max(opacityFor, 1), 1)
				}),
			).Children(func() {
				if content != nil {
					content(contract.ComponentFrame{
						Rect:  ui.Rect{X: rect.X, Y: rect.Y, W: revealOf(st), H: rect.H},
						Width: h.Width(side),
					})
				}
			})
		})
		h.divider(st, out, rect)
	})
}

// column is the body column layout.Output gave this side, so the host never
// derives a rect of its own from the window.
func column(side Side, out layout.Output) ui.Rect {
	if side == Trailing {
		return out.TrailingSidebar
	}
	return out.LeadingSidebar
}

// divider draws the one focusable resize strip. It exists whether the sidebar
// is open, closed or moving: a folded sidebar has to be pullable, and a
// divider that only appears at rest is one the user can miss while it moves.
// Its hit width is always at least DividerHit, and it never enters the title
// band's system-control zones because it starts below the band.
func (h *Host) divider(st *sideState, out layout.Output, rect ui.Rect) {
	hit := st.lim.DividerHit
	if hit < layout.DefaultDividerHit {
		hit = layout.DefaultDividerHit
	}
	g := st.grip
	if g == nil {
		return
	}
	// The strip stays on the sidebar's own side of the seam: its trailing edge
	// is the panel's edge, which is where the shipped grip's centre was, so a
	// change of owner does not move a rest pixel.
	left := func() float32 {
		reveal := max(revealOf(st), 0)
		if st.side == Trailing {
			// The divider is positioned in window coordinates, as the leading
			// one is (its column starts at x=0). It stands on the trailing
			// column's leading edge and stays inside the window while the
			// column folds to nothing.
			return max(min(out.WindowW-reveal, out.WindowW-hit), 0)
		}
		return max(reveal-hit, 0)
	}
	top := max(float32(dividerTop), out.PaneArea.Y)
	bottom := out.PaneArea.Y + out.PaneArea.H
	height := max(bottom-top, 0)
	handle := ui.Box().Key("shell-sidebar-divider-"+st.side.String()).Style(
		s.Position(s.Absolute), s.Left(left), s.Top(top), s.Height(height), s.Width(hit),
		s.Cursor(s.CursorResizeEW), s.Direction(s.Vertical), s.Align(s.Center),
	).Label("调整面板宽度").Focusable().Role(ui.RoleSplitter)
	handle.OnKey(func(k ui.KeyEvent) bool {
		if k.Mods != 0 {
			return false
		}
		var delta float32
		back, forth := ui.KeyLeft, ui.KeyRight
		if st.side == Trailing {
			// A trailing sidebar grows toward the left.
			back, forth = ui.KeyRight, ui.KeyLeft
		}
		switch k.Key {
		case back:
			delta = -arrowStep
		case forth:
			delta = arrowStep
		default:
			return false
		}
		h.step(st.side, delta)
		return true
	})
	handle.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 {
			// A press takes the keyboard focus, as the toolkit's split divider
			// does, so the arrows move the edge the user just grabbed.
			handle.Focus()
		}
		h.pointer(st.side, ev)
	})
	handle.OnHover(func(in bool) {
		g.hover.Set(in)
		if g.held.Peek() {
			return
		}
		if in {
			h.gripSize(g, gripHoverWidth, gripHoverHeight, false)
		} else {
			h.gripSize(g, gripRestWidth, gripRestHeight, false)
		}
	})
	handle.Children(func() {
		// Center the capsule on the window's vertical axis, not on the hit
		// strip: the strip starts below the title band while the grip reads as
		// the window's midpoint. The top spacer follows the animated capsule
		// height so the center stays fixed as the grip grows.
		centerY := bottom / 2
		ui.Box().Style(s.Height(func() float32 {
			return max(centerY-top-g.h.Get()/2, 0)
		}), s.NoShrink(true))
		held := func() bool { return g.held.Get() }
		hovered := func() bool { return g.hover.Get() }
		// A folded sidebar shows no capsule at rest (its only visible part is
		// the edge the pointer finds), and shows it as soon as a hover, a hold
		// or the keyboard focus says the divider is live.
		visible := func() float32 {
			if st.open || g.hover.Peek() || g.held.Peek() || handle.Focused() {
				return 1
			}
			return 0
		}
		gripInk := func() s.Color {
			color := s.Palette.TextMuted
			opacity := float32(0)
			switch {
			case held():
				color, opacity = s.Palette.Text, grip.Alpha(grip.Held)
				if !st.open {
					// Pulling a folded panel out keeps its own louder opacity.
					opacity = 0.95
				}
			case hovered():
				color, opacity = s.Palette.TextMuted, grip.Alpha(grip.Hover)
			}
			return color.Alpha(opacity * visible())
		}
		ui.Box().Key("shell-sidebar-grip-"+st.side.String()).Label("侧栏把手").Style(
			s.Radius(2), s.NoShrink(true),
			s.Width(func() float32 { return g.w.Get() }),
			s.Height(func() float32 { return g.h.Get() }),
			s.Background(func() s.Color { return gripInk() }),
		)
		ui.Box().Style(s.Grow(1))
	})
}

// gripSize moves the capsule to a target: landed at once for a hover, sprung
// for a hold, as the shipped handle did.
func (h *Host) gripSize(g *gripState, width, height float32, spring bool) {
	if spring {
		g.w.Set(width)
		g.h.Set(height)
		return
	}
	g.w.Jump(width)
	g.h.Jump(height)
}

// pointer is the divider's input: a press starts the drag (and focuses the
// strip), moves follow it one for one, and a release settles and persists the
// gesture. A double click resets the width instead of starting a drag.
func (h *Host) pointer(s Side, ev ui.PointerEvent) {
	st := h.side(s)
	g := st.grip
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		if ev.Clicks == 2 {
			h.reset(s)
			return
		}
		if g != nil {
			g.held.Set(true)
			h.gripSize(g, gripHeldWidth, gripHeldHeight, true)
		}
		h.BeginDrag(s, ev.Window.X)
	case ui.PointerMove:
		if h.drag == nil {
			return
		}
		h.DragTo(ev.Window.X)
	case ui.PointerRelease:
		if g != nil {
			g.held.Set(false)
			if g.hover.Peek() {
				h.gripSize(g, gripHoverWidth, gripHoverHeight, false)
			} else {
				h.gripSize(g, gripRestWidth, gripRestHeight, true)
			}
		}
		h.EndDrag()
	case ui.PointerCancel:
		if g != nil {
			g.held.Set(false)
			h.gripSize(g, gripRestWidth, gripRestHeight, true)
		}
		h.CancelDrag()
	}
}

// defaultLimitsFor is exported for a caller that wants the shipped numbers
// without writing them down again.
func DefaultLimits(side Side) Limits { return defaultLimits(side) }
