package tabs

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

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
	return ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Padding(0).Children(func() {
			Render(c, *model, func(Action) {})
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

// Choosing Home scrolls the strip back to the start after the tabs had taken
// the pill out of view.
func TestChoosingHomeRevealsItAgain(t *testing.T) {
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
