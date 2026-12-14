package palette

import (
	"fmt"
	"image"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

type testRows []Row

func (rows testRows) Len() int     { return len(rows) }
func (rows testRows) At(i int) Row { return rows[i] }

func TestControlNDispatchesSelectionAction(t *testing.T) {
	state := quickOpenState{Open: true}
	var actions []QuickOpenAction
	tester := ui.NewTester(func() {
		RenderQuickOpen(QuickOpenView{State: state, Rows: testRows{{Path: "/a.md", Title: "A"}, {Path: "/b.md", Title: "B"}}}, func(action QuickOpenAction) {
			actions = append(actions, action)
			switch action.Kind {
			case QuickOpenQueryChanged:
				state.Query = action.Query
			case QuickOpenMoveSelection:
				state.Selected = action.Index
			}
		})
	}, 800, 600)
	tester.Frame()
	tester.Key(ui.Ctrl, ui.KeyN)
	tester.Frame()
	if got := lastAction(t, actions); got.Kind != QuickOpenMoveSelection || got.Index != 1 {
		t.Fatalf("action = %+v, want move-selection index 1", got)
	}
	tester.Type("a")
	tester.Frame()
	if got := lastAction(t, actions); got.Kind != QuickOpenQueryChanged || got.Query != "a" {
		t.Fatalf("action = %+v, want query-changed a", got)
	}
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if got := lastAction(t, actions); got.Kind != QuickOpenOpenSelection || got.Index != 1 {
		t.Fatalf("action = %+v, want open-selection index 1", got)
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if got := lastAction(t, actions); got.Kind != QuickOpenDismiss {
		t.Fatalf("action = %+v, want dismiss", got)
	}
}

func TestContentCloseAndOpenActionAreTyped(t *testing.T) {
	opened := ""
	closed := 0
	content := NewContent(SurfaceOptions{
		Candidates: &testCandidates{byQuery: map[string]Rows{"": testRows{{Path: "/notes/a.md", Title: "A"}}}},
		OnOpen:     func(path string) { opened = path },
		OnClose:    func() { closed++ },
	})
	content.Bind(testControls{close: func() { content.Close() }})
	tester := ui.NewTester(func() { content.Render() }, 800, 600)
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if opened != "/notes/a.md" {
		t.Fatalf("OpenSelection path = %q", opened)
	}
	content.Close()
	if closed != 1 || !content.closed {
		t.Fatalf("close count=%d closed=%v", closed, content.closed)
	}
}

type testControls struct{ close func() }

func (c testControls) CloseSelf() { c.close() }
func (testControls) FocusSelf()   {}

func lastAction(t *testing.T, actions []QuickOpenAction) QuickOpenAction {
	t.Helper()
	if len(actions) == 0 {
		t.Fatal("no action was dispatched")
	}
	return actions[len(actions)-1]
}

// TestQuickOpenKeepsControlNavigation pins that sharing the key map did not
// hand Quick Open the command palette's arrows: Ctrl-N/Ctrl-P move it, and a
// step past either end keeps the row and still consumes the key.
func TestQuickOpenKeepsControlNavigation(t *testing.T) {
	state := quickOpenState{Open: true}
	var actions []QuickOpenAction
	tester := ui.NewTester(func() {
		RenderQuickOpen(QuickOpenView{State: state, Rows: testRows{
			{Path: "/a.md", Title: "A"},
			{Path: "/b.md", Title: "B"},
		}}, func(action QuickOpenAction) {
			actions = append(actions, action)
			if action.Kind == QuickOpenMoveSelection {
				state.Selected = action.Index
			}
		})
	}, 800, 600)
	tester.Frame()
	tester.Key(0, ui.KeyDown)
	tester.Frame()
	if len(actions) != 0 {
		t.Fatalf("Down moved Quick Open: %+v", actions)
	}
	tester.Key(0, ui.KeyUp)
	tester.Frame()
	if len(actions) != 0 {
		t.Fatalf("Up moved Quick Open: %+v", actions)
	}
	tester.Key(ui.Ctrl, ui.KeyP)
	tester.Frame()
	if got := lastAction(t, actions); got.Kind != QuickOpenMoveSelection || got.Index != 0 {
		t.Fatalf("Ctrl-P action = %+v, want move-selection index 0", got)
	}
	tester.Key(ui.Ctrl, ui.KeyN)
	tester.Frame()
	if got := lastAction(t, actions); got.Kind != QuickOpenMoveSelection || got.Index != 1 {
		t.Fatalf("Ctrl-N action = %+v, want move-selection index 1", got)
	}
	tester.Key(ui.Ctrl, ui.KeyN)
	tester.Frame()
	if got := lastAction(t, actions); got.Kind != QuickOpenMoveSelection || got.Index != 1 {
		t.Fatalf("Ctrl-N at the last row = %+v, want move-selection index 1", got)
	}
}

// TestSelectedRowWearsTheRowToken pins the one row-selection paint: the
// selected row is theme.RowSelected composited over the panel, never a blue of
// its own, and a hovered row is the shared row hover, a step lighter.
func TestSelectedRowWearsTheRowToken(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%v", dark), func(t *testing.T) {
			rows := testRows{{Path: "/a.md", Title: "Alpha"}, {Path: "/b.md", Title: "Beta"}}
			var th ui.Theme
			tester := ui.NewTesterWith(func() {
				c := ui.Current()
				th = *c.Theme()
				RenderQuickOpen(QuickOpenView{State: quickOpenState{Open: true, Selected: 0}, Rows: rows}, func(QuickOpenAction) {})
			}, 800, 600, ui.TesterOptions{Dark: dark})
			tester.Frame()
			img := tester.Image()

			selected, ok := tester.Find("Alpha")
			if !ok {
				t.Fatalf("the selected row is missing; texts=%q", tester.Texts())
			}
			other, ok := tester.Find("Beta")
			if !ok {
				t.Fatalf("the unselected row is missing; texts=%q", tester.Texts())
			}
			// Sample the row's own fill, left of its text and past its icon.
			page := pixel(img, int(other.X)-2, int(other.Y+other.H/2))
			got := pixel(img, int(selected.X)-2, int(selected.Y+selected.H/2))
			if want := over(theme.RowSelected(dark), page); !nearColor(got, want, 2) {
				t.Fatalf("selected row = %+v, want the row token over the panel %+v", got, want)
			}
			if got == page {
				t.Fatalf("the selected row is the panel: %+v", got)
			}

			// The pointer moves to the other row: hover is the shared row
			// hover, and it is a different paint from the selection.
			tester.MoveTo(ui.Point{X: other.X + other.W/2, Y: other.Y + other.H/2})
			tester.Frame()
			img = tester.Image()
			hover := pixel(img, int(other.X)-2, int(other.Y+other.H/2))
			if want := over(theme.RowHover(th.SurfaceHover), page); !nearColor(hover, want, 2) {
				t.Fatalf("hovered row = %+v, want the row hover over the panel %+v", hover, want)
			}
			if hover == got {
				t.Fatalf("hover and selection are one paint: %+v", hover)
			}
		})
	}
}

// pixel reads a rendered pixel as a theme colour.
func pixel(img *image.RGBA, x, y int) s.Color {
	c := img.RGBAAt(x, y)
	return s.RGB(c.R, c.G, c.B)
}

// over composites an alpha colour onto an opaque one, the way the slot tests do.
func over(fg, bg s.Color) s.Color {
	a := float32(fg.A) / 255
	channel := func(f, b uint8) uint8 {
		return uint8(float32(f)*a + float32(b)*(1-a) + .5)
	}
	return s.RGB(channel(fg.R, bg.R), channel(fg.G, bg.G), channel(fg.B, bg.B))
}

func nearColor(a, b s.Color, tolerance int) bool {
	near := func(x, y uint8) bool {
		d := int(x) - int(y)
		return d >= -tolerance && d <= tolerance
	}
	return near(a.R, b.R) && near(a.G, b.G) && near(a.B, b.B)
}
