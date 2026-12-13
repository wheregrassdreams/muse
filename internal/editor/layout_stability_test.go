package editor

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	media "github.com/wheregrassdreams/tarn/internal/editor/blocks/media"
	"github.com/wheregrassdreams/tarn/markdown/images"
)

// A stable page is one the reader can trust: scrolling does not rewrite the
// document, a block stays under the same pixel while nothing is touched, an
// edit moves the view by the line it added and no more, and coming back to a
// place shows the same text there. These tests state those four promises, and
// the fifth one a page needs to keep them: a picture's box comes from its
// metadata, so a bitmap arriving late cannot move the text below it either.

// layoutStabilitySource is a short note: enough paragraphs to scroll, and a
// fenced code block whose measured height is another block's estimate if a
// layout ever forgets it. It stays exact rather than virtual, so the whole
// document has one geometry to compare against.
func layoutStabilitySource() string {
	var b strings.Builder
	for i := 0; i < 8; i++ {
		fmt.Fprintf(&b, "Paragraph %d explains why a page that keeps its height is easier to read, in a sentence long enough to wrap at the page's column.\n\n", i+1)
	}
	b.WriteString("```go\nfunc main() {\n\tfmt.Println(\"a fence is a block of its own\")\n}\n```\n\n")
	for i := 0; i < 4; i++ {
		fmt.Fprintf(&b, "Paragraph %d closes the note, after the fence, where a height that changed while scrolling would be felt as a jump.\n\n", i+9)
	}
	return b.String()
}

// layoutStabilityLongSource is a note large enough for the viewport layout:
// the editor then shapes only the band around the view, and the tests below
// scroll through it the way a reader does.
func layoutStabilityLongSource(paragraphs int) string {
	var b strings.Builder
	for i := 0; i < paragraphs; i++ {
		fmt.Fprintf(&b, "Paragraph %04d: a long note is read a screen at a time, so the block under the reader has to keep its place while the page scrolls, and the text that was there has to be there again on the way back.\n\n", i)
	}
	return b.String()
}

// viewportTopLeaf returns the leaf the viewport's top edge falls in, the block
// the scroll anchor follows. A leaf that ends exactly at the top is above the
// view, as the anchor counts it.
func viewportTopLeaf(e *Editor) *leaf {
	for _, l := range e.visibleLeaves {
		if l.y+l.h <= e.scroll.Y() {
			continue
		}
		return l
	}
	return nil
}

// layoutStabilityPicture returns the image object a view draws, whether the
// picture is inline or a block of its own.
func layoutStabilityPicture(v *leafView) *object {
	if v == nil {
		return nil
	}
	if v.block != nil && v.block.imagePath != "" {
		return v.block
	}
	for _, p := range v.disp.pieces {
		if p.obj != nil && p.obj.imagePath != "" {
			return p.obj
		}
	}
	return nil
}

// TestLayoutStabilityDocumentHeightIsScrollIndependent: the scroll bar's
// range belongs to the document, not to where the reader happens to be
// looking. A height that grows or shrinks as the view moves makes the thumb
// jump under the hand and turns a page into a moving target.
func TestLayoutStabilityDocumentHeightIsScrollIndependent(t *testing.T) {
	h := newHarness(t, layoutStabilitySource())
	h.frame()
	docH := h.e.docH
	if docH <= h.e.viewH {
		t.Fatalf("the fixture is not scrollable: document height %.1f, view %.1f", docH, h.e.viewH)
	}
	type heightAt struct {
		lineStart int
		h         float32
	}
	heights := make([]heightAt, 0, len(h.e.visibleLeaves))
	for _, l := range h.e.visibleLeaves {
		heights = append(heights, heightAt{lineStart: l.lineStart, h: l.h})
	}
	maxY := max(docH-h.e.viewH, 0)
	for _, y := range []float32{
		0, maxY * .1, maxY * .33, maxY * .5, maxY * .75, maxY,
		maxY * .6, maxY * .2, 0,
	} {
		h.e.scroll.ScrollTo(h.e.scroll.X(), y)
		h.frame()
		h.frame()
		if got := h.e.docH; got != docH {
			t.Fatalf("document height changed with the scroll position: %.3f at scroll %.1f, %.3f at rest", got, h.e.scroll.Y(), docH)
		}
		if len(h.e.visibleLeaves) != len(heights) {
			t.Fatalf("at scroll %.1f the document has %d leaves, want %d", h.e.scroll.Y(), len(h.e.visibleLeaves), len(heights))
		}
		for i, want := range heights {
			if got := h.e.visibleLeaves[i]; got.lineStart != want.lineStart || math.Abs(float64(got.h-want.h)) > 0.01 {
				t.Fatalf("at scroll %.1f leaf %d (line %d) is %.3f high, want line %d at %.3f", h.e.scroll.Y(), i, got.lineStart, got.h, want.lineStart, want.h)
			}
		}
	}
}

// TestLayoutStabilityViewportTopStaysPut: a page at rest is at rest. Frames
// alone — a caret blink, an animation elsewhere in the window — must not walk
// the text under the reader, or the page reads as drifting on its own.
func TestLayoutStabilityViewportTopStaysPut(t *testing.T) {
	h := newHarness(t, layoutStabilityLongSource(320))
	maxY := max(h.e.docH-h.e.viewH, 0)
	h.e.scroll.ScrollTo(h.e.scroll.X(), maxY*.4)
	h.frame()
	h.frame()
	l := viewportTopLeaf(h.e)
	if l == nil {
		t.Fatal("the viewport shows no leaf at rest")
	}
	lineStart, y, top := l.lineStart, l.y, l.y-h.e.scroll.Y()
	for i := 0; i < 6; i++ {
		h.frame()
		got := viewportTopLeaf(h.e)
		if got == nil {
			t.Fatalf("frame %d: the viewport shows no leaf", i)
		}
		if got.lineStart != lineStart {
			t.Fatalf("frame %d: the viewport's top leaf is line %d, was line %d", i, got.lineStart, lineStart)
		}
		if got.y != y {
			t.Fatalf("frame %d: line %d is at %.4f, was at %.4f", i, lineStart, got.y, y)
		}
		if d := (got.y - h.e.scroll.Y()) - top; math.Abs(float64(d)) > 0.01 {
			t.Fatalf("frame %d: line %d sits %.4f DIP from the viewport top, was %.4f", i, lineStart, got.y-h.e.scroll.Y(), top)
		}
	}
}

// TestLayoutStabilityOneLineInsertionMovesViewAtMostOneLine: Enter adds one
// line, so the page may give it one line of room. A jump of a screen or more
// loses the reader's place in the middle of a sentence, which is what makes
// writing in a long note feel unreliable.
//
// The note is large enough for the viewport layout, where the blocks away from
// the screen hold heights estimated from their text. An edit that makes the
// page forget those heights re-estimates every block below the screen, and the
// page moves by the difference between the estimate and the measured line.
func TestLayoutStabilityOneLineInsertionMovesViewAtMostOneLine(t *testing.T) {
	h := newHarness(t, layoutStabilityLongSource(320))
	last := len(h.e.leaves) - 1
	for last >= 0 && h.e.leaves[last].kind != kPara {
		last--
	}
	if last < 0 {
		t.Fatal("the fixture has no paragraph")
	}
	h.caretAt(h.e.leaves[last].end)
	h.frame()
	h.frame()
	before, docHBefore := h.e.scroll.Y(), h.e.docH
	h.e.enter(false)
	h.frame()
	h.frame()
	lineH := h.e.lk.size * h.e.lk.lh
	if lineH <= 0 {
		t.Fatalf("no line height: size %.2f, line height %.2f", h.e.lk.size, h.e.lk.lh)
	}
	if delta := math.Abs(float64(h.e.scroll.Y() - before)); delta > float64(lineH*2) {
		t.Fatalf("one inserted line moved the view %.1f DIP, more than two lines of %.1f (document height %.1f -> %.1f)", delta, lineH, docHBefore, h.e.docH)
	}
	r, ok := h.e.caretRectStatic(h.e.Caret())
	if !ok {
		t.Fatal("the caret has no box after the insertion")
	}
	if r.Y < h.e.scroll.Y()-0.5 || r.Y+r.H > h.e.scroll.Y()+h.e.viewH+0.5 {
		t.Fatalf("the caret at %.1f..%.1f is outside the view %.1f..%.1f after the insertion", r.Y, r.Y+r.H, h.e.scroll.Y(), h.e.scroll.Y()+h.e.viewH)
	}
}

// TestLayoutStabilityScrollAwayAndBack: reading is re-reading. The block that
// was under the top edge when the reader scrolled away is under the same
// edge when they come back, or a place in the note cannot be found again by
// returning to where it was.
func TestLayoutStabilityScrollAwayAndBack(t *testing.T) {
	h := newHarness(t, layoutStabilityLongSource(320))
	maxY := max(h.e.docH-h.e.viewH, 0)
	h.e.scroll.ScrollTo(h.e.scroll.X(), maxY*.35)
	h.frame()
	h.frame()
	l := viewportTopLeaf(h.e)
	if l == nil {
		t.Fatal("the viewport shows no leaf at rest")
	}
	lineStart, at, top := l.lineStart, h.e.scroll.Y(), l.y-h.e.scroll.Y()
	// Down past several blocks, a screen at a time, then back the same way.
	for _, y := range []float32{at + h.e.viewH*.75, at + h.e.viewH*1.5, at + h.e.viewH*2.25} {
		h.e.scroll.ScrollTo(h.e.scroll.X(), min(y, max(h.e.docH-h.e.viewH, 0)))
		h.frame()
		h.frame()
	}
	for _, y := range []float32{at + h.e.viewH*1.5, at + h.e.viewH*.75, at} {
		h.e.scroll.ScrollTo(h.e.scroll.X(), y)
		h.frame()
		h.frame()
	}
	back := viewportTopLeaf(h.e)
	if back == nil {
		t.Fatal("the viewport shows no leaf after coming back")
	}
	if back.lineStart != lineStart {
		t.Fatalf("came back to line %d at scroll %.1f, where line %d was the top leaf", back.lineStart, h.e.scroll.Y(), lineStart)
	}
	if d := (back.y - h.e.scroll.Y()) - top; math.Abs(float64(d)) > 1 {
		t.Fatalf("line %d sits %.1f DIP below the viewport top after coming back, was %.1f", lineStart, back.y-h.e.scroll.Y(), top)
	}
}

// TestLayoutStabilityPictureBoxIgnoresBitmap: the box a picture takes is the
// asset's own size, known before its pixels are decoded. If it came from the
// bitmap instead, every frame that composed a GIF's first frame, or dropped
// pixels the memory budget reclaimed, would move the text below the picture.
//
// An animated GIF is the fixture that makes that state reachable without a
// sleep: its asset is loaded and has its intrinsic size, but the asset's
// current frame — the bitmap — is only published on the first Advance, which
// the editor runs after the block has already been measured.
func TestLayoutStabilityPictureBoxIgnoresBitmap(t *testing.T) {
	dir, name := writeAnimatedGIF(t, 160, 80, 3, pictureInk)
	path := filepath.Join(dir, name)
	loaded := make(chan struct{}, 1)
	asset := images.Load(path, images.LoadOptions{
		Source: images.SourceOptions{LocalFiles: editorTestLocalFiles{}},
		// The page decodes a picture for its display box; the fixture must
		// land on the same cache entry the layout will ask for.
		TargetWidth: media.ImageTargetWidth(820),
	}, nil, func() { loaded <- struct{}{} })
	select {
	case <-loaded:
	case <-time.After(5 * time.Second):
		t.Fatal("the fixture image did not load")
	}
	if _, ok := asset.IntrinsicSize(); !ok {
		t.Fatal("the fixture image has no intrinsic size")
	}
	if asset.CurrentFrame() != nil {
		t.Fatal("the fixture's first frame was already composed; the box must be measured before the bitmap arrives")
	}

	src := "before\n\n![[" + name + "]]\n\nafter"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	h.e.layoutIfNeeded()
	l := h.e.leafAt(strings.Index(src, "![["))
	if l == nil || l.view == nil {
		t.Fatal("the picture block has no view")
	}
	obj := layoutStabilityPicture(l.view)
	if obj == nil {
		t.Fatal("the picture block has no image object")
	}
	if obj.asset != asset {
		t.Fatal("the picture did not use the loaded fixture asset")
	}
	if obj.bmp != nil {
		t.Fatal("the box was measured with a bitmap already available")
	}
	withoutBitmap, w, hgt := l.h, obj.w, obj.h
	if w <= 0 || hgt <= 0 {
		t.Fatalf("the picture's box is %.1fx%.1f with no bitmap", w, hgt)
	}

	// The first frame publishes the asset's frame and invalidates the layout;
	// the second measures the same picture again, now with a bitmap.
	h.frame()
	h.frame()
	obj = layoutStabilityPicture(l.view)
	if obj == nil {
		t.Fatal("the picture block lost its object")
	}
	if obj.bmp == nil {
		t.Fatal("the bitmap never arrived; the fixture did not exercise the change")
	}
	if math.Abs(float64(l.h-withoutBitmap)) > 0.01 {
		t.Fatalf("the picture block is %.3f high with a bitmap and was %.3f without one", l.h, withoutBitmap)
	}
	if math.Abs(float64(obj.w-w)) > 0.01 || math.Abs(float64(obj.h-hgt)) > 0.01 {
		t.Fatalf("the picture's box became %.3fx%.3f with a bitmap, was %.3fx%.3f without one", obj.w, obj.h, w, hgt)
	}
}
