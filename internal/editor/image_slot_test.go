package editor

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// writePicture writes a flat-colour PNG of the given size and returns its
// folder and file name.
func writePicture(t *testing.T, w, h int, c color.RGBA) (dir, name string) {
	t.Helper()
	dir = t.TempDir()
	name = "picture.png"
	bitmap := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			bitmap.Set(x, y, c)
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, bitmap); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, name
}

// pictureBlockHarness opens a document whose only picture is w×h, waits for it
// to be painted, and returns the picture's source offset.
func pictureBlockHarness(t *testing.T, w, height int, walk VimBlockWalk) (*harness, int) {
	t.Helper()
	dir, name := writePicture(t, w, height, color.RGBA{R: 90, G: 120, B: 150, A: 255})
	src := "before\n\n![](" + name + ")\n\nafter"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir, opts.VimBlockWalk = dir, walk
	h.e.SetOptions(opts)
	h.e.SetKeymap("vim")
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
			return h, strings.Index(src, "![]")
		}
		if time.Now().After(deadline) {
			t.Fatal("the picture did not render")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// moveVimIntoPicture puts the Vim cursor on the picture block in either walk.
func moveVimIntoPicture(t *testing.T, h *harness, imageAt int, walk VimBlockWalk) {
	t.Helper()
	h.caretAt(0)
	for i := 0; i < 8 && h.e.Caret() < imageAt; i++ {
		sendVim(h, "j")
	}
	if got := lineStartAt(h.e.Source(), h.e.Caret()); got != imageAt {
		t.Fatalf("Vim did not reach the picture line: caret line %d, picture %d", got, imageAt)
	}
	if walk == VimWalkLines {
		if state, active := h.e.vimImageRowState(); !active || state.Row != 0 {
			t.Fatalf("virtual-line walk entering row = %+v active=%v", state, active)
		}
		return
	}
	if !h.e.vimOneStop.active || h.e.vimOneStop.lineStart != imageAt {
		t.Fatalf("single-stop walk did not stand on the picture: %+v", h.e.vimOneStop)
	}
}

// screenBox moves a document-coordinate box into the window, as a reader sees
// it. The painter's origin is the element's, which the scroll container has
// already moved: the scroll offset is in elemRect, not added here again.
func screenBox(h *harness, r ui.Rect) ui.Rect {
	return ui.Rect{
		X: h.e.elemRect.X + r.X,
		Y: h.e.elemRect.Y + r.Y,
		W: r.W,
		H: r.H,
	}
}

func over(fg, bg ui.Color) ui.Color {
	a := float32(fg.A) / 255
	channel := func(f, b uint8) uint8 {
		return uint8(float32(f)*a + float32(b)*(1-a) + .5)
	}
	return ui.RGB(channel(fg.R, bg.R), channel(fg.G, bg.G), channel(fg.B, bg.B))
}

func TestPictureSlotTakesTheColumnAndCentresThePicture(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 160, 80, VimWalkLines)
	leaf := h.e.leafAt(imageAt)
	_, slot, picture, ok := h.e.pictureGeometry(leaf)
	if !ok {
		t.Fatal("the picture block has no slot")
	}
	if math.Abs(float64(slot.W-h.e.colW)) > .01 || math.Abs(float64(slot.X-h.e.colX)) > .01 {
		t.Fatalf("slot = %+v, want the text column %v..%v", slot, h.e.colX, h.e.colX+h.e.colW)
	}
	hit := h.e.imageHits[0]
	if math.Abs(float64(slot.H-hit.box.H)) > .01 {
		t.Fatalf("slot height = %.1f, want the picture's %.1f", slot.H, hit.box.H)
	}
	if math.Abs(float64(picture.W-hit.box.W)) > .01 {
		t.Fatalf("picture width = %.1f, want the painted %.1f", picture.W, hit.box.W)
	}
	wantX := slot.X + (slot.W-picture.W)/2
	if math.Abs(float64(picture.X-wantX)) > .01 {
		t.Fatalf("picture x = %.1f, want centred at %.1f (slot %+v, picture %+v)", picture.X, wantX, slot, picture)
	}
	if picture.X < slot.X {
		t.Fatalf("picture x = %.1f starts left of its slot %.1f", picture.X, slot.X)
	}

	// The slot's surface shows beside the narrow picture, and the picture is
	// actually painted where the geometry says it is.
	slotScreen := screenBox(h, slot)
	got := rgbaAt(h.tt.Image(), int(slotScreen.X)+6, int(slotScreen.Y+slotScreen.H/2))
	if got != theme.Slot(false) {
		t.Fatalf("slot surface = %+v, want %+v", got, theme.Slot(false))
	}
	pictureScreen := screenBox(h, picture)
	if pictureScreen.X <= slotScreen.X+6 {
		t.Fatalf("picture is painted flush at the slot edge: picture %+v slot %+v", pictureScreen, slotScreen)
	}
	if ink := rgbaAt(h.tt.Image(), int(pictureScreen.X)+2, int(pictureScreen.Y+pictureScreen.H/2)); ink != ui.RGB(90, 120, 150) {
		t.Fatalf("picture ink = %+v at its centred box %+v", ink, pictureScreen)
	}
}

func TestPictureSlotIsDrawnForAMissingPicture(t *testing.T) {
	h := newHarness(t, "before\n\n![gone](gone.png)\n\nafter")
	opts := h.e.Options()
	opts.BaseDir = t.TempDir()
	h.e.SetOptions(opts)
	h.frame()
	h.frame()
	if len(h.e.imageHits) == 0 {
		t.Fatal("the missing picture has no box")
	}
	leaf := h.e.leafAt(strings.Index(h.e.Source(), "!["))
	_, slot, _, ok := h.e.pictureGeometry(leaf)
	if !ok {
		t.Fatal("a missing picture has no slot")
	}
	hit := h.e.imageHits[0]
	if math.Abs(float64(slot.H-hit.box.H)) > .01 {
		t.Fatalf("missing picture slot height = %.1f, want %.1f", slot.H, hit.box.H)
	}
	screen := screenBox(h, slot)
	// The placeholder's text sits in the middle; the slot shows above it now
	// that the placeholder does not paint a second panel over the slot.
	got := rgbaAt(h.tt.Image(), int(screen.X+screen.W/2), int(screen.Y)+2)
	if got != theme.Slot(false) {
		t.Fatalf("missing picture slot = %+v, want %+v", got, theme.Slot(false))
	}
}

func TestWidePictureFillsTheSlotWidth(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 2000, 500, VimWalkLines)
	_, slot, picture, ok := h.e.pictureGeometry(h.e.leafAt(imageAt))
	if !ok {
		t.Fatal("the wide picture has no slot")
	}
	if math.Abs(float64(picture.W-slot.W)) > .01 {
		t.Fatalf("wide picture = %.1f, slot = %.1f: the picture should fill the column", picture.W, slot.W)
	}
	if math.Abs(float64(picture.X-slot.X)) > .01 {
		t.Fatalf("wide picture x = %.1f, want the slot's left edge %.1f", picture.X, slot.X)
	}
	wantH := slot.W * 500 / 2000
	if math.Abs(float64(picture.H-wantH)) > .5 || math.Abs(float64(slot.H-picture.H)) > .01 {
		t.Fatalf("wide picture height = %.1f slot height = %.1f, want the picture's height at the slot width %.1f",
			picture.H, slot.H, wantH)
	}
}

func TestVimInsideAPictureDoesNotReflowTheDocument(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 120, 1000, VimWalkLines)
	leaf := h.e.leafAt(imageAt)
	afterAt := strings.Index(h.e.Source(), "after")
	beforeAfterY := h.e.leafAt(afterAt).y
	_, before, _, ok := h.e.pictureGeometry(leaf)
	if !ok {
		t.Fatal("the picture block has no slot")
	}
	moveVimToImage(t, h, imageAt)
	_, during, _, _ := h.e.pictureGeometry(h.e.leafAt(imageAt))
	if during != before {
		t.Fatalf("entering the picture moved its slot: before %+v during %+v", before, during)
	}
	if got := h.e.leafAt(afterAt).y; got != beforeAfterY {
		t.Fatalf("entering the picture moved the block below it: %v -> %v", beforeAfterY, got)
	}
	sendVim(h, "k") // leave upwards
	_, after, _, _ := h.e.pictureGeometry(h.e.leafAt(imageAt))
	if after != before {
		t.Fatalf("leaving the picture moved its slot: before %+v after %+v", before, after)
	}
	if got := h.e.leafAt(afterAt).y; got != beforeAfterY {
		t.Fatalf("leaving the picture moved the block below it: %v -> %v", beforeAfterY, got)
	}
}

func TestClickingAPictureSelectsTheBlockWithoutOpeningItsSource(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 160, 80, VimWalkLines)
	hit := h.e.imageHits[0]
	h.tt.ClickAt(h.e.elemRect.X+hit.box.X+hit.box.W/2, h.e.elemRect.Y-h.e.scroll.Y+hit.box.Y+hit.box.H/2)
	h.frame()
	leaf := h.e.leafAt(imageAt)
	if !h.e.blockSelected(leaf) {
		t.Fatal("clicking the picture did not select its block")
	}
	a, z := h.e.selection()
	if a >= z || a > imageAt || z < imageAt {
		t.Fatalf("block selection range [%d,%d) does not cover the picture at %d", a, z, imageAt)
	}
	if strings.Contains(leaf.view.disp.text, "![](") {
		t.Fatalf("clicking the picture opened its Markdown source: %q", leaf.view.disp.text)
	}
	if got := h.e.Source(); !strings.Contains(got, "![](picture.png)") {
		t.Fatalf("clicking the picture changed the source: %q", got)
	}

	// A click elsewhere dismisses the block selection.
	line, ok := h.e.caretRect(0)
	if !ok {
		t.Fatal("the text above the picture has no line")
	}
	h.tt.ClickAt(h.e.elemRect.X+h.e.colX+10, h.e.elemRect.Y-h.e.scroll.Y+line.Y+line.H/2)
	h.frame()
	if h.e.blockSelected(h.e.leafAt(imageAt)) {
		t.Fatal("a click elsewhere left the picture block selected")
	}

	// The source action enters the block for its Markdown: the line appears
	// on the slot's first line and the picture shrinks below it, so the slot
	// is still the picture's (see picture_source_test.go).
	before := h.e.leafAt(imageAt)
	_, slot, _, ok := h.e.pictureGeometry(before)
	if !ok {
		t.Fatal("the picture block has no slot")
	}
	hit = h.e.imageHits[0]
	hoverPicture(h, hit)
	source, ok := h.tt.Find(i18n.EditorSourceAction())
	if !ok {
		t.Fatalf("the source action is missing; labels=%v", h.tt.Texts())
	}
	h.tt.ClickAt(source.X+source.W/2, source.Y+source.H/2)
	h.frame()
	h.tt.Advance(400 * time.Millisecond)
	h.frame()
	leaf = h.e.leafAt(imageAt)
	first := strings.SplitN(leaf.view.disp.text, "\n", 2)[0]
	if first != "![](picture.png)" {
		t.Fatalf("the source action put %q on the freed line, want the picture's Markdown", first)
	}
	if _, after, _, ok := h.e.pictureGeometry(leaf); !ok || after != slot {
		t.Fatalf("the entered block lost the picture's slot: %+v -> %+v", slot, after)
	}
	if len(h.e.imageHits) == 0 {
		t.Fatal("the entered block no longer draws its picture")
	}
}

func TestSelectedPictureWearsTheSlotOutline(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 160, 80, VimWalkLines)
	hit := h.e.imageHits[0]
	h.tt.ClickAt(h.e.elemRect.X+hit.box.X+hit.box.W/2, h.e.elemRect.Y-h.e.scroll.Y+hit.box.Y+hit.box.H/2)
	h.frame()
	_, slot, picture, ok := h.e.pictureGeometry(h.e.leafAt(imageAt))
	if !ok {
		t.Fatal("the selected picture has no slot")
	}
	slotScreen := screenBox(h, slot)
	pictureScreen := screenBox(h, picture)
	img := h.tt.Image()

	fillX, fillY := int(slotScreen.X)+8, int(slotScreen.Y+slotScreen.H/2)
	if float32(fillX) >= pictureScreen.X {
		t.Fatalf("test point %.0f is not left of the picture %.0f", float32(fillX), pictureScreen.X)
	}
	gotFill := rgbaAt(img, fillX, fillY)
	wantFill := over(h.e.lk.accent.Alpha(imageSlotSelectionFill), theme.Slot(false))
	if !nearColor(gotFill, wantFill, 2) {
		t.Fatalf("selected fill = %+v, want %+v", gotFill, wantFill)
	}

	wantBorder := over(h.e.lk.accent.Alpha(imageSlotSelectionBorder), theme.Slot(false))
	found := false
	for x := int(math.Round(float64(slotScreen.X))) - 1; x <= int(math.Round(float64(slotScreen.X)))+2; x++ {
		got := rgbaAt(img, x, fillY)
		if nearColor(got, wantBorder, 10) && float32(x) < pictureScreen.X {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("no accent border on the slot's left outline outside the picture (slot %+v picture %+v border %+v)",
			slotScreen, pictureScreen, wantBorder)
	}
}

func nearColor(a, b ui.Color, tolerance int) bool {
	near := func(x, y uint8) bool {
		d := int(x) - int(y)
		return d >= -tolerance && d <= tolerance
	}
	return near(a.R, b.R) && near(a.G, b.G) && near(a.B, b.B)
}

func TestVimHostLinesStopsAndPictureShrink(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 120, 1000, VimWalkLines)
	original := h.e.imageHits[0].box
	host, ok := h.e.VimHostAt(imageAt)
	if !ok {
		t.Fatal("the picture block has no VimHost")
	}
	_, slot, _, _ := h.e.pictureGeometry(h.e.leafAt(imageAt))
	lineHeight := max(h.e.lk.size*h.e.lk.lh, 1)
	wantLines := int(math.Ceil(float64(slot.H / lineHeight)))
	if got := host.Lines(); got != wantLines || got <= 1 {
		t.Fatalf("tall picture Lines() = %d, want ceil(%.1f/%.1f) = %d", got, slot.H, lineHeight, wantLines)
	}
	if got := h.e.Options().VimBlockWalk.Stops(host); got != wantLines {
		t.Fatalf("virtual-line walk stops = %d, want %d", got, wantLines)
	}
	opts := h.e.Options()
	opts.VimBlockWalk = VimWalkOneStop
	h.e.SetOptions(opts)
	host, _ = h.e.VimHostAt(imageAt)
	if got := h.e.Options().VimBlockWalk.Stops(host); got != 1 {
		t.Fatalf("single-stop walk stops = %d, want 1", got)
	}

	// The entering scale is non-linear: at half the time it is already past
	// half the way to the shrunk size.
	opts.VimBlockWalk = VimWalkLines
	h.e.SetOptions(opts)
	moveVimToImage(t, h, imageAt)
	host, _ = h.e.VimHostAt(imageAt)
	imageHost := host.(*imageVimHost)
	target := imageHost.scaleAt(1)
	linearHalf := 1 + (target-1)*.5
	if got := imageHost.scaleAt(.5); got >= linearHalf {
		t.Fatalf("half-time scale = %.4f, want past the linear %.4f (target %.4f)", got, linearHalf, target)
	}
	if imageHost.scaleAt(.25) <= imageHost.scaleAt(.5) || imageHost.scaleAt(.5) <= imageHost.scaleAt(.75) {
		t.Fatal("the entering scale does not decrease monotonically")
	}

	// Once entered, the painted picture is smaller and keeps its aspect ratio.
	time.Sleep(vimImageEnterDuration + 20*time.Millisecond)
	h.frame()
	shrunk := h.e.imageHits[0].box
	if !(shrunk.W < original.W && shrunk.H < original.H) {
		t.Fatalf("entered picture = %+v, want smaller than %+v", shrunk, original)
	}
	wantW := original.W * shrunk.H / original.H
	if math.Abs(float64(shrunk.W-wantW)) > 1 {
		t.Fatalf("entered picture aspect changed: %.2fx%.2f, want width %.2f", shrunk.W, shrunk.H, wantW)
	}
}

func TestShortPictureIsOneVirtualLine(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 160, 20, VimWalkLines)
	host, ok := h.e.VimHostAt(imageAt)
	if !ok {
		t.Fatal("the short picture has no VimHost")
	}
	if got := host.Lines(); got != 1 {
		t.Fatalf("short picture Lines() = %d, want 1", got)
	}
}

func TestVimWalkLinesVisitsEveryVirtualLine(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 120, 1000, VimWalkLines)
	moveVimToImage(t, h, imageAt)
	state, active := h.e.vimImageRowState()
	if !active || state.Row != 0 {
		t.Fatalf("entering the picture left row %+v active=%v", state, active)
	}
	_, rows, ok := h.e.vimImageGeometry(h.e.leafAt(imageAt))
	if !ok {
		t.Fatal("the picture has no virtual geometry")
	}
	for i := 1; i < rows; i++ {
		sendVim(h, "j")
		state, active = h.e.vimImageRowState()
		if !active || state.Row != i {
			t.Fatalf("j stopped at %+v active=%v, want row %d of %d", state, active, i, rows)
		}
	}
	if h.e.vimSlideActive(time.Now()) {
		t.Fatal("the virtual-line walk should not slide inside the block")
	}
}

func TestVimWalkOneStopAndExitSlide(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 120, 1000, VimWalkOneStop)
	moveVimIntoPicture(t, h, imageAt, VimWalkOneStop)
	// Put the frame clock ahead of wall time, so the slide's timeline is the
	// tester's and every sample below lands at a known progress.
	h.tt.Advance(time.Second)
	h.frame()
	if state, active := h.e.vimImageRowState(); active {
		t.Fatalf("single-stop walk entered virtual rows: %+v", state)
	}
	if !h.e.vimOneStop.active || h.e.vimOneStop.lineStart != imageAt {
		t.Fatalf("single-stop walk did not stand on the picture: %+v", h.e.vimOneStop)
	}
	start, ok := h.e.caretRect(h.e.Caret())
	if !ok {
		t.Fatal("the single stop has no caret")
	}
	sendVim(h, "j")
	destination := h.e.Caret()
	if destination == imageAt {
		t.Fatal("j did not leave the single stop")
	}
	static, ok := h.e.caretRectStatic(destination)
	if !ok {
		t.Fatal("the destination has no caret geometry")
	}
	if !h.e.vimSlideActive(h.tt.Now()) {
		t.Fatal("leaving the single stop did not start a slide")
	}
	immediate, _ := h.e.caretRect(destination)
	lo, hi := min(start.Y, static.Y), max(start.Y, static.Y)
	if immediate.Y <= lo || immediate.Y >= hi {
		t.Fatalf("immediate slide y = %.1f, want between %.1f and %.1f", immediate.Y, lo, hi)
	}
	// Drive the slide with the tester's clock, not wall time: on a loaded
	// machine the 170 ms slide can otherwise finish before the mid sample.
	h.tt.Advance(vimBlockExitDuration / 2)
	h.frame()
	mid, _ := h.e.caretRect(destination)
	lo, hi = min(immediate.Y, static.Y), max(immediate.Y, static.Y)
	if mid.Y <= lo || mid.Y >= hi {
		t.Fatalf("mid-slide y = %.1f, want strictly between %.1f and %.1f", mid.Y, lo, hi)
	}
	h.tt.Advance(vimBlockExitDuration / 2)
	h.frame()
	if end, _ := h.e.caretRect(destination); math.Abs(float64(end.Y-static.Y)) > .01 {
		t.Fatalf("slide ended at y %.1f, want %.1f", end.Y, static.Y)
	}

	// The virtual-line strategy leaves immediately.
	h2, imageAt2 := pictureBlockHarness(t, 120, 1000, VimWalkLines)
	moveVimToImage(t, h2, imageAt2)
	sendVim(h2, "k")
	if h2.e.vimSlideActive(time.Now()) {
		t.Fatal("the virtual-line walk slid out of the block")
	}
}

func TestSwitchingTheBlockWalkTakesEffectOnTheOpenBlock(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 120, 1000, VimWalkLines)
	moveVimToImage(t, h, imageAt)
	if _, active := h.e.vimImageRowState(); !active {
		t.Fatal("the lines walk did not enter the picture")
	}
	opts := h.e.Options()
	opts.VimBlockWalk = VimWalkOneStop
	h.e.SetOptions(opts)
	if _, active := h.e.vimImageRowState(); active {
		t.Fatal("switching to one stop kept the virtual row")
	}
	host, _ := h.e.VimHostAt(imageAt)
	if got := h.e.Options().VimBlockWalk.Stops(host); got != 1 {
		t.Fatalf("after switching, stops = %d, want 1", got)
	}
	if !h.e.vimOneStop.active {
		t.Fatal("switching to one stop did not stand on the open picture")
	}
	opts.VimBlockWalk = VimWalkLines
	h.e.SetOptions(opts)
	if h.e.vimOneStop.active {
		t.Fatal("switching back to lines kept the single stop")
	}
	host, _ = h.e.VimHostAt(imageAt)
	if host.Lines() <= 1 {
		t.Fatalf("switching back lost the virtual lines: %d", host.Lines())
	}
}

// shiftedPictureHarness puts the editor inside a padded window, so the
// document's origin is not (0,0).
func shiftedPictureHarness(t *testing.T) (*harness, int) {
	t.Helper()
	dir, name := writePicture(t, 160, 80, color.RGBA{R: 90, G: 120, B: 150, A: 255})
	src := "before\n\n![](" + name + ")\n\nafter"
	h := &harness{t: t}
	h.e = New(src, editorTestOptions(Options{FontSize: 16, Placeholder: "开始写作…"}))
	h.tt = ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Padding(32, 48).Children(func() {
			h.e.View(c).Grow(1)
		})
	}, 1000, 700)
	h.tt.Frame()
	h.tt.Frame()
	h.e.Focus()
	h.tt.Frame()
	h.e.SetOptions(func() Options {
		opts := h.e.Options()
		opts.BaseDir = dir
		return opts
	}())
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
			return h, strings.Index(src, "![]")
		}
		if time.Now().After(deadline) {
			t.Fatal("the shifted picture did not render")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestPictureSlotPaintsAtTheEditorOrigin(t *testing.T) {
	h, imageAt := shiftedPictureHarness(t)
	if h.e.elemRect.X < 40 || h.e.elemRect.Y < 20 {
		t.Fatalf("the test window did not shift the editor: %+v", h.e.elemRect)
	}
	_, slot, picture, ok := h.e.pictureGeometry(h.e.leafAt(imageAt))
	if !ok {
		t.Fatal("the shifted picture has no slot")
	}
	slotScreen := screenBox(h, slot)
	pictureScreen := screenBox(h, picture)
	img := h.tt.Image()
	mid := int(slotScreen.Y + slotScreen.H/2)
	// The far side of the slot is page before the origin fix: the slot was
	// painted at the document's column x, not inside the shifted editor.
	if got := rgbaAt(img, int(slotScreen.X+slotScreen.W)-6, mid); got != theme.Slot(false) {
		t.Fatalf("slot right edge = %+v, want %+v (slot %+v, editor %+v)", got, theme.Slot(false), slotScreen, h.e.elemRect)
	}
	// And the picture was painted to the left: this slot strip would be ink.
	if got := rgbaAt(img, int(pictureScreen.X)-5, mid); got != theme.Slot(false) {
		t.Fatalf("slot strip left of the picture = %+v, want %+v (picture %+v)", got, theme.Slot(false), pictureScreen)
	}
}
