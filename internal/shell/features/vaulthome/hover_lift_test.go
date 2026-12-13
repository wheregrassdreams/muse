package vaulthome

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The hover-lift bench: the same steady page with the pointer parked over a
// card and parked away from the grid. It exists because a card's hover lift
// (the AnimatePose raise) makes every animated frame re-paint the card's
// whole text, and a scroll slides cards under a still pointer nearly every
// frame — the lift must stay gated off while the page moves
// (GridState.Scrolling), or a scroll over the grid judders. The gate is what
// keeps hover-scroll near no-hover here; if this bench drifts apart again,
// look there first, then at any new transform a card gains.
//
// The scenes:
//   - no-hover: the pointer in the header, the page scrolling. The floor.
//   - hover-scroll: the pointer over a card, the page scrolling — the gate's
//     reason to exist.
//   - hover-static: the pointer newly over a card, frames running before the
//     clock lets the raise finish — the cost of the lift's animated frames.
//   - hover-settled: the pointer resting on a card, the raise finished — the
//     steady cost of a posed card while any frame renders at all.
func BenchmarkHomeScrollHover(b *testing.B) {
	for _, scene := range []string{"no-hover", "hover-scroll", "hover-static", "hover-settled"} {
		b.Run(scene, func(b *testing.B) {
			singleCore(b)
			p := newPerfPage(perfSmallW, perfSmallH, perfCardCount)
			p.settle()
			if scene != "no-hover" {
				// Park the pointer over the first visible card's middle.
				rect, ok := p.tester.Find("Note 1")
				if !ok {
					b.Fatalf("card not found; texts=%v", p.tester.Texts()[:min(8, len(p.tester.Texts()))])
				}
				p.tester.MoveTo(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
				p.frame()
				if scene == "hover-settled" {
					// Let the raise finish on the clock, so the scene is the
					// steady posed card, not its animation.
					p.tester.Advance(500 * time.Millisecond)
					p.frame()
				}
			}
			b.ResetTimer()
			var runs []sample
			switch scene {
			case "no-hover", "hover-scroll":
				runs = p.scrollFrames(b.N)
			default:
				for i := 0; i < b.N; i++ {
					runs = append(runs, p.frame())
				}
			}
			b.StopTimer()
			reportFrameStats(b, runs)
		})
	}
}

// TestTheCardsKeepTheirRestPoseWhileThePageScrolls pins the gate's contract:
// a page whose scroll moves reports Scrolling for the quiet tail of a glide
// and stands still after it, and the first frame is not a scroll.
func TestTheCardsKeepTheirRestPoseWhileThePageScrolls(t *testing.T) {
	state := &GridState{}
	scroll := ui.NewScrollState()
	// 1.0's ScrollState only moves through a bound container, so drive one
	// here: ScrollTo queues an offset that the next frame applies.
	tt := ui.NewTester(func() {
		ui.ScrollView().TrackScroll(scroll).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(2000))
		})
	}, 200, 200)
	tt.Frame()
	now := time.Now()

	if state.Scrolling(scroll, now) {
		t.Fatal("the first frame counted as a scroll")
	}
	if state.Scrolling(scroll, now.Add(50*time.Millisecond)) {
		t.Fatal("a page that never moved counted as scrolling")
	}
	// One wheel step: scrolling now, and still inside the quiet tail later.
	scroll.ScrollTo(0, 26)
	tt.Frame()
	if !state.Scrolling(scroll, now.Add(100*time.Millisecond)) {
		t.Fatal("a wheel step did not count as scrolling")
	}
	if !state.Scrolling(scroll, now.Add(150*time.Millisecond)) {
		t.Fatal("the page stood still before the quiet tail was over")
	}
	if state.Scrolling(scroll, now.Add(150*time.Millisecond+gridScrollQuiet+time.Millisecond)) {
		t.Fatal("the quiet tail never ended")
	}
	// And the tail restarts from a later step, not from the first one.
	scroll.ScrollTo(0, 52)
	tt.Frame()
	at := now.Add(300 * time.Millisecond)
	if !state.Scrolling(scroll, at) {
		t.Fatal("a second wheel step did not count as scrolling")
	}
	if !state.Scrolling(scroll, at.Add(gridScrollQuiet-time.Millisecond)) {
		t.Fatal("the quiet tail did not cover a glide's step")
	}
	if state.Scrolling(scroll, at.Add(gridScrollQuiet+time.Millisecond)) {
		t.Fatal("the tail ran past the second step's quiet")
	}
}
