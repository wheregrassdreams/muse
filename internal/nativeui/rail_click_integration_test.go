package nativeui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	editorui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/surface"
)

// railClickDoc is a note with enough headings and body to show the rail.
func railClickDoc() string {
	var b strings.Builder
	for i := 0; i < 8; i++ {
		b.WriteString("## Heading ")
		b.WriteString(string(rune('0' + i)))
		b.WriteString("\n\n")
		for k := 0; k < 6; k++ {
			b.WriteString("Paragraph line under section ")
			b.WriteString(string(rune('0' + i)))
			b.WriteString(".\n\n")
		}
	}
	return b.String()
}

// openRailPanel rests the pointer on the rail's middle tooth until the panel is
// open, and hands back the tester and the document's navigation.
func openRailPanel(t *testing.T) (*ui.Tester, editorui.NavigationCommands) {
	t.Helper()
	a := New()
	if err := a.noteEditor().ReplaceUser(railClickDoc()); err != nil {
		t.Fatal(err)
	}
	nav := a.noteEditor().NavigationCommands()
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	rail, ok := tt.Find("标题导航")
	if !ok {
		t.Fatal("the rail is not drawn")
	}
	tt.Move(rail.X+rail.W-4, rail.Y+rail.H/2)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	return tt, nav
}

// TestOneClickOnARailRowJumpsAndSettles: a press on a panel row takes the view
// to that heading and leaves it centred — one click, not two.
func TestOneClickOnARailRowJumpsAndSettles(t *testing.T) {
	tt, nav := openRailPanel(t)
	row, ok := tt.Find("Heading 5")
	if !ok {
		t.Fatal("the panel's row is not drawn")
	}
	cx, cy := row.X+row.W/2, row.Y+row.H/2
	tt.Move(cx, cy)
	tt.Frame()
	before := nav.Caret()
	tt.ClickAt(cx, cy)
	tt.Frame()
	if nav.Caret() == before {
		t.Fatalf("one click left the caret at %d: the press did not reach the row", before)
	}
	for i := 0; i < 30; i++ {
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
	}
	_, wy, ok := nav.WindowPoint(nav.Headings()[5].Offset)
	if !ok {
		t.Fatal("the target heading has no place")
	}
	if wy < 300 || wy > 500 {
		t.Fatalf("the target heading settled at window y %.1f, want the viewport's middle", wy)
	}
}
