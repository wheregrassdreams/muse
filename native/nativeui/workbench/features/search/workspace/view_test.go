package workspace

import (
	"fmt"
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	"muse/locales"
	"muse/theme"
)

func TestRenderRecentClickEmitsOpenRecent(t *testing.T) {
	state := newState()
	state.show()
	var actions []Action
	view := View{Recent: []RecentItem{{Path: "notes/recent.md", Title: "Recent note", PathLabel: "notes/recent.md"}}}
	tester := ui.NewTester(func(c *ui.Context) {
		render(c, &state, view, func(action Action) { actions = append(actions, action) })
	}, 900, 700)
	tester.Frame()
	if !tester.HasText("Recent note") || !tester.HasText(locales.WorkspaceRecentNotes()) {
		t.Fatalf("recent view missing content: %q", tester.Texts())
	}
	if err := tester.Click("notes/recent.md"); err != nil {
		t.Fatal(err)
	}
	if len(actions) == 0 || actions[len(actions)-1].Kind != OpenRecent || actions[len(actions)-1].Recent.Path != "notes/recent.md" {
		t.Fatalf("actions = %+v, want open-recent action", actions)
	}
}

func TestRenderQueryModeAndResultActions(t *testing.T) {
	state := newState()
	state.show()
	state.setQuery("needle")
	var actions []Action
	view := View{
		Availability: Ready, CanChangeMode: true,
		Results: []Result{{Path: "notes/target.md", Title: "Target note", PathLabel: "notes/target.md", Snippet: "needle in body", Offset: 42, Revision: "r1"}},
	}
	tester := ui.NewTester(func(c *ui.Context) {
		render(c, &state, view, func(action Action) { actions = append(actions, action) })
	}, 900, 700)
	tester.Frame()
	if !tester.HasText("Target note") || !tester.HasText("needle in body") {
		t.Fatalf("result view missing: %q", tester.Texts())
	}
	if err := tester.Click(locales.WorkspaceSearchLiteral()); err != nil {
		t.Fatal(err)
	}
	if got := lastAction(t, actions); got.Kind != ModeChanged || got.Mode != Literal {
		t.Fatalf("mode action = %+v", got)
	}
	if state.modeValue() != Literal {
		t.Fatalf("state mode = %v, want literal", state.modeValue())
	}
	if err := tester.Click("notes/target.md"); err != nil {
		t.Fatal(err)
	}
	if got := lastAction(t, actions); got.Kind != OpenResult || got.Result.Path != "notes/target.md" || got.Result.Offset != 42 || got.Result.Revision != "r1" {
		t.Fatalf("result action = %+v", got)
	}
}

func TestRenderQueryInputAndDismissAreTypedActions(t *testing.T) {
	state := newState()
	state.show()
	var actions []Action
	view := View{Availability: VaultRequired}
	tester := ui.NewTester(func(c *ui.Context) {
		render(c, &state, view, func(action Action) { actions = append(actions, action) })
	}, 900, 700)
	tester.Frame()
	tester.Type("draft")
	tester.Frame()
	if got := lastAction(t, actions); got.Kind != QueryChanged || got.Query != "draft" {
		t.Fatalf("query action = %+v", got)
	}
	if state.queryValue() != "draft" {
		t.Fatalf("state query = %q, want draft", state.queryValue())
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if got := lastAction(t, actions); got.Kind != Dismiss {
		t.Fatalf("dismiss action = %+v", got)
	}
	if state.isOpen() {
		t.Fatal("dialog did not close on Escape")
	}
}

func TestRenderAvailabilityAndModePresentation(t *testing.T) {
	state := newState()
	state.show()
	state.setQuery("query")
	view := View{Availability: IndexBuilding}
	tester := ui.NewTester(func(c *ui.Context) { render(c, &state, view, nil) }, 900, 700)
	tester.Frame()
	if !tester.HasText(locales.VaultIndexBuilding()) {
		t.Fatalf("index building state missing: %q", tester.Texts())
	}
	if !tester.HasText(locales.WorkspaceQuickKeys()) {
		t.Fatalf("keyboard help missing: %q", tester.Texts())
	}
}

func lastAction(t *testing.T, actions []Action) Action {
	t.Helper()
	if len(actions) == 0 {
		t.Fatal("no action was dispatched")
	}
	return actions[len(actions)-1]
}

// TestSelectedResultIsNotAHover pins the search pane's selection as its own
// paint: the selected result takes theme.RowSelected, a hovered one the shared
// row hover, and the two differ from each other and from the page. The pane
// used to draw selection with the hover fill, so there was no way to see where
// the next Enter would go.
func TestSelectedResultIsNotAHover(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%v", dark), func(t *testing.T) {
			state := newState()
			state.show()
			state.setQuery("needle")
			view := View{
				Availability: Ready,
				Results: []Result{
					{Path: "notes/one.md", Title: "First hit", PathLabel: "notes/one.md", Snippet: "needle here"},
					{Path: "notes/two.md", Title: "Second hit", PathLabel: "notes/two.md", Snippet: "needle there"},
				},
			}
			var th ui.Theme
			tester := ui.NewTesterWith(func(c *ui.Context) {
				th = *c.Theme()
				render(c, &state, view, func(Action) {})
			}, 900, 700, ui.TesterOptions{Dark: dark})
			tester.Frame()
			img := tester.Image()

			selected, ok := tester.Find("First hit")
			if !ok {
				t.Fatalf("the selected result is missing; texts=%q", tester.Texts())
			}
			other, ok := tester.Find("Second hit")
			if !ok {
				t.Fatalf("the unselected result is missing; texts=%q", tester.Texts())
			}
			// The row's own fill sits left of the title, past the glyph.
			page := pixel(img, int(other.X)-2, int(other.Y+other.H/2))
			got := pixel(img, int(selected.X)-2, int(selected.Y+selected.H/2))
			if want := over(theme.RowSelected(dark), page); !nearColor(got, want, 2) {
				t.Fatalf("selected result = %+v, want the row token over the pane %+v", got, want)
			}
			if got == page {
				t.Fatalf("the selected result is the page: %+v", got)
			}

			tester.Move(other.X+other.W/2, other.Y+other.H/2)
			tester.Frame()
			img = tester.Image()
			hover := pixel(img, int(other.X)-2, int(other.Y+other.H/2))
			if want := over(theme.RowHover(th.SurfaceHover), page); !nearColor(hover, want, 2) {
				t.Fatalf("hovered result = %+v, want the row hover over the pane %+v", hover, want)
			}
			if hover == got {
				t.Fatalf("the selected result is painted like the hovered one: %+v", hover)
			}
			if hover == page {
				t.Fatalf("the hovered result is the page: %+v", hover)
			}
		})
	}
}

// pixel reads a rendered pixel as a theme colour.
func pixel(img *image.RGBA, x, y int) ui.Color {
	c := img.RGBAAt(x, y)
	return ui.RGB(c.R, c.G, c.B)
}

// over composites an alpha colour onto an opaque one, as the row's fill does.
func over(fg, bg ui.Color) ui.Color {
	a := float32(fg.A) / 255
	channel := func(f, b uint8) uint8 {
		return uint8(float32(f)*a + float32(b)*(1-a) + .5)
	}
	return ui.RGB(channel(fg.R, bg.R), channel(fg.G, bg.G), channel(fg.B, bg.B))
}

func nearColor(a, b ui.Color, tolerance int) bool {
	near := func(x, y uint8) bool {
		d := int(x) - int(y)
		return d >= -tolerance && d <= tolerance
	}
	return near(a.R, b.R) && near(a.G, b.G) && near(a.B, b.B)
}
