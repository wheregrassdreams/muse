// Package draglayer owns the drag visual of one window: the lifted source's
// fade, the ghost that follows the pointer on the window's overlay drag layer,
// and the settle onto the rect a drop names. It is framework code, not a
// component: a tab strip, a sidebar row or a list hands it a source rect and a
// paint function, and the layer decides where the ghost shows and when it goes.
//
// The visual rules are the drag design's:
//
//   - the source changes only its opacity, so the layout does not jump back
//     when a drag begins;
//   - the ghost is a window overlay on LayerDrag, never a child of the
//     clipped band that owns the source;
//   - the ghost follows the pointer at paint time (LivePose), laying nothing
//     out and rebuilding no view;
//   - a drop carries the ghost from where the hand left it to the target rect
//     with the settle motion, then removes it;
//   - a cancel removes it at once.
//
// The layer paints through a Surface, so it never imports the shell. The shell
// supplies an OverlayHost adapter (host.NewDragSurface); a test may supply its
// own Surface. All methods run on the window's UI thread, inside a view,
// handler or effect, as the toolkit's own state does.
//
// The layer composes with dnd rather than replacing it. Begin records the same
// dnd.Carried a source hands dnd.Carries, and Carried exposes it as a reader for
// a zone or host. The surface still owns its dnd.DragSession (which rows are
// held, what the strip or sidebar restores when a drag ends) and its dnd.Zone;
// the layer only owns the picture and the source's opacity.
package draglayer

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
)

// CarriedOpacity is the source's opacity while its ghost is in the hand. The
// toolkit paints its own copy of a Drag source above every overlay, so a
// framework ghost would otherwise show twice; hiding the source leaves the
// ghost as the one picture, and the source still only changes its opacity, so
// the layout does not move when a drag begins or ends.
const CarriedOpacity float32 = 0

// GhostID is the key and label of the ghost box, for a test or an inspector
// that wants to find what the drag shows. The ghost entry's own ID is
// ghostEntryID.
const GhostID = "drag-ghost"

// ghostEntryID is the OverlayHost entry a Surface opens for the ghost. One
// layer shows one ghost, so a window never needs a variable ID.
const ghostEntryID = "drag-layer-ghost"

// DragMotion is the three motions of one drag. A zero field is a zero
// ui.Animation, which is Smooth's spring, not a house token: start from
// DefaultMotion and change what the surface needs.
type DragMotion struct {
	// Lift is the source's fade as the hand picks it up and puts it back. It
	// moves nothing on screen, so it is a NonMotion animation by default.
	Lift ui.Animation
	// Ghost is how the ghost reaches each pointer position. A spring keeps its
	// speed when the hand changes direction; the pointer itself is never laid
	// out.
	Ghost ui.Animation
	// Settle is how the ghost travels from where the hand left it to the drop
	// target, then disappears.
	Settle ui.Animation
}

// DefaultMotion is the house drag motion: the source fades, the ghost follows
// with the house spring, and the drop settles with the short non-spring move
// that does not overshoot a target row.
func DefaultMotion() DragMotion {
	return DragMotion{
		Lift:   motion.Fade,
		Ghost:  motion.HouseSpring,
		Settle: motion.Fast,
	}
}

// Content draws the lifted thing into ghost, the box the layer has already
// sized and posed. Content may style the ghost itself and add children; it
// must not set the ghost's position or size, which belong to the layer.
type Content func(ghost ui.Element)

// Ghost is what a Surface shows for a drag: a pass-through window panel above
// the page, with Content drawing the lifted thing inside it.
type Ghost struct {
	// ID names the surface entry, so a replacement or a close finds it.
	ID string
	// Content draws the ghost. It runs inside a retained panel and may be
	// called once per entry, not once per frame.
	Content func(panel ui.Element)
	// OnClose runs when the surface removes the entry for a reason other than
	// the layer asking it to, as the window closing does.
	OnClose func()
}

// Surface is the window overlay a Layer paints through. The shell's
// OverlayHost satisfies it with host.NewDragSurface, which opens the entry on
// contract.LayerDrag; a test can implement it with a full-window pass-through
// box. ShowGhost must run Content inside a panel that spans the window and
// takes no pointer, so the ghost cannot be clipped by the band that owns the
// source.
type Surface interface {
	// ShowGhost opens the ghost entry, replacing one with the same ID.
	ShowGhost(g Ghost) error
	// HideGhost removes the entry, reporting whether it was open.
	HideGhost(id string) bool
}

// Layer is one window's drag visual. Create it in the window's view with New,
// call Render once beside the overlay host, and drive it from the drag
// handlers: Begin when a source starts carrying, Move as the pointer moves,
// and Drop or Cancel when it is released.
type Layer struct {
	surface Surface
	motion  DragMotion

	active  *ui.Signal[bool]
	carried *ui.Signal[dnd.Carried]
	pointer *ui.Signal[ui.Point]

	// source fades the carried thing; x, y, w and h are the ghost's rect. The
	// rect values are animated, and the ghost reads them through LivePose and
	// its width and height bindings.
	source *ui.Animated
	x, y   *ui.Animated
	w, h   *ui.Animated

	// from is where the drag started; grab is the pointer's offset inside
	// the ghost: its center, so the hand holds the picture by its middle.
	from ui.Rect
	grab ui.Point

	shown      bool
	settling   bool
	finishSeen bool
	rendered   bool
	loop       *ui.FrameLoop
}

// New makes a window's drag layer. surface is required; motion may be left out
// for DefaultMotion. It must run where the window's view can make animated
// values.
func New(surface Surface, motions ...DragMotion) *Layer {
	if len(motions) > 1 {
		panic("draglayer: New takes at most one DragMotion")
	}
	m := DefaultMotion()
	if len(motions) == 1 {
		m = motions[0]
	}
	return &Layer{
		surface: surface,
		motion:  m,
		active:  ui.NewSignal(false),
		carried: ui.NewSignal(dnd.Carried{}),
		pointer: ui.NewSignal(ui.Point{}),
		source:  ui.NewAnimated(1, m.Lift),
		x:       ui.NewAnimated(0, m.Ghost),
		y:       ui.NewAnimated(0, m.Ghost),
		w:       ui.NewAnimated(0, m.Settle),
		h:       ui.NewAnimated(0, m.Settle),
	}
}

// Render readies the layer in the window's view. Call it once, beside the
// overlay host's Bind, after the page content exists. It installs the frame
// loop that ends a settle, so the window asks for frames only while a drop is
// still travelling. It is idempotent.
func (l *Layer) Render() {
	if l == nil || l.rendered {
		return
	}
	l.rendered = true
	l.ensureLoop()
}

// Active reports whether a drag is in the hand. It goes false on Drop or
// Cancel, while the ghost may still be settling toward a drop target.
func (l *Layer) Active() *ui.Signal[bool] { return l.active }

// Carried is what the drag in flight carries, as the source handed it to
// Begin. A zero dnd.Carried means nothing is carried. It is cleared when the
// hand lets go, so a drop handler reads it before calling Drop.
func (l *Layer) Carried() *ui.Signal[dnd.Carried] { return l.carried }

// Pointer is the pointer's last window position, as Begin and Move saw it. It
// keeps its last value after the drag ends, so a drop handler can still read
// where the hand let go.
func (l *Layer) Pointer() *ui.Signal[ui.Point] { return l.pointer }

// SourceOpacity is the opacity to bind to the one source being carried, as
// ui.LiveOpacity(layer.SourceOpacity()). It is 1 at rest and CarriedOpacity
// while the hand holds the source. Bind it only to the carried source: a
// surface that binds it to every row fades them all.
func (l *Layer) SourceOpacity() *ui.Animated { return l.source }

// GhostRect is where the ghost shows now: its source rect while the hand holds
// it, its travelling rect during a settle, and its last rect once it is gone.
func (l *Layer) GhostRect() ui.Rect {
	if l == nil {
		return ui.Rect{}
	}
	return ui.Rect{X: l.x.Get(), Y: l.y.Get(), W: l.w.Get(), H: l.h.Get()}
}

// Begin starts a drag whose source was at from. content draws the lifted thing;
// carried, when given, is what the drag records for a zone or host to read (at
// most one). The ghost appears at from at once, the source fades, and Active
// and Carried change.
//
// Calling Begin while a drag is in flight ends the old one first.
func (l *Layer) Begin(content Content, from ui.Rect, carried ...dnd.Carried) {
	if len(carried) > 1 {
		panic("draglayer: Begin takes at most one dnd.Carried")
	}
	if l == nil || l.surface == nil {
		return
	}
	var payload dnd.Carried
	if len(carried) == 1 {
		payload = carried[0]
	}
	l.end()
	l.from = from
	// The ghost is centered under the hand. The toolkit reports no press point
	// to Begin, and a source is picked up where the press was, so the center is
	// the one offset that never puts the ghost a whole source away from the
	// pointer on the first Move.
	l.grab = ui.Point{X: from.W / 2, Y: from.H / 2}
	l.x.Jump(from.X)
	l.y.Jump(from.Y)
	l.w.Jump(from.W)
	l.h.Jump(from.H)
	l.source.Set(CarriedOpacity)
	l.active.Set(true)
	l.carried.Set(payload)
	l.pointer.Set(from.Center())
	err := l.surface.ShowGhost(Ghost{
		ID:      ghostEntryID,
		Content: func(panel ui.Element) { l.render(panel, content) },
		OnClose: l.entryClosed,
	})
	if err != nil {
		l.end()
		return
	}
	l.shown = true
}

// Move puts the ghost under the pointer at at: its center follows the hand,
// springing there with the ghost motion. It does nothing while no drag is in
// the hand or while a drop settles.
func (l *Layer) Move(at ui.Point) {
	if l == nil || !l.active.Get() || l.settling {
		return
	}
	l.pointer.Set(at)
	l.x.Animate(at.X-l.grab.X, l.motion.Ghost)
	l.y.Animate(at.Y-l.grab.Y, l.motion.Ghost)
}

// Drop ends the hand and sends the ghost from where it shows to to, with the
// settle motion, then removes it. A zero width or height in to keeps the
// ghost's own size, so a caller can name only a place. The source's opacity
// starts returning at once; the target row is the caller's to show at to, and
// the ghost's first settled frame is there rather than at the origin.
func (l *Layer) Drop(to ui.Rect) {
	if l == nil || !l.active.Get() || l.settling {
		return
	}
	if to.W <= 0 {
		to.W = l.from.W
	}
	if to.H <= 0 {
		to.H = l.from.H
	}
	l.active.Set(false)
	l.carried.Set(dnd.Carried{})
	l.source.Set(1)
	l.settling = true
	l.finishSeen = false
	l.x.Animate(to.X, l.motion.Settle)
	l.y.Animate(to.Y, l.motion.Settle)
	l.w.Animate(to.W, l.motion.Settle)
	l.h.Animate(to.H, l.motion.Settle)
	l.ensureLoop()
	if l.loop != nil {
		l.loop.Start()
	}
}

// Cancel gives up the drag: the ghost disappears at once, the source comes
// back, and Active and Carried go quiet. A settle already on its way is ended
// too.
func (l *Layer) Cancel() {
	if l == nil {
		return
	}
	l.end()
}

// render draws the ghost inside the surface's panel. The ghost is absolute and
// posed at paint, so the panel is only the window-sized, pass-through stage the
// ghost stands on; the panel and the ghost both ignore input, so a press goes
// to the page under the picture.
func (l *Layer) render(panel ui.Element, content Content) {
	panel.IgnoreInput(true)
	panel.Children(func() {
		ghost := ui.Box().Key(GhostID).Label(GhostID).Style(
			s.Position(s.Absolute),
			s.Left(0), s.Top(0),
			s.Width(func() float32 { return l.w.Get() }),
			s.Height(func() float32 { return l.h.Get() }),
			s.NoShrink(true),
			ui.LivePose(ui.AnimatedPose{X: l.x, Y: l.y}),
		).IgnoreInput(true)
		if content != nil {
			content(ghost)
		}
	})
}

// end takes the ghost down and resets the readers and the source. It is the
// one place that makes the layer idle, so Begin, Cancel and the settle's end
// leave the same state behind.
func (l *Layer) end() {
	l.settling = false
	l.finishSeen = false
	l.active.Set(false)
	l.carried.Set(dnd.Carried{})
	l.source.Set(1)
	l.stopLoop()
	if l.shown {
		l.shown = false
		if l.surface != nil {
			l.surface.HideGhost(ghostEntryID)
		}
	}
}

// entryClosed is the surface telling the layer that the entry went away for a
// reason of its own, as the window closing. The layer resets without asking the
// surface to hide it again.
func (l *Layer) entryClosed() {
	l.shown = false
	l.settling = false
	l.finishSeen = false
	l.active.Set(false)
	l.carried.Set(dnd.Carried{})
	l.source.Set(1)
	l.stopLoop()
}

// ensureLoop makes the settle's frame loop once. Render makes it for the
// window's lifetime; a caller that forgot Render still gets a loop from Drop,
// owned by that handler's scope.
func (l *Layer) ensureLoop() {
	if l.loop != nil || l.surface == nil {
		return
	}
	l.loop = ui.OnFrame(func(ui.Frame) bool { return l.step() })
	l.loop.Stop()
}

// step is the settle loop: it runs while the four rect values travel, then
// paints one frame at the target before removing the ghost, so the eye sees it
// land rather than vanish a frame early.
func (l *Layer) step() bool {
	if !l.settling {
		return false
	}
	if !l.settled() {
		l.finishSeen = false
		return true
	}
	if !l.finishSeen {
		l.finishSeen = true
		return true
	}
	l.end()
	return false
}

// settled reports whether every part of the ghost's rect has reached the drop
// target. Under reduced motion the animated values jump, so this is true at
// once.
func (l *Layer) settled() bool {
	return l.x.Settled() && l.y.Settled() && l.w.Settled() && l.h.Settled()
}

// stopLoop parks the settle loop. It is safe to call while the loop's own step
// runs.
func (l *Layer) stopLoop() {
	if l.loop != nil {
		l.loop.Stop()
	}
}
