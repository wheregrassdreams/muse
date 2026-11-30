package vaulthome

import (
	"testing"

	"github.com/egoist/mygo/ui"
	markdownui "muse/nativeui/workbench/framework/markdown"
	"muse/nativeui/workbench/framework/previewcard"
)

// estimateDocs are the note shapes whose proportions the card height has to
// get right: a table wants room for its rows, an image and a diagram want
// their bands, and prose wants its lines.
func estimateDocs(t *testing.T) map[string]*markdownui.Doc {
	t.Helper()
	return map[string]*markdownui.Doc{
		"prose": markdownui.Parse("# A note\n\nA paragraph that says enough to fill a line of a card and then some.\n"),
		"table": markdownui.Parse(`# Table

| Concept | Where it lives | What it decides | Owner | Cadence | Notes |
| --- | --- | --- | --- | --- | --- |
| Preview metrics | notepreview | Every block's size | Design systems | On every card | Must not be edited |
| Table layout | markdown | Column widths | Renderer | Continuously | Wraps long cells |
`),
		"math":    markdownui.Parse("# Formula\n\n$$\\int_{-\\infty}^{\\infty} e^{-x^2}\\,dx = \\sqrt{\\pi}$$\n"),
		"diagram": markdownui.Parse("# Diagram\n\n```mermaid\nflowchart TD\n  A[Start] --> B{Is it wide?}\n  B -->|yes| C[Scale]\n  B -->|no| D[Keep]\n  C --> E[Draw]\n  D --> E\n```\n"),
		"long": markdownui.Parse("# Long\n\n" +
			"A paragraph that keeps going for a while, because a note with many lines is the common case and the card has to stop it somewhere.\n\n" +
			"A second paragraph, still going, to make sure the height estimate has more than one block to walk here.\n\n" +
			"A third paragraph reaches past the card's foot and the estimate must not keep walking the whole note.\n\n" +
			"A fourth paragraph that no card can show before its own paper ends.\n"),
	}
}

func TestCardHeightHasASheetShape(t *testing.T) {
	for name, doc := range estimateDocs(t) {
		for _, width := range []float32{150, 180, 230, 330, 460} {
			h := cardHeight(Card{Path: name + ".md", Title: name, Doc: doc}, width)
			if h < width*1.15-0.01 || h > width/cardA4+0.01 {
				t.Fatalf("%s at %.0f: card height %.1f outside [%.1f, %.1f]",
					name, width, h, width*1.15, width/cardA4)
			}
		}
	}
}

// cardModel is the card the grid draws, at a column width.
func cardModel(card Card, width float32) previewcard.ViewModel {
	opts := previewcard.ViewModel{
		Eyebrow: card.Meta, Title: card.Title, Body: card.Doc,
		Width: width, Density: previewcard.CardDensity, Images: previewcard.CardImages,
	}
	if width > 0 {
		opts.MaxHeight = width/cardA4 - 2*previewcard.Inset(previewcard.GridSurface)
	}
	return opts
}

func TestCardHeightComesFromThePreviewMetrics(t *testing.T) {
	for name, doc := range estimateDocs(t) {
		for _, width := range []float32{180, 240, 330, 460} {
			card := Card{Path: name + ".md", Title: name, Doc: doc}
			want := min(max(previewcard.EstimateHeight(cardModel(card, width)), width*1.15), width/cardA4)
			got := cardHeight(card, width)
			if abs32(got-want) > 0.01 {
				t.Fatalf("%s at %.0f: card height %.1f, the card estimate says %.1f", name, width, got, want)
			}
		}
	}
}

// previewHeight renders the same card the grid draws, sized to its content,
// and returns how tall it actually is.
func previewHeight(t *testing.T, card Card, width float32) float32 {
	t.Helper()
	model := cardModel(card, width)
	var geom previewcard.Geometry
	var got float32
	model.Geometry = &geom
	model.Measure = func(l previewcard.Layout) { got = l.Card.H }
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(width).Children(func() { previewcard.Render(c, model) })
	}, int(width)+40, 1600)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	return got
}

// TestCardRoomCoversWhatThePreviewDraws is the card/overview contract: when
// the note fits a sheet, the card's content room is at least what the
// preview actually lays out, within the metric model's tolerance. When it
// does not fit, the card is the full sheet and the preview clips at its
// foot, as a note longer than its card always did.
// TestCardRoomCoversWhatThePreviewDraws is the card/overview contract: the
// height the masonry reserves is the height the card draws, whether the note
// fits a sheet or is cut at it.
func TestCardRoomCoversWhatThePreviewDraws(t *testing.T) {
	for name, doc := range estimateDocs(t) {
		for _, width := range []float32{240, 330, 460} {
			card := Card{Path: name + ".md", Title: name, Doc: doc}
			reserved := cardHeight(card, width)
			need := previewHeight(t, card, width)
			want := min(max(need, width*1.15), width/cardA4)
			if abs32(reserved-want) > 2 {
				t.Fatalf("%s at %.0f: card reserves %.1f, needs %.1f (sheet %.1f..%.1f)",
					name, width, reserved, need, width*1.15, width/cardA4)
			}
		}
	}
}

func TestGridSlotUsesTheCardHeight(t *testing.T) {
	cards := make([]Card, 0, 8)
	for name, doc := range estimateDocs(t) {
		cards = append(cards, Card{Path: name + ".md", Title: name, Doc: doc})
	}
	slots, cardW, _ := gridLayout(cards, 852)
	for i, slot := range slots {
		want := cardHeight(cards[i], cardW)
		if slot.h != want {
			t.Fatalf("card %d slot is %.1f tall, cardHeight says %.1f", i, slot.h, want)
		}
	}
	// The stateful walk caches the same heights and must agree with it.
	l := buildLayout(t, cards, 852, 0)
	for i, slot := range l.materialize(cards) {
		if slot.h != slots[i].h {
			t.Fatalf("cached layout card %d is %.1f tall, gridLayout says %.1f", i, slot.h, slots[i].h)
		}
	}
}
