package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"
	shellui "github.com/wheregrassdreams/tarn/internal/shell/workbench"
)

// TestTheRailPanelsActionShowsTheOutline: the rail's panel hands its action to
// the app, and the app answers with the outline's place in the sidebar — the
// one panel we still have, so the row offers what exists instead of a second
// outline.
func TestTheRailPanelsActionShowsTheOutline(t *testing.T) {
	a := New()
	if err := a.noteEditor().ReplaceUser("# A\n\nx\n\n## B\n\ny\n\n## C\n\nz\n"); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	options := a.editorOptions()
	if options.OutlineInSidebar == nil || options.OpenOutlineInSidebar == nil {
		t.Fatal("the editor is not given the rail panel's action")
	}
	if options.OutlineInSidebar() {
		t.Fatal("the outline reads as open before anything asked for it")
	}
	options.OpenOutlineInSidebar()
	if !a.panelState.panelOpen || a.panelState.panel != shellui.SurfaceOutline {
		t.Fatalf("the action left the sidebar at surface %v open=%v, want the outline", a.panelState.panel, a.panelState.panelOpen)
	}
	if !options.OutlineInSidebar() {
		t.Fatal("the outline is in the sidebar but the action row still offers it")
	}
}
