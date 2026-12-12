package sidebar

import (
	"image"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/testutil/scrollcheck"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

const (
	// acceptanceW is the reference panel width: rows end at 274, the bar's
	// 6 DIP thumb sits at 271..277 in the panel's margin, and the count is
	// left at 254.
	acceptanceW = 280
	acceptanceH = 560
)

// TestSidebarRowsKeepTheirWidthInEveryState: the bar is a paint overlay, so
// the row's box is 274 DIP at every moment — fit, overflow, bar up, bar
// hidden — and the first frame is no different.
func TestSidebarRowsKeepTheirWidthInEveryState(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	fit := func(scroll *ui.ScrollState, indicator *scrollbar.Indicator) ViewModel {
		return ViewModel{
			Collections: []Collection{
				{ID: "inbox", Label: "Inbox", Count: 12},
				{ID: "all", Label: "All notes", Count: 34},
			},
			Tree: []TreeRow{
				{Path: "note-0.md", Title: "Note 0"},
				{Path: "note-1.md", Title: "Note 1"},
			},
			Scroll: scroll, ScrollIndicator: indicator, ScrollBar: &BarDrag{},
		}
	}
	for _, tc := range []struct {
		name     string
		overflow bool
	}{
		{name: "fits"},
		{name: "overflowing", overflow: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scroll, indicator := &ui.ScrollState{}, &scrollbar.Indicator{}
			model := fit(scroll, indicator)
			if tc.overflow {
				model = overflowSidebar(scroll, indicator)
			}
			builds := 0
			tt := ui.NewTesterWith(func() {
				builds++
				Render(model, nil)
			}, acceptanceW, acceptanceH, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			if builds != 1 {
				t.Fatalf("the first frame took %d builds", builds)
			}
			if got := rowRight(t, tt, "Inbox"); got != acceptanceW-sidebarTrailingPad() {
				t.Fatalf("first frame row ends at %.1f, want %.1f", got, float32(acceptanceW-sidebarTrailingPad()))
			}
			// Hover is not a scroll: no bar, and no width change.
			hoverRow(t, tt, "Inbox")
			if got := rowRight(t, tt, "Inbox"); got != acceptanceW-sidebarTrailingPad() {
				t.Fatalf("hovered row ends at %.1f", got)
			}
			// One wheel move: the bar is up, the row is the same width.
			tt.Scroll(acceptanceW/2, 200, 0, 48)
			tt.Frame()
			if got := rowRight(t, tt, "Inbox"); got != acceptanceW-sidebarTrailingPad() {
				t.Fatalf("row ends at %.1f while the bar is up", got)
			}
			// The indicator's window closes: the row does not move.
			tt.Advance(scrollbar.VisibleFor + 200*time.Millisecond)
			tt.Frame()
			if got := rowRight(t, tt, "Inbox"); got != acceptanceW-sidebarTrailingPad() {
				t.Fatalf("row ends at %.1f after decay", got)
			}
			if tc.overflow != (scroll.MaxY > 0.5) {
				t.Fatalf("overflow=%v, MaxY=%v", tc.overflow, scroll.MaxY)
			}
		})
	}
}

// TestSidebarBarIsAThumbInThePanelMargin measures the 2x pixels: the wash
// stops at 268 (the track's inner edge), the thumb is the theme's 6 DIP
// between 271 and 277, the count ends left of the thumb, and the panel edge
// is 280. Every row's box still ends at 274.
func TestSidebarBarIsAThumbInThePanelMargin(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll, indicator := &ui.ScrollState{}, &scrollbar.Indicator{}
	model := overflowSidebar(scroll, indicator)
	tt := ui.NewTesterWith(func() { Render(model, nil) },
		acceptanceW, acceptanceH, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.SetScale(2)
	tt.Frame()
	// A counted row a few rows down stays in view when the list scrolls a
	// little, unlike Inbox at the very top.
	const counted = "Collection 5"
	hoverRow(t, tt, counted)
	if got := rowRight(t, tt, counted); got != acceptanceW-sidebarTrailingPad() {
		t.Fatalf("row ends at %.1f, want 274", got)
	}

	// Hovered, at rest: the wash is the rightmost ink in the row, and it
	// stops at the track's inner edge (268 DIP = 536 px).
	img := tt.Image()
	washRight := lastWashPixel(t, img, rowCenterY(t, tt, counted))
	if want := int((acceptanceW - sidebarTrailingPad() - 6) * 2); washRight != want-1 {
		t.Fatalf("wash ends at pixel %d (%.1f DIP), want %d (%.1f DIP)",
			washRight, float32(washRight+1)/2, want-1, float32(want)/2)
	}
	// The wash ends at 268; the row's box is six DIP further right, which
	// is the same 274 the element tree reports in every other state.
	if got := float32(washRight+1+6*2) / 2; got != acceptanceW-sidebarTrailingPad() {
		t.Fatalf("wash plus the paint inset puts the row at %.1f, want 274", got)
	}
	countRight := countInkRight(t, img, rowCenterY(t, tt, counted))
	if want := 268 * 2; countRight >= want {
		t.Fatalf("count ink ends at pixel %d, not clear of the track at %d", countRight, want)
	}
	// The air the number keeps is measured from the wash's edge, not the row's:
	// the wash stops six DIP short so a thumb never sits on a lit row, and the
	// gap the row was tuned to has to survive that inset.
	if gap := washRight - countRight; gap < 26 || gap > 32 {
		t.Fatalf("the count keeps %d px (%.1f DIP) from the wash's edge, want 14 DIP", gap, float32(gap)/2)
	}

	// Scrolling: the only ink past the wash is the thumb, 271..277 DIP.
	tt.Scroll(acceptanceW/2, 200, 0, 48)
	tt.Frame()
	img = tt.Image()
	x0, x1 := thumbSpanInMargin(t, img)
	if x0 != 271*2 {
		t.Fatalf("thumb starts at pixel %d (%.1f DIP), want %d (271 DIP)", x0, float32(x0)/2, 271*2)
	}
	if wid := x1 - x0 + 1; wid != 6*2 {
		t.Fatalf("thumb is %d px (%.1f DIP) wide, want 12 px (6 DIP)", wid, float32(wid)/2)
	}
	if last := x1; last >= acceptanceW*2 {
		t.Fatalf("thumb ends at pixel %d, outside the panel edge %d", last, acceptanceW*2)
	}
	if count := countInkRight(t, img, rowCenterY(t, tt, counted)); count >= x0 {
		t.Fatalf("count ink ends at pixel %d, under the thumb starting at %d", count, x0)
	}

	// Decay: the thumb is gone; the wash and count have not moved.
	tt.Advance(scrollbar.VisibleFor + 200*time.Millisecond)
	tt.Frame()
	img = tt.Image()
	if x0, _ := thumbSpanInMargin(t, img); x0 >= 0 {
		t.Fatalf("a thumb remained after its window at pixel %d", x0)
	}
	// Put the pointer back on the counted row: the list scrolled under the
	// old point, so it now hovers a different row.
	hoverRow(t, tt, counted)
	img = tt.Image()
	if got := lastWashPixel(t, img, rowCenterY(t, tt, counted)); got != washRight {
		t.Fatalf("wash moved from %d to %d after the bar faded", washRight, got)
	}
	if got := countInkRight(t, img, rowCenterY(t, tt, counted)); got != countRight {
		t.Fatalf("count moved from %d to %d after the bar faded", countRight, got)
	}
}

// TestSidebarBarDoesNotChangeTheText: at one offset, the pixels left of the
// bar are identical with the bar up and after it fades, so a title that
// ellipsised at rest ellipsises at the same character.
func TestSidebarBarDoesNotChangeTheText(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll, indicator := &ui.ScrollState{}, &scrollbar.Indicator{}
	model := overflowSidebar(scroll, indicator)
	model.Collections[0].Label = "A collection title long enough to be trimmed at the row's end"
	tt := ui.NewTesterWith(func() { Render(model, nil) },
		acceptanceW, acceptanceH, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.SetScale(2)
	tt.Frame()
	tt.Scroll(acceptanceW/2, 200, 0, 48)
	tt.Frame()
	during := scrollcheck.Grab(tt)
	tt.Advance(scrollbar.VisibleFor + 200*time.Millisecond)
	tt.Frame()
	after := scrollcheck.Grab(tt)

	// Everything left of the track's inner edge (268 DIP) is content.
	body := image.Rect(0, 0, 268*2, acceptanceH*2)
	if n := scrollcheck.Diff(during, after, body); n != 0 {
		t.Fatalf("%d content pixels moved when the bar faded", n)
	}
}

// TestSidebarBarOnlyWhileScrolling pins the indicator's window: no bar on
// hover, one while the wheel moves the list, none after the window.
func TestSidebarBarOnlyWhileScrolling(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll, indicator := &ui.ScrollState{}, &scrollbar.Indicator{}
	model := overflowSidebar(scroll, indicator)
	tt := ui.NewTester(func() { Render(model, nil) }, acceptanceW, acceptanceH)
	strip := image.Rect(271, 80, 277, 360)
	scrollcheck.Probe(t, tt, ui.Point{X: acceptanceW / 2, Y: 200}, strip, func() bool {
		return scroll.Y > 0
	})
}

// TestSidebarBarTakesAPressInTheMargin: the thumb sits outside the scroll
// container's box, in the panel margin, and still drags the list.
func TestSidebarBarTakesAPressInTheMargin(t *testing.T) {
	const w, h = acceptanceW, acceptanceH
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll, indicator := &ui.ScrollState{}, &scrollbar.Indicator{}
	model := overflowSidebar(scroll, indicator)
	tt := ui.NewTesterWith(func() { Render(model, nil) }, w, h,
		ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	tt.Scroll(w/2, 200, 0, 200)
	tt.Frame()
	if scroll.Y <= 0 {
		t.Fatal("the wheel did not scroll the list")
	}
	view := float32(h - 2*2 - 44 - 44 - 32)
	content := view + scroll.MaxY
	thumb := max(min((view-4)*view/content, view-4), 24)
	travel := (view - 4) - thumb
	start := float32(2+44+44) + 2 + travel*scroll.Y/(content-view)
	y := start + thumb/2
	before := scroll.Y
	tt.Press(275, y)
	tt.Move(275, y+40)
	tt.Release(275, y+40)
	tt.Frame()
	if scroll.Y <= before {
		t.Fatalf("dragging the thumb in the margin left the offset at %v (was %v)", scroll.Y, before)
	}
}

func hoverRow(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	row, ok := tt.Access(label)
	if !ok {
		t.Fatalf("row %q missing; texts=%q", label, tt.Texts())
	}
	tt.Move(row.Bounds.X+row.Bounds.W/2, row.Bounds.Y+row.Bounds.H/2)
	tt.Frame()
}

func rowRight(t *testing.T, tt *ui.Tester, label string) float32 {
	t.Helper()
	row, ok := tt.Access(label)
	if !ok {
		t.Fatalf("row %q missing; texts=%q", label, tt.Texts())
	}
	return row.Bounds.X + row.Bounds.W
}

func rowCenterY(t *testing.T, tt *ui.Tester, label string) int {
	t.Helper()
	row, ok := tt.Access(label)
	if !ok {
		t.Fatalf("row %q missing; texts=%q", label, tt.Texts())
	}
	return int((row.Bounds.Y + row.Bounds.H/2) * 2)
}

// lastWashPixel is the last x (in 2x pixels) of a row's fill at y.
func lastWashPixel(t *testing.T, img *image.RGBA, y int) int {
	t.Helper()
	bg := img.RGBAAt(acceptanceW*2-1, y)
	last := -1
	for x := 0; x < acceptanceW*2-1; x++ {
		if img.RGBAAt(x, y) != bg {
			last = x
		}
	}
	return last
}

// countInkRight is the last x of the count's ink in the row at y. The count
// is the only ink in the panel's trailing half at that height.
func countInkRight(t *testing.T, img *image.RGBA, y int) int {
	t.Helper()
	last := 0
	for x := 430; x < 268*2; x++ {
		c := img.RGBAAt(x, y)
		if int(c.R)+int(c.G)+int(c.B) < 3*225 {
			last = x
		}
	}
	return last
}

// thumbSpanInMargin finds the bar thumb in the panel's trailing margin, where
// only the bar can paint past the wash. It returns -1 when no thumb shows.
func thumbSpanInMargin(t *testing.T, img *image.RGBA) (int, int) {
	t.Helper()
	x0, x1 := acceptanceW*2, -1
	for y := 60 * 2; y < (acceptanceH-40)*2; y++ {
		bg := img.RGBAAt(acceptanceW*2-1, y)
		for x := 538; x < acceptanceW*2; x++ {
			if img.RGBAAt(x, y) != bg {
				x0, x1 = min(x0, x), max(x1, x)
			}
		}
	}
	if x1 < 0 {
		return -1, -1
	}
	return x0, x1
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// overflowSidebar is a list long enough to scroll: Inbox carries a count and
// the numbered rows push the list past its viewport.
func overflowSidebar(scroll *ui.ScrollState, indicator *scrollbar.Indicator) ViewModel {
	collections := []Collection{
		{ID: "inbox", Label: "Inbox", Count: 12},
		{ID: "all", Label: "All notes", Count: 34},
	}
	for i := 0; i < 40; i++ {
		n := strconv.Itoa(i)
		count := 0
		if i == 5 {
			count = 7
		}
		collections = append(collections, Collection{ID: "c" + n, Label: "Collection " + n, Count: count})
	}
	return ViewModel{Collections: collections, Scroll: scroll, ScrollIndicator: indicator, ScrollBar: &BarDrag{}}
}
