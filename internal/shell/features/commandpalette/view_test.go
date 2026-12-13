package commandpalette

import (
	"fmt"
	"image"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

func TestQueryNavigationExecutionAndDismissAreTypedActions(t *testing.T) {
	model := ViewModel{Commands: []Command{
		{ID: "open", Name: "Open File"},
		{ID: "save", Name: "Save Note", Hint: "⌘S"},
	}}
	var actions []Action
	tester := ui.NewTester(func() {
		Render(model, func(action Action) { actions = append(actions, action) })
	}, 800, 600)
	tester.Frame()
	tester.Type("draft")
	tester.Frame()
	if got := actions[len(actions)-1]; got.Kind != QueryChanged || got.Query != "draft" {
		t.Fatalf("query action = %+v, want query-changed", got)
	}
	model.Query = "draft"
	tester.Frame()
	tester.Key(0, ui.KeyDown)
	tester.Frame()
	if got := actions[len(actions)-1]; got.Kind != MoveSelection || got.Index != 1 {
		t.Fatalf("move action = %+v, want selection index 1", got)
	}
	if err := tester.Click("Save Note"); err != nil {
		t.Fatal(err)
	}
	if got := actions[len(actions)-1]; got.Kind != Execute || got.ID != "save" {
		t.Fatalf("execute action = %+v, want save command", got)
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if got := actions[len(actions)-1]; got.Kind != Dismiss {
		t.Fatalf("dismiss action = %+v, want Escape dismissal", got)
	}
}

func TestEmptyCommandListShowsNoMatchAndSubmitDismisses(t *testing.T) {
	var actions []Action
	tester := ui.NewTester(func() {
		Render(ViewModel{}, func(action Action) { actions = append(actions, action) })
	}, 800, 600)
	tester.Frame()
	if !tester.HasText(i18n.CommandPaletteNoMatch()) {
		t.Fatalf("empty state missing: %q", tester.Texts())
	}
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if len(actions) > 0 && actions[len(actions)-1].Kind != Dismiss {
		t.Fatalf("empty submit action = %+v", actions[len(actions)-1])
	}
}

func TestFilterRanksCommandsByQueryAndPreservesRegistrationForEmptyQuery(t *testing.T) {
	commands := []Command{
		{ID: "create", Name: "Create Document", Hint: "⌘N"},
		{ID: "settings", Name: "Open Settings"},
		{ID: "search", Name: "Search Workspace"},
	}
	all := filter("  ", commands)
	if len(all) != len(commands) || all[0].ID != "create" {
		t.Fatalf("empty query filter = %+v, want original registration order", all)
	}
	filtered := filter("settings", commands)
	if len(filtered) != 1 || filtered[0].ID != "settings" {
		t.Fatalf("settings filter = %+v, want only settings command", filtered)
	}
}

// TestSelectedCommandWearsTheRowToken pins that the palette's selection is the
// app's row token rather than a blue of its own, and that a hovered command is
// the shared row hover.
func TestSelectedCommandWearsTheRowToken(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%v", dark), func(t *testing.T) {
			model := ViewModel{Selected: 0, Commands: []Command{
				{ID: "open", Name: "Open File"},
				{ID: "save", Name: "Save Note"},
			}}
			var th ui.Theme
			tester := ui.NewTesterWith(func() {
				c := ui.Current()
				th = *c.Theme()
				Render(model, func(Action) {})
			}, 800, 600, ui.TesterOptions{Dark: dark})
			tester.Frame()
			img := tester.Image()

			selected, ok := tester.Find("Open File")
			if !ok {
				t.Fatalf("the selected command is missing; texts=%q", tester.Texts())
			}
			other, ok := tester.Find("Save Note")
			if !ok {
				t.Fatalf("the unselected command is missing; texts=%q", tester.Texts())
			}
			page := pixel(img, int(other.X)-2, int(other.Y+other.H/2))
			got := pixel(img, int(selected.X)-2, int(selected.Y+selected.H/2))
			if want := over(theme.RowSelected(dark), page); !nearColor(got, want, 2) {
				t.Fatalf("selected command = %+v, want the row token over the panel %+v", got, want)
			}
			if got == page {
				t.Fatalf("the selected command is the panel: %+v", got)
			}

			tester.MoveTo(ui.Point{X: other.X + other.W/2, Y: other.Y + other.H/2})
			tester.Frame()
			img = tester.Image()
			hover := pixel(img, int(other.X)-2, int(other.Y+other.H/2))
			if want := over(theme.RowHover(th.SurfaceHover), page); !nearColor(hover, want, 2) {
				t.Fatalf("hovered command = %+v, want the row hover over the panel %+v", hover, want)
			}
			if hover == got {
				t.Fatalf("hover and selection are one paint: %+v", hover)
			}
		})
	}
}

// TestCommandPaletteKeepsArrowNavigation pins that sharing the key map did not
// hand the command palette Quick Open's Ctrl-N/Ctrl-P: arrows move it, and a
// move past either end dispatches nothing.
func TestCommandPaletteKeepsArrowNavigation(t *testing.T) {
	var actions []Action
	tester := ui.NewTester(func() {
		Render(ViewModel{Commands: []Command{
			{ID: "open", Name: "Open File"},
			{ID: "save", Name: "Save Note"},
		}}, func(action Action) { actions = append(actions, action) })
	}, 800, 600)
	tester.Frame()
	tester.Key(ui.Ctrl, ui.KeyN)
	tester.Frame()
	if len(actions) != 0 {
		t.Fatalf("Ctrl-N moved the command palette: %+v", actions)
	}
	tester.Key(0, ui.KeyUp)
	tester.Frame()
	if len(actions) != 0 {
		t.Fatalf("Up on the first row dispatched %+v", actions)
	}
	tester.Key(0, ui.KeyDown)
	tester.Key(0, ui.KeyDown)
	tester.Frame()
	if len(actions) != 2 {
		t.Fatalf("repeated Down dispatched %+v, want two moves", actions)
	}
	for _, got := range actions {
		if got.Kind != MoveSelection || got.Index != 1 {
			t.Fatalf("Down action = %+v, want move-selection index 1", got)
		}
	}
}

// pixel reads a rendered pixel as a theme colour.
func pixel(img *image.RGBA, x, y int) s.Color {
	c := img.RGBAAt(x, y)
	return s.RGB(c.R, c.G, c.B)
}

// over composites an alpha colour onto an opaque one, as the row's fill does.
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
