package layout_test

import (
	"fmt"
	"math"
	"slices"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/motion/layout"
)

const (
	sceneW float32 = 420
	sceneH float32 = 600

	rowW   float32 = 200
	rowH   float32 = 40
	rowGap float32 = 20
	pitch          = rowH + rowGap
)

// scene is one window's list: the animator, the signal a data change writes,
// and the rows the view made, labelled by id.
type scene struct {
	t      *testing.T
	anim   *layout.Animator
	opts   layout.Options
	items  *ui.Signal[[]layout.Item]
	rows   map[string]ui.Element
	builds int
	tt     *ui.Tester
}

// newScene makes a window whose view lays the list out absolutely and poses
// each row from the animator. The view reads a signal, so a data change
// rebuilds it once; animation frames do not.
func newScene(t *testing.T, topts ui.TesterOptions, lopts layout.Options, items ...layout.Item) *scene {
	t.Helper()
	sc := &scene{
		t:     t,
		opts:  lopts,
		items: ui.NewSignalFunc(clone(items), slices.Equal),
		rows:  map[string]ui.Element{},
	}
	sc.tt = ui.NewTesterWith(func() {
		if sc.anim == nil {
			sc.anim = layout.New(sc.opts)
		}
		// Dynamic tracks the items signal, so a data change builds the rows
		// once and animation frames build nothing.
		ui.Dynamic(func() {
			sc.builds++
			list := sc.items.Get()
			sc.anim.Set(list)
			sc.rows = make(map[string]ui.Element, len(list))
			for _, item := range list {
				sc.rows[item.ID] = row(item, sc.anim)
			}
			for _, ex := range sc.anim.Exiting() {
				sc.rows["exit:"+ex.ID] = exitRow(ex, sc.anim)
			}
		})
	}, sceneW, sceneH, topts)
	sc.tt.SetScale(1)
	sc.tt.Frame()
	if sc.builds == 0 {
		t.Fatal("the view never ran")
	}
	return sc
}

func row(item layout.Item, a *layout.Animator) ui.Element {
	return ui.Box().Key("row:"+item.ID).Label(item.ID).Style(
		s.Position(s.Absolute),
		s.Left(item.Rect.X), s.Top(item.Rect.Y),
		s.Width(item.Rect.W), s.Height(item.Rect.H),
		s.Radius(4),
		s.Background(s.RGB(80, 130, 200)),
	).Style(ui.LivePose(a.Pose(item.ID))).
		Style(ui.LiveOpacity(a.Opacity(item.ID)))
}

// exitRow draws a removed key where it froze: a static rect, fading out.
func exitRow(ex layout.Exit, a *layout.Animator) ui.Element {
	return ui.Box().Key("exit:"+ex.ID).Label("exit:"+ex.ID).Style(
		s.Position(s.Absolute),
		s.Left(ex.Rect.X), s.Top(ex.Rect.Y),
		s.Width(ex.Rect.W), s.Height(ex.Rect.H),
		s.Radius(4),
		s.Background(s.RGB(200, 80, 80)),
	).Style(ui.LiveOpacity(a.Opacity(ex.ID)))
}

func clone(items []layout.Item) []layout.Item {
	return append([]layout.Item(nil), items...)
}

// setItems writes the layout, which rebuilds the view once and retargets the
// animator, then runs the frame that carries the change.
func (sc *scene) setItems(items ...layout.Item) {
	sc.t.Helper()
	sc.items.Set(clone(items))
	sc.tt.Frame()
}

// shown is where a row paints this frame, pose included.
func (sc *scene) shown(id string) ui.Rect {
	sc.t.Helper()
	r, ok := sc.tt.Find(id)
	if !ok {
		sc.t.Fatalf("no row %q; the view shows %v", id, sc.labels())
	}
	return r
}

func (sc *scene) labels() []string {
	out := make([]string, 0, len(sc.rows))
	for id := range sc.rows {
		out = append(out, id)
	}
	return out
}

// settle runs frames until nothing moves, failing if motion never ends.
func (sc *scene) settle() {
	sc.t.Helper()
	for i := 0; sc.anim.Moving(); i++ {
		if i == 60 {
			sc.t.Fatalf("still moving after 60 frames (builds %d)", sc.builds)
		}
		sc.tt.Frame()
	}
}

func (sc *scene) y(id string) float32 { return sc.shown(id).Y }

func rectAt(y float32) ui.Rect { return ui.Rect{X: 10, Y: y, W: rowW, H: rowH} }

func item(id string, y float32) layout.Item { return layout.Item{ID: id, Rect: rectAt(y)} }

func near(a, b float32) bool { return math.Abs(float64(a-b)) <= 0.5 }

// A reorder moves both keys from where they showed to their new places, with
// no reversal and no overshoot, and rests exactly there with no frame asked
// for afterwards.
func TestReorderGlidesAndSettles(t *testing.T) {
	sc := newScene(t, ui.TesterOptions{}, layout.Options{}, item("a", 0), item("b", pitch))
	if y := sc.y("a"); !near(y, 0) {
		t.Fatalf("a starts at %v, want 0", y)
	}
	if y := sc.y("b"); !near(y, pitch) {
		t.Fatalf("b starts at %v, want %v", y, pitch)
	}

	sc.setItems(item("b", 0), item("a", pitch))

	ya, yb := sc.y("a"), sc.y("b")
	if ya <= 0 || ya >= pitch || yb <= 0 || yb >= pitch {
		t.Fatalf("one frame in, a is at %v and b at %v, both should be between 0 and %v", ya, yb, pitch)
	}
	prevA, prevB := ya, yb
	frames := 0
	for sc.anim.Moving() {
		if frames == 40 {
			t.Fatalf("still moving after 40 frames, a at %v and b at %v", ya, yb)
		}
		sc.tt.Frame()
		frames++
		ya, yb = sc.y("a"), sc.y("b")
		if ya < prevA-1e-3 {
			t.Fatalf("frame %d: a reversed, %v to %v", frames, prevA, ya)
		}
		if yb > prevB+1e-3 {
			t.Fatalf("frame %d: b reversed, %v to %v", frames, prevB, yb)
		}
		if ya < -0.5 || ya > pitch+0.5 || yb < -0.5 || yb > pitch+0.5 {
			t.Fatalf("frame %d: overshoot, a at %v and b at %v", frames, ya, yb)
		}
		prevA, prevB = ya, yb
	}
	if !near(ya, pitch) || !near(yb, 0) {
		t.Fatalf("settled at a %v and b %v, want %v and 0", ya, yb, pitch)
	}
	if frames > 20 {
		t.Fatalf("a 180 ms reorder took %d frames", frames)
	}

	// One settle: no second slide and no frames after it.
	for range 5 {
		sc.tt.Frame()
	}
	if y := sc.y("a"); !near(y, pitch) {
		t.Fatalf("a moved again after settling: %v", y)
	}
	if y := sc.y("b"); !near(y, 0) {
		t.Fatalf("b moved again after settling: %v", y)
	}
	if sc.tt.Animating() || sc.tt.FrameRequested() {
		t.Fatal("a settled list still asks for frames")
	}
	if sc.anim.Moving() {
		t.Fatal("Moving is true after the reorder settled")
	}
}

// Inserting a row opens the rows below it and fades the new one in; deleting
// it closes the gap while it fades where it froze, then the next Set drops it.
func TestInsertPushesAndDeleteClosesTheGap(t *testing.T) {
	sc := newScene(t, ui.TesterOptions{}, layout.Options{}, item("a", 0), item("c", pitch))

	sc.setItems(item("a", 0), item("b", pitch), item("c", 2*pitch))
	if gap := sc.anim.Gap("c"); gap <= 0 {
		t.Fatalf("inserting b left c's gap %v, want an open positive gap", gap)
	}
	if y := sc.y("c"); y <= pitch {
		t.Fatalf("c is at %v one frame in, it has not started down from %v", y, pitch)
	}
	if op := sc.anim.Opacity("b").Peek(); op < 0 || op >= 1 {
		t.Fatalf("b enters at opacity %v, want under 1 then 1", op)
	}
	first := sc.anim.Opacity("b").Peek()
	sc.tt.Frame()
	if op := sc.anim.Opacity("b").Peek(); op <= first {
		t.Fatalf("b's entrance stopped: %v then %v", first, op)
	}

	sc.settle()
	if y := sc.y("c"); !near(y, 2*pitch) {
		t.Fatalf("c settled at %v, want %v", y, 2*pitch)
	}
	if gap := sc.anim.Gap("c"); gap != 0 {
		t.Fatalf("c's gap settled at %v, want 0", gap)
	}
	if op := sc.anim.Opacity("b").Peek(); op != 1 {
		t.Fatalf("b settled at opacity %v, want 1", op)
	}

	// Removing b: c is pulled up, so the gap reads negative and closes.
	sc.setItems(item("a", 0), item("c", pitch))
	if gap := sc.anim.Gap("c"); gap >= 0 {
		t.Fatalf("deleting b left c's gap %v, want a closing negative gap", gap)
	}
	exits := sc.anim.Exiting()
	if len(exits) != 1 || exits[0].ID != "b" {
		t.Fatalf("exiting %v, want just b", exits)
	}
	if y := sc.y("c"); y <= pitch {
		t.Fatalf("c is at %v one frame in, it has not started up from %v", y, 2*pitch)
	}
	if _, ok := sc.tt.Find("exit:b"); !ok {
		t.Fatal("the view does not show b on its way out")
	}
	if op := sc.anim.Opacity("b").Peek(); op <= 0 || op >= 1 {
		t.Fatalf("b leaves at opacity %v, want between 0 and 1", op)
	}

	sc.settle()
	if y := sc.y("c"); !near(y, pitch) {
		t.Fatalf("c settled at %v, want %v", y, pitch)
	}
	if gap := sc.anim.Gap("c"); gap != 0 {
		t.Fatalf("c's gap settled at %v, want 0", gap)
	}
	// The exit fades to nothing and is dropped: no key piles up behind a
	// list that keeps removing rows.
	if exits := sc.anim.Exiting(); len(exits) != 0 {
		t.Fatalf("settled exit still listed: %v", exits)
	}
	if got := sc.anim.Place("b"); got != (ui.Rect{}) {
		t.Fatalf("dropped key still places at %v", got)
	}
	if op := sc.anim.Opacity("b"); op != nil {
		t.Fatal("dropped key still has an opacity")
	}
}

// The same id is the same animation across updates: retargeting mid-glide
// carries on from where the row shows, and an id that was not there before
// enters rather than jumping.
func TestStableKeysKeepTheirAnimation(t *testing.T) {
	sc := newScene(t, ui.TesterOptions{}, layout.Options{}, item("a", 0), item("b", pitch))
	pose := sc.anim.Pose("a")

	sc.setItems(item("b", 0), item("a", pitch))
	if got := sc.anim.Pose("a"); got != pose {
		t.Fatal("a's paint-time pose was remade for the same id")
	}
	sc.tt.Frame()
	sc.tt.Frame()

	// Retarget a on its way down, to further down. It must carry on from
	// where it shows, not restart from its old place or snap to the target.
	before := sc.y("a")
	sc.setItems(item("b", 0), item("a", 2*pitch))
	after := sc.y("a")
	if after < before-1e-3 {
		t.Fatalf("a reversed on retarget: %v then %v", before, after)
	}
	if after >= 2*pitch {
		t.Fatalf("a snapped to its new target on retarget: %v", after)
	}
	if after-before > (2*pitch-before)/2 {
		t.Fatalf("a jumped %v on retarget (from %v to %v)", after-before, before, after)
	}
	if got := sc.anim.Pose("a"); got != pose {
		t.Fatal("a's paint-time pose was remade on retarget")
	}
	sc.settle()
	if y := sc.y("a"); !near(y, 2*pitch) {
		t.Fatalf("a settled at %v, want %v", y, 2*pitch)
	}

	// A new id enters: it has a row from its first frame, at its target, and
	// its opacity rises to 1.
	sc.setItems(item("b", 0), item("a", 2*pitch), item("c", 3*pitch))
	if y := sc.y("c"); !near(y, 3*pitch) {
		t.Fatalf("c enters at %v, want its settled %v", y, 3*pitch)
	}
	if op := sc.anim.Opacity("c").Peek(); op >= 1 {
		t.Fatalf("c enters fully opaque (%v)", op)
	}
	sc.settle()
	if op := sc.anim.Opacity("c").Peek(); op != 1 {
		t.Fatalf("c settled at opacity %v, want 1", op)
	}
}

// Under Reduce Motion every key jumps to its new place and any entrance or
// exit is over at once, leaving no frame loop behind.
func TestReducedMotionJumps(t *testing.T) {
	sc := newScene(t, ui.TesterOptions{ReduceMotion: true}, layout.Options{}, item("a", 0), item("c", pitch))

	sc.setItems(item("a", 0), item("b", pitch), item("c", 2*pitch))
	if y := sc.y("c"); !near(y, 2*pitch) {
		t.Fatalf("with less motion c is at %v, want %v at once", y, 2*pitch)
	}
	if op := sc.anim.Opacity("b").Peek(); op != 1 {
		t.Fatalf("with less motion b is at opacity %v, want 1 at once", op)
	}
	if sc.anim.Moving() {
		t.Fatal("with less motion the animator is still moving")
	}
	if sc.tt.Animating() || sc.tt.FrameRequested() {
		t.Fatal("with less motion the window asks for frames")
	}

	sc.setItems(item("a", 0), item("c", pitch))
	if y := sc.y("c"); !near(y, pitch) {
		t.Fatalf("with less motion c is at %v, want %v at once", y, pitch)
	}
	if exits := sc.anim.Exiting(); len(exits) != 0 {
		t.Fatalf("with less motion %v are still exiting", exits)
	}
	if op := sc.anim.Opacity("b"); op != nil {
		t.Fatal("with less motion b is still fading")
	}
	if gap := sc.anim.Gap("c"); gap != 0 {
		t.Fatalf("with less motion c's gap is %v, want 0", gap)
	}
}

// Forty rows reorder, leave and come back without the animator growing
// without bound and without leaving a frame loop running at rest.
func TestFortyItemsStayBounded(t *testing.T) {
	const n = 40
	mk := func(ids []string) []layout.Item {
		out := make([]layout.Item, len(ids))
		for i, id := range ids {
			out[i] = item(id, float32(i)*pitch)
		}
		return out
	}
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("r%02d", i)
	}
	sc := newScene(t, ui.TesterOptions{}, layout.Options{}, mk(ids)...)
	if got := len(sc.anim.Keys()); got != n {
		t.Fatalf("%d keys at first, want %d", got, n)
	}

	// Move the last row to the front and back.
	moved := append([]string{ids[n-1]}, ids[:n-1]...)
	sc.setItems(mk(moved)...)
	sc.settle()
	if got := len(sc.anim.Keys()); got != n {
		t.Fatalf("%d keys after a reorder, want %d", got, n)
	}
	if sc.tt.Animating() || sc.tt.FrameRequested() {
		t.Fatal("40 reordered rows still ask for frames at rest")
	}

	// Remove half, let the gaps close, then prune them.
	half := mk(ids[:n/2])
	sc.setItems(half...)
	sc.settle()
	if got := len(sc.anim.Exiting()); got != 0 {
		t.Fatalf("%d exits survived the settle", got)
	}
	if got := len(sc.anim.Keys()); got != n/2 {
		t.Fatalf("%d keys after the delete, want %d", got, n/2)
	}
	for _, id := range ids[n/2:] {
		if got := sc.anim.Place(id); got != (ui.Rect{}) {
			t.Fatalf("deleted key %q still places at %v", id, got)
		}
	}

	// Bring them all back.
	sc.setItems(mk(ids)...)
	sc.settle()
	if got := len(sc.anim.Keys()); got != n {
		t.Fatalf("%d keys after the re-add, want %d", got, n)
	}
	if sc.anim.Moving() || sc.tt.Animating() || sc.tt.FrameRequested() {
		t.Fatal("the 40-row list is not at rest")
	}
}

// Animation frames move rows at paint: the view body does not run, no node is
// made, and nothing is measured or arranged anew.
func TestAnimationFramesDoNotRebuildTheView(t *testing.T) {
	sc := newScene(t, ui.TesterOptions{}, layout.Options{},
		item("a", 0), item("b", pitch), item("c", 2*pitch))

	sc.setItems(item("c", 0), item("b", pitch), item("a", 2*pitch))
	builds := sc.builds
	before := sc.tt.Stats()
	from := sc.y("a")

	for i := 0; sc.anim.Moving(); i++ {
		if i == 40 {
			t.Fatal("the reorder never settled")
		}
		sc.tt.Frame()
		if sc.builds != builds {
			t.Fatalf("frame %d rebuilt the view: %d builds, was %d", i, sc.builds, builds)
		}
		after := sc.tt.Stats()
		if after.Made != before.Made {
			t.Fatalf("frame %d made %d nodes", i, after.Made-before.Made)
		}
		if after.Measured != before.Measured || after.Arranged != before.Arranged {
			t.Fatalf("frame %d measured %d and arranged %d nodes", i,
				after.Measured-before.Measured, after.Arranged-before.Arranged)
		}
		before = after
	}
	if to := sc.y("a"); near(from, to) {
		t.Fatalf("a did not move at paint: %v then %v", from, to)
	}
	if !near(sc.y("a"), 2*pitch) {
		t.Fatalf("a ends at %v, want %v", sc.y("a"), 2*pitch)
	}
}

// A horizontal list reads its gap along X, which is what a tab strip's
// avoidance arithmetic needs.
func TestHorizontalGapFollowsX(t *testing.T) {
	tab := func(id string, x float32) layout.Item {
		return layout.Item{ID: id, Rect: ui.Rect{X: x, Y: 0, W: 100, H: 30}}
	}
	sc := newScene(t, ui.TesterOptions{}, layout.Options{Axis: layout.Horizontal},
		tab("a", 0), tab("b", 120))

	sc.setItems(tab("a", 0), tab("m", 120), tab("b", 240))
	if gap := sc.anim.Gap("b"); gap <= 0 {
		t.Fatalf("inserting m left b's gap %v, want an open positive gap", gap)
	}
	if x := sc.shown("b").X; x <= 120 {
		t.Fatalf("b is at x %v one frame in, it has not started right from 120", x)
	}
	sc.settle()
	if x := sc.shown("b").X; !near(x, 240) {
		t.Fatalf("b settled at x %v, want 240", x)
	}
	if gap := sc.anim.Gap("b"); gap != 0 {
		t.Fatalf("b's gap settled at %v, want 0", gap)
	}

	sc.setItems(tab("a", 0), tab("b", 120))
	if gap := sc.anim.Gap("b"); gap >= 0 {
		t.Fatalf("deleting m left b's gap %v, want a closing negative gap", gap)
	}
}

// Settle drops the motion where it is: every key lands on its settled rect at
// once, the keys leaving are gone, and no frame is asked for.
func TestSettleJumpsAndStops(t *testing.T) {
	sc := newScene(t, ui.TesterOptions{}, layout.Options{}, item("a", 0), item("b", pitch))
	sc.setItems(item("b", 0), item("a", pitch))
	sc.tt.Frame()

	sc.anim.Settle()
	if y := sc.anim.Place("a").Y; !near(y, pitch) {
		t.Fatalf("Settle left a at %v, want %v", y, pitch)
	}
	if y := sc.anim.Place("b").Y; !near(y, 0) {
		t.Fatalf("Settle left b at %v, want 0", y)
	}
	if sc.anim.Moving() {
		t.Fatal("Moving is true after Settle")
	}
	// One frame paints the jump; after it the window rests.
	sc.tt.Frame()
	if sc.tt.Animating() || sc.tt.FrameRequested() {
		t.Fatal("the window asks for frames after Settle")
	}
	if y := sc.y("a"); !near(y, pitch) {
		t.Fatalf("after the frame Settle left a at %v, want %v", y, pitch)
	}
}
