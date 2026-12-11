package window

import "github.com/wheregrassdreams/tarn/workspace"

// Workspace is the port the window use cases drive. The durable workspace
// session (or an adapter over it) implements it; this package never imports
// the UI, shell, editor, or MyGo.
type Workspace interface {
	Snapshot() workspace.State
	Focus(tab workspace.TabID, pane workspace.PaneID) error
	ClosePane(tab workspace.TabID, pane workspace.PaneID) (workspace.PaneID, error)
	SetLayout(tab workspace.TabID, layout workspace.LayoutNode) error
	ActivateTab(tab workspace.TabID) (workspace.PaneID, error)
}

// Service coordinates workspace transitions with a window session. It holds no
// UI state and no editor buffers: callers pass the session they want updated.
type Service struct {
	ws     Workspace
	policy Policy
}

// New returns a service over ws. A nil ws yields a service whose methods
// report ErrUnavailable instead of panicking.
func New(ws Workspace, policy Policy) *Service {
	return &Service{ws: ws, policy: policy}
}

// Focus moves the session to pane in tab after the workspace accepts it.
func (s *Service) Focus(sess *WindowSession, tab workspace.TabID, pane workspace.PaneID) error {
	if s == nil || s.ws == nil || sess == nil {
		return ErrUnavailable
	}
	if err := s.ws.Focus(tab, pane); err != nil {
		return err
	}
	sess.Attach(tab, pane)
	return nil
}

// Activate switches to tab and focuses the pane the workspace selects, which
// is the tab's remembered active pane.
func (s *Service) Activate(sess *WindowSession, tab workspace.TabID) error {
	if s == nil || s.ws == nil || sess == nil {
		return ErrUnavailable
	}
	pane, err := s.ws.ActivateTab(tab)
	if err != nil {
		return err
	}
	sess.Attach(tab, pane)
	return nil
}

// Split replaces target with a split of target and newPane, subject to the
// window policy. The new pane receives focus only after the layout is stored.
func (s *Service) Split(sess *WindowSession, tab workspace.TabID, target workspace.PaneID, newPane workspace.Pane, axis workspace.Axis, ratio float64) error {
	if s == nil || s.ws == nil || sess == nil {
		return ErrUnavailable
	}
	tabState, ok := lookupTab(s.ws.Snapshot(), tab)
	if !ok {
		return ErrUnknownTab
	}
	panes := tabState.Panes()
	if !s.policy.Allows(len(panes)) {
		return ErrPaneLimit
	}
	if !hasPane(panes, target) {
		return ErrUnknownPane
	}
	layout, ok := workspace.SplitLeaf(tabState.Layout, target, newPane, axis, ratio)
	if !ok {
		return ErrInvalidSplit
	}
	if err := s.ws.SetLayout(tab, layout); err != nil {
		return err
	}
	sess.Attach(tab, newPane.ID)
	return nil
}

// ClosePane removes pane from tab and returns the pane the workspace focuses
// next, which is empty when the tab has no panes left. The session follows
// only when it was focused on the closed pane or on the tab that emptied.
func (s *Service) ClosePane(sess *WindowSession, tab workspace.TabID, pane workspace.PaneID) (workspace.PaneID, error) {
	if s == nil || s.ws == nil || sess == nil {
		return "", ErrUnavailable
	}
	next, err := s.ws.ClosePane(tab, pane)
	if err != nil {
		return "", err
	}
	if sess.Tab == tab && (sess.Pane == pane || next == "") {
		sess.Attach(tab, next)
	}
	return next, nil
}

// PaneCount reports the number of panes in tab, or zero for a missing tab or
// an unavailable service.
func (s *Service) PaneCount(tab workspace.TabID) int {
	if s == nil || s.ws == nil {
		return 0
	}
	tabState, ok := lookupTab(s.ws.Snapshot(), tab)
	if !ok {
		return 0
	}
	return len(tabState.Panes())
}

func lookupTab(state workspace.State, id workspace.TabID) (workspace.Tab, bool) {
	for _, tab := range state.Tabs {
		if tab.ID == id {
			return tab, true
		}
	}
	return workspace.Tab{}, false
}

func hasPane(panes []workspace.Pane, id workspace.PaneID) bool {
	for _, pane := range panes {
		if pane.ID == id {
			return true
		}
	}
	return false
}
