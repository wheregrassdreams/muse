package shell

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	editorui "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
	shellui "github.com/wheregrassdreams/tarn/internal/shell/workbench"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	tt.MoveTo(ui.Point{X: rail.X + rail.W - 4, Y: rail.Y + rail.H/2})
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
	tt.MoveTo(ui.Point{X: cx, Y: cy})
	tt.Frame()
	before := nav.Caret()
	tt.ClickAt(ui.Point{X: cx, Y: cy})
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

// TestInspectorTogglePlacementFlip: the one constant in view.go really moves
// the control. Placement A draws it in the title band (top 6); flipping to B
// removes it from the band and draws it in the document header's right
// cluster instead.
func TestInspectorTogglePlacementFlip(t *testing.T) {
	_, tt, _ := runtimeFixture(t)
	t.Cleanup(func() {
		inspectorTogglePlacementOverride = nil
	})

	kind := shellui.InspectorTogglePageHeader
	inspectorTogglePlacementOverride = &kind
	if got := activeInspectorTogglePlacement(); got != shellui.InspectorTogglePageHeader {
		t.Fatalf("override not read: placement = %v", got)
	}

	for i := 0; i < 6; i++ {
		tt.Frame()
	}
	if toggle, ok := tt.Find(i18n.PropertyPanelLabel()); !ok {
		t.Fatal("placement B: the header toggle is missing")
	} else if toggle.Y < 40 {
		t.Fatalf("placement B: toggle top = %.0f, want it in the document header below the band", toggle.Y)
	}

	kind = shellui.InspectorToggleTitleBand
	inspectorTogglePlacementOverride = &kind
	tt.Frame()
	tt.Frame()
	toggle, ok := tt.Find(i18n.PropertyPanelLabel())
	if !ok {
		t.Fatal("placement A: the title-band toggle is missing")
	}
	if toggle.Y != 6 {
		t.Fatalf("placement A: toggle top = %.0f, want 6", toggle.Y)
	}
}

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
	tt.ClickAt(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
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
	tt.ClickAt(ui.Point{X: row.X + 20, Y: row.Y + row.H/2})
	tt.Frame()
	assertStill(t, "clicking a sidebar collection row", editorChrome[:len(chrome)], tt)

	// The overview's own header: its count and local search. Its big title
	// carries the collection's label, the same text as the sidebar row, which
	// Find resolves to the sidebar row first, so the count stands in for the
	// header's place here.
	countLabel := i18n.WorkspaceNoteCount(4)
	overview := recordRects(t, tt, rectsWith(chrome, countLabel, "搜索这些笔记…", "New note")...)

	// Clicking the header's title changes nothing at all.
	tt.ClickAt(ui.Point{X: 400, Y: 84})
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
	tt.ClickAt(ui.Point{X: 600, Y: 500})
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
	tt.ClickAt(ui.Point{X: row.X + 20, Y: row.Y + row.H/2})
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
