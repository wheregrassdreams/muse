package tabsstate

import (
	"errors"
	"testing"

	"github.com/wheregrassdreams/tarn/workspace"
)

type fakeSession struct {
	state  workspace.State
	closed []workspace.TabID
	moved  []int
	err    error
}

func (f *fakeSession) Snapshot() workspace.State { return f.state }
func (f *fakeSession) CloseTab(id workspace.TabID) (workspace.TabID, error) {
	if f.err != nil {
		return "", f.err
	}
	f.closed = append(f.closed, id)
	out := f.state.Tabs[:0]
	for _, tab := range f.state.Tabs {
		if tab.ID != id {
			out = append(out, tab)
		}
	}
	f.state.Tabs = out
	if len(out) > 0 {
		f.state.ActiveTab = out[0].ID
	} else {
		f.state.ActiveTab = ""
	}
	return f.state.ActiveTab, nil
}
func (f *fakeSession) MoveTab(id workspace.TabID, index int) error {
	if f.err != nil {
		return f.err
	}
	f.moved = append(f.moved, index)
	return nil
}

func TestProjectionRefreshesAfterCloseAndMove(t *testing.T) {
	f := &fakeSession{state: workspace.State{Tabs: []workspace.Tab{{ID: "a"}, {ID: "b"}}, ActiveTab: "a"}}
	p := New(f)
	if p.Rev() != 1 {
		t.Fatalf("initial rev = %d, want 1", p.Rev())
	}
	if got := len(p.Snapshot().Tabs); got != 2 {
		t.Fatalf("tabs = %d", got)
	}
	if err := p.Close("a"); err != nil {
		t.Fatal(err)
	}
	if got := len(p.Snapshot().Tabs); got != 1 {
		t.Fatalf("after close tabs = %d", got)
	}
	if p.Rev() != 2 {
		t.Fatalf("rev after close = %d, want 2", p.Rev())
	}
	if err := p.Move("b", 0); err != nil {
		t.Fatal(err)
	}
	if p.Rev() != 3 {
		t.Fatalf("rev after move = %d, want 3", p.Rev())
	}
}

func TestProjectionKeepsSnapshotOnError(t *testing.T) {
	f := &fakeSession{state: workspace.State{Tabs: []workspace.Tab{{ID: "a"}}, ActiveTab: "a"}, err: errors.New("no")}
	p := New(f)
	if err := p.Close("a"); err == nil {
		t.Fatal("expected error")
	}
	if got := len(p.Snapshot().Tabs); got != 1 {
		t.Fatalf("tabs after failed close = %d", got)
	}
}
