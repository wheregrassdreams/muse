package search

// TestSearchShots renders the surface's acceptance states at two device
// pixels per DIP, in both appearances, when TARN_SEARCH_SHOT_DIR is set. The
// scenes are the ones a reviewer compares against the reference: the empty
// pane, recent notes, a result list, keyboard selection on a middle row, a
// long title, and a scrolled list. The footer is in every frame by design.

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

type shotScene struct {
	name     string
	query    string
	recent   bool
	selected int
	results  []Result
	recents  []RecentItem
	reveal   bool
}

func shotResults(n int, long bool) []Result {
	notes := []struct{ path, title, snippet string }{
		{"Projects/Atlas/Overview.md", "Overview", "needle in the atlas"},
		{"Projects/Atlas/Rendering Notes.md", "Rendering Notes", "needle in rendering"},
		{"Journal/Day one.md", "Day one", "needle in the journal"},
		{"Home.md", "Home", "needle in home"},
		{"Projects/Atlas/Design Notes.md", "Design Notes", "needle in design"},
		{"Journal/Day two.md", "Day two", "needle in day two"},
		{"Projects/Atlas/Meeting notes.md", "Meeting notes", "needle in the meeting"},
		{"ATTRIBUTION.md", "ATTRIBUTION", "needle in attribution"},
		{"Projects/Atlas/Sources.md", "Sources", "needle in sources"},
		{"Journal/Week two.md", "Week two", "needle in week two"},
		{"Projects/Search plan.md", "Search plan", "needle in the plan"},
		{"Journal/Reading list.md", "Reading list", "needle in the list"},
		{"Projects/Atlas/Long.md", "Long", "needle in long"},
		{"Home-again.md", "Home again", "needle again"}}
	if long {
		notes[2].title = "Bresenham 算法推导：从连续直线到离散像素，公式推导速览、边界条件与误差累积的完整说明，以及端点取舍、整数化处理、斜率反转与八分圆对称性的逐段推演"
	}
	out := make([]Result, 0, n)
	for i := 0; i < n && i < len(notes); i++ {
		out = append(out, Result{
			Path: notes[i].path, Title: notes[i].title, PathLabel: notes[i].path,
			Snippet: notes[i].snippet,
		})
	}
	return out
}

// shotPicture is a small landscape: sky, sun and a green bank. At 40 DIP it is
// asked to read as a photograph rather than as a coloured square, so the
// thumbnails are judged on whether the slot says "picture".
func shotPicture() *ui.Bitmap {
	const edge = 80
	img := image.NewRGBA(image.Rect(0, 0, edge, edge))
	for y := 0; y < edge; y++ {
		t := float32(y) / edge
		for x := 0; x < edge; x++ {
			var c color.RGBA
			switch {
			case t < 0.62:
				blend := t / 0.62
				c = color.RGBA{
					R: uint8(88 + 120*blend),
					G: uint8(132 + 90*blend),
					B: uint8(186 + 40*blend),
					A: 255,
				}
			case t < 0.70:
				c = color.RGBA{R: 96, G: 116, B: 74, A: 255}
			default:
				depth := (t - 0.70) / 0.30
				c = color.RGBA{
					R: uint8(58 + 40*depth),
					G: uint8(82 + 30*depth),
					B: uint8(46 + 16*depth),
					A: 255,
				}
			}
			dx, dy := float32(x)-60, float32(y)-22
			if dx*dx+dy*dy < 64 {
				c = color.RGBA{R: 246, G: 224, B: 152, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return ui.NewBitmap(img)
}

func shotThumbnailResults() []Result {
	return []Result{
		{Path: "Assets/Painting.png", Title: "Painting", PathLabel: "Assets/Painting.png",
			Snippet: "an image row whose picture is ready", Thumbnail: shotPicture()},
		{Path: "Assets/Still loading.png", Title: "Still loading", PathLabel: "Assets/Still loading.png",
			Snippet: "an image row whose picture is not ready"},
		{Path: "Projects/Atlas/Overview.md", Title: "Overview", PathLabel: "Projects/Atlas/Overview.md",
			Snippet: "a Markdown row keeps its Note glyph"},
		{Path: "Home.md", Title: "Home", PathLabel: "Home.md", Snippet: "another Markdown row"},
	}
}

func shotRecents() []RecentItem {
	return []RecentItem{
		{Path: "Home.md", Title: "Home", PathLabel: "Home.md"},
		{Path: "Projects/Atlas/Overview.md", Title: "Overview", PathLabel: "Projects/Atlas/Overview.md"},
		{Path: "Journal/Day one.md", Title: "Day one", PathLabel: "Journal/Day one.md"},
		{Path: "Projects/Atlas/Design Notes.md", Title: "Design Notes", PathLabel: "Projects/Atlas/Design Notes.md"},
		{Path: "ATTRIBUTION.md", Title: "ATTRIBUTION", PathLabel: "ATTRIBUTION.md"},
	}
}

func TestSearchShots(t *testing.T) {
	dir := os.Getenv("TARN_SEARCH_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_SEARCH_SHOT_DIR is unset; search shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	scenes := []shotScene{
		{name: "empty"},
		{name: "recent", recent: true, recents: shotRecents()},
		{name: "results", query: "needle", results: shotResults(6, false)},
		{name: "selection", query: "needle", selected: 3, results: shotResults(6, false)},
		{name: "long-title", query: "needle", selected: 2, results: shotResults(5, true)},
		{name: "scrolled", query: "needle", selected: 11, reveal: true, results: shotResults(14, false)},
		{name: "thumbs", query: "needle", results: shotThumbnailResults()},
	}
	for _, dark := range []bool{true, false} {
		for _, scene := range scenes {
			dark, scene := dark, scene
			t.Run(scene.name, func(t *testing.T) {
				st := newWorkspaceState()
				st.show()
				if scene.query != "" {
					st.setQuery(scene.query)
				}
				st.selected = scene.selected
				st.revealSelection = scene.reveal
				view := WorkspaceView{
					Availability:  Ready,
					CanChangeMode: true,
					VaultName:     "Data Vault",
					Results:       scene.results,
					Recent:        scene.recents,
				}
				tt := ui.NewTesterWith(func() {
					shotPage(dark)
					render(&st, view, nil)
				}, 1400, 900, ui.TesterOptions{
					Preferences: ui.Preferences{ReduceMotion: true},
					Dark:        dark,
				})
				tt.SetScale(2)
				tt.Frame()
				tt.Frame()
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

// shotPage gives the dialog something to float over, so the sheet is judged
// against a page rather than against a flat colour.
func shotPage(dark bool) {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Canvas(dark))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Box().Style(s.Width(220), s.Height(s.Fill), s.Background(theme.Chrome(dark)))
			ui.Column().Style(s.Grow(1), s.Padding(48, 64), s.Gap(14)).Children(func() {
				ui.Text("Atlas overview").Style(s.FontSize(30), s.FontWeight(700), s.TextColor(s.Palette.
					Text), s.SingleLine(true))
				ui.Text("A calm page under the search surface.").Style(s.FontSize(14), s.TextColor(s.Palette.
					TextMuted), s.SingleLine(true))
				for _, line := range []string{
					strings.Repeat("The page keeps its shape while the search surface arrives. ", 3),
					strings.Repeat("Rows are read at a glance: a mark, a title, a kind. ", 3),
					strings.Repeat("Nothing behind the pane is asked to move. ", 3),
				} {
					ui.Text(line).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.MaxWidth(760))
				}
			})
		})
	})
}
