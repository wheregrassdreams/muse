package shell

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// latencyNoteSource is a representative long note for the input-latency
// tests: prose, headings and tables, tall enough that the editor scrolls and
// lays out through its virtual band.
func latencyNoteSource() string {
	var b strings.Builder
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&b, "## Section %02d\n\n", i)
		for j := 0; j < 4; j++ {
			fmt.Fprintf(&b, "Paragraph %d.%d: the quick brown fox jumps over the lazy dog, and keeps on running through the field while the reader types.\n\n", i, j)
		}
		b.WriteString("| name | value | note |\n| --- | --- | --- |\n")
		for r := 0; r < 4; r++ {
			fmt.Fprintf(&b, "| row %d | %d | a cell with words |\n", r, r*17)
		}
		b.WriteString("\n- first item\n- second item\n- third item\n\n")
	}
	return b.String()
}

func latencyApp(t *testing.T) (*App, *ui.Tester, ui.Rect) {
	t.Helper()
	a := New()
	a.panelState.flat = true
	a.loadDoc(latencyNoteSource())
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	ed, ok := tt.Find("文档")
	if !ok {
		t.Fatal("no editor")
	}
	return a, tt, ed
}

// editorPixelDiff counts the pixels of the editor's box that differ.
func editorPixelDiff(a, b *image.RGBA, ed ui.Rect) int {
	x0, x1 := int(ed.X), min(int(ed.X+ed.W), a.Bounds().Dx())
	y0, y1 := int(ed.Y), min(int(ed.Y+ed.H), a.Bounds().Dy())
	n := 0
	for y := max(y0, 0); y < y1; y++ {
		for x := max(x0, 0); x < x1; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				n++
			}
		}
	}
	return n
}

// TestTypingAPaintsTheCharacterInItsFrame is the latency regression: a typed
// character must reach the page on the frame the input asks for. MyGo 1.0's
// window invalidation runs no view again, so the editor's drawn surface has to
// mark itself; without that, the edit and the caret only appeared on the next
// unrelated signal or timer, which read as a lagging cursor.
func TestTypingAPaintsTheCharacterInItsFrame(t *testing.T) {
	a, tt, ed := latencyApp(t)
	clickSource(t, a, tt, "Paragraph 0.1")
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if !tt.Focused("文档") {
		t.Fatal("the editor did not take the focus")
	}
	sourceLen := len(a.noteEditor().Source())
	before := tt.Image()
	tt.Type("Z")
	after := tt.Image()
	if got := len(a.noteEditor().Source()); got != sourceLen+1 {
		t.Fatalf("the typed character was not inserted: source %d -> %d", sourceLen, got)
	}
	if diff := editorPixelDiff(before, after, ed); diff == 0 {
		t.Fatal("the typed character changed no pixel of the editor on its own frame")
	}
}

// TestCaretMovePaintsTheCaretInItsFrame: the same surface invalidation carries
// a caret move, which changes no text at all.
func TestCaretMovePaintsTheCaretInItsFrame(t *testing.T) {
	a, tt, ed := latencyApp(t)
	clickSource(t, a, tt, "Paragraph 0.1")
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	nav := a.noteEditor().NavigationCommands()
	caret := nav.Caret()
	// The caret itself blinks, so a move made while it is in its off phase
	// paints no pixel. Shift turns the move into a selection, whose ink is
	// always there, so the frame's paint is observable.
	before := tt.Image()
	tt.Key(ui.Shift, ui.KeyRight)
	after := tt.Image()
	if nav.Caret() == caret {
		t.Fatal("the arrow key did not move the caret")
	}
	if diff := editorPixelDiff(before, after, ed); diff == 0 {
		t.Fatal("the caret move changed no pixel of the editor on its own frame")
	}
}

// TestWheelNotchesFollowTheHandOneForOne: each scroll event moves the page by
// exactly its distance, within the frame, with no glide to catch up and no
// anchor pull-back; and the scroll does not remake the workspace. The remake
// half is the one that made scrolling lag: the workspace view used to follow
// every signal its panes read, so every scroll frame rebuilt the whole shell.
func TestWheelNotchesFollowTheHandOneForOne(t *testing.T) {
	a, tt, ed := latencyApp(t)
	clickSource(t, a, tt, "Paragraph 0.1")
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	nav := a.noteEditor().NavigationCommands()
	at := ui.Point{X: ed.X + ed.W/2, Y: 400}
	const notch = float32(120)
	remakes := len(tt.Remakes())
	for i := 1; i <= 6; i++ {
		tt.Scroll(at, 0, notch)
		// The state's write lands on the frame after the one that presented
		// the scroll; advance so the assertion reads the position the user
		// would see, not the state's one-frame lag.
		tt.Advance(16 * 1000 * 1000)
		if got, want := nav.ScrollY(), notch*float32(i); got != want {
			t.Fatalf("after notch %d scroll = %v, want %v", i, got, want)
		}
		// Nothing may pull the page back after the hand stopped.
		tt.Advance(50 * 1000 * 1000)
		if got, want := nav.ScrollY(), notch*float32(i); got != want {
			t.Fatalf("notch %d settled at %v, want %v: the page was compensated back", i, got, want)
		}
	}
	for _, r := range tt.Remakes()[remakes:] {
		if r.Cause == ui.RemakeRead {
			t.Fatalf("scrolling remade the view at %s: %v DIPs of wheel rebuilt what it read", r.At, notch)
		}
	}
}

// BenchmarkTypingKeystroke measures one typed character end to end: the key
// event, the edit, and the frame that paints it.
func BenchmarkTypingKeystroke(b *testing.B) {
	a := New()
	a.panelState.flat = true
	a.loadDoc(latencyNoteSource())
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	ed, ok := tt.Find("文档")
	if !ok {
		b.Fatal("no editor")
	}
	tt.ClickAt(ui.Point{X: ed.X + 200, Y: ed.Y + 140})
	tt.Frame()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Type("a")
	}
}
