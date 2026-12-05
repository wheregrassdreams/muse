package nativeui

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
	"muse/nativeui/workbench/framework/components/blockactions"
	"muse/nativeui/workbench/framework/components/grip"
	"muse/nativeui/workbench/framework/components/icons"
	"muse/nativeui/workbench/framework/overflowfade"
	"muse/nativeui/workbench/framework/zlayers"
)

// zSceneGeometry is the one cluster the scene draws: a page's top edge, a
// block's scroll edge, a block's action row and a row handle all crossing.
var (
	zScenePage    = ui.Rect{X: 40, Y: 20, W: 520, H: 250}
	zSceneBlock   = ui.Rect{X: 480, Y: 20, W: 40, H: 200}
	zSceneToolbar = ui.Rect{X: 80, Y: 40, W: 440, H: 34}
	zSceneHandle  = ui.Rect{X: 455, Y: 40, W: 40, H: 36}
)

// zScenePaper is the page under the cluster: plain where the marking is, so a
// sample is the layer's own colour and not a cell's.
var zScenePaper = ui.RGB(247, 244, 238)

// zScene draws the four layers in the window's document-chrome layer, in the
// same order the editor builds them. ladder false is the old order: the page
// edge is painted on the page itself, so every block overlay lands above it.
func zScene(c *ui.Context, edge overflowfade.ScrollEdge, ladder bool) {
	zlayers.Begin(c)
	defer zlayers.End()
	ui.Box(c).Fill().Background(ui.RGB(210, 214, 220))
	page := ui.Box(c).Absolute().Left(zScenePage.X).Top(zScenePage.Y).
		Width(zScenePage.W).Height(zScenePage.H).Radius(12).Clip().
		Background(zScenePaper)
	page.Children(func() {
		// A table's own ink below the cluster, so the page reads as a page.
		for _, y := range []float32{96, 132, 168, 204} {
			ui.Box(c).Absolute().Left(zScenePage.X).Top(zScenePage.Y + y).
				Width(zScenePage.W).Height(1).Background(ui.RGB(210, 205, 196))
		}
	})
	if !ladder {
		page = edge.Apply(page, zScenePage)
	}
	zlayers.Build(c, zlayers.BlockDecoration, func() {
		ui.Box(c).Absolute().Left(zSceneHandle.X).Top(zSceneHandle.Y).
			Width(zSceneHandle.W).Height(zSceneHandle.H).Radius(10).
			Background(ui.RGB(54, 118, 232)).
			Draw(func(p *ui.Painter, box ui.Rect) {
				grip.Grip(p, box, grip.Horizontal, ui.RGB(255, 255, 255))
			})
	})
	blockactions.Render(c, blockactions.Model{
		Bounds: zSceneToolbar,
		Actions: []blockactions.Action{{
			ID: "table-source", Label: "Source", Icon: icons.Fine("code-xml"), Run: func() {},
		}},
		Visible: true,
	})
	zlayers.Build(c, zlayers.BlockScrollEdge, func() {
		overflowfade.Show(c, zSceneBlock, overflowfade.Fade{
			Edges: overflowfade.Edges{Right: true},
			Reach: zSceneBlock.W,
			Tint:  ui.RGBA(192, 66, 48, 0.85),
		})
	})
	if ladder {
		zlayers.Build(c, zlayers.PageScrollEdge, func() { edge.PaintBand(c, zScenePage) })
	}
}

func zSceneImage(t *testing.T, a *App, ladder bool) *image.RGBA {
	t.Helper()
	edge, ok := a.editorScrollEdge(300)
	if !ok {
		t.Fatal("the page edge is off")
	}
	tt := ui.NewTester(func(c *ui.Context) {
		zScene(c, edge, ladder)
	}, 600, 300)
	tt.SetScale(2)
	tt.Frame()
	return tt.Image()
}

// TestZLayerOverlapOrder is the defect as a picture: the same four layers,
// the page edge last under the ladder and first without it. It also writes the
// two renders when MUSE_SHOTS says where.
func TestZLayerOverlapOrder(t *testing.T) {
	a := New()
	a.setHeaderFade(true)
	before := zSceneImage(t, a, false)
	after := zSceneImage(t, a, true)
	fadeShot(t, before, "zlayers-overlap-before")
	fadeShot(t, after, "zlayers-overlap")

	// The render is 2x: a sample point is logical, the image is DIPs doubled.
	// The render is 2x: a sample point is logical, the image is DIPs doubled.
	at := func(img *image.RGBA, p image.Point) color.RGBA { return img.RGBAAt(p.X*2, p.Y*2) }
	handleAlone := image.Pt(465, 70)       // below the band, clear of the button
	handleInBand := image.Pt(465, 46)      // the same handle, inside the page's band
	handleBelowBand := image.Pt(465, 74)   // its foot, below the band
	toolbarOverHandle := image.Pt(488, 70) // the button, on the handle
	edgeOverToolbar := image.Pt(505, 76)   // the cut edge, on the button
	edgeOverHandle := image.Pt(492, 46)    // the cut edge, on the handle
	edgeInBand := image.Pt(500, 40)        // the cut edge, inside the band
	edgeBelow := image.Pt(500, 120)        // the cut edge, below the band
	toolbarInBand := image.Pt(497, 63)     // the button's glyph, inside the band

	blue := func(c color.RGBA) int { return int(c.B) - int(c.R) }

	// The handle is the bottom rung: alone it is blue, and the toolbar and the
	// block's edge paint over it where they cross.
	old := at(before, handleAlone)
	if blue(old) < 60 {
		t.Fatalf("before, the handle is not blue where it is alone: %v", old)
	}
	if got := at(before, toolbarOverHandle); blue(got) >= blue(old) || got.R < 150 {
		t.Fatalf("the toolbar does not paint over the handle: %v against %v", got, old)
	}
	if got := at(before, edgeOverHandle); blue(got) > blue(old)-30 {
		t.Fatalf("the block's edge does not paint over the handle: %v against %v", got, old)
	}
	if got := at(before, edgeOverToolbar); int(got.R)-int(got.B) < 15 {
		t.Fatalf("the block's edge does not paint over the toolbar: %v", got)
	}

	// The page edge is above all three: the handle and the block's edge inside
	// the band change, and nothing below the band does.
	bOld := at(before, handleInBand)
	aOld := at(after, handleInBand)
	if blue(bOld) < 60 {
		t.Fatalf("before, the handle is not over the page edge: %v", bOld)
	}
	if blue(bOld)-blue(aOld) < 20 {
		t.Fatalf("after, the page edge did not paint over the handle: before %v after %v", bOld, aOld)
	}
	if got, want := at(after, handleBelowBand), at(before, handleBelowBand); got != want {
		t.Fatalf("after, the handle below the band changed: %v against %v", got, want)
	}
	oldEdge := at(before, edgeInBand)
	if int(oldEdge.R)-int(oldEdge.B) < 30 {
		t.Fatalf("before, the block's edge does not read red: %v", oldEdge)
	}
	if got := at(after, edgeInBand); got == oldEdge {
		t.Fatalf("after, the page edge did not paint over the block's edge: %v", got)
	}
	if got, want := at(after, edgeBelow), at(before, edgeBelow); got != want {
		t.Fatalf("after, the block's edge below the band changed: %v", got)
	}
	bGlyph := at(before, toolbarInBand)
	aGlyph := at(after, toolbarInBand)
	if int(bGlyph.R)+int(bGlyph.G)+int(bGlyph.B) > 500 {
		t.Fatalf("before, the toolbar glyph is not dark under the page edge: %v", bGlyph)
	}
	if delta := int(aGlyph.R) - int(bGlyph.R); delta < 5 {
		t.Fatalf("after, the page edge did not paint over the toolbar: before %v after %v", bGlyph, aGlyph)
	}
}
