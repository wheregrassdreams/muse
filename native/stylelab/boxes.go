//go:build stylelab

package stylelab

import (
	"sync"

	"github.com/egoist/mygo/ui"
)

// A Box is one edge a layout pass wants audited: the rect an element really
// occupies this frame, the group it belongs to, and a name for the one label
// the overlay shows. Surfaces register their own boxes while they draw; the
// guide overlay reads them afterwards and nothing has to guess a number.
type Box struct {
	Group string
	Name  string
	Rect  ui.Rect
	// Container draws four corner ticks instead of a full rectangle: a row is a
	// container, the icon and label inside it are what the row holds.
	Container bool
}

// The groups the overlay paints, each with its own colour so a stack of boxes
// can be read by hue rather than by counting.
const (
	GroupChrome  = "chrome"
	GroupTabs    = "tabs"
	GroupSidebar = "sidebar"
	GroupPage    = "page"
	GroupContent = "content"
)

var (
	boxesMu sync.Mutex
	boxes   []Box
)

// RegisterBox records one frame's box. The registry is cleared by ResetBoxes
// at the top of each frame, so a box that stops drawing stops being audited.
func RegisterBox(box Box) {
	boxesMu.Lock()
	defer boxesMu.Unlock()
	boxes = append(boxes, box)
}

// ResetBoxes drops last frame's registrations.
func ResetBoxes() {
	boxesMu.Lock()
	defer boxesMu.Unlock()
	boxes = boxes[:0]
}

// Boxes returns the boxes registered this frame.
func Boxes() []Box {
	boxesMu.Lock()
	defer boxesMu.Unlock()
	out := make([]Box, len(boxes))
	copy(out, boxes)
	return out
}

// EnabledGroups reports which groups the panel has switched on. The overlay
// draws only those, so a pass can look at the chrome alone.
func EnabledGroups() map[string]bool {
	return map[string]bool{
		GroupChrome:  GroupOn(GroupChrome),
		GroupTabs:    GroupOn(GroupTabs),
		GroupSidebar: GroupOn(GroupSidebar),
		GroupPage:    GroupOn(GroupPage),
		GroupContent: GroupOn(GroupContent),
	}
}
