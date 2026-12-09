package backlinks

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	pickerui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/picker"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/vault/links"
)

// TestBacklinksDrawsTheShellsGeometry pins the rebuilt popup to the shell, not
// to the popup's old card: 40 DIP rows with the family's 24/r6 indicator tile,
// the shell's paper, its concentric radius, and the one hairline that divides
// the list from the preview column.
func TestBacklinksDrawsTheShellsGeometry(t *testing.T) {
	if pickerui.RowHeight != 40 || pickerui.IndicatorSize != 24 || pickerui.IndicatorRadius != 6 {
		t.Fatalf("shell row = %v/%v/%v, want 40/24/6", pickerui.RowHeight, pickerui.IndicatorSize, pickerui.IndicatorRadius)
	}
	if pickerui.PanelRadius != theme.CardRadius || pickerui.RowRadius != pickerui.PanelRadius-pickerui.PanelPadding {
		t.Fatalf("shell radii are not the card's: panel %v row %v", pickerui.PanelRadius, pickerui.RowRadius)
	}
	if pickerui.RowRadius == 7 {
		t.Fatal("the shell still carries the old 7 DIP row radius")
	}
}

func TestRenderedRowIsFortyWithTheIndicatorTileOnShellPaper(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%v", dark), func(t *testing.T) {
			model := Model{
				Ready: true,
				Incoming: []links.BacklinkSource{
					{Source: "alpha/one.md", Start: 0},
					{Source: "beta/two.md", Start: 0},
				},
				Outgoing: []links.Link{{Target: "guide/target"}},
			}
			var state pickerui.State
			var th ui.Theme
			tester := ui.NewTesterWith(func(c *ui.Context) {
				th = *c.Theme()
				Render(c, model, &state, func(Action) {})
			}, 900, 700, ui.TesterOptions{Dark: dark})
			tester.Frame()
			row, ok := tester.Find(i18n.VaultBacklinkSourceLabel("alpha/one.md"))
			if !ok {
				t.Fatalf("the first row is missing: %q", tester.Texts())
			}
			if row.H != pickerui.RowHeight {
				t.Fatalf("row height = %v, want the shell's %v", row.H, pickerui.RowHeight)
			}
			// The first row is selected; its second neighbour is bare paper
			// inside the row, which is where the tile's size is measured.
			unselected, ok := tester.Find(i18n.VaultBacklinkSourceLabel("beta/two.md"))
			if !ok {
				t.Fatalf("the second row is missing: %q", tester.Texts())
			}
			img := tester.Image()

			// The list's ground is the shell's paper: the row's own wash is
			// neutral and translucent, and the padding beside it is bare.
			paper := theme.Paper(th.Dark)
			got := pixel(img, int(row.X)-4, int(row.Y+row.H/2))
			if !nearColor(got, paper, 2) {
				t.Fatalf("the list's ground = %+v, want theme.Paper %+v", got, paper)
			}

			// The leading tile is the family's 24 DIP theme.Slot square. Its
			// left edge is the row's pad; 4 DIP in is inside the tile and
			// still outside the 14 DIP glyph.
			tileX := int(row.X+pickerui.RowPadX) + 4
			got = pixel(img, tileX, int(unselected.Y+unselected.H/2))
			if want := theme.Slot(th.Dark); !nearColor(got, want, 2) {
				t.Fatalf("indicator tile = %+v, want theme.Slot %+v", got, want)
			}
			// One DIP past the tile is paper again, which pins its width and
			// proves it is not a bare glyph or an 18 DIP slot.
			afterTile := int(row.X + pickerui.RowPadX + pickerui.IndicatorSize + 2)
			got = pixel(img, afterTile, int(unselected.Y+unselected.H/2))
			if !nearColor(got, paper, 2) {
				t.Fatalf("after the tile = %+v, want paper %+v at x=%d", got, paper, afterTile)
			}

			// The two columns are divided by one DIP of theme.PaperBorder.
			// row.X is the list's content edge: the card's border and the
			// list's 6 DIP padding are outside it, and the row's own 8 DIP
			// padding is inside. So the seam is the list column's whole box
			// from the card's border in: the row's left edge less that
			// padding, plus the column's 437.
			layout := pickerui.Geometry(900, true)
			listWidth := layout.Width - 2*pickerui.PanelBorder -
				pickerui.Hairline - layout.PreviewWidth
			dividerX := int(row.X-pickerui.PanelPadding) + int(listWidth)
			got = pixel(img, dividerX, int(row.Y+row.H/2))
			want := over(theme.PaperBorder(th.Dark), paper)
			if !nearColor(got, want, 2) {
				t.Fatalf("column divider = %+v, want PaperBorder over paper %+v at x=%d", got, want, dividerX)
			}

			// The card is rounded: its very corner is not paper.
			cardLeft := int(row.X - pickerui.PanelPadding - pickerui.PanelBorder)
			cardTop := int((700 - pickerui.DefaultHeight) / 2)
			corner := pixel(img, cardLeft, cardTop)
			if nearColor(corner, paper, 6) {
				t.Fatalf("the card's corner is paper: %+v", corner)
			}
		})
	}
}

// TestPreviewColumnAppearsAt720AndDropsBelow pins the design's threshold: the
// column is there at 720 and gone at 719, and a narrow frame carries the
// matched line in the row's caption instead.
func TestPreviewColumnAppearsAt720AndDropsBelow(t *testing.T) {
	model := Model{
		Ready:    true,
		Incoming: []links.BacklinkSource{{Source: "alpha/source.md", Start: 4}},
		Context: func(string, int) Quote {
			return Quote{Lines: []string{"The note links to source.", "", "After."}, Focus: 0, Start: 22, End: 27}
		},
	}
	for _, tc := range []struct {
		width  int
		column bool
	}{
		{900, true},
		{720, true},
		{719, false},
		{700, false},
	} {
		t.Run(fmt.Sprintf("width=%d", tc.width), func(t *testing.T) {
			var state pickerui.State
			tester := ui.NewTester(func(c *ui.Context) {
				Render(c, model, &state, func(Action) {})
			}, tc.width, 700)
			tester.Frame()
			_, hasColumn := tester.Find("Markdown · alpha/source.md")
			if hasColumn != tc.column {
				t.Fatalf("preview column at %d = %v, want %v; texts=%q", tc.width, hasColumn, tc.column, tester.Texts())
			}
			if !tc.column {
				// With the column gone the row's caption carries the matched
				// line, so the narrow row still says why it is listed.
				if !tester.HasText("The note links to source.") {
					t.Fatalf("narrow row lost its context caption: %q", tester.Texts())
				}
			}
		})
	}
}
