package tabstriplegacy

import (
	"image"
	"image/color"
	"reflect"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// heldScaleX is the squeeze a held pill reaches: tabPressDepth in the shell.
// The view insets each side by half of the 3% the scale takes off the width.
const heldScaleX = 0.97

// pressTester renders the strip over the paper, with a model the test can
// change between frames so one tab can be held and let go.
func pressTester(model *ViewModel, actions *[]Action) *ui.Tester {
	return ui.NewTesterWith(func() {
		c := ui.Current()
		// TODO(mygo 1.0): .Background(theme.Paper(c.Theme().Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Paper(c.Theme().Dark))).Children(func() {
			Render(*model, func(action Action) {
				if actions != nil {
					*actions = append(*actions, action)
				}
			})
		})
	}, 900, 72, ui.TesterOptions{})
}

// pillFill is the active Inline pill's fill: the sidebar's selected grey on
// the paper, which the transparent bar shows outside the pill.
func pillFill(dark bool) s.Color {
	return theme.SidebarSelected(dark).Over(theme.Paper(dark))
}

// fillEdge reports where a row of the image first and last takes the pill's
// fill, scanning out from the pill's own edges so antialiasing at the rim
// does not decide the answer.
func fillEdge(img *image.RGBA, y, left, right int, fill color.RGBA) (int, int) {
	first, last := -1, -1
	for x := left - 3; x < right+3; x++ {
		if pixelDistance(img.RGBAAt(x, y), fill) < 12 {
			if first < 0 {
				first = x
			}
			last = x
		}
	}
	return first, last
}

// TestAHeldTabNarrowsItsFillWithoutMovingAnything is the press contract: only
// the painted fill narrows, by half the 3% scale per side, while the boxes,
// the neighbours and the close slot's hit target stay exactly where they rest.
func TestAHeldTabNarrowsItsFillWithoutMovingAnything(t *testing.T) {
	const title = "A document with unsaved changes"
	model := ViewModel{Mode: Card, Tabs: []Tab{
		{ID: "a", Title: title, Active: true},
		{ID: "b", Title: "Beta"},
	}}
	var actions []Action
	tester := pressTester(&model, &actions)
	tester.Frame()

	restPill, ok := tester.Find(title)
	if !ok {
		t.Fatal("the resting pill is not on screen")
	}
	restNeighbour, ok := tester.Find("Beta")
	if !ok {
		t.Fatal("the resting neighbour is not on screen")
	}
	restClose, ok := tester.Find(closeLabel(title))
	if !ok {
		t.Fatal("the resting close slot is not on screen")
	}
	centerY := int(restPill.Y + restPill.H/2)
	fill := rgba(pillFill(false))
	restFirst, restLast := fillEdge(tester.Image(), centerY, int(restPill.X), int(restPill.X+restPill.W), fill)
	if restFirst != int(restPill.X) || restLast != int(restPill.X+restPill.W)-1 {
		t.Fatalf("the resting fill runs %d..%d, want the whole pill %v", restFirst, restLast, restPill)
	}

	// A held pill, at the squeeze the shell's pressDepth settles on.
	model.Press = &Press{ID: "a", ScaleX: heldScaleX}
	tester.Frame()
	heldPill, _ := tester.Find(title)
	heldNeighbour, _ := tester.Find("Beta")
	heldClose, _ := tester.Find(closeLabel(title))
	if heldPill != restPill || heldNeighbour != restNeighbour || heldClose != restClose {
		t.Fatalf("a held press moved the layout: pill %v -> %v, neighbour %v -> %v, close %v -> %v",
			restPill, heldPill, restNeighbour, heldNeighbour, restClose, heldClose)
	}

	// The documented inset: half of the 3% the scale takes off, per side.
	inset := restPill.W * (1 - heldScaleX) / 2
	heldFirst, heldLast := fillEdge(tester.Image(), centerY, int(restPill.X), int(restPill.X+restPill.W), fill)
	if got := float64(heldFirst) - float64(restPill.X); got < float64(inset)-1 || got > float64(inset)+1 {
		t.Fatalf("the held fill starts %v DIP in, want %v", got, inset)
	}
	if got := float64(restPill.X+restPill.W-1) - float64(heldLast); got < float64(inset)-1 || got > float64(inset)+1 {
		t.Fatalf("the held fill ends %v DIP in, want %v", got, inset)
	}
	// Outside the narrower paint is the bar again, not a dimmed pill.
	outside := tester.Image().RGBAAt(int(restPill.X)+1, centerY)
	if pixelDistance(outside, rgba(theme.Paper(false))) > 2 {
		t.Fatalf("the held fill still paints its old edge: %v, want the bar's paper", outside)
	}
	// The content is still above the fill while held: the document icon.
	iconLeft := int(restPill.X) + int(tabPadX)
	iconInk := 0
	for x := iconLeft; x < iconLeft+int(tabIcon); x++ {
		for y := centerY - int(tabIcon)/2; y <= centerY+int(tabIcon)/2; y++ {
			if pixelDistance(tester.Image().RGBAAt(x, y), fill) > 40 {
				iconInk++
			}
		}
	}
	if iconInk == 0 {
		t.Fatal("the held pill hides its content: no document icon over the fill")
	}
	// The close slot answers even while the pill is held.
	if err := tester.Click(closeLabel(title)); err != nil {
		t.Fatalf("the held pill's close slot: %v", err)
	}
	if want := []Action{{Kind: Close, TabID: "a"}}; !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}
}

// TestReleasingATabPaintsItExactlyAsAtRest samples the fill's edge pixels
// before, during and after the press: a release, and a scale already back at
// 1, must repaint the resting pill byte for byte.
func TestReleasingATabPaintsItExactlyAsAtRest(t *testing.T) {
	const title = "A document with unsaved changes"
	model := ViewModel{Mode: Card, Tabs: []Tab{{ID: "a", Title: title, Active: true}}}
	tester := pressTester(&model, nil)
	tester.Frame()

	pill, ok := tester.Find(title)
	if !ok {
		t.Fatal("the resting pill is not on screen")
	}
	centerY := int(pill.Y + pill.H/2)
	left, right := int(pill.X)-2, int(pill.X+pill.W)+2
	row := func() []color.RGBA {
		img := tester.Image()
		out := make([]color.RGBA, 0, right-left)
		for x := left; x <= right; x++ {
			out = append(out, img.RGBAAt(x, centerY))
		}
		return out
	}
	rest := row()

	model.Press = &Press{ID: "a", ScaleX: heldScaleX}
	tester.Frame()
	held := row()
	if reflect.DeepEqual(held, rest) {
		t.Fatal("the held pill paints exactly as at rest: the press narrows nothing")
	}

	// The spring passes through 1 and the shell then drops the press.
	model.Press = &Press{ID: "a", ScaleX: 1}
	tester.Frame()
	if settled := row(); !reflect.DeepEqual(settled, rest) {
		t.Fatal("a scale of 1 does not paint the resting pill")
	}
	model.Press = nil
	tester.Frame()
	if released := row(); !reflect.DeepEqual(released, rest) {
		t.Fatal("the released pill does not paint exactly as at rest")
	}
}
