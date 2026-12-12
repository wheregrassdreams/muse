package actionbutton

import (
	"image"
	"image/color"
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// The button is drawn at a known spot on a grey page at scale 1, so a test
// can name the pixels it means: (20, 20) is the square's top-left corner and
// (32, 32) its middle.
const (
	buttonX float32 = 20
	buttonY float32 = 20
	buttonW float32 = 24
)

// render draws one button over the light canvas, the grey page the editor's
// paper sits on.
func render(t *testing.T, m Model) (*ui.Tester, *image.RGBA) {
	t.Helper()
	return renderOn(t, ui.LightTheme(), m)
}

func renderOn(t *testing.T, appearance *ui.Theme, m Model) (*ui.Tester, *image.RGBA) {
	t.Helper()
	tt := ui.NewTester(func() {
		// TODO(mygo 1.0): .Background(theme.Canvas(appearance.Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Themed(appearance).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Canvas(appearance.Dark))).Children(func() {
			Render(m).Style(s.Position(s.Absolute), s.Left(buttonX), s.Top(buttonY))
		})
	}, 120, 120)
	tt.SetScale(1)
	return tt, tt.Image()
}

// renderOnBackground draws one button over a known backdrop, so the plate's
// composited pixel can be read against the colour it covers.
func renderOnBackground(t *testing.T, appearance *ui.Theme, backdrop s.Color, m Model) (*ui.Tester, *image.RGBA) {
	t.Helper()
	tt := ui.NewTester(func() {
		ui.Themed(appearance).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(backdrop)).Children(func() {
			Render(m).Style(s.Position(s.Absolute), s.Left(buttonX), s.Top(buttonY))
		})
	}, 120, 120)
	tt.SetScale(1)
	return tt, tt.Image()
}

func pixel(img *image.RGBA, x, y int) s.Color {
	c := img.RGBAAt(x, y)
	return s.RGBA(c.R, c.G, c.B, float32(c.A)/255)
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

func TestSizeDefaultsToTwentyFour(t *testing.T) {
	for _, tc := range []struct{ dip, want float32 }{{0, 24}, {-4, 24}, {28, 28}} {
		if got := Size(tc.dip); got != tc.want {
			t.Errorf("Size(%v) = %v, want %v", tc.dip, got, tc.want)
		}
	}
}

// TestTheRankIsTwentyFourAtSix pins the row-action rank: a 24 DIP square, a
// 6 DIP corner, a 14 DIP registered mark at its own 2.0 stroke.
func TestTheRankIsTwentyFourAtSix(t *testing.T) {
	if got := Squircle.radius(DefaultSize); got != 6 {
		t.Fatalf("squircle radius at %v = %v, want 6", DefaultSize, got)
	}
	_, img := render(t, Model{Key: "rank", Icon: icons.Minus(), Label: "Rank"})
	page := pixel(img, 5, 5)
	if got := pixel(img, int(buttonX), int(buttonY)); got != page {
		t.Fatalf("top-left corner = %+v, want the page %+v: the corner is not 6 DIP round", got, page)
	}
	// theme.Paper is #fbfbfb: at 72% over the #e5e5e5 page it paints 245.
	if got := pixel(img, int(buttonX+4), int(buttonY+buttonW/2)); got != s.RGB(245, 245, 245) {
		t.Fatalf("fill = %+v, want the paper at 72%% (245, 245, 245)", got)
	}
}

// TestTheMarkIsTheRegisteredGlyphAtFourteen checks the glyph against the
// catalog's own 2.0 asset at the rank's size, not against a hand-run bbox:
// the weight is what the 14 DIP step is for.
func TestTheMarkIsTheRegisteredGlyphAtFourteen(t *testing.T) {
	_, img := render(t, Model{Key: "icon", Icon: icons.Minus(), Label: "Minus"})
	minX, minY, maxX, maxY, ok := inkBounds(img, 210)
	if !ok {
		t.Fatal("the button painted no icon")
	}
	if cx, cy := float64(minX+maxX+1)/2, float64(minY+maxY+1)/2; cx != 32 || cy != 32 {
		t.Fatalf("icon centre = (%.1f, %.1f), want (32, 32)", cx, cy)
	}
	// Lucide's minus spans 14 of 24 units: 8.2 DIP of a 14 DIP mark.
	if w := maxX - minX + 1; w < 8 || w > 10 {
		t.Fatalf("icon width = %d DIP, want about 8 for a 14 DIP mark", w)
	}
	// A 2.0 stroke at 14 DIP is 1.17 DIP: two rows, both substantially inked.
	if h := maxY - minY + 1; h != 2 {
		t.Fatalf("icon stroke = %d rows, want the 2 rows of a 1.17 DIP stroke", h)
	}
	// The painted glyph is the registered asset's own path: its ink box is
	// the asset's alpha box at 14 DIP, one pixel either way for the mark's
	// fractional position in a 24 DIP button.
	asset := icons.Minus().Image(int(IconSize), int(IconSize), color.Black)
	aMinX, aMinY, aMaxX, aMaxY := 1<<30, 1<<30, -1, -1
	for y := 0; y < int(IconSize); y++ {
		for x := 0; x < int(IconSize); x++ {
			if asset.RGBAAt(x, y).A == 0 {
				continue
			}
			aMinX, aMinY = min(aMinX, x), min(aMinY, y)
			aMaxX, aMaxY = max(aMaxX, x), max(aMaxY, y)
		}
	}
	left := int(buttonX) + int((buttonW-IconSize)/2)
	top := int(buttonY) + int((buttonW-IconSize)/2)
	wantX, wantY := left+aMinX, top+aMinY
	wantW, wantH := aMaxX-aMinX+1, aMaxY-aMinY+1
	if absInt(minX-wantX) > 1 || absInt(minY-wantY) > 1 ||
		absInt(maxX-minX+1-wantW) > 1 || absInt(maxY-minY+1-wantH) > 1 {
		t.Fatalf("ink box = (%d,%d)-(%d,%d), want the registered asset's (%d,%d)+%d×%d",
			minX, minY, maxX, maxY, wantX, wantY, wantW, wantH)
	}
}

func TestHoverLiftsTheFill(t *testing.T) {
	tt, rest := render(t, Model{Key: "hover", Label: "Hover"})
	page := pixel(rest, 5, 5)
	if got := pixel(rest, int(buttonX+buttonW/2), int(buttonY+buttonW/2)); got != s.RGB(245, 245, 245) {
		t.Fatalf("resting fill = %+v, want 245", got)
	}

	tt.Move(buttonX+buttonW/2, buttonY+buttonW/2)
	tt.Frame()
	hover := tt.Image()
	if got := pixel(hover, int(buttonX+buttonW/2), int(buttonY+buttonW/2)); got != s.RGB(248, 248, 248) {
		t.Fatalf("hovered fill = %+v, want the paper lifted to 88%% (248)", got)
	}
	if got := pixel(hover, int(buttonX), int(buttonY)); got != page {
		t.Fatalf("hovered top-left corner = %+v, want the page %+v: the shape must stay round", got, page)
	}
}

func TestSelectedTintsWithTheAccent(t *testing.T) {
	_, img := render(t, Model{Key: "selected", Label: "Selected", Icon: icons.CloseMark(), Selected: true})
	// The light theme's #2563eb at 12% over the #e5e5e5 page.
	if got := pixel(img, int(buttonX+buttonW/2)-5, int(buttonY+buttonW/2)); got != s.RGB(205, 213, 230) {
		t.Fatalf("selected fill = %+v, want the accent's 12%% tint (205, 213, 230)", got)
	}
	ink := pixel(img, int(buttonX+buttonW/2), int(buttonY+buttonW/2))
	if ink.B < 200 || ink.R > 100 {
		t.Fatalf("selected ink = %+v, want the accent's blue", ink)
	}
}

func TestDangerUsesTheDangerInk(t *testing.T) {
	tt, img := render(t, Model{Key: "danger", Label: "Delete", Icon: icons.CloseMark(), Danger: true})
	ink := pixel(img, int(buttonX+buttonW/2), int(buttonY+buttonW/2))
	if ink.R < 200 || ink.G > 90 || ink.B > 90 {
		t.Fatalf("danger ink = %+v, want the theme's danger red", ink)
	}
	if got := pixel(img, int(buttonX+buttonW/2)-5, int(buttonY+buttonW/2)); got != s.RGB(245, 245, 245) {
		t.Fatalf("resting danger fill = %+v, want the plain paper 245", got)
	}
	tt.Move(buttonX+buttonW/2, buttonY+buttonW/2)
	tt.Frame()
	hoverFill := pixel(tt.Image(), int(buttonX+buttonW/2)-5, int(buttonY+buttonW/2))
	if hoverFill.R <= hoverFill.G || hoverFill.G != hoverFill.B {
		t.Fatalf("hovered danger fill = %+v, want a red-tinted paper", hoverFill)
	}
}

func TestClickRunsOnClickOnce(t *testing.T) {
	clicks := 0
	tt, _ := render(t, Model{Key: "click", Label: "Close", Icon: icons.CloseMark(), OnClick: func() { clicks++ }})
	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	if clicks != 1 {
		t.Fatalf("a click on the icon ran OnClick %d times, want 1", clicks)
	}
	// The hit area is the whole square, not only the icon.
	tt.ClickAt(buttonX+buttonW-6, buttonY+buttonW/2)
	if clicks != 2 {
		t.Fatalf("a click on the button's fill ran OnClick %d times in total, want 2", clicks)
	}
}

func TestDarkLiftsThePaperOffTheBlock(t *testing.T) {
	_, img := renderOn(t, ui.DarkTheme(), Model{Key: "dark", Label: "Dark"})
	page := pixel(img, 5, 5)
	if page != s.RGB(30, 30, 30) {
		t.Fatalf("dark page = %+v, want #1e1e1e", page)
	}
	// theme.Paper's #202020 lifted 6% and drawn at 72% over the page.
	if got := pixel(img, int(buttonX+buttonW/2), int(buttonY+buttonW/2)); got != s.RGB(40, 40, 40) {
		t.Fatalf("dark fill = %+v, want the raised dark paper (40, 40, 40)", got)
	}
	if got := pixel(img, int(buttonX), int(buttonY)); got != page {
		t.Fatalf("dark top-left corner = %+v, want the page %+v", got, page)
	}
}

// TestTheMediaPlateKeepsTheGlyphAboveTheFloor is the block action's ink over
// an unpredictable backdrop: the fill and ink are fixed values, so the pair
// clears 4.5:1 over a white photograph, mid grey and black, in both
// appearances. The worst case is the white one — the case the old clear-glass
// chip failed in dark at 2.90:1.
func TestTheMediaPlateKeepsTheGlyphAboveTheFloor(t *testing.T) {
	backdrops := []struct {
		name string
		c    s.Color
	}{
		{"white", s.RGB(255, 255, 255)},
		{"mid", s.RGB(128, 128, 128)},
		{"black", s.RGB(0, 0, 0)},
	}
	for _, appearance := range []struct {
		name string
		t    *ui.Theme
	}{{"light", ui.LightTheme()}, {"dark", ui.DarkTheme()}} {
		for _, bd := range backdrops {
			t.Run(appearance.name+"/"+bd.name, func(t *testing.T) {
				_, img := renderOnBackground(t, appearance.t, bd.c, Model{
					Key: "media", Label: "Media", Plate: PlateMedia,
				})
				fill := pixel(img, int(buttonX+4), int(buttonY+buttonW/2))
				// The plate is black at 62 % over the backdrop.
				wantFill := s.RGBA(0, 0, 0, MediaFillOpacity).Over(bd.c)
				for _, channel := range [][2]uint8{{fill.R, wantFill.R}, {fill.G, wantFill.G}, {fill.B, wantFill.B}} {
					if diff := int(channel[0]) - int(channel[1]); diff < -1 || diff > 1 {
						t.Fatalf("fill = %+v, want the plate's black 62%% over %+v = %+v", fill, bd.c, wantFill)
					}
				}
				ink := s.RGBA(255, 255, 255, MediaInkOpacity).Over(fill)
				if got := contrast(ink, fill); got < 4.5 {
					t.Fatalf("glyph on the media plate = %.2f:1 (fill %d, ink %d), want at least 4.5:1",
						got, fill.R, ink.R)
				}
			})
		}
	}
}

func TestTheChipIsTheSameFamilyWithWords(t *testing.T) {
	m := Chip{Key: "chip", Text: "mermaid", Label: "mermaid · Source", Selected: true}
	var width float32
	tt := ui.NewTester(func() {
		width = ChipWidth(m.Text)
		ui.Themed(ui.LightTheme()).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Canvas(false))).Children(func() {
			RenderChip(m).Style(s.Position(s.Absolute), s.Left(buttonX), s.Top(buttonY))
		})
	}, 120, 120)
	tt.SetScale(1)
	img := tt.Image()
	if width <= 2*ChipPaddingX {
		t.Fatalf("chip width = %v, want the word plus its padding", width)
	}
	// A selected chip says so with the accent fill and border, but keeps
	// text ink: accent ink on paper is 3.93:1, under the words floor.
	fill := pixel(img, int(buttonX+4), int(buttonY+buttonW/2))
	if fill != s.RGB(205, 213, 230) {
		t.Fatalf("selected chip fill = %+v, want the accent's 12%% tint", fill)
	}
	info, ok := tt.Access(m.Label)
	if !ok {
		t.Fatalf("the chip has no accessible name %q; texts=%v", m.Label, tt.Texts())
	}
	if !info.Focusable {
		t.Fatal("the chip is not a Tab stop")
	}
	if info.Description != m.Label {
		t.Fatalf("chip tooltip = %q, want %q", info.Description, m.Label)
	}
	if info.Bounds.W != width || info.Bounds.H != DefaultSize {
		t.Fatalf("chip = %v×%v, want %v×%v", info.Bounds.W, info.Bounds.H, width, DefaultSize)
	}
}

// contrast is the WCAG relative-luminance ratio of two opaque colours.
func contrast(a, b s.Color) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func luminance(c s.Color) float64 {
	channel := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
