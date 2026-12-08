package vaulthome

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	markdownui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/markdown"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/previewcard"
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
				noteCard(c, card, false, width, height, nil, false, true, nil)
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
			noteCard(c, typed, false, width, height, nil, false, true, nil)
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
	// The card the grid paints is the paper card. Reading the surface from
	// the model the estimate uses cannot hide a bare estimate: the two must
	// be the same card.
	model.Surface = previewcard.GridSurface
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

// drawnCardHeight renders the card as the grid draws it, pinned to its slot,
// and returns the paper rect it paints.
func drawnCardHeight(t *testing.T, card Card, width, height float32) float32 {
	t.Helper()
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(40).Children(func() {
			noteCard(c, card, false, width, height, nil, false, true, nil)
		})
	}, int(width)+80, int(height)+200)
	for i := 0; i < 2; i++ {
		tester.Frame()
	}
	box, ok := tester.Find(card.Title)
	if !ok {
		t.Fatalf("%s: no card box: %q", card.Title, tester.Texts())
	}
	return box.H
}

// TestCardReservationMatchesTheDrawnPaper holds the room the masonry reserves
// to the card the grid paints, at the columns a note is actually shown in. A
// long note is cut at the sheet's height, so its paper is that height; a
// short one keeps the sheet's floor, and the card is the floor with its note
// inside. Either way the reservation and the drawn paper are the same card,
// because cardPreview — paper inset included — is both.
func TestCardReservationMatchesTheDrawnPaper(t *testing.T) {
	for _, width := range []float32{330, 240} {
		for _, paragraphs := range []int{11, 1} {
			for _, typed := range []bool{true, false} {
				card := untypedCard(eyebrowNote(paragraphs))
				if typed {
					card = typedCard(eyebrowNote(paragraphs))
				}
				name := fmt.Sprintf("%.0f/paras=%d/typed=%v", width, paragraphs, typed)
				// The reservation is measured on the card's own paper. A
				// model without the surface is a different card, which is
				// exactly the bug this test exists for.
				if model := cardPreview(card, width); model.Surface != previewcard.GridSurface {
					t.Fatalf("%s: the estimate model's surface is %+v, not the grid's paper", name, model.Surface)
				}
				reserved := cardHeight(card, width)
				// What the same model lays out when it is not pinned to a
				// slot: the note's own demand, clipped at the sheet's cap.
				natural := drawnPreviewHeight(t, card, width)
				want := min(max(natural, width*1.15), width/cardA4)
				if abs32(reserved-want) > 2 {
					t.Fatalf("%s: reserves %.1f, the sheet's layout is %.1f (natural %.1f, floor %.1f, cap %.1f)",
						name, reserved, want, natural, width*1.15, width/cardA4)
				}
				// A reservation shorter than the note's own layout is the
				// bug: the paper would have to clip at its foot.
				if natural > reserved+2 {
					t.Fatalf("%s: reserves %.1f, its preview needs %.1f", name, reserved, natural)
				}
				// And the drawn card is exactly the slot it was given.
				if drawn := drawnCardHeight(t, card, width, reserved); abs32(drawn-reserved) > 2 {
					t.Fatalf("%s: draws %.1f, reserves %.1f", name, drawn, reserved)
				}
			}
		}
	}
}

// TestCardSheetSizesArePinned records the sizes the sheet rules now produce,
// so a later estimate cannot quietly grow or shrink a card. The long 330
// note was the case the bare model reserved 402.4 for while its paper laid
// out 446.4: the 44 DIP the paper inset and reading padding take are now in
// the reservation, and the drawn card is 44 DIP taller. The short notes sit
// on the floor, as before.
func TestCardSheetSizesArePinned(t *testing.T) {
	cases := []struct {
		width      float32
		paragraphs int
		want       float32
	}{
		{330, 11, 438.85}, // the note's paper, above the floor (re-pinned after the committed ramp change)
		{330, 1, 379.5},   // the sheet floor: 1.15 * width
		{240, 11, 339.42}, // the sheet cap: width / A4
		{240, 1, 276.0},   // the sheet floor
	}
	for _, tc := range cases {
		doc := eyebrowNote(tc.paragraphs)
		typed, untyped := typedCard(doc), untypedCard(doc)
		got := cardHeight(typed, tc.width)
		if abs32(got-tc.want) > 0.5 {
			t.Fatalf("%.0f/paras=%d: card is %.2f tall, pinned %.2f", tc.width, tc.paragraphs, got, tc.want)
		}
		if other := cardHeight(untyped, tc.width); other != got {
			t.Fatalf("%.0f/paras=%d: typed card is %.2f tall, untyped %.2f", tc.width, tc.paragraphs, got, other)
		}
		if drawn := drawnCardHeight(t, typed, tc.width, got); abs32(drawn-got) > 2 {
			t.Fatalf("%.0f/paras=%d: draws %.2f, pinned %.2f", tc.width, tc.paragraphs, drawn, got)
		}
	}
}
