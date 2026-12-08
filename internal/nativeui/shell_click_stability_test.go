package nativeui

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

// stableRect is one element of the shell chrome whose place the user learns:
// the brand row, a collection row, a tree row, the tab strip's Home pill or a
// tab. A click that only swaps the canvas must never move one of them.
type stableRect struct {
	text string
	rect ui.Rect
}

// recordRects finds each named element in the last frame, failing when one is
// missing: a moved element must not pass by disappearing under another name.
func recordRects(t *testing.T, tt *ui.Tester, names ...string) []stableRect {
	t.Helper()
	out := make([]stableRect, 0, len(names))
	for _, name := range names {
		rect, ok := tt.Find(name)
		if !ok {
			t.Fatalf("no element shows %q; the frame shows %q", name, tt.Texts())
		}
		out = append(out, stableRect{text: name, rect: rect})
	}
	return out
}

// assertStill checks every recorded rect against the last frame within half a
// DIP: the shell's chrome may not re-flow because a click changed the canvas.
func assertStill(t *testing.T, step string, want []stableRect, tt *ui.Tester) {
	t.Helper()
	for _, w := range want {
		got, ok := tt.Find(w.text)
		if !ok {
			t.Fatalf("%s: %q left the frame", step, w.text)
		}
		if d := rectDistance(w.rect, got); d > 0.5 {
			t.Fatalf("%s: %q moved by %.2f DIP, from (%v,%v %vx%v) to (%v,%v %vx%v)",
				step, w.text, d,
				w.rect.X, w.rect.Y, w.rect.W, w.rect.H,
				got.X, got.Y, got.W, got.H)
		}
	}
}

// rectDistance is the largest per-edge difference between two rects.
func rectDistance(a, b ui.Rect) float64 {
	return math.Max(
		math.Max(math.Abs(float64(a.X-b.X)), math.Abs(float64(a.Y-b.Y))),
		math.Max(math.Abs(float64(a.W-b.W)), math.Abs(float64(a.H-b.H))),
	)
}

func rectsWith(names []string, more ...string) []string {
	out := make([]string, 0, len(names)+len(more))
	out = append(out, names...)
	return append(out, more...)
}

// clickAt clicks the center of an element showing text.
func clickAt(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	rect, ok := tt.Find(text)
	if !ok {
		t.Fatalf("no element shows %q; the frame shows %q", text, tt.Texts())
	}
	tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Frame()
}

// TestClickingNeverMovesTheShell drives the real window through the clicks a
// user makes between the collection overview and a note, and requires the
// chrome to stay put. The overview used to draw its tab band from its own
// numbers: the editor's card starts 8 DIP in and one DIP of border below the
// canvas, so every click that opened or left a note stepped the whole tab
// strip (Home pill and tab labels alike) 5 DIP up and to the left.
func TestClickingNeverMovesTheShell(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Vault")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		path := filepath.Join(root, fmt.Sprintf("note-%d.md", i))
		if err := os.WriteFile(path, []byte(fmt.Sprintf("# Note %d\n\nBody %d\n", i, i)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := newFileTreeTestApp(t, root)
	a.setWorkspace(root)
	a.openNoteInTab(filepath.Join(root, "note-0.md"))
	a.refreshLibrary()
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()

	// chrome is what both the overview and the editor show, so a click that
	// swaps them can be compared directly.
	chrome := []string{"Vault", "全部笔记", "note-0", "Home", "Note 0"}
	editorChrome := recordRects(t, tt, rectsWith(chrome, "文档")...)

	// A sidebar collection row returns to the overview of 全部笔记.
	row := findRect(t, tt, "全部笔记")
	tt.ClickAt(row.X+20, row.Y+row.H/2)
	tt.Frame()
	assertStill(t, "clicking a sidebar collection row", editorChrome[:len(chrome)], tt)

	// The overview's own header: its count and local search. Its big title
	// carries the collection's label, the same text as the sidebar row, which
	// Find resolves to the sidebar row first, so the count stands in for the
	// header's place here.
	countLabel := i18n.WorkspaceNoteCount(4)
	overview := recordRects(t, tt, rectsWith(chrome, countLabel, "搜索这些笔记…", "New note")...)

	// Clicking the header's title changes nothing at all.
	tt.ClickAt(400, 84)
	tt.Frame()
	assertStill(t, "clicking the overview title", overview, tt)

	// The overview's local search field only takes focus.
	clickAt(t, tt, "搜索这些笔记…")
	assertStill(t, "clicking the overview search field", overview, tt)

	// A tab returns to its note.
	tabRects := recordRects(t, tt, chrome...)
	clickAt(t, tt, "Note 0")
	assertStill(t, "clicking a tab", tabRects, tt)

	// Clicking the editor's body moves the caret, not the page.
	editor := recordRects(t, tt, rectsWith(chrome, "文档")...)
	tt.ClickAt(600, 500)
	tt.Frame()
	assertStill(t, "clicking the editor body", editor, tt)

	// The plus that makes a new note opens the editor over the overview.
	plusRects := recordRects(t, tt, "Vault", "全部笔记", "Home", "Note 0")
	clickAt(t, tt, "新建文档")
	// The new note joins the tree, so the tree row ("note-0") has no fixed
	// place to keep; everything else does.
	assertStill(t, "clicking the sidebar's plus button", plusRects, tt)

	// Back on the overview, its circular plus makes a note in the collection
	// and leaves for the editor the same way.
	row = findRect(t, tt, "全部笔记")
	tt.ClickAt(row.X+20, row.Y+row.H/2)
	tt.Frame()
	homeRects := recordRects(t, tt, chrome...)
	clickAt(t, tt, "New note")
	assertStill(t, "clicking the overview's plus button", homeRects, tt)
}

func findRect(t *testing.T, tt *ui.Tester, text string) ui.Rect {
	t.Helper()
	rect, ok := tt.Find(text)
	if !ok {
		t.Fatalf("no element shows %q; the frame shows %q", text, tt.Texts())
	}
	return rect
}
