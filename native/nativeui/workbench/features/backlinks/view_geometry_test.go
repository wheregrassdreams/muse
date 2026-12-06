package backlinks

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	"muse/locales"
	"muse/theme"
	"muse/ui/scrollbar"
	"muse/vault/links"
)

// TestCardRowsAndPaperAreTheFamilyNumbers pins the popup to the app's card and
// row ranks: 32 DIP rows over theme.Paper, a 1 DIP divider exactly at the
// list's column edge, and the 760×480 card dimensions.
func TestCardRowsAndPaperAreTheFamilyNumbers(t *testing.T) {
	if panelWidth != 760 || panelHeight != 480 || headerHeight != theme.ChromeBand {
		t.Fatalf("card = %v×%v header %v; want 760×480 with the 44 band", panelWidth, panelHeight, headerHeight)
	}
	if theme.CardRadius != 12 {
		t.Fatalf("card radius = %v, want 12", theme.CardRadius)
	}
	if rowHeight != 32 || rowRadius != 7 || rowPad != 8 {
		t.Fatalf("row = %v/%v/%v; want 32/7/8", rowHeight, rowRadius, rowPad)
	}
	if titleSize != 10.5 {
		t.Fatalf("title = %v; want the 10.5 eyebrow rank", titleSize)
	}
	if contextBandAlpha != 0.11 {
		t.Fatalf("context band = %v; want §3's 0.11 block fill", contextBandAlpha)
	}
}

func TestRenderedRowIsThirtyTwoOnTheCardPaper(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%v", dark), func(t *testing.T) {
			model := Model{Ready: true, Incoming: []links.BacklinkSource{{Source: "alpha/one.md"}, {Source: "beta/two.md"}}}
			var scroll ui.ScrollState
			var indicator scrollbar.Indicator
			var th ui.Theme
			tester := ui.NewTesterWith(func(c *ui.Context) {
				th = *c.Theme()
				Render(c, model, &scroll, &indicator, func(Action) {})
			}, 900, 700, ui.TesterOptions{Dark: dark})
			tester.Frame()
			row, ok := tester.Find(locales.VaultBacklinkSourceLabel("alpha/one.md"))
			if !ok {
				t.Fatalf("the first row is missing: %q", tester.Texts())
			}
			if row.H != 32 {
				t.Fatalf("row height = %v, want 32", row.H)
			}
			img := tester.Image()
			paper := pixel(img, int(row.X)-4, int(row.Y+row.H/2))
			if want := theme.Paper(th.Dark); !nearColor(paper, want, 2) {
				t.Fatalf("the list's ground = %+v, want theme.Paper %+v", paper, want)
			}
			// The two columns are split by one hairline at the list's own
			// width; row.X includes the card's border and the list pad.
			dividerX := int(row.X) + int(listWidth-rowPad)
			got := pixel(img, dividerX, int(row.Y+row.H/2))
			want := over(theme.Divider(th.Dark), theme.Paper(th.Dark))
			if !nearColor(got, want, 2) {
				t.Fatalf("column divider = %+v, want %+v at x=%d", got, want, dividerX)
			}
		})
	}
}
