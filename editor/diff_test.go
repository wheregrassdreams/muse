package editor_test

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	uieditor "github.com/egoist/mygo/ui/editor"
	"github.com/wheregrassdreams/tarn/editor"
)

func mountDiff(t *testing.T, d *editor.Diff, width, height float32) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func() {
		d.View().Style(style.Width(style.Fill), style.Height(style.Fill))
	}, width, height)
	t.Cleanup(tt.Close)
	tt.SetLocale("en")
	tt.Frame()
	tt.Frame()
	return tt
}

func renderDiff(t *testing.T, old, nw string, opts editor.DiffOptions) *image.RGBA {
	t.Helper()
	d := editor.NewDiff(old, nw, opts)
	defer d.Close()
	tt := mountDiff(t, d, 800, 400)
	return tt.Image()
}

func differingPixels(a, b image.Image) int {
	if a == nil || b == nil || a.Bounds() != b.Bounds() {
		return -1
	}
	n := 0
	bnd := a.Bounds()
	for y := bnd.Min.Y; y < bnd.Max.Y; y++ {
		for x := bnd.Min.X; x < bnd.Max.X; x++ {
			ar, ag, ab, aa := a.At(x, y).RGBA()
			br, bg, bb, ba := b.At(x, y).RGBA()
			if ar != br || ag != bg || ab != bb || aa != ba {
				n++
			}
		}
	}
	return n
}

func diffRoles(tt *ui.Tester) map[ui.AccessRole]int {
	out := map[ui.AccessRole]int{}
	for _, info := range tt.AccessAll() {
		out[info.Role]++
	}
	return out
}

func hasAccessText(tt *ui.Tester, s string) bool {
	_, ok := tt.Find(s)
	return ok
}

func TestDiffSplitAndUnifiedRender(t *testing.T) {
	old := "alpha\nbeta\ngamma\n"
	nw := "alpha\ndelta\ngamma\n"
	for _, tc := range []struct {
		name   string
		layout editor.DiffLayout
		fields []string
	}{
		{"split", editor.DiffSplit, []string{"Old text", "New text"}},
		{"unified", editor.DiffUnified, []string{"New text"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := editor.NewDiff(old, nw, editor.DiffOptions{Layout: tc.layout})
			defer d.Close()
			tt := mountDiff(t, d, 800, 400)
			img := tt.Image()
			if img == nil || img.Bounds().Dx() != 800 || img.Bounds().Dy() != 400 {
				t.Fatalf("image = %v, want 800x400", img)
			}
			if gotOld, gotNew := d.Texts(); gotOld != old || gotNew != nw {
				t.Fatalf("Texts = %q, %q", gotOld, gotNew)
			}
			roles := diffRoles(tt)
			if roles[ui.RoleTextField] < 1 || roles[ui.RoleDeletion] == 0 || roles[ui.RoleInsertion] == 0 {
				t.Fatalf("diff roles = %v, want text field, deletion and insertion", roles)
			}
			for _, label := range tc.fields {
				found := false
				for _, info := range tt.AccessAll() {
					if info.Role == ui.RoleTextField && info.Name == label {
						found = true
					}
				}
				if !found {
					t.Errorf("split/unified did not render text field %q: %+v", label, tt.AccessAll())
				}
			}
			if tc.layout == editor.DiffSplit {
				oldSide := false
				for _, info := range tt.AccessAll() {
					if info.Role == ui.RoleTextField && info.Name == "Old text" {
						oldSide = true
					}
				}
				if !oldSide {
					t.Errorf("split diff has no old side: %+v", tt.AccessAll())
				}
			}
		})
	}

	// The two layouts paint differently.
	split := renderDiff(t, old, nw, editor.DiffOptions{Layout: editor.DiffSplit})
	unified := renderDiff(t, old, nw, editor.DiffOptions{Layout: editor.DiffUnified})
	if differingPixels(split, unified) <= 0 {
		t.Fatal("split and unified rendered identical pixels")
	}
}

func TestDiffChangedLinesIndicatorsInlineAndChromeOptions(t *testing.T) {
	longLine := "long line " + strings.Repeat("word ", 100)
	old := "alpha beta gamma\nunchanged line\n" + longLine + "\n"
	nw := "alpha delta gamma\nunchanged line\n" + longLine + "\n"
	base := editor.DiffOptions{ExpandUnchanged: true}
	baseImg := renderDiff(t, old, nw, base)
	if baseImg == nil {
		t.Fatal("base diff did not render")
	}

	for _, tc := range []struct {
		name string
		opts editor.DiffOptions
	}{
		{"classic indicators", editor.DiffOptions{ExpandUnchanged: true, Indicators: editor.DiffIndicatorsClassic}},
		{"no indicators", editor.DiffOptions{ExpandUnchanged: true, Indicators: editor.DiffIndicatorsNone}},
		{"inline none", editor.DiffOptions{ExpandUnchanged: true, Inline: editor.DiffInlineNone}},
		{"inline char", editor.DiffOptions{ExpandUnchanged: true, Inline: editor.DiffInlineChar}},
		{"no background", editor.DiffOptions{ExpandUnchanged: true, NoBackground: true}},
		{"no line numbers", editor.DiffOptions{ExpandUnchanged: true, NoLineNumbers: true}},
		{"custom split percent", editor.DiffOptions{ExpandUnchanged: true, SplitPercent: 25}},
		{"wrap", editor.DiffOptions{ExpandUnchanged: true, Wrap: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := renderDiff(t, old, nw, tc.opts)
			if got == nil || got.Bounds() != baseImg.Bounds() {
				t.Fatalf("image = %v", got)
			}
			if differingPixels(baseImg, got) <= 0 {
				t.Fatalf("option changed no pixels")
			}
		})
	}

	// Changed lines are marked as deletion and insertion with their own
	// gutter indicators.
	d := editor.NewDiff(old, nw, base)
	defer d.Close()
	tt := mountDiff(t, d, 800, 400)
	deletions, insertions := 0, 0
	for _, info := range tt.AccessAll() {
		switch info.Role {
		case ui.RoleDeletion:
			deletions++
		case ui.RoleInsertion:
			insertions++
		}
	}
	if deletions != 1 || insertions != 1 {
		t.Fatalf("deletion/insertion roles = %d/%d, want 1/1", deletions, insertions)
	}

	// A custom theme hook changes the rendered colors.
	theme := &uieditor.Theme{Background: style.RGB(255, 240, 240), Added: style.RGB(0, 160, 0)}
	themed := renderDiff(t, old, nw, editor.DiffOptions{ExpandUnchanged: true, Theme: theme})
	if differingPixels(baseImg, themed) <= 0 {
		t.Fatal("custom Theme changed no pixels")
	}
}

func TestDiffContextCollapseAndExpand(t *testing.T) {
	var old, nw []string
	for i := range 20 {
		old = append(old, fmt.Sprintf("line %d", i))
		nw = append(nw, fmt.Sprintf("line %d", i))
	}
	nw[10] = "changed line"
	oldText, newText := strings.Join(old, "\n"), strings.Join(nw, "\n")

	d := editor.NewDiff(oldText, newText, editor.DiffOptions{})
	defer d.Close()
	tt := mountDiff(t, d, 800, 500)
	if !hasAccessText(tt, "Expand 7 unmodified lines") || !hasAccessText(tt, "Expand 6 unmodified lines") {
		t.Fatalf("collapsed separators missing: %q", tt.Texts())
	}
	if err := tt.Click("Expand 7 unmodified lines"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if hasAccessText(tt, "Expand 7 unmodified lines") {
		t.Fatalf("separator still shown after expanding: %q", tt.Texts())
	}
	if err := tt.Click("Expand 6 unmodified lines"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if hasAccessText(tt, "Expand 6 unmodified lines") {
		t.Fatalf("second separator still shown after expanding: %q", tt.Texts())
	}

	// ContextLines changes how much stays visible; negative collapses all
	// unchanged lines and ExpandUnchanged shows everything from the start.
	d2 := editor.NewDiff(oldText, newText, editor.DiffOptions{ContextLines: -1})
	defer d2.Close()
	tt2 := mountDiff(t, d2, 800, 500)
	if !hasAccessText(tt2, "Expand 10 unmodified lines") || !hasAccessText(tt2, "Expand 9 unmodified lines") {
		t.Fatalf("ContextLines -1 separators: %q", tt2.Texts())
	}

	d3 := editor.NewDiff(oldText, newText, editor.DiffOptions{ExpandUnchanged: true})
	defer d3.Close()
	tt3 := mountDiff(t, d3, 800, 500)
	for _, text := range tt3.Texts() {
		if strings.Contains(text, "unmodified line") {
			t.Fatalf("ExpandUnchanged still collapsed lines: %q", text)
		}
	}

	d4 := editor.NewDiff(oldText, newText, editor.DiffOptions{ContextLines: 5, ExpansionLines: 2})
	defer d4.Close()
	tt4 := mountDiff(t, d4, 800, 500)
	if !hasAccessText(tt4, "Expand 5 unmodified lines") || !hasAccessText(tt4, "Expand 4 unmodified lines") {
		t.Fatalf("ContextLines 5 separators: %q", tt4.Texts())
	}
}

func TestDiffEditableNewSideUpdatesNewText(t *testing.T) {
	old := "hello world\nsecond line\n"
	nw := "hello world\nsecond line\n"
	d := editor.NewDiff(old, nw, editor.DiffOptions{Editable: true, ExpandUnchanged: true})
	defer d.Close()
	tt := mountDiff(t, d, 800, 400)
	// Click in the new side's first line, then type.
	tt.ClickAt(ui.Point{X: 550, Y: 10})
	tt.Frame()
	tt.Type("X")
	tt.Frame()
	gotOld, gotNew := d.Texts()
	if gotOld != old {
		t.Fatalf("old side changed to %q", gotOld)
	}
	if gotNew == nw || !strings.Contains(gotNew, "X") {
		t.Fatalf("typing in editable new side left new = %q", gotNew)
	}
}

func TestDiffSetTextsUpdatesRenderedDiff(t *testing.T) {
	d := editor.NewDiff("old line\n", "new line\n", editor.DiffOptions{ExpandUnchanged: true})
	defer d.Close()
	tt := mountDiff(t, d, 800, 400)
	if roles := diffRoles(tt); roles[ui.RoleDeletion] == 0 || roles[ui.RoleInsertion] == 0 {
		t.Fatalf("initial diff roles = %v, want deletion and insertion", roles)
	}
	d.SetTexts("same text\n", "same text\n")
	tt.Frame()
	tt.Frame()
	if roles := diffRoles(tt); roles[ui.RoleDeletion] != 0 || roles[ui.RoleInsertion] != 0 {
		t.Fatalf("identical texts still marked changed: %v", roles)
	}
	d.SetTexts("alpha\nbeta\n", "alpha\nBETA\n")
	tt.Frame()
	tt.Frame()
	if old, nw := d.Texts(); old != "alpha\nbeta\n" || nw != "alpha\nBETA\n" {
		t.Fatalf("Texts = %q, %q", old, nw)
	}
	if roles := diffRoles(tt); roles[ui.RoleDeletion] == 0 || roles[ui.RoleInsertion] == 0 {
		t.Fatalf("updated diff roles = %v, want deletion and insertion", roles)
	}
}

func TestDiffZeroOptionsHeadless(t *testing.T) {
	d := editor.NewDiff("", "", editor.DiffOptions{})
	defer d.Close()
	tt := mountDiff(t, d, 640, 320)
	if img := tt.Image(); img == nil || img.Bounds().Dx() != 640 || img.Bounds().Dy() != 320 {
		t.Fatalf("rendered image = %v, want 640x320", img)
	}
	if old, nw := d.Texts(); old != "" || nw != "" {
		t.Fatalf("zero diff Texts = %q, %q", old, nw)
	}
}
