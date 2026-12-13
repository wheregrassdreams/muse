package inlineui

import (
	"image/png"
	"os"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

func TestDebugBounds(t *testing.T) {
	var popup Popup
	popup.Replace("note", 0, 4, suggestions(8))
	popup.ApplyAction(Action{Kind: ActionSelectionChanged, Index: 3})
	frame := popup.Frame()
	bounds := Bounds(ui.Rect{W: 900, H: 700}, Anchor{Token: ui.Rect{X: 100, Y: 100, W: 2, H: 18}}, 0, frame.RowCount())
	popup.SetBounds(bounds)
	frame = popup.Frame()
	frame.opened = time.Now().Add(-time.Hour)
	tt := ui.NewTesterWith(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Canvas(true)))
		Render(frame, nil)
	}, 900, 700, ui.TesterOptions{Dark: true})
	tt.SetScale(2)
	tt.Frame()
	tt.Frame()
	for _, a := range tt.AccessAll() {
		t.Logf("role=%v name=%q bounds=%+v", a.Role, a.Name, a.Bounds)
	}
	t.Logf("texts=%v", tt.Texts())
	t.Logf("bounds=%+v inner runtime=%+v", bounds, frame.runtime.scroll.Y())
}

func TestDebugPixels(t *testing.T) {
	var popup Popup
	popup.Replace("note", 0, 4, suggestions(8))
	popup.ApplyAction(Action{Kind: ActionSelectionChanged, Index: 3})
	frame := popup.Frame()
	bounds := Bounds(ui.Rect{W: 900, H: 700}, Anchor{Token: ui.Rect{X: 100, Y: 100, W: 2, H: 18}}, 0, frame.RowCount())
	popup.SetBounds(bounds)
	frame = popup.Frame()
	frame.opened = time.Now().Add(-time.Hour)
	tt := ui.NewTesterWith(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Canvas(true)))
		Render(frame, nil)
	}, 900, 700, ui.TesterOptions{Dark: true})
	tt.SetScale(2)
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	img := tt.Image()
	for _, p := range [][2]int{{840, 536}, {840, 456}, {230, 274}, {230, 290}, {250, 300}, {860, 150}} {
		c := img.RGBAAt(p[0], p[1])
		t.Logf("pixel %v = %+v", p, c)
	}
}

func TestDebugTile(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Canvas(true))).Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(20), s.Top(20), s.Width(100), s.Height(40), s.Background(theme.Slot(true)))
			ui.ButtonBase().Style(s.Position(s.Absolute), s.Left(20), s.Top(100), s.Width(100), s.Height(40), s.Background(theme.Slot(true)))
		})
	}, 300, 300)
	tt.SetScale(2)
	tt.Frame()
	for _, p := range [][2]int{{100, 100}, {100, 220}} {
		c := tt.Image().RGBAAt(p[0], p[1])
		t.Logf("pixel %v = %+v", p, c)
	}
}

func TestDebugShot(t *testing.T) {
	var popup Popup
	popup.Replace("note", 0, 4, suggestions(8))
	popup.ApplyAction(Action{Kind: ActionSelectionChanged, Index: 3})
	frame := popup.Frame()
	bounds := Bounds(ui.Rect{W: 900, H: 700}, Anchor{Token: ui.Rect{X: 100, Y: 100, W: 2, H: 18}}, 0, frame.RowCount())
	popup.SetBounds(bounds)
	frame = popup.Frame()
	frame.opened = time.Now().Add(-time.Hour)
	tt := ui.NewTesterWith(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Canvas(true)))
		Render(frame, nil)
	}, 900, 700, ui.TesterOptions{Dark: true})
	tt.SetScale(2)
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	f, _ := os.Create("/tmp/inline-debug.png")
	defer f.Close()
	png.Encode(f, tt.Image())
}

func TestDebugOverlay(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Canvas(true)))
		ui.Overlay(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(20), s.Top(20), s.Width(100), s.Height(40), s.Background(theme.Slot(true)))
		})
	}, 300, 300)
	tt.SetScale(2)
	tt.Frame()
	c := tt.Image().RGBAAt(100, 100)
	t.Logf("overlay pixel = %+v", c)
}
