package backlinks

// TestBacklinkShots renders the rebuilt popup at two device pixels per DIP, in
// both appearances, when TARN_BACKLINK_SHOT_DIR is set. The scenes are the
// acceptance frames: two sections with a preview, the preview dropped in a
// narrow window, an empty incoming section, and the card beside the search
// pane so the family's shared card/row language is visible.

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/features/search"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	pickerui "github.com/wheregrassdreams/tarn/internal/ui/widgets/picker"
	"github.com/wheregrassdreams/tarn/vault/links"
)

func shotModel() Model {
	incoming := []links.BacklinkSource{
		{Source: "Projects/Atlas/Overview.md", Start: 0, Count: 2},
		{Source: "Journal/2026-11-12.md", Start: 0},
		{Source: "Projects/Atlas/Design Notes.md", Start: 0},
		{Source: "Home.md", Start: 0},
	}
	outgoing := []links.Link{
		{Target: "Projects/Atlas/Sources.md"},
		{Target: "Journal/Reading list.md"},
	}
	return Model{
		Ready:    true,
		Incoming: incoming,
		Outgoing: outgoing,
		Context: func(string, int) Quote {
			lines := []string{
				"The atlas keeps its shape from the first sketch.",
				"This note links to Atlas while the surface is still open.",
				"Rows are read at a glance: a mark, a title, the line that matched.",
				"Nothing behind the pane is asked to move.",
			}
			line := lines[1]
			start := strings.Index(line, "Atlas")
			return Quote{Lines: lines, Focus: 1, Start: start, End: start + len("Atlas")}
		},
	}
}

func TestBacklinkShots(t *testing.T) {
	dir := os.Getenv("TARN_BACKLINK_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_BACKLINK_SHOT_DIR is unset; backlink shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	type scene struct {
		name  string
		model Model
		width int
	}
	model := shotModel()
	scenes := []scene{
		{name: "two-sections", model: model, width: 960},
		{name: "narrow", model: model, width: 700},
		{name: "empty", model: Model{Ready: true, Outgoing: model.Outgoing}, width: 960},
	}
	for _, dark := range []bool{true, false} {
		for _, sc := range scenes {
			dark, sc := dark, sc
			t.Run(sc.name, func(t *testing.T) {
				img := shotBacklinks(t, sc.model, sc.width, 760, dark, false)
				writeShot(t, dir, sc.name, dark, img)
			})
		}
		t.Run("family", func(t *testing.T) {
			left := shotBacklinks(t, shotModel(), 900, 800, dark, true)
			right := shotSearch(t, 900, 800, dark)
			writeShot(t, dir, "family", dark, stitchShots(dark, left, right))
		})
	}
}

// shotBacklinks renders the popup over a page so the scrim has something to
// cover. When cropped, it returns the 760×480 card alone.
func shotBacklinks(t *testing.T, model Model, width, height int, dark, cropped bool) image.Image {
	t.Helper()
	var state pickerui.State
	tester := ui.NewTesterWith(func() {
		shotPage(dark)
		Render(model, &state, func(Action) {})
	}, float32(width), float32(height), ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}, Dark: dark})
	tester.SetScale(2)
	tester.Frame()
	img := tester.Image()
	if !cropped {
		return img
	}
	// The card is centred: 760×480 in a 900×800 window.
	left := (width - 760) / 2
	top := (height - 480) / 2
	return img.SubImage(image.Rect(left*2, top*2, (left+760)*2, (top+480)*2))
}

// shotSearch renders the workspace search pane, the family's other large
// member, on the same page and at the same scale.
func shotSearch(t *testing.T, width, height int, dark bool) image.Image {
	t.Helper()
	handle := search.NewWorkspaceHandle()
	handle.Open()
	handle.Apply(search.WorkspaceAction{Kind: search.WorkspaceQueryChanged, Query: "atlas"})
	handle.Apply(search.WorkspaceAction{Kind: search.WorkspaceMoveSelection, Index: 2})
	view := search.WorkspaceView{
		Availability:  search.Ready,
		CanChangeMode: true,
		VaultName:     "Data Vault",
		Results: []search.Result{
			{Path: "Projects/Atlas/Overview.md", Title: "Overview", PathLabel: "Projects/Atlas/Overview.md", Snippet: "needle in the atlas"},
			{Path: "Projects/Atlas/Rendering Notes.md", Title: "Rendering Notes", PathLabel: "Projects/Atlas/Rendering Notes.md", Snippet: "needle in rendering"},
			{Path: "Projects/Atlas/Design Notes.md", Title: "Design Notes", PathLabel: "Projects/Atlas/Design Notes.md", Snippet: "needle in design"},
			{Path: "Journal/2026-11-12.md", Title: "2026-11-12", PathLabel: "Journal/2026-11-12.md", Snippet: "needle in the journal"},
			{Path: "Home.md", Title: "Home", PathLabel: "Home.md", Snippet: "needle in home"},
			{Path: "Projects/Atlas/Sources.md", Title: "Sources", PathLabel: "Projects/Atlas/Sources.md", Snippet: "needle in sources"},
		},
	}
	tester := ui.NewTesterWith(func() {
		shotPage(dark)
		handle.Render(view, nil)
	}, float32(width), float32(height), ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}, Dark: dark})
	tester.SetScale(2)
	tester.Frame()
	img := tester.Image()
	// 686×640, centred in 900×800.
	left := (width - 686) / 2
	top := (height - 640) / 2
	return img.SubImage(image.Rect(left*2, top*2, (left+686)*2, (top+640)*2))
}

// stitchShots puts the two cards on one canvas, 40 DIP apart, with the
// window's own base behind them.
func stitchShots(dark bool, left, right image.Image) image.Image {
	const gap, margin = 40, 40
	lb, rb := left.Bounds(), right.Bounds()
	w := lb.Dx() + rb.Dx() + (gap+2*margin)*2
	h := max(lb.Dy(), rb.Dy()) + 2*margin*2
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	canvas := theme.Canvas(dark)
	draw.Draw(out, out.Bounds(), &image.Uniform{C: color.RGBA{R: canvas.R, G: canvas.G, B: canvas.B, A: 255}}, image.Point{}, draw.Src)
	draw.Draw(out, image.Rect(margin*2, (h-lb.Dy())/2, margin*2+lb.Dx(), (h-lb.Dy())/2+lb.Dy()), left, lb.Min, draw.Over)
	x := margin*2 + lb.Dx() + gap*2
	draw.Draw(out, image.Rect(x, (h-rb.Dy())/2, x+rb.Dx(), (h-rb.Dy())/2+rb.Dy()), right, rb.Min, draw.Over)
	return out
}

func writeShot(t *testing.T, dir, name string, dark bool, img image.Image) {
	t.Helper()
	if img == nil {
		t.Fatal("the tester drew no image")
	}
	file := name + "-dark.png"
	if !dark {
		file = name + "-light.png"
	}
	f, err := os.Create(filepath.Join(dir, file))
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
}

// shotPage is the same quiet page the search and picker shots use, so the two
// cards are judged against one backdrop.
func shotPage(dark bool) {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Canvas(dark))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Box().Style(s.Width(220), s.Height(s.Fill), s.Background(theme.Chrome(dark)))
			ui.Column().Style(s.Grow(1), s.Padding(64, 72), s.Gap(14)).Children(func() {
				ui.Text("Atlas overview").Style(s.FontSize(30), s.FontWeight(700), s.TextColor(s.Palette.
					Text), s.SingleLine(true))
				ui.Text("A calm page under the picker family.").Style(s.FontSize(14), s.TextColor(s.Palette.
					TextMuted), s.SingleLine(true))
				ui.Text("Rows are read at a glance: a mark, a title, and a line of context when the column is gone.").
					Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.MaxWidth(720))
			})
		})
	})
}
