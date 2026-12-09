package previewcard

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	markdownui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/markdown"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// TestCaptureExpandControl writes the hover popover's card at 2x in both
// appearances, with the expand control resting and under the pointer:
//
//	PREVIEW_BUTTON_CAPTURE=/tmp/preview-button \
//	  go test ./nativeui/workbench/framework/previewcard/ -run TestCaptureExpandControl
func TestCaptureExpandControl(t *testing.T) {
	out := os.Getenv("PREVIEW_BUTTON_CAPTURE")
	if out == "" {
		t.Skip("set PREVIEW_BUTTON_CAPTURE to a directory to write captures")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	body := markdownui.Parse(`# Rendering Notes

This note records the rendering choices for Atlas. The architecture
overview's architecture section describes the larger system; this page
focuses on how a note becomes a readable preview.

A document from source to preview

The editor keeps Markdown editable while drawing the result directly in
the document. A small change should update only the affected view, so
long notes remain comfortable to work with.

The preview shows the page as it is drawn, not a reflowed summary.

Passages from the source, a code fence and a picture all keep their place,
so the miniature reads as the note rather than as an excerpt of its prose.

A second section follows the first, and a third after it, because a note
long enough to scroll is the only one that shows the scrollbar's lane.

A hint carries a count, a path and a state, and each of them stays where
the note puts it. Nothing in the miniature is reflowed to fit the card.

The mat around the page is the popover's own paper, so the scrollbar can
live in the card's gutter rather than over the text it scrolls.

One more paragraph gives the note room to continue below the viewport,
which is when the overlay bar appears at the card's trailing edge.`)
	for _, dark := range []bool{false, true} {
		appearance := "light"
		if dark {
			appearance = "dark"
		}
		var geom Geometry
		var layout Layout
		model := ViewModel{
			Title: "Rendering Notes", Body: body,
			Width: 418, Height: 458, CardPadding: 3,
			ContentPaddingX: 24, ContentPaddingY: 18,
			TypeRamp: TypeRamp{Body: 14.4, Title: 20.16, Meta: 10.368, Footer: 10.368},
			Density:  CardDensity, Images: CardImages,
			Dark: dark,
			Scroll: Scroll{
				Enabled: true, Scrollbar: true, EdgeFade: 22,
				State: &ui.ScrollState{},
			},
			Geometry: &geom, Measure: func(l Layout) { layout = l },
			OnExpand: func() {}, ExpandLabel: "Expand",
		}
		tester := ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Padding(30).Children(func() {
				ui.Box(c).Width(420).Height(460).Radius(14).
					Background(theme.Paper(dark)).Border(1, theme.PaperBorder(dark)).
					Shadow(0, 12, 30, -6, ui.RGBA(0, 0, 0, 0.22)).Clip().
					Children(func() {
						Render(c, model)
					})
			})
		}, 480, 520)
		if dark {
			tester.SetDark(true)
		}
		tester.SetScale(2)
		tester.Frame()
		tester.Frame()

		// The card is hovered: the control rests in the card's pad, the
		// pointer nowhere near it. The pointer has to be over the note's
		// text, because the card itself is a transparent box.
		over := layout.Body
		if over.W <= 0 {
			over = layout.Content
		}
		tester.Move(over.X+10, over.Y+10)
		tester.Advance(150 * time.Millisecond)
		tester.Frame()
		tester.Frame()
		writeCardCapture(t, filepath.Join(out, "preview-card-"+appearance+"-rest.png"), tester.Image())

		field, ok := tester.Find("Expand")
		if !ok {
			t.Fatalf("%s: expand control missing", appearance)
		}
		tester.Move(field.X+field.W/2, field.Y+field.H/2)
		tester.Advance(150 * time.Millisecond)
		tester.Frame()
		tester.Frame()
		writeCardCapture(t, filepath.Join(out, "preview-card-"+appearance+"-hover.png"), tester.Image())
	}
}

func writeCardCapture(t *testing.T, path string, img *image.RGBA) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
