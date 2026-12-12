package edgefade

import (
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	paper = s.RGB(255, 255, 255)
	ink   = s.RGB(255, 0, 0)
	bar   = s.RGB(0, 0, 200)
	// fadeInk is near-black, so a faded pixel can be compared with the
	// material on both sides instead of one channel running past it.
	fadeInk = s.RGB(20, 20, 20)
)

// rgba is an image color with ui.Color's value, for the pixel comparisons.
func rgba(c s.Color) color.RGBA { return color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A} }

// near reports whether a is c within tol per channel. A band's edge pixel
// samples half a pixel inside the gradient, so a few levels of the ink it
// fades remain: "the material" is within that, and never brighter.
func near(a color.RGBA, c s.Color, tol int) bool {
	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	return abs(int(a.R)-int(c.R)) <= tol && abs(int(a.G)-int(c.G)) <= tol &&
		abs(int(a.B)-int(c.B)) <= tol && a.A == c.A
}

func channelDiff(a, b color.RGBA) int {
	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	return abs(int(a.R)-int(b.R)) + abs(int(a.G)-int(b.G)) + abs(int(a.B)-int(b.B))
}

// TestCutFollowsTheScrollState pins the one rule every surface leans on: an
// edge fades only while there is more content in that direction.
func TestCutFollowsTheScrollState(t *testing.T) {
	for _, tc := range []struct {
		name        string
		offset, max float32
		overflow    bool
		wantStart   bool
		wantEnd     bool
	}{
		{"fits", 0, 0, false, false, false},
		{"at the start", 0, 120, true, false, true},
		{"in the middle", 40, 120, true, true, true},
		{"at the end", 120, 120, true, true, false},
		{"one pixel short of the end", 119.8, 120, true, true, false},
		{"overflowing but not measured yet", 0, 0, true, false, true},
		{"scrolled but not measured", 10, 0, true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start, end := Cut(tc.offset, tc.max, tc.overflow)
			if start != tc.wantStart || end != tc.wantEnd {
				t.Fatalf("Cut(%v, %v, %v) = %v, %v; want %v, %v",
					tc.offset, tc.max, tc.overflow, start, end, tc.wantStart, tc.wantEnd)
			}
		})
	}
}

// TestShowPaintsOnlyTheEdgesItIsGiven: no edge, no ink; an edge fades from the
// surface's own colour into the content.
func TestShowPaintsOnlyTheEdgesItIsGiven(t *testing.T) {
	shot := func(edges Edges) func(x, y int) color.RGBA {
		tester := ui.NewTester(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(paper)).Children(func() {
				Show(ui.Rect{}, Fade{Edges: edges, Reach: 20, Tint: ink})
			})
		}, 200, 100)
		return func(x, y int) color.RGBA { return tester.Image().RGBAAt(x, y) }
	}
	none := shot(Edges{})
	if got := none(10, 95); channelDiff(got, color.RGBA{255, 255, 255, 255}) > 2 {
		t.Fatalf("an edge-less fade painted %v", got)
	}
	fitted := func() color.RGBA {
		start, end := Cut(0, 0, false)
		return shot(Edges{Top: start, Bottom: end})(10, 95)
	}()
	if channelDiff(fitted, color.RGBA{255, 255, 255, 255}) > 2 {
		t.Fatalf("content that fits got a fade at its foot: %v", fitted)
	}
	bottom := shot(Edges{Bottom: true})
	if got := bottom(10, 98); got.R < 200 || got.G > 40 {
		t.Fatalf("the foot did not fade into the tint: %v", got)
	}
	if got := bottom(10, 70); got.G < 200 {
		t.Fatalf("the fade reached past its reach: %v at y=70", got)
	}
	top := shot(Edges{Top: true})
	if got := top(10, 1); got.R < 200 || got.G > 40 {
		t.Fatalf("the head did not fade into the tint: %v", got)
	}
	left := shot(Edges{Left: true})
	if got := left(1, 50); got.R < 200 || got.G > 40 {
		t.Fatalf("the left edge did not fade into the tint: %v", got)
	}
	right := shot(Edges{Right: true})
	if got := right(198, 50); got.R < 200 || got.G > 40 {
		t.Fatalf("the right edge did not fade into the tint: %v", got)
	}
}

// TestShowLeavesTheScrollbarAlone is the invariant the surfaces fixed by hand:
// a vertical fade stops at KeepOut, so the overlay bar's band keeps its colour
// where it crosses the fade and above it.
func TestShowLeavesTheScrollbarAlone(t *testing.T) {
	tester := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(paper)).Children(func() {
			// The bar the app paints: 6 DIP wide, 3 DIP inside the edge.
			ui.Box().Style(s.Position(s.Absolute), s.Right(3), s.Top(0), s.Width(6), s.Height(100), s.Background(bar))
			Show(ui.Rect{}, Fade{
				Edges: Edges{Top: true, Bottom: true}, Reach: 20, Tint: ink, KeepOut: 10,
			})
		})
	}, 200, 100)
	img := tester.Image()
	inBand := img.RGBAAt(193, 99)
	above := img.RGBAAt(193, 50)
	if channelDiff(inBand, above) > 2 {
		t.Fatalf("the bar fades under the fade: %v in the band, %v above it", inBand, above)
	}
	if channelDiff(inBand, color.RGBA{0, 0, 200, 255}) > 4 {
		t.Fatalf("the band is not the bar's own colour: %v", inBand)
	}
	// The fade still reaches the viewport, one DIP short of the band.
	if got := img.RGBAAt(188, 99); got.R < 180 || got.G > 60 {
		t.Fatalf("the fade stops short of the bar's band: %v at x=188", got)
	}
}

// dissolveShot renders a body of ten ink rows over material and applies edge
// to it, at the 200×100 viewport the probe samples.
func dissolveShot(material s.Color, edge ScrollEdge) *ui.Tester {
	tester := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(material)).Children(func() {
			body := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					for range 10 {
						ui.Box().Style(s.Height(10), s.Width(s.Fill), s.Background(fadeInk))
					}
				})
			})
			edge.Apply(body, ui.Rect{W: 200, H: 100})
		})
	}, 200, 100)
	tester.Frame()
	return tester
}

// TestDissolveShowsTheMaterialAndAddsNoLight is the bug the tint had: at the
// cut edge the band must be the material itself, not the material plus a
// surface colour, and the ink inside the band must move toward the material
// rather than toward white.
func TestDissolveShowsTheMaterialAndAddsNoLight(t *testing.T) {
	material := s.RGB(120, 140, 170)
	img := dissolveShot(material, ScrollEdge{
		Edges: Edges{Bottom: true}, Treatment: Dissolve, Reach: 20,
	}).Image()

	atEdge := img.RGBAAt(100, 99)
	if !near(atEdge, material, 6) {
		t.Fatalf("the band's foot is %v, not the material %v: a tint was painted", atEdge, material)
	}
	if atEdge.R > material.R+1 || atEdge.G > material.G+1 || atEdge.B > material.B+1 {
		t.Fatalf("the band's foot %v is brighter than the material %v", atEdge, material)
	}
	aboveBand, inBand := img.RGBAAt(100, 75), img.RGBAAt(100, 95)
	if channelDiff(aboveBand, rgba(fadeInk)) > 2 {
		t.Fatalf("the ink above the band is %v, want %v", aboveBand, fadeInk)
	}
	if channelDiff(inBand, rgba(material)) >= channelDiff(aboveBand, rgba(material)) {
		t.Fatalf("the ink in the band %v did not dissolve toward the material %v", inBand, material)
	}
	// The band may fade the ink but must never lift a channel past the
	// material: that is the light the tint added.
	if inBand.R > material.R+2 || inBand.G > material.G+2 || inBand.B > material.B+2 {
		t.Fatalf("the band's ink %v is brighter than the material %v", inBand, material)
	}
	if inBand.R < fadeInk.R || inBand.G < fadeInk.G || inBand.B < fadeInk.B {
		t.Fatalf("the band's ink %v falls darker than the ink itself", inBand)
	}
}

// TestDissolveLeavesTheBarBandOpaque: a surface whose scrollbar paints inside
// the masked subtree asks for a keep-out, and the dissolve restores that
// column at full alpha where the band would otherwise thin the thumb's end.
func TestDissolveLeavesTheBarBandOpaque(t *testing.T) {
	material := s.RGB(120, 140, 170)
	shot := func(keep float32) *ui.Tester {
		tester := ui.NewTester(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(material)).Children(func() {
				body := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
						for range 10 {
							ui.Box().Style(s.Height(10), s.Width(s.Fill), s.Background(fadeInk))
						}
					})
					ui.Box().Style(s.Position(s.Absolute), s.Right(3), s.Top(0), s.Width(6), s.Height(s.Fill), s.Background(bar))
				})
				body = ScrollEdge{
					Edges: Edges{Bottom: true}, Treatment: Dissolve, Reach: 20, KeepOut: keep,
				}.Apply(body, ui.Rect{W: 200, H: 100})
			})
		}, 200, 100)
		tester.Frame()
		return tester
	}
	withKeep := shot(12).Image()
	if got := withKeep.RGBAAt(194, 99); channelDiff(got, rgba(bar)) > 4 {
		t.Fatalf("the bar's foot is %v in the band, want its own colour %v", got, bar)
	}
	if got := withKeep.RGBAAt(100, 99); !near(got, material, 6) {
		t.Fatalf("the keep-out dimmed the content beside it: %v at the foot", got)
	}
	without := shot(0).Image()
	if got := without.RGBAAt(194, 99); channelDiff(got, rgba(bar)) < 40 {
		t.Fatalf("without a keep-out the bar should dissolve at the foot, got %v", got)
	}
}

// TestDissolveLeavesOtherTreatmentsAndSettledEdgesAlone: blur paints only a
// cut top edge, shadow is not built, and content that fits keeps its pixels.
func TestDissolveLeavesOtherTreatmentsAndSettledEdgesAlone(t *testing.T) {
	material := s.RGB(120, 140, 170)
	inkAt := func(edge ScrollEdge) color.RGBA {
		return dissolveShot(material, edge).Image().RGBAAt(100, 99)
	}
	for _, tc := range []struct {
		name string
		edge ScrollEdge
	}{
		{"blur", ScrollEdge{Edges: Edges{Bottom: true}, Treatment: Blur, Reach: 20}},
		{"shadow", ScrollEdge{Edges: Edges{Bottom: true}, Treatment: Shadow, Reach: 20}},
		{"no edge", ScrollEdge{Treatment: Dissolve, Reach: 20}},
		{"unmeasured", ScrollEdge{Edges: Edges{Bottom: true}, Treatment: Dissolve, Reach: 20, KeepOut: 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "unmeasured" {
				// A zero box has nothing to resolve the band against.
				tester := ui.NewTester(func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(fadeInk)).Children(func() {
						body := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(fadeInk))
						body = tc.edge.Apply(body, ui.Rect{})
					})
				}, 200, 100)
				tester.Frame()
				if got := tester.Image().RGBAAt(100, 99); channelDiff(got, rgba(fadeInk)) > 2 {
					t.Fatalf("an unmeasured viewport was masked: %v", got)
				}
				return
			}
			if got := inkAt(tc.edge); channelDiff(got, rgba(fadeInk)) > 2 {
				t.Fatalf("%s painted %v, want the untouched ink %v", tc.name, got, fadeInk)
			}
		})
	}
}

// TestBlurPaintsTheTopBandOnly: the Blur treatment is a strip over the top of
// the element, not a layer over it. A paper gap under a dark rule darkens as
// the ink spreads, while the rest of the element and any other edge keep
// their own pixels.
func TestBlurPaintsTheTopBandOnly(t *testing.T) {
	shot := func(edge ScrollEdge) *ui.Tester {
		tester := ui.NewTester(func() {
			body := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(paper)).Children(func() {
				ui.Box().Style(s.Height(4), s.Width(s.Fill), s.Background(fadeInk))
			})
			edge.Apply(body, ui.Rect{W: 200, H: 200})
		}, 200, 200)
		tester.Frame()
		return tester
	}
	top := ScrollEdge{Edges: Edges{Top: true}, Treatment: Blur, Reach: 20, Header: 20, ScrollY: 300}
	settled := top
	settled.ScrollY = 0
	on, off := shot(top).Image(), shot(settled).Image()
	gapOn, gapOff := on.RGBAAt(100, 10), off.RGBAAt(100, 10)
	if int(gapOn.R) > int(gapOff.R)-8 {
		t.Fatalf("the rule's ink did not spread into the paper under it: %v against %v", gapOn, gapOff)
	}
	if got, want := on.RGBAAt(100, 100), off.RGBAAt(100, 100); got != want {
		t.Fatalf("the blur reached past its band: %v against %v", got, want)
	}
	// The same band on a bottom edge paints nothing: the treatment trims the
	// top of the element and leaves the rest to the surface.
	bottom := top
	bottom.Edges = Edges{Bottom: true}
	if got, want := shot(bottom).Image().RGBAAt(100, 10), gapOff; got != want {
		t.Fatalf("a bottom edge was blurred: %v against %v", got, want)
	}
}

// TestDissolveMasksTheTopAndBothEdges: the same rule from the other side,
// where a strip has been scrolled past its start.
func TestDissolveMasksTheTopAndBothEdges(t *testing.T) {
	material := s.RGB(120, 140, 170)
	img := dissolveShot(material, ScrollEdge{
		Edges: Edges{Top: true, Bottom: true}, Treatment: Dissolve, Reach: 10,
	}).Image()
	if got := img.RGBAAt(100, 0); !near(got, material, 8) {
		t.Fatalf("the head is %v, not the material %v", got, material)
	}
	if got := img.RGBAAt(100, 50); channelDiff(got, rgba(fadeInk)) > 2 {
		t.Fatalf("the middle of the content was masked: %v", got)
	}
}

// TestDissolveMasksTheSides: a strip that scrolls sideways dissolves on the
// side it continues to, and leaves the other.
func TestDissolveMasksTheSides(t *testing.T) {
	material := s.RGB(120, 140, 170)
	tester := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(material)).Children(func() {
			body := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(fadeInk))
			body = ScrollEdge{
				Edges: Edges{Left: true, Right: true}, Treatment: Dissolve, Reach: 20,
			}.Apply(body, ui.Rect{W: 200, H: 100})
		})
	}, 200, 100)
	tester.Frame()
	img := tester.Image()
	if got := img.RGBAAt(0, 50); !near(got, material, 6) {
		t.Fatalf("the left edge is %v, not the material %v", got, material)
	}
	if got := img.RGBAAt(199, 50); !near(got, material, 6) {
		t.Fatalf("the right edge is %v, not the material %v", got, material)
	}
	if got := img.RGBAAt(100, 50); channelDiff(got, rgba(fadeInk)) > 2 {
		t.Fatalf("the middle of the strip was masked: %v", got)
	}
}
