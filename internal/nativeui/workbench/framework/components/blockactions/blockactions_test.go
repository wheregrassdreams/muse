package blockactions

import (
	"image"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/actionbutton"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// The block sits at a known place on the page, so the row of buttons has
// somewhere exact to land: three 24 DIP buttons, 4 DIPs apart, 8 DIPs in from
// its top-right corner.
var block = ui.Rect{X: 20, Y: 20, W: 200, H: 100}

func testActions(ran *[]string) []Action {
	return []Action{
		{ID: "more", Label: "More", Icon: icons.More(), Run: func() { *ran = append(*ran, "more") }},
		{ID: "duplicate", Label: "Duplicate", Icon: icons.WindowRestore(), Run: func() { *ran = append(*ran, "duplicate") }},
		{ID: "delete", Label: "Delete", Icon: icons.TrashOpen(), Danger: true, Run: func() { *ran = append(*ran, "delete") }},
	}
}

func render(t *testing.T, m Model) (*ui.Tester, *image.RGBA) {
	t.Helper()
	return renderOn(t, theme.Canvas(false), m)
}

// renderOn draws the row over a known backdrop, so a frosted row's pixels can
// be read against the colour it covers.
func renderOn(t *testing.T, backdrop ui.Color, m Model) (*ui.Tester, *image.RGBA) {
	t.Helper()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, ui.LightTheme()).Fill().Background(backdrop).Children(func() {
			Render(c, m)
		})
	}, 400, 300)
	tt.SetScale(1)
	return tt, tt.Image()
}

func pixel(img *image.RGBA, x, y int) ui.Color {
	c := img.RGBAAt(x, y)
	return ui.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

func TestActionsSitInOneRightAlignedRow(t *testing.T) {
	var ran []string
	tt, _ := render(t, Model{Bounds: block, Actions: testActions(&ran), Visible: true})

	// Listed right to left: More is the rightmost, 8 DIPs in from the block's
	// right edge, then each next button 28 DIPs (the 24 DIP button and the 4
	// DIP gap) further left.
	for i, action := range testActions(&ran) {
		rect, ok := tt.Find(action.Label)
		if !ok {
			t.Fatalf("action %q is missing; labels=%v", action.Label, tt.Texts())
		}
		wantX := block.X + block.W - DefaultPadding - float32(i+1)*actionbutton.DefaultSize - float32(i)*Gap
		want := ui.Rect{X: wantX, Y: block.Y + DefaultPadding, W: actionbutton.DefaultSize, H: actionbutton.DefaultSize}
		if rect != want {
			t.Fatalf("action %d (%q) = %+v, want %+v", i, action.Label, rect, want)
		}
		if rect.Y+rect.H > block.Y+block.H {
			t.Fatalf("action %q hangs below the block: %+v", action.Label, rect)
		}
	}
}

func TestEachClickRunsItsOwnAction(t *testing.T) {
	var ran []string
	tt, _ := render(t, Model{Bounds: block, Actions: testActions(&ran), Visible: true})
	for _, label := range []string{"More", "Duplicate", "Delete"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
	}
	want := []string{"more", "duplicate", "delete"}
	if !reflect.DeepEqual(ran, want) {
		t.Fatalf("actions ran %v, want %v", ran, want)
	}
}

func TestRenderReportsItsClicks(t *testing.T) {
	var ran []string
	var reported []bool
	m := Model{Bounds: block, Actions: testActions(&ran), Visible: true}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, ui.LightTheme()).Fill().Background(theme.Canvas(false)).Children(func() {
			reported = append(reported, Render(c, m))
		})
	}, 400, 300)
	tt.SetScale(1)
	for _, clicked := range reported {
		if clicked {
			t.Fatal("Render reported a click before one happened")
		}
	}
	before := len(reported)
	if err := tt.Click("Duplicate"); err != nil {
		t.Fatal(err)
	}
	clicked := false
	for _, report := range reported[before:] {
		clicked = clicked || report
	}
	if !clicked {
		t.Fatal("Render did not report the click on the row")
	}
	if want := []string{"duplicate"}; !reflect.DeepEqual(ran, want) {
		t.Fatalf("actions ran %v, want %v", ran, want)
	}
}

func TestNothingIsDrawnWhenHiddenOrEmpty(t *testing.T) {
	cases := []struct {
		name  string
		model func(*[]string) Model
	}{
		{"hidden", func(ran *[]string) Model {
			return Model{Bounds: block, Actions: testActions(ran), Visible: false}
		}},
		{"no actions", func(*[]string) Model {
			return Model{Bounds: block, Visible: true}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var ran []string
			m := tc.model(&ran)
			tt, img := render(t, m)
			for _, action := range testActions(&ran) {
				if _, ok := tt.Find(action.Label); ok {
					t.Fatalf("the frame drew %q", action.Label)
				}
			}
			// Where the leftmost button would be, the page shows through.
			if got, want := pixel(img, int(block.X+block.W-DefaultPadding-3*actionbutton.DefaultSize-2*Gap+12), int(block.Y+DefaultPadding+15)), pixel(img, 5, 5); got != want {
				t.Fatalf("a button was painted while %s: %+v, want the page %+v", tc.name, got, want)
			}
			if len(ran) != 0 {
				t.Fatalf("actions ran while %s: %v", tc.name, ran)
			}
		})
	}
}

func TestDangerActionKeepsItsDangerInk(t *testing.T) {
	m := Model{Bounds: block, Visible: true, Actions: []Action{
		{ID: "delete", Label: "Delete", Icon: icons.CloseMark(), Danger: true},
	}}
	tt, img := render(t, m)
	rect, ok := tt.Find("Delete")
	if !ok {
		t.Fatal("the danger action is missing")
	}
	// The action's icon is an x, whose strokes cross at the button's centre.
	ink := pixel(img, int(rect.X+rect.W/2), int(rect.Y+rect.H/2))
	if ink.R < 200 || ink.G > 90 || ink.B > 90 {
		t.Fatalf("danger ink = %+v, want the theme's danger red", ink)
	}
}

func TestDarkUsesTheRaisedDarkSurface(t *testing.T) {
	var ran []string
	m := Model{Bounds: block, Visible: true, Dark: true, Actions: testActions(&ran)[2:]}
	tt, img := render(t, m)
	rect, ok := tt.Find("Delete")
	if !ok {
		t.Fatal("the dark action is missing")
	}
	// theme.Paper's raised dark surface at 72% over the light page is 96,
	// where the light paper would paint 245: the block's appearance wins.
	fill := pixel(img, int(rect.X)+6, int(rect.Y+rect.H/2))
	if fill.R < 90 || fill.R > 100 {
		t.Fatalf("dark fill = %+v, want the raised dark paper (96)", fill)
	}
}

func TestPlateIsHandedToEveryButton(t *testing.T) {
	var ran []string
	red := ui.RGB(255, 0, 0)
	tt, img := renderOn(t, red, Model{
		Bounds: block, Visible: true, Actions: testActions(&ran), Plate: actionbutton.PlateMedia,
	})
	// The over-media plate is black 62 % over the red, so every button's fill
	// is the same fixed value rather than the page's paper blend.
	want := ui.RGBA(0, 0, 0, actionbutton.MediaFillOpacity).Over(red)
	for _, action := range testActions(&ran) {
		rect, ok := tt.Find(action.Label)
		if !ok {
			t.Fatalf("action %q is missing", action.Label)
		}
		got := pixel(img, int(rect.X)+4, int(rect.Y+rect.H/2))
		if got != want {
			t.Fatalf("%s fill = %+v, want the media plate %+v", action.Label, got, want)
		}
	}
}

func TestATextChipSitsInTheSameRow(t *testing.T) {
	var ran []string
	actions := []Action{
		{ID: "fullscreen", Label: "Preview Diagram", Icon: icons.Fullscreen(), Run: func() { ran = append(ran, "preview") }},
		{ID: "source", Label: "Show source", Text: "Source", Run: func() { ran = append(ran, "source") }},
	}
	tt, _ := render(t, Model{Bounds: block, Actions: actions, Visible: true})
	preview, ok := tt.Find("Preview Diagram")
	if !ok {
		t.Fatal("the mark is missing")
	}
	source, ok := tt.Find("Show source")
	if !ok {
		t.Fatalf("the chip is missing; labels=%v", tt.Texts())
	}
	if source.H != actionbutton.DefaultSize {
		t.Fatalf("chip height = %v, want the row's %v", source.H, actionbutton.DefaultSize)
	}
	if source.X+source.W+Gap != preview.X {
		t.Fatalf("chip ends at %v and the mark starts at %v, want a %v gap", source.X+source.W, preview.X, Gap)
	}
	if preview.X+preview.W != block.X+block.W-DefaultPadding {
		t.Fatalf("the row ends at %v, want the block's top-right inset", preview.X+preview.W)
	}
	if err := tt.Click("Show source"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ran, []string{"source"}) {
		t.Fatalf("actions ran %v, want the chip's own action", ran)
	}
}
