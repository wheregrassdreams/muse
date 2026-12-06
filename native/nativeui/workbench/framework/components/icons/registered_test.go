package icons

import (
	"image/color"
	"strings"
	"testing"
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

// TestPanelRightMarkIsTheLeftMarkMirrored: the inspector toggle must be the
// left toggle's mark in the other hand, not the catalog's own panel-right.
// The frame is symmetric, so a pixel-for-pixel horizontal reflection of the
// left mark has to equal the registered right mark; the divider moving from
// x=9 to x=15 is the only visible difference.
func TestPanelRightMarkIsTheLeftMarkMirrored(t *testing.T) {
	source, ok := registered["panel-right-mark"]
	if !ok {
		t.Fatal("panel-right-mark is not registered")
	}
	if !strings.Contains(source, `stroke-width="2"`) {
		t.Fatalf("panel-right-mark is not at Lucide's 2 stroke: %s", source)
	}
	if strings.Contains(source, "M9 3v18") || !strings.Contains(source, "M15 3v18") {
		t.Fatalf("panel-right-mark does not carry the reflected divider: %s", source)
	}
	left := PanelLeftClose()
	right := PanelRightMark()
	if right != PanelRightMark() {
		t.Fatal("panel-right-mark was parsed more than once")
	}
	const size = 96
	l := left.Image(size, size, color.Black)
	r := right.Image(size, size, color.Black)
	for y := range size {
		for x := range size {
			want := l.RGBAAt(size-1-x, y)
			got := r.RGBAAt(x, y)
			if want != got {
				t.Fatalf("right mark differs from the reflected left mark at (%d,%d): %v vs %v", x, y, got, want)
			}
		}
	}
}
