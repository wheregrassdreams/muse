package inlineui

// TestPickerShots renders the small member's acceptance states at two device
// pixels per DIP, in both appearances, when MUSE_PICKER_SHOT_DIR is set. The
// scenes are the ones the family asks for: eight candidates with a middle row
// selected, the first row selected, a long path pair whose captions show
// middle ellipsis, the create state, a scrolled list, and a Home row whose
// caption has nothing to add.

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"muse/theme"
)

type pickerShot struct {
	name     string
	query    string
	items    []Suggestion
	selected int
	height   int
}

func pickerShotItems() []Suggestion {
	return []Suggestion{
		{Target: "Projects/Atlas/Overview.md", Title: "Overview"},
		{Target: "Projects/Atlas/Rendering Notes.md", Title: "Rendering Notes"},
		{Target: "Journal/Day one.md", Title: "Day one"},
		{Target: "Home.md", Title: "Home"},
		{Target: "Projects/Atlas/Design Notes.md", Title: "Design Notes"},
		{Target: "Journal/Day two.md", Title: "Day two"},
		{Target: "ATTRIBUTION.md", Title: "ATTRIBUTION"},
		{Target: "Projects/Atlas/Sources.md", Title: "Sources"},
	}
}

func TestPickerShots(t *testing.T) {
	dir := os.Getenv("MUSE_PICKER_SHOT_DIR")
	if dir == "" {
		t.Skip("MUSE_PICKER_SHOT_DIR is unset; picker shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// The app's source language is Chinese; the acceptance frames are read
	// in English so the hint verbs match the family note.
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)
	scenes := []pickerShot{
		{name: "selection", query: "note", selected: 3, items: pickerShotItems()},
		{name: "first", query: "note", selected: 0, items: pickerShotItems()},
		{name: "shared-basename", query: "diagram", selected: 1, items: []Suggestion{
			{Target: "Assets/diagram.png", Title: "diagram"},
			{Target: "Attachments/diagram.png", Title: "diagram"},
		}},
		{name: "long-path", query: "diagram", selected: 1, items: []Suggestion{
			{Target: "Collections/Projects/Atlas/2026/December/Assets/diagram.png", Title: "diagram"},
			{Target: "Collections/Projects/Atlas/2026/December/Attachments/diagram.png", Title: "diagram"},
		}},
		{name: "create", query: "Rendering Notes"},
		{name: "home", query: "home", items: []Suggestion{{Target: "Home.md", Title: "Home"}}},
		{name: "scrolled", query: "note", selected: 7, height: 300, items: pickerShotItems()},
	}
	for _, dark := range []bool{true, false} {
		for _, scene := range scenes {
			dark, scene := dark, scene
			t.Run(scene.name, func(t *testing.T) {
				var popup Popup
				popup.Replace(scene.query, 0, len(scene.query), scene.items)
				if scene.selected > 0 {
					popup.ApplyAction(Action{Kind: ActionSelectionChanged, Index: scene.selected})
				}
				frame := popup.Frame()
				height := 700
				viewport := ui.Rect{W: 900, H: float32(height)}
				if scene.height > 0 {
					height = scene.height
					viewport.H = float32(height)
				}
				bounds := Bounds(viewport, ui.Rect{X: 70, Y: 60, W: 2, H: 18}, 0, frame.RowCount())
				popup.SetBounds(bounds)
				frame = popup.Frame()
				tt := ui.NewTesterWith(func(c *ui.Context) {
					pickerShotPage(c, dark)
					Render(c, frame, nil)
				}, 900, height, ui.TesterOptions{
					Preferences: ui.Preferences{ReduceMotion: true},
					Dark:        dark,
				})
				tt.SetScale(2)
				for i := 0; i < 4; i++ {
					tt.Frame()
				}
				img := tt.Image()
				if img == nil {
					t.Fatal("the tester drew no image")
				}
				name := scene.name + "-dark.png"
				if !dark {
					name = scene.name + "-light.png"
				}
				f, err := os.Create(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(f, img); err != nil {
					_ = f.Close()
					t.Fatal(err)
				}
				if err := f.Close(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

// pickerShotPage puts the picker over a page with a caret line, so it is
// judged against a document rather than a flat colour.
func pickerShotPage(c *ui.Context, dark bool) {
	ui.Box(c).Fill().Background(theme.Canvas(dark)).Children(func() {
		ui.Row(c).Fill().Children(func() {
			ui.Box(c).Width(220).FillHeight().Background(theme.Chrome(dark))
			ui.Column(c).Grow(1).Padding(48, 64).Gap(14).Children(func() {
				ui.Text(c, "Atlas overview").FontSize(30).FontWeight(700).
					TextColor(c.Theme().Text).SingleLine()
				ui.Text(c, "The page keeps its shape while the link picker arrives.").FontSize(14).
					TextColor(c.Theme().TextMuted).SingleLine()
				ui.Text(c, "Read [[Rendering Notes]] beside the caret.").FontSize(15).
					TextColor(c.Theme().Text).SingleLine()
				for _, line := range []string{
					"Rows are read at a glance: a mark, a title, and the path only when it tells the reader something new.",
					"A completion list of six reserves no scrollbar lane; the lane belongs to a list that overflows and is moving.",
					"Selection is one neutral wash, the same one the search pane uses; the accent stays for focus.",
				} {
					ui.Text(c, line).FontSize(13).TextColor(c.Theme().TextMuted).Wrap().MaxWidth(760)
				}
			})
		})
	})
}
