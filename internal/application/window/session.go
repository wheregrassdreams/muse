package window

import "github.com/wheregrassdreams/tarn/workspace"

// WindowSession is one window's view of the workspace: the tab and pane it focuses,
// its navigation history, and whether it is the primary window. The fields are
// deliberately plain: the app adapter copies them into and out of its MyGo
// window, while this package owns the transitions.
//
// Every method tolerates a nil session and a nil History. A window created
// before history is available still focuses, and recording is simply a no-op.
type WindowSession struct {
	ID      ID
	Tab     workspace.TabID
	Pane    workspace.PaneID
	History *workspace.DocumentHistory
	Primary bool
}

// NewSession returns a session focused on pane in tab with an empty history.
func NewWindowSession(id ID, tab workspace.TabID, pane workspace.PaneID, primary bool) *WindowSession {
	return &WindowSession{
		ID:      id,
		Tab:     tab,
		Pane:    pane,
		History: workspace.NewDocumentHistory(),
		Primary: primary,
	}
}

// Attach moves the session's focus to tab and pane. An empty pane is valid:
// it describes a tab whose last pane was closed.
func (s *WindowSession) Attach(tab workspace.TabID, pane workspace.PaneID) {
	if s == nil {
		return
	}
	s.Tab = tab
	s.Pane = pane
}

// Record appends path to the navigation history. Consecutive visits to the
// same path are not a navigation, a property History itself enforces.
func (s *WindowSession) Record(path string) {
	if s == nil {
		return
	}
	s.History.Push(path)
}

// CanMove reports whether delta steps of history exist. A delta of zero never
// moves.
func (s *WindowSession) CanMove(delta int) bool {
	if s == nil {
		return false
	}
	return s.History.CanMove(delta)
}

// Plan validates a movement of delta steps and returns the target for Commit.
// It reports false when no such history entry exists or the history is nil.
func (s *WindowSession) Plan(delta int) (workspace.NavigationTarget, bool) {
	if s == nil {
		return workspace.NavigationTarget{}, false
	}
	return s.History.Plan(delta)
}

// Commit applies a previously planned target. It reports false for a stale or
// nil-history target.
func (s *WindowSession) Commit(target workspace.NavigationTarget) bool {
	if s == nil {
		return false
	}
	return s.History.Commit(target)
}
