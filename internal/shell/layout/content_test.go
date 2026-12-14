package layout

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

func contentPane() ui.Rect {
	return ui.Rect{X: 248, Y: 44, W: 952, H: 756}
}

// contentBaseInput is the shipped content dress with an inspector column that has a
// 340-wide card: 4 DIP canvas inset, 8 DIP seam, 1 DIP outline, a 44 DIP content
// header, and a 2 DIP frame correction on the trailing and bottom edges.
func contentBaseInput(pane ui.Rect) ContentInput {
	return ContentInput{
		Pane:          pane,
		Inset:         4,
		Seam:          DefaultSeam,
		Border:        1,
		TabsHeight:    44,
		InspectorCard: DefaultInspectorCard,
		FrameTrailing: 2,
		FrameBottom:   2,
	}
}

func TestComputeContent(t *testing.T) {
	pane := contentPane()
	// An inspector open to 350 DIP takes that much from the pane.
	openPane := ui.Rect{X: 248, Y: 44, W: 602, H: 756}
	// Half a reveal: the pane gives up half the column, and the content's
	// trailing inset sits halfway between the closed ring and the seam.
	halfPane := ui.Rect{X: 248, Y: 44, W: 777, H: 756}
	narrow := ui.Rect{W: 6, H: 20}

	base := contentBaseInput(pane)
	open := contentBaseInput(openPane)
	half := contentBaseInput(halfPane)

	tests := []struct {
		name string
		in   ContentInput
		want ContentOutput
	}{
		{
			name: "zero value fills a pane with no chrome",
			in:   ContentInput{Pane: pane},
			want: ContentOutput{
				Canvas:            pane,
				Card:              pane,
				Content:           pane,
				InspectorColumn:   DefaultInspectorCard,
				InspectorProgress: 0,
				ContentTrailing:   0,
			},
		},
		{
			name: "card tabs in band inspector closed",
			in:   base,
			want: ContentOutput{
				Canvas:            ui.Rect{X: 252, Y: 44, W: 942, H: 750},
				Card:              ui.Rect{X: 252, Y: 44, W: 942, H: 750},
				Content:           ui.Rect{X: 253, Y: 45, W: 940, H: 748},
				InspectorColumn:   350,
				InspectorProgress: 0,
				ContentTrailing:   6,
			},
		},
		{
			name: "card tabs in content inspector closed",
			in: func() ContentInput {
				in := base
				in.Flags.TabsInside = true
				return in
			}(),
			want: ContentOutput{
				Canvas:            ui.Rect{X: 252, Y: 48, W: 942, H: 746},
				Card:              ui.Rect{X: 252, Y: 48, W: 942, H: 746},
				TabsRow:           ui.Rect{X: 253, Y: 49, W: 940, H: 44},
				Content:           ui.Rect{X: 253, Y: 93, W: 940, H: 700},
				InspectorColumn:   350,
				InspectorProgress: 0,
				ContentTrailing:   6,
			},
		},
		{
			name: "card tabs in content inspector open",
			in: func() ContentInput {
				in := open
				in.Flags.TabsInside = true
				in.InspectorReveal = 350
				return in
			}(),
			want: ContentOutput{
				Canvas:            ui.Rect{X: 252, Y: 48, W: 594, H: 746},
				Card:              ui.Rect{X: 252, Y: 48, W: 594, H: 746},
				TabsRow:           ui.Rect{X: 253, Y: 49, W: 592, H: 44},
				Content:           ui.Rect{X: 253, Y: 93, W: 592, H: 700},
				InspectorColumn:   350,
				InspectorProgress: 1,
				ContentTrailing:   4,
			},
		},
		{
			name: "card tabs in band inspector halfway",
			in: func() ContentInput {
				in := half
				in.InspectorReveal = 175
				return in
			}(),
			want: ContentOutput{
				Canvas:            ui.Rect{X: 252, Y: 44, W: 768, H: 750},
				Card:              ui.Rect{X: 252, Y: 44, W: 768, H: 750},
				Content:           ui.Rect{X: 253, Y: 45, W: 766, H: 748},
				InspectorColumn:   350,
				InspectorProgress: 0.5,
				ContentTrailing:   5,
			},
		},
		{
			name: "flat tabs in band",
			in: func() ContentInput {
				in := base
				in.Flags.Flat = true
				return in
			}(),
			want: ContentOutput{
				Canvas:            pane,
				Content:           pane,
				InspectorColumn:   350,
				InspectorProgress: 0,
				ContentTrailing:   0,
			},
		},
		{
			name: "flat tabs in content inspector halfway",
			in: func() ContentInput {
				in := half
				in.Flags.Flat = true
				in.Flags.TabsInside = true
				in.InspectorReveal = 175
				return in
			}(),
			want: ContentOutput{
				Canvas:            ui.Rect{X: 248, Y: 44, W: 775, H: 756},
				TabsRow:           ui.Rect{X: 248, Y: 44, W: 775, H: 44},
				Content:           ui.Rect{X: 248, Y: 88, W: 775, H: 712},
				InspectorColumn:   350,
				InspectorProgress: 0.5,
				ContentTrailing:   2,
			},
		},
		{
			name: "home tabs in band",
			in: func() ContentInput {
				in := base
				in.Flags.Home = true
				return in
			}(),
			want: ContentOutput{
				Canvas:            pane,
				Content:           pane,
				InspectorColumn:   350,
				InspectorProgress: 0,
				ContentTrailing:   0,
			},
		},
		{
			name: "home tabs in content with card-style strip line",
			in: func() ContentInput {
				in := base
				in.Flags.Home = true
				in.Flags.TabsInside = true
				return in
			}(),
			want: ContentOutput{
				Canvas:            pane,
				TabsRow:           ui.Rect{X: 248, Y: 49, W: 952, H: 44},
				Content:           ui.Rect{X: 248, Y: 93, W: 952, H: 707},
				InspectorColumn:   350,
				InspectorProgress: 0,
				ContentTrailing:   0,
			},
		},
		{
			name: "home tabs in content with flat strip line",
			in: func() ContentInput {
				in := base
				in.Flags.Home = true
				in.Flags.Flat = true
				in.Flags.TabsInside = true
				return in
			}(),
			want: ContentOutput{
				Canvas:            pane,
				TabsRow:           ui.Rect{X: 248, Y: 44, W: 952, H: 44},
				Content:           ui.Rect{X: 248, Y: 88, W: 952, H: 712},
				InspectorColumn:   350,
				InspectorProgress: 0,
				ContentTrailing:   0,
			},
		},
		{
			name: "narrow flat content clips the strip row",
			in: func() ContentInput {
				in := contentBaseInput(narrow)
				in.Flags.Flat = true
				in.Flags.TabsInside = true
				return in
			}(),
			want: ContentOutput{
				Canvas:            narrow,
				TabsRow:           narrow,
				InspectorColumn:   350,
				InspectorProgress: 0,
				ContentTrailing:   0,
			},
		},
		{
			name: "narrow card leaves no card",
			in:   contentBaseInput(narrow),
			want: ContentOutput{
				InspectorColumn:   350,
				InspectorProgress: 0,
				ContentTrailing:   6,
			},
		},
		{
			name: "zero pane has no rects",
			in:   contentBaseInput(ui.Rect{}),
			want: ContentOutput{
				InspectorColumn:   350,
				InspectorProgress: 0,
				ContentTrailing:   6,
			},
		},
		{
			name: "negative numbers clamp to no chrome",
			in: ContentInput{
				Pane:            ui.Rect{W: 100, H: 100},
				Flags:           ContentFlags{Home: true, TabsInside: true},
				Inset:           -4,
				Seam:            -8,
				Border:          -1,
				TabsHeight:      -44,
				InspectorCard:   -1,
				InspectorReveal: -5,
				FrameTrailing:   -2,
				FrameBottom:     -2,
			},
			want: ContentOutput{
				Canvas:            ui.Rect{W: 100, H: 100},
				Content:           ui.Rect{W: 100, H: 100},
				InspectorColumn:   DefaultInspectorCard,
				InspectorProgress: 0,
				ContentTrailing:   0,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ComputeContent(tc.in)
			rects := []struct {
				name      string
				got, want ui.Rect
			}{
				{"Canvas", got.Canvas, tc.want.Canvas},
				{"Card", got.Card, tc.want.Card},
				{"Content", got.Content, tc.want.Content},
				{"TabsRow", got.TabsRow, tc.want.TabsRow},
			}
			for _, r := range rects {
				if !rectEqual(r.got, r.want) {
					t.Errorf("%s = %+v, want %+v", r.name, r.got, r.want)
				}
			}
			near(t, "InspectorColumn", got.InspectorColumn, tc.want.InspectorColumn)
			near(t, "InspectorProgress", got.InspectorProgress, tc.want.InspectorProgress)
			near(t, "ContentTrailing", got.ContentTrailing, tc.want.ContentTrailing)
			checkContentInvariants(t, tc.in, got)
		})
	}
}

// checkContentInvariants holds for every content input, including the degenerate
// ones: no negative size, every box inside its parent, the strip and the content
// never overlap, and the mode's dress never leaves a rect it does not own.
func checkContentInvariants(t *testing.T, in ContentInput, out ContentOutput) {
	t.Helper()

	rects := []struct {
		name string
		r    ui.Rect
	}{
		{"Canvas", out.Canvas},
		{"Card", out.Card},
		{"Content", out.Content},
		{"TabsRow", out.TabsRow},
	}
	for _, r := range rects {
		if r.r.W < 0 || r.r.H < 0 {
			t.Errorf("%s has a negative size: %+v", r.name, r.r)
		}
	}
	if out.InspectorColumn < 0 {
		t.Errorf("InspectorColumn = %v, want non-negative", out.InspectorColumn)
	}
	if out.InspectorProgress < 0 || out.InspectorProgress > 1 {
		t.Errorf("InspectorProgress = %v, want 0..1", out.InspectorProgress)
	}
	if out.ContentTrailing < 0 {
		t.Errorf("ContentTrailing = %v, want non-negative", out.ContentTrailing)
	}

	pane := normalizeContentPane(in.Pane)
	if !pane.Empty() {
		for _, r := range rects {
			if !r.r.Empty() && !rectInside(r.r, pane) {
				t.Errorf("%s %+v escapes the pane %+v", r.name, r.r, pane)
			}
		}
	}
	if !out.Content.Empty() && !out.Canvas.Empty() && !rectInside(out.Content, out.Canvas) {
		t.Errorf("Content %+v escapes Canvas %+v", out.Content, out.Canvas)
	}
	if !out.TabsRow.Empty() && !out.Canvas.Empty() && !rectInside(out.TabsRow, out.Canvas) {
		t.Errorf("TabsRow %+v escapes Canvas %+v", out.TabsRow, out.Canvas)
	}
	if positiveOverlap(out.TabsRow, out.Content) {
		t.Errorf("TabsRow %+v overlaps Content %+v", out.TabsRow, out.Content)
	}
	if !in.Flags.TabsInside && out.TabsRow != (ui.Rect{}) {
		t.Errorf("TabsRow = %+v with the tabs in the band, want zero", out.TabsRow)
	}
	if (in.Flags.Flat || in.Flags.Home) && out.Card != (ui.Rect{}) {
		t.Errorf("Card = %+v without the card dress, want zero", out.Card)
	}
	if !in.Flags.Flat && !in.Flags.Home && out.Card != out.Canvas {
		t.Errorf("Card = %+v, want Canvas %+v in card mode", out.Card, out.Canvas)
	}
}

// rectInside reports whether inner lies inside outer, allowing for float
// rounding.
func rectInside(inner, outer ui.Rect) bool {
	const eps = 0.001
	return inner.X >= outer.X-eps &&
		inner.Y >= outer.Y-eps &&
		inner.X+inner.W <= outer.X+outer.W+eps &&
		inner.Y+inner.H <= outer.Y+outer.H+eps
}

// TestComputeContentNeverNegative scans the degenerate pane sizes and dresses,
// including negative chrome numbers, so every combination keeps the same
// invariants as the table cases.
func TestComputeContentNeverNegative(t *testing.T) {
	panes := []ui.Rect{
		{},
		{X: -10, Y: -10, W: -100, H: -100},
		{X: 0, Y: 0, W: 1, H: 1},
		{X: 0, Y: 0, W: 6, H: 20},
		{X: 0, Y: 0, W: 120, H: 40},
		contentPane(),
	}
	flags := []ContentFlags{
		{},
		{TabsInside: true},
		{Flat: true},
		{Flat: true, TabsInside: true},
		{Home: true},
		{Home: true, TabsInside: true},
		{Home: true, Flat: true, TabsInside: true},
	}
	numbers := []struct {
		inset, seam, border, tabs, card, reveal, frameTrailing, frameBottom float32
	}{
		{-4, -8, -1, -44, -1, -10, -2, -2},
		{0, 0, 0, 0, 0, 0, 0, 0},
		{4, DefaultSeam, 1, 44, DefaultInspectorCard, 0, 2, 2},
		{4, DefaultSeam, 1, 44, DefaultInspectorCard, 175, 2, 2},
		{100, DefaultSeam, 1, 44, DefaultInspectorCard, 1000, 2, 2},
		{4, DefaultSeam, 1, 44, DefaultInspectorCard, 350, -2, -2},
	}

	for pi, pane := range panes {
		for fi, flag := range flags {
			for ni, n := range numbers {
				t.Run(fmt.Sprintf("pane%d/flags%d/numbers%d", pi, fi, ni), func(t *testing.T) {
					in := ContentInput{
						Pane:            pane,
						Flags:           flag,
						Inset:           n.inset,
						Seam:            n.seam,
						Border:          n.border,
						TabsHeight:      n.tabs,
						InspectorCard:   n.card,
						InspectorReveal: n.reveal,
						FrameTrailing:   n.frameTrailing,
						FrameBottom:     n.frameBottom,
					}
					checkContentInvariants(t, in, ComputeContent(in))
				})
			}
		}
	}
}

func TestInspectorColumnWidth(t *testing.T) {
	tests := []struct {
		name                             string
		card, inset, seam, frameTrailing float32
		want                             float32
	}{
		{"default card", 0, 4, DefaultSeam, 2, 350},
		{"named card", DefaultInspectorCard, 4, DefaultSeam, 2, 350},
		{"no chrome", 100, 0, 0, 0, 100},
		{"negative card falls back", -20, 4, DefaultSeam, 2, 350},
		{"negative chrome clamps", DefaultInspectorCard, -4, -DefaultSeam, -2, DefaultInspectorCard},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			near(t, "InspectorColumnWidth", InspectorColumnWidth(tc.card, tc.inset, tc.seam, tc.frameTrailing), tc.want)
		})
	}
}

func TestInspectorProgress(t *testing.T) {
	tests := []struct {
		name        string
		sheet, full float32
		want        float32
	}{
		{"closed", 0, 350, 0},
		{"half", 175, 350, 0.5},
		{"open", 350, 350, 1},
		{"overshoot clamps", 700, 350, 1},
		{"negative sheet clamps", -10, 350, 0},
		{"no full width stands in for one", 5, 0, 1},
		{"zero over zero", 0, 0, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			near(t, "InspectorProgress", InspectorProgress(tc.sheet, tc.full), tc.want)
		})
	}
}

// TestContentInspectorKeepsTheSeam pins the ownership rule at the content layer:
// the card gives up half the seam, the trailing column gives the other half,
// and the inspector's own card keeps the window's inset outside it.
func TestContentInspectorKeepsTheSeam(t *testing.T) {
	pane := contentPane()
	in := contentBaseInput(pane)
	in.InspectorReveal = InspectorColumnWidth(in.InspectorCard, in.Inset, in.Seam, in.FrameTrailing)
	out := ComputeContent(in)

	if out.Card.Empty() {
		t.Fatal("the card was not laid out")
	}
	paneRight := pane.X + pane.W
	cardRight := out.Card.X + out.Card.W
	if got, want := paneRight-cardRight, in.Seam/2; !almost(got, want) {
		t.Errorf("content gave up %v on the trailing edge, want half the seam %v", got, want)
	}

	// The trailing column starts at the pane's edge; its own card starts half
	// a seam later, so the seam between the content card and the inspector card
	// is the full PaneSeam.
	inspectorSheetX := paneRight + in.Seam/2
	if got, want := inspectorSheetX-cardRight, in.Seam; !almost(got, want) {
		t.Errorf("seam between card and inspector = %v, want %v", got, want)
	}
	inspectorSheetRight := inspectorSheetX + out.InspectorColumn - in.Seam/2 - in.Inset - in.FrameTrailing
	if got, want := paneRight+out.InspectorColumn-inspectorSheetRight, in.Inset+in.FrameTrailing; !almost(got, want) {
		t.Errorf("inspector inset = %v, want CanvasInset + frame trailing %v", got, want)
	}
}

func almost(a, b float32) bool {
	const eps = 0.001
	d := a - b
	return d < eps && d > -eps
}

// TestContentFollowsWindowLayout feeds PaneArea from the window layer into the
// content layer for the panel and inspector edges the shell actually composes.
func TestContentFollowsWindowLayout(t *testing.T) {
	const inspectorSpan = 350 // seam/2 + 340 card + CanvasInset 4 + frame right 2

	tests := []struct {
		name      string
		in        Input
		inspector bool
	}{
		{
			name: "mac panel closed inspector closed",
			in: func() Input {
				in := baseInput()
				in.Bar = macBar
				return in
			}(),
		},
		{
			name: "windows panel open inspector closed",
			in: func() Input {
				in := baseInput()
				in.Bar = windowsBar
				in.PanelOpen = true
				in.PanelReveal = 248
				in.LeadingSidebarWidth = 248
				return in
			}(),
		},
		{
			name: "mac panel closed inspector open",
			in: func() Input {
				in := baseInput()
				in.Bar = macBar
				in.TrailingSidebarWidth = inspectorSpan
				return in
			}(),
			inspector: true,
		},
		{
			name: "windows panel and inspector open",
			in: func() Input {
				in := baseInput()
				in.Bar = windowsBar
				in.PanelOpen = true
				in.PanelReveal = 248
				in.LeadingSidebarWidth = 248
				in.TrailingSidebarWidth = inspectorSpan
				return in
			}(),
			inspector: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			win := Compute(tc.in)
			contentIn := contentBaseInput(win.PaneArea)
			if tc.inspector {
				contentIn.InspectorReveal = inspectorSpan
			}
			out := ComputeContent(contentIn)

			if win.PaneArea.Empty() {
				t.Fatalf("window output has no pane: %+v", win)
			}
			if got, want := out.Canvas.X, win.PaneArea.X+contentIn.Seam/2; !almost(got, want) {
				t.Errorf("Canvas.X = %v, want pane + half seam %v", got, want)
			}
			cardRight := out.Card.X + out.Card.W
			paneRight := win.PaneArea.X + win.PaneArea.W
			if got, want := cardRight, paneRight-out.ContentTrailing; !almost(got, want) {
				t.Errorf("card right = %v, want pane right minus content trailing %v", got, want)
			}
			if tc.inspector {
				if got, want := out.ContentTrailing, contentIn.Seam/2; !almost(got, want) {
					t.Errorf("open content trailing = %v, want the seam's half %v", got, want)
				}
				// The inspector's sheet starts half a seam past the pane, so
				// the content card and the sheet keep one full seam between them.
				sheetX := paneRight + contentIn.Seam/2
				if got, want := sheetX-cardRight, contentIn.Seam; !almost(got, want) {
					t.Errorf("seam = %v, want %v", got, want)
				}
			} else {
				if got, want := out.ContentTrailing, contentIn.Inset+contentIn.FrameTrailing; !almost(got, want) {
					t.Errorf("closed content trailing = %v, want the window ring %v", got, want)
				}
			}
		})
	}
}
