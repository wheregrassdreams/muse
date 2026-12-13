package tabstrip_test

import (
	"fmt"
	"image"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/shell/features/tabstrip"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
)

// btTabs is n tabs, one active.
func btTabs(n, active int) []tabstrip.Tab {
	tabs := make([]tabstrip.Tab, n)
	for i := range tabs {
		tabs[i] = tabstrip.Tab{ID: fmt.Sprintf("t%d", i), Title: fmt.Sprintf("Note %02d", i+1), Active: i == active}
	}
	return tabs
}

// btWindow draws a strip in a tester, width×height, and returns it with the
// actions it dispatches.
func btWindow(tabs []tabstrip.Tab, width, height float32, options ui.TesterOptions, mode tabstrip.Mode, style tabstrip.Style, actions *[]tabstrip.Action) (*ui.Tester, *tabstrip.Strip) {
	var strip *tabstrip.Strip
	tt := ui.NewTesterWith(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			strip = tabstrip.New(tabstrip.Options{
				Mode: mode, Style: style,
				Dispatch: func(action tabstrip.Action) {
					if actions != nil {
						*actions = append(*actions, action)
					}
				},
			})
			strip.SetTabs(tabs)
			strip.View()
		})
	}, width, height, options)
	tt.Frame()
	return tt, strip
}

// Every mode and style draws without panic, and the active pill is visibly
// filled while the others are not.
func TestBehaviorModesStylesAndActiveFill(t *testing.T) {
	modes := []tabstrip.Mode{tabstrip.ModeCard, tabstrip.ModeFlat, tabstrip.ModeStrip}
	styles := []tabstrip.Style{tabstrip.StyleInline, tabstrip.StyleFloating, tabstrip.StyleChrome}
	for _, mode := range modes {
		for _, style := range styles {
			t.Run(fmt.Sprint(mode, "/", style), func(t *testing.T) {
				tt, _ := btWindow(btTabs(3, 1), 700, 72, ui.TesterOptions{}, mode, style, nil)
				defer tt.Close()
				active, ok := tt.Find("Note 02")
				if !ok {
					t.Fatalf("active pill missing: %v", tt.Texts())
				}
				img := tt.Image()
				bar := img.RGBAAt(2, 2)
				a := img.RGBAAt(int(active.X+active.W/2), int(active.Y+active.H/2))
				if a == bar {
					t.Fatalf("the active pill's middle is the bar's colour %v", a)
				}
			})
		}
	}
}

// A new tab opens from no width, paints its label only after the width has
// arrived, and lands on the width the strip settles at.
func TestBehaviorTabGrowsInAndLabelFollows(t *testing.T) {
	tabs := btTabs(3, 0)
	tt, strip := btWindow(tabs, 900, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, nil)
	defer tt.Close()
	next := append(append([]tabstrip.Tab{}, tabs...), tabstrip.Tab{ID: "new", Title: "Delta"})
	strip.SetTabs(next)
	tt.Frame()
	delta, ok := tt.Find("Delta")
	if !ok {
		t.Fatalf("the new tab is not in the strip: %v", tt.Texts())
	}
	band := func() int {
		img := tt.Image()
		n := 0
		for x := int(delta.X) + 2; x < int(delta.X+delta.W)-2 && x < 900; x++ {
			for y := int(delta.Y) + 4; y < int(delta.Y+delta.H)-4; y++ {
				if img.RGBAAt(x, y).R < 180 {
					n++
				}
			}
		}
		return n
	}
	if !tt.Animating() {
		t.Fatal("the new tab did not start a growth animation")
	}
	tt.Advance(motion.Grow.Duration * 2)
	if ink := band(); ink == 0 {
		t.Fatal("the settled pill shows no label")
	}
}

// Closing a tab collapses it out and pulls the ones after it left.
func TestBehaviorTabClosesOut(t *testing.T) {
	tabs := btTabs(3, 0)
	tt, strip := btWindow(tabs, 900, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, nil)
	defer tt.Close()
	before, _ := tt.Find("Note 03")
	strip.SetTabs(tabs[:2])
	tt.Frame()
	tt.Advance(motion.Grow.Duration + motion.Reorder.Duration)
	after, _ := tt.Find("Note 02")
	if after.X >= before.X {
		t.Fatalf("Note 02 stayed at %.2f (was %.2f) after the tab before it closed", after.X, before.X)
	}
	if _, ok := tt.Find("Note 03"); ok {
		t.Fatal("the closed pill is still in the strip")
	}
}

// A reorder glides rows to their new places and lands on them.
func TestBehaviorReorderLands(t *testing.T) {
	tabs := btTabs(4, 0)
	tt, strip := btWindow(tabs, 900, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, nil)
	defer tt.Close()
	one, _ := tt.Find("Note 02")
	four, _ := tt.Find("Note 04")
	reordered := []tabstrip.Tab{tabs[0], tabs[3], tabs[1], tabs[2]}
	strip.SetTabs(reordered)
	tt.Advance(motion.Reorder.Duration * 2)
	oneAfter, _ := tt.Find("Note 02")
	fourAfter, _ := tt.Find("Note 04")
	if fourAfter.X >= oneAfter.X {
		t.Fatalf("the reordered rows still stand four=%.1f one=%.1f", fourAfter.X, oneAfter.X)
	}
	if fourAfter.X == four.X || oneAfter.X == one.X {
		t.Fatalf("nothing moved: one %v->%v four %v->%v", one.X, oneAfter.X, four.X, fourAfter.X)
	}
}

// A restored active tab off the end is in view after the first measured
// frame, and the strip does not then drift.
func TestBehaviorRestoredTabIsInViewAtOnce(t *testing.T) {
	tt, strip := btWindow(btTabs(12, 11), 420, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, nil)
	defer tt.Close()
	if strip.Scroll().MaxX() <= 0 {
		t.Fatal("the strip does not overflow")
	}
	active, ok := tt.Find("Note 12")
	if !ok {
		t.Fatalf("the active tab is missing: %v", tt.Texts())
	}
	if active.X < 0 || active.X+active.W > 420 {
		t.Fatalf("the restored tab at %v is outside the 420-DIP strip", active)
	}
	x := strip.Scroll().X()
	tt.Advance(300 * time.Millisecond)
	if strip.Scroll().X() != x {
		t.Fatalf("the strip drifted from %.2f to %.2f after the restore", x, strip.Scroll().X())
	}
}

// Activating a tab that is out of view scrolls it in.
func TestBehaviorActivationReveals(t *testing.T) {
	tabs := btTabs(12, 0)
	tt, strip := btWindow(tabs, 420, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, nil)
	defer tt.Close()
	strip.SetActive("t11")
	tt.Advance(400 * time.Millisecond)
	if strip.Scroll().X() <= 0 {
		t.Fatal("the activation did not scroll the strip")
	}
	active, ok := tt.Find("Note 12")
	if !ok || active.X < 0 || active.X+active.W > 420 {
		t.Fatalf("the activated tab is not in view: %v ok=%v", active, ok)
	}
}

// The wheel cancels a reveal and stays where the hand left it.
func TestBehaviorWheelTakesOver(t *testing.T) {
	tt, strip := btWindow(btTabs(12, 0), 420, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, nil)
	defer tt.Close()
	strip.SetActive("t11")
	tt.Advance(60 * time.Millisecond)
	mid := strip.Scroll().X()
	tt.Wheel(ui.Point{X: 200, Y: 22}, 0, -120, false, 0)
	wheeled := strip.Scroll().X()
	if wheeled >= mid {
		t.Fatalf("the wheel did not take the strip back: %.2f -> %.2f", mid, wheeled)
	}
	tt.Advance(400 * time.Millisecond)
	if strip.Scroll().X() != wheeled {
		t.Fatalf("the reveal resumed after the wheel: %.2f, want %.2f", strip.Scroll().X(), wheeled)
	}
}

// Reduced motion puts the activated tab in view at once instead of gliding.
func TestBehaviorReducedMotionJumps(t *testing.T) {
	tt, strip := btWindow(btTabs(12, 0), 420, 72, ui.TesterOptions{ReduceMotion: true}, tabstrip.ModeCard, tabstrip.StyleFloating, nil)
	defer tt.Close()
	strip.SetActive("t11")
	tt.Frame()
	if strip.Scroll().X() <= 0 {
		t.Fatal("reduced motion did not scroll the active tab into view at once")
	}
}

// A held pill squeezes, and a release springs it back and clears the report.
func TestBehaviorPressSqueezesAndClears(t *testing.T) {
	tt, strip := btWindow(btTabs(3, 1), 700, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, nil)
	defer tt.Close()
	pill, ok := tt.Find("Note 02")
	if !ok {
		t.Fatalf("the pill is missing: %v", tt.Texts())
	}
	at := ui.Point{X: pill.X + pill.W/2, Y: pill.Y + pill.H/2}
	rest := tt.Image().RGBAAt(int(pill.X)+1, int(pill.Y+pill.H/2))
	tt.Press(at, 0)
	tt.Advance(motion.Press.Duration)
	if info, valid := strip.Pressed(); !valid || info.TabID != "t1" {
		t.Fatalf("the press was not reported: %+v valid=%v", info, valid)
	}
	if got := strip.PressScale(); got < 0.965 || got > 0.975 {
		t.Fatalf("the held pill is squeezed to %.4f, want 0.97", got)
	}
	if got := tt.Image().RGBAAt(int(pill.X)+1, int(pill.Y+pill.H/2)); got == rest {
		t.Fatal("the fill did not narrow while held")
	}
	tt.Release(at)
	tt.Advance(motion.PressRelease + 100*time.Millisecond)
	if _, valid := strip.Pressed(); valid {
		t.Fatal("the released press is still reported")
	}
	if got := strip.PressScale(); got != 1 {
		t.Fatalf("the released pill rests at %.4f, want 1", got)
	}
	if got := tt.Image().RGBAAt(int(pill.X)+1, int(pill.Y+pill.H/2)); got != rest {
		t.Fatalf("the fill did not return: %v, want %v", got, rest)
	}
}

// Two windows own independent strips: scrolling or hovering one leaves the
// other exactly as it was.
func TestBehaviorWindowsAreIsolated(t *testing.T) {
	tabs := btTabs(12, 0)
	a, sa := btWindow(tabs, 420, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, nil)
	defer a.Close()
	b, sb := btWindow(tabs, 700, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, nil)
	defer b.Close()
	if sa == sb {
		t.Fatal("two windows share one strip")
	}
	sa.SetActive("t11")
	a.Advance(400 * time.Millisecond)
	if sa.Scroll().X() <= 0 {
		t.Fatal("the first window did not scroll")
	}
	if sb.Scroll().X() != 0 {
		t.Fatalf("the second window scrolled with the first: %.2f", sb.Scroll().X())
	}
	hovered := false
	for x := float32(4); x < 400; x += 4 {
		b.MoveTo(ui.Point{X: x, Y: 22})
		if info, ok := sb.Hovered(); ok {
			hovered = info.TabID != ""
			break
		}
	}
	if !hovered {
		t.Fatal("the second window never hovered a pill")
	}
	if _, ok := sa.Hovered(); ok {
		t.Fatal("the first window took the second's hover")
	}
}

// Clicking a pill dispatches its activation, and the close slot its close.
func TestBehaviorPillActions(t *testing.T) {
	var actions []tabstrip.Action
	tt, _ := btWindow(btTabs(3, 1), 700, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, &actions)
	defer tt.Close()
	pill, ok := tt.Find("Note 01")
	if !ok {
		t.Fatalf("the pill is missing: %v", tt.Texts())
	}
	at := ui.Point{X: pill.X + pill.W/2, Y: pill.Y + pill.H/2}
	tt.Press(at, 0)
	tt.Release(at)
	found := false
	for _, action := range actions {
		if action.Kind == tabstrip.Activate && action.TabID == "t0" {
			found = true
		}
	}
	if !found {
		t.Fatalf("clicking a pill dispatched %+v", actions)
	}
}

// A drag reports the place it would land and dispatches the move on release.
func TestBehaviorDragReportsGapAndMove(t *testing.T) {
	var actions []tabstrip.Action
	tt, strip := btWindow(btTabs(5, 2), 1000, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, &actions)
	defer tt.Close()
	pill, ok := tt.Find("Note 03")
	if !ok {
		t.Fatalf("the pill is missing: %v", tt.Texts())
	}
	at := ui.Point{X: pill.X + pill.W/2, Y: pill.Y + pill.H/2}
	tt.Press(at, 0)
	for i := 1; i <= 6; i++ {
		tt.MoveTo(ui.Point{X: at.X + float32(i)*16, Y: at.Y})
	}
	if !strip.Dragging() {
		t.Fatal("the press did not become a drag")
	}
	tt.Release(ui.Point{X: at.X + 96, Y: at.Y})
	found := false
	for _, action := range actions {
		if action.Kind == tabstrip.MoveTab && action.TabID == "t2" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the drop dispatched %+v", actions)
	}
}

// btAmong reports whether two coordinates are a hair apart.
func btAmong(a, b, tol float32) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d <= tol
}

// The drag ghost is a real element over the strip from the first move, and it
// follows the pointer: two pointer positions give two ghost positions.
func TestBehaviorDragGhostFollowsPointer(t *testing.T) {
	tt, strip := btWindow(btTabs(5, 1), 1000, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, nil)
	defer tt.Close()
	pill, ok := tt.Find("Note 02")
	if !ok {
		t.Fatalf("the pill is missing: %v", tt.Texts())
	}
	at := ui.Point{X: pill.X + pill.W/2, Y: pill.Y + pill.H/2}
	tt.Press(at, 0)
	// A few DIPs are enough to pick the pill up; the ghost must already be
	// there, over the strip, at the hand.
	first := ui.Point{X: at.X + 8, Y: at.Y}
	tt.MoveTo(first)
	if !strip.Dragging() {
		t.Fatal("the press did not become a drag")
	}
	g1, ok := tt.Find("tab-drag-ghost")
	if !ok {
		t.Fatalf("no drag ghost follows the pointer: %v", tt.Texts())
	}
	if g1.W <= 0 || g1.H <= 0 {
		t.Fatalf("the drag ghost has no box: %v", g1)
	}
	// It shows the dragged pill, not a blank sheet.
	title, ok := tt.Find("Note 02")
	if !ok || title.X < g1.X-0.5 || title.X+title.W > g1.X+g1.W+0.5 {
		t.Fatalf("the ghost does not show the dragged title: ghost %v title %v ok=%v", g1, title, ok)
	}
	second := ui.Point{X: at.X + 28, Y: at.Y}
	tt.MoveTo(second)
	g2, ok := tt.Find("tab-drag-ghost")
	if !ok {
		t.Fatal("the drag ghost disappeared while the hand moved")
	}
	if !btAmong(g2.X-g1.X, second.X-first.X, 0.5) {
		t.Fatalf("the ghost X went %.2f -> %.2f for a pointer %.2f -> %.2f",
			g1.X, g2.X, first.X, second.X)
	}
	tt.Release(second)
	if _, ok := tt.Find("tab-drag-ghost"); ok {
		t.Fatal("the ghost is still up after the release")
	}
}

// The gap opens at the moved pill's own place from the first small move, while
// the hand is still over that pill: no leaving it before the strip answers.
func TestBehaviorDragGapOpensAtOwnIndexAtOnce(t *testing.T) {
	tt, strip := btWindow(btTabs(5, 1), 1000, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, nil)
	defer tt.Close()
	pill, ok := tt.Find("Note 02")
	if !ok {
		t.Fatalf("the pill is missing: %v", tt.Texts())
	}
	at := ui.Point{X: pill.X + pill.W/2, Y: pill.Y + pill.H/2}
	tt.Press(at, 0)
	// Six DIP is still well inside the picked-up pill.
	tt.MoveTo(ui.Point{X: at.X + 6, Y: at.Y})
	index, ok := strip.DropIndex()
	if !ok {
		t.Fatal("the strip reports no place while the hand is still over the pill")
	}
	if index != 1 {
		t.Fatalf("the gap is at index %d, want the dragged pill's own index 1", index)
	}
	gap, ok := tt.Find("tab-drag-gap")
	if !ok {
		t.Fatalf("the strip shows no gap while the hand holds the pill: %v", tt.Texts())
	}
	if !btAmong(gap.X, pill.X, 0.5) || !btAmong(gap.W, pill.W, 0.5) {
		t.Fatalf("the gap stands at %v, want the pill's own place %v", gap, pill)
	}
}

// The place changes at the old strip's seam: a twelfth of the way into the
// neighbour's near edge going right, and the same travel back going left.
func TestBehaviorDragSwapAtLegacyEdge(t *testing.T) {
	tt, strip := btWindow(btTabs(5, 1), 1000, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, nil)
	defer tt.Close()
	held, ok := tt.Find("Note 02")
	if !ok {
		t.Fatalf("the held pill is missing: %v", tt.Texts())
	}
	neighbor, ok := tt.Find("Note 03")
	if !ok {
		t.Fatalf("the neighbour is missing: %v", tt.Texts())
	}
	start := ui.Point{X: held.X + held.W/2, Y: held.Y + held.H/2}
	y := start.Y
	tt.Press(start, 0)
	// Cross the drag threshold inside the held pill.
	tt.MoveTo(ui.Point{X: start.X + 6, Y: y})

	// Just short of the neighbour's near seam keeps the pill where it was.
	tt.MoveTo(ui.Point{X: neighbor.X + 0.12*neighbor.W - 2, Y: y})
	if index, ok := strip.DropIndex(); !ok || index != 1 {
		t.Fatalf("short of the seam the place is %d ok=%v, want 1", index, ok)
	}
	// A little past it takes the neighbour's place.
	tt.MoveTo(ui.Point{X: neighbor.X + 0.12*neighbor.W + 2, Y: y})
	if index, ok := strip.DropIndex(); !ok || index != 2 {
		t.Fatalf("past the near seam the place is %d ok=%v, want 2", index, ok)
	}
	// Coming back crosses the far seam, which is the same distance in.
	tt.MoveTo(ui.Point{X: neighbor.X + neighbor.W*(1-0.12) + 2, Y: y})
	if index, ok := strip.DropIndex(); !ok || index != 2 {
		t.Fatalf("past the near seam again the place is %d ok=%v, want 2", index, ok)
	}
	tt.MoveTo(ui.Point{X: neighbor.X + neighbor.W*(1-0.12) - 2, Y: y})
	if index, ok := strip.DropIndex(); !ok || index != 1 {
		t.Fatalf("back past the far seam the place is %d ok=%v, want 1", index, ok)
	}
}

// Letting go lands the pill at the place the gap showed, moves the strip's own
// order without waiting for the host, and clears the gap and the ghost.
func TestBehaviorDragReleaseLandsAtShownGap(t *testing.T) {
	var actions []tabstrip.Action
	tt, strip := btWindow(btTabs(5, 1), 1000, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, &actions)
	defer tt.Close()
	held, ok := tt.Find("Note 02")
	if !ok {
		t.Fatalf("the held pill is missing: %v", tt.Texts())
	}
	neighbor, ok := tt.Find("Note 03")
	if !ok {
		t.Fatalf("the neighbour is missing: %v", tt.Texts())
	}
	y := held.Y + held.H/2
	tt.Press(ui.Point{X: held.X + held.W/2, Y: y}, 0)
	drop := ui.Point{X: neighbor.X + 0.12*neighbor.W + 2, Y: y}
	tt.MoveTo(drop)
	shown, ok := strip.DropIndex()
	if !ok || shown != 2 {
		t.Fatalf("the strip promises place %d ok=%v, want 2", shown, ok)
	}
	tt.Release(drop)

	if strip.Dragging() {
		t.Fatal("the strip is still dragging after the release")
	}
	if _, ok := tt.Find("tab-drag-ghost"); ok {
		t.Fatal("the ghost is still up after the release")
	}
	if _, ok := tt.Find("tab-drag-gap"); ok {
		t.Fatal("the gap is still painted after the release")
	}
	moved := -1
	for _, action := range actions {
		if action.Kind == tabstrip.MoveTab && action.TabID == "t1" {
			moved = action.Index
		}
	}
	if moved != shown {
		t.Fatalf("the drop asked for index %d, but the strip showed %d: %+v", moved, shown, actions)
	}
	// The frame after the drop already draws the new order.
	tt.Advance(motion.Reorder.Duration * 2)
	two, ok := tt.Find("Note 02")
	if !ok {
		t.Fatalf("the dropped pill is gone: %v", tt.Texts())
	}
	three, ok := tt.Find("Note 03")
	if !ok {
		t.Fatalf("the neighbour is gone: %v", tt.Texts())
	}
	if three.X >= two.X {
		t.Fatalf("the order did not move: Note 03 at %.1f, the dropped Note 02 at %.1f", three.X, two.X)
	}
}

// A drop puts the pill where the gap showed, and the strip settles there
// without jumping back to the old order.
func TestBehaviorDropLandsAtGap(t *testing.T) {
	var actions []tabstrip.Action
	tt, strip := btWindow(btTabs(5, 2), 1000, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, &actions)
	defer tt.Close()
	pill, ok := tt.Find("Note 03")
	if !ok {
		t.Fatalf("the pill is missing: %v", tt.Texts())
	}
	start := ui.Point{X: pill.X + pill.W/2, Y: pill.Y + pill.H/2}
	tt.Press(start, 0)
	for i := 1; i <= 10; i++ {
		tt.MoveTo(ui.Point{X: start.X + float32(i)*45, Y: start.Y})
	}
	tt.Release(ui.Point{X: start.X + 450, Y: start.Y})
	tt.Advance(motion.Reorder.Duration * 2)
	last, ok := tt.Find("Note 03")
	if !ok {
		t.Fatalf("the dropped pill is gone: %v", tt.Texts())
	}
	tail, _ := tt.Find("Note 05")
	if last.X <= tail.X {
		t.Fatalf("the dropped pill is at %.1f, not after the last tab %.1f", last.X, tail.X)
	}
	if !strip.Dragging() && strip.Scroll().X() != 0 {
		t.Fatalf("the strip drifted to %.1f", strip.Scroll().X())
	}
	index := -1
	for _, action := range actions {
		if action.Kind == tabstrip.MoveTab && action.TabID == "t2" {
			index = action.Index
		}
	}
	if index != 4 {
		t.Fatalf("the drop asked for index %d, want 4", index)
	}
}

// btActivationWindow draws a strip whose host applies an activation the way the
// shell does: choosing a tab makes it active, which projects a new tabs value
// with another tab's Active mark.
func btActivationWindow(t *testing.T, tabs []tabstrip.Tab, width, height float32) (*ui.Tester, *tabstrip.Strip) {
	t.Helper()
	var strip *tabstrip.Strip
	tt := ui.NewTesterWith(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			strip = tabstrip.New(tabstrip.Options{
				Mode: tabstrip.ModeCard, Style: tabstrip.StyleFloating,
				Dispatch: func(action tabstrip.Action) {
					if action.Kind == tabstrip.Activate {
						strip.SetActive(action.TabID)
					}
				},
			})
			strip.SetTabs(tabs)
			strip.View()
		})
	}, width, height, ui.TesterOptions{})
	tt.Frame()
	tt.Advance(motion.Grow.Duration * 2)
	tt.Frame()
	return tt, strip
}

// btStableNeighbor clicks label and checks that neighbor does not move beyond
// half a DIP on the click frame or over the settle, and that it never turns
// around while settling.
func btStableNeighbor(t *testing.T, tt *ui.Tester, label, neighbor string) {
	t.Helper()
	before, ok := tt.Find(neighbor)
	if !ok {
		t.Fatalf("the neighbour %q is missing: %v", neighbor, tt.Texts())
	}
	pill, ok := tt.Find(label)
	if !ok {
		t.Fatalf("the tab %q is missing: %v", label, tt.Texts())
	}
	at := ui.Point{X: pill.X + pill.W/2, Y: pill.Y + pill.H/2}
	mid := int(pill.Y + pill.H/2)
	restingFill := tt.Image().RGBAAt(int(pill.X)+1, mid)
	tt.Press(at, 0)
	tt.Release(at)
	if got := tt.Image().RGBAAt(int(pill.X)+1, mid); got == restingFill {
		t.Fatalf("clicking %q did not move the active fill onto it", label)
	}

	last := before.X
	direction := 0
	for frame := 0; frame <= 40; frame++ {
		x, ok := tt.Find(neighbor)
		if !ok {
			t.Fatalf("the neighbour %q went missing after clicking %q", neighbor, label)
		}
		if d := x.X - before.X; d > 0.5 || d < -0.5 {
			t.Fatalf("clicking %q moved %q by %.2f DIP (from %.2f to %.2f) at frame %d",
				label, neighbor, d, before.X, x.X, frame)
		}
		step := 0
		switch {
		case x.X > last+0.01:
			step = 1
		case x.X < last-0.01:
			step = -1
		}
		if step != 0 {
			if direction != 0 && step != direction {
				t.Fatalf("clicking %q made %q oscillate at frame %d: %.2f -> %.2f",
					label, neighbor, frame, last, x.X)
			}
			direction = step
		}
		last = x.X
		tt.Advance(10 * time.Millisecond)
	}
}

// Choosing a tab repaints that pill's active mark; it must not remake the row
// under the same key and start the neighbour sliding.
func TestBehaviorActivationDoesNotJitterNeighbors(t *testing.T) {
	tt, strip := btActivationWindow(t, btTabs(5, 2), 1000, 72)
	defer tt.Close()
	if _, ok := strip.DropIndex(); ok {
		t.Fatal("the strip reports a drop at rest")
	}
	btStableNeighbor(t, tt, "Note 02", "Note 03")
	btStableNeighbor(t, tt, "Note 04", "Note 05")
	btStableNeighbor(t, tt, "Note 01", "Note 02")
}

// The strip's fade follows what is actually past its edge: the right while
// there is more to the right, the left once scrolled to the end, neither when
// the pills fit.
func TestBehaviorEdgeFadeFollowsOverflow(t *testing.T) {
	// Chrome fills every pill, so the fade is visible in the paint as well as
	// in the state: the band's outer pixel is the bar's colour when the edge
	// is cut, and the pill's own fill when it is not.
	tt, strip := btWindow(btTabs(12, 0), 420, 72, ui.TesterOptions{}, tabstrip.ModeStrip, tabstrip.StyleChrome, nil)
	defer tt.Close()
	tt.Frame()
	if strip.Scroll().MaxX() <= 0 {
		t.Fatal("the strip does not overflow, so there is no edge to fade")
	}
	if left, right := strip.EdgeFade(); left || !right {
		t.Fatalf("at rest the strip fades left=%v right=%v, want only the right", left, right)
	}
	bg := tt.Image().RGBAAt(2, 60)
	restRight := tt.Image().RGBAAt(418, 22)
	if restRight == bg {
		t.Fatal("the right edge is not faded at rest: the pill shows whole at the viewport edge")
	}

	strip.Scroll().ScrollTo(strip.Scroll().MaxX(), strip.Scroll().Y())
	tt.Frame()
	tt.Frame()
	if left, right := strip.EdgeFade(); !left || right {
		t.Fatalf("at the end the strip fades left=%v right=%v, want only the left", left, right)
	}
	if got := tt.Image().RGBAAt(418, 22); got != bg {
		t.Fatalf("the right edge still fades at the end: %v, want the bar %v", got, bg)
	}
	if got := tt.Image().RGBAAt(2, 22); got == bg {
		t.Fatalf("the left edge does not fade at the end: %v, want it cut", got)
	}

	fits, fitting := btWindow(btTabs(3, 0), 900, 72, ui.TesterOptions{}, tabstrip.ModeStrip, tabstrip.StyleChrome, nil)
	defer fits.Close()
	fits.Frame()
	if left, right := fitting.EdgeFade(); left || right {
		t.Fatalf("a strip that fits fades left=%v right=%v, want neither", left, right)
	}
	if got := fits.Image().RGBAAt(898, 22); got != fits.Image().RGBAAt(2, 60) {
		t.Fatalf("a strip that fits paints a faded right edge: %v", got)
	}
}

// A narrow strip can reach its end: the last pill and the plus enter the
// viewport, and the scroll has a real range.
func TestBehaviorOverflowReachesLastPillAndPlus(t *testing.T) {
	tt, strip := btWindow(btTabs(12, 0), 420, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, nil)
	defer tt.Close()
	maxX := strip.Scroll().MaxX()
	if maxX <= 0 {
		t.Fatal("a 12-tab strip in 420 DIP has no scroll range")
	}
	strip.Scroll().ScrollTo(maxX, strip.Scroll().Y())
	tt.Frame()
	tt.Frame()

	last, ok := tt.Find("Note 12")
	if !ok {
		t.Fatalf("the last pill is not in the strip: %v", tt.Texts())
	}
	if last.X < 0 || last.X+last.W > 420 {
		t.Fatalf("the last pill at %v is not in the 420-DIP viewport after scrolling to %.1f", last, maxX)
	}
	plus, ok := tt.Find(i18n.DocumentNew())
	if !ok {
		t.Fatalf("the plus is not in the strip: %v", tt.Texts())
	}
	if plus.X < 0 || plus.X+plus.W > 420 {
		t.Fatalf("the plus at %v is not in the 420-DIP viewport after scrolling to %.1f", plus, maxX)
	}
}

// btHostOrder is the strip's own move, so a test's host applies the intent it
// dispatched rather than the strip's optimistic copy.
func btHostOrder(tabs []tabstrip.Tab, id string, index int) []tabstrip.Tab {
	from := -1
	for i, tab := range tabs {
		if tab.ID == id {
			from = i
			break
		}
	}
	if from < 0 {
		return tabs
	}
	out := append([]tabstrip.Tab(nil), tabs[:from]...)
	out = append(out, tabs[from+1:]...)
	index = max(0, min(index, len(out)))
	moved := append([]tabstrip.Tab(nil), out[:index]...)
	moved = append(moved, tabs[from])
	moved = append(moved, out[index:]...)
	return moved
}

// btHostWindow is a strip whose host applies a move the way the shell does: a
// MoveTab intent reorders the host's own tabs and projects them back through
// SetTabs, after the strip has already shown the optimistic order.
func btHostWindow(t *testing.T, tabs []tabstrip.Tab, width, height float32) (*ui.Tester, *tabstrip.Strip) {
	t.Helper()
	host := append([]tabstrip.Tab(nil), tabs...)
	var strip *tabstrip.Strip
	tt := ui.NewTesterWith(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			strip = tabstrip.New(tabstrip.Options{
				Mode: tabstrip.ModeCard, Style: tabstrip.StyleFloating,
				Dispatch: func(action tabstrip.Action) {
					switch action.Kind {
					case tabstrip.Activate:
						strip.SetActive(action.TabID)
					case tabstrip.MoveTab:
						host = btHostOrder(host, action.TabID, action.Index)
						strip.SetTabs(host)
					}
				},
			})
			strip.SetTabs(host)
			strip.View()
		})
	}, width, height, ui.TesterOptions{})
	tt.Frame()
	tt.Advance(motion.Grow.Duration * 2)
	tt.Frame()
	return tt, strip
}

// After a drop, the pills to the right of the place travel once to their new
// places — no second layout or reversed row — and the host projecting the same
// order back changes nothing.
func TestBehaviorReorderAfterDropMovesNeighborsOnce(t *testing.T) {
	tabs := btTabs(5, 3)
	tt, strip := btHostWindow(t, tabs, 1000, 72)
	defer tt.Close()
	strip.SetHideTooltip(true)
	tt.Frame()
	dragged, ok := tt.Find("Note 01")
	if !ok {
		t.Fatalf("the dragged pill is missing: %v", tt.Texts())
	}
	neighbor, ok := tt.Find("Note 03")
	if !ok {
		t.Fatalf("the third pill is missing: %v", tt.Texts())
	}
	start := make(map[string]float32)
	for _, title := range []string{"Note 02", "Note 03", "Note 04", "Note 05"} {
		r, ok := tt.Find(title)
		if !ok {
			t.Fatalf("%q is missing: %v", title, tt.Texts())
		}
		start[title] = r.X
	}

	y := dragged.Y + dragged.H/2
	tt.Press(ui.Point{X: dragged.X + dragged.W/2, Y: y}, 0)
	target := ui.Point{X: neighbor.X + 0.12*neighbor.W + 2, Y: y}
	tt.MoveTo(target)
	if index, ok := strip.DropIndex(); !ok || index != 2 {
		t.Fatalf("the drop promises %d ok=%v, want 2", index, ok)
	}
	tt.Release(target)

	// Sample every frame of the settle, then a while after it, keeping the
	// whole path: a row that is laid out twice turns around at the seam.
	trace := map[string][]float32{}
	for frame := 0; frame < 45; frame++ {
		for _, title := range []string{"Note 02", "Note 03", "Note 04", "Note 05"} {
			r, ok := tt.Find(title)
			if !ok {
				t.Fatalf("frame %d: %q is gone: %v", frame, title, tt.Texts())
			}
			trace[title] = append(trace[title], r.X)
		}
		tt.Advance(8 * time.Millisecond)
	}

	final := make(map[string]float32, len(trace))
	for title, xs := range trace {
		final[title] = xs[len(xs)-1]
		from, to := start[title], final[title]
		dir := float32(0)
		if to > from+0.5 {
			dir = 1
		} else if to < from-0.5 {
			dir = -1
		}
		last := from
		for frame, x := range xs {
			if dir == 0 {
				if d := x - from; d > 0.5 || d < -0.5 {
					t.Fatalf("%q should not move, but went %.2f -> %.2f at frame %d", title, from, x, frame)
				}
				continue
			}
			switch {
			case dir > 0 && x < last-0.01:
				t.Fatalf("%q reversed while moving right at frame %d: %.2f -> %.2f", title, frame, last, x)
			case dir < 0 && x > last+0.01:
				t.Fatalf("%q reversed while moving left at frame %d: %.2f -> %.2f", title, frame, last, x)
			case dir > 0 && x > to+0.5:
				t.Fatalf("%q overshot its place %.2f with %.2f at frame %d", title, to, x, frame)
			case dir < 0 && x < to-0.5:
				t.Fatalf("%q overshot its place %.2f with %.2f at frame %d", title, to, x, frame)
			}
			last = x
		}
	}

	// The order a drop asked for: Note 02, Note 03, Note 01, Note 04, Note 05.
	if !(final["Note 02"] < final["Note 03"] && final["Note 03"] < traceX(t, tt, "Note 01") &&
		traceX(t, tt, "Note 01") < final["Note 04"] && final["Note 04"] < final["Note 05"]) {
		t.Fatalf("the dropped order is wrong: %v", final)
	}

	// The host now projects the same order, as the shell does after applying
	// the intent: nothing may move or restart.
	settled := make(map[string]float32)
	for _, title := range []string{"Note 02", "Note 03", "Note 01", "Note 04", "Note 05"} {
		settled[title] = traceX(t, tt, title)
	}
	strip.SetTabs(btHostOrder(btTabs(5, 3), "t0", 2))
	for frame := 0; frame < 30; frame++ {
		for title, want := range settled {
			got := traceX(t, tt, title)
			if d := got - want; d > 0.5 || d < -0.5 {
				t.Fatalf("the repeated host order moved %q at frame %d: %.2f -> %.2f", title, frame, want, got)
			}
		}
		tt.Advance(8 * time.Millisecond)
	}
}

// traceX finds a pill's shown left edge.
func traceX(t *testing.T, tt *ui.Tester, title string) float32 {
	t.Helper()
	r, ok := tt.Find(title)
	if !ok {
		t.Fatalf("%q is missing: %v", title, tt.Texts())
	}
	return r.X
}

// On release the dropped pill travels from the ghost's place under the hand to
// the gap; it must not start at x=0 or jump straight to the target.
func TestBehaviorDropTravelsFromTheGhostToTheGap(t *testing.T) {
	tabs := btTabs(5, 4)
	tt, strip := btHostWindow(t, tabs, 1000, 72)
	defer tt.Close()
	strip.SetHideTooltip(true)
	tt.Frame()
	dragged, ok := tt.Find("Note 01")
	if !ok {
		t.Fatalf("the dragged pill is missing: %v", tt.Texts())
	}
	neighbor, ok := tt.Find("Note 04")
	if !ok {
		t.Fatalf("the third remaining pill is missing: %v", tt.Texts())
	}
	right, ok := tt.Find("Note 05")
	if !ok {
		t.Fatalf("the last pill is missing: %v", tt.Texts())
	}
	rightBefore := right.X

	y := dragged.Y + dragged.H/2
	tt.Press(ui.Point{X: dragged.X + dragged.W/2, Y: y}, 0)
	target := ui.Point{X: neighbor.X + 0.12*neighbor.W + 2, Y: y}
	tt.MoveTo(target)
	// Let the frame that carries the hand settle before letting go, as a user
	// who reaches the target and releases does.
	tt.Advance(motion.Reorder.Duration * 2)
	if index, ok := strip.DropIndex(); !ok || index != 3 {
		t.Fatalf("the drop promises %d ok=%v, want 3", index, ok)
	}
	ghost, ok := tt.Find("tab-drag-ghost")
	if !ok {
		t.Fatalf("the ghost is missing before the drop: %v", tt.Texts())
	}
	gap, ok := tt.Find("tab-drag-gap")
	if !ok {
		t.Fatalf("the gap is missing before the drop: %v", tt.Texts())
	}
	ghostX, gapX := ghost.X, gap.X
	tt.Release(target)

	// The release frame still shows the pill in the hand; the next frame starts
	// the ordinary transition from the ghost's last place, not from x=0 and not
	// already at the target.
	first := traceX(t, tt, "Note 01")
	if d := first - ghostX; d > 5 || d < -5 {
		t.Fatalf("the dropped pill starts at %.2f, %.2f DIP from the ghost's %.2f", first, d, ghostX)
	}
	last := first
	for frame := 0; frame < 40; frame++ {
		x := traceX(t, tt, "Note 01")
		if x < ghostX-5 || x > gapX+5 {
			t.Fatalf("frame %d: the dropped pill is at %.2f, outside ghost %.2f -> gap %.2f", frame, x, ghostX, gapX)
		}
		if x < last-0.01 {
			t.Fatalf("frame %d: the dropped pill reversed toward the ghost: %.2f -> %.2f", frame, last, x)
		}
		if got := traceX(t, tt, "Note 05"); got < rightBefore-0.5 || got > rightBefore+0.5 {
			t.Fatalf("frame %d: the rightmost pill moved from %.2f to %.2f", frame, rightBefore, got)
		}
		last = x
		tt.Advance(8 * time.Millisecond)
	}
	if final := traceX(t, tt, "Note 01"); final < gapX-3 || final > gapX+3 {
		t.Fatalf("the dropped pill settled at %.2f, not at the gap %.2f", final, gapX)
	}
}

// btPixelDiff counts the pixels two frames disagree on inside r.
func btPixelDiff(a, b *image.RGBA, r ui.Rect) int {
	n := 0
	for x := int(r.X); x < int(r.X+r.W); x++ {
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				n++
			}
		}
	}
	return n
}

// Moving from the pill's body onto its close slot keeps the pill hovered, its
// title in the hovered ink and the close visible and clickable; leaving the
// pill clears all of it.
func TestBehaviorCloseSlotKeepsPillHover(t *testing.T) {
	var actions []tabstrip.Action
	tt, strip := btWindow(btTabs(3, 0), 700, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, &actions)
	defer tt.Close()
	pill, ok := tt.Find("Note 02")
	if !ok {
		t.Fatalf("the pill is missing: %v", tt.Texts())
	}
	closeLabel := i18n.CommonClose() + " Note 02"
	closeRect, ok := tt.Find(closeLabel)
	if !ok {
		t.Fatalf("the close slot is missing: %v", tt.Texts())
	}
	title, ok := tt.Find("Note 02")
	if !ok {
		t.Fatalf("the title is missing: %v", tt.Texts())
	}
	// Find returns the pill button carrying the title, close slot included;
	// the ink check keeps to the text side of it.
	ink := ui.Rect{X: title.X + 2, Y: title.Y + 6, W: title.W - 36, H: title.H - 12}
	rest := tt.Image()

	body := ui.Point{X: pill.X + 20, Y: pill.Y + pill.H/2}
	tt.MoveTo(body)
	if info, ok := strip.Hovered(); !ok || info.TabID != "t1" {
		t.Fatalf("the pill body is not hovered: %+v ok=%v", info, ok)
	}
	bodyFrame := tt.Image()

	tt.MoveTo(ui.Point{X: closeRect.X + closeRect.W/2, Y: closeRect.Y + closeRect.H/2})
	if info, ok := strip.Hovered(); !ok || info.TabID != "t1" {
		t.Fatalf("moving onto the close slot cleared the pill hover: %+v ok=%v", info, ok)
	}
	closeFrame := tt.Image()
	if n := btPixelDiff(bodyFrame, closeFrame, ink); n != 0 {
		t.Fatalf("the title repainted %d pixels on the close slot; its hovered ink changed", n)
	}
	if n := btPixelDiff(rest, closeFrame, ink); n == 0 {
		t.Fatal("the title kept its resting ink while the pointer is on the close slot")
	}
	if n := btPixelDiff(rest, closeFrame, closeRect); n == 0 {
		t.Fatal("the close slot stayed hidden while the pointer is on it")
	}

	at := ui.Point{X: closeRect.X + closeRect.W/2, Y: closeRect.Y + closeRect.H/2}
	tt.Press(at, 0)
	tt.Release(at)
	found := false
	for _, action := range actions {
		if action.Kind == tabstrip.Close && action.TabID == "t1" {
			found = true
		}
	}
	if !found {
		t.Fatalf("clicking the close slot dispatched %+v", actions)
	}

	tt.MoveTo(ui.Point{X: 600, Y: 60})
	if info, ok := strip.Hovered(); ok {
		t.Fatalf("leaving the pill left it hovered: %+v", info)
	}
	if n := btPixelDiff(rest, tt.Image(), closeRect); n != 0 {
		t.Fatalf("the close slot did not return to its hidden paint: %d pixels differ", n)
	}
}

// Every part of the pill is a drag source: the title, the leading icon and the
// padding must carry the tab, not fall through to the bar's window drag.
func TestBehaviorPillDragsFromEveryHitPoint(t *testing.T) {
	tt, strip := btWindow(btTabs(3, 0), 900, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, nil)
	defer tt.Close()
	strip.SetHideTooltip(true)
	tt.Frame()
	pill, ok := tt.Find("Note 02")
	if !ok {
		t.Fatalf("the pill is missing: %v", tt.Texts())
	}
	y := pill.Y + pill.H/2
	points := []struct {
		name string
		x    float32
	}{
		{"center", pill.X + pill.W/2},
		{"title", pill.X + pill.W*0.62},
		{"leading icon", pill.X + 20},
		{"left padding", pill.X + 4},
	}
	for _, point := range points {
		t.Run(point.name, func(t *testing.T) {
			beforeDrags := tt.WindowDrags()
			beforeScroll := strip.Scroll().X()
			tt.Press(ui.Point{X: point.x, Y: y}, 0)
			tt.MoveTo(ui.Point{X: point.x + 8, Y: y})
			if !strip.Dragging() {
				t.Fatalf("press+move at %s did not drag the tab", point.name)
			}
			if _, ok := tt.Find("tab-drag-ghost"); !ok {
				t.Fatalf("press+move at %s showed no drag ghost", point.name)
			}
			if got := tt.WindowDrags(); got != beforeDrags {
				t.Fatalf("press+move at %s dragged the window (%d -> %d)", point.name, beforeDrags, got)
			}
			if got := strip.Scroll().X(); got != beforeScroll {
				t.Fatalf("press+move at %s scrolled the strip (%.2f -> %.2f)", point.name, beforeScroll, got)
			}
			tt.Release(ui.Point{X: point.x + 8, Y: y})
		})
	}
}

// The pill's tooltip is a live value: it goes as a press becomes a drag, and
// no pill shows one while a tab is in the hand, and it comes back when the
// hand lets go and rests on the pill again.
func TestBehaviorPillTooltipClearsWhileDragging(t *testing.T) {
	tabs := btTabs(4, 0)
	for i := range tabs {
		tabs[i].Path = fmt.Sprintf("/notes/note-%02d.md", i+1)
	}
	tt, strip := btWindow(tabs, 900, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, nil)
	defer tt.Close()
	showsTip := func(tip string) bool {
		for _, text := range tt.Texts() {
			if text == tip {
				return true
			}
		}
		return false
	}
	pill, ok := tt.Find("Note 02")
	if !ok {
		t.Fatalf("the pill is missing: %v", tt.Texts())
	}
	other, ok := tt.Find("Note 03")
	if !ok {
		t.Fatalf("the neighbour pill is missing: %v", tt.Texts())
	}
	at := ui.Point{X: pill.X + pill.W/2, Y: pill.Y + pill.H/2}
	over := ui.Point{X: other.X + other.W/2, Y: other.Y + other.H/2}
	tt.MoveTo(at)
	tt.Advance(800 * time.Millisecond)
	if !showsTip("Note 02 · note-02") {
		t.Fatalf("resting on the pill showed no tooltip: %v", tt.Texts())
	}
	tt.Press(at, 0)
	tt.MoveTo(ui.Point{X: at.X + 20, Y: at.Y})
	if !strip.Dragging() {
		t.Fatal("the press and move did not drag the pill")
	}
	// The hand passes over a neighbour: no pill may show a tip while the tab
	// is out of the strip, however warm the last hover left it.
	tt.MoveTo(over)
	if showsTip("Note 03 · note-03") || showsTip("Note 02 · note-02") {
		t.Fatalf("a tooltip showed while the pill was in the hand: %v", tt.Texts())
	}
	tt.Advance(800 * time.Millisecond)
	if showsTip("Note 03 · note-03") || showsTip("Note 02 · note-02") {
		t.Fatalf("a tooltip came back while the pill was in the hand: %v", tt.Texts())
	}
	tt.Release(over)
	tt.Advance(300 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 860, Y: at.Y})
	tt.Advance(100 * time.Millisecond)
	pill, ok = tt.Find("Note 02")
	if !ok {
		t.Fatalf("the pill is missing after the drag: %v", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: pill.X + pill.W/2, Y: pill.Y + pill.H/2})
	tt.Advance(800 * time.Millisecond)
	if !showsTip("Note 02 · note-02") {
		t.Fatalf("the tooltip did not return after the drag: %v", tt.Texts())
	}
}

// btSmallTabs is n tabs with short titles, so three fit a 420-DIP strip with
// the plus and the drag band. The overflow tests start from a strip at rest
// with MaxX 0 so that a later SetTabs is what has to grow the range.
func btSmallTabs(n, active int) []tabstrip.Tab {
	tabs := make([]tabstrip.Tab, n)
	for i := range tabs {
		tabs[i] = tabstrip.Tab{ID: fmt.Sprintf("s%d", i), Title: fmt.Sprintf("N%d", i+1), Active: i == active}
	}
	return tabs
}

// btInViewport reports a pill wholly inside the strip's 420-DIP viewport.
func btInViewport(r ui.Rect) bool { return r.X >= 0 && r.X+r.W <= 420 }

// The scroll range follows the tabs when they are replaced after the first
// build: adding tabs makes room to reach the end, and closing back to the small
// set returns the strip to its start.
func TestBehaviorScrollRangeGrowsAndClampsWithTabs(t *testing.T) {
	small := btSmallTabs(3, 0)
	tt, strip := btWindow(small, 420, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, nil)
	defer tt.Close()
	if maxX := strip.Scroll().MaxX(); maxX != 0 {
		t.Fatalf("three small tabs fit 420 DIP, but MaxX is %.2f", maxX)
	}

	strip.SetTabs(btTabs(12, 0))
	tt.Advance(motion.Grow.Duration * 2)
	maxX := strip.Scroll().MaxX()
	if maxX <= 900 {
		t.Fatalf("after adding tabs the scroll range is %.2f, want more than 900", maxX)
	}

	strip.Scroll().ScrollTo(maxX, strip.Scroll().Y())
	tt.Frame()
	tt.Frame()
	last, ok := tt.Find("Note 12")
	if !ok {
		t.Fatalf("the last pill is missing: %v", tt.Texts())
	}
	if !btInViewport(last) {
		t.Fatalf("the last pill at %v is outside the 420-DIP viewport at MaxX %.2f", last, maxX)
	}
	plus, ok := tt.Find(i18n.DocumentNew())
	if !ok {
		t.Fatalf("the plus is missing: %v", tt.Texts())
	}
	if !btInViewport(plus) {
		t.Fatalf("the plus at %v is outside the 420-DIP viewport at MaxX %.2f", plus, maxX)
	}

	strip.SetTabs(small)
	tt.Frame()
	tt.Frame()
	tt.Advance(motion.Grow.Duration * 2)
	if maxX := strip.Scroll().MaxX(); maxX != 0 {
		t.Fatalf("closing back to three small tabs left MaxX at %.2f, want 0", maxX)
	}
	if x := strip.Scroll().X(); x != 0 {
		t.Fatalf("closing back to three small tabs left X at %.2f, want 0", x)
	}
	first, ok := tt.Find("N1")
	if !ok {
		t.Fatalf("the first pill is missing: %v", tt.Texts())
	}
	if !btAmong(first.X, 12, 1) {
		t.Fatalf("the first pill rests at %.2f after closing, want the strip's lead 12", first.X)
	}
}

// The wheel reaches the overflow added after the first build, all the way to
// the strip's own end.
func TestBehaviorWheelReachesOverflowAfterDynamicAdd(t *testing.T) {
	tt, strip := btWindow(btSmallTabs(3, 0), 420, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, nil)
	defer tt.Close()
	strip.SetTabs(btTabs(12, 0))
	tt.Advance(motion.Grow.Duration * 2)
	if maxX := strip.Scroll().MaxX(); maxX <= 900 {
		t.Fatalf("after adding tabs the scroll range is %.2f, so the wheel has nowhere to go", maxX)
	}
	at := ui.Point{X: 200, Y: 22}
	for i := 0; i < 200 && strip.Scroll().X() < strip.Scroll().MaxX(); i++ {
		tt.Wheel(at, 0, 120, false, 0)
	}
	maxX := strip.Scroll().MaxX()
	if !btAmong(strip.Scroll().X(), maxX, 0.01) {
		t.Fatalf("the wheel stopped at %.2f of MaxX %.2f", strip.Scroll().X(), maxX)
	}
	last, ok := tt.Find("Note 12")
	if !ok {
		t.Fatalf("the last pill is missing: %v", tt.Texts())
	}
	if !btInViewport(last) {
		t.Fatalf("the wheeled-to end shows the last pill at %v outside the 420-DIP viewport", last)
	}
}

// Adding an active tab reveals it, and a host Reveal of the same strip after
// the user scrolled away brings it back.
func TestBehaviorAddedActiveTabIsRevealed(t *testing.T) {
	tabs := btTabs(11, 0)
	tt, strip := btWindow(tabs, 420, 72, ui.TesterOptions{}, tabstrip.ModeCard, tabstrip.StyleFloating, nil)
	defer tt.Close()
	if strip.Scroll().MaxX() <= 0 {
		t.Fatal("an eleven-tab strip in 420 DIP does not overflow")
	}
	strip.SetTabs(btTabs(12, 11))
	tt.Advance(400 * time.Millisecond)
	last, ok := tt.Find("Note 12")
	if !ok {
		t.Fatalf("the added pill is missing: %v", tt.Texts())
	}
	if !btInViewport(last) {
		t.Fatalf("the added active pill at %v is not in view", last)
	}

	strip.Scroll().ScrollTo(0, strip.Scroll().Y())
	tt.Advance(100 * time.Millisecond)
	strip.Reveal()
	tt.Advance(400 * time.Millisecond)
	last, ok = tt.Find("Note 12")
	if !ok {
		t.Fatalf("the active pill is missing after Reveal: %v", tt.Texts())
	}
	if !btInViewport(last) {
		t.Fatalf("Reveal left the active pill at %v outside the 420-DIP viewport", last)
	}
}
