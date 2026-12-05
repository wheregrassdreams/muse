package navigationrail

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestTheHeadingCardFollowsAndKeepsItsMomentum: the preview card is a thing
// under the pointer, so it opens on the heading it found, follows when the
// pointer crosses to another one, and a retarget mid-crossing only moves its
// destination — the speed it had is not reset. The rail used to ease by 22 % of
// the remaining distance every frame, which is a different travel on a 120 Hz
// display and cannot carry momentum.
func TestTheHeadingCardFollowsAndKeepsItsMomentum(t *testing.T) {
	frame := Frame{
		Visible: true, Revision: 1, Active: 0,
		Items: []Item{
			{Offset: 0, Level: 1}, {Offset: 10, Level: 2}, {Offset: 20, Level: 2},
			{Offset: 30, Level: 3}, {Offset: 40, Level: 2}, {Offset: 50, Level: 2},
			{Offset: 60, Level: 1},
		},
	}
	bounds := ui.Rect{X: 20, Y: 30, W: 320, H: 300}
	handle := NewHandle()
	theme := ui.LightTheme()
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, theme).Fill().Background(theme.Background).Children(func() {
			handle.Draw(c, bounds, frame, Panel{}, func(int) Preview { return Preview{Title: "Heading"} }, nil)
		})
	}, 400, 360)
	tester.Frame()

	var pitch float32
	ys := Positions(nil, len(frame.Items), bounds.H-2*Inset, &pitch)
	if pitch <= 0 {
		t.Fatal("the rail has no pitch")
	}
	x := bounds.X + bounds.W - Inset - Width/2
	centre := func(i int) float32 { return bounds.Y + Inset + ys[i] }
	moveTo := func(i int) {
		tester.Move(x, centre(i))
		tester.Frame()
	}

	moveTo(1)
	if got := handle.Snapshot().CardY; math.Abs(float64(got-centre(1))) > 0.01 {
		t.Fatalf("the card opened at %.2f, want the hovered heading %.2f", got, centre(1))
	}

	moveTo(4)
	if got := handle.Snapshot().CardY; math.Abs(float64(got-centre(1))) > 0.01 {
		t.Fatalf("crossing to another heading jumped the card to %.2f on its first frame", got)
	}
	tester.Advance(48 * time.Millisecond)
	snap := handle.Snapshot()
	mid := snap.CardY
	if mid <= centre(1) || mid >= centre(4) {
		t.Fatalf("48 ms into the crossing the card is at %.2f, want it between %.2f and %.2f", mid, centre(1), centre(4))
	}
	if snap.CardVelocity <= 0 {
		t.Fatalf("the card is at %.2f moving at %.2f DIP/s, want it travelling down the rail", mid, snap.CardVelocity)
	}

	// Back to the top mid-crossing: the destination moves, the travel does not
	// stop dead.
	before := snap.CardVelocity
	moveTo(0)
	snap = handle.Snapshot()
	if snap.CardY != mid {
		t.Fatalf("retargeting jumped the card from %.2f to %.2f", mid, snap.CardY)
	}
	if snap.CardVelocity != before {
		t.Fatalf("retargeting changed the card's velocity %.2f -> %.2f, want it carried", before, snap.CardVelocity)
	}
	tester.Advance(300 * time.Millisecond)
	if got := handle.Snapshot().CardY; got != centre(0) {
		t.Fatalf("the card settled at %.2f, want the heading's %.2f", got, centre(0))
	}
}
