package editor_test

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/editor"
)

func TestNewSourceSetSourceReplace(t *testing.T) {
	ed := editor.New("hello world", editor.Options{})
	if got, want := ed.Source(), "hello world"; got != want {
		t.Fatalf("Source() = %q, want %q", got, want)
	}
	ed.Replace(0, 5, "hi")
	if got, want := ed.Source(), "hi world"; got != want {
		t.Fatalf("Source() after Replace = %q, want %q", got, want)
	}
	// Out-of-range offsets clamp to the source bounds.
	ed.Replace(2, 1000, " there")
	if got, want := ed.Source(), "hi there"; got != want {
		t.Fatalf("Source() after clamped Replace = %q, want %q", got, want)
	}
	ed.SetSource("# fresh\n\nbody")
	if got, want := ed.Source(), "# fresh\n\nbody"; got != want {
		t.Fatalf("Source() after SetSource = %q, want %q", got, want)
	}
	ed.Close()
}

func TestZeroValueOptionsRenderHeadlessly(t *testing.T) {
	ed := editor.New("", editor.Options{})
	defer ed.Close()
	ed.Replace(0, 0, "# Title\n\nHello **world**.")

	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			editor.View(ed, editor.Options{}).Style(style.Grow(1))
		})
	}, 900, 600)
	tt.Frame()
	tt.Frame()
	if img := tt.Image(); img == nil || img.Bounds().Dx() != 900 || img.Bounds().Dy() != 600 {
		t.Fatalf("headless frame image = %v, want 900x600", img)
	}
}

func TestGroupedOptionsRenderHeadlessly(t *testing.T) {
	var changed, closed int
	opts := editor.Options{
		Behavior: editor.Behavior{
			FontSize:     16,
			LineHeight:   1.6,
			MaxWidth:     700,
			PadX:         32,
			VimBlockWalk: editor.BlockWalkOneStop,
			OnChange: func() {
				changed++
			},
			OnClose: func() {
				closed++
			},
		},
		Theme: editor.Theme{Radius: 8},
		Text: editor.Text{
			Placeholder: "Start writing",
			Label:       "Facade test editor",
		},
		Assets: editor.Assets{
			BaseDir:   ".",
			AssetRoot: ".",
		},
		Links: editor.Links{
			Wikilinks:   true,
			CurrentPath: "note.md",
			LinkContext: "test",
		},
		Host: editor.HostFuncs{},
	}
	ed := editor.New("", opts)
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			editor.View(ed, opts).Style(style.Grow(1))
		})
	}, 900, 600)
	tt.Frame()
	tt.Frame()

	found := false
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleTextField && info.Name == "Facade test editor" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("editor accessible label was not rendered from Options.Text.Label")
	}

	ed.SetSource("body")
	ed.Replace(0, 4, "new")
	if got, want := ed.Source(), "new"; got != want {
		t.Fatalf("Source() = %q, want %q", got, want)
	}
	ed.Close()
	ed.Close()
	if closed != 1 {
		t.Fatalf("OnClose calls = %d, want 1", closed)
	}
	_ = changed
}

func TestNilEditorIsSafe(t *testing.T) {
	var ed *editor.Editor
	if got := ed.Source(); got != "" {
		t.Fatalf("nil Source() = %q, want empty", got)
	}
	ed.SetSource("ignored")
	ed.Replace(0, 0, "ignored")
	ed.Close()
	_ = editor.View(nil, editor.Options{})
	_ = ed.View()
}

func TestNewOptionsSurviveZeroViewOptions(t *testing.T) {
	closed := 0
	opts := editor.Options{
		Behavior: editor.Behavior{
			OnClose: func() { closed++ },
		},
		Text: editor.Text{Label: "Options from New"},
	}
	ed := editor.New("body", opts)
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			editor.View(ed, editor.Options{}).Style(style.Grow(1))
		})
	}, 600, 400)
	tt.Frame()
	found := false
	for _, info := range tt.AccessAll() {
		if info.Name == "Options from New" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("zero View options dropped the label configured at New")
	}
	ed.Close()
	if closed != 1 {
		t.Fatalf("OnClose calls = %d, want 1", closed)
	}
}
