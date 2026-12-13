package peek

import (
	"image"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/testutil/scrollcheck"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

// TestCardBarOnlyWhileScrolling pins the shared note card to the app's one
// scroll-only bar: the pointer over it paints none, the wheel paints one in
// the card's gutter, and the indicator's window takes it away again.
func TestCardBarOnlyWhileScrolling(t *testing.T) {
	const w, h = 320, 500
	var geom Geometry
	var layout Layout
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	state := ui.NewScrollState()
	var indicator scrollbar.Indicator
	model := ViewModel{
		Title: "Long note", Body: scrollDoc(), Width: 240, Height: 300,
		MaxHeight: 300, Density: CardDensity, Images: CardImages, Surface: GridSurface,
		Scroll:   Scroll{Enabled: true, Scrollbar: true, EdgeFade: 22, State: state, Indicator: &indicator},
		Geometry: &geom, Measure: func(l Layout) { layout = l },
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(240)).Children(func() { Render(model) })
	}, w, h)
	tt.Advance(40 * time.Millisecond)
	tt.Frame()

	card := layout.Card
	strip := image.Rect(int(card.X+card.W)-10, int(card.Y)+40, int(card.X+card.W)-2, int(card.Y+card.H)-40)
	scrollcheck.Probe(t, tt, ui.Point{
		X: layout.Viewport.X + layout.Viewport.W/2,
		Y: layout.Viewport.Y + layout.Viewport.H/2,
	}, strip, func() bool { return state.Y() > 0 })
}
