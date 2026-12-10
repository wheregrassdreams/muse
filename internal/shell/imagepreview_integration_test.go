package shell

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	interactions "github.com/wheregrassdreams/tarn/internal/ui/commands"
)

func TestImagePreviewOwnsEscapeBeforeFileTreeActions(t *testing.T) {
	root := keyTestWorkspace(t)
	a := newFileTreeTestApp(t, root)
	a.setWorkspace(root)
	a.focusPanel(interactions.PanelIDFiles)
	a.openImagePreview(filepath.Join(root, "missing.png"))
	tt := ui.NewTester(a.View, 1000, 720)
	tt.Frame()
	a.features.lastPanelAction = ""

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.imagePreviewOpen() {
		t.Fatal("Escape did not close the image preview")
	}
	if a.features.lastPanelAction != "" {
		t.Fatalf("Escape also dispatched a file-tree action %q", a.features.lastPanelAction)
	}
}
