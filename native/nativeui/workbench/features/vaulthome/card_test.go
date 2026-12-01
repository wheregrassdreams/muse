package vaulthome

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	markdownui "muse/nativeui/workbench/framework/markdown"
	"muse/nativeui/workbench/framework/previewcard"
)

// eyebrowNote is a note with a leading H1, so the card's title is the heading
// itself and a folder eyebrow would be the only row above it.
func eyebrowNote(paragraphs int) *markdownui.Doc {
	paragraph := "A paragraph that says enough to fill a line of a card and then some more words to wrap."
	return markdownui.Parse("# Atlas\n\n" + strings.Repeat(paragraph+"\n\n", paragraphs))
}

// typedCard is the same note in a folder, as the collection home builds it
// when the note has a type; untypedCard names no folder.
func typedCard(doc *markdownui.Doc) Card {
	return Card{Path: "Projects/Atlas.md", Title: "Atlas note", Meta: "Projects", Doc: doc}
}

func untypedCard(doc *markdownui.Doc) Card {
	return Card{Path: "Atlas.md", Title: "Atlas note", Doc: doc}
}

// TestTypedCardStartsWithItsTitle: the collection card no longer draws the
// note's folder. The ink above the title is the paper's alone, and it is the
// ink of an untyped card's, so a typed and an untyped card look the same at
// the top.
func TestTypedCardStartsWithItsTitle(t *testing.T) {
	const width = float32(330)
	doc := eyebrowNote(1)
	typed, untyped := typedCard(doc), untypedCard(doc)

	shot := func(card Card) *ui.Tester {
		height := cardHeight(card, width)
		tester := ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Padding(40).Children(func() {
				noteCard(c, card, false, width, height, nil, nil)
			})
		}, int(width)+80, int(height)+80)
		for i := 0; i < 2; i++ {
			tester.Frame()
		}
		return tester
	}
	typedShot, untypedShot := shot(typed), shot(untyped)

	if typedShot.HasText("Projects") {
		t.Fatalf("the typed card drew its folder: %q", typedShot.Texts())
	}
	titleOf := func(tester *ui.Tester) (ui.Rect, ui.Rect) {
		card, ok := tester.Find(typed.Title)
		if !ok {
			t.Fatalf("no card box: %q", tester.Texts())
		}
		title, ok := tester.Find("Atlas")
		if !ok {
			t.Fatalf("no title text: %q", tester.Texts())
		}
		return card, title
	}
	typedBox, typedTitle := titleOf(typedShot)
	_, untypedTitle := titleOf(untypedShot)
	if abs32(typedTitle.Y-untypedTitle.Y) > 0.5 {
		t.Fatalf("typed title starts at y=%.1f, untyped at y=%.1f", typedTitle.Y, untypedTitle.Y)
	}

	// Every pixel above the title is the paper in both cards: an eyebrow row
	// would leave ink of its own there.
	img, other := typedShot.Image(), untypedShot.Image()
	if img.Bounds() != other.Bounds() {
		t.Fatalf("the two shots are not the same size: %v and %v", img.Bounds(), other.Bounds())
	}
	for y := int(typedBox.Y); y < int(typedTitle.Y); y++ {
		for x := int(typedBox.X); x < int(typedBox.X+typedBox.W); x++ {
			if img.RGBAAt(x, y) != other.RGBAAt(x, y) {
				t.Fatalf("typed card differs from untyped at (%d,%d): %v against %v",
					x, y, img.RGBAAt(x, y), other.RGBAAt(x, y))
			}
		}
	}
}

// TestCardHeightMatchesTheDrawnPreview: the masonry's estimate follows the
// ink. A note long enough to stand above the sheet's floor is measured, so a
// stale eyebrow row in the estimate would show as a card that does not cover
// its own room.
func TestCardHeightMatchesTheDrawnPreview(t *testing.T) {
	const width = float32(330)
	doc := eyebrowNote(11)
	typed, untyped := typedCard(doc), untypedCard(doc)
	height := cardHeight(typed, width)
	if got := cardHeight(untyped, width); got != height {
		t.Fatalf("typed card reserves %.1f, untyped %.1f", height, got)
	}

	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(40).Children(func() {
			noteCard(c, typed, false, width, height, nil, nil)
		})
	}, int(width)+80, int(height)+200)
	for i := 0; i < 2; i++ {
		tester.Frame()
	}
	box, ok := tester.Find(typed.Title)
	if !ok {
		t.Fatalf("no card box: %q", tester.Texts())
	}
	if abs32(box.H-height) > 2 {
		t.Fatalf("card draws %.1f tall, its estimate is %.1f", box.H, height)
	}

	// The estimate is the room the preview's own layout takes, so the card
	// and its measurement cannot ask for different sheets.
	if drawn := drawnPreviewHeight(t, typed, width); abs32(drawn-height) > 2 {
		t.Fatalf("card reserves %.1f, its preview lays out at %.1f", height, drawn)
	}
}

// drawnPreviewHeight renders the card's preview with no fixed height and
// returns the room it takes, so the estimate can be held against real layout.
func drawnPreviewHeight(t *testing.T, card Card, width float32) float32 {
	t.Helper()
	model := cardPreview(card, width)
	var geom previewcard.Geometry
	var got float32
	model.Geometry = &geom
	model.Measure = func(l previewcard.Layout) { got = l.Card.H }
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(width).Children(func() { previewcard.Render(c, model) })
	}, int(width)+40, 1200)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	return got
}
