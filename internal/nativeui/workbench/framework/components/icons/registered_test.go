package icons

import (
	"image/color"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestFullscreenIsRegisteredByID: the chrome asks for the mark by catalog id,
// and the parse is cached, as every other icon's is.
func TestFullscreenIsRegisteredByID(t *testing.T) {
	icon := Registered("fullscreen")
	if icon == nil {
		t.Fatal("fullscreen is not registered")
	}
	if icon != Fullscreen() || icon != Fullscreen() {
		t.Fatal("fullscreen was parsed more than once")
	}
	if _, ok := registered["fullscreen"]; !ok {
		t.Fatal("fullscreen has no registered source")
	}
}

// TestFullscreenDrawsFourCornersAndNoFrame: the expand control wants the four
// corner brackets, not the catalog's framed-screen variant with an inner rect.
// The centre of an edge is empty in ours and inked by that rect in the
// catalog's asset, so the two marks are not interchangeable.
func TestFullscreenDrawsFourCornersAndNoFrame(t *testing.T) {
	icon := Fullscreen()
	img := icon.Image(96, 96, color.Black)
	// The top-left bracket is inked at its corner joint (4,4 units -> 16,16
	// px at 96), and the middle of the top edge between the brackets is not.
	if a := img.RGBAAt(16, 16).A; a == 0 {
		t.Fatal("the fullscreen mark has no ink in its top-left corner")
	}
	if a := img.RGBAAt(48, 32).A; a != 0 {
		t.Fatalf("the fullscreen mark has ink on the inner frame at (48,32): alpha %d", a)
	}
	catalog, ok := Lookup("fullscreen")
	if !ok {
		t.Fatal("the catalog lost its own fullscreen asset")
	}
	if a := catalog.Image(96, 96, color.Black).RGBAAt(48, 32).A; a == 0 {
		t.Fatal("the catalog's fullscreen no longer draws its inner frame; the registered mark may now be redundant")
	}
}

// TestWikiMarksKeepLucideStroke: the picker draws both marks at 14 DIP, where
// the hand-parsed 1.8 stroke was the tell. They are Lucide's own paths at its
// 2 stroke, registered by id so no call site carries a path.
func TestWikiMarksKeepLucideStroke(t *testing.T) {
	for _, id := range []string{"wiki-note", "wiki-image"} {
		source, ok := registered[id]
		if !ok {
			t.Fatalf("%s is not registered", id)
		}
		if !strings.Contains(source, `stroke-width="2"`) {
			t.Fatalf("%s is not at Lucide's 2 stroke: %s", id, source)
		}
		if strings.Contains(source, `stroke-width="1.8"`) {
			t.Fatalf("%s kept the old hand-parsed 1.8 stroke", id)
		}
		if Registered(id) == nil {
			t.Fatalf("%s does not resolve", id)
		}
	}
}

// TestPanelMarksAreOneMirroredFamily: the two sidebar toggles must be one
// family in two hands — SVG Repo's filled sidebar pair, not a line mark beside
// a filled one. The right asset is its own SVG Repo drawing rather than a
// numeric reflection of the left path data, so the test holds the mirror at
// the render's level: the left mark carries its panel and its three lines on
// the left of the frame, the right mark on the right, and the two share the
// same total ink.
func TestPanelMarksAreOneMirroredFamily(t *testing.T) {
	for _, id := range []string{"panel-left-mark", "panel-right-mark"} {
		source, ok := registered[id]
		if !ok {
			t.Fatalf("%s is not registered", id)
		}
		if strings.Contains(source, "stroke") {
			t.Fatalf("%s is not the filled SVG Repo family: %s", id, source)
		}
		if Registered(id) == nil {
			t.Fatalf("%s does not resolve", id)
		}
	}
	const size = 112 // 2 px per 56-unit grid unit
	// halfInk counts the mark's ink in one half of the frame. The frame's own
	// outline crosses both halves, so the mirror is read as a difference: the
	// filled panel and its three lines sit wholly in one half.
	halfInk := func(icon *ui.SVG, right bool) int {
		img := icon.Image(size, size, color.Black)
		n := 0
		for y := 0; y < size; y++ {
			for x := 0; x < size; x++ {
				if (x >= size/2) != right {
					continue
				}
				if a := img.RGBAAt(x, y).A; a > 0 {
					n++
				}
			}
		}
		return n
	}
	left, right := PanelLeftClose(), PanelRightMark()
	leftBias := halfInk(left, false) - halfInk(left, true)
	rightBias := halfInk(right, true) - halfInk(right, false)
	if leftBias <= 0 || rightBias <= 0 {
		t.Fatalf("the pair lost its handedness: left bias %d, right bias %d", leftBias, rightBias)
	}
	drift := leftBias - rightBias
	if drift < 0 {
		drift = -drift
	}
	if drift*10 > leftBias {
		t.Fatalf("the pair's mirror drifted by more than 10%%: left bias %d, right bias %d", leftBias, rightBias)
	}
}
