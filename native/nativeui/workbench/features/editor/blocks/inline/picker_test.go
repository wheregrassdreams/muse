package inlineui

import (
	"image"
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

// TestBoundsFrameACrossedEdgeEqually: a panel that would cross an axis is
// centred on it, so both margins are one number; the ordinary placement still
// follows the caret.
func TestBoundsFrameACrossedEdgeEqually(t *testing.T) {
	viewport := ui.Rect{W: 500, H: 400}
	caret := ui.Rect{X: 400, Y: 100, W: 2, H: 18}
	b := Bounds(viewport, caret, 0, 2)
	if got, want := b.X, (float32(500)-b.W)/2; got != want {
		t.Fatalf("crossed right edge: x = %v, want the equal-margin %v", got, want)
	}
	if b.X-viewport.X != viewport.W-(b.X+b.W) {
		t.Fatalf("right-edge margins differ: left %v right %v", b.X-viewport.X, viewport.W-(b.X+b.W))
	}

	tall := ui.Rect{W: 900, H: 260}
	b = Bounds(tall, ui.Rect{X: 100, Y: 100, W: 2, H: 18}, 0, 8)
	if b.Y-tall.Y != tall.H-(b.Y+b.H) {
		t.Fatalf("crossed bottom edge: top margin %v bottom margin %v", b.Y-tall.Y, tall.H-(b.Y+b.H))
	}

	b = Bounds(ui.Rect{W: 900, H: 700}, ui.Rect{X: 100, Y: 100, W: 2, H: 18}, 0, 2)
	if b.X != 100 || b.Y != 124 {
		t.Fatalf("ordinary placement = %v,%v, want the caret's 100,124", b.X, b.Y)
	}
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
