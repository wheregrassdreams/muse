package motion

import (
	"math"
	"testing"
	"time"
)

var testStart = time.Unix(1_700_000_000, 0)

// at60 runs a spring from rest toward to at 60 Hz and returns where it is
// after t, with the final partial frame every real window has.
func at60(from, to float32, t time.Duration) float32 {
	s := Spring{Value: from, Target: to, At: testStart}
	for elapsed := time.Duration(0); elapsed < t; elapsed += time.Second / 60 {
		s.Advance(testStart.Add(elapsed + min(time.Second/60, t-elapsed)))
	}
	return s.Value
}

// TestSpringSamplingIsPinned pins the token table in the package comment: a
// 200 DIP trip covers these fractions of the distance at 60 Hz. The numbers are
// the measured feel of the tab preview card, not a curve anyone chose; a token
// change that moves them is a change to the card's feel.
func TestSpringSamplingIsPinned(t *testing.T) {
	const trip = 200
	want := map[time.Duration]float32{
		20 * time.Millisecond:  20.1,
		35 * time.Millisecond:  41.0,
		50 * time.Millisecond:  59.2,
		80 * time.Millisecond:  82.8,
		150 * time.Millisecond: 98.5,
	}
	for at, percent := range want {
		got := at60(0, trip, at) / trip * 100
		if math.Abs(float64(got-percent)) > 0.1 {
			t.Fatalf("at %v the spring covered %.2f%%, want %.1f%%", at, got, percent)
		}
	}
	if got := at60(0, trip, 250*time.Millisecond); got != trip {
		t.Fatalf("at 250 ms the spring is at %.3f, want the target %d", got, trip)
	}
}

// TestSpringStartsOnTheFrameItsTargetChanges is 跟手: a spring is already
// moving one frame after the target moves, where a symmetric ease is still at
// rest. The old 150 ms ease-in-out card was at 0.9 % after 20 ms.
func TestSpringStartsOnTheFrameItsTargetChanges(t *testing.T) {
	s := Spring{Value: 10, Target: 210, At: testStart}
	s.Advance(testStart.Add(time.Second / 60))
	if moved := s.Value - 10; moved <= 0.5 {
		t.Fatalf("one frame in the spring moved %.3f DIP, want it following at once", moved)
	}
	if covered := at60(10, 210, 20*time.Millisecond) - 10; covered < 0.15*200 || covered > 0.45*200 {
		t.Fatalf("20 ms in the spring covered %.1f%% of a 200 DIP trip, want its 15..45%% band", covered/2)
	}
}

// TestSpringCarriesVelocityThroughARetarget: a retarget writes the target and
// nothing else. The speed survives the change of destination, so a card
// travelling between pills never stops dead at the next one.
func TestSpringCarriesVelocityThroughARetarget(t *testing.T) {
	s := Spring{Value: 10, Target: 210, At: testStart}
	now := testStart
	for i := 0; i < 4; i++ {
		now = now.Add(time.Second / 60)
		s.Advance(now)
	}
	before, where := s.Velocity, s.Value
	if before < 500 {
		t.Fatalf("the spring was moving at %.1f DIP/s when retargeted; the test proves nothing", before)
	}
	s.Target = -50
	s.Advance(now) // no time passed: only the destination changed
	if s.Value != where {
		t.Fatalf("the retarget jumped the value from %.3f to %.3f", where, s.Value)
	}
	if math.Abs(float64(s.Velocity-before)) > 0.10*math.Abs(float64(before)) {
		t.Fatalf("a retarget changed the velocity %.1f -> %.1f DIP/s, want it carried", before, s.Velocity)
	}
	now = now.Add(4 * time.Millisecond)
	s.Advance(now)
	if s.Value <= where {
		t.Fatalf("the spring stopped dead at the retarget: %.3f -> %.3f", where, s.Value)
	}
	// It lands on the new target exactly, a little later.
	for i := 0; i < 40; i++ {
		now = now.Add(time.Second / 60)
		s.Advance(now)
	}
	if s.Value != -50 {
		t.Fatalf("after the retarget the spring is at %.3f, want -50", s.Value)
	}
}

// TestSpringIsFrameRateIndependent: the integrator takes the time that really
// passed, so 60 and 120 Hz show the same value at the same moment. Measured
// worst case here is under 0.1 DIP, against the 1.5 DIP allowance.
func TestSpringIsFrameRateIndependent(t *testing.T) {
	for _, at := range []time.Duration{20, 35, 50, 80, 100, 150, 200, 240} {
		at *= time.Millisecond
		h60 := sample(0, 200, time.Second/60, at)
		h120 := sample(0, 200, time.Second/120, at)
		if d := math.Abs(float64(h60 - h120)); d > 1.5 {
			t.Fatalf("at %v the 60 Hz spring is at %.2f and the 120 Hz one at %.2f (%.2f DIP apart)", at, h60, h120, d)
		}
	}
	for _, frame := range []time.Duration{time.Second / 60, time.Second / 120} {
		if got := sample(0, 200, frame, 600*time.Millisecond); got != 200 {
			t.Fatalf("at %v frames the spring settled at %.3f, want 200", frame, got)
		}
	}
}

// sample runs a spring from rest at a steady frame rate and returns its value
// after t.
func sample(from, to float32, frame, t time.Duration) float32 {
	s := Spring{Value: from, Target: to, At: testStart}
	for elapsed := time.Duration(0); elapsed < t; elapsed += frame {
		s.Advance(testStart.Add(elapsed + min(frame, t-elapsed)))
	}
	return s.Value
}

// TestSpringSurvivesA100msHitch: a hitched frame is cut into 4 ms steps, so the
// value neither overshoots wildly nor rings, and once the hitch is over it is
// on the same trajectory a smooth run is at that wall-clock moment. Measured
// worst deviation here is 0.04 DIP.
func TestSpringSurvivesA100msHitch(t *testing.T) {
	s := Spring{Value: 0, Target: 200, At: testStart}
	now := testStart
	const frame = time.Second / 60
	maxValue := float32(0)
	var times []time.Duration
	var values []float32
	for i := 1; i <= 40; i++ {
		dt := frame
		if i == 5 {
			dt = 100 * time.Millisecond
		}
		now = now.Add(dt)
		s.Advance(now)
		maxValue = max(maxValue, s.Value)
		times = append(times, now.Sub(testStart))
		values = append(values, s.Value)
	}
	if over := maxValue - 200; over > 0.02*200 {
		t.Fatalf("the hitched spring overshot by %.2f DIP, want at most 2%% of the trip", over)
	}
	if s.Value != 200 {
		t.Fatalf("the hitched spring settled at %.3f, want 200", s.Value)
	}
	for i := 5; i < len(times); i++ {
		want := sample(0, 200, frame, times[i])
		if d := math.Abs(float64(values[i] - want)); d > 1.5 {
			t.Fatalf("after the hitch the spring is %.2f DIP off the smooth trajectory at %v (%.2f vs %.2f)",
				d, times[i], values[i], want)
		}
	}
}

// TestSpringLandsExactlyAndRests: the snap puts the value on the target, not
// an epsilon away from it, and a value at rest stays put frame after frame.
func TestSpringLandsExactlyAndRests(t *testing.T) {
	s := Spring{Value: 10, Target: 210, At: testStart}
	now := testStart
	var landed time.Duration
	for i := 1; i <= 90; i++ {
		now = now.Add(time.Second / 60)
		s.Advance(now)
		if landed == 0 && s.Value == 210 {
			landed = now.Sub(testStart)
		}
	}
	if landed == 0 || landed > 250*time.Millisecond {
		t.Fatalf("the spring landed at %v, want exactly on its target within 250 ms", landed)
	}
	for i := 0; i < 5; i++ {
		now = now.Add(time.Second / 60)
		s.Advance(now)
		if s.Value != 210 || s.Velocity != 0 {
			t.Fatalf("a resting spring drifted to %.4f at %.1f DIP/s", s.Value, s.Velocity)
		}
	}
}

// TestSpringIsStableAtExtremeDT: a suspended machine comes back with one huge
// frame. It must land on the target, not explode or need a step per millisecond
// of sleep, and a clock that went backwards must only re-anchor.
func TestSpringIsStableAtExtremeDT(t *testing.T) {
	for _, dt := range []time.Duration{time.Second, 10 * time.Second, 24 * time.Hour} {
		s := Spring{Value: 10, Target: 210, At: testStart}
		s.Advance(testStart.Add(dt))
		if s.Value != 210 || s.Velocity != 0 {
			t.Fatalf("one %v frame left the spring at %.3f (%.1f DIP/s), want it landed", dt, s.Value, s.Velocity)
		}
	}
	// A clock that goes backwards (a restored clock, a wrapped time) must not
	// integrate a negative step; it anchors and waits.
	s := Spring{Value: 10, Target: 210, At: testStart}
	s.Advance(testStart.Add(-time.Second))
	if s.Value != 10 || s.Velocity != 0 {
		t.Fatalf("a backwards clock moved the spring to %.3f (%.1f DIP/s)", s.Value, s.Velocity)
	}
	s.Advance(testStart)
	if s.Value <= 10 || math.IsNaN(float64(s.Value)) || math.IsInf(float64(s.Value), 0) {
		t.Fatalf("after the clock caught up the spring is at %.3f", s.Value)
	}
}

// TestVec2SpringMovesBothAxes: X and Y are independent springs on one clock,
// so a diagonal move is under way on both in the same frame.
func TestVec2SpringMovesBothAxes(t *testing.T) {
	s := Vec2Spring{Value: Vec2{X: 10, Y: 10}, Target: Vec2{X: 210, Y: -90}, At: testStart}
	s.Advance(testStart.Add(time.Second / 60))
	if s.Value.X <= 10 || s.Value.Y >= 10 {
		t.Fatalf("one frame in the two-axis spring is at %+v, want both axes moving", s.Value)
	}
	now := testStart.Add(time.Second / 60)
	for i := 0; i < 60; i++ {
		now = now.Add(time.Second / 60)
		s.Advance(now)
	}
	if s.Value != (Vec2{X: 210, Y: -90}) || s.Velocity != (Vec2{}) {
		t.Fatalf("the two-axis spring settled at %+v (%.1f DIP/s), want the target", s.Value, s.Velocity)
	}
}

// TestRectSpringMovesAndResizesAsOneBody: all four edges move on the same
// clock, and a retarget of the box leaves the velocity of every axis alone.
func TestRectSpringMovesAndResizesAsOneBody(t *testing.T) {
	from := Rect{X: 10, Y: 10, W: 285, H: 230}
	to := Rect{X: 210, Y: 60, W: 245, H: 200}
	s := RectSpring{Value: from, Target: to, At: testStart}
	now := testStart
	for i := 0; i < 4; i++ {
		now = now.Add(time.Second / 60)
		s.Advance(now)
	}
	vel := s.Velocity
	if vel.X <= 0 || vel.Y <= 0 || vel.W >= 0 || vel.H >= 0 {
		t.Fatalf("the box's axes are not all travelling: %+v", vel)
	}
	s.Target = Rect{X: -50, Y: 0, W: 285, H: 230}
	s.Advance(now)
	if s.Velocity != vel {
		t.Fatalf("a retarget changed the box's velocity %+v -> %+v", vel, s.Velocity)
	}
	for i := 0; i < 60; i++ {
		now = now.Add(time.Second / 60)
		s.Advance(now)
	}
	if s.Value != s.Target || s.Velocity != (Rect{}) {
		t.Fatalf("the box settled at %+v (%.1f DIP/s), want %+v", s.Value, s.Velocity, s.Target)
	}
}

// TestRectSpringSettlesEachAxisBeforeSnapping: one axis still far out keeps
// the whole box moving; the snap only happens when every edge is home.
func TestRectSpringSettlesEachAxisBeforeSnapping(t *testing.T) {
	from := Rect{X: 0, Y: 0, W: 0, H: 0}
	to := Rect{X: 200, Y: 0, W: 0, H: 0}
	s := RectSpring{Value: from, Target: to, At: testStart}
	s.Advance(testStart.Add(time.Second / 60))
	s.Target = Rect{X: 200, Y: 40, W: 0, H: 0}
	if s.Landed() {
		t.Fatal("the box is landed while its Y axis has not started")
	}
	for i := 0; i < 60; i++ {
		s.Advance(s.At.Add(time.Second / 60))
	}
	if !s.Landed() || s.Value != s.Target {
		t.Fatalf("the box is at %+v after a y retarget, want %+v", s.Value, s.Target)
	}
}
