package scroll

import (
	"github.com/egoist/mygo/ui"
	scrollbar "github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

func QuietScroll(c *ui.Context, state *ui.ScrollState, indicator *scrollbar.Indicator) ui.Element {
	show := indicator.Visible(c.Now(), state.X, state.Y)
	if show {
		c.After(indicator.Remaining(c.Now()))
	}
	// KeepScrollbars is what makes the indicator's window the whole rule:
	// Scrollbars alone only enables the bar and leaves it to hover. The bar
	// is kept while the offset is moving, and hidden otherwise; because it
	// paints over the content, showing it never reflows a row.
	return ui.Scroll(c).TrackScroll(state).Scrollbars(show).KeepScrollbars(show)
}
