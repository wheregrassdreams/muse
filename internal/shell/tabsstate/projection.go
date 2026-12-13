// Package tabsstate turns the workspace session into the one snapshot the
// tab UI reads. Components never touch the session: they read Snapshot and
// dispatch actions; the app calls Close/Move/Refresh here.
package tabsstate

import (
	"sync"

	"github.com/wheregrassdreams/tarn/workspace"
)

// Session is the subset of the workspace session the projection needs.
type Session interface {
	Snapshot() workspace.State
	CloseTab(workspace.TabID) (workspace.TabID, error)
	MoveTab(workspace.TabID, int) error
}

// Projection is a read-through snapshot with a revision. Zero value is empty;
// use New for a session.
type Projection struct {
	mu      sync.RWMutex
	session Session
	state   workspace.State
	rev     uint64
}

// New starts a projection from the session's current snapshot.
func New(session Session) *Projection {
	p := &Projection{session: session}
	p.Refresh()
	return p
}

// Refresh replaces the snapshot from the session and bumps Rev.
func (p *Projection) Refresh() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.session != nil {
		p.state = p.session.Snapshot()
	}
	p.rev++
}

// Snapshot returns the cached state. Callers must not mutate Tabs in place.
func (p *Projection) Snapshot() workspace.State {
	if p == nil {
		return workspace.State{}
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.state
}

// Rev increments after every Refresh. A renderer can use it as a key.
func (p *Projection) Rev() uint64 {
	if p == nil {
		return 0
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.rev
}

// Close closes a tab through the session and refreshes the snapshot.
func (p *Projection) Close(id workspace.TabID) error {
	if p == nil || p.session == nil {
		return nil
	}
	_, err := p.session.CloseTab(id)
	p.Refresh()
	return err
}

// Move reorders a tab through the session and refreshes the snapshot.
func (p *Projection) Move(id workspace.TabID, index int) error {
	if p == nil || p.session == nil {
		return nil
	}
	err := p.session.MoveTab(id, index)
	p.Refresh()
	return err
}
