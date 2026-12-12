package controlrow

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll/viewport"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// renderRow draws one row at the window's top-right and records the actions
// the row emits.
func renderRow(t *testing.T, m Model) (*ui.Tester, *[]float32, *[2]int) {
	t.Helper()
	var zooms []float32
	counts := [2]int{}
	m.OnZoom = func(scale float32) { zooms = append(zooms, scale) }
	m.OnReset = func() { counts[0]++ }
	if m.Trailing != nil {
		m.Trailing.Run = func() { counts[1]++ }
	}
	tt := ui.NewTester(func() {
		row := Render(m)
		// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Absolute is an attribute now: put s.Position(s.Absolute) in the element's Style, given a signal or a function of the state
		row.Absolute().Top(8).Right(12)
	}, 400, 200)
	tt.SetScale(1)
	tt.Frame()
	return tt, &zooms, &counts
}

func TestWidthIsTheChromeRow(t *testing.T) {
	// Four marks and the readout, with the trailing action on the page and in
	// the lightbox; the diagram preview has three marks and no trailing.
	if got, want := Width(true), float32(4*28+40+4*2); got != want {
		t.Fatalf("Width(true) = %v, want %v", got, want)
	}
	if got, want := Width(false), float32(3*28+40+3*2); got != want {
		t.Fatalf("Width(false) = %v, want %v", got, want)
	}
}

func TestTheRowIs28At7WithA2Gap(t *testing.T) {
	tt, _, _ := renderRow(t, Model{
		Key: "row", Zoom: 1, Base: 1,
		Trailing: &Trailing{Key: "close", Label: i18n.ImageClosePreview(), Icon: icons.CloseMark()},
	})
	controls := []string{
		i18n.ImageZoomOut(), i18n.ImageResetZoom(), i18n.ImageZoomIn(),
		i18n.ImageFitWindow(), i18n.ImageClosePreview(),
	}
	var previous ui.Rect
	for i, label := range controls {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no control %q; texts=%v", label, tt.Texts())
		}
		if r.H != 28 {
			t.Fatalf("%q height = %v, want 28", label, r.H)
		}
		if i > 0 {
			if gap := r.X - (previous.X + previous.W); gap != 2 {
				t.Fatalf("gap before %q = %v, want 2", label, gap)
			}
		}
		previous = r
	}
}

func TestZoomIsSpentAtTheLimits(t *testing.T) {
	for _, tc := range []struct {
		name  string
		zoom  float32
		spent string
	}{
		{"min", viewport.MinZoom, i18n.ImageZoomOut()},
		{"max", viewport.MaxZoom, i18n.ImageZoomIn()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt, zooms, _ := renderRow(t, Model{Key: "row", Zoom: tc.zoom, Base: 1})
			info, ok := tt.Access(tc.spent)
			if !ok || !info.Disabled {
				t.Fatalf("%q is not disabled: %+v", tc.spent, info)
			}
			_ = tt.Click(tc.spent)
			tt.Frame()
			if len(*zooms) != 0 {
				t.Fatalf("a press on the spent control emitted %v", *zooms)
			}
		})
	}
}

func TestTheReadoutReturnsTo100AndTheTrailingActionRuns(t *testing.T) {
	tt, zooms, counts := renderRow(t, Model{
		Key: "row", Zoom: 1, Base: 0.5,
		Trailing: &Trailing{Key: "close", Label: i18n.ImageClosePreview(), Icon: icons.CloseMark()},
	})
	if err := tt.Click(i18n.ImageResetZoom()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(*zooms) != 1 || !nearly((*zooms)[0], 2) {
		t.Fatalf("readout emitted %v, want a ZoomBy 2 landing on 100%%", *zooms)
	}
	if err := tt.Click(i18n.ImageClosePreview()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if counts[1] != 1 {
		t.Fatalf("the trailing action ran %d times, want 1", counts[1])
	}
	if err := tt.Click(i18n.ImageFitWindow()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if counts[0] != 1 {
		t.Fatalf("fit ran %d times, want 1", counts[0])
	}
}

func nearly(a, b float32) bool {
	return a-b < 0.001 && b-a < 0.001
}

// TestTheInkIsTheQuietLadder pins the three rungs the row is allowed: quiet at
// rest, primary under the pointer, and the quiet ink at 35 % when spent.
func TestTheInkIsTheQuietLadder(t *testing.T) {
	for _, dark := range []bool{false, true} {
		if got := inkFor(dark, false, true); got != theme.SidebarIconQuiet(dark) {
			t.Fatalf("dark=%v rest = %+v, want the quiet glyph", dark, got)
		}
		if got := inkFor(dark, true, true); got != theme.SidebarIcon(dark) {
			t.Fatalf("dark=%v hover = %+v, want the primary glyph", dark, got)
		}
		if got, want := inkFor(dark, false, false), theme.SidebarIconQuiet(dark).Alpha(DisabledFade); got != want {
			t.Fatalf("dark=%v spent = %+v, want %+v", dark, got, want)
		}
	}
}
