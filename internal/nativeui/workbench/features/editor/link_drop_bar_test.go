package editor

import "testing"

// A link that lands as a block of its own is marked by the same insertion bar a
// dragged block shows: two accent DIP across the column, at the line the block
// takes, opened by the pointer resting.
func TestTheBlockDropPreviewPaintsTheInsertionBar(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16, Wikilinks: true})
	x, y := h.gutter(len("first paragraph"))
	h.dragTo(x, y)
	h.tt.Frame()

	preview := h.e.linkPreview
	if !preview.block {
		t.Fatalf("the preview of a block place is not a block one: %+v", preview)
	}
	// Before the pointer rests there is no bar: it opens with the gap.
	if preview.open != 0 {
		t.Fatalf("the bar opened before the pointer rested: %v", preview.open)
	}
	h.tt.Advance(linkDropDwell + linkDropOpenFor)
	// Advance stops at the last display refresh before its end; the frame
	// that lands on the deadline is the one that shows the gap fully open.
	h.tt.Frame()
	if open := h.e.linkPreview.open; open != 1 {
		t.Fatalf("the bar opened to %v, want 1", open)
	}

	img := h.tt.Image()
	accent := h.e.lk.accent
	row := int(h.e.elemRect.Y+h.e.linkPreview.rect.Y-h.e.scroll.Y) + 1
	left := int(h.e.elemRect.X + h.e.colX)
	for _, px := range []int{left + 2, left + int(h.e.colW)/2, left + int(h.e.colW) - 3} {
		if !isColor(img.RGBAAt(px, row), accent) {
			t.Fatalf("the block preview painted %v at %d,%d, want the accent bar", img.RGBAAt(px, row), px, row)
		}
	}
	// The bar is the whole mark: the line the block would take is not painted
	// below it, and the column beyond the bar's ends stays clear.
	clearAt := img.RGBAAt(left+int(h.e.colW)-20, row+8)
	if img.RGBAAt(left+int(h.e.colW)-20, row-8) != clearAt {
		t.Fatalf("the block preview painted the line below the bar: %v below, %v above", img.RGBAAt(left+int(h.e.colW)-20, row+8), img.RGBAAt(left+int(h.e.colW)-20, row-8))
	}
	if isColor(img.RGBAAt(left-6, row), accent) {
		t.Fatal("the bar reaches into the gutter")
	}
}

// A link dropped into a table cell keeps the caret that marks the character,
// and the low-contrast gap that opens to the link's own width.
func TestTheInlineDropPreviewKeepsItsCaretAndGap(t *testing.T) {
	h := newDropHarness(t, tableDoc, Options{FontSize: 16, Wikilinks: true})
	x, y := h.point(cellEnd)
	h.dragTo(x, y)
	h.tt.Frame()

	preview := h.e.linkPreview
	if preview.block {
		t.Fatalf("a table cell takes the link inline, yet the preview is a block one: %+v", preview)
	}
	if preview.rect.W > 3 || preview.rect.H <= 0 {
		t.Fatalf("the inline preview is a block's box: %+v", preview)
	}
	img := h.tt.Image()
	caretX := int(h.e.elemRect.X+preview.rect.X) - 1
	caretY := int(h.e.elemRect.Y + preview.rect.Y + preview.rect.H/2 - h.e.scroll.Y)
	caret := img.RGBAAt(caretX, caretY)
	page := img.RGBAAt(caretX+40, caretY)
	if channelDistance(caret, page) < 6 {
		t.Fatalf("the inline preview painted no caret at %d,%d: %v", caretX, caretY, caret)
	}

	h.tt.Advance(linkDropDwell + linkDropOpenFor)
	// Advance stops at the last display refresh before its end; the frame
	// that lands on the deadline is the one that shows the gap fully open.
	h.tt.Frame()
	if open := h.e.linkPreview.open; open != 1 {
		t.Fatalf("the gap opened to %v, want 1", open)
	}
	if width := h.e.linkPreview.width; width <= 2 {
		t.Fatalf("the opened gap is %v wide, no wider than a caret", width)
	}
	img = h.tt.Image()
	if gap := img.RGBAAt(caretX+6, caretY); channelDistance(gap, page) < 6 {
		t.Fatalf("the inline gap is not painted: %v", gap)
	}
}
