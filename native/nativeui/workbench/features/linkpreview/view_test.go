package linkpreview

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"muse/locales"
	"muse/markdown"
	markdownui "muse/nativeui/workbench/framework/markdown"
	"muse/nativeui/workbench/framework/previewcard"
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
		{"short", ui.Rect{W: 800, H: 420}, ui.Rect{Y: 300, W: 92, H: 24}, false, 284},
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
				if gap := card.Y - (tc.anchor.Y + tc.anchor.H); gap != 8 {
					t.Fatalf("card starts %.1f below the line, want the 8 DIP gap", gap)
				}
			} else if gap := tc.anchor.Y - (card.Y + card.H); gap != 8 {
				t.Fatalf("card ends %.1f above the line, want the 8 DIP gap", gap)
			}
			if card.X < tc.viewport.X+8 || card.X+card.W > tc.viewport.X+tc.viewport.W-8 {
				t.Fatalf("card %+v escaped the window horizontally", card)
			}
		})
	}
}

// TestMarkdownPreviewBodyIsSlightlySmallerThanThePage: a preview reads a
// little smaller than the page it previews, never larger, whatever the
// editor's body size is.
func TestMarkdownPreviewBodyIsSlightlySmallerThanThePage(t *testing.T) {
	for _, editorBody := range []float32{15, 16, 21} {
		model := ViewModel{
			Kind: Markdown, Title: "Target note", Path: "folder/target.md",
			Viewport: ui.Rect{W: 800, H: 700}, Anchor: ui.Rect{X: 40, Y: 40, W: 80, H: 20},
			MarkdownOptions: markdownui.Options{BodyFontSize: editorBody},
			Document:        markdown.Parse("# Target note\n\nBody text.\n"),
		}
		card := markdownPreviewModel(model, ui.Rect{W: popoverWidth, H: popoverHeight}, false, nil)
		ratio := card.BodySize() / editorBody
		if ratio < 0.85 || ratio > 0.95 {
			t.Fatalf("popover body %.2f DIP is %.3f of the editor's %.1f DIP", card.BodySize(), ratio, editorBody)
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

// TestMarkdownPreviewTypeRampGolden pins the popover's whole type ladder, so
// a change to the ramp cannot drift silently: the body follows the page, the
// title and meta follow the body, the card's headings follow the body's card
// ratios, and the drawn line pitch follows the body's leading.
func TestMarkdownPreviewTypeRampGolden(t *testing.T) {
	cases := []struct {
		editor                       float32
		body, title, meta, pitch     float32
		heading1, heading2, heading3 float32
	}{
		// body 0.9 x page; title 1.4 x body; meta 0.72 x body; pitch 1.4 x body;
		// H1 1.8 x body and H2 1.45 x body inside the card.
		{15, 13.5, 18.9, 9.72, 18.9, 24.3, 19.575, 16.875},
		{16, 14.4, 20.16, 10.368, 20.16, 25.92, 20.88, 18.0},
		{21, 18.9, 26.46, 13.608, 26.46, 34.02, 27.405, 23.625},
	}
	for _, tc := range cases {
		model := ViewModel{
			Kind: Markdown, Title: "Target note", Path: "folder/target.md",
			Viewport: ui.Rect{W: 1280, H: 860}, Anchor: ui.Rect{X: 40, Y: 40, W: 80, H: 20},
			MarkdownOptions: markdownui.Options{BodyFontSize: tc.editor},
			// No leading H1, so the card draws its own title at the ramp.
			Document: markdown.Parse("Body text.\n"),
		}
		card := markdownPreviewModel(model, ui.Rect{W: popoverWidth, H: popoverHeight}, false, nil)
		got := []struct {
			name string
			val  float32
			want float32
		}{
			{"body", card.BodySize(), tc.body},
			{"title", card.TitleSize(), tc.title},
			{"meta", card.MetaSize(), tc.meta},
			{"footer", card.FooterSize(), tc.meta},
			{"pitch", card.BodySize() * previewcard.CardDensity.LineHeight, tc.pitch},
			{"H1", card.HeadingSize(1), tc.heading1},
			{"H2", card.HeadingSize(2), tc.heading2},
			{"H3", card.HeadingSize(3), tc.heading3},
		}
		for _, size := range got {
			if math.Abs(float64(size.val-size.want)) > 0.0005 {
				t.Fatalf("editor %.0f DIP: %s %.4f DIP, want %.4f DIP", tc.editor, size.name, size.val, size.want)
			}
		}
		t.Logf("editor %.0f DIP -> body %.2f title %.2f meta %.2f pitch %.2f H1 %.2f H2 %.2f",
			tc.editor, tc.body, tc.title, tc.meta, tc.pitch, tc.heading1, tc.heading2)
	}
}

// TestMarkdownPreviewCardRectInANormalWindow: the popover is a fixed,
// comfortable sheet at the roomier side of the trigger, never the window.
func TestMarkdownPreviewCardRectInANormalWindow(t *testing.T) {
	viewport := ui.Rect{W: 1280, H: 860}
	anchor := ui.Rect{X: 300, Y: 200, W: 160, H: 22}
	model := ViewModel{
		Kind: Markdown, Title: "Target note", Path: "folder/target.md",
		Viewport: viewport, Anchor: anchor,
		MarkdownOptions: markdownui.Options{BodyFontSize: 16},
		Document:        markdown.Parse("# Target note\n\nBody text.\n"),
	}
	tester := ui.NewTester(func(c *ui.Context) { Render(c, model, nil) }, int(viewport.W), int(viewport.H))
	tester.Frame()
	card, ok := tester.Find(locales.LinkPreviewTitle())
	if !ok {
		t.Fatalf("popover card missing: %q", tester.Texts())
	}
	// The gap is 8 DIP below the trigger line; the width and height are the
	// card's own, not the window's.
	want := ui.Rect{X: 300, Y: 230, W: popoverWidth, H: popoverHeight}
	if card != want {
		t.Fatalf("popover card %+v, want %+v", card, want)
	}
	if card.W >= viewport.W || card.H >= viewport.H {
		t.Fatalf("popover card %+v is the window's size", card)
	}
}

// TestPreviewStaysOpenAcrossTheGap: leaving the trigger for the card crosses
// room that belongs to neither, so the preview stays open along that path,
// closes once the pointer is far to its side, and keeps its leave grace.
func TestPreviewStaysOpenAcrossTheGap(t *testing.T) {
	controller := NewController(ControllerOptions{Ports: Ports{
		ResolveNote: func(target string) (NoteTarget, bool) {
			return NoteTarget{Title: "Target", Path: "Target.md", Source: "Preview body"}, target == "Target"
		},
		Anchor: func(_ *ui.Context, snapshot Snapshot) ui.Rect { return snapshot.LinkBounds },
	}})
	anchor := ui.Rect{X: 560, Y: 220, W: 140, H: 20}
	controller.Hover("Target", anchor.X, anchor.Y, anchor)
	tester := ui.NewTester(func(c *ui.Context) { controller.Render(c) }, 1280, 860)
	tester.Frame()
	time.Sleep(DwellDelay + 10*time.Millisecond)
	tester.Frame()
	card, ok := tester.Find(locales.LinkPreviewTitle())
	if !ok {
		t.Fatalf("preview did not render: %q", tester.Texts())
	}
	if !controller.IsOpen() {
		t.Fatal("preview closed while the trigger was hovered")
	}

	// The pointer leaves the link; the card stays drawn through the grace,
	// so it can be crossed to.
	controller.Hover("", 0, 0, ui.Rect{})
	tester.Frame()
	if !controller.IsOpen() || !tester.HasText("Preview body") {
		t.Fatal("the preview vanished when the pointer left the trigger")
	}

	// Every point on the straight path from the trigger's nearest corner to
	// the card's nearest corner keeps it open, including no-man's land.
	ax, ay := nearestCorner(anchor, card)
	bx, by := nearestCorner(card, anchor)
	for _, at := range []float64{0.15, 0.5, 0.85} {
		x, y := float32(float64(ax)+at*float64(bx-ax)), float32(float64(ay)+at*float64(by-ay))
		if anchor.Contains(x, y) {
			// A point still on the trigger is the host's own hover.
			controller.Hover("Target", x, y, anchor)
		}
		tester.Move(x, y)
		tester.Frame()
		time.Sleep(LeaveDelay + 20*time.Millisecond)
		tester.Frame()
		if !controller.IsOpen() {
			t.Fatalf("preview closed at (%.1f, %.1f), on the way to the card", x, y)
		}
	}

	// Far to the side of that corridor it closes, after the grace.
	mx, my := (ax+bx)/2, (ay+by)/2
	tester.Move(mx+300, my-120)
	tester.Frame()
	time.Sleep(LeaveDelay + 20*time.Millisecond)
	tester.Frame()
	if controller.IsOpen() {
		t.Fatalf("preview stayed open at a point far from the corridor (%.1f, %.1f)", mx+300, my-120)
	}
}
