package scrollbar

import (
	"testing"
	"time"
)

func TestIndicatorOnlyTracksActualMovement(t *testing.T) {
	var i Indicator
	n := time.Now()
	if i.Visible(n, 0, 10) {
		t.Fatal("initial offset showed indicator")
	}
	if i.Visible(n.Add(time.Second), 0, 10) {
		t.Fatal("stationary hover showed indicator")
	}
	if !i.Visible(n.Add(time.Second), 0, 20) {
		t.Fatal("movement did not show indicator")
	}
	if !i.Visible(n.Add(time.Second+600*time.Millisecond), 0, 20) {
		t.Fatal("hid too early")
	}
	if i.Visible(n.Add(time.Second+VisibleFor), 0, 20) {
		t.Fatal("stationary indicator did not expire")
	}
	if !i.Visible(n.Add(2*time.Second), 4, 20) {
		t.Fatal("horizontal movement did not show indicator")
	}
}

func TestLaneIsDecidedBeforeLayoutAndLatched(t *testing.T) {
	var i Indicator
	const width = 14
	if got := i.Lane(7, 900, 500, width); got != width {
		t.Fatalf("overflowing content lane = %v, want %v", got, width)
	}
	// The same content still overflows even if a caller's next estimate is
	// small: the decision belongs to the signature, not to the last number.
	if got := i.Lane(7, 100, 500, width); got != width {
		t.Fatalf("latched lane = %v, want %v", got, width)
	}
	if got := i.Lane(8, 100, 500, width); got != 0 {
		t.Fatalf("content that fits lane = %v, want 0", got)
	}
	if got := i.Lane(8, 900, 500, width); got != 0 {
		t.Fatalf("fit lane stayed latched after a large estimate: %v", got)
	}
}
