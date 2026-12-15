package editor

import (
	"bytes"
	"encoding/base64"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/wheregrassdreams/tarn/editor/core/markdown/diagrams"
	inlineblock "github.com/wheregrassdreams/tarn/editor/core/markdown/inline"
	syntax "github.com/wheregrassdreams/tarn/editor/core/markdown/syntax"
	"github.com/wheregrassdreams/tarn/internal/editor/blockcaps"
	media "github.com/wheregrassdreams/tarn/internal/editor/blocks/media"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/actionbutton"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/blockactions"
	"github.com/wheregrassdreams/tarn/markdown/images"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLargeDataImageAssetSurvivesAssetInvalidationWithoutRedecode(t *testing.T) {
	loaded := make(chan struct{}, 1)
	src := "![large](data:image/png;base64," + strings.Repeat("A", (1<<20)+32) + ")\n"
	e := New(src, Options{
		FontSize: 16,
		Invalidate: func() {
			select {
			case loaded <- struct{}{}:
			default:
			}
		},
	})
	tester := stressTester(e)
	tester.Frame()
	first := editorImageAsset(e)
	if first == nil {
		t.Fatal("first frame did not create a data image asset")
	}
	select {
	case <-loaded:
	case <-time.After(5 * time.Second):
		t.Fatal("asynchronous data image load did not invalidate the editor")
	}
	if !first.Loaded() {
		t.Fatal("image invalidation ran before its asset finished loading")
	}

	// Asset loading changes the view key and forces a rebuild. The editor must
	// reuse its loaded non-cacheable data asset instead of decoding the entire
	// Base64 source again.
	tester.Frame()
	if got := editorImageAsset(e); got != first {
		t.Fatal("asset invalidation replaced the loaded data image asset")
	}

	e.SetSource("# next note")
	tester.Frame()
	if got := e.dataImageAssets.Len(); got != 0 {
		t.Fatalf("switching notes retained %d old data image assets", got)
	}
}

func editorImageAsset(e *Editor) *images.Asset {
	for _, leaf := range e.leaves {
		if leaf.view == nil {
			continue
		}
		if leaf.view.block != nil && leaf.view.block.asset != nil {
			return leaf.view.block.asset
		}
		for _, piece := range leaf.view.disp.pieces {
			if piece.obj != nil && piece.obj.asset != nil {
				return piece.obj.asset
			}
		}
	}
	return nil
}

// wideDiagram is a Mermaid graph wider than the editor's column: pele lays a
// row of seven boxes out at more than the width of the page.
const wideDiagram = "```mermaid\ngraph LR\n" +
	"A[开始] --> B[解析]\n" +
	"B --> C[布局]\n" +
	"C --> D[绘制]\n" +
	"D --> E[校验]\n" +
	"E --> F[保存]\n" +
	"F --> G[完成]\n" +
	"G --> H[再校验一遍这块的画法]\n" +
	"```"

// diagramHarness returns a harness showing wideDiagram, and its leaf, with
// the caret outside the diagram so that it draws.
func diagramHarness(t *testing.T) (*harness, *leaf) {
	t.Helper()
	h := newHarness(t, wideDiagram+"\n\n尾\n")
	caret := len(h.e.Source())
	h.caretAt(caret)
	h.frame()
	l := h.e.leaves[0]
	if l.view == nil || l.view.diagramModel == nil {
		t.Fatal("the mermaid block did not produce a neutral diagram model")
	}
	return h, l
}

func TestDiagramPreviewExportsNeutralSnapshotWithoutEditingDocument(t *testing.T) {
	h, l := diagramHarness(t)
	beforeSource := h.e.Source()
	beforeSelection := h.e.Session.Selection()
	var gotSource string
	var got diagrams.Result
	opts := h.e.Options()
	opts.OnDiagramPreview = func(source string, result diagrams.Result) {
		gotSource, got = source, result
	}
	h.e.SetOptions(opts)
	box, _ := h.e.diagramBox(l, l.view, 0, 0)
	h.tt.RightClickAt(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
	h.frame()
	menu := h.tt.Menu()
	found := false
	for _, item := range menu {
		found = found || item == testText.EditorDiagramPreviewAction()
	}
	if !found {
		t.Fatalf("diagram context menu = %#v, missing preview action", menu)
	}
	if err := h.tt.ChooseMenuItem(testText.EditorDiagramPreviewAction()); err != nil {
		t.Fatalf("choose diagram preview: %v", err)
	}
	if gotSource != strings.TrimSuffix(strings.TrimPrefix(wideDiagram, "```mermaid\n"), "\n```") {
		t.Fatalf("preview source = %q", gotSource)
	}
	if got.Width <= 0 || got.Height <= 0 || got.Shapes == "" || len(got.Labels) == 0 {
		t.Fatalf("preview result is incomplete: %+v", got)
	}
	if h.e.Source() != beforeSource || h.e.Session.Selection() != beforeSelection {
		t.Fatalf("preview changed document state: source equal=%v selection=%+v want %+v", h.e.Source() == beforeSource, h.e.Session.Selection(), beforeSelection)
	}
}

// TestDiagramPreviewIsAVisibleBlockAction: the corner that used to be a live,
// invisible hit rect is the family's fullscreen mark at the block's own
// top-right, inset 8 — with a name, a tooltip and a Tab stop — and a press
// outside that mark no longer opens the preview.
func TestDiagramPreviewIsAVisibleBlockAction(t *testing.T) {
	h, l := diagramHarness(t)
	var gotSource string
	opts := h.e.Options()
	opts.OnDiagramPreview = func(source string, result diagrams.Result) { gotSource = source }
	h.e.SetOptions(opts)
	h.frame()
	h.frame()
	action, ok := h.tt.Find(testText.EditorDiagramPreviewAction())
	if !ok {
		t.Fatalf("the preview action is missing; labels=%v", h.tt.Texts())
	}
	// The mark is the row's second action: the mode chip owns the corner, the
	// fullscreen mark sits one step to its left, and the row itself ends on the
	// family anchor — the block's own top-right, inset 8.
	mode, ok := h.tt.Find("mermaid · " + testText.EditorSourceAction())
	if !ok {
		t.Fatalf("the mode chip is missing; labels=%v", h.tt.Texts())
	}
	anchorRight := h.e.elemRect.X + l.x + l.w - blockactions.DefaultPadding
	if !rectNear(ui.Rect{X: anchorRight - mode.W, Y: mode.Y, W: mode.W, H: mode.H}, mode) {
		t.Fatalf("the mode chip = %+v, want the row's right edge on the anchor %v", mode, anchorRight)
	}
	if !rectNear(action, ui.Rect{X: mode.X - blockactions.Gap - actionbutton.DefaultSize, Y: mode.Y, W: actionbutton.DefaultSize, H: actionbutton.DefaultSize}) {
		t.Fatalf("preview action = %+v, want the slot left of the mode chip %+v", action, mode)
	}
	if action.Y != h.e.elemRect.Y-h.e.scroll.Y()+l.y+blockactions.DefaultPadding {
		t.Fatalf("the row's top = %v, want the block's inset 8", action.Y)
	}
	info, ok := accessNamed(h.tt, testText.EditorDiagramPreviewAction())
	if !ok {
		t.Fatal("the preview mark has no accessible name")
	}
	if !info.Focusable {
		t.Fatal("the preview mark is not a Tab stop")
	}
	if info.Description != testText.EditorDiagramPreviewAction() {
		t.Fatalf("preview tooltip = %q, want its name", info.Description)
	}
	h.tt.ClickAt(ui.Point{X: action.X + action.W/2, Y: action.Y + action.H/2})
	h.frame()
	if want := strings.TrimSuffix(strings.TrimPrefix(wideDiagram, "```mermaid\n"), "\n```"); gotSource != want {
		t.Fatalf("preview source = %q, want %q", gotSource, want)
	}

	// The old invisible rect reached above the mark; on a fresh block a press
	// there must not open the preview any more (it may still be the painted
	// source toggle's area, which is a control of its own).
	h2, _ := diagramHarness(t)
	var got2 string
	opts2 := h2.e.Options()
	opts2.OnDiagramPreview = func(source string, result diagrams.Result) { got2 = source }
	h2.e.SetOptions(opts2)
	h2.frame()
	h2.frame()
	h2.tt.ClickAt(ui.Point{X: action.X + action.W/2, Y: action.Y - 4})
	h2.frame()
	if got2 != "" {
		t.Fatalf("a press above the mark opened the preview: %q", got2)
	}
}

func TestDiagramScrollsSideways(t *testing.T) {
	h, l := diagramHarness(t)
	v := l.view
	box, contentW := h.e.diagramBox(l, v, 0, 0)
	if contentW <= box.W {
		t.Fatalf("diagram width %v does not overflow the column %v", contentW, box.W)
	}
	if v.diagX != 0 {
		t.Fatalf("diagram starts scrolled: %v", v.diagX)
	}
	// A sideways swipe over the diagram scrolls it, not the document.
	h.tt.Scroll(ui.Point{X: box.X + 30, Y: box.Y + 30}, 120, 0)
	h.frame()
	if v.diagX <= 0 {
		t.Fatalf("swipe did not scroll the diagram: %v", v.diagX)
	}
	// It stops at the content's end.
	h.tt.Scroll(ui.Point{X: box.X + 30, Y: box.Y + 30}, contentW*2, 0)
	h.frame()
	if v.diagX != contentW-box.W {
		t.Fatalf("diagram scrolled to %v, want %v", v.diagX, contentW-box.W)
	}
	// Shift turns a wheel notch sideways, back toward the start. A wheel
	// event carries the modifiers the platform reports, which a Tester's
	// Wheel does not, so the event goes to the editor as it would come.
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	h.e.scrollDiagram(ui.ScrollEvent{X: box.X + 30, Y: box.Y + 30, DY: -60, Mods: ui.Shift})
	h.frame()
	if v.diagX >= contentW-box.W {
		t.Fatalf("Shift+wheel did not scroll the diagram back: %v", v.diagX)
	}
}

func TestDiagramScrollBarDrags(t *testing.T) {
	h, l := diagramHarness(t)
	box0, _ := h.e.diagramBox(l, l.view, 0, 0)
	h.tt.Scroll(ui.Point{X: box0.X + 30, Y: box0.Y + 30}, 30, 0)
	h.frame()
	v := l.view
	box, contentW := h.e.diagramBox(l, v, 0, 0)
	track, thumb := diagramBarRects(box, contentW, v.diagX)
	if !track.Contains(ui.Point{X: thumb.X + thumb.W/2, Y: thumb.Y + 1}) {
		t.Fatal("the thumb is not on its track")
	}
	h.tt.Press(ui.Point{X: thumb.X + thumb.W/2, Y: thumb.Y + 1}, 0)
	h.frame()
	if h.e.diagDrag == nil {
		t.Fatal("pressing the bar did not start a drag")
	}
	h.tt.MoveTo(ui.Point{X: track.X + track.W - 1, Y: track.Y + 1})
	h.frame()
	h.tt.Release(ui.Point{X: track.X + track.W - 1, Y: track.Y + 1})
	h.frame()
	if v.diagX != contentW-box.W {
		t.Fatalf("dragging the thumb to the end left the diagram at %v, want %v", v.diagX, contentW-box.W)
	}
	if h.e.diagDrag != nil {
		t.Fatal("letting go did not end the drag")
	}
}

func TestDiagramBarShowsOnlyOnOverflow(t *testing.T) {
	h := newHarness(t, "```mermaid\ngraph LR\nA[一] --> B[二]\n```\n\n尾\n")
	h.caretAt(len(h.e.Source()))
	h.frame()
	l := h.e.leaves[0]
	if l.view == nil || l.view.diagramModel == nil {
		t.Fatal("the mermaid block did not produce a neutral diagram model")
	}
	box, contentW := h.e.diagramBox(l, l.view, 0, 0)
	if contentW > box.W {
		t.Fatalf("a small diagram overflows: %v > %v", contentW, box.W)
	}
	if _, _, _, _, ok := h.e.diagramBarAt(box.X+10, box.Y+box.H+4); ok {
		t.Fatal("a diagram that fits shows a scroll bar")
	}
}

// TestDiagramPans checks that a rendered diagram is dragged sideways with
// the pointer, not only with its bar, and that a press without a drag
// leaves the source alone.
func TestDiagramPans(t *testing.T) {
	h, l := diagramHarness(t)
	v := l.view
	box, contentW := h.e.diagramBox(l, v, 0, 0)
	if contentW <= box.W {
		t.Fatalf("diagram width %v does not overflow the column %v", contentW, box.W)
	}
	caret := h.e.Caret()
	x, y := box.X+box.W/2, box.Y+box.H/2

	h.tt.MoveTo(ui.Point{X: x, Y: y})
	if h.e.cursor != s.CursorGrab {
		t.Fatalf("the pointer over a diagram is %v, want the grab shape", h.e.cursor)
	}
	h.tt.Press(ui.Point{X: x, Y: y}, 0)
	h.frame()
	if h.e.diagPan == nil {
		t.Fatal("pressing the diagram did not start a pan")
	}
	if h.e.Caret() != caret {
		t.Fatal("pressing the diagram moved the caret into its source")
	}
	h.tt.MoveTo(ui.Point{X: x - 120, Y: y})
	h.frame()
	if v.diagX <= 0 {
		t.Fatalf("dragging left did not pan the diagram: %v", v.diagX)
	}
	// Dragging past the start clamps at the first column.
	h.tt.MoveTo(ui.Point{X: x + 400, Y: y})
	h.frame()
	if v.diagX != 0 {
		t.Fatalf("dragging right left the diagram at %v, want its start", v.diagX)
	}
	// A little more than the whole content travels puts the end in view.
	h.tt.MoveTo(ui.Point{X: x - 2*contentW, Y: y})
	h.frame()
	if v.diagX != contentW-box.W {
		t.Fatalf("dragging left left the diagram at %v, want its end %v", v.diagX, contentW-box.W)
	}
	h.tt.Release(ui.Point{X: x - 2*contentW, Y: y})
	h.frame()
	if h.e.diagPan != nil {
		t.Fatal("letting go did not end the pan")
	}
	if h.e.Caret() != caret {
		t.Fatal("panning moved the caret into the diagram")
	}
}

// TestDiagramToggleSource checks the mode chip in the diagram's action row:
// it shows the source, says the state with the family's Selected fill, and is
// the same control that brings the chart back.
func TestDiagramToggleSource(t *testing.T) {
	h, _ := diagramHarness(t)
	caret := h.e.Caret()
	sourceName := "mermaid · " + testText.EditorSourceAction()
	source, ok := h.tt.Find(sourceName)
	if !ok {
		t.Fatalf("the mode chip is missing; labels=%v", h.tt.Texts())
	}
	if source.H != actionbutton.DefaultSize {
		t.Fatalf("mode chip height = %v, want the row's %v", source.H, actionbutton.DefaultSize)
	}
	info, ok := accessNamed(h.tt, sourceName)
	if !ok || !info.Focusable {
		t.Fatalf("the mode chip is not a named Tab stop: %+v", info)
	}
	h.tt.ClickAt(ui.Point{X: source.X + source.W/2, Y: source.Y + source.H/2})
	h.frame()
	if h.e.Caret() != caret {
		t.Fatalf("the chip moved the caret from %d to %d", caret, h.e.Caret())
	}
	l := blockOfKind(h, kCode)
	if l == nil || l.view == nil || l.view.diagramModel != nil {
		t.Fatal("the block still draws its diagram after showing the source")
	}
	if !strings.Contains(l.view.disp.text, "```") {
		t.Fatalf("the source shows %q, without its fence", l.view.disp.text)
	}
	chartName := "mermaid · " + testText.EditorChartAction()
	chart, ok := h.tt.Find(chartName)
	if !ok {
		t.Fatalf("the chart chip is missing; labels=%v", h.tt.Texts())
	}
	state, ok := accessNamed(h.tt, chartName)
	if !ok || !state.Checked {
		t.Fatalf("the chart chip does not show the selected state: %+v", state)
	}
	h.tt.ClickAt(ui.Point{X: chart.X + chart.W/2, Y: chart.Y + chart.H/2})
	for i := 0; i < 2; i++ {
		h.frame()
	}
	if h.e.Caret() != caret {
		t.Fatalf("the chip moved the caret from %d to %d", caret, h.e.Caret())
	}
	l = blockOfKind(h, kCode)
	if l == nil || l.view == nil || l.view.diagramModel == nil {
		t.Fatal("the diagram did not come back")
	}
}

// blockOfKind returns the first leaf of a kind, in the layout as it stands.
func blockOfKind(h *harness, k leafKind) *leaf {
	for _, l := range h.e.leaves {
		if l.kind == k {
			return l
		}
	}
	return nil
}

// TestDiagramKeepsItsScroll proves the sideways scroll belongs to the
// view: editing another block leaves it alone.
func TestDiagramKeepsItsScroll(t *testing.T) {
	h, l := diagramHarness(t)
	v := l.view
	box, _ := h.e.diagramBox(l, v, 0, 0)
	h.tt.Scroll(ui.Point{X: box.X + 30, Y: box.Y + 30}, 90, 0)
	h.frame()
	at := v.diagX
	if at <= 0 {
		t.Fatal("the diagram did not scroll")
	}
	h.caretAt(len(h.e.Source()))
	h.typ("tail")
	h.frame()
	if l.view == nil || l.view.diagramModel == nil {
		t.Fatal("the diagram is gone")
	}
	if got := l.view.diagX; got != at {
		t.Fatalf("an edit outside the diagram moved its scroll from %v to %v", at, got)
	}
	if !strings.HasSuffix(h.e.Source(), "tail") {
		t.Fatal("the edit did not land")
	}
}

func TestDiagramScrollbarExpiresWhileHovered(t *testing.T) {
	h, l := diagramHarness(t)
	box, _ := h.e.diagramBox(l, l.view, 0, 0)
	h.tt.MoveTo(ui.Point{X: box.X + 10, Y: box.Y + box.H + 4})
	h.frame()
	if l.view.diagBarShown {
		t.Fatal("hover revealed scrollbar")
	}
	h.tt.Scroll(ui.Point{X: box.X + 30, Y: box.Y + 30}, 30, 0)
	h.frame()
	if !l.view.diagBarShown {
		t.Fatal("scroll did not reveal scrollbar")
	}
	h.tt.MoveTo(ui.Point{X: box.X + 10, Y: box.Y + box.H + 4})
	h.tt.Advance(scrollbar.VisibleFor + time.Second)
	h.frame()
	if l.view.diagBarShown {
		t.Fatal("hover prevented scrollbar expiration")
	}
}

// writeAnimatedGIF writes a flat-colour animated GIF and returns its folder
// and file name. Every frame is the fixture's picture colour, so a selected
// GIF's slot must paint exactly the pixels a PNG's does.
func writeAnimatedGIF(t *testing.T, w, h, frames int, c color.RGBA) (dir, name string) {
	t.Helper()
	dir, name = t.TempDir(), "animation.gif"
	palette := color.Palette{c}
	animation := gif.GIF{}
	for i := 0; i < frames; i++ {
		frame := image.NewPaletted(image.Rect(0, 0, w, h), palette)
		animation.Image = append(animation.Image, frame)
		animation.Delay = append(animation.Delay, 4)
	}
	var data bytes.Buffer
	if err := gif.EncodeAll(&data, &animation); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, name
}

// gifPictureHarness opens a document whose only picture is an animated GIF and
// returns the harness, the picture's source offset and its hit region.
func gifPictureHarness(t *testing.T, onPreview func(string)) (*harness, int, imageHit) {
	t.Helper()
	dir, name := writeAnimatedGIF(t, 160, 80, 3, pictureInk)
	src := "before\n\n![[" + name + "]]\n\nafter"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir, opts.OnImagePreview = dir, onPreview
	h.e.SetOptions(opts)
	h.frame()
	if len(h.e.imageHits) == 0 {
		t.Fatal("the GIF block is not painted as a picture")
	}
	return h, strings.Index(src, "![["), h.e.imageHits[0]
}

// waitForPictureBitmap lets the toolkit decode and paint the picture.
func waitForPictureBitmap(t *testing.T, h *harness) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the picture's bitmap did not arrive")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// TestAnAnimatedGIFBlockIsAPictureBlock pins that an animated GIF is the same
// picture block a PNG is, from the predicates the press and the paint ask down
// to the pixels the selected slot wears.
func TestAnAnimatedGIFBlockIsAPictureBlock(t *testing.T) {
	var previewed string
	h, imageAt, hit := gifPictureHarness(t, func(path string) { previewed = path })
	leaf := h.e.leafAt(imageAt)
	if leaf == nil {
		t.Fatal("the GIF block has no leaf")
	}
	if !h.e.pictureBlock(leaf) {
		t.Fatalf("the GIF block is not a picture block: view %+v, inlines %+v", leaf.view, h.e.viewInlines(leaf))
	}
	if got := h.e.clickActionAt(leaf.lineStart); got != blockcaps.ClickSelect {
		t.Fatalf("a press on the GIF block means %v, want %v", got, blockcaps.ClickSelect)
	}

	// An animated GIF composes its first frame on the decode queue, so the
	// block is a picture without a bitmap until that frame arrives. A press
	// there is still a press on the block: it selects, and the image preview
	// stays the action row's job.
	hit.obj.bmp, hit.obj.mediaImage.Bitmap = nil, nil
	h.tt.ClickAt(ui.Point{X: h.e.elemRect.X + hit.box.X + hit.box.W/2, Y: h.e.elemRect.Y + hit.box.Y + hit.box.H/2})
	h.frame()
	if previewed != "" {
		t.Fatalf("a press on the GIF block opened the image preview %q instead of selecting it", previewed)
	}
	if !h.e.blockSelected(h.e.leafAt(imageAt)) {
		t.Fatal("a press on the GIF block did not select it before its first frame arrived")
	}

	// Once the animation runs, the selected slot paints exactly what a PNG's
	// does: the picture at its centre and the tint beside it.
	waitForPictureBitmap(t, h)
	h.frame()
	if !h.e.blockSelected(h.e.leafAt(imageAt)) {
		t.Fatal("the running animation dropped the block's selection")
	}
	gifSlot, ok := h.e.pictureSlotBox(h.e.leafAt(imageAt))
	if !ok {
		t.Fatal("the selected GIF block has no slot")
	}
	gifImg := h.tt.Image()
	gifCentre := rgbaAt(gifImg, int(gifSlot.X+gifSlot.W/2), int(gifSlot.Y+gifSlot.H/2))
	gifEdge := rgbaAt(gifImg, int(gifSlot.X)+8, int(gifSlot.Y+gifSlot.H/2))

	png, pngAt := pictureBlockHarness(t, 160, 80, VimWalkLines)
	pngHit := png.e.imageHits[0]
	png.tt.ClickAt(ui.Point{X: png.e.elemRect.X + pngHit.box.X + pngHit.box.W/2, Y: png.e.elemRect.Y + pngHit.box.Y + pngHit.box.H/2})
	png.frame()
	pngSlot, ok := png.e.pictureSlotBox(png.e.leafAt(pngAt))
	if !ok {
		t.Fatal("the selected PNG block has no slot")
	}
	pngImg := png.tt.Image()
	pngCentre := rgbaAt(pngImg, int(pngSlot.X+pngSlot.W/2), int(pngSlot.Y+pngSlot.H/2))
	pngEdge := rgbaAt(pngImg, int(pngSlot.X)+8, int(pngSlot.Y+pngSlot.H/2))

	if gifCentre != pngCentre || gifCentre != s.RGB(pictureInk.R, pictureInk.G, pictureInk.B) {
		t.Fatalf("the selected GIF paints its centre %+v, the PNG %+v, the picture %+v", gifCentre, pngCentre, pictureInk)
	}
	wantTint := over(png.e.lk.accent.Alpha(imageSlotSelectionFill), theme.Slot(png.e.lk.dark))
	if gifEdge != pngEdge || !nearColor(gifEdge, wantTint, 2) {
		t.Fatalf("the selected GIF paints its slot edge %+v, the PNG %+v, want the tint %+v", gifEdge, pngEdge, wantTint)
	}
}

func TestCopyImageObjectPastesAsVaultRelativeInternalEmbed(t *testing.T) {
	h := newHarness(t, "before after")
	h.e.opts.AssetRoot = filepath.Join(t.TempDir(), "vault")
	path := filepath.Join(h.e.opts.AssetRoot, "Attachments", "Flow | draft].png")

	h.e.copyImageObject(path)
	md, err := h.clip.Read(transfer.Markdown)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(md), "![[Attachments/Flow \\| draft\\].png]]"; got != want {
		t.Fatalf("copied Markdown image object = %q, want %q", got, want)
	}
	plain, err := h.clip.Read(transfer.Text)
	if err != nil || string(plain) != string(md) {
		t.Fatalf("copied plain text = %q, err %v; want same internal embed", plain, err)
	}

	h.caretAt(len("before "))
	h.e.Paste(false)
	if got, want := h.e.Source(), "before ![[Attachments/Flow \\| draft\\].png]]after"; got != want {
		t.Fatalf("pasted image object = %q, want %q", got, want)
	}
}

func TestCopyImageObjectOutsideVaultUsesFilename(t *testing.T) {
	h := newHarness(t, "")
	h.e.opts.AssetRoot = filepath.Join(t.TempDir(), "vault")
	h.e.copyImageObject(filepath.Join(t.TempDir(), "outside.png"))
	md, err := h.clip.Read(transfer.Markdown)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(md), "![[outside.png]]"; got != want {
		t.Fatalf("copied external image object = %q, want %q", got, want)
	}
}

func TestInlineImageRightClickMenuOffersCopyAndPreview(t *testing.T) {
	root := t.TempDir()
	imagePath := filepath.Join(root, "Attachments", "diagram.png")
	if err := os.MkdirAll(filepath.Dir(imagePath), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(imagePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 40, 30))); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, "![[Attachments/diagram.png]]")
	opts := h.e.Options()
	opts.AssetRoot = root
	opts.BaseDir = root
	opts.WriteClipboard = func(data transfer.Data) { h.clip = data }
	opts.OnImagePreview = func(string) {}
	h.e.SetOptions(opts)
	h.frame()
	if len(h.e.imageHits) == 0 {
		t.Fatal("inline image has no hit box")
	}
	box := h.e.imageHits[0].box
	h.tt.RightClickAt(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
	h.frame()
	menu := h.tt.Menu()
	wantCopy, wantPreview := false, false
	for _, item := range menu {
		wantCopy = wantCopy || item == testText.CommonCopyAction()
		wantPreview = wantPreview || item == testText.ImagePreviewTitle()
	}
	if !wantCopy || !wantPreview {
		t.Fatalf("inline image context menu = %#v, want Copy and Preview", menu)
	}
	if err := h.tt.ChooseMenuItem(testText.CommonCopyAction()); err != nil {
		t.Fatalf("choose Copy from image context menu: %v", err)
	}
	data, err := h.clip.Read(transfer.Markdown)
	if err != nil || string(data) != "![[Attachments/diagram.png]]" {
		t.Fatalf("image menu copy = %q, err %v", data, err)
	}
}

func TestImageResizeReferenceMarkdownIsUndoableAndDoesNotWriteImage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample file.png")
	var encoded bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 120, 60))
	img.Set(0, 0, color.RGBA{R: 12, G: 34, B: 56, A: 255})
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	src := "![nested [alt]][pic]\n\n[pic]: sample%20file.png \"a title\"\n"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	h.frame()
	var obj *object
	for _, l := range h.e.leaves {
		if l.view == nil {
			continue
		}
		for _, pc := range l.view.disp.pieces {
			if pc.obj != nil && pc.obj.imageSource.Syntax == media.ImageSyntaxMarkdown {
				obj = pc.obj
				break
			}
		}
	}
	if obj == nil {
		t.Fatalf("reference image was not parsed as an image: %#v", h.e.leaves)
	}
	if obj.imageDest != "sample%20file.png" || obj.imageTitle != "a title" || !strings.Contains(obj.alt, "alt") {
		t.Fatalf("parsed image metadata: dest=%q alt=%q title=%q", obj.imageDest, obj.alt, obj.imageTitle)
	}
	if obj.imagePath != path {
		t.Fatalf("resolved preview path = %q, want %q", obj.imagePath, path)
	}

	hit := imageHit{obj: obj}
	h.e.resizeImageSource(hit, 180)
	if !strings.Contains(h.e.Source(), `![nested [alt]|180][pic]`) || !strings.Contains(h.e.Source(), `[pic]: sample%20file.png "a title"`) {
		t.Fatalf("resized source did not preserve Markdown reference and title: %q", h.e.Source())
	}
	if !h.e.Undo() || h.e.Source() != src {
		t.Fatalf("undo did not restore original image reference: %q", h.e.Source())
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, before) {
		t.Fatalf("resize changed image bytes: err=%v", err)
	}
}

func TestWikiImageResizeUsesWidthPipeAndUndo(t *testing.T) {
	const src = "![[assets/foo.png]]"
	e := New(src, Options{FontSize: 16})
	e.lk.size = 16
	e.lk.lh = 1.7
	e.layoutIfNeeded()
	var obj *object
	for _, l := range e.leaves {
		if l.view != nil {
			for _, pc := range l.view.disp.pieces {
				if pc.obj != nil && pc.obj.imageSource.Syntax == media.ImageSyntaxWiki {
					obj = pc.obj
				}
			}
		}
	}
	if obj == nil {
		t.Fatal("wiki image has no drawable object")
	}
	e.resizeImageSource(imageHit{obj: obj}, 240)
	if e.Source() != "![[assets/foo.png|240]]" {
		t.Fatalf("resized wiki source %q", e.Source())
	}
	if !e.Undo() || e.Source() != src {
		t.Fatalf("undo left wiki width: %q", e.Source())
	}
}

func TestImageHoverDragCancelCommitAndUndo(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "live.png")
	img := image.NewRGBA(image.Rect(0, 0, 160, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 160; x++ {
			img.Set(x, y, color.RGBA{R: uint8(40 + x), G: uint8(80 + y), B: 200, A: 255})
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	originalBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	src := `![live](live.png)`
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	h.frame()
	if len(h.e.imageHits) == 0 {
		t.Fatal("paint did not publish the image hit region")
	}
	base := append([]byte(nil), h.tt.Image().Pix...)
	hit := h.e.imageHits[0]
	h.tt.MoveTo(ui.Point{X: hit.box.X + hit.box.W/2, Y: hit.box.Y + hit.box.H/2})
	h.frame()
	if bytes.Equal(base, h.tt.Image().Pix) {
		t.Fatal("hover did not draw image preview/source controls")
	}
	if capture := os.Getenv("TARN_IMAGE_HOVER_CAPTURE"); capture != "" {
		f, err := os.Create(capture)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, h.tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	hit = h.e.imageHits[0]
	grip := media.GripRect(hit.box, h.e.lk.size)
	x, y := grip.X+grip.W/2, grip.Y+grip.H/2
	startWidth := hit.obj.w
	h.e.input(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, X: x, Y: y})
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	h.e.input(ui.InputEvent{Kind: inputPointerMove, Button: 0, X: x + 40, Y: y + 20})
	h.frame()
	if h.e.Source() != src {
		t.Fatalf("source changed before pointer release: %q", h.e.Source())
	}
	if len(h.e.imageHits) == 0 || h.e.imageHits[0].obj.w <= startWidth {
		t.Fatalf("drag did not resize the live layout: start %.1f hits %+v", startWidth, h.e.imageHits)
	}
	h.e.input(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyEscape})
	h.frame()
	if h.e.Source() != src || h.e.imageHits[0].obj.w != startWidth {
		t.Fatal("cancel did not restore the original image view")
	}
	hit = h.e.imageHits[0]
	grip = media.GripRect(hit.box, h.e.lk.size)
	x, y = grip.X+grip.W/2, grip.Y+grip.H/2
	h.e.input(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, X: x, Y: y})
	h.e.input(ui.InputEvent{Kind: inputPointerMove, Button: 0, X: x + 40, Y: y + 20})
	h.frame()
	wantWidth := h.e.imageDrag.gesture.PreviewWidth()
	h.e.input(ui.InputEvent{Kind: ui.InputPointerUp, Button: 0, X: x + 40, Y: y + 20})
	h.frame()
	if !strings.Contains(h.e.Source(), "|"+strconv.Itoa(int(wantWidth))+"](live.png)") {
		t.Fatalf("release did not persist Markdown width: %q", h.e.Source())
	}
	if !h.e.Undo() || h.e.Source() != src {
		t.Fatalf("resize was not one undo step: %q", h.e.Source())
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, originalBytes) {
		t.Fatalf("drag resize changed source image bytes: err=%v", err)
	}
}

func TestImageResizePreservesImplicitReferenceLookup(t *testing.T) {
	for _, embed := range []string{"![photo][]", "![photo]"} {
		src := embed + "\n\n[photo]: absent.png \"caption\"\n"
		h := newHarness(t, src)
		if len(h.e.imageHits) == 0 {
			t.Fatalf("no image parsed for %q", embed)
		}
		h.e.resizeImageSource(h.e.imageHits[0], 220)
		h.frame()
		if !strings.Contains(h.e.Source(), "![photo|220][photo]") {
			t.Fatalf("reference lookup changed: %q", h.e.Source())
		}
		if len(h.e.imageHits) == 0 || h.e.imageHits[0].obj.imageDest != "absent.png" {
			t.Fatal("resized reference no longer resolves")
		}
		if !h.e.Undo() || h.e.Source() != src {
			t.Fatal("resize undo failed")
		}
	}
}

func TestAPictureBodyPressSelectsAndDoubleClickPreviews(t *testing.T) {
	dir := t.TempDir()
	var got string
	src := "before\n\n![sample](sample%20file.png)\n"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir = dir
	opts.OnImagePreview = func(path string) { got = path }
	h.e.SetOptions(opts)
	h.frame()
	if len(h.e.imageHits) == 0 {
		t.Fatal("no rendered image region")
	}
	hit := h.e.imageHits[0]
	x, y := hit.box.X+hit.box.W/2, hit.box.Y+hit.box.H/2
	// The picture is the block's face, so a body press picks the block. The
	// resolved path is still one deliberate double-click away.
	h.e.input(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Clicks: 1, X: x, Y: y})
	if got != "" {
		t.Fatalf("a body press opened the preview %q instead of selecting", got)
	}
	if !h.e.blockSelected(hit.leaf) {
		t.Fatal("a body press did not select the picture block")
	}
	h.e.input(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Clicks: 2, X: x, Y: y})
	if got != filepath.Join(dir, "sample file.png") {
		t.Fatalf("preview callback got %q", got)
	}
	if h.e.Source() != src {
		t.Fatal("opening preview changed Markdown source")
	}
}

func TestStandaloneImageAlignmentSurvivesSourceReveal(t *testing.T) {
	for _, tc := range []struct {
		name       string
		left       bool
		wantCenter bool
	}{
		{name: "centered", wantCenter: true},
		{name: "left aligned", left: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "sample.png")
			var encoded bytes.Buffer
			bitmap := image.NewRGBA(image.Rect(0, 0, 120, 60))
			for y := 0; y < 60; y++ {
				for x := 0; x < 120; x++ {
					bitmap.Set(x, y, color.RGBA{R: 80, G: 130, B: 190, A: 255})
				}
			}
			if err := png.Encode(&encoded, bitmap); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, encoded.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			h := newHarness(t, "![sample](missing.png)")
			opts := h.e.Options()
			opts.BaseDir = dir
			h.e.SetOptions(opts)
			h.e.SetSource("![sample](sample.png)")
			h.frame()
			h.frame()
			if len(h.e.imageHits) == 0 {
				t.Fatal("standalone image has no hit box")
			}
			hit := h.e.imageHits[0]
			if tc.left {
				// The UI no longer offers left alignment: drive the kept branch
				// directly so a future block-level layout still has coverage.
				h.e.toggleImageAlignment(hit)
				h.frame()
				hit = h.e.imageHits[0]
			}
			before, ok := standaloneImageX(hit.leaf)
			if !ok {
				t.Fatal("image object has no layout rectangle")
			}
			h.e.toggleSource(hit.leaf)
			h.frame()
			h.tt.Advance(400 * time.Millisecond)
			h.frame()
			hit = h.e.imageHits[0]
			h.shot("standalone-image-source-" + strings.ReplaceAll(tc.name, " ", "-"))
			// The block's Markdown is on the slot's first line and the
			// picture is scaled into the rest (see picture_source_test.go).
			// The picture is centred in the slot while it is entered, as it
			// is when it is drawn alone; its alignment is presentation state
			// that the close below puts back exactly.
			if _, slot, _, ok := h.e.pictureGeometry(hit.leaf); !ok {
				t.Fatal("the entered picture has no slot")
			} else if got, want := hit.box.X+hit.box.W/2, slot.X+slot.W/2; math.Abs(float64(got-want)) > 2 {
				t.Fatalf("%s entered picture is centred at %.1f, its slot at %.1f", tc.name, got, want)
			}
			if tc.wantCenter && before < h.e.colW/3 {
				t.Fatalf("centered image was not placed near the center: x=%.1f column=%.1f", before, h.e.colW)
			}
			if !tc.wantCenter && before > h.e.colW/4 {
				t.Fatalf("left-aligned image was not placed near the left edge: x=%.1f column=%.1f", before, h.e.colW)
			}
			if got := hit.obj.alignCenter; got != tc.wantCenter {
				t.Fatalf("alignment mode = %v, want centered=%v; source=%d alignments=%v", got, tc.wantCenter, hit.obj.imageSource.From, h.e.imageAlignments)
			}
			h.e.toggleSource(hit.leaf)
			h.frame()
			h.tt.Advance(400 * time.Millisecond)
			h.frame()
			hit = h.e.imageHits[0]
			collapsed, ok := standaloneImageX(hit.leaf)
			if !ok || collapsed != before {
				t.Fatalf("source collapse moved image horizontally: before %.1f after %.1f (ok=%v)", before, collapsed, ok)
			}
			h.tt.MoveTo(ui.Point{X: hit.box.X + hit.box.W/2, Y: hit.box.Y + hit.box.H/2})
			h.frame()
			h.shot("standalone-image-controls-" + strings.ReplaceAll(tc.name, " ", "-"))
		})
	}
}

func standaloneImageX(l *leaf) (float32, bool) {
	if l == nil || l.view == nil || l.view.layout == nil {
		return 0, false
	}
	for _, obj := range l.view.layout.Objects() {
		return obj.Rect.X, true
	}
	return 0, false
}

func TestStandaloneImageIsCenteredAndHasRoundedCorners(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "corner.png")
	var encoded bytes.Buffer
	bitmap := image.NewRGBA(image.Rect(0, 0, 120, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 120; x++ {
			bitmap.Set(x, y, color.RGBA{R: 235, G: 40, B: 40, A: 255})
		}
	}
	if err := png.Encode(&encoded, bitmap); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, "![corner](corner.png)")
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	h.e.SetSource("![corner](corner.png)")
	h.frame()
	deadline := time.Now().Add(5 * time.Second)
	for len(h.e.imageHits) == 0 || h.e.imageHits[0].obj.asset == nil || !h.e.imageHits[0].obj.asset.Loaded() {
		if time.Now().After(deadline) {
			t.Fatal("image did not finish loading")
		}
		time.Sleep(5 * time.Millisecond)
		h.frame()
	}
	h.frame()
	hit := h.e.imageHits[0]
	wantX := h.e.colX + (h.e.colW-hit.box.W)/2
	if math.Abs(float64(hit.box.X-wantX)) > 1 {
		t.Fatalf("standalone image x = %.1f, want centered at %.1f (column %.1f, image %.1f)", hit.box.X, wantX, h.e.colW, hit.box.W)
	}

	img := h.tt.Image()
	r, g, b, _ := img.RGBAAt(int(hit.box.X), int(hit.box.Y)).RGBA()
	plain := color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}
	if plain.R > 200 && plain.G < 80 && plain.B < 80 {
		t.Fatalf("image corner pixel is still the image color %v; corners are not rounded", plain)
	}
	r, g, b, _ = img.RGBAAt(int(hit.box.X+hit.box.W/2), int(hit.box.Y+1)).RGBA()
	top := color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}
	if top.R < 180 || top.G > 100 || top.B > 100 {
		t.Fatalf("image top edge pixel = %v, want the image color", top)
	}
	h.shot("standalone-image-rounded")
}

func TestVirtualLayoutForMediumImageNoteLoadsImagesOnDemand(t *testing.T) {
	dir := t.TempDir()
	src := stressImages(dir, 18)
	e := New(src, editorTestOptions(Options{FontSize: 16, BaseDir: dir}))
	if len(e.leaves) >= virtualLayoutCeiling {
		t.Fatalf("fixture has %d leaves, want a medium note below the general threshold", len(e.leaves))
	}
	if !e.virtualLayout() {
		t.Fatalf("%d-leaf image note did not use viewport layout", len(e.leaves))
	}

	tester := stressTester(e)
	tester.Frame()
	var imageLeaves []*leaf
	for _, l := range e.leaves {
		if leafMayContainImage(e.Source(), l) {
			imageLeaves = append(imageLeaves, l)
		}
	}
	if len(imageLeaves) != 18 {
		t.Fatalf("fixture has %d image leaves, want 18", len(imageLeaves))
	}
	if imageLeaves[0].view == nil || !imageLeaves[0].view.hasImageAsset() {
		t.Fatal("first visible image did not create its asset view")
	}
	last := imageLeaves[len(imageLeaves)-1]
	if last.y <= e.scroll.Y()+e.viewH {
		t.Fatalf("last image at y=%v is not below viewport bottom %v", last.y, e.scroll.Y()+e.viewH)
	}
	if last.view != nil && last.view.hasImageAsset() {
		t.Fatal("first frame created an asset view for the offscreen last image")
	}

	lastStart, lastY := last.start, last.y
	e.scroll.ScrollTo(e.scroll.X(), max(e.docH-e.viewH, 0))
	e.layoutIfNeeded()
	var scrolledLast *leaf
	for _, l := range e.leaves {
		if l.start == lastStart && leafMayContainImage(e.Source(), l) {
			scrolledLast = l
			break
		}
	}
	if scrolledLast == nil || scrolledLast.view == nil || !scrolledLast.view.hasImageAsset() {
		t.Fatalf("scrolling to last image at y=%v (offset %d) did not create its asset view; scroll=%v docH=%v viewport=%v band=[%v,%v] target=%+v",
			lastY, lastStart, e.scroll.Y(), e.docH, e.viewH, e.viewTop, e.viewBottom, scrolledLast)
	}
}

func TestVirtualLayoutDropsOffscreenImageViews(t *testing.T) {
	dir := t.TempDir()
	src := stressImages(dir, 80)
	e := New(src, editorTestOptions(Options{FontSize: 16, BaseDir: dir}))
	tester := stressTester(e)
	tester.Frame()
	if !e.virtualLayout() {
		t.Fatalf("fixture has %d leaves, want viewport layout", len(e.leaves))
	}
	first := e.leaves[0]
	if first.view == nil || !first.view.hasImageAsset() {
		t.Fatal("first visible image has no asset view")
	}
	for _, cached := range e.views {
		if cached.hasImageAsset() {
			t.Fatal("editor view cache retained an image asset")
		}
	}

	e.setSessionSelection(len(e.Source()), len(e.Source()))
	e.scroll.ScrollTo(e.scroll.X(), max(e.docH-e.viewH, 0))
	tester.Frame()
	if first.view != nil && first.view.hasImageAsset() {
		t.Fatal("offscreen image leaf retained its decoded asset view")
	}
}

func TestVirtualLayoutDoesNotRetainPrefetchedImageViews(t *testing.T) {
	dir := t.TempDir()
	src := stressImages(dir, 80)
	e := New(src, editorTestOptions(Options{FontSize: 16, BaseDir: dir}))
	tester := stressTester(e)
	tester.Frame()
	if !e.virtualLayout() {
		t.Fatal("fixture did not enable virtual layout")
	}

	e.setSessionSelection(len(e.Source()), len(e.Source()))
	e.scroll.ScrollTo(e.scroll.X(), max(e.docH-e.viewH, 0)/2)
	tester.Frame()
	viewportTop, viewportBottom := e.scroll.Y(), e.scroll.Y()+e.viewH
	for i, l := range e.leaves {
		if l.view == nil || !l.view.hasImageAsset() {
			continue
		}
		if l.y > viewportBottom || l.y+l.h < viewportTop {
			t.Fatalf("offscreen image leaf %d retained a decoded view at y=%v h=%v outside [%v, %v]", i, l.y, l.h, viewportTop, viewportBottom)
		}
	}
}

func TestLeafViewImageAssetDetection(t *testing.T) {
	if (*leafView)(nil).hasImageAsset() {
		t.Fatal("nil view reported an image asset")
	}
	view := &leafView{disp: display{pieces: []piece{{obj: &object{asset: nil}}}}}
	if view.hasImageAsset() {
		t.Fatal("placeholder without an asset reported an image asset")
	}
	view.disp.pieces[0].obj.asset = &images.Asset{}
	if !view.hasImageAsset() {
		t.Fatal("inline image asset was not detected")
	}
	view.block = &object{asset: &images.Asset{}}
	if !view.hasImageAsset() {
		t.Fatal("block image asset was not detected")
	}
}

func TestJPEGEmbedsResolveDocumentVaultAndBareAttachmentPaths(t *testing.T) {
	root := t.TempDir()
	notes := filepath.Join(root, "notes")
	assets := filepath.Join(root, "assets")
	os.MkdirAll(notes, 0700)
	os.MkdirAll(assets, 0700)
	for _, name := range []string{"photo.jpg", "photo.jpeg", "photo space.JPG"} {
		f, err := os.Create(filepath.Join(assets, name))
		if err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rect(0, 0, 120, 60))
		img.Set(0, 0, color.White)
		if err = jpeg.Encode(f, img, nil); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	for _, src := range []string{"![jpg](../assets/photo.jpg)", "![jpeg](assets/photo.jpeg)", "![[photo.jpg]]", "![[photo space.JPG]]", "![encoded](../assets/photo%20space.JPG)"} {
		h := newHarness(t, "before\n\n"+src+"\n")
		opts := h.e.Options()
		opts.BaseDir = notes
		opts.AssetRoot = root
		opts.ResolveImage = func(src, base, assetRoot string) string {
			return images.ResolveSource(src, images.SourceOptions{
				BaseDir: base, Root: assetRoot, LocalFiles: opts.ImageLocalFiles,
				Lookup: func(name string) string {
					return filepath.Join(assets, name)
				},
			})
		}
		h.e.SetOptions(opts)
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			h.frame()
			if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj.bmp != nil {
				break
			}
			time.Sleep(time.Millisecond)
		}
		if len(h.e.imageHits) == 0 || h.e.imageHits[0].obj.bmp == nil {
			var assetState string
			if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj.asset != nil {
				asset := h.e.imageHits[0].obj.asset
				assetState = fmt.Sprintf(" loaded=%v failed=%v frame=%v version=%d", asset.Loaded(), asset.Failed(), asset.CurrentFrame() != nil, asset.FrameVersion())
			}
			t.Fatalf("JPEG did not render: %s%s", src, assetState)
		}
		if got := h.e.imageHits[0].obj; got.w != 120 || got.h != 60 {
			t.Fatalf("decoded JPEG dimensions were not laid out for %s: got %.1fx%.1f, want 120x60", src, got.w, got.h)
		}
	}
}

func TestLargeDataImageSourceStaysAtomicWhenCaretRevealsImage(t *testing.T) {
	const sourcePrefix = "![image](data:image/png;base64,"
	src := sourcePrefix + strings.Repeat("A", syntax.LargeDataImageThreshold+1) + ")"
	e := New(src, Options{})
	if len(e.leaves) == 0 {
		t.Fatal("image did not produce a document leaf")
	}
	foundImage := false
	for _, in := range e.viewInlines(e.leaves[0]) {
		foundImage = foundImage || in.Kind == syntax.IncrementalImage
	}
	if !foundImage {
		t.Fatal("large data image was not parsed as an image")
	}
	e.focused = true
	e.setSessionHead(len(sourcePrefix) + 1)
	v := e.view(e.leaves[0], 720, false, syntax.IncrementalAlignNone)
	if !v.disp.hasObjects {
		t.Fatal("large data image lost its object presentation")
	}
	if got := len(v.disp.text); got > 4 {
		t.Fatalf("revealed large data image shaped %d display bytes; want one atomic object", got)
	}
	for _, off := range []int{e.leaves[0].start, e.leaves[0].end} {
		if _, ok := v.disp.srcToDisp(off - e.leaves[0].lineStart); !ok {
			t.Fatalf("image source boundary %d no longer maps to its object", off)
		}
	}
}

func TestLargeDataImageFirstStopSkipsBuildingTheInitialView(t *testing.T) {
	payload := strings.Repeat("A", syntax.LargeDataImageThreshold+8)
	for _, tc := range []struct {
		name string
		src  string
	}{
		{"empty alt", "![](data:image/png;base64," + payload + ")"},
		{"plain alt with line ending", "![pasted image](data:image/png;base64," + payload + ")\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := New(tc.src, Options{})
			if got := e.Caret(); got != 0 {
				t.Fatalf("initial caret = %d, want source start", got)
			}
			if len(e.leaves) == 0 || e.leaves[0].kind != kPara || e.leaves[0].view != nil {
				t.Fatal("initial caret lookup built a view for the opaque image")
			}
			if got := e.firstStop(); got != 0 || e.leaves[0].view != nil {
				t.Fatalf("firstStop() = %d or built a view, want source start without layout", got)
			}
		})
	}
}

func TestLargeDataImageInlineFastPathPreservesSourceAndAlt(t *testing.T) {
	const prefix = "![pasted image](data:image/png;base64,"
	src := prefix + strings.Repeat("A", syntax.LargeDataImageThreshold+4) + ")"
	e := New(src, Options{})
	ins := e.viewInlines(e.leaves[0])
	wantEnd := strings.LastIndex(src, ")") + 1
	wantDestStart := strings.Index(src, "data:image/")
	if len(ins) != 2 {
		t.Fatalf("viewInlines returned %d tokens, want image and alt", len(ins))
	}
	if in := ins[0]; in.Kind != syntax.IncrementalImage || in.Start != 0 || in.End != wantEnd || in.Dest != src[wantDestStart:wantEnd-1] || in.Next != 2 {
		t.Fatalf("image inline: kind=%v range=%d..%d dest=%d next=%d", in.Kind, in.Start, in.End, len(in.Dest), in.Next)
	}
	if in := ins[1]; in.Kind != syntax.IncrementalText || in.Text != "pasted image" || in.Start != 2 || in.End != len("![pasted image") {
		t.Fatalf("alt inline: %+v", in)
	}
	if !e.pictureBlock(e.leaves[0]) {
		t.Fatal("cached large image projection was not recognized as a standalone picture")
	}
	if len(e.p.ImageInlines()) != len(ins) || !e.p.IsIdentityMask() {
		t.Fatalf("source initialization did not retain the precomputed image tokens and source mask: tokens=%d identity=%v", len(e.p.ImageInlines()), e.p.IsIdentityMask())
	}
}

func TestLargeDataImageOnlySourceRequiresAnExactASCIIImageDocument(t *testing.T) {
	payload := strings.Repeat("A", syntax.LargeDataImageThreshold+4)
	for _, tc := range []struct {
		name string
		src  string
		want bool
	}{
		{"plain image", "![image](data:image/png;base64," + payload + ")\n", true},
		{"trailing prose", "![image](data:image/png;base64," + payload + ")\n中文", false},
		{"unicode alt", "![图片](data:image/png;base64," + payload + ")\n", false},
		{"payload whitespace", "![image](data:image/png;base64," + payload[:len(payload)/2] + " " + payload[len(payload)/2:] + ")\n", false},
		{"payload newline", "![image](data:image/png;base64," + payload[:len(payload)/2] + "\n" + payload[len(payload)/2:] + ")\n", false},
		{"alt newline", "![image\nalt](data:image/png;base64," + payload + ")\n", false},
		{"header newline", "![image](data:image/png;\nbase64," + payload + ")\n", false},
		{"alt comment", "![image%%hidden](data:image/png;base64," + payload + ")\n", false},
		{"header comment", "![image](data:image/png;%%hidden;base64," + payload + ")\n", false},
		{"payload comment", "![image](data:image/png;base64," + payload[:len(payload)/2] + "%%" + payload[len(payload)/2:] + ")\n", false},
		{"invalid base64", "![image](data:image/png;base64," + payload[:len(payload)-4] + "!!!!)\n", false},
		{"multiple lines", "![image](data:image/png;base64," + payload + ")\n\nnext", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, got := syntax.LargeDataImageOnlySource(tc.src)
			if got != tc.want {
				t.Fatalf("largeDataImageOnlySource() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLargeDataImageInlineFastPathFallsBackForOtherSyntax(t *testing.T) {
	for _, src := range []string{
		"![**bold**](data:image/png;base64," + strings.Repeat("A", syntax.LargeDataImageThreshold+1) + ")",
		"![image](data:image/png;base64," + strings.Repeat("A", syntax.LargeDataImageThreshold+1) + ") trailing",
		"![image](data:image/png," + strings.Repeat("A", syntax.LargeDataImageThreshold+1) + ")",
		"![image](data:image/png;base64," + strings.Repeat("A", syntax.LargeDataImageThreshold+1) + "(nested))",
		"![image](data:image/png;base64," + strings.Repeat("A", syntax.LargeDataImageThreshold/2) + " " + strings.Repeat("A", syntax.LargeDataImageThreshold/2+1) + ")",
		"![image](data:image/png;base64," + strings.Repeat("A", syntax.LargeDataImageThreshold/2) + "\\" + strings.Repeat("A", syntax.LargeDataImageThreshold/2+1) + ")",
	} {
		e := New(src, Options{})
		if _, ok := syntax.LargeDataImageInlines(src, e.leaves[0].start, e.leaves[0].end); ok {
			t.Fatalf("fast path accepted unsupported syntax with %d source bytes", len(src))
		}
	}
}

func TestLargeDataImageDestinationThreshold(t *testing.T) {
	payload := strings.Repeat("A", syntax.LargeDataImageThreshold+1)
	for _, tc := range []struct {
		name string
		dest string
		want bool
	}{
		{"large-base64", "data:image/png;base64," + payload, true},
		{"case-insensitive-header", "DATA:IMAGE/PNG;BASE64," + payload, true},
		{"small-base64", "data:image/png;base64,short", false},
		{"non-image-data", "data:text/plain;base64," + payload, false},
		{"non-base64-image", "data:image/svg+xml," + payload, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := syntax.IsLargeDataImageDestination(tc.dest); got != tc.want {
				t.Fatalf("IsLargeDataImageDestination() = %t, want %t", got, tc.want)
			}
		})
	}
}

func BenchmarkStressLargeDataImageInlineScan(b *testing.B) {
	_, src := stressBase64MarkdownFixture(b, 32<<20)
	e := New(src, Options{})
	leaf := e.leaves[0]
	b.ReportAllocs()
	b.SetBytes(int64(len(src)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		inlines, ok := syntax.LargeDataImageInlines(src, leaf.start, leaf.end)
		if !ok || len(inlines) == 0 {
			b.Fatal("large data image fast path rejected the stress fixture")
		}
	}
}

func BenchmarkStressLargeDataImageBase64Validation(b *testing.B) {
	_, src := stressBase64MarkdownFixture(b, 32<<20)
	comma := strings.IndexByte(src, ',')
	close := strings.IndexByte(src[comma+1:], ')') + comma + 1
	payload := src[comma+1 : close]
	b.ReportAllocs()
	b.SetBytes(int64(len(payload)))
	b.ReportMetric(float64(base64.StdEncoding.DecodedLen(len(payload))), "validation-scratch-B")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		decoded, err := base64.StdEncoding.Strict().DecodeString(payload)
		if err != nil || len(decoded) == 0 {
			b.Fatalf("Base64 validation failed: decoded=%d err=%v", len(decoded), err)
		}
	}
}

func BenchmarkStressLargeDataImageBase64StreamValidation(b *testing.B) {
	_, src := stressBase64MarkdownFixture(b, 32<<20)
	comma := strings.IndexByte(src, ',')
	close := strings.IndexByte(src[comma+1:], ')') + comma + 1
	payload := src[comma+1 : close]
	b.ReportAllocs()
	b.SetBytes(int64(len(payload)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		decoder := base64.NewDecoder(base64.StdEncoding.Strict(), strings.NewReader(payload))
		if n, err := io.Copy(io.Discard, decoder); err != nil || n == 0 {
			b.Fatalf("stream Base64 validation failed: decoded=%d err=%v", n, err)
		}
	}
}

func BenchmarkStressLargeDataImageOnlySource(b *testing.B) {
	payloadBytes := 32 << 20
	if raw := os.Getenv("TARN_STRESS_BASE64_BYTES"); raw != "" {
		var err error
		payloadBytes, err = strconv.Atoi(raw)
		if err != nil || payloadBytes <= 0 {
			b.Fatalf("TARN_STRESS_BASE64_BYTES must be a positive byte count, got %q", raw)
		}
	}
	_, src := stressBase64MarkdownFixture(b, payloadBytes)
	b.SetBytes(int64(len(src)))
	for _, tc := range []struct {
		name string
		fn   func(string) ([]syntax.IncrementalInline, bool)
	}{
		{name: "current", fn: syntax.LargeDataImageOnlySource},
		{name: "whole-source-newline-prefilter", fn: largeDataImageOnlySourceWithNewlinePrefilter},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, ok := tc.fn(src); !ok {
					b.Fatal("image source was not recognized")
				}
			}
		})
	}
}

// largeDataImageOnlySourceWithNewlinePrefilter is the former full-source
// line check, kept as an A/B reference for the single-line fast path.
func largeDataImageOnlySourceWithNewlinePrefilter(src string) ([]syntax.IncrementalInline, bool) {
	if len(src) <= syntax.LargeDataImageThreshold || !strings.HasPrefix(src, "![") {
		return nil, false
	}
	end := len(src)
	if end > 0 && src[end-1] == '\n' {
		end--
		if end > 0 && src[end-1] == '\r' {
			end--
		}
	}
	if end <= 0 || strings.IndexByte(src[:end], '\r') >= 0 || strings.IndexByte(src[:end], '\n') >= 0 {
		return nil, false
	}
	inlines, ok := syntax.LargeDataImageOnlySource(src)
	if !ok || len(inlines) == 0 || inlines[0].Start != 0 || inlines[0].End != end {
		return nil, false
	}
	for _, inline := range inlines[1:] {
		if inline.Kind != syntax.IncrementalText {
			continue
		}
		for i := 0; i < len(inline.Text); i++ {
			if inline.Text[i] >= 0x80 {
				return nil, false
			}
		}
	}
	return inlines, true
}

func TestInlineMathPreview(t *testing.T) {
	h := newHarness(t, "公式 $x^2$ 后文。")
	h.caretAt(len("公式 $x"))
	h.frame()
	_, _, tex, ok := h.e.activeInlineMath()
	if !ok || tex != "x^2" {
		t.Fatalf("active formula = %q, %v", tex, ok)
	}
	docH, caret, scroll := h.e.docH, h.e.Caret(), h.e.scroll.Y()
	h.shot("inline-math-preview")
	if h.e.docH != docH || h.e.Caret() != caret || h.e.scroll.Y() != scroll {
		t.Fatal("preview changed editor geometry or caret")
	}
	h.typ("+1")
	_, _, tex, ok = h.e.activeInlineMath()
	if !ok || tex != "x+1^2" {
		t.Fatalf("updated formula = %q, %v", tex, ok)
	}
	h.shot("inline-math-preview-updated")
	h.key(0, ui.KeyEscape)
	if !h.e.inlineMath.PreviewHidden() {
		t.Fatal("Escape did not hide preview")
	}
	h.shot("inline-math-preview-hidden")
	h.e.setCaret(0, false)
	h.frame()
	h.e.setCaret(len("公式 $x"), false)
	h.frame()
	if _, _, _, ok := h.e.activeInlineMath(); !ok || h.e.inlineMath.PreviewHidden() {
		t.Fatal("preview did not recover after reentry")
	}
	h.e.imeClient.SetMarkedText(nil, "a", ui.TextInputRange{Start: 1, End: 1})
	h.shot("inline-math-preview-ime")
}

func TestInlineMathPreviewStaysVisibleWhenCaretScrollsPastFormulaStart(t *testing.T) {
	tex := strings.Repeat(`\unsupported `, 120)
	src := "A long formula: $" + tex + "$"
	h := &harness{t: t, e: New(src, Options{FontSize: 16})}
	var viewport ui.Rect
	h.tt = h.tester(func() {
		viewport = h.e.scrollHandle.Bounds()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { h.e.View().Style(s.Grow(1)) })
	}, 500, 180)
	h.frame()
	h.focus()
	h.caretAt(len(src) - 2)
	start := strings.IndexByte(src, '$')
	h.e.inlineMath.Begin(start, len(src))
	h.frame()

	startRect, startOK := h.e.caretRect(start)
	caretRect, caretOK := h.e.caretRect(h.e.Caret())
	if !startOK || !caretOK {
		t.Fatalf("missing formula/caret geometry: start=%v caret=%v", startOK, caretOK)
	}
	startRect.Y += viewport.Y - h.e.scroll.Y()
	caretRect.Y += viewport.Y - h.e.scroll.Y()
	if startRect.Y+startRect.H > viewport.Y {
		t.Fatalf("fixture did not scroll the formula start out of view: start=%+v viewport=%+v scroll=%v", startRect, viewport, h.e.scroll.Y())
	}
	if caretRect.Y+caretRect.H <= viewport.Y || caretRect.Y >= viewport.Y+viewport.H {
		t.Fatalf("caret is not visible in the viewport: caret=%+v viewport=%+v scroll=%v", caretRect, viewport, h.e.scroll.Y())
	}
	frame, ok := h.e.InlineMathPreview()
	if !ok || frame.Anchor != (media.Viewport{X: caretRect.X, Y: caretRect.Y, W: caretRect.W, H: caretRect.H}) {
		t.Fatalf("preview did not follow the visible caret after the formula start scrolled away: frame=%+v caret=%+v ok=%v", frame, caretRect, ok)
	}
	h.shot("inline-math-preview-after-source-start-scrolls-away")
}

func TestMathPreviewOffsetViewport(t *testing.T) {
	h := &harness{t: t, e: New("公式 $x^2$ 后文。", Options{FontSize: 16})}
	var bounds ui.Rect
	h.tt = h.tester(func() {
		bounds = h.e.scrollHandle.Bounds()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Box().Style(s.Height(56))
			ui.Row().Style(s.Grow(1)).Children(func() {
				ui.Box().Style(s.Width(260))
				h.e.View().Style(s.Grow(1))
			})
		})
	}, 1000, 700)
	h.frame()
	h.focus()
	h.caretAt(len("公式 $x"))
	h.frame()
	if bounds.X < 260 || bounds.Y < 56 {
		t.Fatalf("missing viewport offset: %+v", bounds)
	}
	frame, ok := h.e.InlineMathPreview()
	if !ok || frame.Viewport.X != bounds.X || frame.Viewport.Y != bounds.Y || frame.Anchor.X < bounds.X || frame.Anchor.Y < bounds.Y {
		t.Fatalf("incorrect offset preview snapshot: %+v", frame)
	}
	h.shot("inline-math-preview-offset")
}

func requireMathCodeStyle(t *testing.T, h *harness, start, end int) {
	t.Helper()
	l := h.e.leafAt(start)
	covered := start
	displayStart, displayEnd := -1, 0
	for _, p := range l.view.disp.pieces {
		a, z := p.s0+l.lineStart, p.s1+l.lineStart
		if z <= start || a >= end {
			continue
		}
		if p.kind != pText || testSpanString != h.e.lk.mono || testSpanColor.A != 0 {
			t.Fatalf("math source %d..%d lost code style: %+v", a, z, p)
		}
		if a != covered {
			t.Fatalf("math source byte mapping has a gap or overlap at %d, next piece starts at %d", covered, a)
		}
		if got, want := p.text, h.e.Source()[a:z]; got != want {
			t.Fatalf("math source piece changed source bytes at %d..%d: got %q want %q", a, z, got, want)
		}
		if testSpanColor != h.e.lk.codeText {
			matched := false
			for kind := editor.TokenKeyword; kind <= editor.TokenInvalid; kind++ {
				if testSpanColor == h.e.lk.code.TokenColor(kind) {
					matched = true
					break
				}
			}
			if !matched {
				t.Fatalf("math source has an unrecognized syntax color at %d..%d: %+v", a, z, testSpanColor)
			}
		}
		if displayStart < 0 {
			displayStart = p.d0
		} else {
			displayStart = min(displayStart, p.d0)
		}
		displayEnd = max(displayEnd, p.d1)
		covered = max(covered, z)
	}
	if covered < end {
		t.Fatalf("source styled through %d, want %d", covered, end)
	}
	boxFound := false
	for _, box := range l.view.disp.codeBoxes {
		if box.range_.Start <= displayStart && box.range_.End >= displayEnd {
			boxFound = true
			for _, r := range l.view.layout.SelectionRects(box.range_) {
				padX := h.e.lk.size * 0.2
				x := int(l.x + l.view.tx + r.X - padX + 1)
				y := int(l.y + l.view.ty + r.Y + r.H/2)
				if pixel := h.tt.Image().RGBAAt(x, y); !sameRGB(pixel, h.e.lk.codeBg) {
					t.Fatalf("math source shared background missing at %d,%d: pixel=%v want=%v", x, y, pixel, h.e.lk.codeBg)
				}
			}
		}
	}
	if !boxFound {
		t.Fatalf("math source %d..%d has no shared code background box", start, end)
	}
}

func TestInlineMathSessionSourceStyle(t *testing.T) {
	for _, edit := range []string{"valid", "invalid TeX", "missing closer"} {
		t.Run(edit, func(t *testing.T) {
			h := newHarness(t, "**bold** $xyz$ [link](url)")
			start := len("**bold** $")
			h.caretAt(start + 1)
			switch edit {
			case "invalid TeX":
				h.typ(`\invalid{`)
			case "missing closer":
				h.caretAt(len("**bold** $xyz$"))
				h.key(0, ui.KeyBackspace)
			}
			h.frame()
			_, end, _, ok := h.e.activeInlineMath()
			if !ok {
				t.Fatal("no active session")
			}
			if edit != "missing closer" {
				end--
			}
			requireMathCodeStyle(t, h, start, end)
			h.shot("inline-math-source-" + strings.ReplaceAll(edit, " ", "-"))
			text := h.e.leaves[0].view.disp.text
			if strings.Contains(text, "**") || strings.Contains(text, "(url)") {
				t.Fatalf("surrounding projection lost: %q", text)
			}
		})
	}
}

func TestInlineMathSessionSpeculativeView(t *testing.T) {
	h := newHarness(t, "before $x^2$ after\n\nnext")
	h.caretAt(len("before $x"))
	l := h.e.leaves[0]
	// Navigation asks how the leaf would look with a caret elsewhere.
	v := h.e.viewWith(l, l.w, false, 0, -1)
	if strings.Contains(v.disp.text, "$x") {
		t.Fatalf("collapsed view cached expanded session: %q", v.disp.text)
	}
	// A hypothetical caret in a different formula must not change the session.
	h = newHarness(t, "a $x$ b $y$ c")
	h.caretAt(3)
	start, end, _, _ := h.e.activeInlineMath()
	l = h.e.leaves[0]
	h.e.viewWith(l, l.w, false, 0, 9)
	activeRange, _ := h.e.inlineMath.Range()
	if activeRange.Start != start || activeRange.End != end {
		t.Fatal("speculative view changed active session")
	}
}

func TestInlineMathSessionLeavingCollapses(t *testing.T) {
	for _, method := range []string{"left", "right", "down", "mouse"} {
		t.Run(method, func(t *testing.T) {
			const src = "before $x^2$ after\n\nnext"
			h := newHarness(t, src)
			h.caretAt(len("before $x"))
			// Prime the same speculative view used by navigation, then leave.
			l := h.e.leaves[0]
			h.e.viewWith(l, l.w, false, 0, -1)
			switch method {
			case "left":
				for i := 0; i < 4; i++ {
					h.key(0, ui.KeyLeft)
				}
			case "right":
				for i := 0; i < 4; i++ {
					h.key(0, ui.KeyRight)
				}
			case "down":
				h.key(0, ui.KeyDown)
			case "mouse":
				next := h.e.leaves[len(h.e.leaves)-1]
				h.tt.ClickAt(ui.Point{X: next.x + 2, Y: next.y + next.h/2 - h.e.scroll.Y()})
				h.frame()
			}
			if h.e.Caret() >= 7 && h.e.Caret() <= 12 {
				t.Fatalf("caret did not leave math: %d", h.e.Caret())
			}
			if strings.Contains(h.e.leaves[0].view.disp.text, "$x") {
				t.Fatalf("formula stayed expanded: %q", h.e.leaves[0].view.disp.text)
			}
			if _, _, _, ok := h.e.activeInlineMath(); ok {
				t.Fatal("session still active")
			}
			rendered := false
			for _, p := range h.e.leaves[0].view.disp.pieces {
				if p.kind == pAtom && p.obj != nil && p.s0 == 7 && p.s1 == 12 {
					rendered = true
				}
			}
			if !rendered {
				t.Fatal("formula did not return to a rendered object")
			}
			h.shot("inline-math-collapsed-" + method)
			h.want(src)
		})
	}
}

func TestInlineMathSessionSelectionLeaving(t *testing.T) {
	for _, method := range []string{"anchor only", "keyboard", "mouse"} {
		t.Run(method, func(t *testing.T) {
			h := newHarness(t, "before $x^2$ after")
			h.caretAt(len(h.e.Source()))
			if strings.Contains(h.e.leaves[0].view.disp.text, "$x") {
				t.Fatal("formula starts expanded")
			}
			// Only the anchor changes; caret and reveal offset remain unchanged.
			h.e.setSessionAnchor(7)
			h.frame()
			if !strings.Contains(h.e.leaves[0].view.disp.text, "$x") {
				t.Fatal("selection did not expand formula")
			}
			switch method {
			case "anchor only":
				h.e.setSessionAnchor(h.e.Caret())
				h.frame()
			case "keyboard":
				h.key(0, ui.KeyRight)
			case "mouse":
				r, ok := h.e.caretRect(len(h.e.Source()))
				if !ok {
					t.Fatal("no caret rect")
				}
				h.tt.ClickAt(ui.Point{X: r.X, Y: r.Y + r.H/2 - h.e.scroll.Y()})
				h.frame()
			}
			if h.e.Session.Selection().Anchor != h.e.Caret() {
				t.Fatal("selection did not clear")
			}
			if strings.Contains(h.e.leaves[0].view.disp.text, "$x") {
				t.Fatalf("selection left formula expanded: %q", h.e.leaves[0].view.disp.text)
			}
		})
	}
}

func TestInlineMathSessionFocusLoss(t *testing.T) {
	// TODO(mygo 1.0): ui.Element is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
	var other ui.Element
	h := &harness{t: t, e: New("before $x^2$ after", Options{FontSize: 16})}
	h.tt = h.tester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			h.e.View().Style(s.Grow(1))
			// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
			ui.Box().Style(s.Height(40)).Focusable().Ref(&other)
		})
	}, 1000, 700)
	h.frame()
	h.focus()
	h.caretAt(len("before $x"))
	requireMathCodeStyle(t, h, 8, 11)
	other.Focus()
	h.frame()
	h.frame()
	if h.e.focused || h.e.inlineMath.Active() {
		t.Fatal("focus loss retained math session")
	}
	if strings.Contains(h.e.leaves[0].view.disp.text, "$x") {
		t.Fatal("focus loss did not collapse formula")
	}
	h.focus()
	requireMathCodeStyle(t, h, 8, 11)
}

func TestInlineMathSessionSwitchFormula(t *testing.T) {
	h := newHarness(t, "a $x$ b $y$ c")
	h.caretAt(3)
	h.e.inlineMath.SetPreviewHidden(true)
	// Mouse and selection operations may assign the caret directly.
	h.e.setSessionSelection(9, 9)
	h.frame()
	start, end, tex, ok := h.e.activeInlineMath()
	if !ok || start != 8 || end != 11 || tex != "y" || h.e.inlineMath.PreviewHidden() {
		t.Fatalf("switched session=%d..%d %q ok=%v hidden=%v", start, end, tex, ok, h.e.inlineMath.PreviewHidden())
	}
	requireMathCodeStyle(t, h, 9, 10)
	h.typ("+1")
	requireMathCodeStyle(t, h, 9, 12)
}

func TestInlineMathSessionEditedDelimitersStayStyled(t *testing.T) {
	for _, edit := range []string{"missing opener", "escaped closer"} {
		t.Run(edit, func(t *testing.T) {
			h := newHarness(t, "before $xyz$ after")
			h.caretAt(9)
			switch edit {
			case "missing opener":
				h.caretAt(8)
				h.key(0, ui.KeyBackspace)
			case "escaped closer":
				h.caretAt(11)
				h.typ(`\`)
			}
			start, end, tex, ok := h.e.activeInlineMath()
			if !ok {
				t.Fatal("edited delimiter lost session")
			}
			content := inlineblock.MathContentBounds(h.e.Source()[start:end])
			requireMathCodeStyle(t, h, start+content.Start, start+content.End)
			if edit == "escaped closer" && tex != `xyz\$` {
				t.Fatalf("escaped closer omitted: %q", tex)
			}
			h.shot("inline-math-source-" + strings.ReplaceAll(edit, " ", "-"))
		})
	}
}

func TestMissingImageMessageUsesLocalizedSourceLabel(t *testing.T) {
	for _, tc := range []struct {
		source string
		want   string
	}{
		{"", testText.DocumentMissingImage()},
		{"  data:image/png;base64,abc  ", testText.DocumentMissingImage()},
		{"folder\\image.png", testText.DocumentMissingImageNamed("folder/image.png")},
		{" folder/image.png ", testText.DocumentMissingImageNamed("folder/image.png")},
	} {
		if got := missingImageMessage(tc.source); got != tc.want {
			t.Errorf("missingImageMessage(%q) = %q, want %q", tc.source, got, tc.want)
		}
	}
}

func TestMissingImageFallbackIsFullWidthAndClickable(t *testing.T) {
	dir := t.TempDir()
	const src = "前 ![内联示例](inline-missing.png) 后。\n\n![独占一段的图片](block-missing.png)\n\n<img src=\"html-missing.png\" alt=\"HTML 图片\">"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir = dir
	var previewed string
	opts.OnImagePreview = func(path string) { previewed = path }
	h.e.SetOptions(opts)
	h.caretAt(len(src))
	h.frame()

	bySource := map[string]imageHit{}
	for _, hit := range h.e.imageHits {
		if hit.obj == nil || hit.obj.bmp != nil {
			continue
		}
		bySource[hit.obj.imageDest] = hit
		if hit.leaf != nil && math.Abs(float64(hit.box.W-hit.leaf.w)) > 1.5 {
			t.Errorf("missing image %q occupies width %.1f, want paragraph width %.1f", hit.obj.imageDest, hit.box.W, hit.leaf.w)
		}
	}
	for _, source := range []string{"inline-missing.png", "block-missing.png", "html-missing.png"} {
		if _, ok := bySource[source]; !ok {
			t.Errorf("missing-image object for %q not rendered; got %v", source, imageSources(bySource))
		}
	}
	inline, ok := bySource["inline-missing.png"]
	if !ok {
		t.Fatal("inline missing image has no hit region")
	}
	// A click in the body of the fallback, away from its floating controls,
	// opens the same image preview as the explicit preview control.
	h.e.input(ui.InputEvent{
		Kind: ui.InputPointerDown, Button: 0,
		X: inline.box.X + inline.box.W/2,
		Y: inline.box.Y + inline.box.H/2,
	})
	if previewed != inline.obj.imagePath {
		t.Fatalf("fallback click opened %q, want %q", previewed, inline.obj.imagePath)
	}
	if dir := os.Getenv("MDEDIT_SHOTS"); dir != "" {
		h.tt.MoveTo(ui.Point{X: 0, Y: 0})
		h.frame()
		h.shot("missing-images-editor")
	}
}

func imageSources(hits map[string]imageHit) []string {
	var out []string
	for source := range hits {
		out = append(out, source)
	}
	return out
}

func virtualImageHarness(t *testing.T) (*harness, int, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "tall.png")
	bmp := image.NewRGBA(image.Rect(0, 0, 120, 1000))
	for y := 0; y < 1000; y++ {
		for x := 0; x < 120; x++ {
			bmp.Set(x, y, color.RGBA{R: uint8(y % 255), G: 110, B: 180, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, bmp); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	src := "before\n\n![](tall.png)\n\nafter"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir = dir
	opts.VimBlockWalk = VimWalkLines
	h.e.SetOptions(opts)
	h.e.SetKeymap("vim")
	h.frame()
	// Image assets decode on bounded background workers. Keep advancing the
	// harness until the real image has replaced its placeholder so geometry
	// assertions do not depend on scheduler timing.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		l := h.e.leafAt(strings.Index(src, "![]"))
		loaded := false
		if l != nil && l.view != nil {
			for _, piece := range l.view.disp.pieces {
				if piece.obj != nil && piece.obj.asset != nil {
					loaded = piece.obj.asset.Loaded()
					break
				}
			}
		}
		if loaded {
			h.frame()
			break
		}
		time.Sleep(time.Millisecond)
		h.frame()
	}
	return h, strings.Index(src, "![]"), src
}

func moveVimToImage(t *testing.T, h *harness, imageAt int) {
	t.Helper()
	h.caretAt(0)
	for i := 0; i < 8 && h.e.Caret() < imageAt; i++ {
		sendVim(h, "j")
	}
	state, active := h.e.vimImageRowState()
	if !active || state.LineStart != imageAt {
		t.Fatalf("Vim did not enter the tall image: caret=%d virtual=%+v active=%v leaves=%+v", h.e.Caret(), state, active, h.e.leaves)
	}
}

func TestVimVirtualImageRowsTrackRenderedHeightWithoutChangingSourcePosition(t *testing.T) {
	h, imageAt, _ := virtualImageHarness(t)
	moveVimToImage(t, h, imageAt)
	initialState, _ := h.e.vimImageRowState()
	initial := initialState.Row
	start, ok := h.e.caretRect(h.e.Caret())
	if !ok {
		t.Fatal("virtual image caret has no geometry")
	}
	h.shot("vim-virtual-image-row-top")
	sourceCaret := h.e.Caret()
	sendVim(h, "j")
	second, ok := h.e.caretRect(h.e.Caret())
	state, active := h.e.vimImageRowState()
	if !ok || h.e.Caret() != sourceCaret || !active || state.Row != initial+1 {
		t.Fatalf("j changed the source position or failed to advance virtual row: caret=%d row=%+v active=%v", h.e.Caret(), state, active)
	}
	lineHeight := h.e.lk.size * h.e.lk.lh
	// Row 0 is the block's Markdown line, where the caret is the text's own
	// and sits inside its line box; row 1 is a virtual row band. The step is
	// one line less that inset, and no more than a line.
	if delta := second.Y - start.Y; delta > lineHeight+1 || delta < lineHeight-6 {
		t.Fatalf("virtual row caret moved by %.1f, want about one visual line (%.1f): before=%+v after=%+v", delta, lineHeight, start, second)
	}
	h.shot("vim-virtual-image-row-next")
	sendVim(h, "k")
	back, _ := h.e.caretRect(h.e.Caret())
	state, active = h.e.vimImageRowState()
	if h.e.Caret() != sourceCaret || !active || state.Row != initial || back.Y != start.Y {
		t.Fatalf("k did not return to the previous virtual row: caret=%d row=%+v active=%v rect=%+v want=%+v", h.e.Caret(), state, active, back, start)
	}
	box, rows, ok := h.e.vimImageGeometry(h.e.leafAt(imageAt))
	if !ok || rows < 10 {
		t.Fatalf("tall image geometry = %+v / %d rows / %v", box, rows, ok)
	}
	state, _ = h.e.vimImageRowState()
	for i := state.Row + 1; i < rows; i++ {
		sendVim(h, "j")
	}
	state, active = h.e.vimImageRowState()
	if !active || state.Row != rows-1 {
		t.Fatalf("j stopped before the image's last virtual row: %+v active=%v, rows=%d", state, active, rows)
	}
	h.shot("vim-virtual-image-row-bottom")
	last, _ := h.e.caretRect(h.e.Caret())
	if last.Y < box.Y+box.H-lineHeight-1 {
		t.Fatalf("last virtual caret row is not near the image bottom: box=%+v caret=%+v", box, last)
	}
	if h.e.scroll.Y() <= 0 {
		t.Fatalf("moving through the tall image did not scroll the viewport with its virtual caret: scrollY=%v last=%+v", h.e.scroll.Y(), last)
	}
	sendVim(h, "j")
	state, active = h.e.vimImageRowState()
	if active || h.e.Caret() <= imageAt {
		t.Fatalf("j did not leave the image at its lower edge: caret=%d virtual=%+v active=%v", h.e.Caret(), state, active)
	}
	sendVim(h, "k")
	state, active = h.e.vimImageRowState()
	if !active || state.Row != rows-1 {
		t.Fatalf("k entering from below did not land on the image's last row: %+v active=%v, rows=%d", state, active, rows)
	}
}

func TestVimVirtualImageRowsAreTheDefaultBlockWalk(t *testing.T) {
	h, imageAt, _ := virtualImageHarness(t)
	if got := h.e.Options().VimBlockWalk; got != VimWalkLines {
		t.Fatalf("default block walk = %v, want virtual lines", got)
	}
	moveVimToImage(t, h, imageAt)
	if _, active := h.e.vimImageRowState(); !active {
		t.Fatal("the default walk did not enter the image's virtual rows")
	}
}

func TestVimVirtualImageLineOperationsKeepTheWholeImageRow(t *testing.T) {
	t.Run("dd", func(t *testing.T) {
		h, imageAt, src := virtualImageHarness(t)
		moveVimToImage(t, h, imageAt)
		sendVim(h, "jdd")
		want := "before\n\n\nafter"
		if got := h.e.Source(); got != want {
			t.Fatalf("dd on a virtual image row produced %q, want %q (source was %q)", got, want, src)
		}
		if !h.e.Undo() || h.e.Source() != src {
			t.Fatalf("undo did not restore the complete image row: %q", h.e.Source())
		}
	})
	t.Run("visual yank", func(t *testing.T) {
		h, imageAt, src := virtualImageHarness(t)
		moveVimToImage(t, h, imageAt)
		sendVim(h, "vj")
		if state, active := h.e.vimImageRowState(); !active || state.Row != 1 {
			t.Fatalf("visual selection lost the virtual image caret: %+v active=%v", state, active)
		}
		visible := false
		for _, hit := range h.e.imageHits {
			visible = visible || hit.leaf != nil && hit.leaf.lineStart == imageAt
		}
		if !visible {
			l := h.e.leafAt(imageAt)
			t.Fatalf("visual selection hid its image: leaf=%+v view=%+v", l, l.view)
		}
		h.shot("vim-virtual-image-visual-selection")
		if got, want := h.e.SelectedText(), "![](tall.png)\n"; got != want {
			t.Fatalf("visual selection across virtual image rows = %q, want image source row %q (source %q)", got, want, src)
		}
		sendVim(h, "y")
		if !h.e.vimController().View().RegisterLine || h.e.vimController().View().Register != "![](tall.png)\n" {
			t.Fatalf("yank register did not preserve the whole image row: line=%v register=%q", h.e.vimController().View().RegisterLine, h.e.vimController().View().Register)
		}
	})
	t.Run("x deletes the mapped image row", func(t *testing.T) {
		h, imageAt, _ := virtualImageHarness(t)
		moveVimToImage(t, h, imageAt)
		sendVim(h, "jx")
		if strings.Contains(h.e.Source(), "tall.png") || !h.e.vimController().View().RegisterLine || h.e.vimController().View().Register != "![](tall.png)\n" {
			t.Fatalf("x did not operate on the image source row: source=%q register=%q line=%v", h.e.Source(), h.e.vimController().View().Register, h.e.vimController().View().RegisterLine)
		}
	})
	t.Run("cc changes the mapped image row as one line", func(t *testing.T) {
		h, imageAt, _ := virtualImageHarness(t)
		moveVimToImage(t, h, imageAt)
		sendVim(h, "jcc")
		if strings.Contains(h.e.Source(), "tall.png") || h.e.vimController().Mode() != "Insert" {
			t.Fatalf("cc did not change the entire image source row: mode=%q source=%q", h.e.vimController().Mode(), h.e.Source())
		}
		sendVim(h, "replacement")
		sendVim(h, "Escape")
		if strings.Contains(h.e.Source(), "tall.png") || !strings.Contains(h.e.Source(), "replacement") {
			t.Fatalf("cc replacement did not stay within the mapped image row: %q", h.e.Source())
		}
	})
	t.Run("V selects the mapped image row", func(t *testing.T) {
		h, imageAt, _ := virtualImageHarness(t)
		moveVimToImage(t, h, imageAt)
		sendVim(h, "jV")
		if got, want := h.e.SelectedText(), "![](tall.png)\n"; got != want {
			t.Fatalf("V on a virtual image row selected %q, want %q", got, want)
		}
	})
	t.Run("yy and P use the mapped image row", func(t *testing.T) {
		h, imageAt, _ := virtualImageHarness(t)
		moveVimToImage(t, h, imageAt)
		sendVim(h, "jyyP")
		if got := strings.Count(h.e.Source(), "![](tall.png)"); got != 2 {
			t.Fatalf("line yank and put did not duplicate one image row: %q", h.e.Source())
		}
		if !h.e.vimController().View().RegisterLine || h.e.vimController().View().Register != "![](tall.png)\n" {
			t.Fatalf("yy did not capture the whole image row: register=%q line=%v", h.e.vimController().View().Register, h.e.vimController().View().RegisterLine)
		}
	})
	t.Run("o and O", func(t *testing.T) {
		for _, key := range []string{"o", "O"} {
			t.Run(key, func(t *testing.T) {
				h, imageAt, src := virtualImageHarness(t)
				moveVimToImage(t, h, imageAt)
				sendVim(h, key+"x")
				got := h.e.Source()
				if !strings.Contains(got, "![](tall.png)") || !strings.Contains(got, "x") || got == src {
					t.Fatalf("%s on a virtual image row did not open an adjacent editable line: %q", key, got)
				}
			})
		}
	})
}
