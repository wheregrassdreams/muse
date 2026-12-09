package editor

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// grabbedPictureHeights samples the painted picture over the frames after the
// cursor leaves its block: the restore is the entry run backwards, so the
// picture passes through intermediate heights instead of snapping back.
func restoreHeights(t *testing.T, h *harness, entered, fitted ui.Rect) []float32 {
	t.Helper()
	const step = 30 * time.Millisecond
	var heights []float32
	for i := 0; i < 6; i++ {
		h.tt.Advance(step)
		h.frame()
		heights = append(heights, pictureInkBounds(t, h).H)
	}
	t.Logf("entered %.1f fitted %.1f restore %v", entered.H, fitted.H, heights)
	if entered.H >= fitted.H-1 {
		t.Fatalf("the picture was not shrunk while entered: %.1f of %.1f", entered.H, fitted.H)
	}
	if heights[0] <= entered.H+1 || heights[0] >= fitted.H-1 {
		t.Fatalf("the first restore frame painted %.1f: it jumped from %.1f to %.1f",
			heights[0], entered.H, fitted.H)
	}
	for i := 1; i < len(heights); i++ {
		if heights[i] < heights[i-1]-1 {
			t.Fatalf("the restore went backwards: %v", heights)
		}
	}
	if last := heights[len(heights)-1]; abs(last-fitted.H) > 1 {
		t.Fatalf("the restore ended at %.1f, want the fitted %.1f (%v)", last, fitted.H, heights)
	}
	if h.e.vimImageExit.active {
		t.Fatal("the restore stayed active after it finished")
	}
	return heights
}

func TestLeavingAPictureGrowsItBack(t *testing.T) {
	clickAbove := func(h *harness) {
		line, ok := h.e.caretRect(0)
		if !ok {
			h.t.Fatal("the line above the picture has no geometry")
		}
		h.tt.ClickAt(h.e.elemRect.X+h.e.colX+10, h.e.elemRect.Y+line.Y+line.H/2)
		h.frame()
	}
	cases := []struct {
		name  string
		walk  VimBlockWalk
		leave func(h *harness)
	}{
		{"lines walk upwards", VimWalkLines, func(h *harness) { sendVim(h, "k") }},
		{"one stop downwards", VimWalkOneStop, func(h *harness) { sendVim(h, "j") }},
		{"click above the block", VimWalkLines, clickAbove},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, imageAt := pictureBlockHarness(t, 300, 300, tc.walk)
			moveVimIntoPicture(t, h, imageAt, tc.walk)
			h.tt.Advance(400 * time.Millisecond)
			h.frame()
			entered := pictureInkBounds(t, h)
			_, _, fitted, ok := h.e.pictureGeometry(h.e.leafAt(imageAt))
			if !ok {
				t.Fatal("the picture block has no slot")
			}
			tc.leave(h)
			if !h.e.vimImageExit.active {
				t.Fatalf("leaving the picture did not start the restore (caret %d)", h.e.Caret())
			}
			restoreHeights(t, h, entered, fitted)
		})
	}
}

// TestAnImageBlockNeverShowsItsSourceForACaret pins every way a text caret can
// land inside a picture block's Markdown range: the block keeps its picture,
// and only its source action shows the source.
func TestAnImageBlockNeverShowsItsSourceForACaret(t *testing.T) {
	paths := []struct {
		name string
		run  func(h *harness, imageAt int)
	}{
		{"caret at its first line", func(h *harness, imageAt int) { h.caretAt(imageAt) }},
		{"caret inside its alt text", func(h *harness, imageAt int) { h.caretAt(imageAt + 3) }},
		{"home and end on its line", func(h *harness, imageAt int) {
			h.caretAt(imageAt + 3)
			h.frame()
			h.key(0, ui.KeyEnd)
			h.key(0, ui.KeyHome)
		}},
		{"click above it", func(h *harness, imageAt int) {
			line, ok := h.e.caretRect(0)
			if !ok {
				h.t.Fatal("the line above the picture has no geometry")
			}
			h.tt.ClickAt(h.e.elemRect.X+h.e.colX+10, h.e.elemRect.Y+line.Y+line.H/2)
		}},
		{"drag ending on it", func(h *harness, imageAt int) {
			line, ok := h.e.caretRect(0)
			if !ok {
				h.t.Fatal("the line above the picture has no geometry")
			}
			hit := h.e.imageHits[0]
			h.tt.Press(h.e.elemRect.X+h.e.colX+10, h.e.elemRect.Y+line.Y+line.H/2)
			h.tt.Move(h.e.elemRect.X+hit.box.X+hit.box.W/2, h.e.elemRect.Y+hit.box.Y+hit.box.H/2)
			h.tt.Release(h.e.elemRect.X+hit.box.X+hit.box.W/2, h.e.elemRect.Y+hit.box.Y+hit.box.H/2)
		}},
		{"vim standing on its line", func(h *harness, imageAt int) {
			h.caretAt(imageAt + 3)
			h.frame()
			sendVim(h, "j")
		}},
		{"selection over its source", func(h *harness, imageAt int) {
			h.e.setSessionSelection(imageAt, imageAt+len("![](picture.png)"))
		}},
	}
	for _, p := range paths {
		t.Run(p.name, func(t *testing.T) {
			h, imageAt := pictureBlockHarness(t, 160, 80, VimWalkLines)
			p.run(h, imageAt)
			h.frame()
			h.frame()
			leaf := h.e.leafAt(imageAt)
			if leaf == nil || leaf.view == nil {
				t.Fatal("the picture block has no view")
			}
			if got := leaf.view.disp.text; strings.Contains(got, "![") {
				t.Fatalf("the picture's Markdown showed for a caret inside it: %q (caret %d)", got, h.e.Caret())
			}
			if _, slot, _, ok := h.e.pictureGeometry(leaf); !ok || slot.W <= 0 {
				t.Fatalf("the picture block lost its slot: %+v", leaf.view)
			}
			// And the picture itself is painted: a selection over the hidden
			// source must not lay a band over the picture.
			hit := h.e.imageHits[0]
			box := h.e.painterBox(hit.box)
			ink := rgbaAt(h.tt.Image(), int(box.X+box.W/2), int(box.Y+box.H/2))
			if ink != ui.RGB(pictureInk.R, pictureInk.G, pictureInk.B) {
				t.Fatalf("the picture is tinted at its middle: %+v (painted %+v)", ink, box)
			}
		})
	}
}

// TestTheSelectedSlotOutlineIsTheSlotRect samples the middle of all four edges
// of a selected picture's slot: the outline is the slot's own rounded
// rectangle, not a bar and not the picture's box.
func TestTheSelectedSlotOutlineIsTheSlotRect(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 300, 200, VimWalkLines)
	hit := h.e.imageHits[0]
	h.tt.ClickAt(h.e.elemRect.X+hit.box.X+hit.box.W/2, h.e.elemRect.Y+hit.box.Y+hit.box.H/2)
	h.frame()
	leaf := h.e.leafAt(imageAt)
	if !h.e.blockSelected(leaf) {
		t.Fatal("clicking the picture did not select its block")
	}
	_, slot, _, ok := h.e.pictureGeometry(leaf)
	if !ok {
		t.Fatal("the selected picture has no slot")
	}
	s := h.e.painterBox(slot)
	img := h.tt.Image()

	// What the border is drawn over: the tinted slot surface on the sides,
	// the picture across the top and bottom (the picture is full-height and
	// narrower than the column).
	tinted := over(h.e.lk.accent.Alpha(imageSlotSelectionFill), theme.Slot(false))
	overSlot := over(h.e.lk.accent.Alpha(imageSlotSelectionBorder), tinted)
	overPicture := over(h.e.lk.accent.Alpha(imageSlotSelectionBorder), ui.RGB(pictureInk.R, pictureInk.G, pictureInk.B))
	page := rgbaAt(img, int(h.e.elemRect.X)+4, int(s.Y+s.H/2))

	edges := []struct {
		name   string
		x0, y0 int // the edge's middle
		dx, dy int // the outside direction
		ink    ui.Color
	}{
		{"left", int(s.X), int(s.Y + s.H/2), -1, 0, overSlot},
		{"right", int(s.X+s.W) - 1, int(s.Y + s.H/2), 1, 0, overSlot},
		{"top", int(s.X + s.W/2), int(s.Y), 0, -1, overPicture},
		{"bottom", int(s.X + s.W/2), int(s.Y+s.H) - 1, 0, 1, overPicture},
	}
	for _, e := range edges {
		found := false
		for off := -2; off <= 2; off++ {
			x, y := e.x0+off*e.dx, e.y0+off*e.dy
			if nearColor(rgbaAt(img, x, y), e.ink, 14) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("the slot's %s edge is not outlined: %+v, want near %+v (slot %+v)", e.name, rgbaAt(img, e.x0, e.y0), e.ink, s)
		}
		// Beyond the outline is the page, and inside it is not another outline.
		outside := rgbaAt(img, e.x0+4*e.dx, e.y0+4*e.dy)
		if nearColor(outside, overSlot, 14) || nearColor(outside, overPicture, 14) {
			t.Fatalf("the slot's %s outline is thick: %+v at 4 px out", e.name, outside)
		}
		if e.name == "left" || e.name == "right" {
			if outside != page {
				t.Fatalf("the page outside the slot's %s edge = %+v, want %+v", e.name, outside, page)
			}
		}
		inside := rgbaAt(img, e.x0-4*e.dx, e.y0-4*e.dy)
		if nearColor(inside, overSlot, 14) || nearColor(inside, overPicture, 14) {
			t.Fatalf("the slot's %s outline is doubled: %+v at 4 px in", e.name, inside)
		}
	}
}

// TestTheSelectedSlotKeepsItsLineInsideTheRoundedEdge pins that the block's
// selection paint stops at the slot's rounded edge. The selection is the
// block's own line box — taller than the picture, with square corners — and
// the rounded slot is painted over it, so the line used to show as a band
// under the picture and in the slot's corner cut-outs.
func TestTheSelectedSlotKeepsItsLineInsideTheRoundedEdge(t *testing.T) {
	// A picture wider than the column is scaled to it, so its line box spans
	// the slot and reaches its corners.
	h, imageAt := pictureBlockHarness(t, 2000, 800, VimWalkLines)
	hit := h.e.imageHits[0]
	h.tt.ClickAt(h.e.elemRect.X+hit.box.X+hit.box.W/2, h.e.elemRect.Y+hit.box.Y+hit.box.H/2)
	h.frame()
	leaf := h.e.leafAt(imageAt)
	if !h.e.blockSelected(leaf) {
		t.Fatal("clicking the picture did not select its block")
	}
	_, slot, _, ok := h.e.pictureGeometry(leaf)
	if !ok {
		t.Fatal("the selected picture has no slot")
	}
	s := h.e.painterBox(slot)
	img := h.tt.Image()
	page := rgbaAt(img, int(h.e.elemRect.X)+4, int(s.Y+s.H/2))

	for _, corner := range []struct {
		name string
		x, y int
	}{
		{"top-left", int(s.X), int(s.Y) + 1},
		{"top-right", int(s.X+s.W) - 1, int(s.Y) + 1},
		{"bottom-left", int(s.X), int(s.Y+s.H) - 2},
		{"bottom-right", int(s.X+s.W) - 1, int(s.Y+s.H) - 2},
	} {
		if got := rgbaAt(img, corner.x, corner.y); got != page {
			t.Fatalf("the slot's %s corner cut-out = %+v, want the page %+v (slot %+v)",
				corner.name, got, page, s)
		}
	}
	// The line is taller than the slot, so none of it may show below it.
	for _, x := range []int{int(s.X) + 2, int(s.X + s.W/2), int(s.X+s.W) - 2} {
		if got := rgbaAt(img, x, int(s.Y+s.H)+1); got != page {
			t.Fatalf("the picture's line shows below the slot at x=%d: %+v, want the page %+v", x, got, page)
		}
	}

	// A narrow picture leaves the slot's tint beside it: clipping the line
	// must not take the selected fill away.
	h2, imageAt2 := pictureBlockHarness(t, 160, 80, VimWalkLines)
	hit2 := h2.e.imageHits[0]
	h2.tt.ClickAt(h2.e.elemRect.X+hit2.box.X+hit2.box.W/2, h2.e.elemRect.Y+hit2.box.Y+hit2.box.H/2)
	h2.frame()
	_, slot2, _, ok := h2.e.pictureGeometry(h2.e.leafAt(imageAt2))
	if !ok {
		t.Fatal("the selected narrow picture has no slot")
	}
	s2 := h2.e.painterBox(slot2)
	wantFill := over(h2.e.lk.accent.Alpha(imageSlotSelectionFill), theme.Slot(h2.e.lk.dark))
	if got := rgbaAt(h2.tt.Image(), int(s2.X)+8, int(s2.Y+s2.H/2)); !nearColor(got, wantFill, 2) {
		t.Fatalf("the selected slot's tint beside the picture = %+v, want %+v", got, wantFill)
	}
}
