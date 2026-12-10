package shell

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// pageRingPane is the page pane the real frame lays out for a tab layout: the
// editor surface fills it, so its top-left is the page card's content corner.
func pageRingPane(t *testing.T, tabsInside bool) ui.Rect {
	t.Helper()
	a := New()
	a.panelState.tabsInside = tabsInside
	a.setHeaderFade(true)
	a.loadDoc(fadeDoc)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	pane := a.panelState.paneRect
	if pane.W <= 0 || pane.H <= 0 {
		t.Fatalf("no page pane was laid out for tabsInside=%v: %+v", tabsInside, pane)
	}
	return pane
}

// pageRingShot renders the page card the chrome draws, at the pane the real
// frame laid out: the theme's paper, its 1 DIP PaperBorder and its 12 DIP
// radius, over the window material. The app's own edge paints the band over
// the page's top, so this measures the production edge, its cache and its
// theme, not a copy of them. An ink rule sits inside the page for the
// "content is still blurred" probe.
func pageRingShot(t *testing.T, pane ui.Rect, dark, on bool) *image.RGBA {
	t.Helper()
	a := New()
	a.setHeaderFade(true)
	if dark {
		a.setThemeMode(themeDark)
	} else {
		a.setThemeMode(themeLight)
	}
	paper, material := appearance.Paper(dark), appearance.Canvas(dark)
	stroke, rule := appearance.PaperBorder(dark), ui.RGB(32, 32, 32)
	if dark {
		// The rule has to carry ink against the dark paper, or the probe
		// measures one level of nothing.
		rule = ui.RGB(220, 220, 220)
	}
	probe := ui.NewTesterWith(func(c *ui.Context) {
		ui.Box(c).Fill().Background(material).Children(func() {
			card := ui.Box(c).Absolute().Left(pane.X-appearance.CardBorderWidth).
				Top(pane.Y-appearance.CardBorderWidth).
				Width(pane.W+2*appearance.CardBorderWidth).Height(pane.H+2*appearance.CardBorderWidth).
				Background(paper).Radius(appearance.CardRadius).
				Border(appearance.CardBorderWidth, stroke)
			card.Children(func() {
				page := ui.Column(c).Fill().Background(paper)
				page.Children(func() {
					ui.Box(c).Absolute().Left(40).Top(20).Width(120).Height(6).Background(rule)
				})
				if on {
					// editorEdge wraps PaintBand in the window's z-layer stack,
					// which positions window-relative; inside this probe the
					// page is the band's parent, so the production edge itself
					// paints directly.
					edge, ok := a.editorScrollEdge(1300)
					if !ok {
						t.Fatal("the app's editor edge is off")
					}
					edge.PaintBand(c, ui.Rect{W: pane.W, H: pane.H})
				}
			})
		})
	}, 1200, 800, ui.TesterOptions{Dark: dark})
	probe.Frame()
	return probe.Image()
}

// TestPageRingSurvivesTheBand is the page card's ring bug through the app's
// own edge at both tab layouts and both themes: the band may blur the page
// under it, but the first rows and columns inside the card's 1 DIP stroke
// must stay the paper they were, and an ink rule inside the page must still
// spread under the band (the effect is not disabled).
func TestPageRingSurvivesTheBand(t *testing.T) {
	layouts := []struct {
		name   string
		inside bool
	}{
		{"tabs-on-the-card", true},
		{"tabs-outside", false},
	}
	themes := []struct {
		name string
		dark bool
	}{
		{"light", false},
		{"dark", true},
	}
	for _, layout := range layouts {
		pane := pageRingPane(t, layout.inside)
		for _, mode := range themes {
			mode, pane := mode, pane
			t.Run(layout.name+"/"+mode.name, func(t *testing.T) {
				on := pageRingShot(t, pane, mode.dark, true)
				off := pageRingShot(t, pane, mode.dark, false)
				px := int(pane.X) + int(pane.W)/2
				diff := func(x, y int) int { return ringPixelDiff(on.RGBAAt(x, y), off.RGBAAt(x, y)) }
				// 1..3 DIP inside the ring's top: the veil is the only change
				// the band may make to plain paper, and it moves the paper by
				// two levels at most in the dark theme.
				for dy := 1; dy <= 3; dy++ {
					y := int(pane.Y) + dy
					t.Logf("ring row %d DIP inside: on=%v off=%v", dy, on.RGBAAt(px, y), off.RGBAAt(px, y))
					if got := diff(px, y); got > 2 {
						t.Errorf("the ring's row %d DIP inside moved by %d: the band read the stroke", dy, got)
					}
				}
				// The side guard: 1..3 DIP inside the ring's left column,
				// inside the band's reach.
				for dx := 1; dx <= 3; dx++ {
					x := int(pane.X) + dx
					t.Logf("ring column %d DIP inside: on=%v off=%v", dx, on.RGBAAt(x, int(pane.Y)+30), off.RGBAAt(x, int(pane.Y)+30))
					if got := diff(x, int(pane.Y)+30); got > 2 {
						t.Errorf("the ring's column %d DIP inside moved by %d", dx, got)
					}
				}
				// The effect survives: the rule inside the page spreads under
				// the band, so the band is still a blur and not a no-op.
				const probeY = 27
				got := on.RGBAAt(int(pane.X)+100, int(pane.Y)+probeY)
				was := off.RGBAAt(int(pane.X)+100, int(pane.Y)+probeY)
				t.Logf("in-band content 1 DIP under the rule: on=%v off=%v", got, was)
				// The rule's ink moved the paper under the band: darker in
				// the light theme, lighter in the dark one, and clearly.
				moved := ringPixelSum(was) - ringPixelSum(got)
				if mode.dark {
					moved = -moved
				}
				if moved < 60 {
					t.Fatalf("the band no longer blurs the page under it: %v against %v", got, was)
				}
			})
		}
	}
}

// ringPixelDiff is the largest per-channel difference between two pixels, and
// ringPixelSum their summed channels, for the ring probes.
func ringPixelDiff(a, b color.RGBA) int {
	return max(ringAbs(int(a.R)-int(b.R)), max(ringAbs(int(a.G)-int(b.G)), ringAbs(int(a.B)-int(b.B))))
}

func ringPixelSum(a color.RGBA) int { return int(a.R) + int(a.G) + int(a.B) }

func ringAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
