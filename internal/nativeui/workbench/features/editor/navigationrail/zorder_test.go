package navigationrail

// The rail is the page's chrome, not a window overlay. These scenes draw it
// the way the production editor does — inside the page's own clip box at the
// rail rung of zlayers — and check the three consequences: the page's floating
// header paints over a tooth it crosses, page content paints under the teeth,
// and the page's edge cuts a tooth that has left the card.
//
// two scenes are kept for contrast. windowScene is the wiring the rail had
// before: the same Draw, called with no page box open, so its rung falls back
// to the window layer. There the tooth wins over the header, which is the
// defect the page rung fixes; pageScene is production.

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/zlayers"
)

const (
	zorderScale = 2
	zorderW     = 320
	zorderH     = 320
)

var (
	zorderCanvas = color.RGBA{210, 214, 220, 255}
	zorderPaper  = color.RGBA{247, 244, 238, 255}
	zorderHeader = color.RGBA{40, 190, 80, 255}
	zorderBand   = color.RGBA{200, 40, 40, 255}
)

// zorderFrame is the rail's detached frame: no active tooth and no hovered
// one, so every tooth is painted with the same resting ink.
func zorderFrame() Frame {
	return Frame{
		Visible: true, Revision: 1, Active: -1, Items: railHeadings,
		MarkerColor: color.RGBA{0, 0, 0, 255},
		ActiveColor: color.RGBA{0, 0, 0, 255},
		HoverColor:  color.RGBA{0, 0, 0, 255},
	}
}

// zorderStrip is the column Draw derives from the bounds it is given. It is
// repeated here so a sample point is the test's own arithmetic, not the state
// the drawing happens to leave behind.
func zorderStrip(bounds ui.Rect) ui.Rect {
	return ui.Rect{X: bounds.X + bounds.W - Width - Inset, Y: bounds.Y + Inset, W: Width, H: bounds.H - 2*Inset}
}

func zorderYs(bounds ui.Rect, items int) ([]float32, float32) {
	strip := zorderStrip(bounds)
	var pitch float32
	return Positions(nil, items, strip.H, &pitch), pitch
}

// zorderAt reads a logical sample point from a 2× render.
func zorderAt(img *image.RGBA, x, y float32) color.RGBA {
	return img.RGBAAt(int(x*zorderScale), int(y*zorderScale))
}

// zorderScene draws one page, four teeth, and — when header is not zero — a
// page header built in PageChrome after the rail. pageScope false is the old
// wiring: the rail is built with no page box open, which is where the window
// overlay put it.
func zorderScene(t *testing.T, bounds, page ui.Rect, header *ui.Rect, pageScope bool) *image.RGBA {
	t.Helper()
	frame := zorderFrame()
	handle := NewHandle()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(zorderCanvas.R, zorderCanvas.G, zorderCanvas.B))
		ui.Box(c).Absolute().Left(page.X).Top(page.Y).Width(page.W).Height(page.H).Radius(12).Clip().
			Background(ui.RGB(zorderPaper.R, zorderPaper.G, zorderPaper.B))
		zlayers.Begin(c)
		defer zlayers.End()
		if pageScope {
			zlayers.OpenPage(c, page, 12)
			handle.Draw(c, bounds, frame, Panel{}, nil, nil)
			zlayers.ClosePage()
		} else {
			handle.Draw(c, bounds, frame, Panel{}, nil, nil)
		}
		if header != nil {
			// The header gets its own page box, opened after the content's,
			// exactly as renderEditorHeaderOverlay builds it.
			zlayers.OpenPage(c, page, 12)
			defer zlayers.ClosePage()
			zlayers.Build(c, zlayers.PageChrome, func() {
				ui.Box(c).Absolute().Left(header.X).Top(header.Y).Width(header.W).Height(header.H).
					Background(ui.RGB(zorderHeader.R, zorderHeader.G, zorderHeader.B))
			})
		}
	}, zorderW, zorderH)
	tt.SetScale(zorderScale)
	tt.Frame()
	img := tt.Image()
	if img == nil {
		t.Fatal("the tester drew no image")
	}
	return img
}

// TestTheRailPaintsUnderThePageHeader is the z-order defect as a picture. A
// page-scoped rail is a rung inside the page box, and the header is a rung
// above it; the window-scoped rail is a sibling above the whole page box, so
// it wins. A minimal header crossing only the first tooth keeps the second
// tooth visible, which proves the page scope did not simply hide the rail.
func TestTheRailPaintsUnderThePageHeader(t *testing.T) {
	bounds := ui.Rect{X: 20, Y: 20, W: 280, H: 280}
	page := bounds
	header := ui.Rect{X: 20, Y: 145, W: 280, H: 20}
	scoped := zorderScene(t, bounds, page, &header, true)
	window := zorderScene(t, bounds, page, &header, false)

	ys, _ := zorderYs(bounds, len(railHeadings))
	strip := zorderStrip(bounds)
	x := strip.X + strip.W - 4 // four DIP in from the column's right edge
	underHeader := strip.Y + ys[0]
	clearHeader := strip.Y + ys[2]

	if got := zorderAt(scoped, x, underHeader); got != zorderHeader {
		t.Fatalf("page-scoped rail: tooth over the header is %v, want the header %v", got, zorderHeader)
	}
	if got := zorderAt(window, x, underHeader); got == zorderHeader {
		t.Fatalf("window-scoped rail: the tooth did not paint over the header (%v); the scene no longer reproduces the defect", got)
	}
	if got := zorderAt(scoped, 100, underHeader); got != zorderHeader {
		t.Fatalf("header alone is %v, want %v", got, zorderHeader)
	}
	if got := zorderAt(scoped, x, clearHeader); got == zorderHeader || got == zorderPaper {
		t.Fatalf("tooth clear of the header is %v; the rail is not visible above the page", got)
	}
}

// TestTheRailIsAbovePageContentAndClippedToThePage: the rail rung paints over
// the page's Content rung, and the page's clip cuts a tooth that the bounds
// would have put above the card. Twenty headings put the first tooth above the
// page's top edge and the eleventh in the middle of a band of content ink.
func TestTheRailIsAbovePageContentAndClippedToThePage(t *testing.T) {
	const headings = 20
	items := make([]Item, headings)
	for i := range items {
		items[i] = Item{Offset: i * 100, Level: 1}
	}
	bounds := ui.Rect{X: 20, Y: 20, W: 280, H: 280}
	page := ui.Rect{X: 20, Y: 80, W: 280, H: 180}
	ys, _ := zorderYs(bounds, headings)
	strip := zorderStrip(bounds)
	x := strip.X + strip.W - 4
	clipped := strip.Y + ys[0]  // above the page's top edge
	visible := strip.Y + ys[10] // inside the page, over the content band
	band := ui.Rect{X: page.X, Y: visible - 15, W: page.W, H: 60}

	frame := zorderFrame()
	frame.Items = items
	handle := NewHandle()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(zorderCanvas.R, zorderCanvas.G, zorderCanvas.B))
		ui.Box(c).Absolute().Left(page.X).Top(page.Y).Width(page.W).Height(page.H).Radius(12).Clip().
			Background(ui.RGB(zorderPaper.R, zorderPaper.G, zorderPaper.B))
		zlayers.Begin(c)
		defer zlayers.End()
		zlayers.OpenPage(c, page, 12)
		defer zlayers.ClosePage()
		// The page's content: a band the teeth cross. It is built at the
		// content rung, inside the page's box, as the editor builds it.
		zlayers.Build(c, zlayers.Content, func() {
			ui.Box(c).Absolute().Left(band.X).Top(band.Y).Width(band.W).Height(band.H).
				Background(ui.RGB(zorderBand.R, zorderBand.G, zorderBand.B))
		})
		handle.Draw(c, bounds, frame, Panel{}, nil, nil)
	}, zorderW, zorderH)
	tt.SetScale(zorderScale)
	tt.Frame()
	img := tt.Image()
	if img == nil {
		t.Fatal("the tester drew no image")
	}

	if got := zorderAt(img, band.X+40, visible); got != zorderBand {
		t.Fatalf("the content band did not paint inside the page: %v", got)
	}
	if got := zorderAt(img, x, visible); got == zorderBand {
		t.Fatalf("tooth over page content is the band's own colour %v: the rail did not paint above the content", got)
	}
	if got := zorderAt(img, x, clipped); got != zorderCanvas {
		t.Fatalf("tooth above the page painted into the window (%v, want the canvas %v): the page clip is not applied", got, zorderCanvas)
	}
}

// TestTheRailStillTakesThePointerInThePageRung: the rung boxes are
// pass-through, so moving over a tooth inside the page's box still hovers it,
// clicking it still jumps, and resting on it still opens the panel. Hit testing
// must survive the page box and its clip.
func TestTheRailStillTakesThePointerInThePageRung(t *testing.T) {
	bounds := ui.Rect{X: 20, Y: 20, W: 280, H: 280}
	page := bounds
	frame := zorderFrame()
	handle := NewHandle()
	var jumped []int
	preview := func(int) Preview { return Preview{Title: "Heading", Level: 1} }
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(zorderPaper.R, zorderPaper.G, zorderPaper.B))
		zlayers.Begin(c)
		defer zlayers.End()
		zlayers.OpenPage(c, page, 12)
		defer zlayers.ClosePage()
		handle.Draw(c, bounds, frame, Panel{Titles: func() []string { return []string{"Heading 0", "Heading 1", "Heading 2"} }}, preview,
			func(_ uint64, offset int) { jumped = append(jumped, offset) })
	}, zorderW, zorderH)
	tt.Frame()

	ys, _ := zorderYs(bounds, len(railHeadings))
	strip := zorderStrip(bounds)
	x := strip.X + strip.W - 4
	target := 2
	y := strip.Y + ys[target]
	tt.Move(x, y)
	tt.Frame()
	if got := handle.Snapshot().Hover; got != target {
		t.Fatalf("hovered tooth in the page rung = %d, want %d", got, target)
	}
	tt.ClickAt(x, y)
	tt.Frame()
	if len(jumped) != 1 || jumped[0] != frame.Items[target].Offset {
		t.Fatalf("jumps = %v, want heading offset %d", jumped, frame.Items[target].Offset)
	}

	// Resting on the tooth still opens the list panel after its dwell.
	tt.Advance(PanelDwell + 40*time.Millisecond)
	tt.Frame()
	if !handle.Snapshot().PanelOn {
		t.Fatalf("the panel did not open on a rest inside the page rung: %+v", handle.Snapshot())
	}
}
