package editor

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	uieditor "github.com/egoist/mygo/ui/editor"
)

func TestCoreOptionsMapsThemeAndTextProviders(t *testing.T) {
	green := color.RGBA{R: 0, G: 200, B: 0, A: 255}
	opts := Options{
		Theme: Theme{
			Radius:         14,
			CardRadius:     3,
			BorderWidth:    2,
			Paper:          green,
			HeadingSizes:   [6]float32{44, 32, 24, 20, 18, 16},
			HeadingWeights: [6]int{900, 800, 700, 600, 600, 600},
			CodeTokens:     map[CodeToken]color.RGBA{CodeTokenKeyword: {R: 255, A: 255}},
		},
		Text: Text{
			Placeholder:          "Write here",
			Label:                "Editor label",
			Copy:                 "Copy!",
			TableMenu:            "Table!",
			SelectRow:            func(index int) string { return "row" },
			LinkSuggestionCreate: func(title string) string { return "create:" + title },
		},
	}
	co := coreOptions(opts)
	if co.MainRadius != 14 {
		t.Fatalf("Theme.Radius mapped MainRadius = %v, want 14", co.MainRadius)
	}
	if co.Theme.CardRadius != 3 || co.Theme.BorderWidth != 2 {
		t.Fatalf("Theme card metrics mapped = %v/%v, want 3/2", co.Theme.CardRadius, co.Theme.BorderWidth)
	}
	if got, want := co.Theme.Paper(false), style.RGBA(0, 200, 0, 1); got != want {
		t.Fatalf("Theme.Paper mapped = %+v, want %+v", got, want)
	}
	if co.Theme.HeadingSizesOverride[0] != 44 || co.Theme.HeadingWeightsOverride[0] != 900 {
		t.Fatalf("heading overrides = %v/%v", co.Theme.HeadingSizesOverride, co.Theme.HeadingWeightsOverride)
	}
	ct := co.Theme.CodeTheme(ui.LightTheme())
	if got, want := ct.Tokens[uieditor.TokenKeyword].Color, (color.RGBA{R: 255, A: 255}); got.R != want.R || got.G != want.G || got.B != want.B || got.A != want.A {
		t.Fatalf("CodeTokens keyword mapped = %+v, want %+v", got, want)
	}
	if co.Placeholder != "Write here" || co.Label != "Editor label" {
		t.Fatalf("Placeholder/Label = %q/%q", co.Placeholder, co.Label)
	}
	if co.Text.CommonCopyAction() != "Copy!" || co.Text.EditorTableMenu() != "Table!" || co.Text.EditorSelectRow(2) != "row" || co.Text.EditorLinkSuggestionCreate("note") != "create:note" {
		t.Fatalf("Text provider mapping mismatch: %q %q %q %q", co.Text.CommonCopyAction(), co.Text.EditorTableMenu(), co.Text.EditorSelectRow(2), co.Text.EditorLinkSuggestionCreate("note"))
	}
	if zero := coreOptions(Options{}); zero.Theme.CardRadius != 0 || zero.Theme.BorderWidth != 0 || zero.MainRadius != 0 {
		t.Fatalf("zero Theme mapped non-zero metrics: %+v", zero.Theme)
	}
}
