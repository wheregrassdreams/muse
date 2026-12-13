package outline

// TestOutlineQuietRenders writes the rail at 2× against the page it really sits
// on, in both appearances, at rest and with each of three ticks hovered. It is
// inert without TARN_OUTLINE_RENDER_DIR, which keeps it out of ordinary runs;
// the frames are the visual acceptance for the tick tokens in view.go.

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

const (
	renderWidth  = 312
	renderHeight = 180
	renderScale  = 2
)

// threeHeadings exercises the depth offset: a level-1, a level-2 and a
// level-3 tick. The middle one is the active section, as in the reference.
var threeHeadings = []Heading{
	{Level: 1, Text: "Overview", Offset: 0},
	{Level: 2, Text: "Details", Offset: 20},
	{Level: 3, Text: "Deep", Offset: 40},
}

func TestOutlineQuietRenders(t *testing.T) {
	dir := os.Getenv("TARN_OUTLINE_RENDER_DIR")
	if dir == "" {
		t.Skip("TARN_OUTLINE_RENDER_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, appearance := range []struct {
		name string
		dark bool
	}{{"dark", true}, {"light", false}} {
		renderAppearance(t, dir, appearance.name, appearance.dark)
	}
}

func renderAppearance(t *testing.T, dir, name string, dark bool) {
	t.Helper()
	base := ui.DarkTheme()
	bgName := "dark"
	if !dark {
		base = ui.LightTheme()
		bgName = "light"
	}
	bg := theme.Canvas(dark)
	handle := NewHandle()
	handle.SyncActiveHeading(threeHeadings, 20) // the level-2 tick is active
	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(base)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bg)).Children(func() {
			handle.Render(ViewModel{Headings: threeHeadings}, nil)
		})
	}, renderWidth, renderHeight, ui.TesterOptions{})
	tt.SetScale(renderScale)
	tt.Frame()

	shot := func(state string) image.Image {
		t.Helper()
		img := tt.Image()
		if img == nil {
			t.Fatalf("%s/%s: the tester drew no image", name, state)
		}
		f, err := os.Create(filepath.Join(dir, name+"-"+state+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		return img
	}
	settle := func() {
		tt.Frame()
		tt.Advance(400 * time.Millisecond)
	}

	// A pointer below the last row is inside the panel but over no tick.
	tt.MoveTo(ui.Point{X: 200, Y: 170})
	settle()
	rest := shot("rest")
	assertInkLadder(t, name, bgName, bg, rest, [3]string{"inactive", "active", "inactive"})
	assertTitlesPainted(t, name, bgName, bg, rest)

	for i, state := range []string{"hover1", "hover2", "hover3"} {
		tt.MoveTo(ui.Point{X: 200, Y: 13 + float32(i)*RowHeight})
		settle()
		img := shot(state)
		var want [3]string
		for j := range want {
			want[j] = "inactive"
		}
		want[1] = "active"
		want[i] = "hover"
		if i == 1 {
			want[1] = "active-hover"
		}
		assertInkLadder(t, name, bgName, bg, img, want)
		assertHoverExpands(t, name, bgName, img, i, rest)
	}
}

// tickCentre is a sample inside tick i in the rendered image's pixels. The
// tick is right-aligned, so a point four DIP left of its fixed right edge is
// fully inked in every state and never reads the rounded end's antialiasing.
func tickCentre(i int) (x, y int) {
	right := TickInset + 8 + float32(i)*TickDepthStep + TickLength
	x = int((right - 4) * renderScale)
	y = int((13 + float32(i)*RowHeight) * renderScale)
	return x, y
}

// lumaDelta is how far a pixel is from the page, in the direction the ink
// goes: positive for both light and dark appearance.
func lumaDelta(c, bg s.Color) float64 {
	luma := func(v s.Color) float64 { return 0.2126*float64(v.R) + 0.7152*float64(v.G) + 0.0722*float64(v.B) }
	d := luma(c) - luma(bg)
	if luma(bg) > 128 {
		return -d
	}
	return d
}

func assertInkLadder(t *testing.T, appearance, bgName string, bg s.Color, img image.Image, states [3]string) {
	t.Helper()
	type reading struct {
		delta float64
		label string
	}
	var got [3]reading
	for i := range states {
		x, y := tickCentre(i)
		r, g, b, _ := img.At(x, y).RGBA()
		// TODO(mygo 1.0): style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex
		rgba := s.Color{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}
		got[i] = reading{delta: lumaDelta(rgba, bg), label: states[i]}
		t.Logf("%s/%s tick %d %-12s rgb=(%d,%d,%d) delta=%.1f", appearance, bgName, i+1, states[i], rgba.R, rgba.G, rgba.B, got[i].delta)
	}
	for i, r := range got {
		switch r.label {
		case "inactive":
			// Visible, but only just: the reference's inactive tick is
			// about 9 % of the page's ink, a delta near 20 of 255.
			if r.delta < 8 || r.delta > 45 {
				t.Fatalf("%s/%s tick %d inactive delta %.1f, want it just visible (8..45)", appearance, bgName, i+1, r.delta)
			}
		case "hover", "active", "active-hover":
			if r.delta <= 45 {
				t.Fatalf("%s/%s tick %d %s delta %.1f, want it clearly above the inactive field", appearance, bgName, i+1, r.label, r.delta)
			}
		}
	}
	if got[1].delta <= got[0].delta || got[1].delta <= got[2].delta {
		t.Fatalf("%s/%s active tick delta %.1f is not brighter than its neighbours %.1f and %.1f",
			appearance, bgName, got[1].delta, got[0].delta, got[2].delta)
	}
	// Hover is a lift, not a new level: an inactive hover stays under the
	// active tick, an active hover only steps above its resting self.
	for i, r := range got {
		if r.label == "hover" && r.delta >= got[1].delta && i != 1 {
			t.Fatalf("%s/%s hovered tick %d is not quieter than the active tick", appearance, bgName, i+1)
		}
	}
}

// assertTitlesPainted fails if the rail has lost its text: it counts ink in
// the title column, where the tick never reaches, on each heading's line.
func assertTitlesPainted(t *testing.T, appearance, bgName string, bg s.Color, img image.Image) {
	t.Helper()
	for i, heading := range threeHeadings {
		x0 := int((34 + float32(i)*TickDepthStep) * renderScale)
		y0 := int((13 + float32(i)*RowHeight - 7) * renderScale)
		y1 := int((13 + float32(i)*RowHeight + 7) * renderScale)
		painted := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < renderWidth*renderScale; x++ {
				r, g, b, _ := img.At(x, y).RGBA()
				// TODO(mygo 1.0): style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex
				col := s.Color{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}
				if lumaDelta(col, bg) > 12 {
					painted++
				}
			}
		}
		if painted < 30 {
			t.Fatalf("%s/%s heading %q painted only %d title pixels", appearance, bgName, heading.Text, painted)
		}
		t.Logf("%s/%s title %q paints %d px", appearance, bgName, heading.Text, painted)
	}
}

func assertHoverExpands(t *testing.T, appearance, bgName string, img image.Image, hovered int, rest image.Image) {
	t.Helper()
	widthAt := func(img image.Image, i int) int {
		_, y := tickCentre(i)
		bg := img.At(4, renderHeight*renderScale-4)
		br, bgc, bb, _ := bg.RGBA()
		start, end := -1, -1
		// Stop before the title column: this measures the mark, not the text.
		right := TickInset + 8 + float32(i)*TickDepthStep + TickLength + 2
		for x := 0; x < int(right*renderScale); x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if absInt(int(r>>8)-int(br>>8))+absInt(int(g>>8)-int(bgc>>8))+absInt(int(b>>8)-int(bb>>8)) > 8 {
				if start < 0 {
					start = x
				}
				end = x
			}
		}
		if start < 0 {
			return 0
		}
		return end - start + 1
	}
	restWidth := widthAt(rest, hovered)
	hoverWidth := widthAt(img, hovered)
	t.Logf("%s/%s hovered tick %d is %d px wide at 2× (rest %d px)", appearance, bgName, hovered+1, hoverWidth, restWidth)
	if hoverWidth < restWidth+renderScale*int(TickHoverLength)-2 {
		t.Fatalf("%s/%s hover grew %d px, want about %d px more at 2×",
			appearance, bgName, hoverWidth-restWidth, renderScale*int(TickHoverLength))
	}
	if hoverWidth > restWidth+renderScale*int(TickHoverLength)+3 {
		t.Fatalf("%s/%s hover grew %d px, more than a small step at 2×", appearance, bgName, hoverWidth-restWidth)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
