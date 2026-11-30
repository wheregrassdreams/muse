package actionbutton

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	"muse/nativeui/workbench/framework/components/icons"
	"muse/theme"
)

// The button is drawn at a known spot on a grey page at scale 1, so a test
// can name the pixels it means: (20, 20) is the square's top-left corner and
// (35, 35) its middle.
const (
	buttonX float32 = 20
	buttonY float32 = 20
	buttonW float32 = 30
)

// render draws one button over the light canvas, the grey page the editor's
// paper sits on.
func render(t *testing.T, m Model) (*ui.Tester, *image.RGBA) {
	t.Helper()
	return renderOn(t, ui.LightTheme(), m)
}

func renderOn(t *testing.T, appearance *ui.Theme, m Model) (*ui.Tester, *image.RGBA) {
	t.Helper()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appearance).Fill().Background(theme.Canvas(appearance.Dark)).Children(func() {
			Render(c, m).Absolute().Left(buttonX).Top(buttonY)
		})
	}, 120, 120)
	tt.SetScale(1)
	return tt, tt.Image()
}

// renderOnBackground draws one button over a known backdrop, so a frosted
// button's pixel can be read against the colour it covers.
func renderOnBackground(t *testing.T, appearance *ui.Theme, backdrop ui.Color, m Model) (*ui.Tester, *image.RGBA) {
	t.Helper()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, appearance).Fill().Background(backdrop).Children(func() {
			Render(c, m).Absolute().Left(buttonX).Top(buttonY)
		})
	}, 120, 120)
	tt.SetScale(1)
	return tt, tt.Image()
}

func pixel(img *image.RGBA, x, y int) ui.Color {
	c := img.RGBAAt(x, y)
	return ui.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

// firstBrighter returns the first column of row whose red channel stands out
// from the page by at least 8: the fill, not the faint shadow around the
// rounded corner.
func firstBrighter(img *image.RGBA, row int, page ui.Color) int {
	for x := 0; x < img.Bounds().Dx(); x++ {
		if pixel(img, x, row).R >= page.R+8 {
			return x
		}
	}
	return -1
}

// inkBounds is the box of the icon's inked pixels inside the button, where
// "inked" means darker than the paper the icon is drawn on.
func inkBounds(img *image.RGBA, limit uint8) (minX, minY, maxX, maxY int, ok bool) {
	minX, minY, maxX, maxY = 1<<30, 1<<30, -1, -1
	for y := int(buttonY); y < int(buttonY+buttonW); y++ {
		for x := int(buttonX); x < int(buttonX+buttonW); x++ {
			if pixel(img, x, y).R < limit {
				minX, minY = min(minX, x), min(minY, y)
				maxX, maxY = max(maxX, x), max(maxY, y)
			}
		}
	}
	return minX, minY, maxX, maxY, maxX >= 0
}

func TestShapesPaintThePaperInsideAndThePageAtTheCorners(t *testing.T) {
	// A 30 DIP button is a 10 DIP-radius squircle or a 15 DIP-radius circle.
	// Two DIPs below its top, the corner's curve has opened to x=25 in the
	// first and to x=29 in the second (the toolkit's continuous corners make
	// the circle's shoulder a little rounder than a plain arc); a square with
	// no radius would fill from x=20.
	cases := []struct {
		name      string
		shape     Shape
		wantInset int
	}{
		{"squircle", Squircle, 25},
		{"circle", Circle, 29},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, img := render(t, Model{Key: tc.name, Label: "Shape", Shape: tc.shape})
			page := pixel(img, 5, 5)
			if got := pixel(img, int(buttonX), int(buttonY)); got != page {
				t.Fatalf("top-left corner = %+v, want the page %+v", got, page)
			}
			// theme.Paper is #fbfbfb: at 72% over the #e5e5e5 page it paints
			// 245, where an opaque paper would paint 251.
			if got := pixel(img, int(buttonX+buttonW/2), int(buttonY+buttonW/2)); got != ui.RGB(245, 245, 245) {
				t.Fatalf("centre = %+v, want the paper at 72%% (245, 245, 245)", got)
			}
			if got := firstBrighter(img, int(buttonY)+2, page); got != tc.wantInset {
				t.Fatalf("fill starts at x=%d two DIPs below the top, want x=%d", got, tc.wantInset)
			}
		})
	}
}

func TestIconSitsThinMutedAndCentred(t *testing.T) {
	_, img := render(t, Model{Key: "icon", Icon: icons.Fine("minus"), Label: "Minus"})
	minX, minY, maxX, maxY, ok := inkBounds(img, 210)
	if !ok {
		t.Fatal("the button painted no icon")
	}
	// Pixels cover [min, max+1), so the middle of the inked area is the
	// middle of the button: (35, 35).
	if cx, cy := float64(minX+maxX+1)/2, float64(minY+maxY+1)/2; cx != 35 || cy != 35 {
		t.Fatalf("icon centre = (%.1f, %.1f), want (35, 35)", cx, cy)
	}
	// Lucide's minus spans 14 of 24 units: 9.3 DIP of a 16 DIP icon.
	if w := maxX - minX + 1; w < 9 || w > 11 {
		t.Fatalf("icon width = %d DIP, want about 9 for a 16 DIP icon", w)
	}
	// A 1.5 DIP stroke at 16 DIP is one pixel wide: the two rows it covers
	// are each half inked.
	if h := maxY - minY + 1; h != 2 {
		t.Fatalf("icon stroke = %d rows, want the 2 rows of a one-pixel hairline", h)
	}
	// That half coverage is why the muted ink paints about 194 (42% black
	// over the 245 fill), where lucide's 2 DIP stroke would cover two thirds
	// of each row and paint about 176.
	c := pixel(img, minX+1, minY)
	if c.R != c.G || c.G != c.B {
		t.Fatalf("icon ink = %+v, want the theme's muted grey", c)
	}
	if c.R < 185 || c.R > 205 {
		t.Fatalf("icon ink = %d, want the muted grey of a thin, half-covered stroke (about 194)", c.R)
	}
}

func TestHoverLiftsTheFill(t *testing.T) {
	tt, rest := render(t, Model{Key: "hover", Label: "Hover"})
	page := pixel(rest, 5, 5)
	if got := pixel(rest, int(buttonX+buttonW/2), int(buttonY+buttonW/2)); got != ui.RGB(245, 245, 245) {
		t.Fatalf("resting fill = %+v, want 245", got)
	}

	tt.Move(buttonX+buttonW/2, buttonY+buttonW/2)
	tt.Frame()
	hover := tt.Image()
	if got := pixel(hover, int(buttonX+buttonW/2), int(buttonY+buttonW/2)); got != ui.RGB(248, 248, 248) {
		t.Fatalf("hovered fill = %+v, want the paper lifted to 88%% (248)", got)
	}
	if got := pixel(hover, int(buttonX), int(buttonY)); got != page {
		t.Fatalf("hovered top-left corner = %+v, want the page %+v: the shape must stay round", got, page)
	}
}

func TestSelectedTintsWithTheAccent(t *testing.T) {
	_, img := render(t, Model{Key: "selected", Label: "Selected", Icon: icons.Fine("x"), Selected: true})
	// The light theme's #2563eb at 12% over the #e5e5e5 page.
	if got := pixel(img, int(buttonX+buttonW/2)-7, int(buttonY+buttonW/2)); got != ui.RGB(205, 213, 230) {
		t.Fatalf("selected fill = %+v, want the accent's 12%% tint (205, 213, 230)", got)
	}
	ink := pixel(img, int(buttonX+buttonW/2), int(buttonY+buttonW/2))
	if ink.B < 200 || ink.R > 100 {
		t.Fatalf("selected ink = %+v, want the accent's blue", ink)
	}
}

func TestDangerUsesTheDangerInk(t *testing.T) {
	tt, img := render(t, Model{Key: "danger", Label: "Delete", Icon: icons.Fine("x"), Danger: true})
	ink := pixel(img, int(buttonX+buttonW/2), int(buttonY+buttonW/2))
	if ink.R < 200 || ink.G > 90 || ink.B > 90 {
		t.Fatalf("danger ink = %+v, want the theme's danger red", ink)
	}
	// At rest the paper keeps its colour; hover tints it with the danger hue.
	if got := pixel(img, int(buttonX+buttonW/2)-7, int(buttonY+buttonW/2)); got != ui.RGB(245, 245, 245) {
		t.Fatalf("resting danger fill = %+v, want the plain paper 245", got)
	}
	tt.Move(buttonX+buttonW/2, buttonY+buttonW/2)
	tt.Frame()
	hoverFill := pixel(tt.Image(), int(buttonX+buttonW/2)-7, int(buttonY+buttonW/2))
	if hoverFill.R <= hoverFill.G || hoverFill.G != hoverFill.B {
		t.Fatalf("hovered danger fill = %+v, want a red-tinted paper", hoverFill)
	}
}

func TestClickRunsOnClickOnce(t *testing.T) {
	clicks := 0
	tt, _ := render(t, Model{Key: "click", Label: "Close", Icon: icons.Fine("x"), OnClick: func() { clicks++ }})
	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	if clicks != 1 {
		t.Fatalf("a click on the icon ran OnClick %d times, want 1", clicks)
	}
	// The hit area is the whole square, not only the icon.
	tt.ClickAt(buttonX+buttonW-8, buttonY+buttonW/2)
	if clicks != 2 {
		t.Fatalf("a click on the button's fill ran OnClick %d times in total, want 2", clicks)
	}
}

func TestDarkLiftsThePaperOffTheBlock(t *testing.T) {
	_, img := renderOn(t, ui.DarkTheme(), Model{Key: "dark", Label: "Dark"})
	page := pixel(img, 5, 5)
	// theme.Canvas is #1e1e1e since the dark base was lifted so the paper has
	// something to stand against.
	if page != ui.RGB(30, 30, 30) {
		t.Fatalf("dark page = %+v, want #1e1e1e", page)
	}
	// theme.Paper's #202020 lifted 6% and drawn at 72% over the page.
	if got := pixel(img, int(buttonX+buttonW/2), int(buttonY+buttonW/2)); got != ui.RGB(40, 40, 40) {
		t.Fatalf("dark fill = %+v, want the raised dark paper (40, 40, 40)", got)
	}
	if got := pixel(img, int(buttonX), int(buttonY)); got != page {
		t.Fatalf("dark top-left corner = %+v, want the page %+v", got, page)
	}
}

func TestSizeDefaultsToThirty(t *testing.T) {
	for _, tc := range []struct{ dip, want float32 }{{0, 30}, {-4, 30}, {24, 24}} {
		if got := Size(tc.dip); got != tc.want {
			t.Errorf("Size(%v) = %v, want %v", tc.dip, got, tc.want)
		}
	}
}

func TestFrostRegularLetsTheBackdropThrough(t *testing.T) {
	red := ui.RGB(255, 0, 0)
	_, plain := renderOnBackground(t, ui.LightTheme(), red, Model{Key: "paper", Label: "Paper"})
	_, img := renderOnBackground(t, ui.LightTheme(), red, Model{Key: "frost", Label: "Frost", Frost: FrostRegular})
	got := pixel(img, int(buttonX+buttonW/2), int(buttonY+buttonW/2))
	paper := pixel(plain, int(buttonX+buttonW/2), int(buttonY+buttonW/2))
	// The glass tones the red up while the paper at 72% only lets it through:
	// a button without the material paints the paper's 181 and one on opaque
	// paper paints 251.
	if got == paper {
		t.Fatalf("frosted fill = %+v, the plain paper blend: the material was dropped", got)
	}
	if got.G < 195 || got.G > 235 {
		t.Fatalf("frosted fill = %+v, want the red toned to about 211 and still showing", got)
	}
	if got.R < 240 {
		t.Fatalf("frosted fill = %+v, want the light surface over the red", got)
	}
}

func TestFrostedHoverDeepensTheTint(t *testing.T) {
	tt, img := renderOnBackground(t, ui.LightTheme(), ui.RGB(255, 0, 0), Model{
		Key: "frost-hover", Label: "Frost Hover", Frost: FrostRegular,
	})
	rest := pixel(img, int(buttonX+buttonW/2), int(buttonY+buttonW/2))
	tt.Move(buttonX+buttonW/2, buttonY+buttonW/2)
	tt.Frame()
	hover := pixel(tt.Image(), int(buttonX+buttonW/2), int(buttonY+buttonW/2))
	// Hover deepens the tint rather than an opaque fill; the glass's own
	// hover lights the rim, which the centre does not see.
	if hover.G < rest.G+3 {
		t.Fatalf("hovered frost fill = %+v, want the tint deepened from %+v", hover, rest)
	}
}

func TestFrostClearFollowsThePhotoBehindIt(t *testing.T) {
	red, blue := ui.RGB(255, 0, 0), ui.RGB(0, 0, 255)
	// A photo-like sweep with flat red and blue ends, under the button's own
	// corners, where the clear glass can be read against each.
	gradient := ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: red, At: 0}, {Color: red, At: 0.3},
		{Color: blue, At: 0.7}, {Color: blue, At: 1},
	}}
	render := func(t *testing.T, frost Frost) *image.RGBA {
		t.Helper()
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Themed(c, ui.LightTheme()).Fill().Background(ui.RGB(255, 255, 255)).Children(func() {
				ui.Box(c).Absolute().Left(30).Top(55).Width(30).Height(30).LinearGradient(gradient)
				Render(c, Model{Key: "gradient", Label: "Gradient", Frost: frost}).Absolute().Left(30).Top(55)
			})
		}, 120, 120)
		tt.SetScale(1)
		return tt.Image()
	}
	clear, plain := render(t, FrostClear), render(t, FrostNone)
	// Five DIPs in from either side of the 30 DIP button.
	const y = 70
	left, right := pixel(clear, 35, y), pixel(clear, 55, y)
	if left.R <= left.B+30 || right.B <= right.R+30 {
		t.Fatalf("clear glass fill = (%+v, %+v), want the red then the blue behind it", left, right)
	}
	// It is still a surface, not a hole: the tint and tone lift the backdrop.
	if left.G < 120 || right.R < 120 {
		t.Fatalf("clear glass fill = (%+v, %+v), want the backdrop lifted to a legible surface", left, right)
	}
	// And it keeps more of the backdrop than the 72% paper does, which is the
	// difference between the clear material and no material at all.
	plainLeft, plainRight := pixel(plain, 35, y), pixel(plain, 55, y)
	if right.R >= plainRight.R-5 {
		t.Fatalf("clear glass fill = %+v on the blue side, want it clearer than the paper fill %+v", right, plainRight)
	}
	if left.G >= plainLeft.G-5 {
		t.Fatalf("clear glass fill = %+v on the red side, want it clearer than the paper fill %+v", left, plainLeft)
	}
}
