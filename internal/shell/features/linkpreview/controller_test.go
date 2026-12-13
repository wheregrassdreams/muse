package linkpreview

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/popup"
)

// testClock is the controller's clock in tests. v1's view runs once, so the
// dwell and the leave grace are read on every build and advanced by the test,
// while the c.After timers that ask for those builds read the tester's clock:
// both move together.
type testClock struct{ now time.Time }

func newTestClock() *testClock { return &testClock{now: time.Unix(3_000_000, 0)} }

func (c *testClock) Now() time.Time { return c.now }

// advance moves the controller's clock and the tester's frame clock by the
// same amount.
func (c *testClock) advance(tt *ui.Tester, d time.Duration) {
	c.now = c.now.Add(d)
	tt.Advance(d)
}

func TestControllerOwnsHoverLifecycle(t *testing.T) {
	controller := NewController(ControllerOptions{})
	if controller.IsOpen() {
		t.Fatal("new controller is open")
	}

	anchor := popup.Anchor{Note: "Source.md", From: 30, To: 50}
	controller.Hover("Notes/Target#Section", anchor)
	snapshot := controller.Snapshot()
	if !controller.IsOpen() || snapshot.Target != "Notes/Target#Section" || snapshot.Anchor != anchor {
		t.Fatalf("hover state was not recorded: %+v", snapshot)
	}
	if snapshot.Entered.IsZero() || time.Since(snapshot.Entered) > time.Second {
		t.Fatalf("hover entry time was not captured: %+v", snapshot)
	}

	controller.Clear()
	if controller.IsOpen() || controller.Snapshot().Target != "" {
		t.Fatal("clear left the preview active")
	}
}

func TestControllerRenderUsesInjectedResolutionAndSuppression(t *testing.T) {
	var suppressed bool
	clock := newTestClock()
	controller := NewController(ControllerOptions{Now: clock.Now, Ports: Ports{
		Suppressed: func() bool { return suppressed },
		ResolveNote: func(target string) (NoteTarget, bool) {
			if target != "Notes/Target" {
				return NoteTarget{}, false
			}
			return NoteTarget{Title: "Target", Path: "Notes/Target.md", Source: "Preview body"}, true
		},
		ContentPane:   func() ui.Rect { return ui.Rect{W: 800, H: 600} },
		ResolveAnchor: func(popup.Anchor) (ui.Rect, bool) { return ui.Rect{X: 20, Y: 20, W: 60, H: 18}, true },
	}})
	controller.Hover("Notes/Target", popup.Anchor{Note: "Source.md", From: 20, To: 32})

	tester := ui.NewTester(func() {
		controller.Render()
	}, 800, 600)
	tester.Frame()
	if tester.HasText("Preview body") {
		t.Fatal("preview rendered before the dwell delay")
	}

	clock.advance(tester, DwellDelay+10*time.Millisecond)
	if !tester.HasText("Preview body") {
		t.Fatalf("injected note was not rendered after dwell delay: %q", tester.Texts())
	}

	// The host re-hovers the same link: the anchor changes, so the card builds
	// again and sees the suppression.
	suppressed = true
	controller.Hover("Notes/Target", popup.Anchor{Note: "Source.md", From: 21, To: 33})
	tester.Frame()
	if tester.HasText("Preview body") {
		t.Fatal("suppressed preview remained visible")
	}
}

func TestControllerClosesAfterLeavingScrolledOverlay(t *testing.T) {
	clock := newTestClock()
	controller := NewController(ControllerOptions{Now: clock.Now, Ports: Ports{
		ResolveNote: func(target string) (NoteTarget, bool) {
			return NoteTarget{Title: "Target", Path: "Target.md", Source: "Preview body"}, target == "Target"
		},
		ContentPane:   func() ui.Rect { return ui.Rect{W: 240, H: 160} },
		ResolveAnchor: func(popup.Anchor) (ui.Rect, bool) { return ui.Rect{X: 0, Y: 0, W: 60, H: 18}, true },
	}})
	controller.Hover("Target", popup.Anchor{Note: "Target.md", From: 0, To: 6})
	tester := ui.NewTester(func() {
		controller.Render()
	}, 240, 160)
	tester.Frame()
	clock.advance(tester, DwellDelay+10*time.Millisecond)
	if !tester.HasText("Preview body") {
		t.Fatalf("preview did not render after dwell delay: %q", tester.Texts())
	}
	card, ok := tester.Find("链接预览")
	if !ok {
		t.Fatalf("preview card missing: %q", tester.Texts())
	}
	center := ui.Point{X: card.X + card.W/2, Y: card.Y + card.H/2}
	tester.MoveTo(center)
	if !controller.Snapshot().OverlayHovered || !controller.Snapshot().LeaveAt.IsZero() {
		t.Fatalf("entering preview started its dismissal: %+v", controller.Snapshot())
	}
	tester.Scroll(center, 0, 90)
	if !controller.IsOpen() || !controller.Snapshot().OverlayHovered || !controller.Snapshot().LeaveAt.IsZero() {
		t.Fatalf("scrolling inside preview lost its hover grace: %+v", controller.Snapshot())
	}
	tester.MoveTo(ui.Point{X: 1, Y: 1})
	if !controller.IsOpen() || controller.Snapshot().OverlayHovered || controller.Snapshot().LeaveAt.IsZero() {
		t.Fatalf("leaving preview did not start dismissal: %+v", controller.Snapshot())
	}
	clock.advance(tester, LeaveDelay+10*time.Millisecond)
	if controller.IsOpen() {
		t.Fatalf("preview remained after pointer left: %+v", controller.Snapshot())
	}
}
