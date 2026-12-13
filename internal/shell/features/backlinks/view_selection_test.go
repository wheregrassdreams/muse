package backlinks

import (
	"fmt"
	"image"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	pickerui "github.com/wheregrassdreams/tarn/internal/ui/widgets/picker"
	"github.com/wheregrassdreams/tarn/vault/links"
)

// TestSelectedBacklinkWearsTheRowToken pins the list to the app's one row
// selection: the selected source takes theme.RowSelected over the sheet, not
// a blue of its own, and the accent is not painted anywhere on the row.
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
			var state pickerui.State
			var th ui.Theme
			tester := ui.NewTesterWith(func() {
				c := ui.Current()
				th = *c.Theme()
				Render(model, &state, func(Action) {})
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
			page := pixel(img, int(other.X)-4, int(other.Y+other.H/2))
			got := pixel(img, int(selected.X)-4, int(selected.Y+selected.H/2))
			if want := over(theme.RowSelected(dark), page); !nearColor(got, want, 2) {
				t.Fatalf("selected source = %+v, want the row token over the sheet %+v", got, want)
			}
			if got == page {
				t.Fatalf("the selected source is the sheet: %+v", got)
			}
			// The accent is reserved for focus rings: the selection is not a
			// blue wash, and the old preview's accent band is gone with it.
			if accent := over(th.Accent.Alpha(0.12), page); nearColor(got, accent, 6) {
				t.Fatalf("selected source reads as the accent: %+v", got)
			}
		})
	}
}

// TestHoverMovesTheOneSelection is the family's rule (§picker family 5): the
// pointer's row and the keyboard's row are the same state, so hovering asks
// the surface for that index rather than painting a second highlight.
func TestHoverMovesTheOneSelection(t *testing.T) {
	model := Model{
		Ready: true,
		Incoming: []links.BacklinkSource{
			{Source: "alpha/one.md"},
			{Source: "beta/two.md"},
		},
	}
	var state pickerui.State
	var actions []Action
	tester := ui.NewTester(func() {
		Render(model, &state, func(action Action) { actions = append(actions, action) })
	}, 900, 700)
	tester.Frame()
	other, ok := tester.Find("two.md")
	if !ok {
		t.Fatalf("the second row is missing: %q", tester.Texts())
	}
	tester.MoveTo(ui.Point{X: other.X + other.W/2, Y: other.Y + other.H/2})
	tester.Frame()
	found := false
	for _, action := range actions {
		if action.Kind == Select && action.Index == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("hovering the second row did not ask for index 1: %+v", actions)
	}
}

// pixel reads a rendered pixel as a theme colour.
func pixel(img *image.RGBA, x, y int) s.Color {
	c := img.RGBAAt(x, y)
	return s.RGB(c.R, c.G, c.B)
}

// over composites an alpha colour onto an opaque one, as the row's fill does.
func over(fg, bg s.Color) s.Color {
	a := float32(fg.A) / 255
	channel := func(f, b uint8) uint8 {
		return uint8(float32(f)*a + float32(b)*(1-a) + .5)
	}
	return s.RGB(channel(fg.R, bg.R), channel(fg.G, bg.G), channel(fg.B, bg.B))
}

func nearColor(a, b s.Color, tolerance int) bool {
	near := func(x, y uint8) bool {
		d := int(x) - int(y)
		return d >= -tolerance && d <= tolerance
	}
	return near(a.R, b.R) && near(a.G, b.G) && near(a.B, b.B)
}
