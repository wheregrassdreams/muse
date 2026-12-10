// Package window owns the use cases of one editing window: which tab and pane
// it focuses, how it splits a pane, and how its navigation history moves. It
// works only against the portable workspace state; the MyGo window, the
// workbench, the shell, and the editor remain adapters outside this package.
package window

import "errors"

// ID identifies one window within the application.
type ID string

// Policy bounds what one window may do. A non-positive MaxPanes means
// unlimited, which keeps the single-pane default an explicit choice of the
// caller rather than a package-wide assumption.
type Policy struct {
	MaxPanes int
}

// Allows reports whether a tab that already has panes leaves may accept one
// more pane. A negative count is never allowed.
func (p Policy) Allows(panes int) bool {
	if panes < 0 {
		return false
	}
	return p.MaxPanes <= 0 || panes < p.MaxPanes
}

var (
	// ErrPaneLimit reports that a tab already holds the maximum number of
	// panes the window policy permits.
	ErrPaneLimit = errors.New("window: pane limit reached")
	// ErrUnavailable reports that the service, its workspace port, or the
	// session it was asked to update is nil.
	ErrUnavailable = errors.New("window: service unavailable")
	// ErrUnknownTab reports that the workspace snapshot has no such tab.
	ErrUnknownTab = errors.New("window: unknown tab")
	// ErrUnknownPane reports that the target pane is not part of the tab.
	ErrUnknownPane = errors.New("window: unknown pane")
	// ErrInvalidSplit reports that a split request would not produce a valid
	// layout, for example a duplicate pane id or an invalid axis or ratio.
	ErrInvalidSplit = errors.New("window: invalid split")
)
