package noteeditor

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	editormodel "github.com/wheregrassdreams/tarn/editor/core/text/session"
	editorui "github.com/wheregrassdreams/tarn/internal/editor"
	hosting "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
)

func TestEditorSurfaceAdapterRendersAsHostingContentAndClosesOnce(t *testing.T) {
	closed := 0
	editor := editorui.NewFromSession(editormodel.NewSession("hello"), editorui.Options{
		FontSize: 16,
		OnClose:  func() { closed++ },
	})
	var surface hosting.Content = NewEditorSurface(editor)
	tester := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			surface.Render()
		})
	}, 640, 480)
	tester.Frame()
	tester.Frame()
	surface.Close()
	surface.Close()
	tester.Frame()
	if closed != 1 {
		t.Fatalf("adapter OnClose calls = %d, want 1", closed)
	}
}
