package tabs

import (
	"image"
	"image/color"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
	"muse/theme"
)

// closeTarget renders a single active tab and returns its pill and the
// enlarged close target.
func closeTarget(t *testing.T, title string, actions *[]Action) (*ui.Tester, ui.Rect, ui.Rect) {
	t.Helper()
	tab := Tab{ID: "alpha", Title: title, Active: true}
	tester := newTester(ViewModel{Mode: Card, Tabs: []Tab{tab}}, actions, 900, 72, false)
	tester.Frame()
	pill, ok := tester.Find(title)
	if !ok {
		t.Fatalf("the pill %q is not on screen", title)
	}
	close, ok := tester.Find(closeLabel(title))
	if !ok {
		t.Fatalf("the close target of %q is not on screen", title)
	}
	return tester, pill, close
}

// closeSlot is the tabClose square the pill's row still reserves, centered in
// the enlarged target.
func closeSlot(close ui.Rect) ui.Rect {
	return ui.Rect{
		X: close.X + (close.W-tabClose)/2,
		Y: close.Y + (close.H-tabClose)/2,
		W: tabClose, H: tabClose,
	}
}

// TestTheCloseTargetReachesBeyondTheOldSlot proves the pointer target grew
// past the 12-DIP slot while staying inside the pill: points beside and above
// the old slot, which the old button could not reach, still close the tab.
func TestTheCloseTargetReachesBeyondTheOldSlot(t *testing.T) {
	const title = "Alpha"
	var actions []Action
	tester, pill, close := closeTarget(t, title, &actions)
	slot := closeSlot(close)

	if close.W < 20 || close.H < 20 {
		t.Fatalf("the close target is %vx%v, want at least 20x20", close.W, close.H)
	}
	if close.W <= tabClose || close.H <= tabClose {
		t.Fatalf("the close target %vx%v is no larger than the %v-DIP slot", close.W, close.H, tabClose)
	}
	// The target sits inside the pill and is centered on the slot the row
	// still lays out for it.
	if close.X < pill.X || close.X+close.W > pill.X+pill.W ||
		close.Y < pill.Y || close.Y+close.H > pill.Y+pill.H {
		t.Fatalf("the close target %+v is outside the pill %+v", close, pill)
	}
	if want := pill.X + pill.W - tabPadX - tabClose; slot.X != want {
		t.Fatalf("the close slot starts at %.2f, want %.2f from the pill's trailing padding", slot.X, want)
	}

	// Points outside the old 12x12 box, still inside the enlarged target and
	// the pill: 4 DIP to its left (over the gap before the title's end) and 4
	// DIP above it. The old button could reach neither.
	probes := [][2]float32{
		{slot.X - 4, slot.Y + slot.H/2},
		{slot.X + slot.W/2, slot.Y - 4},
	}
	for _, p := range probes {
		if slot.Contains(p[0], p[1]) {
			continue
		}
		if !close.Contains(p[0], p[1]) || !pill.Contains(p[0], p[1]) {
			t.Fatalf("the probe %v is outside the target %+v or the pill %+v", p, close, pill)
		}
		actions = nil
		tester.ClickAt(p[0], p[1])
		if want := []Action{{Kind: Close, TabID: "alpha"}}; !reflect.DeepEqual(actions, want) {
			t.Fatalf("clicking the enlarged target at %v gave %+v, want %+v", p, actions, want)
		}
	}
}

// TestHoveringTheClosePaintsNoBackground samples the old slot inside the
// enlarged target: hovered, it is the pill's own fill, pixel for pixel what it
// was at rest. The old button painted SurfaceHover over the whole slot.
func TestHoveringTheClosePaintsNoBackground(t *testing.T) {
	const title = "Alpha"
	tester, _, close := closeTarget(t, title, nil)
	slot := closeSlot(close)

	// Points inside the old slot, off both diagonals of the ×.
	points := [][2]float32{
		{slot.X + slot.W/2, slot.Y + 2},
		{slot.X + 2, slot.Y + slot.H/2},
		{slot.X + slot.W - 3, slot.Y + slot.H/2},
	}
	img := tester.Image()
	// The pill's paper inside the target but off the ink: the right padding.
	fill := img.RGBAAt(int(close.X+1), int(close.Y+close.H/2))
	sample := func() []color.RGBA {
		img := tester.Image()
		out := make([]color.RGBA, len(points))
		for i, p := range points {
			out[i] = img.RGBAAt(int(p[0]), int(p[1]))
		}
		return out
	}
	rest := sample()
	for i, got := range rest {
		if pixelDistance(got, fill) > 12 {
			t.Fatalf("the resting close slot at %v is %v, not the pill's fill %v", points[i], got, fill)
		}
	}

	tester.Move(close.X+close.W/2, close.Y+close.H/2)
	tester.Frame()
	tester.Advance(2 * tabCloseExtend)
	tester.Frame()
	hovered := sample()
	for i := range points {
		if hovered[i] != rest[i] {
			t.Fatalf("hovering the close filled %v at %v: %v, was %v", points[i], points[i], hovered[i], rest[i])
		}
		if pixelDistance(hovered[i], fill) > 12 {
			t.Fatalf("the hovered close slot at %v is %v, not the pill's fill %v", points[i], hovered[i], fill)
		}
	}
}

// closeInkBox reports the ink's bounding box inside r, in DIP, sampled against
// the pill's fill just inside r's edge. It reads what the × really paints.
func closeInkBox(tester *ui.Tester, r ui.Rect, scale float32) (w, h float32) {
	img := tester.Image()
	bg := img.RGBAAt(int(r.X*scale)+1, int((r.Y+r.H/2)*scale))
	x0, y0 := int(r.X*scale), int(r.Y*scale)
	x1, y1 := int((r.X+r.W)*scale), int((r.Y+r.H)*scale)
	minX, minY, maxX, maxY := x1, y1, x0-1, y0-1
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if pixelDistance(img.RGBAAt(x, y), bg) <= 30 {
				continue
			}
			minX, minY = min(minX, x), min(minY, y)
			maxX, maxY = max(maxX, x), max(maxY, y)
		}
	}
	if maxX < minX || maxY < minY {
		return 0, 0
	}
	return float32(maxX-minX+1) / scale, float32(maxY-minY+1) / scale
}

// inkRuns returns the lengths, in device pixels, of the inked runs along the
// row at y within x0..x1.
func inkRuns(img *image.RGBA, x0, x1, y int, bg color.RGBA) []int {
	var runs []int
	run := 0
	for x := x0; x < x1; x++ {
		if pixelDistance(img.RGBAAt(x, y), bg) > 60 {
			run++
			continue
		}
		if run > 0 {
			runs = append(runs, run)
			run = 0
		}
	}
	if run > 0 {
		runs = append(runs, run)
	}
	return runs
}

// TestTheCloseArmsExtendWithoutThickening is the hover affordance: over the ×
// its arms lengthen while the stroke keeps its weight, and away from it the
// arms shorten back. The pill stays exactly where it was throughout.
func TestTheCloseArmsExtendWithoutThickening(t *testing.T) {
	const (
		title = "Alpha"
		scale = float32(4)
	)
	tab := Tab{ID: "alpha", Title: title, Active: true}
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Fill().Background(theme.Paper(c.Theme().Dark)).Children(func() {
			Render(c, ViewModel{Mode: Card, Tabs: []Tab{tab}}, func(Action) {})
		})
	}, 900, 72, ui.TesterOptions{})
	tester.SetScale(scale)
	tester.Frame()
	pill, ok := tester.Find(title)
	if !ok {
		t.Fatal("the pill is not on screen")
	}
	close, ok := tester.Find(closeLabel(title))
	if !ok {
		t.Fatal("the close target is not on screen")
	}
	center := func(r ui.Rect) (float32, float32) { return r.X + r.W/2, r.Y + r.H/2 }
	// strokeRun measures the left and right arm's horizontal cross-section at
	// 1.5 DIP below the centre: both arms run there at every arm length.
	strokeRun := func() []int {
		img := tester.Image()
		cx, cy := center(close)
		y := int((cy + 1.5) * scale)
		bg := img.RGBAAt(int(close.X*scale)+1, int(cy*scale))
		x0 := int((cx - 8) * scale)
		x1 := int((cx + 8) * scale)
		return inkRuns(img, x0, x1, y, bg)
	}

	restW, restH := closeInkBox(tester, close, scale)
	restRuns := strokeRun()

	// A pill hover away from the × is not the ×'s hover: the arms stay short.
	tester.Move(pill.X+pill.W/2, pill.Y+pill.H/2)
	tester.Frame()
	tester.Advance(2 * tabCloseExtend)
	tester.Frame()
	if w, h := closeInkBox(tester, close, scale); abs32(w-restW) > 1 || abs32(h-restH) > 1 {
		t.Fatalf("a pill hover away from the × extended it: %.2fDIPx%.2fDIP, rest %.2fDIPx%.2fDIP", w, h, restW, restH)
	}

	// Over the × itself the arms lengthen.
	tester.Move(close.X+close.W/2, close.Y+close.H/2)
	tester.Frame()
	tester.Advance(2 * tabCloseExtend)
	tester.Frame()
	hoverW, hoverH := closeInkBox(tester, close, scale)
	hoverRuns := strokeRun()
	if hoverW <= restW+2 || hoverH <= restH+2 {
		t.Fatalf("the hovered × draws %.2fDIPx%.2fDIP, rest %.2fDIPx%.2fDIP: the arms did not extend", hoverW, hoverH, restW, restH)
	}

	// Same pen, longer arms: the horizontal cross-section of each diagonal is
	// the stroke weight over sin(45), so it must not change with the length.
	if len(restRuns) != 2 || len(hoverRuns) != 2 {
		t.Fatalf("the × draws %d and %d stroke runs at rest and hover, want 2 and 2", len(restRuns), len(hoverRuns))
	}
	for i := range restRuns {
		if d := restRuns[i] - hoverRuns[i]; d < -1 || d > 1 {
			t.Fatalf("the × stroke is %d device px at rest and %d at hover (arm %v/%v DIP): its weight changed",
				restRuns[i], hoverRuns[i], tabCloseRest, tabCloseHover)
		}
	}
	t.Logf("× at scale %v: rest %.2fDIPx%.2fDIP runs %v, hover %.2fDIPx%.2fDIP runs %v",
		scale, restW, restH, restRuns, hoverW, hoverH, hoverRuns)

	// Leaving the × shrinks the arms back and moves nothing.
	tester.Move(2, 2)
	tester.Frame()
	tester.Advance(2 * tabCloseExtend)
	tester.Frame()
	if w, h := closeInkBox(tester, close, scale); abs32(w-restW) > 1 || abs32(h-restH) > 1 {
		t.Fatalf("the × arms stayed extended after the hover: %.2fDIPx%.2fDIP, rest %.2fDIPx%.2fDIP", w, h, restW, restH)
	}
	if got, _ := tester.Find(title); got != pill {
		t.Fatalf("the hover animation moved the pill: %+v, was %+v", got, pill)
	}
	if got, _ := tester.Find(closeLabel(title)); got != close {
		t.Fatalf("the hover animation moved the close target: %+v, was %+v", got, close)
	}
}

// TestTheCloseTargetKeepsThePillsLayout proves the widened, enlarged button
// does not consume any width: the row still reserves exactly tabClose, and the
// pill and its neighbour keep the sizes the allocator gave them.
func TestTheCloseTargetKeepsThePillsLayout(t *testing.T) {
	const title = "A document with a title long enough to size the pill"
	model := ViewModel{Mode: Card, Tabs: []Tab{
		{ID: "alpha", Title: title, Active: true},
		{ID: "beta", Title: "Beta"},
	}}
	var widths []float32
	tester := ui.NewTesterWith(func(c *ui.Context) {
		widths = allocateTabs(c, model.Tabs)
		ui.Column(c).Fill().Background(theme.Paper(c.Theme().Dark)).Children(func() {
			Render(c, model, func(Action) {})
		})
	}, 900, 72, ui.TesterOptions{})
	tester.Frame()

	pill, ok := tester.Find(title)
	if !ok {
		t.Fatal("the pill is not on screen")
	}
	if want := widths[0]; pill.W != want {
		t.Fatalf("the pill is %.2f wide, the allocator gave %.2f: the larger target changed the width", pill.W, want)
	}
	close, ok := tester.Find(closeLabel(title))
	if !ok {
		t.Fatal("the close target is not on screen")
	}
	// The target is centered on the slot, which still starts tabClose + tabPadX
	// in from the pill's trailing edge.
	if got, want := close.X+close.W/2, pill.X+pill.W-tabPadX-tabClose/2; got != want {
		t.Fatalf("the close target centres at %.2f, the reserved slot at %.2f", got, want)
	}
	// It never reaches over the title: the title ends a gap before the slot.
	if titleRight := pill.X + pill.W - tabPadX - tabClose - tabInnerGap; close.X < titleRight {
		t.Fatalf("the close target starts at %.2f, over the title that ends at %.2f", close.X, titleRight)
	}
	beta, ok := tester.Find("Beta")
	if !ok {
		t.Fatal("the neighbour is not on screen")
	}
	if want := pill.X + pill.W + tabGap; beta.X != want {
		t.Fatalf("the neighbour starts at %.2f, want %.2f: the pill's slot moved the layout", beta.X, want)
	}
}
