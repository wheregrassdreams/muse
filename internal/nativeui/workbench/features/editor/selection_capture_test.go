package editor

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// TestCaptureSelection writes a selected paragraph at 2x in both appearances,
// so the highlight's weight can be judged against the page. The shell normally
// copies the palette's Selection onto the theme; the tester does it here:
//
//	PREVIEW_BUTTON_CAPTURE=/tmp/preview-button \
//	  go test ./nativeui/workbench/features/editor/ -run TestCaptureSelection
func TestCaptureSelection(t *testing.T) {
	out := os.Getenv("PREVIEW_BUTTON_CAPTURE")
	if out == "" {
		t.Skip("set PREVIEW_BUTTON_CAPTURE to a directory to write captures")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	const paragraph = "The overview links back here, and this note contains a deliberately unique search phrase: vaultfixturehomeunique."
	for _, dark := range []bool{false, true} {
		appearance := "light"
		if dark {
			appearance = "dark"
		}
		e := New(paragraph+"\n\nThe next paragraph stays unselected, so the wash has an edge to read against.\n",
			editorTestOptions(Options{FontSize: 16, Placeholder: "开始写作…"}))
		tt := ui.NewTester(func(c *ui.Context) {
			// The shell's applyTheme does this on every frame.
			th := *c.Theme()
			th.Selection = theme.From(theme.Color("blue"), dark).Selection
			c.SetTheme(&th)
			ui.Column(c).Fill().Children(func() { e.View(c).Grow(1) })
		}, 1000, 700)
		if dark {
			tt.SetDark(true)
		}
		tt.SetScale(2)
		tt.Frame()
		tt.Frame()
		e.Focus()
		tt.Frame()
		e.dropPhantom()
		e.setSessionSelection(0, len(paragraph))
		tt.Frame()
		tt.Frame()
		writeSelectionCapture(t, filepath.Join(out, "selection-"+appearance+".png"), tt.Image())
	}
}

func writeSelectionCapture(t *testing.T, path string, img *image.RGBA) {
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
