package notepreview

import (
	"testing"

	"github.com/egoist/mygo/ui"
	markdownui "muse/nativeui/workbench/framework/markdown"
)

func renderTexts(t *testing.T, doc *markdownui.Doc, title string) []string {
	t.Helper()
	var tester *ui.Tester
	tester = ui.NewTester(func(c *ui.Context) {
		Render(c, Model{Doc: doc, Title: title})
	}, 320, 420)
	tester.Frame()
	return tester.Texts()
}

func TestLeadingH1IsThePreviewTitle(t *testing.T) {
	texts := renderTexts(t, markdownui.Parse("# Design Notes\n\nBody text."), "Vault title")
	if !contains(texts, "Design Notes") || !contains(texts, "Body text.") {
		t.Fatalf("preview missing heading or body: %q", texts)
	}
	if contains(texts, "Vault title") {
		t.Fatalf("preview repeated the vault title above its H1: %q", texts)
	}
}

func TestFallbackTitleWhenNoteHasNoH1(t *testing.T) {
	texts := renderTexts(t, markdownui.Parse("Body text."), "Vault title")
	if !contains(texts, "Vault title") || !contains(texts, "Body text.") {
		t.Fatalf("preview missing fallback title or body: %q", texts)
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
