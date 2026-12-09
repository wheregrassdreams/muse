package editor

import (
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/dnd"
)

// dropHarness is an editor with somewhere to drag a note from.
type dropHarness struct {
	t  *testing.T
	e  *Editor
	tt *ui.Tester
}

func newDropHarness(t *testing.T, src string, opts Options) *dropHarness {
	t.Helper()
	return newDropHarnessFrom(t, src, opts,
		dnd.Item{Kind: dnd.Note, ID: "Projects/Atlas/Overview.md", Label: "Atlas Overview"}, "tree")
}

// newDropHarnessFrom is the harness with the value the fake source row
// carries, so a test can drag the exact item a real surface hands a zone.
func newDropHarnessFrom(t *testing.T, src string, opts Options, item dnd.Item, from string) *dropHarness {
	t.Helper()
	h := &dropHarness{t: t}
	h.e = New(src, editorTestOptions(opts))
	h.tt = ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			dnd.Carries(ui.Box(c).Height(24).FillWidth().Label("dragger"), item, from)
			h.e.View(c).Grow(1)
		})
	}, 900, 600)
	h.tt.Frame()
	h.tt.Frame()
	return h
}

func (h *dropHarness) source() string { return h.e.Source() }

// point is where a source offset is in the window, a little inside its line.
func (h *dropHarness) point(off int) (float32, float32) {
	h.t.Helper()
	rect, ok := h.e.caretRect(off)
	if !ok {
		h.t.Fatalf("no caret geometry at offset %d", off)
	}
	return h.e.elemRect.X + rect.X + 2, h.e.elemRect.Y + rect.Y + rect.H/2
}

// gutter is a point left of the text the block at off starts with: the strip
// of a block where a drop means the whole block, not a character of it.
func (h *dropHarness) gutter(off int) (float32, float32) {
	h.t.Helper()
	l := h.e.leafAt(off)
	if l == nil {
		h.t.Fatalf("no block at offset %d", off)
	}
	rect, ok := h.e.caretRect(l.start)
	if !ok {
		h.t.Fatalf("no caret geometry at the start of the block at %d", off)
	}
	return h.e.elemRect.X + rect.X - 8, h.e.elemRect.Y + rect.Y + rect.H/2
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

const (
	proseDoc = "first paragraph\n\nsecond paragraph\n"
	fenceDoc = "before\n\n```go\ncode here\n```\n\nafter\n"
	metaDoc  = "---\ntitle: note\n---\n\nbody\n"
)

func TestDroppingANoteWritesALinkBlockOnAParagraph(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16, Wikilinks: true})
	end := len("first paragraph")
	x, y := h.gutter(end)
	h.dragTo(x, y)
	h.tt.Frame()

	preview := h.e.linkPreview
	if preview.offset < 0 {
		t.Fatalf("no drop preview on a paragraph at %v,%v", x, y)
	}
	if preview.offset != end {
		t.Fatalf("the preview points at %d, want the end of the first paragraph %d", preview.offset, end)
	}
	if preview.rect.H <= 0 || preview.rect.W <= 0 {
		t.Fatalf("the block preview has no line box: %+v", preview)
	}

	h.tt.Release(x, y)
	h.tt.Frame()

	link := "[[Projects/Atlas/Overview|Atlas Overview]]"
	want := "first paragraph\n\n" + link + "\n\nsecond paragraph\n"
	if got := h.source(); got != want {
		t.Fatalf("the drop wrote %q, want %q", got, want)
	}
	if got, want := h.e.Caret(), strings.Index(want, link)+len(link); got != want {
		t.Fatalf("the caret is at %d, want %d, after the link", got, want)
	}
	// The preview marked the line the link really took, not a line near it.
	linkStart := strings.Index(want, link)
	l := h.e.leafAt(linkStart + 1)
	if l == nil {
		t.Fatalf("the link's line has no block to compare the preview with")
	}
	if abs(l.y-preview.rect.Y) > .5 {
		t.Fatalf("the preview marked y %v, the link's line is at %v", preview.rect.Y, l.y)
	}
	if !h.e.Undo() || h.source() != proseDoc {
		t.Fatalf("the drop is not one undo step: %q", h.source())
	}
}

func TestADropInsideACodeFenceIsIllegal(t *testing.T) {
	h := newDropHarness(t, fenceDoc, Options{FontSize: 16, Wikilinks: true})
	x, y := h.point(strings.Index(fenceDoc, "code here") + 4)
	h.dragTo(x, y)
	h.tt.Frame()

	if h.e.linkPreview.offset >= 0 {
		t.Fatalf("a code fence offered a drop at %d", h.e.linkPreview.offset)
	}
	// A refused drop shows no preview. The not-allowed cursor is set on the
	// document surface, but a press freezes the toolkit's hover at the drag
	// source, so the headless tester cannot read it during the drag.
	h.tt.Release(x, y)
	h.tt.Frame()
	if got := h.source(); got != fenceDoc {
		t.Fatalf("a drop inside a code fence wrote %q", got)
	}
}

// A fence without its closing line runs to the end of the source: the line
// below its last one is still code, and a block written there would be code.
func TestADropBelowAnUnclosedFenceIsIllegal(t *testing.T) {
	source := "before\n\n```\ncode\n"
	h := newDropHarness(t, source, Options{FontSize: 16, Wikilinks: true})
	x, y := h.point(len(source))
	h.dragTo(x, y)
	h.tt.Frame()
	if h.e.linkPreview.offset >= 0 {
		t.Fatalf("an unclosed fence offered a drop at %d", h.e.linkPreview.offset)
	}
	h.tt.Release(x, y)
	h.tt.Frame()
	if got := h.source(); got != source {
		t.Fatalf("a drop below an unclosed fence wrote %q", got)
	}
}

func TestADropOnTheFrontmatterIsIllegal(t *testing.T) {
	h := newDropHarness(t, metaDoc, Options{FontSize: 16, Wikilinks: true})
	x, y := h.point(strings.Index(metaDoc, "title") + 2)
	h.dragTo(x, y)
	h.tt.Frame()

	if h.e.linkPreview.offset >= 0 {
		t.Fatalf("the frontmatter offered a drop at %d", h.e.linkPreview.offset)
	}
	// As with the fence: no preview is the headless half of the refusal.
	h.tt.Release(x, y)
	h.tt.Frame()
	if got := h.source(); got != metaDoc {
		t.Fatalf("a drop on the frontmatter wrote %q", got)
	}
}

func TestTheDropPreviewOpensAGapAfterThePointerRests(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16, Wikilinks: true})
	x, y := h.point(len("first paragraph"))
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

	// Moving to another block returns the preview to a caret there, and the
	// drag is still in flight: letting go still writes.
	x2, y2 := h.point(len("first paragraph\n\nsecond paragraph"))
	h.tt.Move(x2, y2)
	h.tt.Frame()
	if open := h.e.linkPreview.open; open != 0 {
		t.Fatalf("after the pointer moved the gap stayed open at %v", open)
	}
	if at := h.e.linkPreview.offset; at != len("first paragraph\n\nsecond paragraph") {
		t.Fatalf("after moving the preview points at %d, want the end of the second block", at)
	}
	h.tt.Release(x2, y2)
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
	// Advance stops at the last display refresh before its end; the frame
	// that lands on the deadline is the one that shows the gap fully open.
	h.tt.Frame()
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

// The zone takes the value a real source hands it, not a bare item: a
// dnd.Carried built by dnd.Carries, with the surface it left, and writes the
// link linkfmt makes of it.
func TestADraggedCarriedNoteReachesTheEditorZone(t *testing.T) {
	h := newDropHarnessFrom(t, proseDoc, Options{FontSize: 16, Wikilinks: true},
		dnd.Item{Kind: dnd.Note, ID: "Notes/Target.md", Label: "Target"}, "tree")
	x, y := h.gutter(len("first paragraph\n\nsecond paragraph"))
	h.dragTo(x, y)
	h.tt.Frame()
	if h.e.linkPreview.offset < 0 {
		t.Fatalf("the carried note found no place at %v,%v", x, y)
	}
	h.tt.Release(x, y)
	h.tt.Frame()

	want := "first paragraph\n\nsecond paragraph\n\n[[Notes/Target]]\n"
	if got := h.source(); got != want {
		t.Fatalf("the carried note wrote %q, want %q", got, want)
	}
}

// A list is one block, not a stack of paragraphs: the link goes after all of
// it, so the drop cannot split the list in two.
func TestALinkDroppedOnAListGoesAfterTheWholeList(t *testing.T) {
	source := "- one\n- two\n\npara\n"
	h := newDropHarness(t, source, Options{FontSize: 16, Wikilinks: true})
	x, y := h.gutter(len("- one"))
	h.dragTo(x, y)
	h.tt.Frame()
	if h.e.linkPreview.offset != len("- one\n- two") {
		t.Fatalf("the preview points at %d, want the end of the list %d",
			h.e.linkPreview.offset, len("- one\n- two"))
	}
	h.tt.Release(x, y)
	h.tt.Frame()

	want := "- one\n- two\n\n[[Projects/Atlas/Overview|Atlas Overview]]\n\npara\n"
	if got := h.source(); got != want {
		t.Fatalf("the drop on a list wrote %q, want %q", got, want)
	}
}

// Two blocks can sit on neighbouring lines, as a heading and its paragraph do.
// The link's own blank line after it keeps the next block separate.
func TestALinkDroppedBetweenAdjacentBlocksStaysItsOwnBlock(t *testing.T) {
	source := "# Heading\ntext right after\n"
	h := newDropHarness(t, source, Options{FontSize: 16, Wikilinks: true})
	x, y := h.gutter(len("# Heading"))
	h.dragTo(x, y)
	h.tt.Frame()
	h.tt.Release(x, y)
	h.tt.Frame()

	want := "# Heading\n\n[[Projects/Atlas/Overview|Atlas Overview]]\n\ntext right after\n"
	if got := h.source(); got != want {
		t.Fatalf("the drop between adjacent blocks wrote %q, want %q", got, want)
	}
}

func TestALinkDroppedOnAnEmptyDocumentIsTheDocument(t *testing.T) {
	h := newDropHarness(t, "", Options{FontSize: 16, Wikilinks: true})
	x, y := h.point(0)
	h.dragTo(x, y)
	h.tt.Frame()
	if h.e.linkPreview.offset < 0 {
		t.Fatalf("an empty document offered no place at %v,%v", x, y)
	}
	h.tt.Release(x, y)
	h.tt.Frame()

	want := "[[Projects/Atlas/Overview|Atlas Overview]]"
	if got := h.source(); got != want {
		t.Fatalf("the drop on an empty document wrote %q, want %q", got, want)
	}
}

// A line of text takes the link where the pointer is: the caret picks the
// character it follows, and the link joins the line rather than a new block.
func TestDroppingANoteWritesALinkBetweenWords(t *testing.T) {
	source := "first paragraph\n\nsecond paragraph\n"
	h := newDropHarness(t, source, Options{FontSize: 16, Wikilinks: true})
	at := strings.Index(source, "second") + len("second")
	x, y := h.point(at)
	h.dragTo(x, y)
	h.tt.Frame()

	preview := h.e.linkPreview
	if preview.offset != at {
		t.Fatalf("the inline preview points at %d, want %d", preview.offset, at)
	}
	if preview.rect.W > 3 {
		t.Fatalf("the inline preview is a block's box: %+v", preview.rect)
	}
	h.tt.Release(x, y)
	h.tt.Frame()

	link := "[[Projects/Atlas/Overview|Atlas Overview]]"
	want := "first paragraph\n\nsecond" + link + " paragraph\n"
	if got := h.source(); got != want {
		t.Fatalf("the drop wrote %q, want %q", got, want)
	}
	if got, want := h.e.Caret(), at+len(link); got != want {
		t.Fatalf("the caret is at %d, want %d, after the link", got, want)
	}
	if !h.e.Undo() || h.source() != source {
		t.Fatalf("the drop is not one undo step: %q", h.source())
	}
}
