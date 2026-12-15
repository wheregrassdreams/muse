package editor_test

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	uieditor "github.com/egoist/mygo/ui/editor"
	"github.com/wheregrassdreams/tarn/editor"
)

func mountSource(t *testing.T, s *editor.Source, width, height float32) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func() {
		s.View().Style(style.Width(style.Fill), style.Height(style.Fill))
	}, width, height)
	t.Cleanup(tt.Close)
	tt.SetLocale("en")
	tt.Frame()
	tt.Frame()
	return tt
}

func TestSourceEditSetTextAndHeadlessRender(t *testing.T) {
	src := editor.NewSource("package main\n\nfunc main() {}\n", editor.SourceOptions{
		Language: "go",
		Label:    "Source editor",
	})
	defer src.Close()
	tt := mountSource(t, src, 800, 400)
	img := tt.Image()
	if img == nil || img.Bounds().Dx() != 800 || img.Bounds().Dy() != 400 {
		t.Fatalf("rendered image = %v, want 800x400", img)
	}
	if err := tt.Focus("Source editor"); err != nil {
		t.Fatal(err)
	}
	tt.Type("// ")
	tt.Frame()
	if got := src.Text(); got != "// package main\n\nfunc main() {}\n" {
		t.Fatalf("text after typing = %q", got)
	}
	src.SetText("hello\nworld\n")
	tt.Frame()
	tt.Frame()
	if got := src.Text(); got != "hello\nworld\n" {
		t.Fatalf("Text after SetText = %q", got)
	}
}

func TestSourceBuiltInFindBar(t *testing.T) {
	src := editor.NewSource("cat dog cat\nsecond cat\n", editor.SourceOptions{
		Language: "go",
		Label:    "Source editor",
	})
	defer src.Close()
	tt := mountSource(t, src, 800, 400)
	if err := tt.Focus("Source editor"); err != nil {
		t.Fatal(err)
	}
	// Cmd/Ctrl+F opens MyGo's built-in find bar with its query field focused.
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Type("cat")
	tt.Frame()
	count, current := src.FindMatches()
	if count != 3 || current < 0 || current >= count {
		t.Fatalf("FindMatches = %d, %d; want 3 matches with a selected one", count, current)
	}
	if !tt.HasText("Match case") || !tt.HasText("Next match") {
		t.Fatalf("built-in find bar not shown: %q", tt.Texts())
	}
	if !tt.HasText("1 of 3") && !tt.HasText("2 of 3") && !tt.HasText("3 of 3") {
		t.Fatalf("find bar status missing: %q", tt.Texts())
	}
	// Programmatic Find also opens the bar and selects a match.
	src.SetText("alpha alpha\n")
	tt.Frame()
	src.Find("alpha")
	tt.Frame()
	tt.Frame()
	count, current = src.FindMatches()
	if count != 2 || current < 0 || current >= count {
		t.Fatalf("programmatic FindMatches = %d, %d; want 2 matches", count, current)
	}
}

func TestSourceKeymapOption(t *testing.T) {
	src := editor.NewSource("abc", editor.SourceOptions{
		Label: "Keymap editor",
		Bindings: []uieditor.Binding{
			{Key: ui.KeyF6, Command: uieditor.MoveDocEnd},
		},
	})
	defer src.Close()
	tt := mountSource(t, src, 600, 300)
	if err := tt.Focus("Keymap editor"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyF6)
	tt.Frame()
	tt.Type("d")
	tt.Frame()
	if got := src.Text(); got != "abcd" {
		t.Fatalf("text after F6 + type = %q, want abcd", got)
	}
}

func TestSourceLineNumbersAndFolds(t *testing.T) {
	text := "func main() {\n\tone()\n\ttwo()\n}\n"
	withNumbers := editor.NewSource(text, editor.SourceOptions{Language: "go", Label: "Numbered editor"})
	defer withNumbers.Close()
	numberedTT := mountSource(t, withNumbers, 600, 300)

	withoutNumbers := editor.NewSource(text, editor.SourceOptions{Language: "go", Label: "Plain editor", NoLineNumbers: true})
	defer withoutNumbers.Close()
	plainTT := mountSource(t, withoutNumbers, 600, 300)
	if differingPixels(numberedTT.Image(), plainTT.Image()) <= 0 {
		t.Fatal("NoLineNumbers changed no pixels")
	}

	withNumbers.Fold(0)
	numberedTT.Frame()
	numberedTT.Frame()
	folded := withNumbers.Folded()
	if len(folded) != 1 || folded[0] != 0 {
		t.Fatalf("Folded = %v, want [0]", folded)
	}
	foldedImg := numberedTT.Image()
	if foldedImg == nil {
		t.Fatal("folded image missing")
	}
	unfolded := editor.NewSource(text, editor.SourceOptions{Language: "go", Label: "Unfolded editor"})
	defer unfolded.Close()
	unfoldedTT := mountSource(t, unfolded, 600, 300)
	if differingPixels(unfoldedTT.Image(), foldedImg) <= 0 {
		t.Fatal("folding changed no pixels")
	}
	withNumbers.Unfold(0)
	numberedTT.Frame()
	if got := withNumbers.Folded(); len(got) != 0 {
		t.Fatalf("Folded after Unfold = %v", got)
	}
}

func TestSourceCustomFindBarHookAndReadOnly(t *testing.T) {
	custom := 0
	src := editor.NewSource("read only text", editor.SourceOptions{
		Label:    "Read only editor",
		ReadOnly: true,
		RenderFindBar: func(bar ui.Element, f *uieditor.FindBar) {
			custom++
			bar.Children(func() {
				uieditor.DefaultFindBar(bar, f)
				ui.Text("custom find bar")
			})
		},
	})
	defer src.Close()
	tt := mountSource(t, src, 600, 300)
	if err := tt.Focus("Read only editor"); err != nil {
		t.Fatal(err)
	}
	tt.Type("X")
	if got := src.Text(); got != "read only text" {
		t.Fatalf("read-only editor changed to %q", got)
	}
	src.Find("text")
	tt.Frame()
	tt.Frame()
	if !tt.HasText("custom find bar") || custom == 0 {
		t.Fatalf("custom find bar hook not used: %q", tt.Texts())
	}
	if count, _ := src.FindMatches(); count != 1 {
		t.Fatalf("FindMatches = %d, want 1", count)
	}
}
