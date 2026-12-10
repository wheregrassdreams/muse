package shell

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

// TestWorkspaceSearchKeepsTheCaretFromTheShortcut is the pane's opening from
// the app's side: the shortcut opens it, the first painted frame has the query
// field focused and its hint gone, the first character lands in the query, and
// a frame in the middle of the open animation still has the field focused.
func TestWorkspaceSearchKeepsTheCaretFromTheShortcut(t *testing.T) {
	a := New()
	var ctx *ui.Context
	tt := ui.NewTester(func(c *ui.Context) {
		ctx = c
		a.View(c)
	}, 1200, 800)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyO)
	tt.Frame()
	if !a.features.workspaceSearch.IsOpen() {
		t.Fatal("the workspace search shortcut did not open the pane")
	}
	if !a.features.workspaceSearch.InputFocused(ctx) {
		t.Fatal("the pane opened without the query field's focus")
	}
	if _, hint := tt.Find(i18n.SearchFieldPlaceholder()); hint {
		t.Fatalf("the hint is painted over the focused field: %q", tt.Texts())
	}
	tt.Type("n")
	tt.Frame()
	if got := a.features.workspaceSearch.Query(); got != "n" {
		t.Fatalf("the first character did not reach the query: %q", got)
	}
	// The open is 180 ms; 40 ms in, the paint transform has moved but the
	// keyboard must still belong to the field.
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
	if !a.features.workspaceSearch.InputFocused(ctx) {
		t.Fatal("the open animation took the focus away from the query field")
	}
}
