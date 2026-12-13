package dnd_test

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
)

// SuppressWhile follows both the text and the drag: empty while the drag is
// in flight, and the current text again once it ends.
func TestSuppressWhileEmptiesTheTextForTheDragAndRestoresIt(t *testing.T) {
	dragging := ui.NewSignal(false)
	title := ui.NewSignal("Note 02")
	tip := dnd.SuppressWhile(func() string { return title.Get() }, dragging)
	if got := tip(); got != "Note 02" {
		t.Fatalf("at rest the tooltip says %q, want the text", got)
	}
	dragging.Set(true)
	if got := tip(); got != "" {
		t.Fatalf("while dragging the tooltip says %q, want nothing", got)
	}
	title.Set("Note 03")
	if got := tip(); got != "" {
		t.Fatalf("while dragging the tooltip follows the text to %q, want nothing", got)
	}
	dragging.Set(false)
	if got := tip(); got != "Note 03" {
		t.Fatalf("after the drag the tooltip says %q, want the current text", got)
	}
}
