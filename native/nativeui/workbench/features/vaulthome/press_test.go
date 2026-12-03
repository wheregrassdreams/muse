package vaulthome

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

// pressFixture renders the overview and moves the pointer over a card, so a
// press is compared with the card as it looked under the pointer.
func pressFixture(t *testing.T, mode Mode) (*ui.Tester, *[]Action) {
	t.Helper()
	actions := &[]Action{}
	cards := []Card{
		{Path: "alpha.md", Title: "Alpha"},
		{Path: "beta.md", Title: "Beta"},
	}
	var scroll ui.ScrollState
	var grid GridState
	model := ViewModel{
		Title: "All notes", CountLabel: "2 notes", Mode: mode,
		Width: 552, Cards: cards, Revision: 1, Grid: &grid, Scroll: &scroll,
	}
	tester := ui.NewTester(func(c *ui.Context) {
		Render(c, model, func(action Action) { *actions = append(*actions, action) })
	}, 900, 720)
	for i := 0; i < 4; i++ {
		tester.Frame()
	}
	card, ok := tester.Find("Alpha")
	if !ok {
		t.Fatalf("no Alpha card; texts=%q", tester.Texts())
	}
	tester.Move(card.X+card.W/2, card.Y+card.H/2)
	tester.Frame()
	return tester, actions
}

// TestPressingAHomeCardLeavesItsPaperAlone: the card is the start of the open
// transition, so pressing it must not wash its paper a frame before the sheet
// starts. The action is still on the release, as before.
func TestPressingAHomeCardLeavesItsPaperAlone(t *testing.T) {
	for _, mode := range []struct {
		name string
		mode Mode
	}{{"grid", Grid}, {"list", List}} {
		t.Run(mode.name, func(t *testing.T) {
			tester, actions := pressFixture(t, mode.mode)
			card, ok := tester.Find("Alpha")
			if !ok {
				t.Fatalf("no Alpha card; texts=%q", tester.Texts())
			}
			before := cloneFrame(tester.Image())
			tester.Press(card.X+card.W/2, card.Y+card.H/2)
			tester.Frame()
			if len(*actions) != 0 {
				t.Fatalf("the press opened the note: %+v", *actions)
			}
			if changed := changedPixels(before, tester.Image(), card); changed > 0 {
				t.Fatalf("the card changed under the press: %d pixels, a press wash", changed)
			}
			tester.Release(card.X+card.W/2, card.Y+card.H/2)
			tester.Frame()
			if len(*actions) != 1 || (*actions)[0].Kind != OpenNote {
				t.Fatalf("the release did not open the note: %+v", *actions)
			}
		})
	}
}

// cloneFrame copies the tester's frame, whose buffer the next frame reuses.
func cloneFrame(src *image.RGBA) *image.RGBA {
	out := image.NewRGBA(src.Bounds())
	copy(out.Pix, src.Pix)
	return out
}

// changedPixels counts the pixels that differ inside rect.
func changedPixels(before, after *image.RGBA, rect ui.Rect) int {
	right := min(int(rect.X+rect.W), min(before.Bounds().Dx(), after.Bounds().Dx()))
	bottom := min(int(rect.Y+rect.H), min(before.Bounds().Dy(), after.Bounds().Dy()))
	n := 0
	for y := max(int(rect.Y), 0); y < bottom; y++ {
		for x := max(int(rect.X), 0); x < right; x++ {
			if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				n++
			}
		}
	}
	return n
}
