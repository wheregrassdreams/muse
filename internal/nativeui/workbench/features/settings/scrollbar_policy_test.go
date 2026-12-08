package settings

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/nativeui/internal/scrollcheck"
)

// TestSettingsBarOnlyWhileScrolling pins the preferences page to the app's
// one scroll-only bar: hovering paints none, the wheel paints one, and the
// indicator's window takes it away again.
func TestSettingsBarOnlyWhileScrolling(t *testing.T) {
	const w, h = 900, 520
	controller := newController()
	controller.OpenAt(EditorPage)
	tt := ui.NewTester(func(c *ui.Context) {
		render(c, controller, ViewModel{}, nil)
	}, w, h)

	// The page's reading column keeps 16 DIP on the right; the bar's 12 DIP
	// track lives in that gutter.
	strip := image.Rect(w-14, 120, w-3, 400)
	scrollcheck.Probe(t, tt, ui.Point{X: w / 2, Y: 300}, strip, func() bool {
		return controller.state.scroll.Y > 0
	})
}
