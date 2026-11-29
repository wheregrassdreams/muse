package blockactions

import (
	"image"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
	"muse/nativeui/workbench/framework/components/actionbutton"
	"muse/nativeui/workbench/framework/components/icons"
	"muse/theme"
)

// The block sits at a known place on the page, so the row of buttons has
// somewhere exact to land: three 30 DIP buttons, 6 DIPs apart, 8 DIPs in from
// its top-right corner.
var block = ui.Rect{X: 20, Y: 20, W: 200, H: 100}

func testActions(ran *[]string) []Action {
	return []Action{
		{ID: "more", Label: "More", Icon: icons.Fine("ellipsis"), Run: func() { *ran = append(*ran, "more") }},
		{ID: "duplicate", Label: "Duplicate", Icon: icons.Fine("copy"), Run: func() { *ran = append(*ran, "duplicate") }},
		{ID: "delete", Label: "Delete", Icon: icons.Fine("trash-2"), Danger: true, Run: func() { *ran = append(*ran, "delete") }},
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
	// right edge, then each next button 36 DIPs (the 30 DIP button and the 6
	// DIP gap) further left.
	for i, action := range testActions(&ran) {
		rect, ok := tt.Find(action.Label)
		if !ok {
			t.Fatalf("action %q is missing; labels=%v", action.Label, tt.Texts())
		}
		wantX := block.X + block.W - DefaultPadding - float32(i+1)*30 - float32(i)*Gap
		want := ui.Rect{X: wantX, Y: block.Y + DefaultPadding, W: 30, H: 30}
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
			if got, want := pixel(img, int(block.X+block.W-DefaultPadding-3*30-2*Gap+15), int(block.Y+DefaultPadding+15)), pixel(img, 5, 5); got != want {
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
		{ID: "delete", Label: "Delete", Icon: icons.Fine("x"), Danger: true},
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

func TestFrostIsHandedToEveryButton(t *testing.T) {
	var ran []string
	red := ui.RGB(255, 0, 0)
	tt, img := renderOn(t, red, Model{
		Bounds: block, Visible: true, Actions: testActions(&ran), Frost: actionbutton.FrostRegular,
	})
	paper := theme.Paper(false)
	blend := func(fg, bg uint8) uint8 {
		return uint8(float32(fg)*actionbutton.FillOpacity + float32(bg)*(1-actionbutton.FillOpacity) + .5)
	}
	plain := ui.RGB(blend(paper.R, 255), blend(paper.G, 0), blend(paper.B, 0))
	for _, action := range testActions(&ran) {
		rect, ok := tt.Find(action.Label)
		if !ok {
			t.Fatalf("action %q is missing", action.Label)
		}
		// Five DIPs in from the button's left edge, clear of the icon.
		got := pixel(img, int(rect.X)+5, int(rect.Y+rect.H/2))
		if got == plain {
			t.Fatalf("%s fill = %+v, the plain paper blend: the row did not forward Frost", action.Label, got)
		}
		// Glass tones the red up, where the paper at 72% would only let it
		// through at 181.
		if got.G < 195 || got.G > 235 {
			t.Fatalf("%s fill = %+v, want the red toned to about 211 under glass", action.Label, got)
		}
	}
}
