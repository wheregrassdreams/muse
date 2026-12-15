package tabs

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestStateDwellGraceAndFade(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	hover := testHover("alpha", "alpha.md", 10, 10, 120, 30)
	var st state

	// Resting starts the visit but draws nothing: the dwell is due exactly.
	ch := st.advance(now, hover, 640)
	if ch.Showing || ch.Opened {
		t.Fatalf("the card opened at rest: %+v", ch)
	}
	if want := now.Add(Dwell); !ch.Due.Equal(want) {
		t.Fatalf("dwell due = %v, want exactly %v", ch.Due, want)
	}
	// Two hundred milliseconds in, it is still waiting on the same deadline.
	ch = st.advance(now.Add(200*time.Millisecond), hover, 640)
	if ch.Showing {
		t.Fatal("the card opened before the dwell")
	}
	if want := now.Add(Dwell); !ch.Due.Equal(want) {
		t.Fatalf("the dwell moved to %v, want %v", ch.Due, want)
	}
	// The deadline elapsing opens it, and no timer remains.
	openedAt := now.Add(Dwell)
	ch = st.advance(openedAt, hover, 640)
	if !ch.Opened || !ch.Showing {
		t.Fatalf("the dwell elapsed without opening: %+v", ch)
	}
	if !ch.Due.IsZero() {
		t.Fatalf("an open card still has a deadline: %v", ch.Due)
	}
	if st.tabID != "alpha" || st.path != "alpha.md" {
		t.Fatalf("the card shows tab %q path %q", st.tabID, st.path)
	}

	// Leaving keeps it through the grace, exactly.
	leftAt := openedAt.Add(300 * time.Millisecond)
	ch = st.advance(leftAt, Hover{}, 640)
	if !ch.Showing || ch.Fade || st.currentPhase() != phaseShown {
		t.Fatalf("leaving did not start the grace: %+v", ch)
	}
	if want := leftAt.Add(LeaveGrace); !ch.Due.Equal(want) {
		t.Fatalf("grace due = %v, want %v", ch.Due, want)
	}
	ch = st.advance(leftAt.Add(LeaveGrace-1), Hover{}, 640)
	if !ch.Showing || ch.Fade {
		t.Fatalf("the card faded before the grace ended: %+v", ch)
	}
	// The grace ends: the fade starts, and its end is the next deadline.
	graceEnd := leftAt.Add(LeaveGrace)
	ch = st.advance(graceEnd, Hover{}, 640)
	if !ch.Showing || !ch.Fade || st.currentPhase() != phaseClosing {
		t.Fatalf("the grace ended without a fade: %+v", ch)
	}
	if want := graceEnd.Add(ExitDuration); !ch.Due.Equal(want) {
		t.Fatalf("fade due = %v, want %v", ch.Due, want)
	}
	// The fade's end dismisses it, and there is no timer left.
	ch = st.advance(graceEnd.Add(ExitDuration), Hover{}, 640)
	if ch.Showing || !ch.Dismissed || st.currentPhase() != phaseIdle {
		t.Fatalf("the fade did not end the card: %+v", ch)
	}
	if !ch.Due.IsZero() {
		t.Fatalf("a dismissed card has a deadline: %v", ch.Due)
	}
}

func TestStateQuickPassNeverFlashes(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	alpha := testHover("alpha", "alpha.md", 10, 10, 120, 30)
	beta := testHover("beta", "beta.md", 200, 10, 120, 30)
	var st state

	st.advance(now, alpha, 640)
	st.advance(now.Add(120*time.Millisecond), beta, 640)
	ch := st.advance(now.Add(280*time.Millisecond), Hover{}, 640)
	if ch.Showing || !ch.Dismissed {
		t.Fatalf("the quick pass did not end at once: %+v", ch)
	}
	// Nothing may ghost a card after the moment a stale leave would have.
	for i := 0; i < 20; i++ {
		ch = st.advance(now.Add(280*time.Millisecond+time.Duration(i)*20*time.Millisecond).Add(20*time.Millisecond), Hover{}, 640)
		if ch.Showing || st.tabID != "" {
			t.Fatalf("a quick pass flashed a card at step %d: %+v", i, ch)
		}
	}
}

func TestStateReturningDuringGraceAndFadeKeepsOneCard(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	hover := testHover("alpha", "alpha.md", 10, 10, 120, 30)
	var st state

	st.advance(now, hover, 640)
	st.advance(now.Add(Dwell), hover, 640)
	leftAt := now.Add(Dwell + 100*time.Millisecond)
	st.advance(leftAt, Hover{}, 640)

	// Back before the grace ends: the same card, the grace cancelled and no
	// exit to restore (the fade has not begun).
	ch := st.advance(leftAt.Add(100*time.Millisecond), hover, 640)
	if !ch.Showing || ch.Opened || ch.Fade {
		t.Fatalf("returning during the grace reopened or closed: %+v", ch)
	}
	if !ch.Due.IsZero() {
		t.Fatalf("a returned card still has a deadline: %v", ch.Due)
	}
	// Leave again and catch it mid-fade.
	st.advance(leftAt.Add(400*time.Millisecond), Hover{}, 640)
	st.advance(leftAt.Add(400*time.Millisecond+LeaveGrace), Hover{}, 640)
	ch = st.advance(leftAt.Add(400*time.Millisecond+LeaveGrace+40*time.Millisecond), hover, 640)
	if !ch.Showing || !ch.Returned {
		t.Fatalf("returning during the fade did not restore the card: %+v", ch)
	}
}

func TestStateMuteSuppressesTheClickVisitOnly(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	alpha := testHover("alpha", "alpha.md", 10, 10, 120, 30)
	var st state

	st.mute("alpha", now)
	// The visit that began with a click never opens, however long it rests.
	st.advance(now, alpha, 640)
	ch := st.advance(now.Add(Dwell+time.Second), alpha, 640)
	if ch.Showing {
		t.Fatal("a click's own pill opened a card")
	}
	// Leaving and coming straight back is still the same visit: the quick
	// pass's reset keeps the mute.
	leftAt := now.Add(Dwell + 1100*time.Millisecond)
	st.advance(leftAt, Hover{}, 640)
	ch = st.advance(leftAt.Add(100*time.Millisecond), alpha, 640)
	ch = st.advance(leftAt.Add(100*time.Millisecond+Dwell), alpha, 640)
	if ch.Showing {
		t.Fatalf("coming straight back lifted the mute: %+v", ch)
	}
	// Off the pill long enough that a return is a new visit: it previews.
	offAt := leftAt.Add(100*time.Millisecond + Dwell + 100*time.Millisecond)
	st.advance(offAt, Hover{}, 640)
	backAt := offAt.Add(UnmuteAfter + time.Millisecond)
	st.advance(backAt, alpha, 640)
	ch = st.advance(backAt.Add(Dwell), alpha, 640)
	if !ch.Opened || !ch.Showing {
		t.Fatalf("a new visit to the clicked pill did not preview: %+v", ch)
	}
}

func TestStateAnotherPillLiftsTheMute(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	alpha := testHover("alpha", "alpha.md", 10, 10, 120, 30)
	beta := testHover("beta", "beta.md", 200, 10, 120, 30)
	var st state

	st.mute("alpha", now)
	st.advance(now, alpha, 640)
	st.advance(now.Add(Dwell), alpha, 640)
	// Resting on another pill lifts the mute, and that visit is a fresh dwell.
	st.advance(now.Add(Dwell+100*time.Millisecond), beta, 640)
	ch := st.advance(now.Add(2*Dwell+100*time.Millisecond), beta, 640)
	if !ch.Opened || !ch.Showing {
		t.Fatalf("another pill did not lift the mute: %+v", ch)
	}
}

func TestStateOneCardTravels(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	alpha := testHover("alpha", "alpha.md", 10, 10, 120, 30)
	beta := testHover("beta", "beta.md", 300, 10, 120, 30)
	var st state

	st.advance(now, alpha, 640)
	ch := st.advance(now.Add(Dwell), alpha, 640)
	if !ch.Opened {
		t.Fatal("the first card did not open")
	}
	opened := st.openedAt()
	ch = st.advance(now.Add(Dwell+200*time.Millisecond), beta, 640)
	if !ch.Showing || !ch.Moved || ch.Opened {
		t.Fatalf("crossing pills did not retarget one card: %+v", ch)
	}
	if st.tabID != "beta" || st.path != "beta.md" {
		t.Fatalf("the travelling card shows %q", st.path)
	}
	if st.openedAt() != opened {
		t.Fatal("the travelling card restarted its entrance")
	}
	if want := (ui.Rect{X: 300, Y: 10 + 30 + CardGap, W: CardWidth, H: CardHeight}); st.target != want {
		t.Fatalf("target = %+v, want %+v", st.target, want)
	}
}

func TestPlacementClamp(t *testing.T) {
	// A pill at the window's left edge nudges the card inward.
	at := Place(ui.Rect{X: 0, Y: 40, W: 100, H: 30}, 640)
	if at.X != WindowMargin {
		t.Fatalf("left card x = %.1f, want the margin %.1f", at.X, WindowMargin)
	}
	if at.Y != 40+30+CardGap {
		t.Fatalf("card y = %.1f, want under the pill", at.Y)
	}
	// A pill at the right edge keeps the whole card on screen.
	at = Place(ui.Rect{X: 1000, Y: 0, W: 100, H: 30}, 640)
	if got, want := at.X, float32(640-CardWidth-WindowMargin); got != want {
		t.Fatalf("right card x = %.1f, want %.1f", got, want)
	}
	// A narrow window narrows the card; the type never shrinks for it.
	at = Place(ui.Rect{X: 500, Y: 0, W: 50, H: 30}, 300)
	if at.W != 300-2*WindowMargin {
		t.Fatalf("narrow card width = %.1f, want %.1f", at.W, 300-2*WindowMargin)
	}
	if at.X+at.W > 300-WindowMargin {
		t.Fatalf("narrow card runs off screen: %+v", at)
	}
	if w, h := InnerSize(CardWidth); w != 267 || h != 212 {
		t.Fatalf("inner = %.0f x %.0f, want 267 x 212", w, h)
	}
	if w, h := InnerSize(CardWidthAt(286)); w != 252 || h != 212 {
		t.Fatalf("narrow inner = %.0f x %.0f, want 252 x 212", w, h)
	}
}

// TestCardNumbersArePinned keeps the eye-tuned card honest: these numbers are
// the reviewed design, not values a refactor may drift.
func TestCardNumbersArePinned(t *testing.T) {
	if CardWidth != 285 || CardHeight != 230 {
		t.Fatalf("card = %v x %v, want the pinned 285 x 230", CardWidth, CardHeight)
	}
	if w, h := InnerSize(CardWidth); w != 267 || h != 212 {
		t.Fatalf("inner = %v x %v, want the pinned 267 x 212", w, h)
	}
	if Dwell != 700*time.Millisecond || LeaveGrace != 220*time.Millisecond {
		t.Fatalf("dwell/grace = %v/%v, want 700 ms/220 ms", Dwell, LeaveGrace)
	}
	if EnterDuration != 120*time.Millisecond || ExitDuration != 110*time.Millisecond {
		t.Fatalf("enter/exit = %v/%v, want 120 ms/110 ms", EnterDuration, ExitDuration)
	}
	if CardInScale != 0.96 {
		t.Fatalf("entrance scale = %v, want 0.96", CardInScale)
	}
	if CardGap != 6 || WindowMargin != 8 || CardZIndex != 40 {
		t.Fatalf("gap/margin/z = %v/%v/%v, want 6/8/40", CardGap, WindowMargin, CardZIndex)
	}
	if MatInset != 8 || MatHairline != 1 || SnapshotLimit != 4 {
		t.Fatalf("mat inset/hairline/limit = %v/%v/%v, want 8/1/4", MatInset, MatHairline, SnapshotLimit)
	}
	for got, want := range map[string]string{
		KeyCard: "tab-preview", KeyPage: "tab-preview-page",
		KeyPicture: "tab-preview-picture", KeyImage: "tab-preview-image",
		KeyCaption: "tab-preview-caption",
	} {
		if got != want {
			t.Errorf("key %q, want %q", got, want)
		}
	}
}
