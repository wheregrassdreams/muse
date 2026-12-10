package shell

import (
	"github.com/egoist/mygo/ui"

	library "github.com/wheregrassdreams/tarn/internal/application/library"
	"github.com/wheregrassdreams/tarn/internal/shell/features/vaulthome"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

// homeState owns the collection overview: whether it is showing, the search
// and presentation it is drawn in, its scroll, and the caches a frame reads.
type homeState struct {
	// visible shows the active collection's overview instead of the editor.
	// Tabs stay alive behind it; selecting a tab returns to the note.
	visible         bool
	search          string
	mode            int
	scroll          ui.ScrollState
	scrollIndicator scrollbar.Indicator
	grid            vaulthome.GridState
	cards           map[homeCardKey]vaulthome.Card
	// view is the card slice the overview draws, rebuilt only when the
	// collection, the vault revision, the search text or the mode changes.
	viewKey      homeViewKey
	viewReady    bool
	viewCards    []vaulthome.Card
	viewCount    int
	viewRevision uint64
	// filter is the search-filtered note list the view is built from; it is
	// reused as the query grows, so typing does not rescan the collection from
	// scratch for every keystroke.
	filterKey   homeFilterKey
	filterReady bool
	filterNotes []library.Note
}
