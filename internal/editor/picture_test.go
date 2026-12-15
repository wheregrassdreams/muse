package editor

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	helix "github.com/wheregrassdreams/tarn/editor/core/text/helix"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// assertSelectedPictureSlot pins the paints a selected picture block wears:
// the accent tint on its slot and the accent outline around it.
func assertSelectedPictureSlot(t *testing.T, h *harness, at int) {
	t.Helper()
	_, slot, _, ok := h.e.pictureGeometry(h.e.leafAt(at))
	if !ok {
		t.Fatalf("the picture block has no slot")
	}
	s := screenBox(h, slot)
	img := h.tt.Image()
	wantFill := over(h.e.lk.accent.Alpha(imageSlotSelectionFill), theme.Slot(h.e.lk.dark))
	if got := rgbaAt(img, int(s.X)+8, int(s.Y+s.H/2)); !nearColor(got, wantFill, 3) {
		t.Fatalf("the selected slot's fill = %+v, want %+v (slot %+v)", got, wantFill, s)
	}
	wantBorder := over(h.e.lk.accent.Alpha(imageSlotSelectionBorder), theme.Slot(h.e.lk.dark))
	found := false
	for x := int(math.Round(float64(s.X))) - 1; x <= int(math.Round(float64(s.X)))+2; x++ {
		if nearColor(rgbaAt(img, x, int(s.Y+s.H/2)), wantBorder, 12) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("no accent outline on the picture slot %+v, want %+v", s, wantBorder)
	}
}

// TestAPictureBlockSelectsWhateverItsPixels: the block's face is a press on
// it, whatever its bitmap is doing. A pending decode, a failed asset, a
// missing file and a format nothing decodes all select the block, and the
// preview stays a deliberate double-click.
func TestAPictureBlockSelectsWhateverItsPixels(t *testing.T) {
	broken := []byte("this is not a picture")
	for _, tc := range []struct {
		name    string
		embed   string
		file    string
		data    []byte
		pending bool
	}{
		{"pending animated gif", "![[animation.gif]]", "", nil, true},
		{"failed decode", "![broken](broken.png)", "broken.png", broken, false},
		{"missing file", "![[missing.png]]", "", nil, false},
		{"heic", "![[a.heic]]", "a.heic", broken, false},
		{"tiff", "![[a.tiff]]", "a.tiff", broken, false},
		{"ico", "![[a.ico]]", "a.ico", broken, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.pending {
				dir, _ = writeAnimatedGIF(t, 160, 80, 3, pictureInk)
			} else if tc.file != "" {
				if err := os.WriteFile(filepath.Join(dir, tc.file), tc.data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			src := "before\n\n" + tc.embed + "\n\nafter"
			var previewed string
			h := newHarness(t, src)
			opts := h.e.Options()
			opts.BaseDir = dir
			opts.OnImagePreview = func(path string) { previewed = path }
			h.e.SetOptions(opts)
			h.frame()
			h.frame()
			if len(h.e.imageHits) == 0 {
				t.Fatalf("the picture is not painted; source=%q", src)
			}
			at := strings.Index(src, tc.embed)
			hit := h.e.imageHits[0]
			if tc.pending {
				// The decode queue has not composed the first frame yet.
				hit.obj.bmp = nil
				if hit.obj.mediaImage != nil {
					hit.obj.mediaImage.Bitmap = nil
				}
			}
			x, y := h.e.elemRect.X+hit.box.X+hit.box.W/2, h.e.elemRect.Y+hit.box.Y+hit.box.H/2
			h.tt.ClickAt(ui.Point{X: x, Y: y})
			h.frame()
			if previewed != "" {
				t.Fatalf("a press opened the preview %q instead of selecting", previewed)
			}
			if !h.e.blockSelected(h.e.leafAt(at)) {
				t.Fatalf("a press did not select the picture block; source=%q", src)
			}
			assertSelectedPictureSlot(t, h, at)

			// The second click of a double-click is the preview's way in; the
			// toolkit counts it, the editor asks for it.
			hit = h.e.imageHits[0]
			x, y = h.e.elemRect.X+hit.box.X+hit.box.W/2, h.e.elemRect.Y+hit.box.Y+hit.box.H/2
			h.tt.ClickAt(ui.Point{X: x, Y: y})
			h.frame()
			if previewed != hit.obj.imagePath {
				t.Fatalf("double-click opened %q, want %q", previewed, hit.obj.imagePath)
			}
			if h.e.Source() != src {
				t.Fatalf("previewing changed the source: %q", h.e.Source())
			}
		})
	}
}

// pictureSourceHarness opens a document whose only picture is w×h with alt as
// its alt text, waits for the picture to paint, and leaves the keyboard in the
// typing keymap so the source line can be edited.
func pictureSourceHarness(t *testing.T, w, height int, alt string) (*harness, int) {
	t.Helper()
	dir, name := writePicture(t, w, height, pictureInk)
	tag := "![" + alt + "](" + name + ")"
	src := "before\n\n" + tag + "\n\nafter the picture, a paragraph long enough to read as the next block"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
			return h, strings.Index(src, "![")
		}
		if time.Now().After(deadline) {
			t.Fatal("the picture did not render")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// settlePictureSource lets the entry or restore ramp finish.
func settlePictureSource(h *harness) {
	h.tt.Advance(400 * time.Millisecond)
	h.frame()
}

// TestPictureSourceEntersTheSlotLikeVim: the source action keeps the slot's
// box, shrinks the picture with the Vim entry's geometry, and puts the block's
// own Markdown on the freed first line. Nothing below the block moves.
func TestPictureSourceEntersTheSlotLikeVim(t *testing.T) {
	h, imageAt := pictureSourceHarness(t, 300, 300, "")
	leaf := h.e.leafAt(imageAt)
	_, beforeSlot, fitted, ok := h.e.pictureGeometry(leaf)
	if !ok {
		t.Fatal("the picture block has no slot")
	}
	beforeH := leaf.h
	belowAt := strings.Index(h.e.Source(), "after the picture")
	belowY := h.e.leafAt(belowAt).y

	if !pressPictureTag(h) {
		t.Fatal("the picture has no source action")
	}
	h.frame()
	// During the entry the slot is already the one it will settle into.
	if _, duringSlot, _, ok := h.e.pictureGeometry(h.e.leafAt(imageAt)); !ok || duringSlot != beforeSlot {
		t.Fatalf("opening the source changed the slot: %+v -> %+v", beforeSlot, duringSlot)
	}
	if got := h.e.leafAt(belowAt).y; got != belowY {
		t.Fatalf("opening the source moved the block below: %v -> %v", belowY, got)
	}

	settlePictureSource(h)
	leaf = h.e.leafAt(imageAt)
	lineHeight := max(h.e.lk.size*h.e.lk.lh, 1)
	hit := h.e.imageHits[0]
	if !(hit.box.H < fitted.H-1) {
		t.Fatalf("the picture did not shrink: %.1f of %.1f", hit.box.H, fitted.H)
	}
	if want := beforeSlot.H - lineHeight; abs(hit.box.H-want) > 1.5 {
		t.Fatalf("the picture is %.1f tall, want the slot's %.1f less the %.1f line", hit.box.H, beforeSlot.H, lineHeight)
	}
	if want := beforeSlot.Y + lineHeight; abs(hit.box.Y-want) > 1.5 {
		t.Fatalf("the picture starts at %.1f, want below the freed line at %.1f", hit.box.Y, want)
	}
	// The freed line is exactly the block's Markdown.
	first := strings.SplitN(leaf.view.disp.text, "\n", 2)[0]
	if first != "![](picture.png)" {
		t.Fatalf("the freed line holds %q, want the block's Markdown", first)
	}
	// The slot is the one it was, and the layout did not change size.
	if _, afterSlot, _, ok := h.e.pictureGeometry(leaf); !ok || afterSlot != beforeSlot {
		t.Fatalf("the open source changed the slot: %+v -> %+v", beforeSlot, afterSlot)
	}
	if leaf.h != beforeH {
		t.Fatalf("the open source changed the block's height: %.1f -> %.1f", beforeH, leaf.h)
	}
	if got := h.e.leafAt(belowAt).y; got != belowY {
		t.Fatalf("the open source moved the block below: %v -> %v", belowY, got)
	}
}

// TestPictureSourceLineIsEditable: the freed line is ordinary display text, so
// the caret goes into it and typing edits the block's own Markdown in place.
func TestPictureSourceLineIsEditable(t *testing.T) {
	h, imageAt := pictureSourceHarness(t, 300, 300, "sample")
	before := h.e.Source()
	if !pressPictureTag(h) {
		t.Fatal("the picture has no source action")
	}
	settlePictureSource(h)

	// Put the caret in the middle of the alt text, by clicking the line.
	at := imageAt + len("![sam")
	r, ok := h.e.caretRect(at)
	if !ok {
		t.Fatal("the freed line has no caret geometry")
	}
	screen := screenBox(h, r)
	h.tt.ClickAt(ui.Point{X: screen.X + 1, Y: screen.Y + screen.H/2})
	h.frame()
	if got := h.e.Caret(); got != at {
		t.Fatalf("a click in the freed line landed at %d, want %d", got, at)
	}
	h.typ("X")
	want := before[:at] + "X" + before[at:]
	if got := h.e.Source(); got != want {
		t.Fatalf("typing in the freed line gave %q, want %q", got, want)
	}
	// The block is still the picture block, with the edited tag on its line.
	leaf := h.e.leafAt(imageAt)
	if leaf == nil || !h.e.pictureBlock(leaf) {
		t.Fatal("editing the freed line stopped the block being a picture")
	}
	first := strings.SplitN(leaf.view.disp.text, "\n", 2)[0]
	if first != "![samXple](picture.png)" {
		t.Fatalf("the freed line holds %q, want the edited Markdown", first)
	}
	h.e.Undo()
	h.frame()
	if got := h.e.Source(); got != before {
		t.Fatalf("undo in the freed line gave %q, want %q", got, before)
	}
}

// TestEscapeRestoresThePictureThroughItsFrames: Escape puts the Markdown away
// and grows the picture back through the Vim restore's intermediate frames.
func TestEscapeRestoresThePictureThroughItsFrames(t *testing.T) {
	h, imageAt := pictureSourceHarness(t, 300, 300, "")
	leaf := h.e.leafAt(imageAt)
	_, slot, fitted, ok := h.e.pictureGeometry(leaf)
	if !ok {
		t.Fatal("the picture block has no slot")
	}
	h.e.toggleSource(leaf)
	settlePictureSource(h)
	entered := pictureInkBounds(t, h)
	if entered.H >= fitted.H-1 {
		t.Fatalf("the picture was not shrunk while its source was open: %.1f of %.1f", entered.H, fitted.H)
	}

	h.key(0, ui.KeyEscape)
	if !h.e.vimImageExit.active {
		t.Fatal("Escape did not start the picture's restore")
	}
	const step = 30 * time.Millisecond
	var heights []float32
	for i := 0; i < 6; i++ {
		h.tt.Advance(step)
		h.frame()
		heights = append(heights, pictureInkBounds(t, h).H)
	}
	t.Logf("entered %.1f fitted %.1f restore %v", entered.H, fitted.H, heights)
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
	leaf = h.e.leafAt(imageAt)
	if leaf.view.pictureEntered || strings.Contains(leaf.view.disp.text, "![") {
		t.Fatalf("the freed line stayed after Escape: %q", leaf.view.disp.text)
	}
	if _, afterSlot, _, ok := h.e.pictureGeometry(leaf); !ok || afterSlot != slot {
		t.Fatalf("the restore changed the slot: %+v -> %+v", slot, afterSlot)
	}
}

// TestLongPictureMarkdownScrollsAcrossItsSlot: a long ![...](...) is one
// unwrapped line the slot scrolls across, the way a table's raw row is, and
// scrolling it does not reflow the block.
func TestLongPictureMarkdownScrollsAcrossItsSlot(t *testing.T) {
	alt := strings.Repeat("a long alt that keeps going ", 24)
	h, imageAt := pictureSourceHarness(t, 160, 80, alt)
	leaf := h.e.leafAt(imageAt)
	_, slot, _, ok := h.e.pictureGeometry(leaf)
	if !ok {
		t.Fatal("the picture block has no slot")
	}
	beforeH := leaf.h
	belowAt := strings.Index(h.e.Source(), "after the picture")
	belowY := h.e.leafAt(belowAt).y

	h.e.toggleSource(leaf)
	settlePictureSource(h)
	leaf = h.e.leafAt(imageAt)
	if leaf.view.slotOverflow != SlotScrollX || h.e.slotOverflow(leaf) != SlotScrollX {
		t.Fatalf("the freed line asks for overflow %v/%v, want SlotScrollX", leaf.view.slotOverflow, h.e.slotOverflow(leaf))
	}
	if got, box := blockContentWidth(leaf), blockViewport(leaf); got <= box.W {
		t.Fatalf("the long Markdown is not wider than its slot: %.0f in %.0f", got, box.W)
	}
	lines := leaf.view.layout.Lines()
	if len(lines) != 2 {
		t.Fatalf("the source laid out in %d lines, want the Markdown's line and the picture's", len(lines))
	}
	if leaf.h != beforeH {
		t.Fatalf("the long Markdown changed the block's height: %.1f -> %.1f", beforeH, leaf.h)
	}
	if got := h.e.leafAt(belowAt).y; got != belowY {
		t.Fatalf("the long Markdown moved the block below: %v -> %v", belowY, got)
	}

	// The line is cut at the slot's edge and scrolls across it.
	top := h.e.elemRect.Y + leaf.y + leaf.view.ty + lines[0].Rect.Y
	bottom := top + lines[0].Rect.H
	screenSlot := h.e.painterBox(slot)
	rightmost := inkRightmost(h.tt.Image(), int(screenSlot.X), int(screenSlot.X+screenSlot.W), int(top), int(bottom))
	if rightmost < int(screenSlot.X+screenSlot.W)-24 {
		t.Fatalf("the long Markdown does not reach the slot's right edge: ink %d, slot %+v", rightmost, screenSlot)
	}
	// A caret in the line is what shows the scroll: a line longer than the
	// slot always has ink at its clipped edge.
	caretAt := imageAt + len("![a long")
	caretBefore, ok := h.e.caretRect(caretAt)
	if !ok {
		t.Fatal("the freed line has no caret")
	}
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	if !h.e.scrollBlock(ui.ScrollEvent{X: leaf.x + 10, Y: leaf.y + 10, DX: 40}) {
		t.Fatal("the wheel over the freed line did not scroll it")
	}
	h.frame()
	if got := leaf.horizontal.Offset; abs(got-40) > .5 {
		t.Fatalf("the freed line's content offset = %.1f, want 40", got)
	}
	caretAfter, _ := h.e.caretRect(caretAt)
	if got := caretBefore.X - caretAfter.X; abs(got-40) > .5 {
		t.Fatalf("the caret moved %.1f across, want 40", got)
	}
	if got := h.e.leafAt(belowAt).y; got != belowY {
		t.Fatalf("scrolling the freed line moved the block below: %v -> %v", belowY, got)
	}
}

// firstDisplayLine is a block's first laid-out line: its text and its box in
// document coordinates.
func firstDisplayLine(h *harness, l *leaf) (string, ui.Rect) {
	lines := l.view.layout.Lines()
	text := strings.SplitN(l.view.disp.text, "\n", 2)[0]
	if len(lines) == 0 {
		return text, ui.Rect{}
	}
	r := lines[0].Rect
	return text, ui.Rect{X: l.x + l.view.tx + r.X, Y: l.y + l.view.ty + r.Y, W: r.W, H: r.H}
}

// TestVimAndTheSourceActionEnterTheSameLine: one entered state, two ways in.
// Vim's walk and the block's source action show the same slot and the same
// Markdown line at the same place; only the caret's mode differs.
func TestVimAndTheSourceActionEnterTheSameLine(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 300, 300, VimWalkLines)
	leaf := h.e.leafAt(imageAt)
	_, slot, _, ok := h.e.pictureGeometry(leaf)
	if !ok {
		t.Fatal("the picture block has no slot")
	}

	// The source action's way in: the caret goes to the line and types.
	h.e.toggleSource(leaf)
	settlePictureSource(h)
	bySource := h.e.leafAt(imageAt)
	if !h.e.pictureEnteredForSource(bySource) {
		t.Fatal("the source action did not enter the block for its source")
	}
	if got := h.e.VimViewState().Mode; got != helix.ModeInsert {
		t.Fatalf("the source action entered in mode %v, want insert", got)
	}
	if h.e.Caret() < bySource.lineStart || h.e.Caret() > bySource.end {
		t.Fatalf("the source action left the caret at %d, off the line %d..%d", h.e.Caret(), bySource.lineStart, bySource.end)
	}
	sourceCaret := h.e.Caret()
	if want := bySource.start + 2; sourceCaret != want {
		t.Fatalf("the source action landed at %d, want the alt text's first column %d", sourceCaret, want)
	}
	sourceText, sourceLine := firstDisplayLine(h, bySource)
	_, sourceSlot, _, ok := h.e.pictureGeometry(bySource)
	if !ok {
		t.Fatal("the entered block lost its slot")
	}

	// Put it back (the action again: in insert mode Escape only leaves the
	// mode), then let Vim walk in.
	h.e.toggleSource(bySource)
	h.tt.Advance(400 * time.Millisecond)
	h.frame()
	if h.e.pictureEntered(h.e.leafAt(imageAt)) {
		t.Fatal("the action did not put the Markdown away")
	}
	h.e.modalSetMode(helix.ModeNormal)
	h.frame()
	moveVimIntoPicture(t, h, imageAt, VimWalkLines)
	settlePictureSource(h)
	byVim := h.e.leafAt(imageAt)
	if !h.e.pictureEntered(byVim) {
		t.Fatal("Vim did not enter the picture's Markdown line")
	}
	if got := h.e.VimViewState().Mode; got == helix.ModeInsert {
		t.Fatal("Vim entered the picture in insert mode")
	}
	if got := h.e.Caret(); got != sourceCaret {
		t.Fatalf("the two ways in land at different offsets: source %d, Vim %d (want the alt text's first column %d)",
			sourceCaret, got, byVim.start+2)
	}
	vimText, vimLine := firstDisplayLine(h, byVim)
	_, vimSlot, _, ok := h.e.pictureGeometry(byVim)
	if !ok {
		t.Fatal("Vim's entry lost the slot")
	}

	if sourceSlot != slot || vimSlot != slot {
		t.Fatalf("the two ways in show different slots: picture %+v, source %+v, Vim %+v", slot, sourceSlot, vimSlot)
	}
	if sourceText != vimText || sourceText != "![](picture.png)" {
		t.Fatalf("the two ways in show different lines: source %q, Vim %q", sourceText, vimText)
	}
	if sourceLine != vimLine {
		t.Fatalf("the two ways in put the line in different places: source %+v, Vim %+v", sourceLine, vimLine)
	}
}

// TestVimEnteringAPictureEditsItsMarkdown: the line Vim stands on is text, so
// a normal-mode command changes the block's Markdown, and undo restores it.
func TestVimEnteringAPictureEditsItsMarkdown(t *testing.T) {
	h, imageAt := pictureSourceHarness(t, 300, 300, "sample")
	h.e.SetKeymap("vim")
	h.frame()
	moveVimIntoPicture(t, h, imageAt, VimWalkLines)
	settlePictureSource(h)
	before := h.e.Source()

	// Stand in the alt text, in normal mode, and delete a character there.
	at := imageAt + len("![sam")
	r, ok := h.e.caretRect(at)
	if !ok {
		t.Fatal("the entered line has no caret geometry")
	}
	screen := screenBox(h, r)
	h.tt.ClickAt(ui.Point{X: screen.X + 1, Y: screen.Y + screen.H/2})
	h.frame()
	if got := h.e.Caret(); got != at {
		t.Fatalf("a click on Vim's line landed at %d, want %d", got, at)
	}
	if got := h.e.VimViewState().Mode; got != helix.ModeNormal {
		t.Fatalf("the click left Vim in mode %v, want normal", got)
	}
	sendVim(h, "x")
	h.frame()
	after := h.e.Source()
	if after == before || len(after) != len(before)-1 {
		t.Fatalf("x on the entered line gave %q, want one character less than %q", after, before)
	}
	leaf := h.e.leafAt(imageAt)
	if leaf == nil || !h.e.pictureBlock(leaf) {
		t.Fatal("editing the entered line stopped the block being a picture")
	}
	if first, _ := firstDisplayLine(h, leaf); first != after[imageAt:imageAt+len("![sample](picture.png)")-1] {
		t.Fatalf("the entered line shows %q, want the edited Markdown", first)
	}
	h.e.Undo()
	h.frame()
	if got := h.e.Source(); got != before {
		t.Fatalf("undo on the entered line gave %q, want %q", got, before)
	}
}

// TestBothWaysIntoAPictureRestoreTheSameWay: after the source action and after
// Vim's walk, leaving the block runs the same restore, through the same
// intermediate frames, back to the same slot.
func TestBothWaysIntoAPictureRestoreTheSameWay(t *testing.T) {
	clickAbove := func(h *harness) {
		line, ok := h.e.caretRect(0)
		if !ok {
			h.t.Fatal("the text above the picture has no line")
		}
		h.tt.ClickAt(ui.Point{X: h.e.elemRect.X + h.e.colX + 10, Y: h.e.elemRect.Y - h.e.scroll.Y() + line.Y + line.H/2})
		h.frame()
	}
	leaveVim := func(h *harness) { sendVim(h, "k") }
	cases := []struct {
		name  string
		enter func(h *harness, imageAt int)
		leave func(h *harness)
	}{
		{"source action, then Escape", func(h *harness, at int) {
			h.e.toggleSource(h.e.leafAt(at))
		}, func(h *harness) { h.key(0, ui.KeyEscape) }},
		{"source action, then a click above", func(h *harness, at int) {
			h.e.toggleSource(h.e.leafAt(at))
		}, clickAbove},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, imageAt := pictureSourceHarness(t, 300, 300, "")
			leaf := h.e.leafAt(imageAt)
			_, slot, fitted, ok := h.e.pictureGeometry(leaf)
			if !ok {
				t.Fatal("the picture block has no slot")
			}
			tc.enter(h, imageAt)
			settlePictureSource(h)
			entered := pictureInkBounds(t, h)
			tc.leave(h)
			if !h.e.vimImageExit.active {
				t.Fatalf("leaving the block did not start the restore (caret %d)", h.e.Caret())
			}
			restoreHeights(t, h, entered, fitted)
			if h.e.pictureEntered(h.e.leafAt(imageAt)) {
				t.Fatal("the Markdown line stayed after the restore")
			}
			if _, after, _, ok := h.e.pictureGeometry(h.e.leafAt(imageAt)); !ok || after != slot {
				t.Fatalf("the restore changed the slot: %+v -> %+v", slot, after)
			}
		})
	}
	// Vim's own way out restores exactly the same way (see
	// TestLeavingAPictureGrowsItBack, which runs the walk modes).
	h, imageAt := pictureBlockHarness(t, 300, 300, VimWalkLines)
	_, slot, fitted, ok := h.e.pictureGeometry(h.e.leafAt(imageAt))
	if !ok {
		t.Fatal("the picture block has no slot")
	}
	moveVimIntoPicture(t, h, imageAt, VimWalkLines)
	settlePictureSource(h)
	entered := pictureInkBounds(t, h)
	leaveVim(h)
	if !h.e.vimImageExit.active {
		t.Fatalf("leaving the picture did not start the restore (caret %d)", h.e.Caret())
	}
	restoreHeights(t, h, entered, fitted)
	if h.e.pictureEntered(h.e.leafAt(imageAt)) {
		t.Fatal("Vim's Markdown line stayed after the restore")
	}
	if _, after, _, ok := h.e.pictureGeometry(h.e.leafAt(imageAt)); !ok || after != slot {
		t.Fatalf("Vim's restore changed the slot: %+v -> %+v", slot, after)
	}
}

// lineInk is the darkest pixel in a band of the block's first display line,
// from the caret at off across advance px: the ink of the characters there.
func lineInk(h *harness, l *leaf, off, advance int) (style.Color, bool) {
	r, ok := h.e.caretRect(off)
	if !ok {
		return style.Color{}, false
	}
	lines := l.view.layout.Lines()
	if len(lines) == 0 {
		return style.Color{}, false
	}
	top := h.e.elemRect.Y - h.e.scroll.Y() + l.y + l.view.ty + lines[0].Rect.Y
	bottom := top + lines[0].Rect.H
	x0 := int(h.e.elemRect.X + r.X)
	img := h.tt.Image()
	best, bestSum := style.Color{}, 1<<30
	for y := int(top); y < int(bottom); y++ {
		for x := x0; x < x0+advance; x++ {
			c := rgbaAt(img, x, y)
			if sum := int(c.R) + int(c.G) + int(c.B); sum < bestSum {
				best, bestSum = c, sum
			}
		}
	}
	return best, bestSum < 1<<30
}

// TestTheEnteredLineIsStyledLikeMarkdown: the freed line goes through the
// ordinary inline display, so the markers are dimmed, the alt is text ink and
// the destination is the link colour — not one flat colour — and a selection
// on it still paints underneath.
func TestTheEnteredLineIsStyledLikeMarkdown(t *testing.T) {
	h, imageAt := pictureSourceHarness(t, 300, 300, "alt")
	leaf := h.e.leafAt(imageAt)
	h.e.toggleSource(leaf)
	settlePictureSource(h)
	leaf = h.e.leafAt(imageAt)
	if got := strings.SplitN(leaf.view.disp.text, "\n", 2)[0]; got != "![alt](picture.png)" {
		t.Fatalf("the entered line holds %q, want the Markdown", got)
	}

	marker, ok := lineInk(h, leaf, imageAt, 8)
	if !ok {
		t.Fatal("the line's opening marker is not painted")
	}
	alt, ok := lineInk(h, leaf, imageAt+2, 10)
	if !ok {
		t.Fatal("the alt text is not painted")
	}
	urlAt := imageAt + len("![alt](")
	url, ok := lineInk(h, leaf, urlAt, 20)
	if !ok {
		t.Fatal("the destination is not painted")
	}
	t.Logf("marker %+v alt %+v url %+v (theme marker %+v text %+v link %+v)", marker, alt, url, h.e.lk.marker, h.e.lk.text, h.e.lk.link)

	if !nearColor(alt, h.e.lk.text, 6) {
		t.Fatalf("the alt text is %+v, want the text ink %+v", alt, h.e.lk.text)
	}
	if !nearColor(url, h.e.lk.link, 10) {
		t.Fatalf("the destination is %+v, want the link ink %+v", url, h.e.lk.link)
	}
	if !nearColor(marker, h.e.lk.marker, 8) {
		t.Fatalf("the `![` marker is %+v, want the dimmed marker ink %+v", marker, h.e.lk.marker)
	}
	lum := func(c style.Color) int { return int(c.R) + int(c.G) + int(c.B) }
	if lum(marker) <= lum(alt) || lum(marker) <= lum(url) {
		t.Fatalf("the marker %+v is not dimmer than the alt %+v and the destination %+v", marker, alt, url)
	}

	// A selection inside the line paints under it, as it does in a paragraph.
	h.e.setSessionSelection(imageAt+2, imageAt+5)
	h.frame()
	r, _ := h.e.caretRect(imageAt + 4)
	lines := leaf.view.layout.Lines()
	top := h.e.elemRect.Y - h.e.scroll.Y() + leaf.y + leaf.view.ty + lines[0].Rect.Y
	got := rgbaAt(h.tt.Image(), int(h.e.elemRect.X+r.X), int(top)+1)
	wantSel := over(h.e.lk.selection, theme.Slot(false))
	if !nearColor(got, wantSel, 6) {
		t.Fatalf("a selection on the entered line painted %+v, want %+v over the slot", got, wantSel)
	}
}
