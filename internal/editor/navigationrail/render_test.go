package navigationrail

// TestRailQuietRenders writes the rail at 2× against the page it really sits
// on, in both appearances, at rest and with each of three teeth hovered. It is
// inert without TARN_NAVRAIL_RENDER_DIR, which keeps it out of ordinary runs;
// the frames are the visual acceptance for the tick tokens in tokens.go.

import (
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

const (
	renderWidth  = 80
	renderHeight = 216
	renderScale  = 2
)

var railHeadings = []Item{
	{Offset: 0, Level: 1},
	{Offset: 100, Level: 2},
	{Offset: 200, Level: 3},
}

func TestRailQuietRenders(t *testing.T) {
	dir := os.Getenv("TARN_NAVRAIL_RENDER_DIR")
	if dir == "" {
		t.Skip("TARN_NAVRAIL_RENDER_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, appearance := range []struct {
		name string
		dark bool
	}{{"dark", true}, {"light", false}} {
		renderRailAppearance(t, dir, appearance.name, appearance.dark)
	}
}

func renderRailAppearance(t *testing.T, dir, name string, dark bool) {
	t.Helper()
	base := ui.LightTheme()
	if dark {
		base = ui.DarkTheme()
	}
	page := theme.Paper(dark)
	md := theme.MarkdownColors(dark)
	frame := Frame{
		Visible: true, Revision: 1, Active: 1, Items: railHeadings,
		MarkerColor: md.Marker,
		// The host feeds heading ink to the active tooth; the package token
		// decides how much of it shows.
		ActiveColor: md.Heading,
		HoverColor:  theme.EditorColors(dark).Muted,
	}
	handle := NewHandle()
	bounds := ui.Rect{X: 0, Y: 0, W: renderWidth, H: renderHeight}
	strip := ui.Rect{X: bounds.W - Width - Inset, Y: Inset, W: Width, H: bounds.H - 2*Inset}
	var pitch float32
	ys := Positions(nil, len(railHeadings), strip.H, &pitch)

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(base)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(page)).Children(func() {
			handle.Draw(bounds, frame, Panel{}, nil, nil)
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
		tt.Frame()
	}

	// A pointer in the page's far corner is inside the editor but over no
	// tooth.
	tt.MoveTo(ui.Point{X: 10, Y: 10})
	settle()
	rest := shot("rest")
	assertRailRhythm(t, name, rest, strip, ys, pitch)
	assertRailInk(t, name, page, rest, strip, ys, [3]string{"inactive", "active", "inactive"})
	assertRailWidths(t, name, rest, strip, ys, []float32{TickLength, TickLength + ActiveTickStretch, TickLength})

	x := strip.X + strip.W - TickLength/2
	for i, state := range []string{"hover1", "hover2", "hover3"} {
		tt.MoveTo(ui.Point{X: x, Y: strip.Y + ys[i]})
		settle()
		img := shot(state)
		want := [3]string{"inactive", "active", "inactive"}
		want[i] = "hover"
		if i == 1 {
			want[1] = "active-hover"
		}
		assertRailInk(t, name, page, img, strip, ys, want)
		lengths := []float32{TickLength, TickLength + ActiveTickStretch, TickLength}
		lengths[i] += TickHoverLength
		assertRailWidths(t, name, img, strip, ys, lengths)
		if got, wantPx := markHeight(img, strip, ys[i]), int((TickHeight+TickHoverHeight)*renderScale); absInt(got-wantPx) > 1 {
			t.Fatalf("%s/%s hovered tooth is %d px tall, want about %d px", name, state, got, wantPx)
		}
		assertNeighboursHold(t, name, page, rest, img, strip, ys, i)
	}
}

// assertRailRhythm reads the rendered pitch and tooth height rather than
// trusting the tokens: three bands must sit 10 DIP apart and be 2 DIP thick.
func assertRailRhythm(t *testing.T, appearance string, img image.Image, strip ui.Rect, ys []float32, pitch float32) {
	t.Helper()
	if pitch != Pitch {
		t.Fatalf("%s: pitch %.2f DIP, want %.2f", appearance, pitch, Pitch)
	}
	bands := bandCentres(img, strip)
	if len(bands) != 3 {
		t.Fatalf("%s: saw %d tooth bands, want 3", appearance, len(bands))
	}
	for i := 1; i < len(bands); i++ {
		if gap := bands[i] - bands[i-1]; gap != int(Pitch*renderScale) {
			t.Fatalf("%s: tooth %d sits %d px from the one above, want %d px",
				appearance, i+1, gap, int(Pitch*renderScale))
		}
	}
	for i := range ys {
		if got := markHeight(img, strip, ys[i]); got != int(TickHeight*renderScale) {
			t.Fatalf("%s: tooth %d is %d px tall, want %d px", appearance, i+1, got, int(TickHeight*renderScale))
		}
	}
	t.Logf("%s: rendered pitch %d px (%.1f DIP), tooth height %d px (%.1f DIP)",
		appearance, int(Pitch*renderScale), Pitch, int(TickHeight*renderScale), TickHeight)
}

// assertRailInk samples the solid middle of each tooth, clear of the rounded
// ends, and checks the active tooth is brighter than its neighbours while the
// inactive field remains a whisper.
func assertRailInk(t *testing.T, appearance string, page s.Color, img image.Image, strip ui.Rect, ys []float32, states [3]string) {
	t.Helper()
	var got [3]float64
	for i := range states {
		ink := pixelAt(img, sampleX(strip), sampleY(strip, ys, i))
		got[i] = lumaDelta(ink, page)
		t.Logf("%s/tooth %d %-12s rgb=(%d,%d,%d) delta=%.1f", appearance, i+1, states[i], ink.R, ink.G, ink.B, got[i])
	}
	for i, state := range states {
		switch state {
		case "inactive":
			if got[i] < 8 || got[i] > 45 {
				t.Fatalf("%s/tooth %d inactive delta %.1f, want just visible (8..45)", appearance, i+1, got[i])
			}
		default:
			// Hover is a lift off the inactive whisper, not a new level: it
			// only has to clear the field and stay under the active tooth.
			if got[i] <= 30 {
				t.Fatalf("%s/tooth %d %s delta %.1f, want clearly above the inactive field", appearance, i+1, state, got[i])
			}
		}
	}
	if (states[0] == "inactive" && got[1] <= got[0]) || (states[2] == "inactive" && got[1] <= got[2]) {
		t.Fatalf("%s: active tooth %.1f is not brighter than its neighbours %.1f and %.1f",
			appearance, got[1], got[0], got[2])
	}
	for i, state := range states {
		if state == "hover" && i != 1 && got[i] >= got[1] {
			t.Fatalf("%s: hovered tooth %d (%.1f) is not quieter than the active tooth (%.1f)",
				appearance, i+1, got[i], got[1])
		}
	}
}

// assertRailWidths checks the rendered mark against the expected DIP length.
// The scan stops at the column's right edge, so it measures the tooth, not
// the page.
func assertRailWidths(t *testing.T, appearance string, img image.Image, strip ui.Rect, ys []float32, want []float32) {
	t.Helper()
	for i := range ys {
		gotPx := markWidth(img, strip, ys, i)
		wantPx := int(want[i] * renderScale)
		if absInt(gotPx-wantPx) > 2 {
			t.Fatalf("%s/tooth %d is %d px wide, want about %d px (%.1f DIP)",
				appearance, i+1, gotPx, wantPx, want[i])
		}
		t.Logf("%s/tooth %d width %d px (%.1f DIP, want %.1f)", appearance, i+1, gotPx, float32(gotPx)/renderScale, want[i])
	}
}

// assertNeighboursHold proves the hover is local: every other tooth keeps
// the same rendered ink and length.
func assertNeighboursHold(t *testing.T, appearance string, page s.Color, before, after image.Image, strip ui.Rect, ys []float32, hovered int) {
	t.Helper()
	for i := range railHeadings {
		if i == hovered {
			continue
		}
		x, y := sampleX(strip), sampleY(strip, ys, i)
		deltaBefore := lumaDelta(pixelAt(before, x, y), page)
		deltaAfter := lumaDelta(pixelAt(after, x, y), page)
		if absFloat(deltaBefore-deltaAfter) > 2 {
			t.Fatalf("%s: hovering tooth %d changed neighbour %d's ink %.1f -> %.1f",
				appearance, hovered+1, i+1, deltaBefore, deltaAfter)
		}
		if w0, w1 := markWidth(before, strip, ys, i), markWidth(after, strip, ys, i); w0 != w1 {
			t.Fatalf("%s: hovering tooth %d changed neighbour %d's width %d -> %d",
				appearance, hovered+1, i+1, w0, w1)
		}
	}
}

// --- pixel helpers -------------------------------------------------------

// sampleX is four DIP in from the column's right edge: inside every tooth,
// even the shortest active one, and clear of the rounded end.
func sampleX(strip ui.Rect) int { return int((strip.X + strip.W - 4) * renderScale) }

func sampleY(strip ui.Rect, ys []float32, i int) int {
	return int((strip.Y + ys[i]) * renderScale)
}

func pixelAt(img image.Image, x, y int) s.Color {
	r, g, b, _ := img.At(x, y).RGBA()
	// TODO(mygo 1.0): style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex
	return s.Color{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}
}

func mainColor(img image.Image) s.Color { return pixelAt(img, 4, 4) }

func differs(c, bg s.Color) bool {
	return absInt(int(c.R)-int(bg.R))+absInt(int(c.G)-int(bg.G))+absInt(int(c.B)-int(bg.B)) > 8
}

// markWidth scans the tooth's centre line from the page's left edge to the
// column's right edge. There is nothing else on that line, so the run is the
// mark.
func markWidth(img image.Image, strip ui.Rect, ys []float32, i int) int {
	y := sampleY(strip, ys, i)
	bg := mainColor(img)
	start, end := -1, -1
	for x := 0; x <= int((strip.X+strip.W)*renderScale); x++ {
		if differs(pixelAt(img, x, y), bg) {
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

// markHeight walks up and down from the tooth's centre line while the pixels
// stay off the page.
func markHeight(img image.Image, strip ui.Rect, centreY float32) int {
	x := sampleX(strip)
	y := int((strip.Y + centreY) * renderScale)
	bg := mainColor(img)
	top, bottom := y, y
	for top > 0 && differs(pixelAt(img, x, top-1), bg) {
		top--
	}
	for bottom < int(renderHeight*renderScale)-1 && differs(pixelAt(img, x, bottom+1), bg) {
		bottom++
	}
	if !differs(pixelAt(img, x, y), bg) {
		return 0
	}
	return bottom - top + 1
}

// bandCentres lists the centre rows of every run of ink on the sample column.
func bandCentres(img image.Image, strip ui.Rect) []int {
	x := sampleX(strip)
	bg := mainColor(img)
	var centres []int
	start := -1
	for y := 0; y < int(renderHeight*renderScale); y++ {
		on := differs(pixelAt(img, x, y), bg)
		if on && start < 0 {
			start = y
		}
		if !on && start >= 0 {
			centres = append(centres, (start+y-1)/2)
			start = -1
		}
	}
	if start >= 0 {
		centres = append(centres, (start+int(renderHeight*renderScale)-1)/2)
	}
	return centres
}

func luma(c s.Color) float64 {
	return 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)
}

// lumaDelta is how far a pixel is from the page in the direction the ink
// goes: positive for both light and dark appearance.
func lumaDelta(c, bg s.Color) float64 {
	d := luma(c) - luma(bg)
	if luma(bg) > 128 {
		return -d
	}
	return d
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func absFloat(v float64) float64 { return math.Abs(v) }
