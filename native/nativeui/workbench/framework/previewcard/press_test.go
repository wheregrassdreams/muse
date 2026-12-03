package previewcard

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
	"muse/theme"
)

// pressCard draws one paper card with the given press behaviour and returns
// its frame while held down.
func pressCard(t *testing.T, noPressWash bool) (ui.Rect, color.RGBA, color.RGBA) {
	t.Helper()
	var card ui.Rect
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(20).Children(func() {
			el := Render(c, ViewModel{
				Title: "A note", Width: 220, Height: 280,
				Surface: GridSurface, NoPressWash: noPressWash,
				OnClick: func() {},
			})
			card = el.Bounds()
		})
	}, 300, 360)
	tester.Frame()
	tester.Frame()
	tester.Move(card.X+card.W/2, card.Y+card.H/2)
	tester.Frame()
	// A corner inside the paper, clear of the title and the reading padding.
	probeX, probeY := int(card.X+12), int(card.Y+card.H-12)
	rest := tester.Image().RGBAAt(probeX, probeY)
	tester.Press(card.X+card.W/2, card.Y+card.H/2)
	tester.Frame()
	pressed := tester.Image().RGBAAt(probeX, probeY)
	return card, rest, pressed
}

// TestThePressWashIsStillTheDefault: every surface that has not asked for the
// flight keeps the darkened sheet while the card is held.
func TestThePressWashIsStillTheDefault(t *testing.T) {
	_, rest, pressed := pressCard(t, false)
	if rest == pressed {
		t.Fatalf("the card did not wash under the press: %+v both times", rest)
	}
}

// TestNoPressWashKeepsThePaper: the collection overview opens a sheet from the
// card, so its press must leave the paper as it was; a wash there is a flash
// before the transition moves anything.
func TestNoPressWashKeepsThePaper(t *testing.T) {
	card, rest, pressed := pressCard(t, true)
	if rest != pressed {
		t.Fatalf("the card washed under the press despite NoPressWash: %+v -> %+v", rest, pressed)
	}
	if !samePaper(rest, theme.Paper(false)) {
		t.Fatalf("the unpressed card is %+v, not the paper %+v", rest, theme.Paper(false))
	}
	_ = card
}

func samePaper(a color.RGBA, b ui.Color) bool {
	d := func(x, y uint8) int {
		if x > y {
			return int(x - y)
		}
		return int(y - x)
	}
	return d(a.R, b.R) <= 2 && d(a.G, b.G) <= 2 && d(a.B, b.B) <= 2
}
