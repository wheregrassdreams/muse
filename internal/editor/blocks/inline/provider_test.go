package inlineui

import (
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/editor/provider"
)

// TestRenderWithThemeOverridesPaperAndRadius drives the picker through its
// Theme provider and checks both a custom paper fill and the custom radius.
func TestRenderWithThemeOverridesPaperAndRadius(t *testing.T) {
	render := func(th provider.Theme) *ui.Tester {
		var popup Popup
		popup.Replace("note", 0, 4, suggestions(2))
		viewport := ui.Rect{W: 900, H: 700}
		anchor := Anchor{Token: ui.Rect{X: 100, Y: 100, W: 2, H: 18}}
		frame := popup.Frame()
		// Use the same provider that paints the popup, so the panel geometry
		// and its bounds stay paired.
		popup.SetTheme(th)
		popup.SetBounds(BoundsWith(viewport, anchor, 0, frame.RowCount(), th))
		frame = popup.Frame()
		frame.opened = time.Time{}
		tt := ui.NewTesterWith(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255)))
			RenderWith(frame, nil, th, provider.Text{})
		}, viewport.W, viewport.H, ui.TesterOptions{})
		tt.SetScale(1)
		tt.Frame()
		tt.Frame()
		return tt
	}

	green := color.RGBA{R: 0, G: 200, B: 0, A: 255}
	custom := render(provider.Theme{CardRadius: 2, PaperOverride: green})
	defaults := render(provider.Theme{})

	b := BoundsWith(ui.Rect{W: 900, H: 700}, Anchor{Token: ui.Rect{X: 100, Y: 100, W: 2, H: 18}}, 0, 2, provider.Theme{CardRadius: 2, PaperOverride: green})
	// A point two DIP inside the panel's top-left corner: inside a 2 DIP
	// radius, outside the default 12 DIP corner.
	x, y := int(b.X)+2, int(b.Y)+2
	if got := custom.Image().RGBAAt(x, y); got.R > 40 || got.G < 150 || got.B > 40 {
		t.Fatalf("custom radius/paper pixel = %+v, want the custom green paper at (%d,%d)", got, x, y)
	}
	if got := defaults.Image().RGBAAt(x, y); got.G > 150 && got.R < 40 && got.B < 40 {
		t.Fatalf("default radius pixel = %+v, want the 12 DIP rounded corner not to paint green there", got)
	}
}

// TestRenderWithTextOverridesPickerLabels checks the Text provider reaches the
// popup's accessible panel label, row label and hints.
func TestRenderWithTextOverridesPickerLabels(t *testing.T) {
	var popup Popup
	popup.Replace("note", 0, 4, suggestions(2))
	frame := popup.Frame()
	th := provider.Theme{}
	tx := provider.Text{
		WikiLinkSuggestionsOverride:  "Custom picker name",
		LinkSuggestionLabelOverride:  func(item string) string { return "link:" + item },
		LinkSuggestionMoveOverride:   "Move",
		LinkSuggestionInsertOverride: "Take",
		LinkSuggestionCloseOverride:  "Dismiss",
	}
	viewport := ui.Rect{W: 900, H: 700}
	anchor := Anchor{Token: ui.Rect{X: 100, Y: 100, W: 2, H: 18}}
	popup.SetTheme(th)
	popup.SetBounds(BoundsWith(viewport, anchor, 0, frame.RowCount(), th))
	frame = popup.Frame()
	frame.opened = time.Time{}
	tt := ui.NewTesterWith(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255)))
		RenderWith(frame, nil, th, tx)
	}, viewport.W, viewport.H, ui.TesterOptions{})
	tt.SetScale(1)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("Move") || !tt.HasText("Take") || !tt.HasText("Dismiss") {
		t.Fatalf("custom hint labels missing; texts=%v", tt.Texts())
	}
	if _, ok := tt.AccessNamed("Custom picker name"); !ok {
		t.Fatalf("custom picker accessible label missing; access names=%v", tt.AccessAll())
	}
	found := false
	for _, a := range tt.AccessAll() {
		if a.Name == "link:Projects/Note A.md" {
			found = true
		}
	}
	if !found {
		t.Fatalf("custom row label missing; access=%v", tt.AccessAll())
	}
}
