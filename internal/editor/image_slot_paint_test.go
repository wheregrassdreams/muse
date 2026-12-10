package editor

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// pictureInk is the flat colour of the fixture's picture: it is how a test
// finds where the picture actually landed in the window.
var pictureInk = color.RGBA{R: 90, G: 120, B: 150, A: 255}

// inkBounds is the bounding box of the window pixels matching colour c. The
// picture and the slot are flat fills, so their ink box is the box they were
// painted in.
func inkBounds(img *image.RGBA, c ui.Color) (ui.Rect, bool) {
	minX, minY, maxX, maxY := 1<<30, 1<<30, -1, -1
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if rgbaAt(img, x, y) != c {
				continue
			}
			minX, maxX = min(minX, x), max(maxX, x)
			minY, maxY = min(minY, y), max(maxY, y)
		}
	}
	if maxX < 0 {
		return ui.Rect{}, false
	}
	return ui.Rect{X: float32(minX), Y: float32(minY), W: float32(maxX - minX + 1), H: float32(maxY - minY + 1)}, true
}

func pictureInkBounds(t *testing.T, h *harness) ui.Rect {
	t.Helper()
	box, ok := inkBounds(h.tt.Image(), ui.RGB(pictureInk.R, pictureInk.G, pictureInk.B))
	if !ok {
		t.Fatal("the picture is not painted at all")
	}
	return box
}

func pictureSlotInkBounds(t *testing.T, h *harness) ui.Rect {
	t.Helper()
	box, ok := inkBounds(h.tt.Image(), theme.Slot(false))
	if !ok {
		t.Fatal("the picture's slot is not painted at all")
	}
	return box
}

// scrolledPictureHarness builds a document whose picture sits below enough text
// to scroll it, inside a padded window so the editor's origin is not (0,0), and
// leaves Vim standing in the picture block.
func scrolledPictureHarness(t *testing.T, fillers, w, height int) (h *harness, imageAt, afterAt int) {
	t.Helper()
	dir, name := writePicture(t, w, height, pictureInk)
	var b strings.Builder
	for i := 0; i < fillers; i++ {
		fmt.Fprintf(&b, "filler paragraph %d with a few words in it\n\n", i)
	}
	b.WriteString("## Attachment gallery\n\n")
	imageAt = b.Len()
	b.WriteString("![](" + name + ")\n\n")
	afterAt = b.Len()
	b.WriteString("after the picture, a paragraph long enough to read as the next block\n\nlast line")
	src := b.String()

	h = &harness{t: t}
	h.e = New(src, editorTestOptions(Options{FontSize: 16, Placeholder: "开始写作…"}))
	// 48 px of window padding each side: the editor's origin is where the
	// gutter and the page padding put it, as in the live window.
	h.tt = ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Padding(24, 48).Children(func() {
			h.e.View(c).Grow(1)
		})
	}, 1000, 700)
	h.tt.Frame()
	h.tt.Frame()
	h.e.Focus()
	h.tt.Frame()
	h.e.SetOptions(func() Options {
		opts := h.e.Options()
		opts.BaseDir, opts.VimBlockWalk = dir, VimWalkLines
		return opts
	}())
	h.e.SetKeymap("vim")
	h.caretAt(0)
	for i := 0; i < 20 && h.e.Caret() < imageAt; i++ {
		sendVim(h, "j")
	}
	if state, active := h.e.vimImageRowState(); !active || state.LineStart != imageAt {
		t.Fatalf("Vim is not inside the picture: state=%+v active=%v caret=%d picture=%d", state, active, h.e.Caret(), imageAt)
	}
	// Let any reveal the walk started finish, so a scroll the test asks for is
	// the scroll the next frame paints with.
	h.tt.Advance(400 * time.Millisecond)
	h.frame()
	return h, imageAt, afterAt
}

// scrollDocumentTo scrolls the document and checks the frame kept the offset:
// a reveal still in flight would otherwise paint a different one.
func scrollDocumentTo(t *testing.T, h *harness, y float32) {
	t.Helper()
	h.e.scroll.Y = y
	h.frame()
	h.frame()
	if got := h.e.scroll.Y; abs(got-y) > .5 {
		t.Fatalf("the document did not stay scrolled to %.0f: %.1f", y, got)
	}
}

func TestPictureIsPaintedInsideItsSlotWhenScrolled(t *testing.T) {
	h, imageAt, afterAt := scrolledPictureHarness(t, 5, 300, 300)
	if h.e.elemRect.X < 40 {
		t.Fatalf("the window did not shift the editor as the fixture needs: %+v", h.e.elemRect)
	}
	scrollDocumentTo(t, h, 160)

	_, slot, picture, ok := h.e.pictureGeometry(h.e.leafAt(imageAt))
	if !ok {
		t.Fatal("the picture block has no slot")
	}
	slotInk := pictureSlotInkBounds(t, h)
	ink := pictureInkBounds(t, h)
	t.Logf("slot %+v picture %+v painted slot %+v painted picture %+v elem %+v scroll %.0f",
		slot, picture, slotInk, ink, h.e.elemRect, h.e.scroll.Y)

	if ink.X < slotInk.X-1 || ink.X+ink.W > slotInk.X+slotInk.W+1 {
		t.Fatalf("the picture is painted outside its slot across: slot %+v, picture %+v", slotInk, ink)
	}
	if ink.Y < slotInk.Y-1 || ink.Y+ink.H > slotInk.Y+slotInk.H+1 {
		t.Fatalf("the picture is painted outside its slot down the page: slot %+v, picture %+v", slotInk, ink)
	}
	// The slot's middle is the picture's middle: a picture shifted by the
	// window's origin is still inside a column-wide slot, but not centred.
	if got, want := ink.X+ink.W/2, slotInk.X+slotInk.W/2; abs(got-want) > 2 {
		t.Fatalf("the picture is centred at %.1f, its slot at %.1f", got, want)
	}

	// The next block starts below the picture's slot, so a picture that leaves
	// its slot also overlaps what follows.
	next := h.e.leafAt(afterAt)
	if next == nil {
		t.Fatal("the block below the picture is missing")
	}
	nextTop := h.e.elemRect.Y + next.y
	if ink.Y+ink.H > nextTop+1 {
		t.Fatalf("the picture reaches into the next block: picture bottom %.0f, next block top %.0f", ink.Y+ink.H, nextTop)
	}
}

func TestPictureAndSlotScrollTogether(t *testing.T) {
	h, _, _ := scrolledPictureHarness(t, 5, 300, 300)
	scrollDocumentTo(t, h, 160)
	slotBefore := pictureSlotInkBounds(t, h)
	pictureBefore := pictureInkBounds(t, h)

	const delta = 100
	scrollDocumentTo(t, h, 160+delta)
	slotAfter := pictureSlotInkBounds(t, h)
	pictureAfter := pictureInkBounds(t, h)
	t.Logf("scroll %.0f -> %.0f: slot %+v -> %+v, picture %+v -> %+v",
		h.e.scroll.Y-delta, h.e.scroll.Y, slotBefore, slotAfter, pictureBefore, pictureAfter)

	moved := func(before, after ui.Rect) float32 { return after.Y - before.Y }
	if got := moved(slotBefore, slotAfter); abs(got+delta) > 1 {
		t.Fatalf("the slot moved %.1f for a %d px scroll", got, delta)
	}
	if got := moved(pictureBefore, pictureAfter); abs(got+delta) > 1 {
		t.Fatalf("the picture moved %.1f for a %d px scroll: it is pinned to the window, not the page", got, delta)
	}
	if ink := pictureInkBounds(t, h); ink.X < slotAfter.X-1 || ink.X+ink.W > slotAfter.X+slotAfter.W+1 {
		t.Fatalf("after scrolling, the picture left its slot across: slot %+v, picture %+v", slotAfter, ink)
	}
}

// TestTheEnteredShortPictureShowsItsMarkdown pins what an entered picture too
// short to hold both a line and a picture does: the line is the block's only
// text, so it wins, and the picture is cut down to what is left rather than
// taking the line back.
func TestTheEnteredShortPictureShowsItsMarkdown(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 300, 27, VimWalkLines)
	_, slot, fitted, ok := h.e.pictureGeometry(h.e.leafAt(imageAt))
	if !ok {
		t.Fatal("the picture block has no slot")
	}
	lineHeight := max(h.e.lk.size*h.e.lk.lh, 1)
	if fitted.H >= 2*lineHeight {
		t.Fatalf("the fixture needs a picture under two lines tall: %.1f, line %.1f", fitted.H, lineHeight)
	}
	moveVimToImage(t, h, imageAt)
	h.tt.Advance(400 * time.Millisecond)
	h.frame()

	leaf := h.e.leafAt(imageAt)
	first := strings.SplitN(leaf.view.disp.text, "\n", 2)[0]
	if !strings.HasPrefix(first, "![](") {
		t.Fatalf("the entered short picture shows %q, want its Markdown line", leaf.view.disp.text)
	}
	if _, after, _, ok := h.e.pictureGeometry(leaf); !ok || after != slot {
		t.Fatalf("the entered short picture changed its slot: %+v -> %+v", slot, after)
	}
	// Whatever is left of the picture is below the line, not on it.
	if ink, ok := inkBounds(h.tt.Image(), ui.RGB(pictureInk.R, pictureInk.G, pictureInk.B)); ok && ink.Y < slot.Y+lineHeight-1 {
		t.Fatalf("the entered picture is painted over its Markdown line: %+v (line ends %.1f)", ink, slot.Y+lineHeight)
	}
}

// TestASelectedPictureIsDrawnAtFullSize pins that selection alone never enters
// the Vim shrink: the block's slot wears the selection, the picture keeps its
// box.
func TestASelectedPictureIsDrawnAtFullSize(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 160, 80, VimWalkLines)
	before := h.e.imageHits[0].box
	h.tt.ClickAt(h.e.elemRect.X+before.X+before.W/2, h.e.elemRect.Y+before.Y+before.H/2)
	h.frame()
	h.tt.Advance(400 * time.Millisecond)
	h.frame()
	if !h.e.blockSelected(h.e.leafAt(imageAt)) {
		t.Fatal("clicking the picture did not select its block")
	}
	after := h.e.imageHits[0].box
	if abs(after.W-before.W) > .5 || abs(after.H-before.H) > .5 {
		t.Fatalf("a selected picture was shrunk: %+v, fitted %+v", after, before)
	}
}

// TestEnteringAndLeavingAPictureAlwaysKeepsSomethingToSee walks in and out
// repeatedly, and through a window resize that reflows the slot: every entry
// shows the block's Markdown line, and every leave puts the whole picture back.
func TestEnteringAndLeavingAPictureAlwaysKeepsSomethingToSee(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 300, 27, VimWalkLines)
	_, _, fitted, ok := h.e.pictureGeometry(h.e.leafAt(imageAt))
	if !ok {
		t.Fatal("the picture block has no slot")
	}
	lineHeight := max(h.e.lk.size*h.e.lk.lh, 1)
	for i := 0; i < 3; i++ {
		moveVimToImage(t, h, imageAt)
		h.tt.Advance(400 * time.Millisecond)
		h.frame()
		leaf := h.e.leafAt(imageAt)
		if first := strings.SplitN(leaf.view.disp.text, "\n", 2)[0]; !strings.HasPrefix(first, "![](") {
			t.Fatalf("entry %d shows %q, want the Markdown line", i, leaf.view.disp.text)
		}
		if ink, ok := inkBounds(h.tt.Image(), ui.RGB(pictureInk.R, pictureInk.G, pictureInk.B)); ok && ink.Y < leaf.y+lineHeight-1 {
			t.Fatalf("entry %d painted the picture over its line: %+v", i, ink)
		}
		sendVim(h, "k")
		h.tt.Advance(400 * time.Millisecond)
		h.frame()
		ink, ok := inkBounds(h.tt.Image(), ui.RGB(pictureInk.R, pictureInk.G, pictureInk.B))
		if !ok {
			t.Fatalf("entry %d left the picture unreadable after leaving", i)
		}
		if abs(ink.H-fitted.H) > 1 {
			t.Fatalf("entry %d left the picture %.1f tall, want the fitted %.1f", i, ink.H, fitted.H)
		}
	}

	// A resize reflows the slot while Vim stands in it: the Markdown line
	// follows the new box, and what is painted of the picture is inside it.
	h2, imageAt2 := pictureBlockHarness(t, 2000, 800, VimWalkLines)
	moveVimToImage(t, h2, imageAt2)
	h2.tt.Advance(400 * time.Millisecond)
	h2.frame()
	h2.tt.SetSize(760, 620)
	h2.frame()
	h2.frame()
	leaf := h2.e.leafAt(imageAt2)
	if first := strings.SplitN(leaf.view.disp.text, "\n", 2)[0]; !strings.HasPrefix(first, "![](") {
		t.Fatalf("the resize took the Markdown line away: %q", leaf.view.disp.text)
	}
	_, slot, resized, ok := h2.e.pictureGeometry(leaf)
	if !ok {
		t.Fatal("the resized picture block has no slot")
	}
	if ink, ok := inkBounds(h2.tt.Image(), ui.RGB(pictureInk.R, pictureInk.G, pictureInk.B)); ok {
		screenSlot := h2.e.painterBox(slot)
		if ink.X < screenSlot.X-1 || ink.X+ink.W > screenSlot.X+screenSlot.W+1 ||
			ink.Y < screenSlot.Y-1 || ink.Y+ink.H > screenSlot.Y+screenSlot.H+1 {
			t.Fatalf("after the resize the picture %+v left its slot %+v", ink, screenSlot)
		}
		if ink.H > resized.H+1 {
			t.Fatalf("after the resize the picture is %.1f tall, taller than the fitted %.1f", ink.H, resized.H)
		}
	}
}
