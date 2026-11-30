package backlinks

import (
	"fmt"
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	"muse/theme"
	"muse/ui/scrollbar"
	"muse/vault/links"
)

// TestSelectedBacklinkWearsTheRowToken pins the backlinks list to the app's one
// row selection: the selected source takes theme.RowSelected over the sheet,
// not a blue of its own, and the hover is the shared row hover.
func TestSelectedBacklinkWearsTheRowToken(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%v", dark), func(t *testing.T) {
			model := Model{
				Ready: true,
				Incoming: []links.BacklinkSource{
					{Source: "alpha/one.md"},
					{Source: "beta/two.md"},
				},
			}
			var scroll ui.ScrollState
			var indicator scrollbar.Indicator
			var th ui.Theme
			tester := ui.NewTesterWith(func(c *ui.Context) {
				th = *c.Theme()
				Render(c, model, &scroll, &indicator, func(Action) {})
			}, 900, 700, ui.TesterOptions{Dark: dark})
			tester.Frame()
			img := tester.Image()

			selected, ok := tester.Find("one.md")
			if !ok {
				t.Fatalf("the selected source is missing; texts=%q", tester.Texts())
			}
			other, ok := tester.Find("two.md")
			if !ok {
				t.Fatalf("the unselected source is missing; texts=%q", tester.Texts())
			}
			page := pixel(img, int(other.X)-2, int(other.Y+other.H/2))
			got := pixel(img, int(selected.X)-2, int(selected.Y+selected.H/2))
			if want := over(theme.RowSelected(dark), page); !nearColor(got, want, 2) {
				t.Fatalf("selected source = %+v, want the row token over the sheet %+v", got, want)
			}
			if got == page {
				t.Fatalf("the selected source is the sheet: %+v", got)
			}

			tester.Move(other.X+other.W/2, other.Y+other.H/2)
			tester.Frame()
			img = tester.Image()
			hover := pixel(img, int(other.X)-2, int(other.Y+other.H/2))
			if want := over(theme.RowHover(th.SurfaceHover), page); !nearColor(hover, want, 2) {
				t.Fatalf("hovered source = %+v, want the row hover over the sheet %+v", hover, want)
			}
			if hover == got {
				t.Fatalf("hover and selection are one paint: %+v", hover)
			}
		})
	}
}

// pixel reads a rendered pixel as a theme colour.
func pixel(img *image.RGBA, x, y int) ui.Color {
	c := img.RGBAAt(x, y)
	return ui.RGB(c.R, c.G, c.B)
}

// over composites an alpha colour onto an opaque one, as the row's fill does.
func over(fg, bg ui.Color) ui.Color {
	a := float32(fg.A) / 255
	channel := func(f, b uint8) uint8 {
		return uint8(float32(f)*a + float32(b)*(1-a) + .5)
	}
	return ui.RGB(channel(fg.R, bg.R), channel(fg.G, bg.G), channel(fg.B, bg.B))
}

func nearColor(a, b ui.Color, tolerance int) bool {
	near := func(x, y uint8) bool {
		d := int(x) - int(y)
		return d >= -tolerance && d <= tolerance
	}
	return near(a.R, b.R) && near(a.G, b.G) && near(a.B, b.B)
}
