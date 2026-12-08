package editor

import (
	"testing"

	helix "github.com/wheregrassdreams/muse-editor/text/helix"
)

// TestEnterPictureLandsInTheAltText: Vim entering a picture puts its Markdown
// on the slot's first line, and the caret lands at the first column of the alt
// text rather than on the `!` at the slot's edge. The block is entered, the
// mode is still Normal, and the landing is a convenience, not a new mode.
func TestEnterPictureLandsInTheAltText(t *testing.T) {
	for _, tc := range []struct {
		name string
		walk VimBlockWalk
	}{
		{"lines", VimWalkLines},
		{"one stop", VimWalkOneStop},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, imageAt := pictureSourceHarness(t, 300, 300, "sample")
			opts := h.e.Options()
			opts.VimBlockWalk = tc.walk
			h.e.SetOptions(opts)
			h.e.SetKeymap("vim")
			h.frame()
			moveVimIntoPicture(t, h, imageAt, tc.walk)
			settlePictureSource(h)

			if got, want := h.e.Caret(), imageAt+2; got != want {
				t.Fatalf("Vim's entry caret = %d, want %d, the first column of the alt text", got, want)
			}
			if src := h.e.Source(); src[h.e.Caret()-2:h.e.Caret()] != "![" {
				t.Fatalf("the entry caret %d does not sit after `![` in %q", h.e.Caret(), src[imageAt:])
			}
			if !h.e.pictureEntered(h.e.leafAt(imageAt)) {
				t.Fatal("the entry did not leave the picture's Markdown line in place")
			}
			if got := h.e.VimViewState().Mode; got != helix.ModeNormal {
				t.Fatalf("Vim entered the picture in mode %v, want normal", got)
			}
		})
	}
}

// TestEnterPictureLeavesTheSlotEdgeClean: the caret's accent must not stand on
// the slot's left edge when Vim enters. Sample a column just inside that edge
// across the caret's row and the lines above and below it: the old landing at
// column 0 painted the caret's bar there for the whole row.
func TestEnterPictureLeavesTheSlotEdgeClean(t *testing.T) {
	for _, tc := range []struct {
		name string
		walk VimBlockWalk
	}{
		{"lines", VimWalkLines},
		{"one stop", VimWalkOneStop},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, imageAt := pictureSourceHarness(t, 300, 300, "sample")
			opts := h.e.Options()
			opts.VimBlockWalk = tc.walk
			h.e.SetOptions(opts)
			h.e.SetKeymap("vim")
			h.frame()
			moveVimIntoPicture(t, h, imageAt, tc.walk)
			settlePictureSource(h)

			leaf := h.e.leafAt(imageAt)
			_, slot, _, ok := h.e.pictureGeometry(leaf)
			if !ok {
				t.Fatal("the entered picture has no slot")
			}
			row, ok := h.e.caretRect(h.e.Caret())
			if !ok {
				t.Fatal("the entry caret has no geometry")
			}
			screenSlot, screenRow := screenBox(h, slot), screenBox(h, row)
			lineHeight := int(max(h.e.lk.size*h.e.lk.lh, 1))
			// The caret bar at column 0 is drawn from just below its x across
			// one line height. Sample the row itself and a line above and below
			// it, clamped to the slot.
			bands := [][2]int{
				{int(screenRow.Y) - lineHeight, int(screenRow.Y)},
				{int(screenRow.Y), int(screenRow.Y + screenRow.H)},
				{int(screenRow.Y + screenRow.H), int(screenRow.Y+screenRow.H) + lineHeight},
			}
			for _, x := range []int{int(screenSlot.X), int(screenSlot.X) + 1, int(screenSlot.X) + 2} {
				for _, band := range bands {
					y0, y1 := max(band[0], int(screenSlot.Y)), min(band[1], int(screenSlot.Y+screenSlot.H))
					if y0 >= y1 {
						continue
					}
					if y, found := accentInColumn(h.tt.Image(), h.e.lk.caret, x, y0, y1); found {
						t.Fatalf("the entered picture paints the caret's accent on the slot's left edge: x=%d y=%d (caret %d at %+v)",
							x, y, h.e.Caret(), screenRow)
					}
				}
			}
		})
	}
}

// TestEnterPictureMotionsFromTheAltText: the landing is only where the caret
// starts. Vim's own motions still work from it: 0 and ^ go to the line's
// first column, and $ to the line's last.
func TestEnterPictureMotionsFromTheAltText(t *testing.T) {
	h, imageAt := pictureSourceHarness(t, 300, 300, "sample")
	h.e.SetKeymap("vim")
	h.frame()
	moveVimIntoPicture(t, h, imageAt, VimWalkLines)
	settlePictureSource(h)
	lineStart := lineStartAt(h.e.Source(), imageAt)
	lineEnd := h.e.nativeLineEndAt(imageAt)

	for _, key := range []string{"0", "^"} {
		sendVim(h, key)
		if got := h.e.Caret(); got != lineStart {
			t.Fatalf("%s from the picture's alt text put the caret at %d, want the line's first column %d", key, got, lineStart)
		}
	}
	// Back into the alt text, then to the line's last column.
	h.e.nativeSetCaret(imageAt+2, false)
	h.frame()
	sendVim(h, "$")
	if got, want := h.e.Caret(), lineEnd-1; got != want {
		t.Fatalf("$ from the picture's alt text put the caret at %d, want the line's last column %d", got, want)
	}
}

// TestEnterPictureLandsAfterTheBracketWithoutAlt: an empty alt still has the
// position after `![`, and the entry lands there: the caret is inside the
// node, past the `!` that stands on the slot's edge.
func TestEnterPictureLandsAfterTheBracketWithoutAlt(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 300, 300, VimWalkLines)
	moveVimIntoPicture(t, h, imageAt, VimWalkLines)
	if got, want := h.e.Caret(), imageAt+2; got != want {
		t.Fatalf("the empty-alt entry caret = %d, want the position after `![` %d", got, want)
	}
	if src := h.e.Source(); src[imageAt:imageAt+2] != "![" {
		t.Fatalf("the picture's source does not begin with `![`: %q", src[imageAt:])
	}
}

// TestEnterPictureOffsetFallsBackToTheFirstColumn: a source too short to hold
// the two characters after its start falls back to that start, so the offset
// never runs past the node.
func TestEnterPictureOffsetFallsBackToTheFirstColumn(t *testing.T) {
	if got := pictureEntryOffset(&leaf{start: 7, end: 8}); got != 7 {
		t.Fatalf("a one-byte source landed at %d, want its first column 7", got)
	}
	if got := pictureEntryOffset(&leaf{start: 7, end: 9}); got != 9 {
		t.Fatalf("a two-byte source landed at %d, want the position after `![` 9", got)
	}
	if got := pictureEntryOffset(nil); got != 0 {
		t.Fatalf("a nil leaf landed at %d, want 0", got)
	}
}
