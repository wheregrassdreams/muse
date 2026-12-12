package scroll

import (
	"sync"

	"github.com/egoist/mygo/ui"
	scrollbar "github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

// barTimer is one pending bar-window close: the cancel function of the
// timer, and the state it belongs to.
type barTimer struct {
	cancel func()
	state  *ui.ScrollState
}

// barTimers is the bar-window timer each state has pending, so that a new
// scroll cancels the old window rather than letting it close a newer one
// early. MutedScroll is made in the view's body, which a retained v1 view
// may run again at any time, so the timers outlive one call.
var barTimers sync.Map // *ui.ScrollState -> *barTimer

// MutedScroll is a ScrollView whose bar follows the app's scroll-only
// indicator policy: it shows while the offset moves and through the
// indicator's decay window, and paints nothing on hover.
func MutedScroll(state *ui.ScrollState, indicator *scrollbar.Indicator) ui.Element {
	c := ui.Current()
	view := ui.ScrollView().TrackScroll(state)
	if prev, ok := barTimers.LoadAndDelete(state); ok {
		prev.(*barTimer).cancel()
	}
	show := indicator.Visible(c.Now(), state.X(), state.Y())
	if show {
		t := &barTimer{state: state}
		t.cancel = c.After(indicator.Remaining(c.Now()), func() {
			// A later MutedScroll replaced and cancelled this timer; only
			// close the window this call opened.
			if cur, ok := barTimers.Load(state); !ok || cur != t {
				return
			}
			barTimers.Delete(state)
			view.Scrollbars(false).KeepScrollbars(false)
		})
		barTimers.Store(state, t)
	}
	// KeepScrollbars is what makes the indicator's window the whole rule:
	// Scrollbars alone only enables the bar and leaves it to hover. The bar
	// is kept while the offset is moving, and hidden otherwise; because it
	// paints over the content, showing it never reflows a row.
	return view.Scrollbars(show).KeepScrollbars(show)
}
