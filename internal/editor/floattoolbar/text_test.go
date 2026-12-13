package floattoolbar

import (
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// The bar is drawn at a known spot on a light page at scale 1, so a test can
// name the pixels it means; the bar's own surface is dark in every appearance.
const (
	barX, barY = 10, 10
)

// renderBar draws one frame of a bar sized by its own buttons. The size is
// taken inside the frame because a word is measured by the font, and the test
// then holds the drawn boxes against that same measurement.
func renderBar(t *testing.T, buttons []Button) (*ui.Tester, ui.Rect) {
	t.Helper()
	var rect ui.Rect
	tt := ui.NewTester(func() {
		w, h := BarSize(buttons)
		rect = ui.Rect{X: barX, Y: barY, W: w, H: h}
		ui.Themed(ui.LightTheme()).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#fbfbfb"))).Children(func() {
			Render(Model{Rect: rect, Veil: 1, Open: true, Buttons: buttons})
		})
	}, 400, 120)
	tt.SetScale(1)
	tt.Frame()
	return tt, rect
}

// TestABarSizesItselfByItsWords is the reason BarSize takes the buttons and a
// context instead of a count: two words are not two marks, and only the font
// knows by how much.
func TestABarSizesItselfByItsWords(t *testing.T) {
	buttons := []Button{
		{ID: "lang", Text: "mermaid"},
		{ID: "mode", Text: "Preview"},
	}
	var first, second, bar float32
	tt := ui.NewTester(func() {
		first = ChipWidth(buttons[0].Text)
		second = ChipWidth(buttons[1].Text)
		bar, _ = BarSize(buttons)
	}, 10, 10)
	tt.Frame()

	if first <= ChipSize {
		t.Fatalf("mermaid measures %v, want more than a mark's %v", first, ChipSize)
	}
	if second <= ChipSize {
		t.Fatalf("Preview measures %v, want more than a mark's %v", second, ChipSize)
	}
	if want := first + second + 3*ButtonGap; bar-want > 0.01 || want-bar > 0.01 {
		t.Fatalf("two text chips = %v wide, want their words and air %v", bar, want)
	}
}

// TestATextChipIsMeasuredNamedAndSelected checks the chip's box, the name it
// answers to and the state it reports. Label falls back to Text, as a block
// action's chip does; a label of its own still names the control.
func TestATextChipIsMeasuredNamedAndSelected(t *testing.T) {
	buttons := []Button{
		{ID: "lang", Text: "mermaid", Label: "Language"},
		{ID: "mode", Text: "Preview", Active: true},
	}
	tt, rect := renderBar(t, buttons)

	if !tt.HasText("mermaid") || !tt.HasText("Preview") {
		t.Fatalf("the bar drew no words; texts=%v", tt.Texts())
	}
	lang, ok := tt.AccessNamed("Language")
	if !ok {
		t.Fatalf("the chip has no accessible name Language; texts=%v", tt.Texts())
	}
	if !lang.Focusable {
		t.Fatal("the text chip is not a Tab stop")
	}
	if lang.Description != "Language" {
		t.Fatalf("chip tooltip = %q, want its label %q", lang.Description, "Language")
	}
	if lang.Bounds.H != ChipSize || lang.Bounds.W <= ChipSize {
		t.Fatalf("chip = %v×%v, want a word's width past %v and the chip's %v height",
			lang.Bounds.W, lang.Bounds.H, ChipSize, ChipSize)
	}

	mode, ok := tt.AccessByRole(ui.RoleButton, "Preview")
	if !ok {
		t.Fatalf("the chip without a Label did not fall back to its Text; texts=%v", tt.Texts())
	}
	if mode.Description != "Preview" {
		t.Fatalf("chip tooltip = %q, want the Text fallback %q", mode.Description, "Preview")
	}
	if !mode.Checked && !mode.Selected {
		t.Fatal("the active text chip does not report its selected state")
	}
	if mode.Bounds.W <= ChipSize {
		t.Fatalf("the text chip drew as a mark's square: %v wide", mode.Bounds.W)
	}
	if got := lang.Bounds.W + mode.Bounds.W + 3*ButtonGap; got-rect.W > 1 || rect.W-got > 1 {
		t.Fatalf("chips and air = %v, want the bar's own %v", got, rect.W)
	}
}

// TestTextWinsOverIcon pins the one-or-the-other rule: Text is the chip's
// word even when an icon is also supplied, exactly as actionbutton reads a
// non-empty Text as a chip.
func TestTextWinsOverIcon(t *testing.T) {
	tt, _ := renderBar(t, []Button{{ID: "both", Text: "Bash", Icon: icons.AlignLeft()}})
	info, ok := tt.AccessByRole(ui.RoleButton, "Bash")
	if !ok {
		t.Fatalf("the text chip has no accessible name; texts=%v", tt.Texts())
	}
	if info.Bounds.W <= ChipSize {
		t.Fatalf("Text with an Icon drew a mark's %v square, want the measured word", info.Bounds.W)
	}
	if !tt.HasText("Bash") {
		t.Fatalf("the chip drew no word; texts=%v", tt.Texts())
	}
}

// TestAnActiveTextChipWearsTheSelectedWash checks the same lifted chip the
// marks use: SidebarSelected over the bar, with the words in SidebarText.
func TestAnActiveTextChipWearsTheSelectedWash(t *testing.T) {
	tt, rect := renderBar(t, []Button{{ID: "mode", Text: "Preview", Active: true}})
	info, ok := tt.AccessByRole(ui.RoleButton, "Preview")
	if !ok {
		t.Fatal("the active chip has no accessible name")
	}
	img := tt.Image()
	bar := at(img, barX+int(rect.W)/2, barY+2)
	fill := at(img, int(info.Bounds.X)+4, int(info.Bounds.Y+info.Bounds.H/2))
	sel := theme.SidebarSelected(true)
	want := s.RGB(bar.r, bar.g, bar.b).Mix(s.RGB(255, 255, 255), float32(sel.A)/255)
	if !nearRGB(fill, rgb{want.R, want.G, want.B}) {
		t.Fatalf("active chip fill = %+v, want SidebarSelected over the bar %+v", fill, want)
	}
}

// TestATextChipHoversAndPressesLikeAMark holds the shared neutral ladder: at
// rest the chip is the bar, hover lifts the row wash, and a press deepens it
// to the selected wash.
func TestATextChipHoversAndPressesLikeAMark(t *testing.T) {
	tt, rect := renderBar(t, []Button{{ID: "mode", Text: "Preview"}})
	info, ok := tt.AccessByRole(ui.RoleButton, "Preview")
	if !ok {
		t.Fatal("the chip has no accessible name")
	}
	img := tt.Image()
	bar := at(img, barX+int(rect.W)/2, barY+2)
	x, y := int(info.Bounds.X)+4, int(info.Bounds.Y+info.Bounds.H/2)
	if got := at(img, x, y); !nearRGB(got, bar) {
		t.Fatalf("resting chip = %+v, want the bar's own surface %+v", got, bar)
	}

	cx, cy := info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2
	tt.MoveTo(ui.Point{X: cx, Y: cy})
	tt.Frame()
	hover := at(tt.Image(), x, y)
	row := theme.RowSelected(true)
	wantHover := s.RGB(bar.r, bar.g, bar.b).Mix(s.RGB(255, 255, 255), float32(row.A)/255)
	if !nearRGB(hover, rgb{wantHover.R, wantHover.G, wantHover.B}) {
		t.Fatalf("hovered chip = %+v, want the row wash %+v", hover, wantHover)
	}

	tt.Press(ui.Point{X: cx, Y: cy}, 0)
	tt.Frame()
	press := at(tt.Image(), x, y)
	sel := theme.SidebarSelected(true)
	wantPress := s.RGB(bar.r, bar.g, bar.b).Mix(s.RGB(255, 255, 255), float32(sel.A)/255)
	if !nearRGB(press, rgb{wantPress.R, wantPress.G, wantPress.B}) {
		t.Fatalf("pressed chip = %+v, want the selected wash %+v", press, wantPress)
	}
	tt.Release(ui.Point{X: cx, Y: cy})
}

// TestADangerTextChipKeepsItsWordReadable: on the bar's Slot(true) the theme's
// danger red is under the 4.5:1 words floor (4.0:1 in the dark appearance,
// 3.1:1 in the light one, whose #dc2626 is used beside a light page). A word
// cannot lean on a glyph's shape, so the chip carries danger in its wash and
// keeps SidebarText words: white over every danger wash is above 10:1.
func TestADangerTextChipKeepsItsWordReadable(t *testing.T) {
	tt, rect := renderBar(t, []Button{{ID: "delete", Text: "Delete", Danger: true}})
	info, ok := tt.AccessByRole(ui.RoleButton, "Delete")
	if !ok {
		t.Fatal("the danger chip has no accessible name")
	}
	danger := ui.LightTheme().Danger
	img := tt.Image()
	bar := at(img, barX+int(rect.W)/2, barY+2)
	ground := s.RGB(bar.r, bar.g, bar.b)
	words := theme.SidebarText(true)

	x, y := int(info.Bounds.X)+4, int(info.Bounds.Y+info.Bounds.H/2)
	check := func(name string, tint float32) {
		t.Helper()
		fill := at(tt.Image(), x, y)
		want := ground.Mix(danger, tint)
		if !nearRGB(fill, rgb{want.R, want.G, want.B}) {
			t.Fatalf("%s danger wash = %+v, want %+v", name, fill, want)
		}
		if got := contrast(words, s.RGB(fill.r, fill.g, fill.b)); got < 4.5 {
			t.Fatalf("%s danger words = %.2f:1, want at least 4.5:1", name, got)
		}
	}
	check("resting", dangerTextRestTint)

	cx, cy := info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2
	tt.MoveTo(ui.Point{X: cx, Y: cy})
	tt.Frame()
	check("hovered", dangerTextHoverTint)

	tt.Press(ui.Point{X: cx, Y: cy}, 0)
	tt.Frame()
	check("pressed", dangerTextPressedTint)
	tt.Release(ui.Point{X: cx, Y: cy})
}

// contrast is the WCAG relative-luminance ratio of two opaque colours.
func contrast(a, b s.Color) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func luminance(c s.Color) float64 {
	channel := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}
