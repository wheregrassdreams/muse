package sidebar

import (
	"image"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"muse/nativeui/internal/scrollcheck"
	"muse/ui/scrollbar"
)

// TestSidebarBarOnlyWhileScrolling pins the list to the app's one scroll-only
// bar: hovering a row paints none, the wheel paints one in the lane, and the
// indicator's window takes it away again.
func TestSidebarBarOnlyWhileScrolling(t *testing.T) {
	const w, h = 300, 560
	var th ui.Theme
	model := overflowSidebar(&ui.ScrollState{}, &scrollbar.Indicator{})
	tt := ui.NewTester(func(c *ui.Context) {
		th = *c.Theme()
		Render(c, model, nil)
	}, w, h)

	tt.Advance(40 * time.Millisecond)
	row, ok := tt.Access("Inbox")
	if !ok {
		t.Fatalf("the Inbox row is missing; texts=%q", tt.Texts())
	}
	style := ui.ScrollbarStyle{}.Resolve(&th)
	lane := style.TrackWidth + scrollLaneGap
	inner := float32(w) - sidebarTrailingPad - lane
	strip := image.Rect(int(inner)+1, 80, int(inner+lane)-1, 360)
	if row.Bounds.X+row.Bounds.W > inner+0.5 {
		t.Fatalf("the Inbox row ends at %.1f, past the lane's inner edge %.1f", row.Bounds.X+row.Bounds.W, inner)
	}
	scrollcheck.Probe(t, tt, ui.Point{X: w / 2, Y: 200}, strip, func() bool {
		return model.Scroll.Y > 0
	})
}

// TestSidebarLaneCollapsesWithoutOverflow: a short list keeps the full width,
// so an empty lane never steals a row's end; an overflowing list reserves
// exactly the track plus its two DIP of air, and the rows, their counts and
// their hover wash all stop at the lane's inner edge.
func TestSidebarViewportEstimateMatchesLayout(t *testing.T) {
	const w, h = 300, 560
	var ctx *ui.Context
	model := overflowSidebar(&ui.ScrollState{}, &scrollbar.Indicator{})
	tt := ui.NewTesterWith(func(c *ui.Context) {
		ctx = c
		Render(c, model, nil)
	}, w, h, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	if ctx == nil {
		t.Fatal("the tester never built the sidebar")
	}
	if got, want := model.Scroll.Bounds(ctx).H, sidebarViewportHeight(h); got != want {
		t.Fatalf("the list's viewport is %.1f, want the estimate %.1f", got, want)
	}
}

// TestSidebarFirstFrameAlreadyHasTheLane: the lane is decided from the model's
// rows before layout, so the frame the window first paints and the next one
// have the same row width — for an overflowing list and for one that fits.
// The old code read MaxY after layout and narrowed every row on frame two.
func TestSidebarFirstFrameAlreadyHasTheLane(t *testing.T) {
	const w, h = 300, 560
	full := float32(w) - sidebarEdgePad

	fit := ViewModel{
		Collections: []Collection{
			{ID: "inbox", Label: "Inbox", Count: 2},
			{ID: "all", Label: "All notes", Count: 6},
		},
		Scroll: &ui.ScrollState{}, ScrollIndicator: &scrollbar.Indicator{},
	}
	for _, tc := range []struct {
		name     string
		model    ViewModel
		overflow bool
	}{
		{name: "overflowing", model: overflowSidebar(&ui.ScrollState{}, &scrollbar.Indicator{}), overflow: true},
		{name: "fits", model: fit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var theme ui.Theme
			var ctx *ui.Context
			builds := 0
			tt := ui.NewTesterWith(func(c *ui.Context) {
				theme = *c.Theme()
				ctx = c
				builds++
				Render(c, tc.model, nil)
			}, w, h, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			if builds != 1 {
				t.Fatalf("the view built %d times before the first frame, want 1", builds)
			}
			content := sidebarContentHeight(ctx, tc.model)
			if tc.overflow != (content > sidebarViewportHeight(h)) {
				t.Fatalf("estimate %v overflowing=%v, fixture says %v",
					content, content > sidebarViewportHeight(h), tc.overflow)
			}
			style := ui.ScrollbarStyle{}.Resolve(&theme)
			want := full
			if tc.overflow {
				want = full - (style.TrackWidth + scrollLaneGap)
			}
			first := rowRight(t, tt, "Inbox")
			if first != want {
				t.Fatalf("first painted frame row ends at %.1f, want %.1f", first, want)
			}
			tt.Frame()
			if second := rowRight(t, tt, "Inbox"); second != first {
				t.Fatalf("second frame row ends at %.1f, first %.1f: the lane moved the rows", second, first)
			}
		})
	}
}

// TestSidebarContentEstimateMatchesMaxY checks the pre-layout sum against
// the layout's own answer across the shapes that change it: expanded and
// folded types, the empty tree, and both overlong lists.
func TestSidebarContentEstimateMatchesMaxY(t *testing.T) {
	const w, h = 300, 560
	collections := []Collection{
		{ID: "inbox", Label: "Inbox", Count: 2},
		{ID: "all", Label: "All notes", Count: 6},
	}
	var many []Collection
	for i := 0; i < 20; i++ {
		n := strconv.Itoa(i)
		many = append(many, Collection{ID: "c" + n, Label: "Collection " + n})
	}
	var manyTypes []Collection
	for i := 0; i < 20; i++ {
		n := strconv.Itoa(i)
		manyTypes = append(manyTypes, Collection{ID: "t" + n, Label: "Type " + n})
	}
	var notes []TreeRow
	for i := 0; i < 20; i++ {
		n := strconv.Itoa(i)
		notes = append(notes, TreeRow{Path: "note-" + n + ".md", Title: "Note " + n})
	}
	cases := []struct {
		name  string
		model ViewModel
	}{
		{name: "fits", model: ViewModel{Collections: collections, Tree: notes[:2]}},
		{name: "collections overflow", model: ViewModel{Collections: many}},
		{name: "types overflow", model: ViewModel{Collections: collections, Types: manyTypes}},
		{name: "types folded", model: ViewModel{Collections: collections, Types: manyTypes, TypesCollapsed: true}},
		{name: "tree overflow", model: ViewModel{Collections: collections, Tree: notes}},
		{name: "tree folded", model: ViewModel{Collections: collections, Tree: notes, FoldersCollapsed: true}},
		{name: "empty tree", model: ViewModel{Collections: collections}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.model.Scroll = &ui.ScrollState{}
			tc.model.ScrollIndicator = &scrollbar.Indicator{}
			var ctx *ui.Context
			tt := ui.NewTesterWith(func(c *ui.Context) {
				ctx = c
				Render(c, tc.model, nil)
			}, w, h, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			tt.Frame()
			content := sidebarContentHeight(ctx, tc.model)
			want := content > sidebarViewportHeight(h)
			if got := tc.model.Scroll.MaxY > 0.5; got != want {
				t.Fatalf("MaxY overflow=%v, estimate says %v (content %.1f, viewport %.1f)",
					got, want, content, sidebarViewportHeight(h))
			}
		})
	}
}

func rowRight(t *testing.T, tt *ui.Tester, label string) float32 {
	t.Helper()
	row, ok := tt.Access(label)
	if !ok {
		t.Fatalf("row %q missing; texts=%q", label, tt.Texts())
	}
	return row.Bounds.X + row.Bounds.W
}

func TestSidebarLaneCollapsesWithoutOverflow(t *testing.T) {
	const w, h = 300, 560
	var th ui.Theme
	short := ViewModel{
		Collections: []Collection{
			{ID: "inbox", Label: "Inbox", Count: 2},
			{ID: "all", Label: "All notes", Count: 6},
		},
		Scroll: &ui.ScrollState{}, ScrollIndicator: &scrollbar.Indicator{},
	}
	ttShort := ui.NewTester(func(c *ui.Context) {
		th = *c.Theme()
		Render(c, short, nil)
	}, w, h)
	ttShort.Advance(40 * time.Millisecond)
	ttShort.Frame()
	track := ui.ScrollbarStyle{}.Resolve(&th).TrackWidth
	lane := track + scrollLaneGap
	full := float32(w) - sidebarEdgePad
	row, ok := ttShort.Access("Inbox")
	if !ok {
		t.Fatalf("the Inbox row is missing; texts=%q", ttShort.Texts())
	}
	if got := row.Bounds.X + row.Bounds.W; got != full {
		t.Fatalf("a list that fits ends at %.1f, want the full %.1f (no empty lane)", got, full)
	}

	scroll, indicator := &ui.ScrollState{}, &scrollbar.Indicator{}
	long := overflowSidebar(scroll, indicator)
	ttLong := ui.NewTester(func(c *ui.Context) {
		th = *c.Theme()
		Render(c, long, nil)
	}, w, h)
	ttLong.Advance(40 * time.Millisecond)
	ttLong.Frame()
	row, ok = ttLong.Access("Inbox")
	if !ok {
		t.Fatalf("the Inbox row is missing; texts=%q", ttLong.Texts())
	}
	want := full - lane
	if got := row.Bounds.X + row.Bounds.W; got != want {
		t.Fatalf("an overflowing list ends at %.1f, want the lane's inner edge %.1f", got, want)
	}
	// The count is inside that edge: it is the row's own trailing mark, not
	// something the bar can cover.
	count, ok := ttLong.Find("2")
	if !ok {
		t.Fatalf("the Inbox count is missing; texts=%q", ttLong.Texts())
	}
	if got := count.X + count.W; got > want+0.5 {
		t.Fatalf("the count ends at %.1f, past the lane's inner edge %.1f", got, want)
	}

	// A folder's count only shows on hover; it too stops at the lane. The
	// tree has to be the thing that overflows, or its rows sit below the
	// viewport the collection rows already fill.
	treeRows := []TreeRow{{Path: "Projects", Title: "Projects", Directory: true, Count: 3}}
	for i := 0; i < 30; i++ {
		n := strconv.Itoa(i)
		treeRows = append(treeRows, TreeRow{Path: "Folder " + n, Title: "Folder " + n, Directory: true})
	}
	treeModel := ViewModel{
		Collections: long.Collections[:2], Tree: treeRows,
		Scroll: &ui.ScrollState{}, ScrollIndicator: &scrollbar.Indicator{},
	}
	tree := ui.NewTester(func(c *ui.Context) { Render(c, treeModel, nil) }, w, h)
	tree.Advance(40 * time.Millisecond)
	tree.Frame()
	hoverTitle(t, tree, "Projects")
	folderCount, ok := tree.Find("3")
	if !ok {
		t.Fatalf("the folder count is missing; texts=%q", tree.Texts())
	}
	if got := folderCount.X + folderCount.W; got > want+0.5 {
		t.Fatalf("a folder's count ends at %.1f, past the lane's inner edge %.1f", got, want)
	}
}

// TestSidebarBarIsTheThemeThumb: the bar that appears is the theme's 6 DIP
// thumb inside its 12 DIP track, and the lane is exactly that plus two DIP.
func TestSidebarBarIsTheThemeThumb(t *testing.T) {
	const w, h = 300, 560
	var th ui.Theme
	scroll, indicator := &ui.ScrollState{}, &scrollbar.Indicator{}
	model := overflowSidebar(scroll, indicator)
	tt := ui.NewTester(func(c *ui.Context) {
		th = *c.Theme()
		Render(c, model, nil)
	}, w, h)
	tt.Frame()
	tt.Frame()
	tt.Scroll(w/2, 200, 0, 120)
	tt.Frame()

	img := tt.Image()
	style := ui.ScrollbarStyle{}.Resolve(&th)
	right := int(float32(w) - sidebarEdgePad)
	inner := right - int(style.TrackWidth+scrollLaneGap)
	// The lane's margin pixel is empty; the thumb is what differs from it.
	x0, x1 := right, -1
	for y := 90; y < 340; y++ {
		edge := img.RGBAAt(right-1, y)
		for x := inner; x < right-1; x++ {
			if img.RGBAAt(x, y) != edge {
				x0, x1 = min(x0, x), max(x1, x)
			}
		}
	}
	if x1 < 0 {
		t.Fatal("no bar was painted in the lane while the list scrolled")
	}
	if width := x1 - x0 + 1; width != int(style.ThumbWidth) {
		t.Fatalf("the bar is %d DIP wide, want the theme's %.0f", width, style.ThumbWidth)
	}
	wantX := inner + int(scrollLaneGap+(style.TrackWidth-style.ThumbWidth)/2)
	if x0 != wantX {
		t.Fatalf("the thumb starts at %d, want the lane's air plus the track's %.0f DIP air (%d)",
			x0, (style.TrackWidth-style.ThumbWidth)/2, wantX)
	}
}

// overflowSidebar is a list long enough to scroll: Inbox carries a count and
// the numbered rows push the list past its viewport.
func overflowSidebar(scroll *ui.ScrollState, indicator *scrollbar.Indicator) ViewModel {
	collections := []Collection{
		{ID: "inbox", Label: "Inbox", Count: 2},
		{ID: "all", Label: "All notes", Count: 6},
	}
	for i := 0; i < 40; i++ {
		n := strconv.Itoa(i)
		collections = append(collections, Collection{ID: "c" + n, Label: "Collection " + n})
	}
	return ViewModel{Collections: collections, Scroll: scroll, ScrollIndicator: indicator}
}
