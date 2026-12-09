package palette

import (
	"fmt"
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestShellDrawsTheScrimCardRowsAndFooter pins the shell's shape: the scrim
// over the page, the card, the two-rank row list with its selection, and the
// count footer under it.
func TestShellDrawsTheScrimCardRowsAndFooter(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%v", dark), func(t *testing.T) {
			var th ui.Theme
			var drawn []int
			selectedRow := -1
			tt := ui.NewTesterWith(func(c *ui.Context) {
				th = *c.Theme()
				drawn = drawn[:0]
				selectedRow = -1
				Render(c, Shell{
					Query:       "",
					Placeholder: "Search",
					Label:       "Palette",
					CountText:   "3 results",
					EmptyText:   "No matches",
					RowCount:    3,
					Selected:    1,
					RowHeight:   30,
					RowGap:      8,
					Row: func(c *ui.Context, index int, selected bool) {
						drawn = append(drawn, index)
						if selected {
							selectedRow = index
						}
						ui.Text(c, fmt.Sprintf("row-%d", index)).FontSize(12.5).
							TextColor(c.Theme().Text).SingleLine()
					},
				})
			}, 800, 600, ui.TesterOptions{Dark: dark})
			tt.Frame()

			if len(drawn) != 3 || drawn[0] != 0 || drawn[1] != 1 || drawn[2] != 2 {
				t.Fatalf("rows drawn = %v, want 0,1,2", drawn)
			}
			if selectedRow != 1 {
				t.Fatalf("selected row = %d, want 1", selectedRow)
			}
			first, ok := tt.Find("row-0")
			if !ok {
				t.Fatalf("row 0 missing; texts=%q", tt.Texts())
			}
			second, ok := tt.Find("row-1")
			if !ok {
				t.Fatalf("row 1 missing; texts=%q", tt.Texts())
			}
			// Text tops step by the row height plus the gap.
			if want := float32(30 + 8); second.Y-first.Y != want {
				t.Fatalf("row step = %v, want %v", second.Y-first.Y, want)
			}
			if !tt.HasText("3 results") {
				t.Fatalf("footer count missing; texts=%q", tt.Texts())
			}
			if tt.HasText("No matches") {
				t.Fatalf("empty state drawn with rows; texts=%q", tt.Texts())
			}

			img := tt.Image()
			card := colorAt(img, 125, 115)
			if !nearColor(card, th.Background, 2) {
				t.Fatalf("card pixel = %+v, want the theme background %+v", card, th.Background)
			}
			// The scrim is the same 0.32 black over the page, sampled away
			// from the card and its shadow.
			plain := ui.NewTesterWith(func(*ui.Context) {}, 800, 600, ui.TesterOptions{Dark: dark})
			page := colorAt(plain.Image(), 10, 10)
			if got, want := colorAt(img, 10, 10), over(ui.RGBA(0, 0, 0, ScrimAlpha), page); !nearColor(got, want, 2) {
				t.Fatalf("scrim pixel = %+v, want %+v", got, want)
			}
		})
	}
}

// TestEmptyShellShowsOnlyTheEmptyLine keeps the empty state as the features
// paint it today: no rows, and no count footer.
func TestEmptyShellShowsOnlyTheEmptyLine(t *testing.T) {
	drawn := 0
	tt := ui.NewTester(func(c *ui.Context) {
		Render(c, Shell{
			Placeholder: "Search",
			Label:       "Palette",
			CountText:   "0 results",
			EmptyText:   "No matches",
			RowCount:    0,
			RowHeight:   30,
			RowGap:      8,
			Row: func(*ui.Context, int, bool) {
				drawn++
			},
		})
	}, 800, 600)
	tt.Frame()
	if !tt.HasText("No matches") {
		t.Fatalf("empty state missing; texts=%q", tt.Texts())
	}
	if drawn != 0 {
		t.Fatalf("rows drawn = %d, want 0", drawn)
	}
	if _, ok := tt.Find("0 results"); ok {
		t.Fatalf("footer drawn in the empty state; texts=%q", tt.Texts())
	}
}

// TestLimitCapsTheRowsDrawn keeps the 12-row window.
func TestLimitCapsTheRowsDrawn(t *testing.T) {
	drawn := 0
	tt := ui.NewTester(func(c *ui.Context) {
		drawn = 0
		Render(c, Shell{
			Placeholder: "Search",
			Label:       "Palette",
			CountText:   "20 results",
			EmptyText:   "No matches",
			RowCount:    20,
			RowHeight:   30,
			RowGap:      8,
			Row: func(c *ui.Context, index int, _ bool) {
				drawn++
				ui.Text(c, fmt.Sprintf("row-%d", index))
			},
		})
	}, 800, 600)
	tt.Frame()
	if drawn != Limit {
		t.Fatalf("rows drawn = %d, want the limit %d", drawn, Limit)
	}
	if !tt.HasText("20 results") {
		t.Fatalf("footer count missing; texts=%q", tt.Texts())
	}
}

// TestInputAndRowsReportTheirEvents pins the shell's callbacks: the query
// change, the submit, the input's extra keys and a row click.
func TestInputAndRowsReportTheirEvents(t *testing.T) {
	var queries []string
	submits := 0
	clicked := -1
	var textKey ui.TextKey
	tt := ui.NewTester(func(c *ui.Context) {
		Render(c, Shell{
			Placeholder: "Search",
			Label:       "Palette",
			CountText:   "2 results",
			EmptyText:   "No matches",
			RowCount:    2,
			Selected:    0,
			RowHeight:   30,
			RowGap:      8,
			OnQuery:     func(query string) { queries = append(queries, query) },
			OnSubmit:    func() { submits++ },
			OnTextKey: func(k ui.TextKey) bool {
				textKey = k
				return k.Mods == ui.Ctrl && k.Key == ui.KeyN
			},
			OnRowClick: func(index int) { clicked = index },
			Row: func(c *ui.Context, index int, _ bool) {
				ui.Text(c, fmt.Sprintf("row-%d", index))
			},
		})
	}, 800, 600)
	tt.Frame()

	tt.Type("ab")
	tt.Frame()
	if len(queries) == 0 || queries[len(queries)-1] != "ab" {
		t.Fatalf("queries = %v, want the typed text", queries)
	}

	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if submits != 1 {
		t.Fatalf("submits = %d, want 1", submits)
	}

	tt.Key(ui.Ctrl, ui.KeyN)
	if textKey.Mods != ui.Ctrl || textKey.Key != ui.KeyN {
		t.Fatalf("text key = %+v, want ctrl+n", textKey)
	}

	if err := tt.Click("row-1"); err != nil {
		t.Fatal(err)
	}
	if clicked != 1 {
		t.Fatalf("clicked row = %d, want 1", clicked)
	}
}

func colorAt(img *image.RGBA, x, y int) ui.Color {
	c := img.RGBAAt(x, y)
	return ui.RGB(c.R, c.G, c.B)
}

// over composites an alpha colour onto an opaque one, as the scrim does.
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
