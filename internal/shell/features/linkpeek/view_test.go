package linkpeek

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/testutil/scrollcheck"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"github.com/wheregrassdreams/tarn/internal/ui/popup"
	"github.com/wheregrassdreams/tarn/internal/ui/preview/peek"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	"github.com/wheregrassdreams/tarn/markdown/render"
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
		imagePath:  "/vault/Attachments/photo.png",
		imageAsset: &markdownui.ImageAsset{}, imageBitmap: &ui.Bitmap{},
	}
	previewState.ensureMachine().Update(time.Now(), popup.HoverInput{Target: "Attachments/photo.png", Valid: true})
	previewState.Clear()
	if previewState.Target() != "" || previewState.ImagePath() != "" || previewState.HasImageAsset() || previewState.ImageBitmap() != nil {
		t.Fatalf("cleared preview retained image state: %+v", previewState)
	}

	previewState = state{imagePath: "/vault/Attachments/photo.png", imageAsset: &markdownui.ImageAsset{}, imageBitmap: &ui.Bitmap{}}
	previewState.Hover("Notes/Photo", popup.Anchor{Note: "Source.md", From: 0, To: 1}, time.Now())
	previewState.Hover("Projects/Target", popup.Anchor{Note: "Source.md", From: 1, To: 2}, time.Now().Add(time.Millisecond))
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
	tester := ui.NewTester(func() {
		Render(model, nil)
	}, 700, 500)
	tester.Frame()
	if !tester.HasText("Preview heading") || !tester.HasText("Preview body.") {
		t.Fatalf("Markdown preview is missing its heading or rendered body: %q", tester.Texts())
	}
	if tester.HasText("Target note") {
		t.Fatalf("Markdown preview duplicated the note title above its H1: %q", tester.Texts())
	}
	// The card opens on the note itself: no folder eyebrow line, so the
	// heading takes the reading pad's top edge rather than sitting under a
	// meta row. The H1 is still the card's title, never repeated above it.
	if tester.HasText("folder") {
		t.Fatalf("Markdown preview still draws a folder eyebrow: %q", tester.Texts())
	}
	heading, ok := tester.Find("Preview heading")
	if !ok {
		t.Fatalf("Markdown preview heading missing: %q", tester.Texts())
	}
	card, ok := tester.Find(i18n.LinkPreviewTitle())
	if !ok {
		t.Fatalf("popover missing: %q", tester.Texts())
	}
	// Popover border 1 + card padding 3 + reading padding 18.
	if top := heading.Y - (card.Y + 1); math.Abs(float64(top-21)) > 0.6 {
		t.Fatalf("the heading starts %.1f DIPs below the card's edge, want the 21 DIP top pad (no eyebrow row)", top)
	}
}

func TestImagePreviewDispatchesHoverTransitions(t *testing.T) {
	model := ViewModel{Kind: Image, Path: "/vault/photo.png", Viewport: ui.Rect{W: 600, H: 400}, Anchor: ui.Rect{X: 30, Y: 20, W: 50, H: 20}, Width: 280, Height: 220}
	var actions []Action
	tester := ui.NewTester(func() {
		Render(model, func(action Action) {
			actions = append(actions, action)
			if action.Kind == HoverChanged {
				model.OverlayHovered = action.Hovered
			}
		})
	}, 600, 400)
	tester.Frame()
	if !tester.HasText(i18n.ImagePreviewUnavailable()) {
		t.Fatalf("missing image state not rendered: %q", tester.Texts())
	}
	box, ok := tester.Find(i18n.ImageLinkPreviewTitle())
	if !ok {
		t.Fatal("image preview card missing")
	}
	tester.MoveTo(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
	tester.Frame()
	if len(actions) != 1 || actions[0].Kind != HoverChanged || !actions[0].Hovered {
		t.Fatalf("hover enter actions = %+v", actions)
	}
	model.OverlayHovered = true
	tester.MoveTo(ui.Point{X: 590, Y: 390})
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
	tester := ui.NewTester(func() { Render(model, nil) }, 700, 500)
	tester.Frame()
	card, ok := tester.Find(i18n.LinkPreviewTitle())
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
			{"pitch", card.BodySize() * peek.CardDensity.LineHeight, tc.pitch},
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
	tester := ui.NewTester(func() { Render(model, nil) }, viewport.W, viewport.H)
	tester.Frame()
	card, ok := tester.Find(i18n.LinkPreviewTitle())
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
	anchor := ui.Rect{X: 560, Y: 220, W: 140, H: 20}
	trigger := popup.Anchor{Note: "Target.md", From: 0, To: 6}
	clock := newTestClock()
	controller := NewController(ControllerOptions{Now: clock.Now, Ports: Ports{
		ResolveNote: func(target string) (NoteTarget, bool) {
			return NoteTarget{Title: "Target", Path: "Target.md", Source: "Preview body"}, target == "Target"
		},
		ResolveAnchor: func(popup.Anchor) (ui.Rect, bool) { return anchor, true },
		ContentPane:   func() ui.Rect { return ui.Rect{W: 1280, H: 860} },
	}})
	controller.Hover("Target", trigger)
	tester := ui.NewTester(func() { controller.Render() }, 1280, 860)
	tester.Frame()
	clock.advance(tester, DwellDelay+10*time.Millisecond)
	card, ok := tester.Find(i18n.LinkPreviewTitle())
	if !ok {
		t.Fatalf("preview did not render: %q", tester.Texts())
	}
	if !controller.IsOpen() {
		t.Fatal("preview closed while the trigger was hovered")
	}

	// The pointer leaves the link; the card stays drawn through the grace,
	// so it can be crossed to.
	controller.Hover("", popup.Anchor{})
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
		if anchor.Contains(ui.Point{X: x, Y: y}) {
			// A point still on the trigger is the host's own hover.
			controller.Hover("Target", trigger)
		}
		tester.MoveTo(ui.Point{X: x, Y: y})
		tester.Frame()
		clock.advance(tester, LeaveDelay+20*time.Millisecond)
		if !controller.IsOpen() {
			t.Fatalf("preview closed at (%.1f, %.1f), on the way to the card", x, y)
		}
	}

	// Far to the side of that corridor it closes, after the grace.
	mx, my := (ax+bx)/2, (ay+by)/2
	tester.MoveTo(ui.Point{X: mx + 300, Y: my - 120})
	tester.Frame()
	clock.advance(tester, LeaveDelay+20*time.Millisecond)
	if controller.IsOpen() {
		t.Fatalf("preview stayed open at a point far from the corridor (%.1f, %.1f)", mx+300, my-120)
	}
}

// popoverNote is a note long enough to overflow the popover, written in
// paragraphs that stay on one line at either reading width. Its height — and
// so the scrollbar's thumb — is the same before and after the sides grow.
func popoverNote() *markdown.Doc {
	var source strings.Builder
	for i := 0; i < 80; i++ {
		fmt.Fprintf(&source, "Line %02d of the note.\n\n", i)
	}
	return markdown.Parse(source.String())
}

// scrollbarRect finds the thumb in the card's right gutter: the band the
// window padding, not the reading padding, keeps for it.
func scrollbarRect(img *image.RGBA, card ui.Rect) ui.Rect {
	paper := img.RGBAAt(int(card.X+6), int(card.Y+card.H/2))
	differs := func(c color.RGBA) bool {
		return absInt(int(c.R)-int(paper.R))+absInt(int(c.G)-int(paper.G))+absInt(int(c.B)-int(paper.B)) > 12
	}
	x0, y0, x1, y1 := int(card.X+card.W), int(card.Y+card.H), -1, -1
	for y := int(card.Y) + 4; y < int(card.Y+card.H)-12; y++ {
		for x := int(card.X+card.W) - 10; x <= int(card.X+card.W)-4; x++ {
			if differs(img.RGBAAt(x, y)) {
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
			}
		}
	}
	if x1 < 0 {
		return ui.Rect{}
	}
	return ui.Rect{X: float32(x0), Y: float32(y0), W: float32(x1 - x0 + 1), H: float32(y1 - y0 + 1)}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestPopoverReadingPaddingAndScrollbar: the popover spends 24 DIP on its
// side reading padding (18 above and below), so a 418 DIP card's text column
// is 364 DIP, while the scrollbar keeps the rect it had with the old 18 DIP
// padding: it is placed by the card padding, not the reading padding.
func TestPopoverReadingPaddingAndScrollbar(t *testing.T) {
	const viewW, viewH = 1280.0, 860.0
	var indicator scrollbar.Indicator
	scroll := ui.NewScrollState()
	geometry := &peek.Geometry{}
	model := ViewModel{
		Kind: Markdown, Title: "Target note", Path: "folder/target.md",
		Viewport: ui.Rect{W: viewW, H: viewH}, Anchor: ui.Rect{X: 300, Y: 200, W: 160, H: 22},
		MarkdownOptions: markdownui.Options{BodyFontSize: 16},
		Scroll:          scroll, Indicator: &indicator, Geometry: geometry, Document: popoverNote(),
	}
	tester := ui.NewTester(func() { Render(model, nil) }, viewW, viewH)
	tester.Frame()
	box, ok := tester.Find(i18n.LinkPreviewTitle())
	if !ok {
		t.Fatalf("popover missing: %q", tester.Texts())
	}
	// The card is the popover less its 1 DIP border.
	card := ui.Rect{X: box.X + 1, Y: box.Y + 1, W: box.W - 2, H: box.H - 2}
	title, ok := tester.Find("Target note")
	if !ok {
		t.Fatalf("popover title missing: %q", tester.Texts())
	}
	// 3 DIP of window padding and 24 of reading padding on each side.
	for _, side := range []struct {
		name string
		got  float32
	}{{"left", title.X - card.X}, {"right", card.X + card.W - (title.X + title.W)}} {
		if math.Abs(float64(side.got-27)) > 0.6 {
			t.Fatalf("title is %.1f DIP from the card's %s inner edge, want 27 (3 + 24)", side.got, side.name)
		}
	}
	if math.Abs(float64(title.W-364)) > 0.6 {
		t.Fatalf("title column is %.1f DIP wide, want 364", title.W)
	}

	// The bar belongs to the wheel, not the pointer: rest, hover, one wheel
	// move and the indicator's decay.
	strip := image.Rect(int(card.X+card.W)-12, int(card.Y)+40, int(card.X+card.W)-2, int(card.Y+card.H)-40)
	scrollcheck.Probe(t, tester, ui.Point{X: card.X + card.W/2, Y: card.Y + card.H/2}, strip, func() bool {
		return scroll.Y() > 0
	})
	// One more move, while the bar is in its window, for the geometry.
	tester.Scroll(ui.Point{X: card.X + card.W/2, Y: card.Y + card.H/2}, 0, 120)
	tester.Frame()
	bar := scrollbarRect(tester.Image(), card)
	if bar.W != 6 || bar.H < 90 {
		t.Fatalf("scrollbar %+v, want the theme's 6 DIP thumb in the card's gutter", bar)
	}
	if inset := card.X + card.W - (bar.X + bar.W); math.Abs(float64(inset-3)) > 1 {
		t.Fatalf("scrollbar sits %.1f DIPs inside the card's edge, want the 3 DIP card padding", inset)
	}
	if bar.X < title.X+title.W {
		t.Fatalf("scrollbar %+v starts over the widened text column ending at %.1f", bar, title.X+title.W)
	}
}

// TestPopoverStaysInsideTheContentPane: the placement clamp is the pane, not
// the window. The left-edge case is the regression: with the window clamp the
// card lands at the stale anchor's x=20, over the 268 DIP sidebar.
func TestPopoverStaysInsideTheContentPane(t *testing.T) {
	pane := ui.Rect{X: 268, W: 1012, H: 860}
	cases := []struct {
		name   string
		anchor ui.Rect
		wantX  float32
	}{
		{"left edge", ui.Rect{X: 20, Y: 200, W: 80, H: 20}, pane.X + 8},
		{"foot", ui.Rect{X: 500, Y: 780, W: 80, H: 20}, 500},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model := ViewModel{
				Kind: Markdown, Title: "Target note", Path: "folder/target.md",
				Viewport: pane, Anchor: tc.anchor, Width: popoverWidth, Height: popoverHeight,
				MarkdownOptions: markdownui.Options{BodyFontSize: 16},
				Document:        markdown.Parse("Body text.\n"),
			}
			tester := ui.NewTester(func() { Render(model, nil) }, 1280, 860)
			tester.Frame()
			box, ok := tester.Find(i18n.LinkPreviewTitle())
			if !ok {
				t.Fatalf("popover missing: %q", tester.Texts())
			}
			if box.X < pane.X+8 || box.X+box.W > pane.X+pane.W-8 ||
				box.Y < pane.Y+8 || box.Y+box.H > pane.Y+pane.H-8 {
				t.Fatalf("popover %+v escaped the pane %+v", box, pane)
			}
			if math.Abs(float64(box.X-tc.wantX)) > 0.5 {
				t.Fatalf("popover x %.1f, want %.1f", box.X, tc.wantX)
			}
		})
	}
}

// TestPopoverIsCappedToAShortPane: a pane shorter than the fixed card caps
// its height at paneH - 16 and keeps it between the pane's edge insets.
func TestPopoverIsCappedToAShortPane(t *testing.T) {
	pane := ui.Rect{X: 100, Y: 100, W: 800, H: 120}
	model := ViewModel{
		Kind: Markdown, Title: "Target note", Path: "folder/target.md",
		Viewport: pane, Anchor: ui.Rect{X: 200, Y: 160, W: 80, H: 20},
		MarkdownOptions: markdownui.Options{BodyFontSize: 16},
		Document:        markdown.Parse("Body text.\n"),
	}
	tester := ui.NewTester(func() { Render(model, nil) }, 1280, 860)
	tester.Frame()
	box, ok := tester.Find(i18n.LinkPreviewTitle())
	if !ok {
		t.Fatalf("popover missing: %q", tester.Texts())
	}
	if box.H > pane.H-16+0.01 {
		t.Fatalf("popover is %.1f tall in a %.1f-tall pane; its cap is %.1f", box.H, pane.H, pane.H-16)
	}
	if box.Y < pane.Y+8 || box.Y+box.H > pane.Y+pane.H-8 {
		t.Fatalf("popover %+v escaped the short pane %+v", box, pane)
	}
}

// TestPopoverNarrowsToASplitPane: in a pane narrower than 420 DIP the card
// takes paneW - 16, keeps its 24 DIP reading padding and its type ramp, and
// stays inside the pane.
func TestPopoverNarrowsToASplitPane(t *testing.T) {
	pane := ui.Rect{X: 300, Y: 40, W: 400, H: 700}
	model := ViewModel{
		Kind: Markdown, Title: "Target note", Path: "folder/target.md",
		Viewport: pane, Anchor: ui.Rect{X: 320, Y: 200, W: 80, H: 20},
		MarkdownOptions: markdownui.Options{BodyFontSize: 16},
		Document:        markdown.Parse("Body text.\n"),
	}
	tester := ui.NewTester(func() { Render(model, nil) }, 1280, 860)
	tester.Frame()
	box, ok := tester.Find(i18n.LinkPreviewTitle())
	if !ok {
		t.Fatalf("popover missing: %q", tester.Texts())
	}
	if math.Abs(float64(box.W-384)) > 0.5 {
		t.Fatalf("popover is %.1f wide in a %.1f-wide pane, want 384", box.W, pane.W)
	}
	if box.X < pane.X+8 || box.X+box.W > pane.X+pane.W-8 ||
		box.Y < pane.Y+8 || box.Y+box.H > pane.Y+pane.H-8 {
		t.Fatalf("popover %+v escaped the split pane %+v", box, pane)
	}
	card := markdownPreviewModel(model, box, false, nil)
	if got := card.Width; math.Abs(float64(got-382)) > 0.5 {
		t.Fatalf("card is %.1f wide inside a %.1f popover, want 382", got, box.W)
	}
	if card.ContentPaddingX != 24 || card.ContentPaddingY != 18 {
		t.Fatalf("reading padding %.1fx%.1f, want 24x18", card.ContentPaddingX, card.ContentPaddingY)
	}
	if got := card.BodySize(); math.Abs(float64(got-14.4)) > 0.001 {
		t.Fatalf("body %.2f DIP in the split pane, want 14.4", got)
	}
	title, ok := tester.Find("Target note")
	if !ok {
		t.Fatalf("popover title missing: %q", tester.Texts())
	}
	if got := title.X - (box.X + 1 + 3); math.Abs(float64(got-24)) > 0.6 {
		t.Fatalf("title starts %.1f DIP inside the card's inner edge, want 24", got)
	}
	if math.Abs(float64(title.W-328)) > 0.6 {
		t.Fatalf("title column is %.1f DIP wide, want 328", title.W)
	}
}

// TestControllerClampsToTheContentPane: the controller hands the preview the
// shell's pane, never the window, so a stale anchor left of the sidebar still
// lands in the canvas.
func TestControllerClampsToTheContentPane(t *testing.T) {
	pane := ui.Rect{X: 268, W: 1012, H: 860}
	clock := newTestClock()
	controller := NewController(ControllerOptions{Now: clock.Now, Ports: Ports{
		ResolveNote: func(target string) (NoteTarget, bool) {
			return NoteTarget{Title: "Target", Path: "Target.md", Source: "Preview body"}, target == "Target"
		},
		ResolveAnchor: func(popup.Anchor) (ui.Rect, bool) { return ui.Rect{X: 20, Y: 200, W: 80, H: 20}, true },
		ContentPane:   func() ui.Rect { return pane },
	}})
	controller.Hover("Target", popup.Anchor{Note: "Target.md", From: 0, To: 6})
	tester := ui.NewTester(func() { controller.Render() }, 1280, 860)
	tester.Frame()
	clock.advance(tester, DwellDelay+10*time.Millisecond)
	box, ok := tester.Find(i18n.LinkPreviewTitle())
	if !ok {
		t.Fatalf("preview did not render: %q", tester.Texts())
	}
	if box.X < pane.X+8 {
		t.Fatalf("preview starts at x=%.1f, over the pane's edge at %.1f", box.X, pane.X)
	}
	if box.X+box.W > pane.X+pane.W-8 || box.Y+box.H > pane.Y+pane.H-8 {
		t.Fatalf("preview %+v escaped the pane %+v", box, pane)
	}
}

// TestPreviewNeedsAContentPane: a host that supplies no pane gets no preview.
// There is no window fallback: it would let the card cover the sidebar.
func TestPreviewNeedsAContentPane(t *testing.T) {
	clock := newTestClock()
	controller := NewController(ControllerOptions{Now: clock.Now, Ports: Ports{
		ResolveNote: func(target string) (NoteTarget, bool) {
			return NoteTarget{Title: "Target", Path: "Target.md", Source: "Preview body"}, target == "Target"
		},
		ResolveAnchor: func(popup.Anchor) (ui.Rect, bool) { return ui.Rect{X: 20, Y: 200, W: 80, H: 20}, true },
	}})
	controller.Hover("Target", popup.Anchor{Note: "Target.md", From: 0, To: 6})
	tester := ui.NewTester(func() { controller.Render() }, 1280, 860)
	tester.Frame()
	clock.advance(tester, DwellDelay+10*time.Millisecond)
	if tester.HasText("Preview body") {
		t.Fatalf("preview rendered without a content pane: %q", tester.Texts())
	}
}
