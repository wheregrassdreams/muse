package peek

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// TestCaptureExpandControl writes the hover popover's card at 2x in both
// appearances, with the expand control resting and under the pointer:
//
//	PREVIEW_BUTTON_CAPTURE=/tmp/preview-button \
//	  go test ./internal/ui/preview/peek/ -run TestCaptureExpandControl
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
		// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
		model := ViewModel{
			Title: "Rendering Notes", Body: body,
			Width: 418, Height: 458, CardPadding: 3,
			ContentPaddingX: 24, ContentPaddingY: 18,
			TypeRamp: TypeRamp{Body: 14.4, Title: 20.16, Meta: 10.368, Footer: 10.368},
			Density:  CardDensity, Images: CardImages,
			Dark: dark,
			Scroll: Scroll{
				Enabled: true, Scrollbar: true, EdgeFade: 22,
				State: ui.NewScrollState(),
			},
			Geometry: &geom, Measure: func(l Layout) { layout = l },
			OnExpand: func() {}, ExpandLabel: "Expand",
		}
		tester := ui.NewTester(func() {
			ui.Column().Style(s.Padding(30)).Children(func() {
				// TODO(mygo 1.0): .Background(theme.Paper(dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(theme.PaperBorder(dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(420), s.Height(460), s.Radius(14), s.Background(theme.Paper(dark)), s.BorderWidth(1), s.BorderColor(theme.PaperBorder(dark)), s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 30, Spread: -6, Color: s.RGBA(0, 0, 0, 0.22)}), s.Overflow(s.Clip)).
					Children(func() {
						Render(model)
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
		tester.MoveTo(ui.Point{X: over.X + 10, Y: over.Y + 10})
		tester.Advance(150 * time.Millisecond)
		tester.Frame()
		tester.Frame()
		writeCardCapture(t, filepath.Join(out, "preview-card-"+appearance+"-rest.png"), tester.Image())

		field, ok := tester.Find("Expand")
		if !ok {
			t.Fatalf("%s: expand control missing", appearance)
		}
		tester.MoveTo(ui.Point{X: field.X + field.W/2, Y: field.Y + field.H/2})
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
