package linkpreview

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"muse/locales"
	"muse/markdown"
	markdownui "muse/nativeui/workbench/framework/markdown"
)

func TestPlaceKeepsTriggerVisible(t *testing.T) {
	viewport := ui.Rect{W: 800, H: 600}
	link := ui.Rect{X: 650, Y: 130, W: 92, H: 24}
	card := Place(viewport, link, 380, 300)
	if card.X < 0 || card.Y < 0 || card.X+card.W > viewport.W || card.Y+card.H > viewport.H {
		t.Fatalf("preview card escaped viewport: card=%+v viewport=%+v", card, viewport)
	}
	if card.Y < link.Y+link.H && card.Y+card.H > link.Y {
		t.Fatalf("preview card overlaps its trigger: link=%+v card=%+v", link, card)
	}
}

func TestClearReleasesImagePreviewResources(t *testing.T) {
	previewState := state{
		Target: "Attachments/photo.png", imagePath: "/vault/Attachments/photo.png",
		imageAsset: &markdownui.ImageAsset{}, imageBitmap: &ui.Bitmap{},
	}
	previewState.Clear()
	if previewState.Target != "" || previewState.ImagePath() != "" || previewState.HasImageAsset() || previewState.ImageBitmap() != nil {
		t.Fatalf("cleared preview retained image state: %+v", previewState)
	}

	previewState = state{Target: "Attachments/photo.png", imagePath: "/vault/Attachments/photo.png", imageAsset: &markdownui.ImageAsset{}, imageBitmap: &ui.Bitmap{}}
	previewState.Hover("Projects/Target", 1, 2, ui.Rect{}, time.Now(), time.Second)
	if previewState.ImagePath() != "" || previewState.HasImageAsset() || previewState.ImageBitmap() != nil {
		t.Fatalf("changing hover target retained previous image resources: %+v", previewState)
	}
}

func TestMarkdownPreviewRendersTypedDocument(t *testing.T) {
	model := ViewModel{
		Kind: Markdown, Title: "Target note", Path: "folder/target.md",
		Viewport: ui.Rect{W: 700, H: 500}, Anchor: ui.Rect{X: 20, Y: 20, W: 80, H: 20},
		Document: markdown.Parse("# Preview heading\n\nPreview body."),
	}
	tester := ui.NewTester(func(c *ui.Context) {
		Render(c, model, nil)
	}, 700, 500)
	tester.Frame()
	if !tester.HasText("Preview heading") || !tester.HasText("Preview body.") {
		t.Fatalf("Markdown preview is missing its heading or rendered body: %q", tester.Texts())
	}
	if tester.HasText("Target note") {
		t.Fatalf("Markdown preview duplicated the note title above its H1: %q", tester.Texts())
	}
}

func TestImagePreviewDispatchesHoverTransitions(t *testing.T) {
	model := ViewModel{Kind: Image, Path: "/vault/photo.png", Viewport: ui.Rect{W: 600, H: 400}, Anchor: ui.Rect{X: 30, Y: 20, W: 50, H: 20}, Width: 280, Height: 220}
	var actions []Action
	tester := ui.NewTester(func(c *ui.Context) {
		Render(c, model, func(action Action) {
			actions = append(actions, action)
			if action.Kind == HoverChanged {
				model.OverlayHovered = action.Hovered
			}
		})
	}, 600, 400)
	tester.Frame()
	if !tester.HasText(locales.ImagePreviewUnavailable()) {
		t.Fatalf("missing image state not rendered: %q", tester.Texts())
	}
	box, ok := tester.Find(locales.ImageLinkPreviewTitle())
	if !ok {
		t.Fatal("image preview card missing")
	}
	tester.Move(box.X+box.W/2, box.Y+box.H/2)
	tester.Frame()
	if len(actions) != 1 || actions[0].Kind != HoverChanged || !actions[0].Hovered {
		t.Fatalf("hover enter actions = %+v", actions)
	}
	model.OverlayHovered = true
	tester.Move(590, 390)
	tester.Frame()
	if len(actions) != 2 || actions[1].Kind != HoverChanged || actions[1].Hovered {
		t.Fatalf("hover leave actions = %+v", actions)
	}
}

// TestMarkdownPreviewTableFitsTheHoverCard is the wiki preview's side of the
// width contract: the hover shares notepreview, so a table that fits a card
// must fit the hover's content box too.
func TestMarkdownPreviewTableFitsTheHoverCard(t *testing.T) {
	model := ViewModel{
		Kind: Markdown, Title: "Target note", Path: "folder/target.md",
		Viewport: ui.Rect{W: 700, H: 500}, Anchor: ui.Rect{X: 20, Y: 20, W: 80, H: 20},
		Width: 380, Height: 300,
		Document: markdown.Parse(`# Target note

| Concept | Where it lives | What it decides | Owner | Cadence | Notes | Risk | Review | Area | Signal | Cost | Draft |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Preview metrics | notepreview | Every block's size | Design systems | On every card | Must not be edited | Ongoing | Weekly | Layout | Strong | Low | Yes |
| Table layout | markdown | Column widths | Renderer | Continuously | Wraps long cells | Stable | Daily | Render | Clear | Low | No |
`),
	}
	tester := ui.NewTester(func(c *ui.Context) { Render(c, model, nil) }, 700, 500)
	tester.Frame()
	card, ok := tester.Find(locales.LinkPreviewTitle())
	if !ok {
		t.Fatal("hover card missing")
	}
	contentRight := card.X + card.W - 12
	for _, label := range []string{"Draft", "Yes", "No"} {
		r, ok := tester.Find(label)
		if !ok {
			t.Fatalf("last-column text %q is not laid out", label)
		}
		if r.X < card.X || r.X+r.W > contentRight+1 {
			t.Fatalf("%q at %.0f..%.0f, outside the hover's content box %.0f..%.0f",
				label, r.X, r.X+r.W, card.X+12, contentRight)
		}
	}
}

// TestPlaceKeepsTheTriggerLineClear holds the placement rule to the four
// cases it names: the roomier side wins (down on a tie), the card keeps its
// fixed height when a side can hold it, and only a window too short for that
// height compresses it into the roomier side's room.
func TestPlaceKeepsTheTriggerLineClear(t *testing.T) {
	const width, height = 380, 300
	cases := []struct {
		name      string
		viewport  ui.Rect
		anchor    ui.Rect
		wantBelow bool
		wantH     float32
	}{
		// The line sits on the window's middle: equal room, so down.
		{"middle", ui.Rect{W: 800, H: 900}, ui.Rect{Y: 438, W: 92, H: 24}, true, height},
		// Near the top the room below wins.
		{"top", ui.Rect{W: 800, H: 900}, ui.Rect{Y: 40, W: 92, H: 24}, true, height},
		// Near the bottom the room above wins.
		{"bottom", ui.Rect{W: 800, H: 900}, ui.Rect{Y: 820, W: 92, H: 24}, false, height},
		// A short window cannot hold the fixed height: the card takes the
		// roomier side's room.
		{"short", ui.Rect{W: 800, H: 420}, ui.Rect{Y: 300, W: 92, H: 24}, false, 280},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			card := Place(tc.viewport, tc.anchor, width, height)
			if card.H != tc.wantH {
				t.Fatalf("card height %.1f, want %.1f", card.H, tc.wantH)
			}
			if card.Y+card.H > tc.anchor.Y && card.Y < tc.anchor.Y+tc.anchor.H {
				t.Fatalf("card %+v covers the trigger line %+v", card, tc.anchor)
			}
			below := card.Y >= tc.anchor.Y+tc.anchor.H
			if below != tc.wantBelow {
				t.Fatalf("card %+v went below=%v, want %v", card, below, tc.wantBelow)
			}
			if below {
				if gap := card.Y - (tc.anchor.Y + tc.anchor.H); gap != 12 {
					t.Fatalf("card starts %.1f below the line, want the 12 DIP gap", gap)
				}
			} else if gap := tc.anchor.Y - (card.Y + card.H); gap != 12 {
				t.Fatalf("card ends %.1f above the line, want the 12 DIP gap", gap)
			}
			if card.X < tc.viewport.X+8 || card.X+card.W > tc.viewport.X+tc.viewport.W-8 {
				t.Fatalf("card %+v escaped the window horizontally", card)
			}
		})
	}
}

// TestMarkdownPreviewBodyMatchesTheEditorType fixes the popover's scale to
// the document's own: the card draws body text at the editor's size, not the
// card's miniature, so the preview continues the page.
func TestMarkdownPreviewBodyMatchesTheEditorType(t *testing.T) {
	for _, editorBody := range []float32{15, 16, 21} {
		model := ViewModel{
			Kind: Markdown, Title: "Target note", Path: "folder/target.md",
			Viewport: ui.Rect{W: 800, H: 700}, Anchor: ui.Rect{X: 40, Y: 40, W: 80, H: 20},
			Width: 380, Height: 460,
			MarkdownOptions: markdownui.Options{BodyFontSize: editorBody},
			Document:        markdown.Parse("# Target note\n\nBody text.\n"),
		}
		card := markdownPreviewModel(model, ui.Rect{W: 380, H: 460}, false, nil)
		if got := card.BodySize(); math.Abs(float64(got-editorBody)) > 0.5 {
			t.Fatalf("popover body %.1f DIP, editor body %.1f DIP", got, editorBody)
		}
	}
}

// TestMarkdownPreviewExpandReportsTheIntent: the card's affordance only
// reports that the host should open the note on its own.
func TestMarkdownPreviewExpandReportsTheIntent(t *testing.T) {
	var actions []Action
	model := ViewModel{
		Kind: Markdown, Title: "Target note", Path: "folder/target.md",
		Viewport: ui.Rect{W: 800, H: 700}, Anchor: ui.Rect{X: 40, Y: 40, W: 80, H: 20},
		Width: 380, Height: 460,
		Document: markdown.Parse("# Target note\n\nBody text.\n"),
	}
	card := markdownPreviewModel(model, ui.Rect{W: 380, H: 460}, false, func(action Action) {
		actions = append(actions, action)
	})
	if card.OnExpand == nil {
		t.Fatal("the popover card has no expand affordance")
	}
	card.OnExpand()
	if len(actions) != 1 || actions[0].Kind != Expand {
		t.Fatalf("expand reported %+v, want one Expand action", actions)
	}
}

// TestMarkdownPreviewCapsItsChromeNotItsBody: the popover keeps the editor's
// body size, so the note reads like the page, while the card's own title and
// eyebrow stop at the card's ceiling. The title must stay a card's, not the
// 35.2 DIP headline the document scale would make it.
func TestMarkdownPreviewCapsItsChromeNotItsBody(t *testing.T) {
	model := ViewModel{
		Kind: Markdown, Title: "Target note", Path: "folder/target.md",
		Viewport: ui.Rect{W: 800, H: 700}, Anchor: ui.Rect{X: 40, Y: 40, W: 80, H: 20},
		Width: 380, Height: 460,
		// No leading H1, so the card's own title is the one it draws.
		MarkdownOptions: markdownui.Options{BodyFontSize: 16},
		Document:        markdown.Parse("Body text.\n"),
	}
	card := markdownPreviewModel(model, ui.Rect{W: 380, H: 460}, false, nil)
	if got := card.BodySize(); math.Abs(float64(got-16)) > 0.5 {
		t.Fatalf("popover body %.1f DIP, editor body 16 DIP", got)
	}
	if got := card.TitleSize(); math.Abs(float64(got-popoverTitleMax)) > 0.01 {
		t.Fatalf("popover title %.2f DIP, want the %d DIP cap", got, popoverTitleMax)
	}
	if got := card.MetaSize(); got > popoverMetaMax+0.01 {
		t.Fatalf("popover eyebrow %.2f DIP, over the %d DIP cap", got, popoverMetaMax)
	}
}
