package dnd

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSessionEndsItselfOnTheFrameNothingReports(t *testing.T) {
	var session DragSession
	tester := ui.NewTester(func() {
		source := ui.Box().Style(s.Width(80), s.Height(30)).Label("source")
		source = Carries(source, Item{Kind: Tab, ID: "t1"}, "tabs")
		session.Track(source, Item{Kind: Tab, ID: "t1"})
		session.Settle()
	}, 200, 120)
	tester.Frame()

	source, _ := tester.Find("source")
	tester.Press(ui.Point{X: source.X + 10, Y: source.Y + 10}, 0)
	tester.MoveTo(ui.Point{X: source.X + 40, Y: source.Y + 10})
	tester.Frame()
	if !session.Active() {
		t.Fatal("a dragged source did not start the session")
	}
	if item, ok := session.Carried(); !ok || item.ID != "t1" {
		t.Fatalf("carried %+v ok=%v, want t1", item, ok)
	}

	// Let go: the surface keeps building the source, but it no longer drags,
	// and nothing else has to tell the session.
	tester.Release(ui.Point{X: source.X + 40, Y: source.Y + 10})
	tester.Frame()
	if session.Active() {
		t.Fatal("the session outlived the press")
	}
	if _, ok := session.Carried(); ok {
		t.Fatal("an ended session still carries its item")
	}
}

func TestSessionCarriesTheLastSourceThatReported(t *testing.T) {
	var session DragSession
	var first, second ui.Element
	tester := ui.NewTester(func() {
		first = Carries(ui.Box().Style(s.Width(60), s.Height(30)).Label("one"), Item{Kind: Note, ID: "one"}, "tree")
		second = Carries(ui.Box().Style(s.Width(60), s.Height(30)).Label("two"), Item{Kind: Note, ID: "two"}, "tree")
		session.Track(first, Item{Kind: Note, ID: "one"})
		session.Track(second, Item{Kind: Note, ID: "two"})
		session.Settle()
	}, 200, 120)
	tester.Frame()
	if session.Active() {
		t.Fatal("a session with nothing pressed is active")
	}
}

// A surface can drag something that never leaves it — the editor moves its own
// blocks — and still needs the session's rule: the drag it follows ends when
// nothing reports it.
func TestTrackLiveFollowsADragThatCarriesNoItem(t *testing.T) {
	var session DragSession
	tester := ui.NewTester(func() {
		source := ui.Box().Style(s.Width(40), s.Height(20)).Label("grip").Drag("block")
		session.TrackLive(source)
		session.Settle()
	}, 160, 80)
	tester.Frame()

	source, _ := tester.Find("grip")
	tester.Press(ui.Point{X: source.X + 20, Y: source.Y + 10}, 0)
	tester.MoveTo(ui.Point{X: source.X + 40, Y: source.Y + 30})
	tester.Frame()
	if !session.Active() {
		t.Fatal("a dragged grip did not start the session")
	}
	if _, ok := session.Carried(); ok {
		t.Fatal("a session tracking a value-less drag reports an item")
	}

	tester.Release(ui.Point{X: source.X + 40, Y: source.Y + 30})
	tester.Frame()
	if session.Active() {
		t.Fatal("the session outlived the drag")
	}
}
