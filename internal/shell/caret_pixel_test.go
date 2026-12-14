package shell

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

func shellCaretFixtureSource() string {
	var b strings.Builder
	b.WriteString("# Focus fixture\n\n")
	for i := 0; i < 48; i++ {
		fmt.Fprintf(&b, "## Section %02d\n\n", i)
		fmt.Fprintf(&b, "Paragraph %02d carries enough ordinary prose to wrap across the reading column and give the shell's editor real vertical rhythm.\n\n", i)
		switch i {
		case 4:
			b.WriteString("| Column A | Column B | Column C |\n| --- | --- | --- |\n| alpha | beta | gamma |\n| delta | epsilon | zeta |\n\n")
		case 18:
			b.WriteString("![image](missing-shell-fixture-image.png)\n\n")
		}
	}
	return b.String()
}

func shellCaretPixel(p color.RGBA, caret style.Color) bool {
	d := func(a, b uint8) int {
		v := int(a) - int(b)
		if v < 0 {
			return -v
		}
		return v
	}
	return d(p.R, caret.R) <= 6 && d(p.G, caret.G) <= 6 && d(p.B, caret.B) <= 6 && p.A > 0
}

func shellCountCaretPixels(img *image.RGBA, region ui.Rect, caret style.Color) int {
	if region.W <= 0 || region.H <= 0 {
		return 0
	}
	b := img.Bounds()
	x0 := max(int(region.X), b.Min.X)
	y0 := max(int(region.Y), b.Min.Y)
	x1 := min(int(region.X+region.W+0.999), b.Max.X)
	y1 := min(int(region.Y+region.H+0.999), b.Max.Y)
	n := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if shellCaretPixel(img.RGBAAt(x, y), caret) {
				n++
			}
		}
	}
	return n
}

// TestShellFocusWithoutWorkspaceRebuildPaintsCaret mounts the real shell at
// 1200x800 with a long prose+table+image note and verifies that Focus()
// makes the caret appear without refreshWorkspace, that clicking moves it,
// and that blur removes it from the pixels.
func TestShellFocusWithoutWorkspaceRebuildPaintsCaret(t *testing.T) {
	a, tt := shellNoteApp(t, shellCaretFixtureSource())
	nav := a.noteEditor().NavigationCommands()
	if a.home.visible {
		t.Fatal("fixture still shows home instead of the note")
	}
	caretColor := appearance.From(appearance.Color(a.accentID()), a.dark()).Accent
	pane := a.panelState.paneRect
	body := pane
	if header, ok := tt.Find(i18n.ToolbarBack()); ok {
		top := header.Y + header.H
		if bottom := pane.Y + pane.H; bottom > top {
			body = ui.Rect{X: pane.X, Y: top, W: pane.W, H: bottom - top}
		}
	}
	if body.W <= 0 || body.H <= 0 {
		t.Fatalf("no shell editor viewport: pane=%+v body=%+v", pane, body)
	}
	expected := func(off int) ui.Rect {
		t.Helper()
		r, ok := nav.RangeRect(off, off)
		if !ok {
			x, y, ok := nav.WindowPoint(off)
			if !ok {
				t.Fatalf("no window geometry for source offset %d", off)
			}
			r = ui.Rect{X: x - 2, Y: y - 18, W: 5, H: 36}
		}
		// Include the bar caret's 1.75 DIP stroke and antialiased edge.
		return ui.Rect{X: r.X - 2, Y: r.Y - 2, W: r.W + 4, H: r.H + 4}
	}
	assertCaret := func(off int, want bool, label string) {
		t.Helper()
		r := expected(off)
		img := tt.Image()
		inside := shellCountCaretPixels(img, r, caretColor)
		t.Logf("%s: caret pixels inside expected window rect %+v = %d", label, r, inside)
		if want && inside == 0 {
			t.Fatalf("%s: no caret-colored pixels inside %+v (offset %d, body %+v)", label, r, off, body)
		}
		if !want && inside != 0 {
			t.Fatalf("%s: found %d caret-colored pixels inside %+v (offset %d), want none", label, inside, r, off)
		}
		outside := shellCountCaretPixels(img, body, caretColor) - shellCountCaretPixels(img, r, caretColor)
		if outside != 0 {
			t.Fatalf("%s: found %d caret-colored pixels outside expected rect %+v in editor body %+v", label, outside, r, body)
		}
	}

	// Unfocused shell: no caret pixels.
	off := nav.Caret()
	assertCaret(off, false, "shell unfocused")

	// Focus without refreshWorkspace: Focused() is live and the caret paints.
	a.noteEditor().FocusCommands().Focus()
	tt.Frame()
	if !a.noteEditor().FocusCommands().Focused() {
		t.Fatal("shell editor Focused() stayed false after Focus()")
	}
	assertCaret(off, true, "shell focused without refreshWorkspace")

	// Click visible prose: caret moves and remains painted.
	clickOff := strings.Index(a.documentSource(), "Paragraph 01")
	if clickOff < 0 {
		t.Fatal("shell fixture prose missing")
	}
	clickOff += 4
	x, y, ok := nav.WindowPoint(clickOff)
	if !ok {
		t.Fatalf("no WindowPoint for %d", clickOff)
	}
	tt.ClickAt(ui.Point{X: x + 2, Y: y})
	tt.Frame()
	tt.Frame()
	if got := nav.Caret(); got == 0 {
		t.Fatal("shell click did not place the caret")
	}
	assertCaret(nav.Caret(), true, "shell after click")

	// Blur without rebuilding: the caret disappears.
	tt.SetFocused(false)
	tt.Frame()
	if a.noteEditor().FocusCommands().Focused() {
		t.Fatal("shell editor kept focus after blur")
	}
	assertCaret(nav.Caret(), false, "shell blurred")
}
