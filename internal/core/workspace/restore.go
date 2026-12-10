// Package workspace contains use cases that restore and persist a session
// across the workspace and application event boundary.
package workspace

import (
	"errors"
	"github.com/wheregrassdreams/tarn/internal/events"
)

var ErrUnavailable = errors.New("workspace repository is not configured")

type Restorer struct {
	store      Repository
	dispatcher *events.Dispatcher[WorkspaceRestored]
}

func NewRestorer(store Repository, dispatcher *events.Dispatcher[WorkspaceRestored]) *Restorer {
	return &Restorer{store: store, dispatcher: dispatcher}
}

func (r *Restorer) Restore() (RestorePlan, error) {
	if r == nil || r.store == nil {
		return RestorePlan{}, ErrUnavailable
	}
	state, err := r.store.Load()
	if err != nil {
		return RestorePlan{}, err
	}
	plan, err := makeRestorePlan(state)
	if err != nil {
		return RestorePlan{}, err
	}
	if r.dispatcher != nil {
		r.dispatcher.Publish(WorkspaceRestored{State: plan.State})
	}
	return plan, nil
}

func (r *Restorer) Persist(state State) error {
	if r == nil || r.store == nil {
		return ErrUnavailable
	}
	state, err := stateForPersistence(state)
	if err != nil {
		return err
	}
	return r.store.Save(state)
}
