package editor

import (
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"muse/nativeui/workbench/framework/dnd"
)

// dropHarness is an editor with somewhere to drag a note from.
type dropHarness struct {
	t  *testing.T
	e  *Editor
	tt *ui.Tester
}

func newDropHarness(t *testing.T, src string, opts Options) *dropHarness {
	t.Helper()
	h := &dropHarness{t: t}
	h.e = New(src, editorTestOptions(opts))
	h.tt = ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			dnd.Carries(ui.Box(c).Height(24).FillWidth().Label("dragger"),
				dnd.Item{Kind: dnd.Note, ID: "Projects/Atlas/Overview.md", Label: "Atlas Overview"}, "tree")
			h.e.View(c).Grow(1)
		})
	}, 900, 600)
	h.tt.Frame()
	h.tt.Frame()
	return h
}

func (h *dropHarness) source() string { return h.e.Source() }

// point is where a source offset is in the window, a little inside its cell.
func (h *dropHarness) point(off int) (float32, float32) {
	h.t.Helper()
	rect, ok := h.e.caretRect(off)
	if !ok {
		h.t.Fatalf("no caret geometry at offset %d", off)
	}
	return h.e.elemRect.X + rect.X + 2, h.e.elemRect.Y + rect.Y + rect.H/2
}

// dragTo presses the drag source and moves onto x, y, as a pointer does.
func (h *dropHarness) dragTo(x, y float32) {
	h.t.Helper()
	src, ok := h.tt.Find("dragger")
	if !ok {
		h.t.Fatal("the drag source is missing")
	}
	fromX, fromY := src.X+20, src.Y+10
	h.tt.Press(fromX, fromY)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		h.tt.Move(fromX+(x-fromX)*f, fromY+(y-fromY)*f)
	}
}

const (
	tableDoc = "| Name | Value |\n| --- | --- |\n| Alpha | one |\n"
	// cellEnd is the end of the body cell's text, where a drop reads best.
	cellEnd = len("| Name | Value |\n| --- | --- |\n| Alpha")
)

func TestDroppingANoteWritesALinkInACell(t *testing.T) {
	h := newDropHarness(t, tableDoc, Options{FontSize: 16, Wikilinks: true})
	if !h.e.OffsetInCell(cellEnd) {
		t.Fatalf("offset %d is not in a cell; the fixture changed", cellEnd)
	}
	x, y := h.point(cellEnd)
	h.dragTo(x, y)
	h.tt.Frame()

	if h.e.linkPreview.offset < 0 {
		t.Fatalf("no drop preview at %v,%v, a cell ends at offset %d", x, y, cellEnd)
	}
	if !h.e.OffsetInCell(h.e.linkPreview.offset) {
		t.Fatalf("the preview points at %d, outside every cell", h.e.linkPreview.offset)
	}

	h.tt.Release(x, y)
	h.tt.Frame()

	after := h.source()
	link := "[[Projects/Atlas/Overview|Atlas Overview]]"
	at := strings.Index(after, link)
	if at < 0 {
		t.Fatalf("the drop wrote no link: %q", after)
	}
	if !h.e.OffsetInCell(at) && !h.e.OffsetInCell(at+len(link)) {
		t.Fatalf("the link landed at %d, outside the cell: %q", at, after)
	}
	if want := "| Name | Value |\n| --- | --- |\n| Alpha"; !strings.HasPrefix(after, want) {
		t.Fatalf("the table structure changed: %q", after)
	}
	if !h.e.Undo() || h.source() != tableDoc {
		t.Fatalf("the drop is not one undo step: %q", h.source())
	}
}

func TestADropOutsideACellIsIllegal(t *testing.T) {
	source := "first paragraph\n\nsecond paragraph\n"
	h := newDropHarness(t, source, Options{FontSize: 16, Wikilinks: true})
	x, y := h.point(len("first paragraph"))
	h.dragTo(x, y)
	h.tt.Frame()

	if h.e.linkPreview.offset >= 0 {
		t.Fatalf("a paragraph offered a drop at %d", h.e.linkPreview.offset)
	}
	h.tt.Release(x, y)
	h.tt.Frame()
	if got := h.source(); got != source {
		t.Fatalf("a drop outside a cell wrote %q", got)
	}
}

func TestTheDropPreviewOpensAGapAfterThePointerRests(t *testing.T) {
	h := newDropHarness(t, tableDoc, Options{FontSize: 16, Wikilinks: true})
	x, y := h.point(cellEnd)
	h.dragTo(x, y)
	h.tt.Frame()

	// The frame the pointer stops in is the caret: a place, not yet room.
	if h.e.linkPreview.open != 0 {
		t.Fatalf("the gap opened before the pointer rested: %v", h.e.linkPreview.open)
	}
	if h.e.linkPreview.width <= 0 || h.e.linkPreview.rect.H <= 0 {
		t.Fatalf("the caret preview has no geometry: %+v", h.e.linkPreview)
	}

	h.tt.Advance(linkDropDwell + linkDropOpenFor/2)
	if open := h.e.linkPreview.open; open <= 0 || open >= 1 {
		t.Fatalf("half way through the opening the gap is %v, want between 0 and 1", open)
	}
	h.tt.Advance(linkDropOpenFor)
	if open := h.e.linkPreview.open; open != 1 {
		t.Fatalf("after resting the gap is %v, want 1", open)
	}
	if width := h.e.linkPreview.width; width <= 2 {
		t.Fatalf("the opened gap is %v wide, no wider than a caret", width)
	}

	// Moving to another place returns the preview to a caret there, and the
	// drag is still in flight: letting go still writes.
	h.tt.Move(x+18, y)
	h.tt.Frame()
	if open := h.e.linkPreview.open; open != 0 {
		t.Fatalf("after the pointer moved the gap stayed open at %v", open)
	}
	h.tt.Release(x+18, y)
	h.tt.Frame()
	if !strings.Contains(h.source(), "[[Projects/Atlas/Overview|Atlas Overview]]") {
		t.Fatalf("the drop after moving wrote nothing: %q", h.source())
	}
}

// The preview is painted, not only computed: the gap is the thing the user
// reads to judge where a link lands.
func TestTheDropPreviewPaintsItsGap(t *testing.T) {
	h := newDropHarness(t, tableDoc, Options{FontSize: 16, Wikilinks: true})
	x, y := h.point(cellEnd)
	h.dragTo(x, y)
	h.tt.Frame()
	preview := h.e.linkPreview
	if preview.offset < 0 || preview.rect.H <= 0 {
		t.Fatalf("no preview to paint: %+v", preview)
	}
	pixelX := int(h.e.elemRect.X + preview.rect.X + 2)
	pixelY := int(h.e.elemRect.Y + preview.rect.Y + preview.rect.H/2)
	closed := h.tt.Image().RGBAAt(pixelX, pixelY)

	h.tt.Advance(linkDropDwell + linkDropOpenFor)
	if open := h.e.linkPreview.open; open != 1 {
		t.Fatalf("the gap did not open: %v", open)
	}
	opened := h.tt.Image().RGBAAt(pixelX, pixelY)
	if distance := channelDistance(closed, opened); distance < 6 {
		t.Fatalf("the open gap paints %v, the closed one %v: distance %d", opened, closed, distance)
	}
}

// channelDistance is how far two colors are apart, summed over the channels.
func channelDistance(a, b color.RGBA) int {
	return absInt(int(a.R)-int(b.R)) + absInt(int(a.G)-int(b.G)) + absInt(int(a.B)-int(b.B)) + absInt(int(a.A)-int(b.A))
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func TestTheDropPreviewEndsWithTheDrag(t *testing.T) {
	h := newDropHarness(t, tableDoc, Options{FontSize: 16, Wikilinks: true})
	x, y := h.point(cellEnd)
	h.dragTo(x, y)
	h.tt.Frame()
	if h.e.linkPreview.offset < 0 {
		t.Fatal("no preview while the drag is in flight")
	}
	h.tt.Release(x, y)
	h.tt.Frame()
	h.tt.Advance(2 * time.Second)
	if h.e.linkPreview.offset >= 0 {
		t.Fatalf("the preview survived the drop: %+v", h.e.linkPreview)
	}
}

func TestMarkdownPreferenceWritesAMarkdownLink(t *testing.T) {
	h := newDropHarness(t, tableDoc,
		Options{FontSize: 16, Wikilinks: false, AssetRoot: "/vault", CurrentPath: "/vault/Notes/Current.md"})
	x, y := h.point(cellEnd)
	h.dragTo(x, y)
	h.tt.Release(x, y)
	h.tt.Frame()
	want := "[Atlas Overview](../Projects/Atlas/Overview.md)"
	if got := h.source(); !strings.Contains(got, want) {
		t.Fatalf("markdown drop = %q, want a link %q", got, want)
	}
}

func TestLinkDropTextFollowsThePreference(t *testing.T) {
	e := New("", editorTestOptions(Options{
		Wikilinks: true, AssetRoot: "/vault", CurrentPath: "/vault/Notes/Current.md",
	}))
	item := dnd.Item{Kind: dnd.Note, ID: "Projects/Atlas/Overview.md", Label: "Atlas Overview"}
	if got, want := e.linkDropText(item), "[[Projects/Atlas/Overview|Atlas Overview]]"; got != want {
		t.Fatalf("wiki link = %q, want %q", got, want)
	}
	opts := e.Options()
	opts.Wikilinks = false
	e.SetOptions(opts)
	if got, want := e.linkDropText(item), "[Atlas Overview](../Projects/Atlas/Overview.md)"; got != want {
		t.Fatalf("markdown link = %q, want %q", got, want)
	}
	image := dnd.Item{Kind: dnd.File, ID: "Attachments/flow chart.webp", Label: "flow chart"}
	if got, want := e.linkDropText(image), "![flow chart](<../Attachments/flow chart.webp>)"; got != want {
		t.Fatalf("markdown image = %q, want %q", got, want)
	}
	if got := e.linkDropText(dnd.Item{Kind: dnd.Folder, ID: "Projects"}); got != "" {
		t.Fatalf("a folder wrote %q", got)
	}
}
