package workbench

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestComposerAppliesShellCursorPolicy(t *testing.T) {
	layout := NewComposer(ComposerPorts{
		Frame: func() Frame { return Frame{HideMouseCursor: true} },
	})
	tester := ui.NewTester(layout.Render, 800, 600)
	tester.MoveTo(ui.Point{X: 400, Y: 300})
	tester.Frame()
	if got := tester.Cursor(); got != s.CursorNone {
		t.Fatalf("hidden cursor = %v, want none", got)
	}
}

func TestFlatWindowBackdropDoesNotDimEditorContent(t *testing.T) {
	layout := NewComposer(ComposerPorts{
		Frame: func() Frame { return Frame{Main: MainSurface{Flat: true}, WindowBlur: true, WindowOpacity: 0.7} },
		RenderCanvas: func(_ ui.Rect, _ MainSurface) {
			ui.Text("X").Style(s.Position(s.Absolute), s.Left(100), s.Top(100), s.FontSize(42), s.TextColor(s.Hex("#ffffff")))
		},
	})
	tester := ui.NewTester(layout.Render, 420, 300)
	tester.Frame()
	image := tester.Image()
	bright := 0
	for y := 95; y < 155; y++ {
		for x := 95; x < 140; x++ {
			r, g, b, _ := image.At(x, y).RGBA()
			if r > 56000 && g > 56000 && b > 56000 {
				bright++
			}
		}
	}
	if bright == 0 {
		t.Fatal("translucent window background dimmed the editor glyph")
	}
}
