package inlineui

import (
	"image"
	"image/color"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/editor/core/text/input"
	"github.com/wheregrassdreams/tarn/internal/editor/provider"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// TestPickerGeometryIsTheFamilyNumbers pins the small member's measured values
// and derives the row radius rather than repeating it: 12 − 6 = 6.
func TestPickerGeometryIsTheFamilyNumbers(t *testing.T) {
	if picker.panelRadius != 12 || picker.padding != 6 {
		t.Fatalf("panel = %v radius / %v padding, want 12 / 6", picker.panelRadius, picker.padding)
	}
	if picker.rowH != 40 || picker.rowRadius != 6 {
		t.Fatalf("row = %v high / %v radius, want 40 / 6", picker.rowH, picker.rowRadius)
	}
	if picker.rowRadius != picker.panelRadius-picker.padding {
		t.Fatalf("row radius %v is not panel radius %v − padding %v", picker.rowRadius, picker.panelRadius, picker.padding)
	}
	if picker.titleSize != 13 || picker.titleWeight != 500 || picker.captionSize != 11 {
		t.Fatalf("type = %v/%v title, %v caption; want 13/500 and 11", picker.titleSize, picker.titleWeight, picker.captionSize)
	}
	if picker.iconSize != 14 || picker.iconStroke != 2.0 {
		t.Fatalf("icon = %v DIP at stroke %v, want 14 at 2.0", picker.iconSize, picker.iconStroke)
	}
	if picker.rowPadX != 8 || picker.indicatorSize != 24 || picker.indicatorGap != 8 {
		t.Fatalf("row anatomy = %v pad / %v indicator / %v gap, want 8 / 24 / 8",
			picker.rowPadX, picker.indicatorSize, picker.indicatorGap)
	}
	if picker.indicatorRadius != 6 || picker.indicatorSize <= picker.iconSize {
		t.Fatalf("indicator = %v DIP r%v around a %v glyph", picker.indicatorSize, picker.indicatorRadius, picker.iconSize)
	}
	if picker.hintH != 28 {
		t.Fatalf("hint row = %v, want 28", picker.hintH)
	}
	if picker.shadowDark != 0.40 || picker.shadowLight != 0.12 {
		t.Fatalf("lift = %v/%v, want the ladder's 0.40/0.12", picker.shadowDark, picker.shadowLight)
	}
}

// TestSelectionWashIsTheRowSelectedToken: the selected row takes the neutral
// row token, the same value the search pane's selected result paints, and at
// 42% over Paper it is not the accent wash the old menu used.
func TestSelectionWashIsTheRowSelectedToken(t *testing.T) {
	for _, dark := range []bool{true, false} {
		dark := dark
		t.Run(map[bool]string{true: "dark", false: "light"}[dark], func(t *testing.T) {
			items := suggestions(8)
			tt, bounds, _ := showPicker(t, dark, items, 3, "note", ui.Rect{W: 900, H: 700}, ui.Rect{X: 100, Y: 100, W: 2, H: 18})
			x := bounds.X + bounds.W - picker.padding - 10
			y := bounds.Y + picker.padding + 3*picker.rowH + picker.rowH/2
			got := dipPixel(tt.Image(), x, y)
			want := over(theme.RowSelected(dark), theme.Paper(dark))
			if !nearColor(got, want, 2) {
				t.Fatalf("selected wash = %+v, want RowSelected over Paper %+v", got, want)
			}
		})
	}
}

// TestNoWashTouchesThePanelEdge: the panel's padding is what keeps a row's
// rounded wash off the card's edge. The geometry says so, and a pixel in the
// inset is paper rather than the row's fill.
func TestNoWashTouchesThePanelEdge(t *testing.T) {
	items := suggestions(6)
	tt, bounds, _ := showPicker(t, true, items, 2, "note", ui.Rect{W: 900, H: 700}, ui.Rect{X: 100, Y: 100, W: 2, H: 18})
	if bounds.X+2*picker.padding+1 > bounds.X+bounds.W {
		t.Fatalf("panel %+v cannot hold its padding", bounds)
	}
	if bounds.H-2*picker.padding-picker.hintH-dividerBlock() < picker.rowH {
		t.Fatalf("panel %+v has no room for one row", bounds)
	}
	edgeX := bounds.X + picker.padding - 2
	rowY := bounds.Y + picker.padding + 2*picker.rowH + picker.rowH/2
	if got, want := dipPixel(tt.Image(), edgeX, rowY), theme.Paper(true); !nearColor(got, want, 2) {
		t.Fatalf("pixel %v DIP inside the panel edge = %+v, want paper %+v", picker.padding-2, got, want)
	}
}

// TestPickerIconsComeFromTheRegistry: both candidates ask the registered
// catalog by name, and the package no longer holds a hand-parsed path at a
// call site or the old 1.8 stroke.
func TestPickerIconsComeFromTheRegistry(t *testing.T) {
	if got, want := SuggestionIcon("Notes/Home.md"), componenticons.Registered("wiki-note"); got != want {
		t.Fatal("a note row did not take the registered wiki-note mark")
	}
	if got, want := SuggestionIcon("Assets/photo.png"), componenticons.Registered("wiki-image"); got != want {
		t.Fatal("an image row did not take the registered wiki-image mark")
	}
	source, err := os.ReadFile("view.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{"MustParseSVG", "stroke-width=\"1.8\"", "wikiLucideIcon", "wikiNoteIcon"} {
		if strings.Contains(string(source), banned) {
			t.Fatalf("view.go still contains %q; the mark belongs in the registry", banned)
		}
	}
}

// TestCaptionOnlyWhereItDisambiguates covers the three cases the row language
// gives: the same name loses its caption, a shared basename and a differing
// title keep the path.
func TestCaptionOnlyWhereItDisambiguates(t *testing.T) {
	for _, tc := range []struct {
		name  string
		items []Suggestion
		index int
		want  string
	}{
		{"home has nothing to add", []Suggestion{{Target: "Home.md", Title: "Home"}}, 0, ""},
		{"root folder still adds nothing", []Suggestion{{Target: "Projects/Home.md", Title: "Home"}}, 0, ""},
		{"shared basename is the path", []Suggestion{
			{Target: "Assets/diagram.png", Title: "diagram"},
			{Target: "Attachments/diagram.png", Title: "diagram"},
		}, 1, "Attachments/diagram.png"},
		{"a different title is the path", []Suggestion{{Target: "Notes/A.md", Title: "Alpha"}}, 0, "Notes/A.md"},
		{"no title and no twin adds nothing", []Suggestion{{Target: "Notes/A.md"}}, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := captionFor(tc.items, tc.index); got != tc.want {
				t.Fatalf("caption = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestMiddleEllipsisKeepsTheTail: a long path gives up its middle, never its
// file name, and the result is measured against the same room the row gives it.
func TestMiddleEllipsisKeepsTheTail(t *testing.T) {
	const path = "Projects/Atlas/Attachments/2026/December/diagram.png"
	const room = 150
	// A deterministic face: six DIP a rune is under the caption's 11 DIP, so
	// the cut is exercised without depending on font metrics.
	measure := func(s string) float32 { return float32(len([]rune(s))) * 6 }
	got := middleEllipsis(path, room, measure)
	if !strings.Contains(got, "…") {
		t.Fatalf("middle-ellipsised path %q has no ellipsis", got)
	}
	if !strings.HasPrefix(got, "Projects/") || !strings.HasSuffix(got, "diagram.png") {
		t.Fatalf("middle-ellipsised path %q lost its head or its tail", got)
	}
	if measure(got) > room {
		t.Fatalf("middle-ellipsised path %q is %v wide, past the row's %v", got, measure(got), room)
	}
}

// TestClickOnEmptySpaceDoesNotAccept: the old panel accepted the current
// selection when its padding was clicked. A row press still accepts.
func TestClickOnEmptySpaceDoesNotAccept(t *testing.T) {
	items := suggestions(3)
	tt, bounds, actions := showPicker(t, true, items, 0, "note", ui.Rect{W: 900, H: 700}, ui.Rect{X: 100, Y: 100, W: 2, H: 18})
	tt.ClickAt(ui.Point{X: bounds.X + 2, Y: bounds.Y + picker.padding + picker.rowH/2})
	tt.Frame()
	for _, action := range *actions {
		if action.Kind == ActionAccept || action.Kind == ActionCreate {
			t.Fatalf("a click on the panel's padding accepted: %+v", action)
		}
	}
	tt.ClickAt(ui.Point{X: bounds.X + bounds.W/2, Y: bounds.Y + picker.padding + picker.rowH/2})
	tt.Frame()
	accepts := 0
	for _, action := range *actions {
		if action.Kind == ActionAccept {
			accepts++
			if action.Index != 0 {
				t.Fatalf("a click on row 0 accepted %d", action.Index)
			}
		}
	}
	if accepts != 1 {
		t.Fatalf("a click on row 0 produced %d accepts, want exactly one", accepts)
	}
}

// TestCreateStateOffersTheQueryAndDispatchesCreate: no candidate keeps the
// panel open with one action row; Enter and a press both ask the host to make
// the note, and neither accepts a candidate that is not there.
func TestCreateStateOffersTheQueryAndDispatchesCreate(t *testing.T) {
	var popup Popup
	popup.Replace("Rendering Notes", 4, 20, nil)
	frame := popup.Frame()
	if !frame.Open() || frame.RowCount() != 1 || frame.CreateTarget() != "Rendering Notes" {
		t.Fatalf("empty frame = open %v rows %d target %q", frame.Open(), frame.RowCount(), frame.CreateTarget())
	}
	action, handled := popup.HandleKey(input.KeyEvent{Key: input.KeyEnter})
	if !handled || action.Kind != ActionCreate {
		t.Fatalf("Enter in the create state = %+v, %v; want ActionCreate", action, handled)
	}
	popup.SetBounds(Bounds(ui.Rect{W: 900, H: 700}, Anchor{Token: ui.Rect{X: 100, Y: 100, W: 2, H: 18}}, 0, frame.RowCount()))
	frame = popup.Frame()
	frame.opened = time.Time{}
	var actions []Action
	tt := ui.NewTesterWith(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Canvas(true)))
		Render(frame, func(a Action) { actions = append(actions, a) })
	}, 900, 700, ui.TesterOptions{Dark: true})
	tt.Frame()
	if !tt.HasText(provider.Text{}.EditorLinkSuggestionCreate("Rendering Notes")) {
		t.Fatalf("create row is missing: %q", tt.Texts())
	}
	bounds := frame.bounds
	tt.ClickAt(ui.Point{X: bounds.X + bounds.W/2, Y: bounds.Y + picker.padding + picker.rowH/2})
	tt.Frame()
	if len(actions) == 0 || actions[len(actions)-1].Kind != ActionCreate {
		t.Fatalf("press on the create row = %+v, want ActionCreate", actions)
	}
}

// TestEmptyQueryClosesInsteadOfOfferingCreate: typing [[ with no candidates
// must not offer to create a note with no name.
func TestEmptyQueryClosesInsteadOfOfferingCreate(t *testing.T) {
	var popup Popup
	popup.Replace("  ", 0, 2, nil)
	if popup.Frame().Open() || popup.Frame().RowCount() != 0 {
		t.Fatal("whitespace-only query left the picker open")
	}
}

// TestFadeInEndpoints pins the only motion: zero to one on the shared fast
// token, with Reduce Motion settling at one and no transform anywhere in the
// pose. The value is made once when the panel opens, not by a frame that
// draws it.
func TestFadeInEndpoints(t *testing.T) {
	var runtime *pickerRuntime
	var start float32
	tt := ui.NewTester(func() {
		if runtime == nil {
			runtime = newPickerRuntime()
			start = runtime.fade.Peek()
		}
	}, 400, 400)
	tt.Frame()
	if runtime == nil || runtime.fade == nil {
		t.Fatal("a picker opened in a window has no entrance value")
	}
	if start != 0 {
		t.Fatalf("entrance starts at %v, want 0", start)
	}
	if got := runtime.fade.Target(); got != 1 {
		t.Fatalf("entrance target = %v, want 1", got)
	}
	fade := runtime.fade
	tt.Frame()
	if mid := fade.Peek(); mid <= 0 || mid >= 1 {
		t.Fatalf("entrance halfway = %v, want between 0 and 1", mid)
	}
	tt.Advance(motion.Fast.Duration)
	tt.Frame()
	if got := fade.Peek(); got != 1 || !fade.Settled() {
		t.Fatalf("entrance end = %v settled=%v, want 1 true", got, fade.Settled())
	}
	if runtime.fade != fade {
		t.Fatal("a frame made a second entrance value")
	}

	// Reduce Motion settles it at once, as the picker always has.
	var reduced *pickerRuntime
	rt := ui.NewTesterWith(func() {
		if reduced == nil {
			reduced = newPickerRuntime()
		}
	}, 400, 400, ui.TesterOptions{ReduceMotion: true})
	rt.Frame()
	if reduced == nil || reduced.fade == nil {
		t.Fatal("a reduced-motion picker has no entrance value")
	}
	if got := reduced.fade.Peek(); got != 1 || !reduced.fade.Settled() {
		t.Fatalf("reduce-motion entrance = %v settled=%v, want 1 true", got, reduced.fade.Settled())
	}
}

// triggerAnchor builds the two boxes a trigger gives the placement: the token
// itself and the full line band it sits on. The line is taller than the token
// in both directions, as a real line's leading is around a caret box.
func triggerAnchor(x, y float32) Anchor {
	token := ui.Rect{X: x, Y: y, W: 40, H: 18}
	return Anchor{
		Token: token,
		Line:  ui.Rect{X: x - 20, Y: y - 6, W: 400, H: 30},
	}
}

// TestBoundsStayOutsideTheLine is §24i/§24l: the panel is placed outside the
// line the trigger is on, below when there is room and above when there is
// not, and the two rectangles never intersect — for a trigger at the top, the
// bottom, mid-page, and after one line of caret movement.
func TestBoundsStayOutsideTheLine(t *testing.T) {
	window := ui.Rect{W: 900, H: 700}
	for _, tc := range []struct {
		name      string
		y         float32
		wantBelow bool
	}{
		{"near the top, below", 20, true},
		{"near the bottom, above", 650, false},
		// Eight rows do not fit below the middle of the page, so the panel
		// flips — and is still capped, because neither side holds all of it.
		{"mid-page, flipped and capped", 350, false},
		{"after one line of caret movement", 140, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			anchor := triggerAnchor(100, tc.y)
			b := Bounds(window, anchor, 0, 8)
			if rectsIntersect(b, anchor.Token) {
				t.Fatalf("panel %+v intersects the token %+v", b, anchor.Token)
			}
			if rectsIntersect(b, anchor.Line) {
				t.Fatalf("panel %+v intersects the trigger line %+v", b, anchor.Line)
			}
			if tc.wantBelow {
				if b.Y < anchor.Line.Y+anchor.Line.H+picker.anchorGap {
					t.Fatalf("panel %+v does not sit below the line %+v", b, anchor.Line)
				}
			} else if b.Y+b.H > anchor.Line.Y-picker.anchorGap {
				t.Fatalf("panel %+v does not sit above the line %+v", b, anchor.Line)
			}
		})
	}

	// A caret one line lower moves the panel by that line, not by a re-open.
	first := Bounds(window, triggerAnchor(100, 100), 0, 2)
	second := Bounds(window, triggerAnchor(100, 140), 0, 2)
	if got, want := second.Y-first.Y, float32(40); got != want {
		t.Fatalf("panel moved %v for a one-line caret move, want %v", got, want)
	}
}

// TestBoundsAlignTheLeadingEdgeWithTheToken is §24l rule 1: the panel starts
// where the token starts, not at its centre, so the reader's eye does not move.
// Near the window's right edge the leading edge is clamped, not flipped: the
// panel keeps tracking the caret until the window stops it.
func TestBoundsAlignTheLeadingEdgeWithTheToken(t *testing.T) {
	window := ui.Rect{W: 900, H: 700}
	anchor := triggerAnchor(300, 300)
	b := Bounds(window, anchor, 0, 2)
	if diff := absF(b.X - anchor.Token.X); diff > 1 {
		t.Fatalf("panel leading edge = %v, token's = %v (%.1f DIP apart)", b.X, anchor.Token.X, diff)
	}

	// Wide panel, near the right edge: the overflow clamps at the window's
	// inset, so the left edge is still derived from the token rather than
	// moved to a different alignment.
	right := triggerAnchor(850, 300)
	b = Bounds(window, right, 0, 2)
	if got, want := b.X+b.W, window.W-picker.windowInset; got != want {
		t.Fatalf("right-edge panel ends at %v, want the window inset %v", got, want)
	}
	if b.X >= right.Token.X {
		t.Fatalf("right-edge panel starts at %v, past the token's %v", b.X, right.Token.X)
	}
}

// TestShortSpaceShrinksThePanelAndTheListScrolls is the core of §24l rule 3:
// the panel is capped to the room below the line and its rows scroll; the line
// stays visible instead of being covered. The capped panel also drops the
// hint footer, because the DIPs go to rows.
func TestShortSpaceShrinksThePanelAndTheListScrolls(t *testing.T) {
	window := ui.Rect{W: 900, H: 260}
	anchor := triggerAnchor(100, 100)
	const rows = 8
	b := Bounds(window, anchor, 0, rows)
	natural := fixedHeightWithHint() + float32(rows)*picker.rowH
	if b.H >= natural {
		t.Fatalf("panel height %v was not capped below its natural %v", b.H, natural)
	}
	if b.Y < anchor.Line.Y+anchor.Line.H+picker.anchorGap {
		t.Fatalf("capped panel %+v moved over the line %+v", b, anchor.Line)
	}
	if got := listHeight(b.H, rows); got >= float32(rows)*picker.rowH {
		t.Fatalf("the capped list has %v DIP for %v rows; it cannot scroll", got, rows)
	}
	if hintVisible(b.H, rows) {
		t.Fatal("a capped panel kept its hint footer")
	}

	// The capped panel really is a scroller, and the trigger line is still
	// page, not panel: the pixel where the line sits is the canvas.
	var popup Popup
	popup.Replace("note", 0, 4, suggestions(rows))
	popup.SetBounds(b)
	frame := popup.Frame()
	tt := ui.NewTesterWith(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Canvas(true)))
		Render(frame, nil)
	}, 900, 260, ui.TesterOptions{Dark: true})
	tt.SetScale(2)
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	if rt := frame.runtime; rt.scroll.MaxY() <= 0 {
		t.Fatalf("the capped list does not scroll: MaxY %v", rt.scroll.MaxY())
	}
	mid := ui.Point{X: anchor.Line.X + anchor.Line.W/2, Y: anchor.Line.Y + anchor.Line.H/2}
	if got, want := dipPixel(tt.Image(), mid.X, mid.Y), theme.Canvas(true); !nearColor(got, want, 2) {
		t.Fatalf("the trigger line is covered: pixel %+v, want page canvas %+v", got, want)
	}
}

// TestCappedHeightEndsOnARowBoundary is the family's scrolled-list rule
// (docs/picker-family.md, "首行/末行的端点"): a scrolled list shows whole rows.
// The cap is this side's free space, which is not a row multiple, so it is
// rounded down to the row boundary below it. With 1.2, 1.9 and 2.5 rows of
// room the panel keeps 1, 1 and 2 whole rows; the leftover stays with the page
// instead of stretching the panel back over the line it just cleared.
func TestCappedHeightEndsOnARowBoundary(t *testing.T) {
	const rows = 8
	anchor := triggerAnchor(100, 70)
	below := anchor.Line.Y + anchor.Line.H + picker.anchorGap
	fixed := fixedHeightBare()
	for _, tc := range []struct {
		name string
		free float32 // room for the list, counted in rows
		want int     // whole rows the capped panel keeps
	}{
		{"1.2 rows of room", 1.2, 1},
		{"1.9 rows of room", 1.9, 1},
		{"2.5 rows of room", 2.5, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The free band below the line is `free` rows plus the panel's
			// fixed cost; above the line there is less, so the panel stays
			// below and this is the cap it has to snap.
			space := fixed + tc.free*picker.rowH
			viewport := ui.Rect{W: 900, H: below + space + picker.windowInset}
			if above := anchor.Line.Y - picker.anchorGap - picker.windowInset; above >= space {
				t.Fatalf("the scene holds %v above the line, not less than the %v below", above, space)
			}
			b := Bounds(viewport, anchor, 0, rows)

			if want := fixed + float32(tc.want)*picker.rowH; b.H != want {
				t.Fatalf("capped height = %v, want fixed %v + %d rows = %v", b.H, fixed, tc.want, want)
			}
			if got := (b.H - fixed) / picker.rowH; got != float32(tc.want) {
				t.Fatalf("capped panel holds %v rows, want %d", got, tc.want)
			}
			// The list's bottom edge is the panel's, so the last visible row
			// ends on the bottom hairline rather than under it.
			if got, want := listHeight(b.H, rows), float32(tc.want)*picker.rowH; got != want {
				t.Fatalf("list height = %v, want %d whole rows = %v", got, tc.want, want)
			}
			if hintVisible(b.H, rows) {
				t.Fatal("a capped panel kept its footer instead of spending the cap on rows")
			}
			if b.Y != below {
				t.Fatalf("panel top = %v, want the line's edge %v", b.Y, below)
			}
			if rectsIntersect(b, anchor.Line) || rectsIntersect(b, anchor.Token) {
				t.Fatalf("panel %+v covers the trigger %+v", b, anchor.Line)
			}
			// §24l: the remainder belongs to the page. The panel may not be
			// padded up to the window's inner edge to hide the snapped-off
			// space.
			innerBottom := viewport.H - picker.windowInset
			if b.Y+b.H >= innerBottom {
				t.Fatalf("panel ends at %v, the window's inner edge %v; the remainder is the page's", b.Y+b.H, innerBottom)
			}
			if got, want := innerBottom-(b.Y+b.H), space-b.H; absF(got-want) > 0.01 {
				t.Fatalf("remainder = %v, want space %v − height %v = %v", got, space, b.H, want)
			}
		})
	}
}

// TestCappedPanelRendersWholeRows: the geometry above, seen at 2×. The last
// whole row's wash reaches the list's own bottom edge, the padding under it is
// paper (not a sliced row), the leftover band and the trigger line are page,
// and the panel's bottom really is a row boundary in both appearances.
func TestCappedPanelRendersWholeRows(t *testing.T) {
	const rows = 8
	const whole = 2
	anchor := triggerAnchor(100, 70)
	below := anchor.Line.Y + anchor.Line.H + picker.anchorGap
	space := fixedHeightBare() + 2.5*picker.rowH
	viewport := ui.Rect{W: 900, H: below + space + picker.windowInset}

	var popup Popup
	popup.Replace("note", 0, 4, suggestions(rows))
	// The last whole row is selected: its wash is the fill that must not be
	// clipped, and it is the one row whose bottom edge is the list's.
	popup.ApplyAction(Action{Kind: ActionSelectionChanged, Index: whole - 1})
	frame := popup.Frame()
	b := Bounds(viewport, anchor, 0, frame.RowCount())
	popup.SetBounds(b)
	frame = popup.Frame()
	b = frame.Bounds()
	// A settled frame: the wash is measured after the 120 ms fade lands.
	frame.opened = time.Time{}

	fixed := fixedHeightBare()
	if want := fixed + whole*picker.rowH; b.H != want {
		t.Fatalf("capped height = %v, want %v", b.H, want)
	}
	listBottom := b.Y + picker.border + picker.padding + whole*picker.rowH
	if got, want := listBottom, b.Y+b.H-picker.border-picker.padding; got != want {
		t.Fatalf("list bottom = %v, panel's inner bottom = %v; they must be the same row boundary", got, want)
	}
	innerBottom := viewport.H - picker.windowInset

	for _, dark := range []bool{true, false} {
		dark := dark
		t.Run(map[bool]string{true: "dark", false: "light"}[dark], func(t *testing.T) {
			tt := ui.NewTesterWith(func() {
				// TODO(mygo 1.0): .Background(theme.Canvas(dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Canvas(dark)))
				Render(frame, nil)
			}, viewport.W, viewport.H, ui.TesterOptions{Dark: dark})
			tt.SetScale(2)
			for i := 0; i < 4; i++ {
				tt.Frame()
			}
			img := tt.Image()
			x := b.X + b.W/2
			wash := over(theme.RowSelected(dark), theme.Paper(dark))
			// The last whole row, at its centre and one DIP above the row
			// boundary the panel ends on.
			for _, y := range []float32{listBottom - picker.rowH/2, listBottom - 1} {
				if got := dipPixel(img, x, y); !nearColor(got, wash, 2) {
					t.Fatalf("last row at %v = %+v, want its wash %+v; the row is cut", y, got, wash)
				}
			}
			// The padding between that row and the bottom hairline is the
			// panel's, not a half row's.
			if got := dipPixel(img, x, listBottom+picker.padding/2); !nearColor(got, theme.Paper(dark), 2) {
				t.Fatalf("padding under the last row = %+v, want paper %+v", got, theme.Paper(dark))
			}
			// The trigger line is still page, and so is the snapped-off band.
			lineMid := ui.Point{X: anchor.Line.X + anchor.Line.W/2, Y: anchor.Line.Y + anchor.Line.H/2}
			if got := dipPixel(img, lineMid.X, lineMid.Y); !nearColor(got, theme.Canvas(dark), 2) {
				t.Fatalf("the trigger line is covered: %+v, want page %+v", got, theme.Canvas(dark))
			}
			if got := dipPixel(img, x, (b.Y+b.H+innerBottom)/2); nearColor(got, theme.Paper(dark), 2) {
				t.Fatalf("the snapped-off band is panel paper %+v; it belongs to the page", got)
			}
		})
	}
}

// TestCappedPanelAboveKeepsTheNearestEdge: flipped above the line, the panel's
// bottom is the nearest edge and the window would clip the far one, so the
// snap keeps the bottom edge where the flip put it (4 DIP outside the line) and
// shortens the panel from the top. The row at the trigger side ends on that
// bottom edge, whole.
func TestCappedPanelAboveKeepsTheNearestEdge(t *testing.T) {
	window := ui.Rect{W: 900, H: 300}
	anchor := triggerAnchor(100, 250)
	b := Bounds(window, anchor, 0, 8)
	if b.Y+b.H > anchor.Line.Y-picker.anchorGap {
		t.Fatalf("panel %+v does not sit above the line %+v", b, anchor.Line)
	}
	if got, want := b.Y+b.H, anchor.Line.Y-picker.anchorGap; got != want {
		t.Fatalf("panel's nearest edge = %v, want the line's edge %v", got, want)
	}
	fixed := fixedHeightBare()
	whole := int((b.H - fixed) / picker.rowH)
	if whole < 1 || b.H != fixed+float32(whole)*picker.rowH {
		t.Fatalf("flipped height %v is not fixed %v + whole rows (%.2f rows)", b.H, fixed, (b.H-fixed)/picker.rowH)
	}
	if got, want := listHeight(b.H, 8), float32(whole)*picker.rowH; got != want {
		t.Fatalf("flipped list height = %v, want %d whole rows = %v", got, whole, want)
	}
	if b.Y < window.Y+picker.windowInset {
		t.Fatalf("flipped panel %+v leaves the window at its far edge", b)
	}
}

// TestNeitherSideFitsKeepsTheLineVisible: when the window cannot hold even one
// row clear of the line, the panel leaves the window on its far edge instead of
// sliding over the line. Covering the line being typed is the one thing the
// fallback may not do.
func TestNeitherSideFitsKeepsTheLineVisible(t *testing.T) {
	window := ui.Rect{W: 900, H: 80}
	anchor := triggerAnchor(100, 30)
	b := Bounds(window, anchor, 0, 2)
	if rectsIntersect(b, anchor.Line) || rectsIntersect(b, anchor.Token) {
		t.Fatalf("degenerate panel %+v covers the line %+v", b, anchor.Line)
	}
	if b.H != minPanelHeight() {
		t.Fatalf("degenerate panel height = %v, want the minimum %v", b.H, minPanelHeight())
	}
	if b.Y < anchor.Line.Y+anchor.Line.H+picker.anchorGap {
		t.Fatalf("degenerate panel %+v does not clear the line %+v", b, anchor.Line)
	}
}

// TestBoundsSpillPastThePage: §24j, the clamp is the window's, not the page
// card's. A trigger within 40 DIP of the page's right edge may put the panel
// over the canvas beside the page, as long as it still clears the anchor.
func TestBoundsSpillPastThePage(t *testing.T) {
	window := ui.Rect{W: 1200, H: 800}
	page := ui.Rect{X: 220, Y: 60, W: 700, H: 700}
	anchor := Anchor{
		Token: ui.Rect{X: page.X + page.W - 40, Y: 300, W: 30, H: 18},
		Line:  ui.Rect{X: page.X, Y: 294, W: page.W, H: 30},
	}
	b := Bounds(window, anchor, 0, 2)
	if b.X+b.W <= page.X+page.W {
		t.Fatalf("panel %+v stays inside the page %+v; the window has room beside it", b, page)
	}
	if rectsIntersect(b, anchor.Token) {
		t.Fatalf("spilled panel %+v covers the anchor %+v", b, anchor.Token)
	}
}

func rectsIntersect(a, b ui.Rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

func absF(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func suggestions(n int) []Suggestion {
	out := make([]Suggestion, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, Suggestion{
			Target: "Projects/Note " + string(rune('A'+i)) + ".md",
			Title:  "Note " + string(rune('A'+i)),
		})
	}
	return out
}

func showPicker(t *testing.T, dark bool, items []Suggestion, selected int, query string, viewport, caret ui.Rect) (*ui.Tester, ui.Rect, *[]Action) {
	t.Helper()
	var popup Popup
	popup.Replace(query, 0, len(query), items)
	if selected > 0 && len(items) > 0 {
		popup.ApplyAction(Action{Kind: ActionSelectionChanged, Index: selected})
	}
	frame := popup.Frame()
	bounds := Bounds(viewport, Anchor{Token: caret}, 0, frame.RowCount())
	popup.SetBounds(bounds)
	frame = popup.Frame()
	// A settled frame: the fade has already landed, so measurement is not
	// taken at partial opacity.
	frame.opened = time.Time{}
	actions := &[]Action{}
	tt := ui.NewTesterWith(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Canvas(dark)))
		Render(frame, func(a Action) { *actions = append(*actions, a) })
	}, viewport.W, viewport.H, ui.TesterOptions{Dark: dark})
	tt.SetScale(2)
	tt.Frame()
	tt.Frame()
	return tt, bounds, actions
}

func dipPixel(img *image.RGBA, x, y float32) style.Color {
	return pixel(img, int(x*2), int(y*2))
}

func pixel(img *image.RGBA, x, y int) style.Color {
	c := img.RGBAAt(x, y)
	return style.RGB(c.R, c.G, c.B)
}

func over(fg, bg style.Color) style.Color {
	a := float32(fg.A) / 255
	channel := func(f, b uint8) uint8 {
		return uint8(float32(f)*a + float32(b)*(1-a) + .5)
	}
	return style.RGB(channel(fg.R, bg.R), channel(fg.G, bg.G), channel(fg.B, bg.B))
}

func nearColor(a, b style.Color, tolerance int) bool {
	near := func(x, y uint8) bool {
		d := int(x) - int(y)
		return d >= -tolerance && d <= tolerance
	}
	return near(a.R, b.R) && near(a.G, b.G) && near(a.B, b.B)
}

// TestScrollLaneBelongsToOverflowOnly: six rows fit the panel, so the list
// neither hides content nor asks for a lane; eight rows in a short window do,
// and the reveal puts the selected row in view. The bar itself is the scroll
// indicator's window, not a permanent track.
func TestScrollLaneBelongsToOverflowOnly(t *testing.T) {
	fitting := func() *pickerRuntime {
		var popup Popup
		popup.Replace("note", 0, 4, suggestions(6))
		frame := popup.Frame()
		popup.SetBounds(Bounds(ui.Rect{W: 900, H: 700}, Anchor{Token: ui.Rect{X: 100, Y: 100, W: 2, H: 18}}, 0, frame.RowCount()))
		frame = popup.Frame()
		tt := ui.NewTesterWith(func() { Render(frame, nil) }, 900, 700, ui.TesterOptions{})
		for i := 0; i < 3; i++ {
			tt.Frame()
		}
		return frame.runtime
	}
	if rt := fitting(); rt.scroll.MaxY() != 0 || rt.scroll.Y() != 0 {
		t.Fatalf("a fitting list scrolls: Y %v MaxY %v", rt.scroll.Y(), rt.scroll.MaxY())
	}

	var popup Popup
	popup.Replace("note", 0, 4, suggestions(8))
	popup.ApplyAction(Action{Kind: ActionSelectionChanged, Index: 7})
	frame := popup.Frame()
	popup.SetBounds(Bounds(ui.Rect{W: 900, H: 260}, Anchor{Token: ui.Rect{X: 100, Y: 100, W: 2, H: 18}}, 0, frame.RowCount()))
	frame = popup.Frame()
	tt := ui.NewTesterWith(func() { Render(frame, nil) }, 900, 260, ui.TesterOptions{})
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	rt := frame.runtime
	if rt.scroll.MaxY() <= 0 || rt.scroll.Y() <= 0 {
		t.Fatalf("an overflowing list did not scroll to the selected row: Y %v MaxY %v", rt.scroll.Y(), rt.scroll.MaxY())
	}
	if rt.indicator.Remaining(time.Unix(1_000_000, 0)) <= 0 {
		t.Fatal("a programmatic scroll did not open the scroll indicator's window")
	}
}

// TestHitTestFollowsTheScrolledRows: a press on the top visible row resolves
// to the row the scroll put there, not to row 0 of the content.
func TestHitTestFollowsTheScrolledRows(t *testing.T) {
	var popup Popup
	popup.Replace("note", 0, 4, suggestions(8))
	popup.SetBounds(Bounds(ui.Rect{W: 900, H: 260}, Anchor{Token: ui.Rect{X: 100, Y: 100, W: 2, H: 18}}, 0, 8))
	frame := popup.Frame()
	// Scroll the list by two rows, then let a frame lay it out: a
	// ScrollState holds a requested offset until its container reads it.
	frame.runtime.scroll.ScrollTo(0, 2*picker.rowH)
	tt := ui.NewTesterWith(func() { Render(frame, nil) }, 900, 260, ui.TesterOptions{})
	for i := 0; i < 2; i++ {
		tt.Frame()
	}
	top := frame.bounds.Y + picker.padding
	i, ok := popup.HitTest(frame.bounds.X+40, top+picker.rowH/2)
	if !ok || i != 2 {
		t.Fatalf("top visible row hit = %d, %v; want 2", i, ok)
	}
	if i, ok := popup.HitTest(frame.bounds.X+40, top+6*picker.rowH+picker.rowH/2); ok {
		t.Fatalf("a press below the content hit row %d", i)
	}
}

// TestRowAnatomySeparatesIndicatorAndText measures the row's three parts
// rather than trusting the tokens: the 24 DIP tile starts at the row's 8 DIP
// pad, the title starts one explicit 8 DIP gap after the tile, and the glyph
// keeps its 5 DIP inset inside the tile. The old row's 2 DIP was the leftover
// of centring a 14 DIP glyph in an 18 DIP slot.
func TestRowAnatomySeparatesIndicatorAndText(t *testing.T) {
	tt, bounds, _ := showPicker(t, true, suggestions(3), 0, "note", ui.Rect{W: 900, H: 700}, ui.Rect{X: 100, Y: 100, W: 40, H: 18})
	title, ok := tt.Find("Note A")
	if !ok {
		t.Fatalf("the first title is missing: %q", tt.Texts())
	}
	tileX := bounds.X + picker.border + picker.padding + picker.rowPadX
	tileRight := tileX + picker.indicatorSize
	titleX := title.X
	if got := titleX - tileRight; got != picker.indicatorGap {
		t.Fatalf("tile to title = %v, want the explicit gap %v", got, picker.indicatorGap)
	}
	glyphInset := (picker.indicatorSize - picker.iconSize) / 2
	glyphRight := tileX + glyphInset + picker.iconSize
	if got := titleX - glyphRight; got != picker.indicatorGap+glyphInset {
		t.Fatalf("glyph edge to title = %v, want gap %v + the tile's %v inset", got, picker.indicatorGap, glyphInset)
	}
	rowMid := bounds.Y + picker.border + picker.padding + picker.rowH/2
	if got, want := dipPixel(tt.Image(), tileX+3, rowMid), theme.Slot(true); !nearColor(got, want, 2) {
		t.Fatalf("indicator tile fill = %+v, want theme.Slot %+v", got, want)
	}
}

// TestImageIndicatorPutsTheThumbnailInTheSameTile: a ready picture replaces
// the glyph inside the 24/r6 tile, at the tile's own edge, without changing
// the row's geometry.
func TestImageIndicatorPutsTheThumbnailInTheSameTile(t *testing.T) {
	const edge = 16
	img := image.NewRGBA(image.Rect(0, 0, edge, edge))
	for y := 0; y < edge; y++ {
		for x := 0; x < edge; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 220, G: 40, B: 30, A: 255})
		}
	}
	items := []Suggestion{{Target: "Assets/diagram.png", Title: "diagram", Thumbnail: ui.NewBitmap(img)}}
	tt, bounds, _ := showPicker(t, true, items, 0, "diagram", ui.Rect{W: 900, H: 700}, ui.Rect{X: 100, Y: 100, W: 40, H: 18})
	tileX := bounds.X + picker.border + picker.padding + picker.rowPadX
	rowMid := bounds.Y + picker.border + picker.padding + picker.rowH/2
	got := dipPixel(tt.Image(), tileX+picker.indicatorSize/2, rowMid)
	if !nearColor(got, style.RGB(220, 40, 30), 8) {
		t.Fatalf("thumbnail tile centre = %+v, want the picture", got)
	}
}

// livePicker renders a popup whose dispatch loops back into it, the way the
// editor host's does, so hover, pointer moves and keys act on one state
// machine rather than on a frozen snapshot.
func livePicker(t *testing.T, items []Suggestion) (*ui.Tester, *Popup) {
	t.Helper()
	viewport := ui.Rect{W: 900, H: 700}
	popup := &Popup{}
	popup.Replace("note", 0, 4, items)
	popup.state.opened = time.Time{}
	popup.SetBounds(Bounds(viewport, triggerAnchor(100, 100), 0, popup.Frame().RowCount()))
	apply := func(a Action) { popup.ApplyAction(a) }
	tt := ui.NewTesterWith(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Canvas(true)))
		Render(popup.Frame(), apply)
	}, viewport.W, viewport.H, ui.TesterOptions{Dark: true})
	tt.SetScale(2)
	frames(tt)
	return tt, popup
}

func frames(tt *ui.Tester) {
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
}

// TestKeyboardSelectionSurvivesAStillPointer is the input-ownership rule: the
// selection is one value, and the pointer only moves it when the pointer
// actually moves. A key press parks the pointer's claim; a hover left where it
// was cannot steal the row back on the next frame.
func TestKeyboardSelectionSurvivesAStillPointer(t *testing.T) {
	tt, popup := livePicker(t, suggestions(5))
	b := popup.Frame().Bounds()
	rowY := func(i int) float32 {
		return b.Y + picker.border + picker.padding + float32(i)*picker.rowH + picker.rowH/2
	}

	// A pointer move is the pointer's own navigation.
	tt.MoveTo(ui.Point{X: b.X + 40, Y: rowY(2)})
	frames(tt)
	if got := popup.Frame().Selected(); got != 2 {
		t.Fatalf("the pointer's move selected row %d, want 2", got)
	}

	// Two keys move the selection while the pointer stands still. The still
	// hover must not pull it back.
	popup.HandleKey(input.KeyEvent{Key: input.KeyDown})
	popup.HandleKey(input.KeyEvent{Key: input.KeyDown})
	frames(tt)
	if got := popup.Frame().Selected(); got != 4 {
		t.Fatalf("a still hover stole the keyboard's row: selected %d, want 4", got)
	}
	if popup.Frame().PointerClaims() {
		t.Fatal("a key press left the pointer's claim open")
	}

	// A real move claims again; the next key continues from the pointer's row.
	tt.MoveTo(ui.Point{X: b.X + 40, Y: rowY(1)})
	frames(tt)
	if got := popup.Frame().Selected(); got != 1 {
		t.Fatalf("the pointer's second move selected row %d, want 1", got)
	}
	popup.HandleKey(input.KeyEvent{Key: input.KeyDown})
	frames(tt)
	if got := popup.Frame().Selected(); got != 2 {
		t.Fatalf("after the pointer's row, the key went to %d, want 2", got)
	}
}
