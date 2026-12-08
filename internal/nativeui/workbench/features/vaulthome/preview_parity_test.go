package vaulthome

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/linkpreview"
	markdownui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/markdown"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/previewcard"
)

// TestGridCardAndLinkPreviewShareTheirCard is the surfaces' contract: the
// hover popover draws the same card as the grid, so the note's type scale and
// its vertical rhythm are the same on both. Only the popover's own chrome —
// its position, border, shadow, its folder eyebrow and its wider side reading
// padding — differs.
func TestGridCardAndLinkPreviewShareTheirCard(t *testing.T) {
	doc := markdownui.Parse("# Heading title\n\nBody line for the parity check.\n")
	const cardW, cardH = float32(246), float32(400)
	card := Card{Path: "folder/target.md", Title: "Vault title", Meta: "folder", Doc: doc}

	grid := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(cardW).Children(func() {
			noteCard(c, card, false, cardW, cardH, nil, false, true, nil)
		})
	}, 700, 600)
	grid.Frame()

	anchor := ui.Rect{X: 20, Y: 20, W: 80, H: 20}
	viewport := ui.Rect{W: 700, H: 600}
	popover := ui.NewTester(func(c *ui.Context) {
		linkpreview.Render(c, linkpreview.ViewModel{
			Kind: linkpreview.Markdown, Title: card.Title, Path: card.Path,
			Anchor: anchor, Viewport: viewport, Width: cardW, Height: cardH,
			Document: doc,
		}, nil)
	}, 700, 600)
	popover.Frame()

	// The grid card starts at its title; the folder is the popover's context
	// line, for a link the reader did not come from.
	if grid.HasText("folder") {
		t.Fatalf("the grid card drew a folder eyebrow: %q", grid.Texts())
	}
	names := []string{"Heading title", "Body line for the parity check."}
	gridRects := make([]ui.Rect, len(names))
	popRects := make([]ui.Rect, len(names))
	for i, name := range names {
		r, ok := grid.Find(name)
		if !ok {
			t.Fatalf("grid card is missing %q: %q", name, grid.Texts())
		}
		gridRects[i] = r
		p, ok := popover.Find(name)
		if !ok {
			t.Fatalf("popover is missing %q: %q", name, popover.Texts())
		}
		popRects[i] = p
	}
	for i, name := range names {
		g, p := gridRects[i], popRects[i]
		// The type scale is shared, so the line boxes are the same height;
		// only the column width differs, because the popover's reading
		// padding is wider than the grid's width-derived one.
		if abs32(g.H-p.H) > 0.5 {
			t.Fatalf("%q: grid %+v and popover %+v are different line heights", name, g, p)
		}
	}
	// The body keeps its offset from the title on both surfaces, so the note
	// below the title has one rhythm.
	if dy, pdy := gridRects[1].Y-gridRects[0].Y, popRects[1].Y-popRects[0].Y; abs32(dy-pdy) > 0.5 {
		t.Fatalf("body sits %.1f below the title on the grid, %.1f in the popover", dy, pdy)
	}
	// The popover opens on the note itself: no folder eyebrow above its
	// title (a4180149), so the title takes the reading pad's top edge.
	if popover.HasText("folder") {
		t.Fatalf("the popover drew a folder eyebrow: %q", popover.Texts())
	}

	// The chrome that differs: the popover is placed beside its trigger and
	// the card inside it starts at the popover's inset.
	box, ok := popover.Find(i18n.LinkPreviewTitle())
	if !ok {
		t.Fatal("popover chrome is missing")
	}
	want := linkpreview.Place(viewport, anchor, cardW, cardH)
	if abs32(box.X-want.X) > 0.5 || abs32(box.Y-want.Y) > 0.5 ||
		abs32(box.W-want.W) > 0.5 || abs32(box.H-want.H) > 0.5 {
		t.Fatalf("popover at %+v, want %+v", box, want)
	}
	gridCard, ok := grid.Find("Vault title")
	if !ok {
		t.Fatal("grid card has no accessible box")
	}
	if abs32(gridCard.X-box.X) < 1 && abs32(gridCard.Y-box.Y) < 1 {
		t.Fatalf("popover and grid card share a position: %+v", box)
	}
	// Each surface insets the note from its own edge; the popover spends
	// more on the sides by design (24 DIP against the grid's width-derived
	// 18 here), while the scrollbar sits in the card padding on both.
	gridPad := gridRects[0].X - gridCard.X - previewcard.Inset(previewcard.GridSurface)
	if want := previewcard.ContentPaddingFor(cardW); abs32(gridPad-want) > 0.5 {
		t.Fatalf("grid note starts %.1f DIPs inside the card, want %.1f", gridPad, want)
	}
	popPad := popRects[0].X - box.X - 1 - previewcard.DefaultCardPadding
	if abs32(popPad-24) > 0.5 {
		t.Fatalf("popover note starts %.1f DIPs inside the card, want 24", popPad)
	}
}
