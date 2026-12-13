package inlineui

// TestPickerShots renders the small member's acceptance states at two device
// pixels per DIP, in both appearances, when TARN_PICKER_SHOT_DIR is set. The
// scenes are the ones the family asks for: eight candidates with a middle row
// selected, the first row selected, a long path pair whose captions show
// middle ellipsis, the create state, a scrolled list, and a Home row whose
// caption has nothing to add.

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

type pickerShot struct {
	name     string
	query    string
	items    []Suggestion
	selected int
	height   int
	anchorX  float32
	anchorY  float32
	mainW    float32
	token    string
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

func pickerShotPicture() *ui.Bitmap {
	const edge = 64
	img := image.NewRGBA(image.Rect(0, 0, edge, edge))
	for y := 0; y < edge; y++ {
		for x := 0; x < edge; x++ {
			t := float32(y) / edge
			c := color.RGBA{R: uint8(92 + 120*t), G: uint8(138 + 70*t), B: uint8(190 + 30*t), A: 255}
			if t > 0.66 {
				c = color.RGBA{R: uint8(58 + 30*(t-0.66)), G: uint8(84 + 24*(t-0.66)), B: uint8(48 + 12*(t-0.66)), A: 255}
			}
			dx, dy := float32(x)-46, float32(y)-18
			if dx*dx+dy*dy < 40 {
				c = color.RGBA{R: 246, G: 226, B: 158, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return ui.NewBitmap(img)
}

func TestPickerShots(t *testing.T) {
	dir := os.Getenv("TARN_PICKER_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_PICKER_SHOT_DIR is unset; picker shots are opt-in")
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
			{Target: "Assets/diagram.png", Title: "diagram", Thumbnail: pickerShotPicture()},
			{Target: "Attachments/diagram.png", Title: "diagram"},
		}},
		{name: "long-path", query: "diagram", selected: 1, items: []Suggestion{
			{Target: "Collections/Projects/Atlas/2026/December/Assets/diagram.png", Title: "diagram"},
			{Target: "Collections/Projects/Atlas/2026/December/Attachments/diagram.png", Title: "diagram"},
		}},
		{name: "create", query: "Rendering Notes"},
		{name: "home", query: "home", items: []Suggestion{{Target: "Home.md", Title: "Home"}}},
		{name: "scrolled", query: "note", selected: 7, height: 300, items: pickerShotItems()},
		// The trigger line stays visible on a page too short for the whole
		// list (the panel is capped above it and the rows scroll), and on a
		// tall page where the panel fits below it.
		{name: "short-page", query: "note", selected: 3, height: 420, anchorY: 150, items: pickerShotItems()},
		{name: "tall-page", query: "note", selected: 3, height: 1000, anchorY: 150, items: pickerShotItems()},
		// A trigger near the page's bottom edge: above is the only side with
		// room, so the panel flips and is still capped below its natural
		// height.
		{name: "bottom-edge", query: "note", selected: 3, height: 460, anchorY: 380, items: pickerShotItems()},
		// A trigger near the window's right edge: the leading edge is still
		// the token's, so the panel starts exactly where the token does and
		// spills past the page card before the window ever clamps it.
		{name: "aligned-right", query: "note", selected: 3, anchorX: 540, items: pickerShotItems()},
		// One step further right: the panel would cross the window's inner
		// edge, so only now is the leading edge clamped.
		{name: "spill", query: "note", selected: 3, anchorX: 720, token: "[[Home]]", items: pickerShotItems()},
		{name: "spill-left", query: "note", selected: 3, anchorX: 260, items: pickerShotItems()},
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
				anchorX := scene.anchorX
				if anchorX == 0 {
					anchorX = 306
				}
				anchorY := scene.anchorY
				if anchorY == 0 {
					anchorY = 150
				}
				mainW := scene.mainW
				if mainW == 0 {
					mainW = 600
				}
				bounds := Bounds(viewport, shotAnchor(anchorX, anchorY), 0, frame.RowCount())
				token := scene.token
				if token == "" {
					token = "[[Rendering Notes]]"
				}
				popup.SetBounds(bounds)
				frame = popup.Frame()
				tt := ui.NewTesterWith(func() {
					pickerShotPage(dark, mainW, anchorX, anchorY, token)
					Render(frame, nil)
				}, 900, float32(height), ui.TesterOptions{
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

// shotAnchor is the token and line band a rendered scene anchors on. The line
// is taller than the token on both sides, as real line leading is.
func shotAnchor(x, y float32) Anchor {
	return Anchor{
		Token: ui.Rect{X: x, Y: y, W: 40, H: 18},
		Line:  ui.Rect{X: x - 20, Y: y - 6, W: 420, H: 30},
	}
}

// pickerShotPage puts the picker over a page with a caret line, so it is
// judged against a document rather than a flat colour.
func pickerShotPage(dark bool, mainW, anchorX, anchorY float32, token string) {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Canvas(dark))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Box().Style(s.Width(220), s.Height(s.Fill), s.Background(theme.Chrome(dark)))
			page := ui.Box().Style(s.Width(mainW), s.Height(s.Fill), s.Background(theme.Paper(dark)), s.BorderWidth(theme.CardBorderWidth), s.BorderColor(theme.PaperBorder(dark)), s.Overflow(s.Clip))
			page.Children(func() {
				ui.Text(token).Style(s.Position(s.Absolute), s.Left(anchorX-220), s.Top(anchorY), s.FontSize(15), s.TextColor(s.Palette.
					Text), s.SingleLine(true))
				ui.Column().Style(s.Width(s.Fill), s.Padding(48, 48), s.Gap(14)).Children(func() {
					ui.Text("Atlas overview").Style(s.FontSize(30), s.FontWeight(700), s.TextColor(s.Palette.
						Text), s.SingleLine(true), s.Ellipsis("…"))
					ui.Text("The page keeps its shape while the link picker arrives.").Style(s.FontSize(14), s.TextColor(s.Palette.
						TextMuted), s.SingleLine(true), s.Ellipsis("…"))
					// Room for the trigger line: the scene draws "[[Rendering
					// Notes]]" at the anchor's y, so the body starts below it
					// rather than under it.
					ui.Box().Style(s.Height(96))
					for _, line := range []string{
						"Rows are read at a glance: a mark, a title, and the path only when it tells the reader something new.",
						"A completion list of six reserves no scrollbar lane; the lane belongs to a list that overflows and is moving.",
						"Selection is one neutral wash, the same one the search pane uses; the accent stays for focus.",
					} {
						ui.Text(line).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.MaxWidth(mainW-96))
					}
				})
			})
			ui.Spacer()
		})
	})
}
