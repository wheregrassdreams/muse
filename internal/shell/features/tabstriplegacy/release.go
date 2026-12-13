package tabstriplegacy

import "github.com/egoist/mygo/ui"

// ReleaseKind says what letting a tab's drag go means for the strip.
type ReleaseKind uint8

const (
	// ReleaseNone is a release the strip does not act on: a pill with no
	// document cannot leave the window, because there is no file to open
	// anywhere else.
	ReleaseNone ReleaseKind = iota
	// ReleaseReorder is a release inside the window: the pill stays in this
	// strip, and the drop zone owns where it reorders.
	ReleaseReorder
	// ReleaseOpenElsewhere is a release past the window's edge: the note the
	// pill shows should open in a window of its own, and the pill stays put.
	ReleaseOpenElsewhere
)

// ReleaseDecision is the strip's reading of one tab release. At is where the
// pointer let go, in the window's coordinates, so a host can open the new
// window where the hand left the note.
type ReleaseDecision struct {
	Kind  ReleaseKind
	TabID string
	Path  string
	At    ui.Point
}

// DecideRelease reads a tab drag released at at, with window giving the bounds
// of the window it was dragged in. The toolkit reports the release point even
// past the window's edge, so the decision is the same in headless tests as in
// the running window. A tab without a path can reorder inside but never leaves:
// there is nothing for another window to open.
func DecideRelease(tab Tab, at ui.Point, window ui.Rect) ReleaseDecision {
	decision := ReleaseDecision{TabID: tab.ID, Path: tab.Path, At: at}
	if window.W <= 0 || window.H <= 0 || window.Contains(at) {
		decision.Kind = ReleaseReorder
		return decision
	}
	if tab.Path == "" {
		return ReleaseDecision{}
	}
	decision.Kind = ReleaseOpenElsewhere
	return decision
}
