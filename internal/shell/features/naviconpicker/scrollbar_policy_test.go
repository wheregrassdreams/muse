package naviconpicker

import (
	"image"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/testutil/scrollcheck"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

// TestPickerBarOnlyWhileScrolling pins the icon picker to the app's one
// scroll-only bar: hovering paints none, the wheel paints one, and the
// indicator's window takes it away again.
func TestPickerBarOnlyWhileScrolling(t *testing.T) {
	var options []Option
	for i := 0; i < 60; i++ {
		n := strconv.Itoa(i)
		options = append(options, Option{ID: "icon-" + n, Label: "Icon " + n})
	}
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	var scroll ui.ScrollState
	var indicator scrollbar.Indicator
	model := ViewModel{Results: options, Scroll: &scroll, ScrollIndicator: &indicator}
	tt := ui.NewTester(func() {
		Render(model, nil)
	}, 400, 500)

	// The picker's padded column leaves the grid 296 DIP of a 308 DIP
	// viewport: the bar's 12 DIP track lives in that trailing gutter.
	strip := image.Rect(310, 120, 321, 400)
	scrollcheck.Probe(t, tt, ui.Point{X: 168, Y: 250}, strip, func() bool {
		return scroll.Y > 0
	})
}
