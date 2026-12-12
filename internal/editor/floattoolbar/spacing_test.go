package floattoolbar

import (
	"image"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// TestTheBarKeepsOneButtonGap reads the drawn pixels back: the chip that lifts
// sits in ButtonGap of air on every side, and two neighbouring chips stand
// ButtonGap apart. It is the arithmetic BarSize promises, measured rather than
// restated — the hairline is laid out inside the box, so a row written to the
// outer height once left the chip one step closer to the bottom edge than to
// the top.
func TestTheBarKeepsOneButtonGap(t *testing.T) {
	const x, y = 10, 10
	buttons := []Button{
		{ID: "one", Icon: icons.AlignLeft(), Label: "One", Active: true},
		{ID: "two", Icon: icons.AlignCenter(), Label: "Two", Active: true},
		{ID: "three", Icon: icons.AlignRight(), Label: "Three", Active: true},
	}
	var rect ui.Rect
	appearance := ui.LightTheme()

	tt := ui.NewTester(func() {
		w, h := BarSize(buttons)
		rect = ui.Rect{X: x, Y: y, W: w, H: h}
		ui.Themed(appearance).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#fbfbfb"))).Children(func() {
			Render(Model{Rect: rect, Veil: 1, Open: true, Buttons: buttons})
		})
	}, 240, 100)
	tt.SetScale(1)
	tt.Frame()
	img := tt.Image()

	// The selected chip's fill is the bar's surface under the selected
	// surface tint the app already owns; the bar's surface is read off its own
	// pixels, so the pair is derived rather than copied from the painter.
	bar := at(img, x+int(rect.W)/2, y+2)
	sel := theme.SidebarSelected(true)
	lifted := s.RGB(bar.r, bar.g, bar.b).Mix(s.RGB(255, 255, 255), float32(sel.A)/255)
	chip := rgb{lifted.R, lifted.G, lifted.B}

	// A chip column holds the fill across most of the chip's height, even
	// where the glyph interrupts it; the bar between chips holds none. The
	// rounded corners are the same fill, so the run is the chip's exact box.
	band := func(col int) int {
		n := 0
		for row := int(rect.Y) + int(ButtonGap); row < int(rect.Y)+int(ButtonGap)+int(ChipSize); row++ {
			if nearRGB(at(img, col, row), chip) {
				n++
			}
		}
		return n
	}
	var runs [][2]int
	start := -1
	for col := int(rect.X); col < int(rect.X+rect.W); col++ {
		hit := band(col) >= int(ChipSize)/4
		switch {
		case hit && start < 0:
			start = col
		case !hit && start >= 0:
			runs = append(runs, [2]int{start, col - 1})
			start = -1
		}
	}
	if start >= 0 {
		runs = append(runs, [2]int{start, int(rect.X+rect.W) - 1})
	}
	if len(runs) != len(buttons) {
		t.Fatalf("chip boxes = %v, want one fill per button", runs)
	}

	if got := runs[0][0]; got != x+int(ButtonGap) {
		t.Fatalf("first chip starts at x=%d, want one ButtonGap in from the bar's %d", got, x+int(ButtonGap))
	}
	for i := 1; i < len(runs); i++ {
		if got := runs[i][0] - runs[i-1][1] - 1; float32(got) != ButtonGap {
			t.Fatalf("chips %d and %d stand %d DIP apart, want ButtonGap %v", i-1, i, got, ButtonGap)
		}
	}
	if got := x + int(rect.W) - 1 - runs[len(runs)-1][1]; got != int(ButtonGap) {
		t.Fatalf("last chip ends %d DIP before the bar's right edge, want ButtonGap %v", got, ButtonGap)
	}

	// The first chip's rows, read across its own box: rows carrying the fill
	// from the chip's top edge to its bottom one, the rounded corners
	// included.
	first, last := -1, -1
	for row := int(rect.Y); row < int(rect.Y+rect.H); row++ {
		n := 0
		for col := runs[0][0]; col <= runs[0][1]; col++ {
			if nearRGB(at(img, col, row), chip) {
				n++
			}
		}
		if n >= int(ChipSize)/4 {
			if first < 0 {
				first = row
			}
			last = row
		}
	}
	if got := first - y; got != int(ButtonGap) {
		t.Fatalf("chip starts %d DIP below the bar's top edge, want ButtonGap %v", got, ButtonGap)
	}
	if got := y + int(rect.H) - 1 - last; got != int(ButtonGap) {
		t.Fatalf("chip ends %d DIP above the bar's bottom edge, want ButtonGap %v", got, ButtonGap)
	}
}

// rgb is one opaque pixel.
type rgb struct{ r, g, b uint8 }

// at is the pixel at a point, as bytes.
func at(img *image.RGBA, x, y int) rgb {
	c := img.RGBAAt(x, y)
	return rgb{c.R, c.G, c.B}
}

// nearRGB matches within a step, so an anti-aliased edge or a rounding in the
// wash does not defeat the reading.
func nearRGB(a, b rgb) bool {
	const tol = 2
	d := func(p, q uint8) int {
		if p > q {
			return int(p - q)
		}
		return int(q - p)
	}
	return d(a.r, b.r) <= tol && d(a.g, b.g) <= tol && d(a.b, b.b) <= tol
}

// countInColumn is how many pixels of one column inside rect carry the chip.
func countInColumn(img *image.RGBA, rect ui.Rect, chip rgb, x int) int {
	n := 0
	for y := int(rect.Y); y < int(rect.Y+rect.H); y++ {
		if nearRGB(at(img, x, y), chip) {
			n++
		}
	}
	return n
}
