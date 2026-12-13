package grip

import (
	"bytes"
	"fmt"
	"image"
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// render draws one token on white at scale 1, as a page shows it.
func render(t *testing.T, width, height int, draw func(p *ui.Painter)) *image.RGBA {
	t.Helper()
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(255, 255, 255))).Draw(func(p *ui.Painter, _ ui.Rect) {
			draw(p)
		})
	}, float32(width), float32(height))
	tt.SetScale(1)
	return tt.Image()
}

// cluster is one connected group of inked pixels, in image coordinates.
type cluster struct {
	minX, minY, maxX, maxY int
}

func (c cluster) width() int  { return c.maxX - c.minX + 1 }
func (c cluster) height() int { return c.maxY - c.minY + 1 }
func (c cluster) centerX() float64 {
	return float64(c.minX+c.maxX) / 2
}
func (c cluster) centerY() float64 {
	return float64(c.minY+c.maxY) / 2
}

// clusters groups every pixel that differs from the white page into the
// shapes drawn on it, so a test can count dots instead of guessing columns.
func clusters(img *image.RGBA) []cluster {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	seen := make([]bool, w*h)
	inked := func(x, y int) bool {
		c := img.RGBAAt(x, y)
		return c.R < 250 || c.G < 250 || c.B < 250
	}
	var out []cluster
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if seen[y*w+x] || !inked(x, y) {
				continue
			}
			c := cluster{minX: x, minY: y, maxX: x, maxY: y}
			queue := []image.Point{{X: x, Y: y}}
			seen[y*w+x] = true
			for len(queue) > 0 {
				p := queue[len(queue)-1]
				queue = queue[:len(queue)-1]
				c.minX, c.minY = min(c.minX, p.X), min(c.minY, p.Y)
				c.maxX, c.maxY = max(c.maxX, p.X), max(c.maxY, p.Y)
				for _, next := range []image.Point{{p.X - 1, p.Y}, {p.X + 1, p.Y}, {p.X, p.Y - 1}, {p.X, p.Y + 1}} {
					if next.X < 0 || next.X >= w || next.Y < 0 || next.Y >= h {
						continue
					}
					if i := next.Y*w + next.X; !seen[i] && inked(next.X, next.Y) {
						seen[i] = true
						queue = append(queue, next)
					}
				}
			}
			out = append(out, c)
		}
	}
	return out
}

// unique returns how many distinct values of key the clusters have, rounded to
// whole pixels so that subpixel anti-aliasing does not split a column.
func unique(cs []cluster, key func(cluster) float64) int {
	seen := map[int]bool{}
	for _, c := range cs {
		seen[int(math.Round(key(c)))] = true
	}
	return len(seen)
}

func TestGripPaintsSixDotsInTheAxisGrid(t *testing.T) {
	cases := []struct {
		name       string
		axis       Axis
		box        ui.Rect
		wantCols   int
		wantRows   int
		wantBounds cluster
	}{
		{
			// The row handle's 10×24 plate, which the six dots must fit.
			name: "vertical", axis: Vertical, box: ui.Rect{X: 20, Y: 20, W: 10, H: 24},
			wantCols: 2, wantRows: 3,
			wantBounds: cluster{minX: 22, minY: 27, maxX: 27, maxY: 36},
		},
		{
			// The column handle's 24×10 plate.
			name: "horizontal", axis: Horizontal, box: ui.Rect{X: 20, Y: 20, W: 24, H: 10},
			wantCols: 3, wantRows: 2,
			wantBounds: cluster{minX: 27, minY: 22, maxX: 36, maxY: 27},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			img := render(t, 60, 60, func(p *ui.Painter) {
				Grip(p, tc.box, tc.axis, Ink(nil, false))
			})
			cs := clusters(img)
			if len(cs) != 6 {
				t.Fatalf("grip = %d inked clusters, want 6: %+v", len(cs), cs)
			}
			if cols, rows := unique(cs, cluster.centerX), unique(cs, cluster.centerY); cols != tc.wantCols || rows != tc.wantRows {
				t.Fatalf("grip grid = %d columns × %d rows, want %d × %d: %+v", cols, rows, tc.wantCols, tc.wantRows, cs)
			}
			for _, c := range cs {
				if c.width() != 2 || c.height() != 2 {
					t.Fatalf("dot = %d×%d, want 2×2: %+v", c.width(), c.height(), c)
				}
			}
			got := cs[0]
			for _, c := range cs[1:] {
				got.minX, got.minY = min(got.minX, c.minX), min(got.minY, c.minY)
				got.maxX, got.maxY = max(got.maxX, c.maxX), max(got.maxY, c.maxY)
			}
			if got != tc.wantBounds {
				t.Fatalf("grip extent = %+v, want %+v", got, tc.wantBounds)
			}
		})
	}
}

func TestBarIsTwoDIPThickAlongTheLongAxis(t *testing.T) {
	cases := []struct {
		name    string
		box     ui.Rect
		want    cluster
		longLen int
	}{
		{
			// A gap indicator between rows: wide, short, and centred on the
			// old 4 DIP band.
			name: "horizontal", box: ui.Rect{X: 10, Y: 10, W: 60, H: 4},
			want: cluster{minX: 10, minY: 11, maxX: 69, maxY: 12}, longLen: 60,
		},
		{
			// A gap indicator between columns: tall and narrow.
			name: "vertical", box: ui.Rect{X: 10, Y: 10, W: 4, H: 60},
			want: cluster{minX: 11, minY: 10, maxX: 12, maxY: 69}, longLen: 60,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			img := render(t, 80, 80, func(p *ui.Painter) {
				Bar(p, tc.box, s.RGB(37, 99, 235))
			})
			cs := clusters(img)
			if len(cs) != 1 {
				t.Fatalf("bar = %d inked clusters, want 1: %+v", len(cs), cs)
			}
			got := cs[0]
			if got != tc.want {
				t.Fatalf("bar extent = %+v, want %+v", got, tc.want)
			}
			thick := got.height()
			if tc.box.W < tc.box.H {
				thick = got.width()
			}
			if thick != int(BarThickness) {
				t.Fatalf("bar thickness = %d DIP, want %v", thick, BarThickness)
			}
			span := got.width()
			if tc.box.W < tc.box.H {
				span = got.height()
			}
			if span != tc.longLen {
				t.Fatalf("bar span = %d DIP, want %d", span, tc.longLen)
			}
		})
	}
}

func TestInkMatchesTheTableControlInk(t *testing.T) {
	for _, dark := range []bool{false, true} {
		want := theme.MarkdownColors(dark).TableControlInk
		wantColor := s.RGBA(want.R, want.G, want.B, float32(want.A)/255)
		if got := Ink(nil, dark); got != wantColor {
			t.Fatalf("Ink(nil, %v) = %+v, want %+v", dark, got, wantColor)
		}
		// A painter inside a themed subtree knows the appearance better than
		// the caller's flag, so its theme decides.
		name, themed := "light", ui.LightTheme()
		if dark {
			name, themed = "dark", ui.DarkTheme()
		}
		if got := Ink(themed, !dark); got != wantColor {
			t.Fatalf("Ink(%s theme, %v) = %+v, want %+v", name, !dark, got, wantColor)
		}
	}
}

func TestAccentUsesTheThemeAccent(t *testing.T) {
	light, dark := ui.LightTheme(), ui.DarkTheme()
	if got := Accent(light); got != light.Accent {
		t.Fatalf("Accent(light) = %+v, want %+v", got, light.Accent)
	}
	if got := Accent(dark); got != dark.Accent {
		t.Fatalf("Accent(dark) = %+v, want %+v", got, dark.Accent)
	}
	if got := Accent(nil); got != light.Accent {
		t.Fatalf("Accent(nil) = %+v, want the light accent %+v", got, light.Accent)
	}
}

// extent returns the box covering every cluster.
func extent(cs []cluster) cluster {
	got := cs[0]
	for _, c := range cs[1:] {
		got.minX, got.minY = min(got.minX, c.minX), min(got.minY, c.minY)
		got.maxX, got.maxY = max(got.maxX, c.maxX), max(got.maxY, c.maxY)
	}
	return got
}

func TestGripScaledAtOnePaintsGripPixelForPixel(t *testing.T) {
	box := ui.Rect{X: 20, Y: 20, W: 10, H: 24}
	draw := func(scale float32, scaled bool) *image.RGBA {
		return render(t, 60, 60, func(p *ui.Painter) {
			if scaled {
				GripScaled(p, box, Vertical, Ink(nil, false), scale)
				return
			}
			Grip(p, box, Vertical, Ink(nil, false))
		})
	}
	want := draw(0, false)
	// A scale of zero or less means one, so a caller can pass a computed
	// factor without guarding it.
	for _, scale := range []float32{1, 0, -2} {
		got := draw(scale, true)
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Fatalf("GripScaled(scale %v) is not Grip pixel for pixel", scale)
		}
	}
}

func TestGripScaledSpansWithItsScale(t *testing.T) {
	box := ui.Rect{X: 20, Y: 20, W: 10, H: 24}
	for _, tc := range []struct {
		scale float32
		want  float32
	}{{0, 1}, {-2, 1}, {1, 1}, {1.4, 1.4}, {2, 2}} {
		t.Run(fmt.Sprintf("scale %v", tc.scale), func(t *testing.T) {
			img := render(t, 60, 60, func(p *ui.Painter) {
				GripScaled(p, box, Vertical, Ink(nil, false), tc.scale)
			})
			cs := clusters(img)
			if len(cs) != 6 {
				t.Fatalf("grip = %d inked clusters, want 6: %+v", len(cs), cs)
			}
			if cols, rows := unique(cs, cluster.centerX), unique(cs, cluster.centerY); cols != 2 || rows != 3 {
				t.Fatalf("grip grid = %d columns × %d rows, want 2 × 3: %+v", cols, rows, cs)
			}
			// The dots stack along the axis, so the vertical extent is the
			// span the scale must grow: 2 steps plus one dot, 10 DIP at one.
			span, want := float64(extent(cs).height()), float64(10*tc.want)
			if math.Abs(span-want) > 1 {
				t.Fatalf("grip span = %.0f DIP, want %.1f DIP for scale %v", span, want, tc.want)
			}
		})
	}
}

func TestGripScaledAtOnePointFourKeepsSixProportionalDots(t *testing.T) {
	box := ui.Rect{X: 20, Y: 20, W: 10, H: 24}
	base := clusters(render(t, 60, 60, func(p *ui.Painter) {
		Grip(p, box, Vertical, Ink(nil, false))
	}))
	cs := clusters(render(t, 60, 60, func(p *ui.Painter) {
		GripScaled(p, box, Vertical, Ink(nil, false), 1.4)
	}))
	if len(cs) != 6 {
		t.Fatalf("grip = %d inked clusters, want 6: %+v", len(cs), cs)
	}
	span := float64(extent(cs).height())
	baseSpan := float64(extent(base).height())
	if ratio := span / baseSpan; math.Abs(ratio-1.4) > 0.1 {
		t.Fatalf("grip span at 1.4 = %.1f× the scale-1 span, want about 1.4×", ratio)
	}
	for _, c := range cs {
		// A 2.8 DIP dot covers 3 pixels across and 2 or 3 down, depending on
		// where it lands; a 2×2 dot would mean the dots never grew.
		if c.width() < 2 || c.width() > 4 || c.height() < 2 || c.height() > 4 || c.width() < 3 && c.height() < 3 {
			t.Fatalf("dot = %d×%d at scale 1.4, want about 2.8 DIP: %+v", c.width(), c.height(), c)
		}
	}
}

func TestAlphaReadsLouderAsThePointerAndHandAsk(t *testing.T) {
	if !(Alpha(Rest) < Alpha(Hover) && Alpha(Hover) < Alpha(Held)) {
		t.Fatalf("alpha ramp = rest %v, hover %v, held %v, want it increasing", Alpha(Rest), Alpha(Hover), Alpha(Held))
	}
	// The drawer handle's existing opacities, so adopting the ramp keeps it
	// looking exactly as it does today.
	if Alpha(Rest) != 0.28 || Alpha(Hover) != 0.5 || Alpha(Held) != 0.85 {
		t.Fatalf("alpha ramp = %v/%v/%v, want 0.28/0.5/0.85", Alpha(Rest), Alpha(Hover), Alpha(Held))
	}
}

// A grip drawn past the table's size keeps six dots, centred in the caller's
// box: the editor's handle is only a little bigger than the icon's ink, and the
// dots must stay inside it.
func TestGripScaledCentresItsInkInTheBox(t *testing.T) {
	box := ui.Rect{X: 20, Y: 20, W: 12, H: 26}
	cs := clusters(render(t, 80, 80, func(p *ui.Painter) {
		GripScaled(p, box, Vertical, Ink(nil, false), 1.35)
	}))
	if len(cs) != 6 {
		t.Fatalf("grip = %d inked clusters, want 6: %+v", len(cs), cs)
	}
	if cols, rows := unique(cs, cluster.centerX), unique(cs, cluster.centerY); cols != 2 || rows != 3 {
		t.Fatalf("grip grid = %d columns × %d rows, want 2 × 3: %+v", cols, rows, cs)
	}
	ext := extent(cs)
	cx, cy := float64(ext.minX+ext.maxX)/2, float64(ext.minY+ext.maxY)/2
	if math.Abs(cx-26) > 1 || math.Abs(cy-33) > 1 {
		t.Fatalf("grip ink centred on %.1f,%.1f, want the box's middle 26,33", cx, cy)
	}
	if float64(ext.minX) < 20 || float64(ext.minY) < 20 || float64(ext.maxX) > 32 || float64(ext.maxY) > 46 {
		t.Fatalf("grip ink %+v leaves the box %+v", ext, box)
	}
}
