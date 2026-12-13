// Package layout animates a keyed list's geometry: the glide of a row a
// reorder moved, the push a row inserted in the middle gives the rows under
// it, the close a removed row leaves behind, and the gap a tab strip opens
// where a dragged tab would land.
//
// It is the retained answer to the per-row Position/Reflow arithmetic lists
// wrote by hand. A caller hands the animator the settled rects for this
// layout, keyed by a stable id, and reads back the rect each key shows now:
//
//	a := layout.New(layout.Options{})
//	// whenever the data behind the layout changes
//	a.Set([]layout.Item{
//		{ID: "a", Rect: ui.Rect{X: 0, Y: 0, W: 200, H: 40}},
//		{ID: "b", Rect: ui.Rect{X: 0, Y: 60, W: 200, H: 40}},
//	})
//	for _, id := range a.Keys() {
//		row.Style(ui.LivePose(a.Pose(id))).Style(ui.LiveOpacity(a.Opacity(id)))
//	}
//
// Keying is the whole contract: the same id keeps its animation across Set
// calls, so a moved key glides from where it shows to its new place and a new
// id enters instead of jumping. A key that leaves fades where it last showed
// and is reported by Exiting while it goes.
//
// The animator owns its motion: one frame loop for the whole list, and one
// paint-time pose and opacity per key, which the rows follow through
// ui.LivePose and ui.LiveOpacity. An animation frame therefore paints rows
// and runs no layout: the list is built when its data changes, not once per
// frame. Keys move and fade; their width and height stay the settled ones. Movement is the shared internal/ui/motion primitive (the house
// spring or a tween from the tokens), never manual easing or a timer; the
// loop is ui.OnFrame and asks for frames only while something moves.
//
// Create one in the view that owns the list and keep it there; Set may run
// from that view or from the handlers that change the list, as long as the
// owning component lasts. The values are window signals, so they do not die
// with an intermediate Dynamic that happened to call Set.
package layout

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/motion"
)

// Axis is the direction a list lays its keys along. Only the signed Gap
// reading depends on it; Place, Pose and Opacity report both axes.
type Axis int

const (
	// Vertical is a column of rows: the gap is read along Y. It is the
	// default, for a sidebar tree or a settings list.
	Vertical Axis = iota
	// Horizontal is a row of tabs: the gap is read along X.
	Horizontal
)

// Item is one key's settled place in the layout: the rect the list's own
// layout gave it, not where it shows while moving. The caller lays its row
// out here; the animator supplies the paint-time offset from it.
type Item struct {
	// ID is the row's stable identity across updates: a tab id, a tree path.
	ID string
	// Rect is where the settled layout puts the row.
	Rect ui.Rect
}

// Options are the animator's motion. The zero value is the house behaviour:
// motion.Reorder for movement and motion.Grow for a key entering or leaving,
// laid out vertically.
type Options struct {
	// Motion moves a key whose settled rect changed. A duration animation is
	// a tween on its curve; a spring animation uses the house spring, which
	// keeps its velocity when a key is retargeted on the way. The default is
	// motion.Reorder.
	Motion ui.Animation
	// Gap opens or closes a key's slot as it enters or leaves, by fading it
	// in or out. The default is motion.Grow.
	Gap ui.Animation
	// Axis is the direction the list lays its keys along, which Gap's sign
	// follows. The zero value is Vertical.
	Axis Axis
}

// Animator is one list's retained layout animation. Make it with New in the
// view that owns the list and call Set whenever the layout's rects change.
type Animator struct {
	motion, gap ui.Animation
	axis        Axis

	// slots holds every key the animator knows: the active ones and those
	// on their way out.
	slots map[string]*slot
	// order is the active ids in the last Set's order, and exits the ids
	// fading out, in the order they left.
	order []string
	exits []string
	// primed says the list has had a layout: the first Set places its keys
	// at once, and every id that appears later enters.
	primed bool
	// loop is the whole list's frame loop, and last is the time it last
	// ran, for a Set between frames.
	loop *ui.FrameLoop
	last time.Time
}

// slot is one key's animated geometry: the settled rect it heads for, the
// paint-time offset from it, and the opacity a key enters and leaves with.
// Offsets rather than absolute positions are what ui.LivePose wants over a row
// laid out at its settled rect.
type slot struct {
	id      string
	target  ui.Rect
	dx, dy  driver
	fade    driver
	exiting bool

	// pose and opacity are what the row follows at paint. They are signals
	// rather than ui.Animated because they must outlive the component that
	// called Set, which may be an intermediate Dynamic.
	pose    *ui.Signal[style.Transform]
	opacity *ui.Signal[float32]
}

// New makes one list's animator. It runs in the view that owns the list,
// before the first Set; opts may be left out for the house motion.
func New(opts ...Options) *Animator {
	if len(opts) > 1 {
		panic("layout: New takes at most one Options")
	}
	var o Options
	if len(opts) == 1 {
		o = opts[0]
	}
	if isZeroAnimation(o.Motion) {
		o.Motion = motion.Reorder
	}
	if isZeroAnimation(o.Gap) {
		o.Gap = motion.Grow
	}
	if o.Axis != Vertical && o.Axis != Horizontal {
		panic("layout: unknown Axis")
	}
	a := &Animator{
		motion: o.Motion,
		gap:    o.Gap,
		axis:   o.Axis,
		slots:  make(map[string]*slot, 16),
	}
	a.loop = ui.OnFrame(func(f ui.Frame) bool {
		a.last = f.Now
		return a.step(f.Now)
	})
	return a
}

// isZeroAnimation reports whether a is the zero ui.Animation, field by
// field: the struct holds a func and so is not comparable as a whole.
func isZeroAnimation(a ui.Animation) bool {
	return a.Duration == 0 && a.Delay == 0 && a.Ease == nil &&
		a.Spring == (ui.SpringOptions{}) && !a.NonMotion
}

// Set gives the animator this layout. Keys it already knows retarget from
// where they show; a new id enters with a fade from zero opacity; an id that
// is gone fades out where it last showed. Call it when the layout changes,
// not every frame.
func (a *Animator) Set(items []Item) {
	if a == nil {
		return
	}
	active := make(map[string]bool, len(items))
	for _, it := range items {
		if it.ID == "" {
			panic("layout: an item needs an ID")
		}
		if active[it.ID] {
			panic("layout: duplicate item ID " + it.ID)
		}
		active[it.ID] = true
	}

	// A key on its way out that has finished leaving is dropped now. The
	// frame loop prunes one that finishes on its own; this covers a key that
	// was already at rest when it left.
	kept := a.exits[:0]
	for _, id := range a.exits {
		s := a.slots[id]
		switch {
		case s == nil:
			continue
		case active[id]:
			kept = append(kept, id)
		case s.exiting && s.fade.value == 0 && !s.fade.moving:
			delete(a.slots, id)
		default:
			kept = append(kept, id)
		}
	}
	a.exits = kept

	now := a.now()
	started := false
	next := make([]string, 0, len(items))
	for _, it := range items {
		next = append(next, it.ID)
		if s := a.slots[it.ID]; s != nil {
			a.dropExit(it.ID)
			if s.exiting {
				// The key came back while it was leaving: keep it and bring
				// it in again from the opacity it shows.
				s.exiting = false
				started = s.fade.start(s.fade.value, 1, a.gap, now, a.reduce()) || started
			}
			started = a.retarget(s, it.Rect, now) || started
			continue
		}
		s := a.add(it, now)
		started = started || s.fade.moving
		a.slots[it.ID] = s
	}

	// Anything active before and not now leaves, at the order it had.
	for _, id := range a.order {
		if active[id] {
			continue
		}
		s := a.slots[id]
		if s == nil || s.exiting {
			continue
		}
		if a.leave(s, now) {
			started = true
			a.exits = append(a.exits, id)
		} else {
			// Under reduced motion a key leaves at once, and there is
			// nothing to draw on its way out.
			delete(a.slots, id)
		}
	}

	a.order = next
	a.primed = true
	if started && a.loop != nil {
		a.loop.Start()
	}
}

// add makes one key's values: at its settled place, with the house Motion for
// moves and Gap for its entrance. Before the first layout the key is simply
// there; afterwards it enters by fading in.
func (a *Animator) add(it Item, now time.Time) *slot {
	s := &slot{
		id:      it.ID,
		target:  it.Rect,
		pose:    ui.NewSignal(style.Transform{}).OwnedWrite(),
		opacity: ui.NewSignal(float32(1)).OwnedWrite(),
	}
	if !a.primed {
		return s
	}
	s.opacity.Set(0)
	if s.fade.start(0, 1, a.gap, now, a.reduce()) && a.loop != nil {
		a.loop.Start()
	}
	s.publish()
	return s
}

// retarget aims s at to, from where the key shows. A changed axis starts from
// its shown offset, so a second change mid-glide carries on from there
// instead of snapping back to the old layout; an unchanged axis is left
// alone, so a move on one axis does not restart the other.
func (a *Animator) retarget(s *slot, to ui.Rect, now time.Time) bool {
	if s.target == to {
		return false
	}
	fromX := s.target.X + s.dx.value
	fromY := s.target.Y + s.dy.value
	s.target = to
	started := false
	if fromX != to.X {
		started = s.dx.start(fromX-to.X, 0, a.motion, now, a.reduce()) || started
	}
	if fromY != to.Y {
		started = s.dy.start(fromY-to.Y, 0, a.motion, now, a.reduce()) || started
	}
	s.publish()
	return started
}

// leave starts s fading out where it last showed, reporting whether it moves.
// Its geometry freezes there, so a row removed mid-glide does not keep
// travelling while it disappears.
func (a *Animator) leave(s *slot, now time.Time) bool {
	s.target = a.place(s)
	s.dx.finish(0)
	s.dy.finish(0)
	s.exiting = true
	moving := s.fade.start(s.fade.value, 0, a.gap, now, a.reduce())
	s.publish()
	if moving && a.loop != nil {
		a.loop.Start()
	}
	return moving
}

// dropExit removes id from the list of keys on their way out.
func (a *Animator) dropExit(id string) {
	for i, x := range a.exits {
		if x == id {
			a.exits = append(a.exits[:i], a.exits[i+1:]...)
			return
		}
	}
}

// Sync is Set under the name a list's update loop reads more naturally.
func (a *Animator) Sync(items []Item) { a.Set(items) }

// Keys returns the active ids in the order of the last Set. The slice is a
// copy, safe to keep while the layout moves on.
func (a *Animator) Keys() []string {
	if a == nil || len(a.order) == 0 {
		return nil
	}
	return append([]string(nil), a.order...)
}

// Place returns where id shows now. Given a rect it first retargets the key,
// which is the single-row form of Set:
//
//	rect := a.Place(id)          // current animated rect
//	a.Place(id, settled)         // aim it at settled, return where it was
//
// An unknown id returns the zero rect. Width and height are the settled
// rect's: the animator moves keys, it does not reflow their size, so a row
// that enters or leaves fades at the size the layout gave it. Getters read
// the frame's values without subscribing, so Place may be called in a view
// body without making it rebuild per frame.
func (a *Animator) Place(id string, target ...ui.Rect) ui.Rect {
	if len(target) > 1 {
		panic("layout: Place takes at most one rect")
	}
	if a == nil {
		return ui.Rect{}
	}
	s := a.slots[id]
	if s == nil {
		return ui.Rect{}
	}
	if len(target) == 1 {
		if a.retarget(s, target[0], a.now()) && a.loop != nil {
			a.loop.Start()
		}
	}
	return a.place(s)
}

// place is Place's arithmetic without the nil checks.
func (a *Animator) place(s *slot) ui.Rect {
	return ui.Rect{
		X: s.target.X + s.dx.value,
		Y: s.target.Y + s.dy.value,
		W: s.target.W,
		H: s.target.H,
	}
}

// Pose is id's paint-time offset from the rect the caller laid its row out
// at, for ui.LivePose. It is nil for an unknown id.
func (a *Animator) Pose(id string) *ui.Signal[style.Transform] {
	if a == nil {
		return nil
	}
	if s := a.slots[id]; s != nil {
		return s.pose
	}
	return nil
}

// Opacity is id's paint-time opacity, for ui.LiveOpacity: 1 at rest, 0 as
// the key leaves, and on the way between while it enters or leaves. It is nil
// for an unknown id.
func (a *Animator) Opacity(id string) *ui.Signal[float32] {
	if a == nil {
		return nil
	}
	if s := a.slots[id]; s != nil {
		return s.opacity
	}
	return nil
}

// Gap reports the signed distance id still has to travel along the list's
// axis, from where it shows to where the settled layout put it: positive when
// a row was pushed towards its target (an insertion opened room under it),
// negative while a removal closes that room, and zero at rest. It is the
// number a strip offsets a tab by when it needs the gap at paint.
func (a *Animator) Gap(id string) float32 {
	if a == nil {
		return 0
	}
	s := a.slots[id]
	if s == nil {
		return 0
	}
	if a.axis == Horizontal {
		return -s.dx.value
	}
	return -s.dy.value
}

// Moving reports whether any key is still moving, entering or leaving, so a
// list can keep its own frame loop or wait to measure at rest. It reads no
// signal, so calling it in a view body subscribes nothing.
func (a *Animator) Moving() bool {
	if a == nil {
		return false
	}
	for _, s := range a.slots {
		if s.moving() {
			return true
		}
	}
	return false
}

// Exiting returns the keys on their way out, in the order they left, with the
// rect each shows at. A view renders them beside Keys so a removed row fades
// instead of vanishing.
func (a *Animator) Exiting() []Exit {
	if a == nil || len(a.exits) == 0 {
		return nil
	}
	out := make([]Exit, 0, len(a.exits))
	for _, id := range a.exits {
		if s := a.slots[id]; s != nil {
			out = append(out, Exit{ID: id, Rect: a.place(s)})
		}
	}
	return out
}

// Exit is one key on its way out and the rect it fades at.
type Exit struct {
	ID   string
	Rect ui.Rect
}

// Settle puts every key on its settled rect at once and drops the keys on
// their way out. It is what a list calls when it is hidden or when it must
// measure at rest; it also ends the motion under reduced settings.
func (a *Animator) Settle() {
	if a == nil {
		return
	}
	for id, s := range a.slots {
		if s.exiting {
			delete(a.slots, id)
			continue
		}
		s.dx.finish(0)
		s.dy.finish(0)
		s.fade.finish(1)
		s.publish()
	}
	a.exits = nil
	if a.loop != nil {
		a.loop.Stop()
	}
}

// step advances every key to now, writes the pose and opacity their rows
// paint, prunes the keys that finished leaving, and reports whether anything
// still moves.
func (a *Animator) step(now time.Time) bool {
	a.last = now
	reduce := a.reduce()
	moving := false
	for id, s := range a.slots {
		changed := false
		changed = s.dx.advance(now, reduce) || changed
		changed = s.dy.advance(now, reduce) || changed
		changed = s.fade.advance(now, reduce) || changed
		if changed {
			s.publish()
		}
		if s.moving() {
			moving = true
			continue
		}
		if s.exiting {
			delete(a.slots, id)
		}
	}
	if !moving {
		// The exits that finished are gone; the list's own order is clean.
		if len(a.exits) > 0 {
			kept := a.exits[:0]
			for _, id := range a.exits {
				if _, ok := a.slots[id]; ok {
					kept = append(kept, id)
				}
			}
			a.exits = kept
		}
	}
	return moving
}

// now is the frame's time where Set runs in the window, or the last frame's
// time for a call between frames (a test or a prune). A list with no frame
// yet starts at once.
func (a *Animator) now() time.Time {
	if c, ok := currentWindow(); ok {
		return c.Now()
	}
	return a.last
}

// reduce reports whether the desktop asks for less motion, read without
// subscribing the caller's component to the preference.
func (a *Animator) reduce() bool {
	c, ok := currentWindow()
	if !ok {
		return false
	}
	return ui.Untrack(func() bool { return c.Preferences().ReduceMotion })
}

// currentWindow is ui.Current with a false rather than a panic outside it, for
// Set called between frames.
func currentWindow() (c *ui.Context, ok bool) {
	defer func() {
		if recover() != nil {
			c, ok = nil, false
		}
	}()
	return ui.Current(), true
}

// publish writes the values the row paints this frame. The signals are
// compared before they wake anything, so a frame where a key did not move
// costs no paint.
func (s *slot) publish() {
	s.pose.Set(style.Transform{X: s.dx.value, Y: s.dy.value})
	s.opacity.Set(s.fade.value)
}

// moving reports whether any axis of s still moves.
func (s *slot) moving() bool {
	return s.dx.moving || s.dy.moving || s.fade.moving
}

// driver is one animated scalar: an offset from a settled rect, or an
// opacity. It carries either a tween from the shared tokens or the house
// spring, so a duration animation restarts from where the value shows and a
// spring keeps its velocity through a retarget.
type driver struct {
	value float32
	to    float32

	moving bool
	// The tween: from at began, over duration, along ease.
	from     float32
	began    time.Time
	duration time.Duration
	ease     ui.Easing
	// The spring, when the animation has no duration.
	spring    motion.Spring
	useSpring bool
}

// start heads the value for to from from, as a says, and reports whether it
// moves. A new target on the way restarts a tween from where the value shows
// — a list row is not under the pointer, so it has no velocity to carry — and
// keeps a spring's velocity, which is what a spring is for.
func (d *driver) start(from, to float32, a ui.Animation, now time.Time, reduce bool) bool {
	d.value = from
	d.to = to
	if reduce {
		d.finish(to)
		return false
	}
	if from == to && !d.moving {
		d.finish(to)
		return false
	}
	if a.Duration > 0 {
		d.useSpring = false
		d.from = from
		d.began = now
		d.duration = a.Duration
		d.ease = a.Ease
		if d.ease == nil {
			d.ease = ui.EaseOut
		}
		d.moving = from != to
		if !d.moving {
			d.value = to
		}
		return d.moving
	}
	if d.useSpring && d.moving {
		// A spring keeps its velocity through a retarget: advance it to now,
		// move its value to where the key shows, and aim it at the new place.
		d.spring.Advance(now)
		d.spring.Value, d.spring.Target, d.spring.At = from, to, now
		d.value = from
		d.moving = from != to || d.spring.Velocity != 0
		return d.moving
	}
	d.useSpring = true
	d.spring = motion.Spring{Value: from, Target: to, At: now}
	d.moving = from != to
	if !d.moving {
		d.value = to
	}
	return d.moving
}

// advance moves the value to now and reports whether it changed. With less
// motion it goes to its target at once.
func (d *driver) advance(now time.Time, reduce bool) bool {
	if !d.moving {
		return false
	}
	if reduce {
		changed := d.value != d.to
		d.finish(d.to)
		return changed
	}
	before := d.value
	if d.useSpring {
		d.spring.Advance(now)
		d.value = d.spring.Value
		if d.spring.Landed() {
			d.finish(d.to)
		}
	} else {
		tw := motion.Tween{From: d.from, To: d.to, Start: d.began, Duration: d.duration, Curve: d.ease}
		d.value = tw.At(now)
		if tw.Done(now) {
			d.finish(d.to)
		}
	}
	return d.value != before
}

// finish puts the value at v, at rest.
func (d *driver) finish(v float32) {
	d.value, d.to = v, v
	d.moving = false
	d.useSpring = false
	d.spring = motion.Spring{}
}
