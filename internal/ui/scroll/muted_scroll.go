package scroll

import (
	"github.com/egoist/mygo/ui"
	scrollbar "github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
func MutedScroll(state *ui.ScrollState, indicator *scrollbar.Indicator) ui.Element {
	c := ui.Current()
	show := indicator.Visible(c.Now(), state.X, state.Y)
	if show {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(indicator.Remaining(c.Now()))
	}
	// KeepScrollbars is what makes the indicator's window the whole rule:
	// Scrollbars alone only enables the bar and leaves it to hover. The bar
	// is kept while the offset is moving, and hidden otherwise; because it
	// paints over the content, showing it never reflows a row.
	return ui.ScrollView().TrackScroll(state).Scrollbars(show).KeepScrollbars(show)
}
