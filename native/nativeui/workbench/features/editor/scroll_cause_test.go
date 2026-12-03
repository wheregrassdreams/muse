package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestScrollCausePriority pins the frame's order: the reader outranks a
// reveal, and a reveal outranks the anchor's compensation. A cause may only
// claim the frame when nothing more important already has.
func TestScrollCausePriority(t *testing.T) {
	e := &Editor{frame: 1}
	e.beginScrollFrame()

	if !e.claimScrollCause(scrollCompensate) {
		t.Fatal("the anchor could not claim an empty frame")
	}
	if !e.claimScrollCause(scrollReveal) {
		t.Fatal("a reveal could not outrank the anchor's compensation")
	}
	if e.claimScrollCause(scrollCompensate) {
		t.Fatal("the anchor ran after a reveal had claimed the frame")
	}
	if !e.claimScrollCause(scrollReader) {
		t.Fatal("the reader could not outrank a reveal")
	}
	if e.claimScrollCause(scrollReveal) {
		t.Fatal("a reveal ran after the reader had claimed the frame")
	}
	if e.claimScrollCause(scrollCompensate) {
		t.Fatal("the anchor ran after the reader had claimed the frame")
	}
}

// TestScrollCauseReaderClaimCrossesTheInputGap: input arrives between frames,
// so a reader claim is made for the frame that is about to be built and must
// survive beginScrollFrame. The frame after it starts clean, so the claim can
// never suppress a later reveal.
func TestScrollCauseReaderClaimCrossesTheInputGap(t *testing.T) {
	e := &Editor{frame: 5}
	e.claimReaderScroll()

	e.frame = 6
	e.beginScrollFrame()
	if got := e.scrollCauseNow(); got != scrollReader {
		t.Fatalf("the coming frame's cause = %d, want scrollReader", got)
	}
	if e.claimScrollCause(scrollReveal) {
		t.Fatal("a reveal claimed the reader's frame")
	}

	e.frame = 7
	e.beginScrollFrame()
	if got := e.scrollCauseNow(); got != scrollNone {
		t.Fatalf("the next frame inherited the stale cause %d", got)
	}
	if !e.claimScrollCause(scrollReveal) {
		t.Fatal("a stale reader claim suppressed the next frame's reveal")
	}
}

// TestScrollCompensationSurvivesReveal: the anchor applies its correction
// first, the reveal then writes an absolute position, and the correction is
// added back on top exactly once.
func TestScrollCompensationSurvivesReveal(t *testing.T) {
	e := &Editor{frame: 1}
	e.beginScrollFrame()

	const correction = float32(37)
	e.scroll.Y = 200 // where the anchor left the view
	if !e.claimScrollCompensation(correction) {
		t.Fatal("the anchor could not claim the frame")
	}
	if !e.claimScrollCause(scrollReveal) {
		t.Fatal("the reveal could not outrank the anchor's compensation")
	}

	const reveal = float32(150)
	if got, want := e.revealTarget(reveal), reveal+correction; got != want {
		t.Fatalf("revealed to %.1f, want %.1f (the reveal's target plus the anchor's correction)", got, want)
	}
	if got := e.takeScrollCompensation(); got != 0 {
		t.Fatalf("the correction was applied twice: %.1f left over", got)
	}
}

// TestScrollInputClaimsTheComingFrame: a wheel can be left to the scroll
// container, which moves the view after this hook returns false. The input
// path therefore claims the reader even when scroll.Y did not move here, for
// the frame that the event is about to build.
func TestScrollInputClaimsTheComingFrame(t *testing.T) {
	e := &Editor{frame: 3}
	e.scrollInput(ui.InputEvent{Kind: ui.InputScroll, DY: 12})

	if got := e.scrollCauseNow(); got != scrollReader {
		t.Fatalf("cause after a wheel = %d, want scrollReader", got)
	}
	e.frame = 4
	e.beginScrollFrame()
	if got := e.scrollCauseNow(); got != scrollReader {
		t.Fatalf("the coming frame's cause = %d, want scrollReader", got)
	}
	if e.claimScrollCause(scrollReveal) {
		t.Fatal("the reveal overruled the wheel's frame")
	}
}

// TestScrollCompensationClampsAtTheTop: a correction that would put the view
// above the document's start stops at zero, as the anchor's own write does.
func TestScrollCompensationClampsAtTheTop(t *testing.T) {
	e := &Editor{frame: 1}
	e.beginScrollFrame()
	if !e.claimScrollCompensation(-50) {
		t.Fatal("the anchor could not claim the frame")
	}
	if got := e.revealTarget(10); got != 0 {
		t.Fatalf("revealed to %.1f, want 0 above the document's start", got)
	}
}
