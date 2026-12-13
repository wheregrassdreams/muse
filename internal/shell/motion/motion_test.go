package motion

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestProgressHonorsDelayAndDuration(t *testing.T) {
	s := Spec{Duration: 100 * time.Millisecond, Delay: 20 * time.Millisecond, Ease: Linear}
	cases := []struct {
		at   time.Duration
		want float32
	}{
		{0, 0}, {20 * time.Millisecond, 0}, {70 * time.Millisecond, 0.5}, {120 * time.Millisecond, 1}, {500 * time.Millisecond, 1},
	}
	for _, c := range cases {
		if got := s.Progress(c.at, false); got != c.want {
			t.Fatalf("Progress(%v) = %v, want %v", c.at, got, c.want)
		}
	}
}

func TestReducedPolicies(t *testing.T) {
	s := Spec{Duration: 200 * time.Millisecond, Ease: Linear, Reduced: ReducedInstant}
	if got := s.Progress(10*time.Millisecond, true); got != 1 {
		t.Fatalf("instant = %v, want 1", got)
	}
	s.Reduced = ReducedShorten
	if got := s.Progress(ShortenCap+time.Millisecond, true); got != 1 {
		t.Fatalf("shorten = %v, want 1", got)
	}
	s.Reduced = ReducedKeep
	if got := s.Progress(100*time.Millisecond, true); got != 0.5 {
		t.Fatalf("keep = %v, want 0.5", got)
	}
}

func TestTrackInterruptsFromCurrentValue(t *testing.T) {
	now := time.Unix(0, 0)
	s := Spec{Duration: 100 * time.Millisecond, Ease: Linear}
	first := NewTrack(0, 100, s, now)
	mid := first.At(now.Add(50*time.Millisecond), false)
	if mid != 50 {
		t.Fatalf("mid = %v, want 50", mid)
	}
	second := NewTrack(mid, 200, s, now.Add(50*time.Millisecond))
	if got := second.At(now.Add(100*time.Millisecond), false); got != 125 {
		t.Fatalf("retarget = %v, want 125", got)
	}
}

func TestRectTrackAndInterpolation(t *testing.T) {
	now := time.Unix(0, 0)
	s := Spec{Duration: 100 * time.Millisecond, Ease: Linear}
	tr := NewRectTrack(ui.Rect{X: 0, Y: 0, W: 10, H: 10}, ui.Rect{X: 100, Y: 50, W: 30, H: 20}, s, now)
	got := tr.At(now.Add(50*time.Millisecond), false)
	if got != (ui.Rect{X: 50, Y: 25, W: 20, H: 15}) {
		t.Fatalf("rect = %+v", got)
	}
	out := InterpolateRects(
		map[string]ui.Rect{"a": {X: 0, W: 10}, "b": {X: 20, W: 10}},
		map[string]ui.Rect{"a": {X: 10, W: 10}, "c": {X: 40, W: 10}},
		0.5,
	)
	if out["a"].X != 5 {
		t.Fatalf("a = %+v", out["a"])
	}
	if out["b"].X != 20 {
		t.Fatalf("b = %+v", out["b"])
	}
	if out["c"].X != 40 {
		t.Fatalf("c = %+v", out["c"])
	}
}

func TestLayoutInterpolatesRects(t *testing.T) {
	now := time.Unix(0, 0)
	from := map[string]ui.Rect{"a": {X: 0, W: 10}, "b": {X: 20, W: 10}}
	to := map[string]ui.Rect{"a": {X: 10, W: 20}, "c": {X: 40, W: 10}}
	l := NewLayout(from, to, Spec{Duration: 100 * time.Millisecond, Ease: Linear}, now)
	got := l.At(now.Add(50*time.Millisecond), false)
	if got["a"] != (ui.Rect{X: 5, W: 15}) {
		t.Fatalf("a = %+v", got["a"])
	}
	if l.Done(now.Add(50*time.Millisecond), false) {
		t.Fatal("layout finished early")
	}
	if !l.Done(now.Add(100*time.Millisecond), false) {
		t.Fatal("layout did not finish")
	}
}
