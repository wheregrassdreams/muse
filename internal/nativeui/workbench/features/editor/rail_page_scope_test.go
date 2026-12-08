package editor

// The heading rail is page chrome. Editor.Render draws it after View has
// closed the page's clip box, so it must reopen that box for the rail:
// otherwise the rail falls back to the window layer and paints over the
// page's floating header, outside the card. These tests go through the real
// Render path (not the rail component's own scene) to keep that wiring.

import (
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/navigationrail"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/zlayers"
)

var (
	railScopeCanvas = color.RGBA{210, 214, 220, 255}
	railScopePaper  = color.RGBA{247, 244, 238, 255}
	railScopeHeader = color.RGBA{40, 190, 80, 255}
)

const railScopeFiller = "A paragraph of body text that gives the page enough height to scroll.\n\n"

var railScopeSource = "# One\n\n" + railScopeFiller +
	railScopeFiller + railScopeFiller + railScopeFiller +
	"## Two\n\n" + railScopeFiller + railScopeFiller + railScopeFiller + railScopeFiller +
	"## Three\n\n" + railScopeFiller + railScopeFiller + railScopeFiller + railScopeFiller

// railScopeScene renders the production editor in a window frame with the
// given page-chrome band. The band is left zero to draw no header.
func railScopeScene(t *testing.T, headerH float32) (*Editor, *ui.Tester, func(x, y float32) color.RGBA) {
	t.Helper()
	value := New(railScopeSource, Options{FontSize: 16, MaxWidth: 600, PadX: 20, PageRadius: 11})
	tt := ui.NewTester(func(c *ui.Context) {
		zlayers.Begin(c)
		defer zlayers.End()
		ui.Box(c).Fill().Background(ui.RGB(railScopeCanvas.R, railScopeCanvas.G, railScopeCanvas.B)).Children(func() {
			ui.Column(c).Fill().Padding(40).Children(func() {
				value.Render(c)
			})
		})
		viewport := value.ViewportBounds()
		page := ui.Rect{X: viewport.X, Y: viewport.Y, W: viewport.W, H: viewport.H}
		// The page card, as the shell paints it under the pane's content.
		ui.Box(c).Absolute().Left(page.X).Top(page.Y).Width(page.W).Height(page.H).Radius(11).Clip().
			Background(ui.RGB(railScopePaper.R, railScopePaper.G, railScopePaper.B))
		if headerH > 0 {
			// The floating header, built in PageChrome after the rail, in
			// the same page box Render reopened for the rail.
			zlayers.OpenPage(c, page, value.opts.PageRadius)
			defer zlayers.ClosePage()
			zlayers.Build(c, zlayers.PageChrome, func() {
				snap := value.rail.Snapshot()
				if len(snap.Ys) == 0 {
					return
				}
				y := snap.Rect.Y + snap.Ys[0]
				ui.Box(c).Absolute().Left(page.X).Top(y - headerH/2).Width(page.W).Height(headerH).
					Background(ui.RGB(railScopeHeader.R, railScopeHeader.G, railScopeHeader.B))
			})
		}
	}, 700, 500)
	tt.SetScale(2)
	// Two warm-up frames settle the viewport, the heading projection and the
	// ticks' initial springs.
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	at := func(x, y float32) color.RGBA {
		return tt.Image().RGBAAt(int(x*2), int(y*2))
	}
	return value, tt, at
}

// TestEditorRenderKeepsTheRailUnderThePageHeader is the wiring test for the
// page rung: a header band crossing the first tooth is built after Render, and
// it must paint over the tooth. When Render left the rail in the window layer
// the tooth's ink darkened the header instead.
func TestEditorRenderKeepsTheRailUnderThePageHeader(t *testing.T) {
	value, _, at := railScopeScene(t, 12)
	snap := value.rail.Snapshot()
	if len(snap.Ys) < 3 {
		t.Fatalf("the rail projected %d headings, want at least 3", len(snap.Ys))
	}
	x := snap.Rect.X + snap.Rect.W - 4
	underHeader := snap.Rect.Y + snap.Ys[0]
	clearHeader := snap.Rect.Y + snap.Ys[2]

	if got := at(x, underHeader); got != railScopeHeader {
		t.Fatalf("the production rail paints over the page header: tooth is %v, want the header %v", got, railScopeHeader)
	}
	if got := at(snap.Rect.X+4, underHeader); got != railScopeHeader {
		t.Fatalf("the header band is %v, want %v", got, railScopeHeader)
	}
	if got := at(x, clearHeader); got == railScopeHeader || got == railScopePaper {
		t.Fatalf("the tooth clear of the header is %v; the rail is not visible on the page", got)
	}
}

// TestEditorRenderClipsTheRailPanelToThePageCard: opening the rail's panel
// makes its shadow paint just outside the panel box. The page card clips it,
// so nothing lands in the window beside the page. Before the rail was built in
// the page box, that shadow escaped the card.
func TestEditorRenderClipsTheRailPanelToThePageCard(t *testing.T) {
	value, tt, at := railScopeScene(t, 0)
	snap := value.rail.Snapshot()
	if len(snap.Ys) < 2 {
		t.Fatalf("the rail projected %d headings, want at least 2", len(snap.Ys))
	}
	// Rest on the middle tooth until the list opens, as the reader does.
	tt.Move(snap.Rect.X+snap.Rect.W-4, snap.Rect.Y+snap.Ys[1])
	tt.Advance(navigationrail.PanelDwell + 40*time.Millisecond)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	opened := value.rail.Snapshot()
	if !opened.PanelOn || opened.PanelBox.W <= 0 {
		t.Fatalf("the panel did not open: on=%v box=%+v", opened.PanelOn, opened.PanelBox)
	}
	viewport := value.ViewportBounds()
	page := ui.Rect{X: viewport.X, Y: viewport.Y, W: viewport.W, H: viewport.H}
	// Just outside the card's right edge, at the panel's own height: only the
	// shadow could reach this point.
	x := page.X + page.W + 3
	y := opened.PanelBox.Y + opened.PanelBox.H/2
	if got := at(x, y); got != railScopeCanvas {
		t.Fatalf("the rail panel's shadow escapes the page card at (%.0f,%.0f): %v, want the window %v",
			x, y, got, railScopeCanvas)
	}
	// The panel itself is inside the card, so it still paints.
	if got := at(opened.PanelBox.X+8, opened.PanelBox.Y+8); got == railScopeCanvas {
		t.Fatalf("the panel did not paint inside the page: %v", got)
	}
}
