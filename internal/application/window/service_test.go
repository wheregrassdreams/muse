package window

import (
	"errors"
	"reflect"
	"testing"

	"github.com/wheregrassdreams/tarn/workspace"
)

// fakeWorkspace is an in-memory Workspace port. It deliberately keeps the
// workspace package's own errors so the service is tested as an adapter that
// passes them through rather than inventing new ones.
type fakeWorkspace struct {
	state workspace.State
}

func (f *fakeWorkspace) Snapshot() workspace.State { return f.state }

func (f *fakeWorkspace) Focus(tab workspace.TabID, pane workspace.PaneID) error {
	index := f.tabIndex(tab)
	if index < 0 {
		return workspace.ErrUnknownTab
	}
	if !hasPane(f.state.Tabs[index].Panes(), pane) {
		return workspace.ErrUnknownPane
	}
	f.state.Tabs[index].ActivePaneID = pane
	f.state.ActiveTab = tab
	return nil
}

func (f *fakeWorkspace) ClosePane(tab workspace.TabID, pane workspace.PaneID) (workspace.PaneID, error) {
	index := f.tabIndex(tab)
	if index < 0 {
		return "", workspace.ErrUnknownTab
	}
	tabState := &f.state.Tabs[index]
	if !hasPane(tabState.Panes(), pane) {
		return "", workspace.ErrUnknownPane
	}
	if !removeFakePane(&tabState.Layout, pane) {
		return "", workspace.ErrUnknownPane
	}
	remaining := tabState.Panes()
	if len(remaining) == 0 {
		tabState.ActivePaneID = ""
		return "", nil
	}
	if tabState.ActivePaneID == pane {
		tabState.ActivePaneID = remaining[0].ID
	}
	return tabState.ActivePaneID, nil
}

func (f *fakeWorkspace) SetLayout(tab workspace.TabID, layout workspace.LayoutNode) error {
	index := f.tabIndex(tab)
	if index < 0 {
		return workspace.ErrUnknownTab
	}
	f.state.Tabs[index].Layout = layout
	return nil
}

func (f *fakeWorkspace) ActivateTab(tab workspace.TabID) (workspace.PaneID, error) {
	index := f.tabIndex(tab)
	if index < 0 {
		return "", workspace.ErrUnknownTab
	}
	tabState := &f.state.Tabs[index]
	if tabState.ActivePaneID == "" {
		if panes := tabState.Panes(); len(panes) > 0 {
			tabState.ActivePaneID = panes[0].ID
		}
	}
	f.state.ActiveTab = tab
	return tabState.ActivePaneID, nil
}

func (f *fakeWorkspace) tabIndex(id workspace.TabID) int {
	for i, tab := range f.state.Tabs {
		if tab.ID == id {
			return i
		}
	}
	return -1
}

func removeFakePane(node *workspace.LayoutNode, id workspace.PaneID) bool {
	if !node.IsSplit() {
		if pane, ok := node.Leaf(); ok && pane.ID == id {
			*node = workspace.LayoutNode{}
			return true
		}
		return false
	}
	if removeFakePane(&node.Split.First, id) {
		if emptyNode(node.Split.First) {
			*node = node.Split.Next
		}
		return true
	}
	if removeFakePane(&node.Split.Next, id) {
		if emptyNode(node.Split.Next) {
			*node = node.Split.First
		}
		return true
	}
	return false
}

func emptyNode(node workspace.LayoutNode) bool {
	return !node.IsLeaf() && !node.IsSplit()
}

func testState() workspace.State {
	return workspace.State{
		Version:   1,
		ActiveTab: "t1",
		Tabs: []workspace.Tab{
			{
				ID: "t1",
				Layout: workspace.Branch(workspace.Horizontal, .5,
					workspace.Leaf(workspace.Pane{ID: "left", Document: workspace.Document{Path: "/left.md"}}),
					workspace.Leaf(workspace.Pane{ID: "right", Document: workspace.Document{Path: "/right.md"}}),
				),
				ActivePaneID: "left",
			},
			{
				ID:           "t2",
				Layout:       workspace.Leaf(workspace.Pane{ID: "other", Document: workspace.Document{Path: "/other.md"}}),
				ActivePaneID: "other",
			},
		},
	}
}

func singlePaneState() workspace.State {
	return workspace.State{
		Version:   1,
		ActiveTab: "t1",
		Tabs: []workspace.Tab{{
			ID:           "t1",
			Layout:       workspace.Leaf(workspace.Pane{ID: "only", Document: workspace.Document{Path: "/only.md"}}),
			ActivePaneID: "only",
		}},
	}
}

func mustTab(t *testing.T, fake *fakeWorkspace, id workspace.TabID) workspace.Tab {
	t.Helper()
	tab, ok := lookupTab(fake.state, id)
	if !ok {
		t.Fatalf("fake workspace has no tab %q", id)
	}
	return tab
}

func TestPolicyAllows(t *testing.T) {
	tests := []struct {
		name  string
		limit int
		panes int
		want  bool
	}{
		{"unlimited zero", 0, 100, true},
		{"unlimited negative", -1, 3, true},
		{"limit one empty", 1, 0, true},
		{"limit one full", 1, 1, false},
		{"limit two with one", 2, 1, true},
		{"limit two full", 2, 2, false},
		{"negative panes", 0, -1, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := (Policy{MaxPanes: test.limit}).Allows(test.panes); got != test.want {
				t.Fatalf("Policy{MaxPanes:%d}.Allows(%d) = %v, want %v", test.limit, test.panes, got, test.want)
			}
		})
	}
}

func TestServiceFocusAndActivate(t *testing.T) {
	fake := &fakeWorkspace{state: testState()}
	svc := New(fake, Policy{})
	sess := NewWindowSession("win", "t1", "left", true)

	if err := svc.Focus(sess, "t1", "right"); err != nil {
		t.Fatalf("Focus() error = %v", err)
	}
	if sess.Tab != "t1" || sess.Pane != "right" {
		t.Fatalf("session = tab:%q pane:%q, want t1/right", sess.Tab, sess.Pane)
	}
	if got := mustTab(t, fake, "t1").ActivePaneID; got != "right" {
		t.Fatalf("workspace active pane = %q, want right", got)
	}

	if err := svc.Activate(sess, "t2"); err != nil {
		t.Fatalf("Activate() error = %v", err)
	}
	if sess.Tab != "t2" || sess.Pane != "other" {
		t.Fatalf("session after activate = tab:%q pane:%q, want t2/other", sess.Tab, sess.Pane)
	}
	if fake.state.ActiveTab != "t2" {
		t.Fatalf("workspace active tab = %q, want t2", fake.state.ActiveTab)
	}
}

func TestServiceSplit(t *testing.T) {
	fake := &fakeWorkspace{state: testState()}
	svc := New(fake, Policy{})
	sess := NewWindowSession("win", "t1", "left", true)
	newPane := workspace.Pane{ID: "bottom", Document: workspace.Document{Path: "/bottom.md"}}

	if err := svc.Split(sess, "t1", "left", newPane, workspace.Vertical, .4); err != nil {
		t.Fatalf("Split() error = %v", err)
	}
	if sess.Tab != "t1" || sess.Pane != "bottom" {
		t.Fatalf("session = tab:%q pane:%q, want t1/bottom", sess.Tab, sess.Pane)
	}
	tab := mustTab(t, fake, "t1")
	panes := tab.Panes()
	if len(panes) != 3 {
		t.Fatalf("pane count = %d, want 3", len(panes))
	}
	root := tab.Layout
	if !root.IsSplit() || root.Split.Axis != workspace.Horizontal || root.Split.Ratio != .5 {
		t.Fatalf("root = %+v, want horizontal/.5 split", root)
	}
	if right, ok := root.Split.Next.Leaf(); !ok || right.ID != "right" {
		t.Fatalf("root next = %+v, want the untouched right leaf", root.Split.Next)
	}
	target := root.Split.First
	if !target.IsSplit() || target.Split.Axis != workspace.Vertical || target.Split.Ratio != .4 {
		t.Fatalf("target split = %+v, want vertical/.4", target)
	}
	if first, _ := target.Split.First.Leaf(); first.ID != "left" || first.Document.Path != "/left.md" {
		t.Fatalf("target first = %+v, want the original left pane", target.Split.First)
	}
	if next, _ := target.Split.Next.Leaf(); !reflect.DeepEqual(next, newPane) {
		t.Fatalf("target next = %+v, want %+v", target.Split.Next, newPane)
	}
}

func TestServiceSplitEnforcesPaneLimit(t *testing.T) {
	fake := &fakeWorkspace{state: singlePaneState()}
	svc := New(fake, Policy{MaxPanes: 1})
	sess := NewWindowSession("win", "t1", "only", true)

	err := svc.Split(sess, "t1", "only", workspace.Pane{ID: "new", Document: workspace.Document{Path: "/new.md"}}, workspace.Vertical, .5)
	if !errors.Is(err, ErrPaneLimit) {
		t.Fatalf("Split() error = %v, want ErrPaneLimit", err)
	}
	if got := len(mustTab(t, fake, "t1").Panes()); got != 1 {
		t.Fatalf("pane count = %d, want 1 after rejected split", got)
	}
	if sess.Pane != "only" {
		t.Fatalf("session pane = %q, want only after rejected split", sess.Pane)
	}
}

func TestServiceSplitRejectsInvalidRequests(t *testing.T) {
	tests := []struct {
		name string
		pane workspace.Pane
		axis workspace.Axis
		rate float64
		want error
	}{
		{"missing target", workspace.Pane{ID: "new", Document: workspace.Document{Path: "/new.md"}}, workspace.Vertical, .5, ErrUnknownPane},
		{"duplicate pane", workspace.Pane{ID: "right", Document: workspace.Document{Path: "/new.md"}}, workspace.Vertical, .5, ErrInvalidSplit},
		{"empty pane", workspace.Pane{}, workspace.Vertical, .5, ErrInvalidSplit},
		{"invalid axis", workspace.Pane{ID: "new", Document: workspace.Document{Path: "/new.md"}}, "diagonal", .5, ErrInvalidSplit},
		{"invalid ratio", workspace.Pane{ID: "new", Document: workspace.Document{Path: "/new.md"}}, workspace.Vertical, 1, ErrInvalidSplit},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fake := &fakeWorkspace{state: testState()}
			svc := New(fake, Policy{})
			sess := NewWindowSession("win", "t1", "left", true)
			target := workspace.PaneID("left")
			if test.name == "missing target" {
				target = "missing"
			}
			err := svc.Split(sess, "t1", target, test.pane, test.axis, test.rate)
			if !errors.Is(err, test.want) {
				t.Fatalf("Split() error = %v, want %v", err, test.want)
			}
			if got := len(mustTab(t, fake, "t1").Panes()); got != 2 {
				t.Fatalf("pane count = %d, want unchanged 2", got)
			}
			if sess.Pane != "left" {
				t.Fatalf("session pane = %q, want left", sess.Pane)
			}
		})
	}
}

func TestServiceClosePaneUpdatesSession(t *testing.T) {
	fake := &fakeWorkspace{state: testState()}
	svc := New(fake, Policy{})
	sess := NewWindowSession("win", "t1", "right", true)

	next, err := svc.ClosePane(sess, "t1", "right")
	if err != nil {
		t.Fatalf("ClosePane() error = %v", err)
	}
	if next != "left" {
		t.Fatalf("ClosePane() next = %q, want left", next)
	}
	if sess.Pane != "left" {
		t.Fatalf("session pane = %q, want left", sess.Pane)
	}
	if got := svc.PaneCount("t1"); got != 1 {
		t.Fatalf("PaneCount() = %d, want 1", got)
	}

	next, err = svc.ClosePane(sess, "t1", "left")
	if err != nil {
		t.Fatalf("ClosePane() last pane error = %v", err)
	}
	if next != "" || sess.Pane != "" {
		t.Fatalf("after closing last pane: next:%q session pane:%q, want empty", next, sess.Pane)
	}
	if got := svc.PaneCount("t1"); got != 0 {
		t.Fatalf("PaneCount() = %d, want 0", got)
	}
}

func TestServiceClosePaneLeavesUnfocusedAndOtherTabSessionsAlone(t *testing.T) {
	fake := &fakeWorkspace{state: testState()}
	svc := New(fake, Policy{})
	sess := NewWindowSession("win", "t1", "left", true)

	next, err := svc.ClosePane(sess, "t1", "right")
	if err != nil {
		t.Fatalf("ClosePane() error = %v", err)
	}
	if next != "left" || sess.Pane != "left" {
		t.Fatalf("unfocused close: next:%q session pane:%q, want left/left", next, sess.Pane)
	}

	other := NewWindowSession("win", "t2", "other", true)
	next, err = svc.ClosePane(other, "t1", "left")
	if err != nil {
		t.Fatalf("ClosePane() other tab error = %v", err)
	}
	if next != "" || other.Tab != "t2" || other.Pane != "other" {
		t.Fatalf("other-tab session = tab:%q pane:%q next:%q, want t2/other/empty", other.Tab, other.Pane, next)
	}
}

func TestServiceUnknownTab(t *testing.T) {
	fake := &fakeWorkspace{state: testState()}
	svc := New(fake, Policy{})
	sess := NewWindowSession("win", "t1", "left", true)

	if err := svc.Split(sess, "missing", "left", workspace.Pane{ID: "new"}, workspace.Vertical, .5); !errors.Is(err, ErrUnknownTab) {
		t.Fatalf("Split() error = %v, want ErrUnknownTab", err)
	}
	if err := svc.Focus(sess, "missing", "left"); !errors.Is(err, workspace.ErrUnknownTab) {
		t.Fatalf("Focus() error = %v, want workspace.ErrUnknownTab", err)
	}
	if err := svc.Activate(sess, "missing"); !errors.Is(err, workspace.ErrUnknownTab) {
		t.Fatalf("Activate() error = %v, want workspace.ErrUnknownTab", err)
	}
	if _, err := svc.ClosePane(sess, "missing", "left"); !errors.Is(err, workspace.ErrUnknownTab) {
		t.Fatalf("ClosePane() error = %v, want workspace.ErrUnknownTab", err)
	}
	if got := svc.PaneCount("missing"); got != 0 {
		t.Fatalf("PaneCount() = %d, want 0", got)
	}
}

func TestServiceUnknownPane(t *testing.T) {
	fake := &fakeWorkspace{state: testState()}
	svc := New(fake, Policy{})
	sess := NewWindowSession("win", "t1", "left", true)

	if err := svc.Focus(sess, "t1", "missing"); !errors.Is(err, workspace.ErrUnknownPane) {
		t.Fatalf("Focus() error = %v, want workspace.ErrUnknownPane", err)
	}
	if err := svc.Split(sess, "t1", "missing", workspace.Pane{ID: "new", Document: workspace.Document{Path: "/new.md"}}, workspace.Vertical, .5); !errors.Is(err, ErrUnknownPane) {
		t.Fatalf("Split() error = %v, want ErrUnknownPane", err)
	}
	if _, err := svc.ClosePane(sess, "t1", "missing"); !errors.Is(err, workspace.ErrUnknownPane) {
		t.Fatalf("ClosePane() error = %v, want workspace.ErrUnknownPane", err)
	}
}

func TestServiceNilInputs(t *testing.T) {
	var nilService *Service
	sess := NewWindowSession("win", "t1", "left", true)
	if err := nilService.Focus(sess, "t1", "left"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("nil Focus() error = %v, want ErrUnavailable", err)
	}
	if err := nilService.Activate(sess, "t1"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("nil Activate() error = %v, want ErrUnavailable", err)
	}
	if err := nilService.Split(sess, "t1", "left", workspace.Pane{ID: "new"}, workspace.Vertical, .5); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("nil Split() error = %v, want ErrUnavailable", err)
	}
	if _, err := nilService.ClosePane(sess, "t1", "left"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("nil ClosePane() error = %v, want ErrUnavailable", err)
	}
	if got := nilService.PaneCount("t1"); got != 0 {
		t.Fatalf("nil PaneCount() = %d, want 0", got)
	}

	withoutWorkspace := New(nil, Policy{})
	if err := withoutWorkspace.Focus(sess, "t1", "left"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("nil workspace Focus() error = %v, want ErrUnavailable", err)
	}
	if got := withoutWorkspace.PaneCount("t1"); got != 0 {
		t.Fatalf("nil workspace PaneCount() = %d, want 0", got)
	}

	fake := &fakeWorkspace{state: testState()}
	svc := New(fake, Policy{})
	if err := svc.Focus(nil, "t1", "left"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("nil session Focus() error = %v, want ErrUnavailable", err)
	}
	if err := svc.Activate(nil, "t1"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("nil session Activate() error = %v, want ErrUnavailable", err)
	}
	if err := svc.Split(nil, "t1", "left", workspace.Pane{ID: "new"}, workspace.Vertical, .5); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("nil session Split() error = %v, want ErrUnavailable", err)
	}
	if _, err := svc.ClosePane(nil, "t1", "left"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("nil session ClosePane() error = %v, want ErrUnavailable", err)
	}
}

func TestServicePassesWorkspaceErrorsThrough(t *testing.T) {
	backendErr := errors.New("workspace rejected the write")
	fake := &failingWorkspace{fakeWorkspace: fakeWorkspace{state: testState()}, err: backendErr}
	svc := New(fake, Policy{})
	sess := NewWindowSession("win", "t1", "left", true)

	if err := svc.Focus(sess, "t1", "right"); !errors.Is(err, backendErr) {
		t.Fatalf("Focus() error = %v, want backend error", err)
	}
	if err := svc.Activate(sess, "t1"); !errors.Is(err, backendErr) {
		t.Fatalf("Activate() error = %v, want backend error", err)
	}
	if err := svc.Split(sess, "t1", "left", workspace.Pane{ID: "new", Document: workspace.Document{Path: "/new.md"}}, workspace.Vertical, .5); !errors.Is(err, backendErr) {
		t.Fatalf("Split() error = %v, want backend error", err)
	}
	if _, err := svc.ClosePane(sess, "t1", "left"); !errors.Is(err, backendErr) {
		t.Fatalf("ClosePane() error = %v, want backend error", err)
	}
	if sess.Pane != "left" {
		t.Fatalf("session pane = %q, want left after backend failures", sess.Pane)
	}
}

// failingWorkspace makes SetLayout/Focus/ActivateTab/ClosePane fail so the
// service cannot mistake a failed write for a successful transition.
type failingWorkspace struct {
	fakeWorkspace
	err error
}

func (f *failingWorkspace) Focus(workspace.TabID, workspace.PaneID) error { return f.err }

func (f *failingWorkspace) ClosePane(workspace.TabID, workspace.PaneID) (workspace.PaneID, error) {
	return "", f.err
}

func (f *failingWorkspace) SetLayout(workspace.TabID, workspace.LayoutNode) error { return f.err }

func (f *failingWorkspace) ActivateTab(workspace.TabID) (workspace.PaneID, error) {
	return "", f.err
}
