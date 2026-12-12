package tabs

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// motionModel is a strip that remembers what it animates: the tests hand it a
// scroll state and a motion of their own, and change the tabs between frames.
func motionModel(tabs []Tab, scroll *ui.ScrollState) (ViewModel, *Motion) {
	motion := &Motion{}
	return ViewModel{
		Mode: Card, Style: Floating, ShowHome: true,
		Tabs: tabs, Scroll: scroll, Motion: motion,
	}, motion
}

// notes is n tabs titled Note 01.., with one of them active.
func notes(n, active int) []Tab {
	tabs := make([]Tab, n)
	for i := range tabs {
		tabs[i] = Tab{ID: fmt.Sprintf("t%d", i), Title: fmt.Sprintf("Note %02d", i+1), Active: i == active}
	}
	return tabs
}

// motionTester draws the strip over a model the test changes between frames.
func motionTester(model *ViewModel, width int) *ui.Tester {
	return motionTesterWith(model, width, ui.TesterOptions{})
}

func motionTesterWith(model *ViewModel, width int, options ui.TesterOptions) *ui.Tester {
	return ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(*model, func(Action) {})
		})
	}, width, 120, options)
}

// atRest draws the same tabs with nothing animating, so a test knows the width
// and place a pill settles in.
func atRest(tabs []Tab, width int) *ui.Tester {
	tester := newTester(ViewModel{Mode: Card, Style: Floating, ShowHome: true, Tabs: tabs}, nil, width, 120, false)
	tester.Frame()
	return tester
}

// Activated tab off the end: the strip scrolls it in with a margin, through
// the frames of a tween rather than in one jump.
func TestOpenedTabScrollsIntoView(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{}
	model, _ := motionModel(notes(8, 0), scroll)
	tester := motionTester(&model, int(overflowWidth))
	tester.Frame()
	if scroll.X != 0 {
		t.Fatalf("the strip starts at %.2f, want 0", scroll.X)
	}

	// The last tab is past the strip's edge, so opening it has to scroll.
	for i := range model.Tabs {
		model.Tabs[i].Active = i == len(model.Tabs)-1
	}
	tester.Frame()
	if scroll.X != 0 {
		t.Fatalf("the tween jumped to %.2f on its first frame", scroll.X)
	}
	var sampled []float32
	for i := 0; i < 3; i++ {
		tester.Advance(50 * time.Millisecond)
		sampled = append(sampled, scroll.X)
	}
	for i := 1; i < len(sampled); i++ {
		if sampled[i] <= sampled[i-1] {
			t.Fatalf("the tween did not move forward: %v", sampled)
		}
	}
	if sampled[0] <= 0 {
		t.Fatalf("the tween has not left the start after 50 ms: %v", sampled)
	}

	tester.Advance(300 * time.Millisecond)
	left, right := stripViewport()
	tab, ok := tester.Find("Note 08")
	if !ok {
		t.Fatal("the opened tab is not on screen")
	}
	if tab.X < left+revealMargin-0.5 || tab.X+tab.W > right-revealMargin+0.5 {
		t.Fatalf("the opened tab at %+v is not inside the strip %v..%v with a %v margin", tab, left, right, revealMargin)
	}
	rest := atRest(model.Tabs, 1400)
	want, _ := rest.Find("Note 08")
	if math.Abs(float64(tab.W-want.W)) > 0.5 {
		t.Fatalf("the revealed tab shows %.2f of its %.2f", tab.W, want.W)
	}
}

// A strip restored with a tab off the end puts it in view at once: startup is
// a restore, not an activation, so the strip does not scroll in front of the
// user.
func TestARestoredActiveTabIsInViewAtOnce(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{}
	model, _ := motionModel(notes(8, 7), scroll)
	tester := motionTester(&model, int(overflowWidth))
	tester.Frame()

	left, right := stripViewport()
	tab, ok := tester.Find("Note 08")
	if !ok {
		t.Fatal("the restored tab is not on screen")
	}
	if tab.X < left+revealMargin-0.5 || tab.X+tab.W > right-revealMargin+0.5 {
		t.Fatalf("the restored tab at %+v is not inside the strip %v..%v with a margin", tab, left, right)
	}
	at := scroll.X
	tester.Advance(300 * time.Millisecond)
	if scroll.X != at {
		t.Fatalf("the strip scrolled from %.2f to %.2f after the restore", at, scroll.X)
	}
}

// A tab that already shows whole does not move the strip when it is chosen.
func TestAnAlreadyVisibleTabDoesNotScroll(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{}
	model, _ := motionModel(notes(8, 0), scroll)
	tester := motionTester(&model, int(overflowWidth))
	tester.Frame()

	model.Tabs[0].Active, model.Tabs[1].Active = false, true
	tester.Frame()
	if scroll.X != 0 {
		t.Fatalf("choosing a visible tab scrolled the strip to %.2f", scroll.X)
	}
	tester.Advance(300 * time.Millisecond)
	if scroll.X != 0 {
		t.Fatalf("the strip drifted to %.2f for a visible tab", scroll.X)
	}
}

// The wheel wins: it cancels the reveal tween, and the strip stays where the
// hand left it instead of finishing the activation's scroll.
func TestTheWheelCancelsTheReveal(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{}
	model, _ := motionModel(notes(8, 0), scroll)
	tester := motionTester(&model, int(overflowWidth))
	tester.Frame()

	for i := range model.Tabs {
		model.Tabs[i].Active = i == len(model.Tabs)-1
	}
	tester.Frame()
	tester.Advance(60 * time.Millisecond)
	mid := scroll.X
	if mid <= 0 || mid >= scroll.MaxX {
		t.Fatalf("the tween is at %.2f of %.2f 60 ms in, want it on its way", mid, scroll.MaxX)
	}

	tester.Wheel(overflowWidth/2, barHeight/2, 0, -40)
	wheeled := max(0, mid-40)
	if math.Abs(float64(scroll.X-wheeled)) > 0.5 {
		t.Fatalf("the wheel left the strip at %.2f, want %.2f", scroll.X, wheeled)
	}

	tester.Advance(300 * time.Millisecond)
	if math.Abs(float64(scroll.X-wheeled)) > 0.5 {
		t.Fatalf("the tween resumed after the wheel: %.2f, want the wheel's %.2f", scroll.X, wheeled)
	}
}

// A tab added at the end grows from no width: its box is empty on the first
// frame, opens over the tween, and the strip's scroll range follows it.
func TestANewTabGrowsIn(t *testing.T) {
	const wide = 1400
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{}
	model, _ := motionModel(notes(3, 0), scroll)
	tester := motionTester(&model, wide)
	tester.Frame()

	added := Tab{ID: "new", Title: "Delta"}
	model.Tabs = append(model.Tabs, added)
	for i := range model.Tabs {
		model.Tabs[i].Active = model.Tabs[i].ID == added.ID
	}
	tester.Frame()

	first, ok := tester.Find(added.Title)
	if !ok {
		t.Fatal("the new tab is not in the strip")
	}
	if first.W != 0 {
		t.Fatalf("the new tab is %.2f wide on its first frame, want 0", first.W)
	}
	tester.Advance(32 * time.Millisecond)
	growing, _ := tester.Find(added.Title)
	if growing.W <= 0 {
		t.Fatalf("the new tab is still %.2f wide 32 ms in", growing.W)
	}
	tester.Advance(300 * time.Millisecond)
	settled, _ := tester.Find(added.Title)
	rest := atRest(model.Tabs, wide)
	want, _ := rest.Find(added.Title)
	if math.Abs(float64(settled.W-want.W)) > 0.5 {
		t.Fatalf("the new tab settled at %.2f of its %.2f", settled.W, want.W)
	}
	if growing.W >= want.W {
		t.Fatalf("the tab is already %.2f of %.2f 32 ms in: it did not grow", growing.W, want.W)
	}
}

// pillInk counts the pixels inside a pill that are not its fill: its title and
// its close button, in the strip's text inks.
func pillInk(tester *ui.Tester, pill ui.Rect) int {
	image := tester.Image()
	fill := image.RGBAAt(int(pill.X+pill.W/2), int(pill.Y+3))
	n := 0
	for x := int(pill.X + tabPadX + tabIcon + 2*tabInnerGap); x < int(pill.X+pill.W-tabPadX-tabClose); x++ {
		for y := int(pill.Y + 6); y < int(pill.Y+pill.H-6); y++ {
			if pixelDistance(image.RGBAAt(x, y), fill) > 60 {
				n++
			}
		}
	}
	return n
}

// The width arrives first: halfway through the growth the pill's content is
// not painted yet, and it fades in over the second half.
func TestANewTabsLabelFadesInBehindTheWidth(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	model, _ := motionModel(notes(2, 0), &ui.ScrollState{})
	tester := motionTester(&model, 900)
	tester.Frame()

	added := Tab{ID: "new", Title: "Delta"}
	model.Tabs = append(model.Tabs, added)
	for i := range model.Tabs {
		model.Tabs[i].Active = model.Tabs[i].ID == added.ID
	}
	tester.Frame()

	tester.Advance(70 * time.Millisecond)
	early, ok := tester.Find(added.Title)
	if !ok || early.W == 0 {
		t.Fatalf("the new tab shows %.2f of its width 70 ms in", early.W)
	}
	if ink := pillInk(tester, early); ink != 0 {
		t.Fatalf("the label shows %d ink pixels at 70 ms, before the fade", ink)
	}
	tester.Advance(60 * time.Millisecond)
	late, _ := tester.Find(added.Title)
	if late.W <= early.W {
		t.Fatalf("the tab stopped growing: %.2f then %.2f wide", early.W, late.W)
	}
	if ink := pillInk(tester, late); ink == 0 {
		t.Fatal("the label never faded in over the second half")
	}
}

// The scroll range follows a tab growing at the end: nothing to reach on its
// first frame beyond its gap, and the tab's whole width by the end.
func TestTheScrollRangeGrowsWithANewTab(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{}
	model, _ := motionModel(notes(8, 0), scroll)
	tester := motionTester(&model, int(overflowWidth))
	tester.Frame()
	before := scroll.MaxX
	if before <= 0 {
		t.Fatal("the strip does not overflow")
	}

	added := Tab{ID: "new", Title: "Zeta"}
	final := append(append([]Tab{}, model.Tabs...), added)
	for i := range final {
		final[i].Active = final[i].ID == added.ID
	}
	rest := atRest(final, 1400)
	full, ok := rest.Find(added.Title)
	if !ok {
		t.Fatal("the added tab is missing from the still strip")
	}

	model.Tabs = final
	tester.Frame()
	if grew := scroll.MaxX - before; grew > tabGap+0.5 {
		t.Fatalf("the range grew by %.2f while the tab is 0 wide, want at most its gap %.2f", grew, tabGap)
	}

	tester.Advance(300 * time.Millisecond)
	if grew, want := scroll.MaxX-before, full.W+tabGap; math.Abs(float64(grew-want)) > 0.5 {
		t.Fatalf("the range grew by %.2f, want the tab's %.2f and its gap", grew, want)
	}
}

// A tab inserted in the middle pushes the tabs after it right by its width and
// the gap, once it has grown.
func TestATabInsertedInTheMiddlePushesTheRestRight(t *testing.T) {
	const wide = 1400
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	model, _ := motionModel(notes(4, 0), &ui.ScrollState{})
	tester := motionTester(&model, wide)
	tester.Frame()
	beforeGamma, _ := tester.Find("Note 03")
	beforeDelta, _ := tester.Find("Note 04")

	inserted := Tab{ID: "new", Title: "Atlas"}
	model.Tabs = append(model.Tabs[:2], append([]Tab{inserted}, model.Tabs[2:]...)...)
	for i := range model.Tabs {
		model.Tabs[i].Active = model.Tabs[i].ID == inserted.ID
	}
	tester.Frame()

	rest := atRest(model.Tabs, wide)
	full, _ := rest.Find(inserted.Title)
	tester.Advance(300 * time.Millisecond)
	gamma, _ := tester.Find("Note 03")
	delta, _ := tester.Find("Note 04")
	for _, moved := range []struct {
		name string
		from ui.Rect
		to   ui.Rect
	}{{"Note 03", beforeGamma, gamma}, {"Note 04", beforeDelta, delta}} {
		if got, want := moved.to.X-moved.from.X, full.W+tabGap; math.Abs(float64(got-want)) > 0.5 {
			t.Fatalf("%s moved right by %.2f, want the new tab's %.2f and the gap", moved.name, got, want)
		}
	}
}

// A restored session, or a strip that was not showing, adopts its tabs at full
// width: six tabs must not grow in one by one on the first frame.
func TestARestoredSessionDoesNotGrowItsTabsIn(t *testing.T) {
	const wide = 1400
	tabs := notes(6, 2)
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{}
	model, _ := motionModel(tabs, scroll)
	tester := motionTester(&model, wide)
	tester.Frame()

	rest := atRest(tabs, wide)
	for _, tab := range tabs {
		got, ok := tester.Find(tab.Title)
		if !ok {
			t.Fatalf("%s is missing from the restored strip", tab.Title)
		}
		want, _ := rest.Find(tab.Title)
		if got.W != want.W {
			t.Fatalf("restored %s shows %.2f of %.2f on the first frame", tab.Title, got.W, want.W)
		}
	}

	// A tab opened where nobody can see the strip shows at once when it does.
	tester.SetWindowHidden(true)
	added := Tab{ID: "new", Title: "Delta"}
	model.Tabs = append(model.Tabs, added)
	tester.Frame()
	tester.SetWindowHidden(false)
	tester.Frame()
	got, ok := tester.Find(added.Title)
	if !ok {
		t.Fatal("the tab opened behind a hidden window is missing")
	}
	rest = atRest(model.Tabs, wide)
	want, _ := rest.Find(added.Title)
	if got.W != want.W {
		t.Fatalf("a tab opened in a hidden strip shows %.2f of %.2f", got.W, want.W)
	}
}

// Choosing Home scrolls the strip back to the start after the tabs had taken
// the pill out of view.
func TestChoosingHomeRevealsItAgain(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{}
	model, _ := motionModel(notes(8, 0), scroll)
	tester := motionTester(&model, int(overflowWidth))
	tester.Frame()

	scroll.X = math.MaxFloat32
	tester.Frame()
	if scroll.X <= 0 {
		t.Fatal("the strip did not scroll away from the Home pill")
	}

	model.HomeActive = true
	for i := range model.Tabs {
		model.Tabs[i].Active = false
	}
	tester.Frame()
	tester.Advance(300 * time.Millisecond)
	if scroll.X != 0 {
		t.Fatalf("choosing Home left the strip at %.2f, want the start", scroll.X)
	}
	home, ok := tester.Find(homeLabel)
	if !ok || home.W == 0 {
		t.Fatalf("the Home pill at %+v is not in view", home)
	}
}

// Closing a tab shrinks it out from where it stood, so the tabs after it slide
// left instead of jumping, and the plus follows them.
func TestAClosedTabShrinksOut(t *testing.T) {
	const wide = 1400
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	model, _ := motionModel(notes(4, 0), &ui.ScrollState{})
	tester := motionTester(&model, wide)
	tester.Frame()
	delta, ok := tester.Find("Note 04")
	if !ok {
		t.Fatal("the last tab is missing")
	}

	model.Tabs = append(model.Tabs[:2], model.Tabs[3:]...)
	tester.Frame()
	first, _ := tester.Find("Note 04")
	if math.Abs(float64(first.X-delta.X)) > 0.5 {
		t.Fatalf("the tab after the close jumped from %.2f to %.2f on the first frame", delta.X, first.X)
	}
	tester.Advance(60 * time.Millisecond)
	moving, _ := tester.Find("Note 04")
	if moving.X >= first.X {
		t.Fatalf("the tab after the close has not slid left 60 ms in: %.2f", moving.X)
	}
	tester.Advance(300 * time.Millisecond)
	rest := atRest(model.Tabs, wide)
	want, _ := rest.Find("Note 04")
	settled, _ := tester.Find("Note 04")
	if math.Abs(float64(settled.X-want.X)) > 0.5 {
		t.Fatalf("the tab after the close settled at %.2f, want %.2f", settled.X, want.X)
	}
	if ghost, ok := tester.Find("Note 03"); ok && ghost.W > 0 {
		t.Fatalf("the closed tab still shows at %+v after its ghost", ghost)
	}
}

// pillTitles returns the pills the strip paints, in the order they are given:
// a title counts when its pill has width, so a ghost on its way out counts too
// and the test can tell "still leaving" from "still there".
func pillTitles(tester *ui.Tester, titles []string) []string {
	painted := make([]string, 0, len(titles))
	for _, title := range titles {
		if r, ok := tester.Find(title); ok && r.W > 0 {
			painted = append(painted, title)
		}
	}
	return painted
}

// frameCopy is the tester's frame as its own image: the next frame may reuse
// the buffer, and a comparison of two frames needs both to stay put.
func frameCopy(tester *ui.Tester) *image.RGBA {
	src := tester.Image()
	if src == nil {
		return &image.RGBA{}
	}
	out := image.NewRGBA(src.Bounds())
	copy(out.Pix, src.Pix)
	return out
}

func asRGBA(c s.Color) color.RGBA {
	return color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A}
}

func sameFrame(a, b *image.RGBA) bool {
	return a.Bounds() == b.Bounds() && bytes.Equal(a.Pix, b.Pix)
}

// Closing the last of several tabs: the strip runs the close motion and then
// paints exactly the pills the model holds. A second frame paints the same
// strip — the closed pill is gone for good, not parked behind the model.
func TestTheClosedPillLeavesTheStrip(t *testing.T) {
	const wide = 1400
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	model, _ := motionModel(notes(4, 3), &ui.ScrollState{})
	tester := motionTester(&model, wide)
	tester.Frame()

	model.Tabs = model.Tabs[:3]
	tester.Frame()
	closed, ok := tester.Find("Note 04")
	if !ok || closed.W == 0 {
		t.Fatal("the close runs no exit: the last pill vanished instead of leaving")
	}
	tester.Advance(growDuration / 2)
	leaving, ok := tester.Find("Note 04")
	if !ok || leaving.W >= closed.W {
		t.Fatalf("the closed pill does not narrow on its way out: %+v then %+v", closed, leaving)
	}

	tester.Advance(growDuration)
	tester.Frame()
	want := []string{"Note 01", "Note 02", "Note 03"}
	candidates := append(append([]string{}, want...), "Note 04")
	if got := pillTitles(tester, candidates); !slices.Equal(got, want) {
		t.Fatalf("the strip paints %q, want the model's %q", got, want)
	}
	settled := frameCopy(tester)
	tester.Frame()
	if !sameFrame(settled, frameCopy(tester)) {
		t.Fatal("a second frame changed the settled strip; the closed pill is still moving")
	}
}

// The pill that leaves is never the chosen pill. The chosen state hands over to
// the tab that stays in the frame of the close — the same way an opening pill
// wears the state it opens into — so a closed chosen tab cannot leave a second
// filled pill standing exactly where it was.
func TestALeavingPillIsNotTheChosenPill(t *testing.T) {
	motion := &Motion{}
	model := ViewModel{Mode: Card, Style: Inline, Tabs: notes(3, 2), Motion: motion}
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Paper(false))).Children(func() {
			Render(model, nil)
		})
	}, 900, 80, ui.TesterOptions{})
	tester.Frame()

	chosen, ok := tester.Find("Note 03")
	if !ok || chosen.W == 0 {
		t.Fatal("the chosen pill is missing")
	}
	paper := asRGBA(theme.Paper(false))
	fill := tester.Image().RGBAAt(int(chosen.X+chosen.W/2), int(chosen.Y+3))
	if pixelDistance(fill, paper) < 8 {
		t.Fatalf("the chosen pill has no fill to lose: %v on paper %v", fill, paper)
	}

	// The close hands the strip to the tab that stays, as the shell does when
	// it closes the active tab.
	model.Tabs = model.Tabs[:2]
	model.Tabs[1].Active = true
	tester.Frame()
	ghost, ok := tester.Find("Note 03")
	if !ok || ghost.W == 0 {
		t.Fatal("the close runs no exit: there is no ghost to judge")
	}
	if got := tester.Image().RGBAAt(int(ghost.X+ghost.W/2), int(ghost.Y+3)); pixelDistance(got, paper) > 2 {
		t.Fatalf("the leaving pill is painted with the chosen fill %v where the closed tab was", got)
	}
	next, ok := tester.Find("Note 02")
	if !ok || next.W == 0 {
		t.Fatal("the tab that stays is missing")
	}
	if got := tester.Image().RGBAAt(int(next.X+next.W/2), int(next.Y+3)); pixelDistance(got, paper) < 8 {
		t.Fatal("the chosen fill did not hand over to the tab that stays")
	}
}

// Opening a tab: the pill is in the strip on the frame it opens (growing from
// no width), and once it has grown in the strip paints exactly the model's
// pills. A second frame paints the same strip.
func TestTheOpenedPillJoinsTheStrip(t *testing.T) {
	const wide = 1400
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	model, _ := motionModel(notes(3, 0), &ui.ScrollState{})
	tester := motionTester(&model, wide)
	tester.Frame()

	model.Tabs = append(model.Tabs, Tab{ID: "delta", Title: "Delta"})
	tester.Frame()
	if _, ok := tester.Find("Delta"); !ok {
		t.Fatal("the opened pill is not in the strip on the frame it opens")
	}
	tester.Advance(growDuration + 40*time.Millisecond)
	tester.Frame()
	want := []string{"Note 01", "Note 02", "Note 03", "Delta"}
	if got := pillTitles(tester, want); !slices.Equal(got, want) {
		t.Fatalf("the strip paints %q, want the model's %q", got, want)
	}
	settled := frameCopy(tester)
	tester.Frame()
	if !sameFrame(settled, frameCopy(tester)) {
		t.Fatal("a second frame changed the settled strip; the opened pill is still moving")
	}
}

// Opening a tab takes over the ghost of the tab whose id it reuses: closing a
// pill and opening another gives the newest tab the lowest free id, and the
// strip must not keep the ghost of the pill that left beside the pill that grew
// back into its place.
func TestAnOpenedTabTakesOverItsOwnGhost(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	model, _ := motionModel(notes(2, 1), &ui.ScrollState{})
	tester := motionTester(&model, 900)
	tester.Frame()

	closed := model.Tabs[1]
	model.Tabs = model.Tabs[:1]
	tester.Frame()
	if ghost, ok := tester.Find("Note 02"); !ok || ghost.W == 0 {
		t.Fatal("the close runs no exit: there is no ghost to take over")
	}
	model.Tabs = append(model.Tabs, Tab{ID: closed.ID, Title: "Delta", Active: true})
	tester.Frame()
	if ghost, ok := tester.Find("Note 02"); ok && ghost.W > 0 {
		t.Fatalf("the ghost of the old pill outlived the tab that took its id: %+v", ghost)
	}
	if _, ok := tester.Find("Delta"); !ok {
		t.Fatal("the pill that took the id back is missing")
	}
}

// A desktop asking for less motion gets the same strip without the travel: the
// activated tab shows at once, and a new tab is there at its full width.
func TestReduceMotionSkipsTheTweenAndTheGrowth(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{}
	model, _ := motionModel(notes(8, 0), scroll)
	tester := motionTesterWith(&model, int(overflowWidth), ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tester.Frame()

	for i := range model.Tabs {
		model.Tabs[i].Active = i == len(model.Tabs)-1
	}
	tester.Frame()
	left, right := stripViewport()
	tab, ok := tester.Find("Note 08")
	if !ok || tab.X < left+revealMargin-0.5 || tab.X+tab.W > right-revealMargin+0.5 {
		t.Fatalf("with less motion the activated tab is at %+v, not in the strip at once", tab)
	}

	// A wide strip, so the new tab is not clipped by the viewport while it is
	// checked: only its own growth would keep it narrow.
	const wide = 1400
	resting, _ := motionModel(notes(3, 0), &ui.ScrollState{})
	plain := motionTesterWith(&resting, wide, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	plain.Frame()
	added := Tab{ID: "new", Title: "Delta"}
	resting.Tabs = append(resting.Tabs, added)
	for i := range resting.Tabs {
		resting.Tabs[i].Active = resting.Tabs[i].ID == added.ID
	}
	plain.Frame()
	rest := atRest(resting.Tabs, wide)
	want, _ := rest.Find(added.Title)
	got, ok := plain.Find(added.Title)
	if !ok || math.Abs(float64(got.W-want.W)) > 0.5 {
		t.Fatalf("with less motion a new tab shows %.2f of %.2f at once", got.W, want.W)
	}
}

// TestAnActivationMidRevealKeepsTheRevealVelocity: a second activation while
// the strip is still travelling only moves the destination — the spring's
// velocity is exactly what it was, and the offset does not jump. A tween would
// start a second leg here, at rest and from a new curve, which is the visible
// stutter a hand activating tabs quickly would feel.
func TestAnActivationMidRevealKeepsTheRevealVelocity(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{}
	model, _ := motionModel(notes(8, 0), scroll)
	var ctx *ui.Context
	tester := ui.NewTester(func() {
		c := ui.Current()
		ctx = c
		ui.Column().Style(s.Padding(0)).Children(func() { Render(model, func(Action) {}) })
	}, int(overflowWidth), 120)
	tester.Frame()

	for i := range model.Tabs {
		model.Tabs[i].Active = i == len(model.Tabs)-1
	}
	tester.Frame()
	// Three display frames at the tester's 60 Hz refresh: the reveal must be
	// travelling, and the strip must have passed the middle tab's place. The
	// frame after Advance settles the clock on the tester's end time, so the
	// retarget below is compared on a frame that advances no time.
	tester.Advance(50 * time.Millisecond)
	tester.Frame()
	// TODO(mygo 1.0): window reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	w := model.Motion.window()
	if !w.revealRunning || w.reveal.Velocity <= 0 {
		t.Fatalf("the reveal is not travelling: running=%v velocity=%.1f", w.revealRunning, w.reveal.Velocity)
	}
	before, where := w.reveal.Velocity, scroll.X

	// Activate a tab in the middle: the destination is now behind the strip.
	for i := range model.Tabs {
		model.Tabs[i].Active = i == 2
	}
	tester.Frame()
	if scroll.X != where {
		t.Fatalf("the activation jumped the strip from %.2f to %.2f", where, scroll.X)
	}
	if w.reveal.Velocity != before {
		t.Fatalf("a retarget changed the reveal's velocity %.2f -> %.2f, want it carried", before, w.reveal.Velocity)
	}
	if w.reveal.Target >= 0 && w.reveal.Target >= where {
		t.Fatalf("the new destination %.2f is not behind the strip at %.2f", w.reveal.Target, where)
	}
	tester.Advance(300 * time.Millisecond)
	if w.revealRunning {
		t.Fatalf("the redirect never settled: at %.2f toward %.2f", scroll.X, w.reveal.Target)
	}
}
