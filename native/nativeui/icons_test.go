package nativeui

import (
	"image/color"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestDarkIconsStayReadable checks that the shell's thin line icons keep
// enough contrast in the dark theme: the muted grey that reads well on
// white nearly disappears against the near-black surface, so the icons
// draw lighter than the labels beside them there. The token is a translucent
// white now, so measure the rendered stroke against its own surface rather
// than a fixed luminance the old opaque colour used to reach.
func TestDarkIconsStayReadable(t *testing.T) {
	a := New()
	a.setAIEnabled(true)
	a.setThemeMode(themeDark)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()

	r, ok := tt.Find("AI 助手")
	if !ok {
		t.Fatal("the AI button is not on screen")
	}
	img := tt.Image()
	brightest := 0.0
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if l := iconLuminance(img.RGBAAt(x, y)); l > brightest {
				brightest = l
			}
		}
	}
	// The band behind the button. The row packs its buttons edge to edge, so
	// the gutter on the right is already the search icon's stroke; the button
	// itself paints only on hover, so its left padding is bare band.
	surface := img.RGBAAt(int(r.X)+2, int(r.Y+r.H/2))
	ratio := contrastRatio(brightest, iconLuminance(surface))
	if ratio < 4.5 {
		t.Fatalf("the icon's brightest stroke has %.2f:1 contrast against its surface, want at least 4.5:1", ratio)
	}
}

func contrastRatio(a, b float64) float64 {
	if b > a {
		a, b = b, a
	}
	return (a + 0.05) / (b + 0.05)
}

func iconLuminance(c color.RGBA) float64 {
	linear := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}
