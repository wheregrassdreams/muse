package sidebar

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestBrandNameAt pins the whole rule at widths that matter: the name takes
// the row's room after the pill's fixed parts, the action cluster and the gap,
// truncates when the measured text is wider, and folds only when that room is
// under brandNameMinReadable.
func TestBrandNameAt(t *testing.T) {
	const noAI, withAI = 2 * chromeButtonSize, 3 * chromeButtonSize
	for _, tc := range []struct {
		name    string
		row     float32
		actions float32
		text    float32
		shown   bool
		width   float32
		trunc   bool
	}{
		// Panel 300: 288 − 58 − 56 − 8 = 166, and the 122 DIP name fits.
		{"roomy", 288, noAI, 121.95, true, 166, false},
		// Panel 248: 236 − 58 − 56 − 8 = 114, so the same name is cut.
		{"middle truncates", 236, noAI, 121.95, true, 114, true},
		// Panel 176: 164 − 58 − 56 − 8 = 42, under the readable minimum.
		{"narrow folds", 164, noAI, 121.95, false, 0, false},
		// Exactly 48 of room still names something.
		{"boundary holds", brandPillFixed + noAI + brandActionsGap + brandNameMinReadable, noAI, 121.95, true, brandNameMinReadable, true},
		// One DIP less is a stub, so the badge carries the identity.
		{"one under folds", brandPillFixed + noAI + brandActionsGap + brandNameMinReadable - 1, noAI, 121.95, false, 0, false},
		// The assistant costs exactly one chrome button: the fold moves in by
		// chromeButtonSize and by nothing else.
		{"assistant moves the fold by its width", brandPillFixed + withAI + brandActionsGap + brandNameMinReadable, withAI, 121.95, true, brandNameMinReadable, true},
		// A short name does not lower the threshold: the rule is about the
		// room between the name and the cluster, not about whether the text
		// happens to fit.
		{"short name does not lower the fold", brandPillFixed + noAI + brandActionsGap + brandNameMinReadable - 1, noAI, 10, false, 0, false},
		{"short name is not truncated", 236, noAI, 30, true, 114, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := brandNameAt(tc.row, tc.actions, tc.text)
			if got.Shown != tc.shown || got.Width != tc.width || got.Truncated != tc.trunc {
				t.Fatalf("brandNameAt(row=%v, actions=%v, text=%v) = %+v, want shown=%v width=%v trunc=%v",
					tc.row, tc.actions, tc.text, got, tc.shown, tc.width, tc.trunc)
			}
		})
	}
}

// TestBrandNameMinReadableFitsAWordAndEllipsis checks the token against the
// row's own face: 48 holds a four-letter stem and the ellipsis, and is under a
// two-word label, so the cut reads as a word rather than a stub.
func TestBrandNameMinReadableFitsAWordAndEllipsis(t *testing.T) {
	var stem, ellipsis, label float32
	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
		stem, _ = c.MeasureText(0, ui.Span{Text: "tarn", Style: s.Of(s.FontSize(12), s.FontWeight(500))})
		ellipsis, _ = c.MeasureText(0, ui.Span{Text: "…", Style: s.Of(s.FontSize(12), s.FontWeight(500))})
		label, _ = c.MeasureText(0, ui.Span{Text: "muse-lab", Style: s.Of(s.FontSize(12), s.FontWeight(500))})
	}, 10, 10, ui.TesterOptions{})
	tt.Frame()
	if got := stem + ellipsis; got > brandNameMinReadable {
		t.Fatalf("a four-letter stem plus the ellipsis measures %.2f, past the %d DIP minimum", got, brandNameMinReadable)
	}
	if label <= brandNameMinReadable {
		t.Fatalf("a two-word label measures %.2f, so %d does not test the fold", label, brandNameMinReadable)
	}
}

// TestBrandRowKeepsTheActionClusterInsideTheRow: at every width the cluster
// ends inside the panel and the name stops short of it by the reserved gap
// plus the pill's own trailing parts. The old rule let the name run past the
// buttons and push the new-note control off the panel.
func TestBrandRowKeepsTheActionClusterInsideTheRow(t *testing.T) {
	for _, ai := range []bool{false, true} {
		for _, width := range []int{182, 200, 216, 248, 300} {
			model := testModel()
			model.ShowAI = ai
			model.Width = float32(width)
			model.VaultName = "muse-lab-brand-fold-20261205"
			model.Labels = testModel().Labels
			tt := ui.NewTesterWith(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, sidebarTrailingPad(), 0, sidebarLeadingPad())).Children(func() {
					brandRow(model, model.Labels, nil, func(Action) {})
				})
			}, width, 640, ui.TesterOptions{Dark: true})
			tt.Frame()

			first, ok := tt.Find("Search")
			if !ok {
				t.Fatalf("width %d ai=%v: the search control is missing", width, ai)
			}
			last, ok := tt.Find("New")
			if !ok {
				t.Fatalf("width %d ai=%v: the new-note control is missing", width, ai)
			}
			if ai {
				if last, ok = tt.Find("AI"); !ok {
					t.Fatalf("width %d ai=%v: the assistant control is missing", width, ai)
				}
			}
			if right := last.X + last.W; right > float32(width)-sidebarTrailingPad()+0.5 {
				t.Fatalf("width %d ai=%v: the cluster ends at %.1f, past the row's %.1f", width, ai, right, float32(width)-sidebarTrailingPad())
			}
			if first.X < 0 {
				t.Fatalf("width %d ai=%v: the cluster starts before the row", width, ai)
			}
			name, named := tt.Find(model.VaultName)
			if !named {
				continue
			}
			trailing := float32(brandActionsGap + brandChevron + brandPillPad)
			if right := name.X + name.W; right > first.X-trailing+0.5 {
				t.Fatalf("width %d ai=%v: the name ends at %.1f, %.1f DIP from the cluster", width, ai, right, first.X-right)
			}
			if name.Y < 0 || name.Y+name.H > brandRowHeight+0.5 {
				t.Fatalf("width %d ai=%v: the name's band %.1f..%.1f leaves the row's 0..%v", width, ai, name.Y, name.Y+name.H, brandRowHeight)
			}
		}
	}
}

// TestBrandRowKeepsItsContentInsideItsOwnBand: the row is 44 DIP and its pill
// is 28, so every part it places must stay inside the band. The row also
// clips (brandRow), so even a future change that grows a part cannot paint
// over the rows below; this test pins the geometry that makes the clip a
// no-op today.
func TestBrandRowKeepsItsContentInsideItsOwnBand(t *testing.T) {
	for _, ai := range []bool{false, true} {
		for _, width := range []float32{182, 216, 248, 300} {
			model := testModel()
			model.ShowAI = ai
			model.Width = width
			var rects brandRects
			tt := ui.NewTesterWith(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					rects = brandRow(model, DefaultLabels(), nil, func(Action) {})
				})
			}, int(width), 200, ui.TesterOptions{Dark: true})
			tt.Frame()
			parts := []struct {
				name string
				rect ui.Rect
			}{{"badge", rects.badge}, {"menu", rects.menu}}
			if rects.nameShown {
				parts = append(parts, struct {
					name string
					rect ui.Rect
				}{"name", rects.name})
			}
			for _, part := range parts {
				if part.rect.Y < 0 || part.rect.Y+part.rect.H > brandRowHeight+0.5 {
					t.Fatalf("width %v ai=%v: %s sits at %.1f..%.1f, outside the row's 0..%v", width, ai, part.name, part.rect.Y, part.rect.Y+part.rect.H, brandRowHeight)
				}
				if part.rect.X < 0 || part.rect.X+part.rect.W > width+0.5 {
					t.Fatalf("width %v ai=%v: %s ends at %.1f, outside the row's %.1f", width, ai, part.name, part.rect.X+part.rect.W, width)
				}
			}
		}
	}
}
