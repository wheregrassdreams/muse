package inlineui

import (
	"image"
	"image/color"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/text/input"
	"muse/locales"
	componenticons "muse/nativeui/workbench/framework/components/icons"
	"muse/theme"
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
	tt.ClickAt(bounds.X+2, bounds.Y+picker.padding+picker.rowH/2)
	tt.Frame()
	for _, action := range *actions {
		if action.Kind == ActionAccept || action.Kind == ActionCreate {
			t.Fatalf("a click on the panel's padding accepted: %+v", action)
		}
	}
	tt.ClickAt(bounds.X+bounds.W/2, bounds.Y+picker.padding+picker.rowH/2)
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
	popup.SetBounds(Bounds(ui.Rect{W: 900, H: 700}, ui.Rect{X: 100, Y: 100, W: 2, H: 18}, 0, frame.RowCount()))
	frame = popup.Frame()
	frame.opened = time.Now().Add(-time.Hour)
	var actions []Action
	tt := ui.NewTesterWith(func(c *ui.Context) {
		ui.Box(c).Fill().Background(theme.Canvas(true))
		Render(c, frame, func(a Action) { actions = append(actions, a) })
	}, 900, 700, ui.TesterOptions{Dark: true})
	tt.Frame()
	if !tt.HasText(locales.EditorLinkSuggestionCreate("Rendering Notes")) {
		t.Fatalf("create row is missing: %q", tt.Texts())
	}
	bounds := frame.bounds
	tt.ClickAt(bounds.X+bounds.W/2, bounds.Y+picker.padding+picker.rowH/2)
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

// TestFadeInEndpoints pins the only motion: 0 to 1 over 120 ms, with Reduce
// Motion settling at 1 and no transform anywhere in the pose.
func TestFadeInEndpoints(t *testing.T) {
	if pickerFadeIn != 120*time.Millisecond {
		t.Fatalf("fade = %v, want 120ms", pickerFadeIn)
	}
	if got := pickerOpacity(0, false); got != 0 {
		t.Fatalf("fade at 0 = %v, want 0", got)
	}
	if got := pickerOpacity(pickerFadeIn/2, false); got <= 0 || got >= 1 {
		t.Fatalf("fade at half = %v, want between 0 and 1", got)
	}
	if got := pickerOpacity(pickerFadeIn, false); got != 1 {
		t.Fatalf("fade at 120ms = %v, want 1", got)
	}
	if got := pickerOpacity(time.Millisecond, true); got != 1 {
		t.Fatalf("reduce-motion fade = %v, want 1", got)
	}
}

// TestBoundsStayOutsideTheAnchor is §24i: the panel is placed outside the
// token's rectangle, below when there is room and above when there is not, and
// the two rectangles never intersect. The anchor is the trigger's rect, not
// the line's.
func TestBoundsStayOutsideTheAnchor(t *testing.T) {
	window := ui.Rect{W: 900, H: 700}
	for _, tc := range []struct {
		name   string
		anchor ui.Rect
	}{
		{"near the top, below", ui.Rect{X: 100, Y: 20, W: 40, H: 18}},
		{"near the bottom, above", ui.Rect{X: 100, Y: 650, W: 40, H: 18}},
		{"near the right, clamped", ui.Rect{X: 850, Y: 300, W: 30, H: 18}},
		{"after one line of caret movement", ui.Rect{X: 100, Y: 140, W: 40, H: 18}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := Bounds(window, tc.anchor, 0, 2)
			if rectsIntersect(b, tc.anchor) {
				t.Fatalf("panel %+v intersects the anchor %+v", b, tc.anchor)
			}
			if tc.anchor.Y < 300 {
				if b.Y < tc.anchor.Y+tc.anchor.H+picker.anchorGap {
					t.Fatalf("panel %+v does not sit below the anchor %+v", b, tc.anchor)
				}
			}
		})
	}

	// The right-edge panel is clamped to the window rather than centred on
	// the crossed axis: centring would move it away from the token.
	right := ui.Rect{X: 850, Y: 300, W: 30, H: 18}
	b := Bounds(window, right, 0, 2)
	if got, want := b.X+b.W, window.W-picker.windowInset; got != want {
		t.Fatalf("right-edge panel ends at %v, want the window inset %v", got, want)
	}

	// A caret one line lower moves the panel by that line, not by a re-open.
	first := Bounds(window, ui.Rect{X: 100, Y: 100, W: 40, H: 18}, 0, 2)
	second := Bounds(window, ui.Rect{X: 100, Y: 140, W: 40, H: 18}, 0, 2)
	if got, want := second.Y-first.Y, float32(40); got != want {
		t.Fatalf("panel moved %v for a one-line caret move, want %v", got, want)
	}
}

// TestBoundsSpillPastThePage: §24j, the clamp is the window's, not the page
// card's. A trigger within 40 DIP of the page's right edge may put the panel
// over the canvas beside the page, as long as it still clears the anchor.
func TestBoundsSpillPastThePage(t *testing.T) {
	window := ui.Rect{W: 1200, H: 800}
	page := ui.Rect{X: 220, Y: 60, W: 700, H: 700}
	anchor := ui.Rect{X: page.X + page.W - 40, Y: 300, W: 30, H: 18}
	b := Bounds(window, anchor, 0, 2)
	if b.X+b.W <= page.X+page.W {
		t.Fatalf("panel %+v stays inside the page %+v; the window has room beside it", b, page)
	}
	if rectsIntersect(b, anchor) {
		t.Fatalf("spilled panel %+v covers the anchor %+v", b, anchor)
	}
}

func rectsIntersect(a, b ui.Rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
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
	bounds := Bounds(viewport, caret, 0, frame.RowCount())
	popup.SetBounds(bounds)
	frame = popup.Frame()
	// A settled frame: the fade has already landed, so measurement is not
	// taken at partial opacity.
	frame.opened = time.Now().Add(-time.Hour)
	actions := &[]Action{}
	tt := ui.NewTesterWith(func(c *ui.Context) {
		ui.Box(c).Fill().Background(theme.Canvas(dark))
		Render(c, frame, func(a Action) { *actions = append(*actions, a) })
	}, int(viewport.W), int(viewport.H), ui.TesterOptions{Dark: dark})
	tt.SetScale(2)
	tt.Frame()
	tt.Frame()
	return tt, bounds, actions
}

func dipPixel(img *image.RGBA, x, y float32) ui.Color {
	return pixel(img, int(x*2), int(y*2))
}

func pixel(img *image.RGBA, x, y int) ui.Color {
	c := img.RGBAAt(x, y)
	return ui.RGB(c.R, c.G, c.B)
}

func over(fg, bg ui.Color) ui.Color {
	a := float32(fg.A) / 255
	channel := func(f, b uint8) uint8 {
		return uint8(float32(f)*a + float32(b)*(1-a) + .5)
	}
	return ui.RGB(channel(fg.R, bg.R), channel(fg.G, bg.G), channel(fg.B, bg.B))
}

func nearColor(a, b ui.Color, tolerance int) bool {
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
		popup.SetBounds(Bounds(ui.Rect{W: 900, H: 700}, ui.Rect{X: 100, Y: 100, W: 2, H: 18}, 0, frame.RowCount()))
		frame = popup.Frame()
		tt := ui.NewTesterWith(func(c *ui.Context) { Render(c, frame, nil) }, 900, 700, ui.TesterOptions{})
		for i := 0; i < 3; i++ {
			tt.Frame()
		}
		return frame.runtime
	}
	if rt := fitting(); rt.scroll.MaxY != 0 || rt.scroll.Y != 0 {
		t.Fatalf("a fitting list scrolls: Y %v MaxY %v", rt.scroll.Y, rt.scroll.MaxY)
	}

	var popup Popup
	popup.Replace("note", 0, 4, suggestions(8))
	popup.ApplyAction(Action{Kind: ActionSelectionChanged, Index: 7})
	frame := popup.Frame()
	popup.SetBounds(Bounds(ui.Rect{W: 900, H: 260}, ui.Rect{X: 100, Y: 100, W: 2, H: 18}, 0, frame.RowCount()))
	frame = popup.Frame()
	tt := ui.NewTesterWith(func(c *ui.Context) { Render(c, frame, nil) }, 900, 260, ui.TesterOptions{})
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	rt := frame.runtime
	if rt.scroll.MaxY <= 0 || rt.scroll.Y <= 0 {
		t.Fatalf("an overflowing list did not scroll to the selected row: Y %v MaxY %v", rt.scroll.Y, rt.scroll.MaxY)
	}
	if rt.indicator.Remaining(time.Now()) <= 0 {
		t.Fatal("a programmatic scroll did not open the scroll indicator's window")
	}
}

// TestHitTestFollowsTheScrolledRows: a press on the top visible row resolves
// to the row the scroll put there, not to row 0 of the content.
func TestHitTestFollowsTheScrolledRows(t *testing.T) {
	var popup Popup
	popup.Replace("note", 0, 4, suggestions(8))
	popup.SetBounds(Bounds(ui.Rect{W: 900, H: 260}, ui.Rect{X: 100, Y: 100, W: 2, H: 18}, 0, 8))
	frame := popup.Frame()
	frame.runtime.scroll.Y = 2 * picker.rowH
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
	if !nearColor(got, ui.RGB(220, 40, 30), 8) {
		t.Fatalf("thumbnail tile centre = %+v, want the picture", got)
	}
}
