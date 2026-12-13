package draglayer_test

import (
	"image/color"
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/shell/contract"
	overlayhost "github.com/wheregrassdreams/tarn/internal/shell/overlay/host"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
	draglayer "github.com/wheregrassdreams/tarn/internal/ui/drag/layer"
)

const (
	windowW float32 = 800
	windowH float32 = 600

	sourceX float32 = 20
	sourceY float32 = 10
	sourceW float32 = 160
	sourceH float32 = 28

	bandH float32 = 40
)

// testWindow is one window's page, clipped tab band, drop target and drag
// layer. The page is the one drop surface, as a strip's bar is.
type testWindow struct {
	host  *overlayhost.Host
	layer *draglayer.Layer

	source ui.Element

	carried    dnd.Carried
	targetRect ui.Rect

	mainClicks   int
	sourceClicks int
	targetClicks int
}

func (w *testWindow) setUpCarry() {
	w.carried = dnd.Carried{
		Item: dnd.Item{Kind: dnd.Tab, ID: "tab-1", Label: "Note 01", Tab: "tab-1"},
		From: dnd.FromTabs,
	}
}

// newTestWindow builds the window. opts carries reduced motion, which the
// tester turns on from the first frame.
func newTestWindow(t *testing.T, opts ui.TesterOptions) (*testWindow, *ui.Tester) {
	t.Helper()
	w := &testWindow{host: overlayhost.New()}
	w.setUpCarry()
	tt := ui.NewTesterWith(func() {
		w.layer = draglayer.New(overlayhost.NewDragSurface(w.host))

		// The page is the drop surface: the strip's bar plays this part, taking
		// every move and the release while a pill is carried. It is the branch
		// holding the band and the target row, as a workbench holds a strip and
		// the rows it drops on.
		page := ui.Box().Label("Main").Style(
			s.Position(s.Absolute),
			s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
			s.Background(s.RGB(30, 60, 120)),
		).OnClick(func() { w.mainClicks++ })
		page.OnDragMove(func(_ dnd.Carried, at ui.Point) { w.layer.Move(at) })
		page.OnDrop(func(_ dnd.Carried, _ ui.Point) { w.layer.Drop(w.targetRect) })
		page.Children(func() {
			// A 40-DIP band that clips its children, as the strip's row does. A
			// ghost made its child would be cut at y=40.
			ui.Box().Label("Band").Style(
				s.Position(s.Absolute),
				s.Left(0), s.Top(0), s.Right(0), s.Height(bandH),
				s.Background(s.RGB(90, 90, 90)),
				s.Overflow(s.Clip),
			).Children(func() {
				w.source = ui.Box().Label("Source").Style(
					s.Position(s.Absolute),
					s.Left(sourceX), s.Top(sourceY), s.Width(sourceW), s.Height(sourceH),
					s.Background(s.RGB(255, 255, 255)),
				).Style(ui.LiveOpacity(w.layer.SourceOpacity())).
					OnClick(func() { w.sourceClicks++ })
				w.source.Drag(w.carried)
				w.source.OnDragging(func(on bool) {
					if on {
						w.layer.Begin(drawGhost, w.source.Bounds(), w.carried)
					}
				})
			})

			// The place a drop lands: a row the strip would lay out at the gap.
			ui.Box().Label("Target row").Style(
				s.Position(s.Absolute),
				s.Left(300), s.Top(320), s.Width(sourceW), s.Height(sourceH),
				s.Background(s.RGB(40, 200, 100)),
			).OnClick(func() { w.targetClicks++ })
		})

		// As a window composes them: the host layer above the page, then the
		// drag layer's settle loop.
		w.host.Bind()
		w.layer.Render()
	}, windowW, windowH, opts)
	tt.SetScale(1)
	tt.Frame()
	target, ok := tt.Find("Target row")
	if !ok {
		t.Fatalf("no target row among %v", tt.Texts())
	}
	w.targetRect = ui.Rect{X: target.X, Y: target.Y, W: target.W, H: target.H}
	return w, tt
}

// drawGhost paints the lifted pill. The layer already sized and posed ghost.
func drawGhost(ghost ui.Element) {
	ghost.Style(s.Background(s.RGB(250, 120, 20)))
}

func rectOf(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no element labelled %q among %v", label, tt.Texts())
	}
	return r
}

func colorOf(r, g, b uint8) color.RGBA { return color.RGBA{R: r, G: g, B: b, A: 255} }

func near(a, b float32) bool { return math.Abs(float64(a-b)) <= 1 }

var (
	sourceAt  = ui.Point{X: sourceX + sourceW/2, Y: sourceY + sourceH/2}
	firstMove = ui.Point{X: sourceAt.X, Y: sourceAt.Y + 12}
)

// startDrag presses the source, crosses the drag threshold, then moves to at.
// It returns the source's rect before the drag.
func startDrag(t *testing.T, tt *ui.Tester, at ui.Point) ui.Rect {
	t.Helper()
	src := rectOf(t, tt, "Source")
	tt.Press(src.Center(), 0)
	tt.MoveTo(firstMove)
	tt.MoveTo(at)
	// The ghost follows with the house spring; let it arrive.
	tt.Advance(250 * time.Millisecond)
	return src
}

// TestGhostAppearsOnBeginAndFollowsThePointer is the ghost's contract: a
// source starts a drag, the ghost shows at the source, follows the pointer at
// paint time, paints above the page and outside the clipped band, and the
// source keeps its place with only its opacity changed.
func TestGhostAppearsOnBeginAndFollowsThePointer(t *testing.T) {
	w, tt := newTestWindow(t, ui.TesterOptions{})
	defer tt.Close()

	if w.layer.Active().Get() {
		t.Fatal("a fresh layer is carrying")
	}
	if w.host.Len() != 0 {
		t.Fatalf("a fresh layer has %d overlay entries", w.host.Len())
	}

	// Move so the ghost straddles the band's bottom edge: y=30..58. A ghost
	// built inside the clipped band would lose everything below 40.
	destination := ui.Point{X: 420, Y: 44}
	src := startDrag(t, tt, destination)

	if !w.layer.Active().Get() {
		t.Fatal("the drag did not start")
	}
	ghost := rectOf(t, tt, draglayer.GhostID)
	wantX := destination.X - src.W/2
	wantY := destination.Y - src.H/2
	if !near(ghost.X, wantX) || !near(ghost.Y, wantY) {
		t.Fatalf("ghost = %v, want %.1f,%.1f: it does not follow the pointer", ghost, wantX, wantY)
	}
	if math.Abs(float64(ghost.W-sourceW)) > 0.05 || math.Abs(float64(ghost.H-sourceH)) > 0.05 {
		t.Fatalf("ghost = %v, want the source's %vx%v", ghost, sourceW, sourceH)
	}
	if ghost.Y >= bandH || ghost.Y+ghost.H <= bandH {
		t.Fatalf("ghost = %v does not straddle the band edge %.0f", ghost, bandH)
	}

	// It is above the page and not clipped by the band: it paints on both
	// sides of the band's edge.
	mid := ui.Point{X: ghost.X + ghost.W/2, Y: ghost.Y + ghost.H/2}
	if got := tt.Image().RGBAAt(int(ghost.X+ghost.W/2), int(ghost.Y+4)); got != colorOf(250, 120, 20) {
		t.Fatalf("the ghost does not paint inside the band at (%v): %v", mid, got)
	}
	if got := tt.Image().RGBAAt(int(ghost.X+ghost.W/2), int(ghost.Y+ghost.H-4)); got != colorOf(250, 120, 20) {
		t.Fatalf("the ghost is clipped at the band edge: %v", got)
	}

	// The source did not move; only its opacity changed.
	after := rectOf(t, tt, "Source")
	if after != src {
		t.Fatalf("the source moved from %v to %v during the carry", src, after)
	}
	if got := w.layer.SourceOpacity().Get(); !near(got, draglayer.CarriedOpacity) {
		t.Fatalf("source opacity = %v, want %v", got, draglayer.CarriedOpacity)
	}
	if got := tt.Image().RGBAAt(int(sourceAt.X), int(sourceAt.Y)); got.R > 220 {
		t.Fatalf("the source still paints at full strength while carried: %v", got)
	}

	// The readers follow the same drag.
	if got := w.layer.Carried().Get(); got != w.carried {
		t.Fatalf("carried = %+v, want %+v", got, w.carried)
	}
	if got := w.layer.Pointer().Get(); got != destination {
		t.Fatalf("pointer = %v, want %v", got, destination)
	}
	entries := w.host.Entries()
	if len(entries) != 1 {
		t.Fatalf("the ghost is not one overlay entry: %d", len(entries))
	}
	if entries[0].Layer != contract.LayerDrag {
		t.Fatalf("the ghost is on layer %v, want LayerDrag above every overlay", entries[0].Layer)
	}
}

// TestEmptyHostPassesInputAndGhostTakesNoPointer: the empty host leaves the
// page interactive, and a ghost is a picture, not a hit target.
func TestEmptyHostPassesInputAndGhostTakesNoPointer(t *testing.T) {
	w, tt := newTestWindow(t, ui.TesterOptions{})
	defer tt.Close()

	// With nothing carried, the host is transparent to the page.
	if err := tt.Click("Source"); err != nil {
		t.Fatal(err)
	}
	if w.sourceClicks != 1 {
		t.Fatalf("source clicks = %d, want 1 under an empty host", w.sourceClicks)
	}
	tt.ClickAt(ui.Point{X: 600, Y: 500})
	if w.mainClicks != 1 {
		t.Fatalf("page clicks = %d, want 1 under an empty host", w.mainClicks)
	}
	if w.host.Len() != 0 {
		t.Fatalf("the click opened %d overlay entries", w.host.Len())
	}

	// Carry the pill over the target row, then let go. The ghost settles on
	// the row; the row is still the element that takes a press there.
	startDrag(t, tt, w.targetRect.Center())
	tt.Release(w.targetRect.Center())
	if _, ok := tt.Find(draglayer.GhostID); !ok {
		t.Fatal("the ghost is not settling over the target row")
	}
	mainClicks := w.mainClicks
	tt.ClickAt(w.targetRect.Center())
	if w.targetClicks != 1 {
		t.Fatalf("target clicks = %d, want 1: the ghost swallowed the press", w.targetClicks)
	}
	if w.mainClicks != mainClicks {
		t.Fatalf("the ghost's press reached the page instead of the row: %d -> %d", mainClicks, w.mainClicks)
	}
}

// TestDropSettlesToTheTargetRowAndHides: a drop carries the ghost from the
// hand to the named rect, the first frame starts at the ghost's last place (not
// x=0), the target row does not move, and the source returns.
func TestDropSettlesToTheTargetRowAndHides(t *testing.T) {
	w, tt := newTestWindow(t, ui.TesterOptions{})
	defer tt.Close()

	startDrag(t, tt, ui.Point{X: 620, Y: 180})
	last := rectOf(t, tt, draglayer.GhostID)
	target := rectOf(t, tt, "Target row")
	if target != w.targetRect {
		t.Fatalf("target row = %v, want %v", target, w.targetRect)
	}

	tt.Release(ui.Point{X: 620, Y: 180})
	first, ok := tt.Find(draglayer.GhostID)
	if !ok {
		t.Fatal("the ghost vanished instead of settling to the drop target")
	}
	// The first painted frame is one refresh into the settle: it must be on
	// the way from the hand to the target, not at the origin and not already
	// there.
	if first.X > last.X+1 || first.X < target.X-1 || first.Y < last.Y-1 || first.Y > target.Y+1 {
		t.Fatalf("the settle jumps from %v to %v, want a frame on the way to %v", last, first, target)
	}
	if first.X == 0 || first.Y == 0 {
		t.Fatalf("the settle started at the origin: %v", first)
	}
	if math.Abs(float64(first.X-last.X))+math.Abs(float64(first.Y-last.Y)) >=
		math.Abs(float64(last.X-target.X))+math.Abs(float64(last.Y-target.Y)) {
		t.Fatalf("the first settle frame %v is already at the target, from %v", first, last)
	}

	// Follow every frame of the settle: it stays between the hand and the
	// target, never jumps to x=0, and lands on the target row.
	minX, maxX := min(last.X, target.X), max(last.X, target.X)
	lastShown := first
	for range 40 {
		tt.Advance(16 * time.Millisecond)
		r, ok := tt.Find(draglayer.GhostID)
		if !ok {
			break
		}
		lastShown = r
		if r.X < minX-1 || r.X > maxX+1 {
			t.Fatalf("the settling ghost is at x=%.1f, outside %.1f..%.1f", r.X, minX, maxX)
		}
		if r.X == 0 {
			t.Fatal("the settling ghost passed through x=0")
		}
	}
	if _, ok := tt.Find(draglayer.GhostID); ok {
		t.Fatalf("the ghost did not hide after its settle: %v", lastShown)
	}
	if !near(lastShown.X, target.X) || !near(lastShown.Y, target.Y) {
		t.Fatalf("the last settled frame is %v, want the target %v", lastShown, target)
	}
	if !near(lastShown.W, target.W) || !near(lastShown.H, target.H) {
		t.Fatalf("the settled ghost is %vx%v, want %vx%v", lastShown.W, lastShown.H, target.W, target.H)
	}

	// The target row is where it was, so it can appear at its place rather
	// than travel in from x=0.
	if after := rectOf(t, tt, "Target row"); after != target {
		t.Fatalf("the target row moved from %v to %v", target, after)
	}

	if w.layer.Active().Get() {
		t.Fatal("the drag is still active after the drop")
	}
	if got := w.layer.Carried().Get(); got != (dnd.Carried{}) {
		t.Fatalf("carried = %+v after the drop, want none", got)
	}
	if w.host.Len() != 0 {
		t.Fatalf("%d overlay entries after the settle", w.host.Len())
	}
	tt.Advance(200 * time.Millisecond)
	if got := w.layer.SourceOpacity().Get(); !near(got, 1) {
		t.Fatalf("source opacity = %v after the drop, want 1", got)
	}
	if got := tt.Image().RGBAAt(int(sourceAt.X), int(sourceAt.Y)); got.R < 240 {
		t.Fatalf("the source did not return to full strength: %v", got)
	}
}

// TestReadersFollowTheDragAndCancelRestores: Active, Carried and Pointer move
// together, and Cancel takes the ghost down and puts the source back.
func TestReadersFollowTheDragAndCancelRestores(t *testing.T) {
	w, tt := newTestWindow(t, ui.TesterOptions{})
	defer tt.Close()

	src := rectOf(t, tt, "Source")
	tt.Press(src.Center(), 0)
	tt.MoveTo(firstMove)
	tt.MoveTo(ui.Point{X: 500, Y: 220})

	if !w.layer.Active().Get() {
		t.Fatal("Active is false while carrying")
	}
	if got := w.layer.Carried().Get(); got != w.carried {
		t.Fatalf("Carried = %+v, want %+v", got, w.carried)
	}
	if got := w.layer.Pointer().Get(); got != (ui.Point{X: 500, Y: 220}) {
		t.Fatalf("Pointer = %v, want the hand's 500,220", got)
	}
	if _, ok := tt.Find(draglayer.GhostID); !ok {
		t.Fatal("no ghost while carrying")
	}

	w.layer.Cancel()
	// The layer ended its picture; the toolkit's own press is ended the way
	// Escape ends a drag, so the next press starts a fresh drag.
	tt.Release(ui.Point{X: 500, Y: 220})
	if w.layer.Active().Get() {
		t.Fatal("Active is true after Cancel")
	}
	if got := w.layer.Carried().Get(); got != (dnd.Carried{}) {
		t.Fatalf("Carried = %+v after Cancel, want none", got)
	}
	if _, ok := tt.Find(draglayer.GhostID); ok {
		t.Fatal("the ghost survived Cancel")
	}
	if w.host.Len() != 0 {
		t.Fatalf("%d entries after Cancel", w.host.Len())
	}
	tt.Advance(200 * time.Millisecond)
	if got := w.layer.SourceOpacity().Get(); !near(got, 1) {
		t.Fatalf("source opacity = %v after Cancel, want 1", got)
	}

	// A settle already travelling is ended by Cancel too.
	startDrag(t, tt, ui.Point{X: 500, Y: 220})
	tt.Release(ui.Point{X: 500, Y: 220})
	if _, ok := tt.Find(draglayer.GhostID); !ok {
		t.Fatal("the second drag did not settle")
	}
	w.layer.Cancel()
	if _, ok := tt.Find(draglayer.GhostID); ok {
		t.Fatal("Cancel let the settling ghost stay up")
	}
	if w.host.Len() != 0 {
		t.Fatalf("%d entries after cancelling a settle", w.host.Len())
	}
}

// TestMultiWindowIsolation: each window has its own layer, host and readers;
// a drag in one window opens no entry and moves no reader in the other.
func TestMultiWindowIsolation(t *testing.T) {
	w1, tt1 := newTestWindow(t, ui.TesterOptions{})
	defer tt1.Close()
	w2, tt2 := newTestWindow(t, ui.TesterOptions{})
	defer tt2.Close()

	w2.carried = dnd.Carried{
		Item: dnd.Item{Kind: dnd.Note, ID: "vault/note.md", Label: "Other note"},
		From: dnd.FromTree,
	}

	startDrag(t, tt1, ui.Point{X: 500, Y: 200})
	if !w1.layer.Active().Get() || w1.host.Len() != 1 {
		t.Fatalf("window 1 did not carry: active=%v entries=%d", w1.layer.Active().Get(), w1.host.Len())
	}
	if w2.layer.Active().Get() || w2.host.Len() != 0 {
		t.Fatalf("window 1's drag leaked into window 2: active=%v entries=%d", w2.layer.Active().Get(), w2.host.Len())
	}
	if got := w2.layer.Carried().Get(); got != (dnd.Carried{}) {
		t.Fatalf("window 2 carries %+v", got)
	}

	startDrag(t, tt2, ui.Point{X: 500, Y: 200})
	if !w2.layer.Active().Get() || w2.host.Len() != 1 {
		t.Fatalf("window 2 did not carry its own drag: active=%v entries=%d", w2.layer.Active().Get(), w2.host.Len())
	}
	if got := w2.layer.Carried().Get(); got != w2.carried {
		t.Fatalf("window 2 carries %+v, want %+v", got, w2.carried)
	}
	if got := w1.layer.Carried().Get(); got != w1.carried {
		t.Fatalf("window 2's drag changed window 1's payload to %+v", got)
	}

	w1.layer.Cancel()
	if w1.layer.Active().Get() || w1.host.Len() != 0 {
		t.Fatalf("window 1 did not cancel: active=%v entries=%d", w1.layer.Active().Get(), w1.host.Len())
	}
	if !w2.layer.Active().Get() || w2.host.Len() != 1 {
		t.Fatalf("window 1's cancel ended window 2's drag: active=%v entries=%d", w2.layer.Active().Get(), w2.host.Len())
	}
	w2.layer.Cancel()
}

// TestReducedMotionJumps: with less motion asked for, the ghost reaches the
// pointer and the drop target without travelling, and leaves at once.
func TestReducedMotionJumps(t *testing.T) {
	w, tt := newTestWindow(t, ui.TesterOptions{ReduceMotion: true})
	defer tt.Close()

	src := rectOf(t, tt, "Source")
	tt.Press(src.Center(), 0)
	tt.MoveTo(firstMove)
	destination := ui.Point{X: 560, Y: 240}
	tt.MoveTo(destination)

	ghost := rectOf(t, tt, draglayer.GhostID)
	wantX := destination.X - src.W/2
	wantY := destination.Y - src.H/2
	if !near(ghost.X, wantX) || !near(ghost.Y, wantY) {
		t.Fatalf("reduced-motion ghost = %v, want the pointer's place %.1f,%.1f at once", ghost, wantX, wantY)
	}

	tt.Release(destination)
	// The first frame lands it on the target; the next one takes it down.
	tt.Frame()
	if r, ok := tt.Find(draglayer.GhostID); ok {
		if !near(r.X, w.targetRect.X) || !near(r.Y, w.targetRect.Y) {
			t.Fatalf("reduced-motion settle passed through %v, want the target %v", r, w.targetRect)
		}
		tt.Frame()
	}
	if _, ok := tt.Find(draglayer.GhostID); ok {
		t.Fatal("the reduced-motion ghost did not hide")
	}
	if w.host.Len() != 0 {
		t.Fatalf("%d entries after a reduced-motion drop", w.host.Len())
	}
	if w.layer.Active().Get() {
		t.Fatal("a reduced-motion drop left the layer active")
	}
}

// TestHostClosingEndsTheDrag: the surface owns the entry's lifetime too. When
// the window takes the overlay layer away, the layer clears its readers, the
// ghost and the source without being asked to hide an entry that is gone.
func TestHostClosingEndsTheDrag(t *testing.T) {
	w, tt := newTestWindow(t, ui.TesterOptions{})
	defer tt.Close()

	startDrag(t, tt, ui.Point{X: 500, Y: 200})
	if !w.layer.Active().Get() {
		t.Fatal("the drag did not start")
	}
	w.host.CloseAll()
	tt.Frame()

	if w.layer.Active().Get() {
		t.Fatal("the layer is still active after its surface closed the entry")
	}
	if got := w.layer.Carried().Get(); got != (dnd.Carried{}) {
		t.Fatalf("carried = %+v after the surface closed the entry", got)
	}
	if _, ok := tt.Find(draglayer.GhostID); ok {
		t.Fatal("the ghost survived the surface closing the entry")
	}
	if got := w.layer.SourceOpacity().Get(); !near(got, 1) {
		t.Fatalf("source opacity = %v after the surface closed the entry, want 1", got)
	}
}
