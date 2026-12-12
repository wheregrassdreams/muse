package zlayers

import (
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ladder is the one order, bottom to top. A layer that is missing here, or
// listed out of order, is the regression this test exists to catch.
var ladder = []Layer{
	Content,
	BlockDecoration,
	BlockToolbar,
	BlockScrollEdge,
	PageScrollEdge,
	PageRail,
	PageChrome,
	Overlays,
}

// TestLadderIsOrderedAndUnique checks the ladder as data: every rung is
// above the one before it, and no two rungs share a number.
func TestLadderIsOrderedAndUnique(t *testing.T) {
	for i := 1; i < len(ladder); i++ {
		below, above := ladder[i-1], ladder[i]
		if below >= above {
			t.Fatalf("ladder is out of order: %d (%d) is not below %d (%d)",
				below, below.Stack(), above, above.Stack())
		}
		if gap := above.Stack() - below.Stack(); gap < 10 {
			t.Fatalf("ladder leaves no room between %d and %d: gap %d", below, above, gap)
		}
	}
	seen := map[int]Layer{}
	for _, l := range ladder {
		if other, ok := seen[l.Stack()]; ok {
			t.Fatalf("layers %d and %d share the number %d", other, l, l.Stack())
		}
		seen[l.Stack()] = l
	}
}

// TestOverlayProjection keeps the document's layers under the ui package's
// own overlays: the page's edge must paint above its blocks, and a menu must
// paint above the page's edge.
func TestOverlayProjection(t *testing.T) {
	for i := 1; i < len(ladder); i++ {
		below, above := ladder[i-1], ladder[i]
		if below.Overlay() >= above.Overlay() {
			t.Fatalf("overlay ladder is out of order: %d (%d) is not below %d (%d)",
				below, below.Overlay(), above, above.Overlay())
		}
	}
	seen := map[int]Layer{}
	for _, l := range ladder {
		if other, ok := seen[l.Overlay()]; ok {
			t.Fatalf("layers %d and %d share overlay number %d", other, l, l.Overlay())
		}
		seen[l.Overlay()] = l
	}
	if got := Overlays.Overlay(); got != 0 {
		t.Fatalf("Overlays = %d, want the ui package's default 0", got)
	}
	for _, l := range ladder[:len(ladder)-1] {
		if l.Overlay() >= 0 {
			t.Fatalf("document layer %d is not below the ui package's overlays: %d", l, l.Overlay())
		}
		if gap := -l.Overlay(); gap < 10 {
			t.Fatalf("overlay layer %d leaves no room above it", l)
		}
	}
}

// zBuildScene draws three overlapping boxes through Build, in ladder order
// bottom to top, and reports the colour at their centre. A page edge is
// optional, and so is a plain ui.Overlay opened after every rung, which stands
// for a menu.
func zBuildScene(t *testing.T, withEdge, withOverlay bool) color.RGBA {
	t.Helper()
	box := func(r, g, b uint8) {
		ui.Box().Style(s.Position(s.Absolute), s.Left(10), s.Top(10), s.Width(30), s.Height(30), s.Background(s.RGB(r, g, b)))
	}
	tt := ui.NewTester(func() {
		Begin()
		defer End()
		if withEdge {
			Build(PageScrollEdge, func() { box(220, 40, 40) })
		}
		Build(BlockDecoration, func() { box(40, 80, 220) })
		Build(BlockToolbar, func() { box(40, 190, 80) })
		if withOverlay {
			ui.Overlay(func() { box(220, 40, 220) })
		}
	}, 60, 60)
	tt.SetScale(1)
	tt.Frame()
	return tt.Image().RGBAAt(20, 20)
}

// TestBuildOrdersTheRungs checks the builder, not only the numbers: a rung
// built first still paints above a rung built after it when its layer says
// so, and an overlay opened after the document still paints above both.
func TestBuildOrdersTheRungs(t *testing.T) {
	if got := zBuildScene(t, false, false); got != (color.RGBA{40, 190, 80, 255}) {
		t.Fatalf("toolbar is not above the handle: %v", got)
	}
	if got := zBuildScene(t, true, false); got != (color.RGBA{220, 40, 40, 255}) {
		t.Fatalf("page edge is not above the block's chrome: %v", got)
	}
	if got := zBuildScene(t, true, true); got != (color.RGBA{220, 40, 220, 255}) {
		t.Fatalf("an overlay opened after the layer is not above the page edge: %v", got)
	}
}

// TestOpenPageClipsEveryRung: a rung built into a page is cut at the page's
// rect, rounded by its radius, while the same rung inside the page paints.
func TestOpenPageClipsEveryRung(t *testing.T) {
	canvas := color.RGBA{210, 214, 220, 255}
	page := ui.Rect{X: 40, Y: 40, W: 100, H: 100}
	tt := ui.NewTester(func() {
		// TODO(mygo 1.0): .Background(s.RGB(canvas.R, canvas.G, canvas.B)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(canvas.R, canvas.G, canvas.B)))
		Begin()
		defer End()
		OpenPage(page, 11)
		defer ClosePage()
		Build(BlockDecoration, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(10), s.Top(10), s.Width(40), s.Height(40), s.Background(s.RGB(40, 80, 220)))
		})
		Build(BlockToolbar, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(60), s.Top(60), s.Width(40), s.Height(40), s.Background(s.RGB(40, 190, 80)))
		})
	}, 200, 200)
	tt.SetScale(1)
	tt.Frame()
	img := tt.Image()
	if got := img.RGBAAt(20, 20); got != canvas {
		t.Fatalf("a rung painted above the page: %v", got)
	}
	if got := img.RGBAAt(41, 41); got != canvas {
		t.Fatalf("the page's rounded corner did not clip: %v", got)
	}
	if got := img.RGBAAt(80, 80); got != (color.RGBA{40, 190, 80, 255}) {
		t.Fatalf("a rung inside the page did not paint: %v", got)
	}
}

// TestPageChromeIsSiblingAboveThePageEdge: the page's header is its own page
// box above the box that holds the page edge and the block rungs, so a block
// rung cannot paint over page chrome.
func TestPageChromeIsSiblingAboveThePageEdge(t *testing.T) {
	canvas := color.RGBA{210, 214, 220, 255}
	page := ui.Rect{X: 40, Y: 40, W: 100, H: 100}
	tt := ui.NewTester(func() {
		// TODO(mygo 1.0): .Background(s.RGB(canvas.R, canvas.G, canvas.B)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(canvas.R, canvas.G, canvas.B)))
		Begin()
		defer End()
		OpenPage(page, 11)
		Build(PageScrollEdge, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(50), s.Top(50), s.Width(60), s.Height(60), s.Background(s.RGB(220, 40, 40)))
		})
		ClosePage()
		OpenPage(page, 11)
		defer ClosePage()
		Build(PageChrome, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(60), s.Top(60), s.Width(40), s.Height(40), s.Background(s.RGB(40, 190, 80)))
		})
	}, 200, 200)
	tt.SetScale(1)
	tt.Frame()
	img := tt.Image()
	if got := img.RGBAAt(80, 80); got != (color.RGBA{40, 190, 80, 255}) {
		t.Fatalf("page chrome is not above the page edge: %v", got)
	}
}
