package editor

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// nearCaretAccent tells the caret's accent stroke from everything else in the
// window: a selection tint of the same accent is far paler, so the channel
// slack is small.
func nearCaretAccent(c, accent ui.Color) bool {
	const slack = 8
	diff := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}
	return diff(c.R, accent.R) <= slack && diff(c.G, accent.G) <= slack && diff(c.B, accent.B) <= slack
}

// accentInColumn returns the first y in [y0,y1) whose pixel is the caret
// accent at x.
func accentInColumn(img *image.RGBA, accent ui.Color, x, y0, y1 int) (int, bool) {
	for y := y0; y < y1; y++ {
		if nearCaretAccent(rgbaAt(img, x, y), accent) {
			return y, true
		}
	}
	return 0, false
}

// gutterInk is the pixel at the middle of a marker in the window, and the
// background just left of it.
func gutterInk(h *harness, marker ui.Rect) (ink, bg ui.Color) {
	x := int(h.e.elemRect.X + marker.X)
	y := int(h.e.elemRect.Y + marker.Y + marker.H/2)
	return rgbaAt(h.tt.Image(), x+1, y), rgbaAt(h.tt.Image(), x-3, y)
}

// TestAPictureRowMarkerIsQuietAndRowZeroHasNone pins what a walked picture
// draws: its first row is its Markdown line, where the text caret is the only
// signal, and the rows below it get one short quiet bar in the grip's gutter,
// never an accent strip on the picture's own edge.
func TestAPictureRowMarkerIsQuietAndRowZeroHasNone(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 300, 300, VimWalkLines)
	moveVimToImage(t, h, imageAt)
	// The entry shrinks the picture; the marker's rows are the settled ones.
	h.tt.Advance(400 * time.Millisecond)
	h.frame()

	leaf := h.e.leafAt(imageAt)
	_, slot, _, ok := h.e.pictureGeometry(leaf)
	if !ok {
		t.Fatal("the picture block has no slot")
	}
	screen := screenBox(h, slot)
	lineHeight := max(h.e.lk.size*h.e.lk.lh, 1)
	accent := h.e.lk.caret

	// Row 0 is the Markdown line: no marker of its own. Park the caret in the
	// line so the text caret cannot stand at the slot's edge and be mistaken
	// for one, then the edge must be free of accent down the whole slot.
	if _, marked := h.e.vimImageRowMarkerRect(leaf); marked {
		t.Fatal("row 0, the Markdown line, has a row marker of its own")
	}
	h.e.setSessionSelection(imageAt+3, imageAt+3)
	h.e.wantReveal = true
	h.frame()
	for _, x := range []int{int(screen.X) - 1, int(screen.X), int(screen.X) + 1} {
		if y, found := accentInColumn(h.tt.Image(), accent, x, int(screen.Y), int(screen.Y+screen.H)); found {
			t.Fatalf("row 0 paints accent ink at the slot's edge: x=%d y=%d", x, y)
		}
	}

	// Each row below the Markdown line puts one bar in the gutter, level with
	// the row and clear of the slot's edge.
	grip, ok := h.e.blockGripRect(leaf)
	if !ok {
		t.Fatal("the picture block has no grip gutter")
	}
	for row := 1; row <= 3; row++ {
		sendVim(h, "j")
		h.frame()
		state, active := h.e.vimImageRowState()
		if !active || state.Row != row {
			t.Fatalf("j left row %+v active=%v, want row %d", state, active, row)
		}
		marker, marked := h.e.vimImageRowMarkerRect(leaf)
		if !marked {
			t.Fatalf("row %d has no gutter marker", row)
		}
		if got, want := marker.W, float32(2); abs(got-want) > .01 {
			t.Fatalf("row %d marker is %.2f wide, want %.0f (a bar, not a caret)", row, got, want)
		}
		if got, want := marker.Y, slot.Y+float32(row)*lineHeight; abs(got-want) > .6 {
			t.Fatalf("row %d marker y = %.1f, want the row's %.1f", row, got, want)
		}
		if got, want := marker.H, lineHeight; abs(got-want) > .6 {
			t.Fatalf("row %d marker is %.1f tall, want one line %.1f", row, got, want)
		}
		if marker.X < grip.X || marker.X+marker.W > grip.X+grip.W {
			t.Fatalf("row %d marker %+v is not in the grip's gutter %+v", row, marker, grip)
		}
		if marker.X+marker.W > slot.X-1 {
			t.Fatalf("row %d marker %+v reaches the slot's edge %.1f", row, marker, slot.X)
		}
		// The picture's edge carries no accent, and the bar shows the quiet
		// gutter ink rather than the caret's.
		for _, x := range []int{int(screen.X), int(screen.X) + 1} {
			if y, found := accentInColumn(h.tt.Image(), accent, x, int(screen.Y+marker.Y), int(screen.Y+marker.Y+marker.H)); found {
				t.Fatalf("row %d paints accent ink on the slot's edge: x=%d y=%d", row, x, y)
			}
		}
		ink, bg := gutterInk(h, marker)
		if nearCaretAccent(ink, accent) {
			t.Fatalf("row %d marker ink %+v is the caret accent", row, ink)
		}
		quiet := theme.SidebarIconQuiet(h.e.lk.dark)
		wantInk := over(quiet, bg)
		if abs(float32(ink.R)-float32(wantInk.R)) > 2 ||
			abs(float32(ink.G)-float32(wantInk.G)) > 2 ||
			abs(float32(ink.B)-float32(wantInk.B)) > 2 {
			t.Fatalf("row %d marker ink %+v, want the quiet gutter ink %+v over %+v", row, ink, quiet, bg)
		}
	}

	// Walking back to the Markdown line puts the marker away.
	for row := 3; row > 0; row-- {
		sendVim(h, "k")
		h.frame()
	}
	if _, marked := h.e.vimImageRowMarkerRect(leaf); marked {
		t.Fatal("back on row 0, the row marker is still drawn")
	}
}

// TestAVimPictureRowWithoutGutterPaintsNoMarker: a window too narrow to hold
// the grip has no gutter either, so the walked row draws no bar rather than
// putting one over the text.
func TestAVimPictureRowWithoutGutterPaintsNoMarker(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 300, 300, VimWalkLines)
	moveVimToImage(t, h, imageAt)
	h.tt.SetSize(128, 700)
	h.frame()
	h.frame()
	leaf := h.e.leafAt(imageAt)
	if _, ok := h.e.blockGripRect(leaf); ok {
		t.Skip("the fixture's narrow window still leaves a grip gutter")
	}
	sendVim(h, "j")
	h.frame()
	state, active := h.e.vimImageRowState()
	if !active || state.Row != 1 {
		t.Fatalf("the narrow window lost the row walk: %+v active=%v", state, active)
	}
	if marker, marked := h.e.vimImageRowMarkerRect(leaf); marked {
		t.Fatalf("a window with no gutter still paints a marker: %+v", marker)
	}
}
