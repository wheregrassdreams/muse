package editor_test

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/editor"
	"github.com/wheregrassdreams/tarn/i18n"
)

func mountEditor(t *testing.T, src string, opts editor.Options) *ui.Tester {
	t.Helper()
	ed := editor.New(src, opts)
	t.Cleanup(ed.Close)
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Children(func() {
			editor.View(ed, editor.Options{}).Style(style.Grow(1))
		})
	}, 640, 420)
	tt.Frame()
	tt.Frame()
	return tt
}

func countPixels(img image.Image, pred func(color.RGBA) bool) int {
	b := img.Bounds()
	n := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			if a == 0 {
				continue
			}
			c := color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(bl >> 8), A: uint8(a >> 8)}
			if pred(c) {
				n++
			}
		}
	}
	return n
}

func TestCustomThemeChangesRenderedColors(t *testing.T) {
	src := "# Heading\n\nBody text\n"
	behavior := editor.Behavior{FontSize: 28, MaxWidth: 400, PadX: 24}
	defaultTT := mountEditor(t, src, editor.Options{Behavior: behavior})
	customTT := mountEditor(t, src, editor.Options{
		Behavior: behavior,
		Theme: editor.Theme{
			Heading:    color.RGBA{R: 0, G: 180, B: 0, A: 255},
			Foreground: color.RGBA{R: 190, G: 0, B: 0, A: 255},
		},
	})

	green := func(c color.RGBA) bool { return c.G > 110 && c.R < 90 && c.B < 90 }
	red := func(c color.RGBA) bool { return c.R > 110 && c.G < 90 && c.B < 90 }
	if got := countPixels(customTT.Image(), green); got == 0 {
		t.Fatal("custom heading color painted no green pixels")
	}
	if got := countPixels(customTT.Image(), red); got == 0 {
		t.Fatal("custom foreground color painted no red pixels")
	}
	if got := countPixels(defaultTT.Image(), green); got != 0 {
		t.Fatalf("zero-value theme painted %d green pixels; want none", got)
	}
	if got := countPixels(defaultTT.Image(), red); got != 0 {
		t.Fatalf("zero-value theme painted %d red pixels; want none", got)
	}
}

func TestCustomTextChangesPlaceholder(t *testing.T) {
	behavior := editor.Behavior{FontSize: 20, MaxWidth: 400, PadX: 24}
	ink := func(img image.Image) int {
		return countPixels(img, func(c color.RGBA) bool { return c.R < 245 || c.G < 245 || c.B < 245 })
	}
	defaultTT := mountEditor(t, "", editor.Options{Behavior: behavior})
	customTT := mountEditor(t, "", editor.Options{
		Behavior: behavior,
		Text:     editor.Text{Placeholder: "Custom writing prompt"},
	})
	if got, base := ink(customTT.Image()), ink(defaultTT.Image()); got <= base+20 {
		t.Fatalf("custom placeholder ink = %d pixels, default = %d: placeholder was not rendered", got, base)
	}
}

func TestCustomTextChangesDocumentLabel(t *testing.T) {
	withLabel := func(opts editor.Options) (string, bool) {
		tt := mountEditor(t, "body", opts)
		want := opts.Text.DocumentLabel
		if want == "" {
			want = i18n.DocumentLabel()
		}
		for _, a := range tt.AccessAll() {
			if a.Role == ui.RoleTextField && a.Name == want {
				return a.Name, true
			}
		}
		return "", false
	}
	if _, ok := withLabel(editor.Options{}); !ok {
		t.Fatal("zero Text did not use the default document label")
	}
	if _, ok := withLabel(editor.Options{Text: editor.Text{DocumentLabel: "Custom document surface"}}); !ok {
		t.Fatal("custom Text.DocumentLabel was not rendered")
	}
}

func TestCustomTextChangesMenus(t *testing.T) {
	menuFor := func(opts editor.Options) []string {
		tt := mountEditor(t, "Hello world\n", opts)
		tt.RightClickAt(ui.Point{X: 100, Y: 100})
		tt.Frame()
		return tt.Menu()
	}
	contains := func(items []string, want string) bool {
		for _, item := range items {
			if item == want {
				return true
			}
		}
		return false
	}
	defaultMenu := menuFor(editor.Options{})
	if !contains(defaultMenu, i18n.CommonCopyAction()) || !contains(defaultMenu, i18n.EditorParagraphMenu()) {
		t.Fatalf("zero Text menu = %v, want default i18n labels", defaultMenu)
	}
	custom := editor.Text{
		Cut:             "X-Cut",
		Copy:            "X-Copy",
		Paste:           "X-Paste",
		PastePlainText:  "X-Paste-Plain",
		CopyAsMarkdown:  "X-Copy-Markdown",
		CopyAsPlainText: "X-Copy-Plain",
		SelectAll:       "X-Select-All",
		ParagraphMenu:   "X-Paragraph-Menu",
		FormatMenu:      "X-Format-Menu",
	}
	customMenu := menuFor(editor.Options{Text: custom})
	for _, want := range []string{custom.Cut, custom.Copy, custom.Paste, custom.PastePlainText, custom.CopyAsMarkdown, custom.CopyAsPlainText, custom.SelectAll, custom.ParagraphMenu, custom.FormatMenu} {
		if !contains(customMenu, want) {
			t.Fatalf("custom Text menu = %v, missing %q", customMenu, want)
		}
	}
	if contains(customMenu, i18n.CommonCopyAction()) {
		t.Fatalf("custom Text menu still contains default Copy label: %v", customMenu)
	}
}
