package workspaceui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	appworkspace "muse/application/workspace"
	hosting "muse/nativeui/workbench/framework/hosting"
	domain "muse/workspace"
)

// testContent is a hosting.Content stand-in that counts render passes, so a
// test can tell whether the workspace host projected a pane surface.
type testContent struct{ rendered int }

func (c *testContent) Render(*ui.Context) { c.rendered++ }
func (*testContent) Close()               {}

func TestHostRestoreOpensActiveTabPanesAndRestoresFocus(t *testing.T) {
	manager := hosting.NewManager(nil)
	var requests []PaneRequest
	host := NewHost(Ports{
		Windows: manager,
		OpenPane: func(request PaneRequest) (hosting.Handle, error) {
			requests = append(requests, request)
			content := &testContent{}
			return manager.Open(content, hosting.Placement{Host: MainHost, Pane: hosting.PaneID(request.PaneID), Layer: hosting.PaneContent})
		},
	})
	plan := appworkspace.RestorePlan{
		ActiveTab: "main", ActivePane: "right",
		Documents: []appworkspace.DocumentRestore{
			{TabID: "main", PaneID: "left", Path: "/notes/left.md", Cursor: 3},
			{TabID: "main", PaneID: "right", Path: "/notes/right.md", Cursor: 8, Focused: true},
			{TabID: "later", PaneID: "later-pane", Path: "/notes/later.md", Cursor: 13},
		},
	}
	if err := host.OpenRestorePlan(plan); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 2 || requests[0].PaneID != "left" || requests[1].PaneID != "right" {
		t.Fatalf("opened pane requests = %+v, want active tab only", requests)
	}
	if requests[0].Path != "/notes/left.md" || requests[0].CursorOffset != 3 || requests[1].Path != "/notes/right.md" || requests[1].CursorOffset != 8 {
		t.Fatalf("restore document details = %+v", requests)
	}
	if pane, ok := manager.FocusedPane(MainHost); !ok || pane != "right" {
		t.Fatalf("focused pane = %q, %t; want right", pane, ok)
	}
	if host.PaneHandle("left").IsZero() || host.PaneHandle("right").IsZero() || !host.PaneHandle("later-pane").IsZero() {
		t.Fatalf("registered pane slots = left:%v right:%v later:%v", host.PaneHandle("left"), host.PaneHandle("right"), host.PaneHandle("later-pane"))
	}
	host.ClosePaneSlots()
	if !host.PaneHandle("left").IsZero() || !host.PaneHandle("right").IsZero() {
		t.Fatal("closing pane slots retained handles")
	}
}

func TestHostRestoreUsesApplicationDefaultTabPlan(t *testing.T) {
	manager := hosting.NewManager(nil)
	var requests []PaneRequest
	host := NewHost(Ports{
		Windows: manager,
		OpenPane: func(request PaneRequest) (hosting.Handle, error) {
			requests = append(requests, request)
			return manager.Open(&testContent{}, hosting.Placement{Host: MainHost, Pane: hosting.PaneID(request.PaneID), Layer: hosting.PaneContent})
		},
	})
	plan := appworkspace.RestorePlan{DefaultTab: appworkspace.DefaultTabPlan{
		Decision: appworkspace.CreateBlankTab, TabID: appworkspace.DefaultTabID, PaneID: appworkspace.DefaultPaneID,
	}}
	if err := host.OpenRestorePlan(plan); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || requests[0].TabID != "main" || requests[0].PaneID != "editor" || requests[0].Path != "" || !requests[0].Focused {
		t.Fatalf("default pane requests = %+v", requests)
	}
}

func TestHostOpenPaneReplacesLiveSurfaceInSameSlot(t *testing.T) {
	manager := hosting.NewManager(nil)
	opened := 0
	host := NewHost(Ports{
		Windows: manager,
		OpenPane: func(request PaneRequest) (hosting.Handle, error) {
			opened++
			content := &testContent{}
			return manager.Open(content, hosting.Placement{Host: MainHost, Pane: hosting.PaneID(request.PaneID), Layer: hosting.PaneContent})
		},
	})
	first, err := host.OpenPane(PaneRequest{TabID: appworkspace.DefaultTabID, PaneID: appworkspace.DefaultPaneID, Focused: true})
	if err != nil {
		t.Fatal(err)
	}
	second, err := host.OpenPane(PaneRequest{TabID: appworkspace.DefaultTabID, PaneID: appworkspace.DefaultPaneID, Path: "/notes/next.md", Focused: true})
	if err != nil {
		t.Fatal(err)
	}
	if opened != 2 || first == second || manager.Contains(first) || host.PaneHandle(appworkspace.DefaultPaneID) != second {
		t.Fatalf("open count=%d handles=(%v,%v) slot=%v", opened, first, second, host.PaneHandle(appworkspace.DefaultPaneID))
	}
}

func TestHostRegisterReplaceReleaseAndFocusPaneSlots(t *testing.T) {
	manager := hosting.NewManager(nil)
	host := NewHost(Ports{Windows: manager})
	firstContent, secondContent := &testContent{}, &testContent{}
	first, err := manager.Open(firstContent, hosting.Placement{Host: MainHost, Pane: "editor", Layer: hosting.PaneContent})
	if err != nil {
		t.Fatal(err)
	}
	second, err := manager.Open(secondContent, hosting.Placement{Host: MainHost, Pane: "editor", Layer: hosting.PaneContent})
	if err != nil {
		t.Fatal(err)
	}
	host.RegisterPane("editor", first)
	host.RegisterPane("editor", second)
	if manager.Contains(first) || host.PaneHandle("editor") != second {
		t.Fatal("replacing pane slot did not close and replace the old handle")
	}
	if !manager.Focus(second) || host.FocusedPane("") != "editor" {
		t.Fatal("focused pane did not resolve from the window host")
	}
	host.ReleasePane("editor")
	if !host.PaneHandle("editor").IsZero() || !manager.Contains(second) {
		t.Fatal("release should forget the slot without closing its handle")
	}
	host.RegisterPane("editor", second)
	if err := host.ClosePaneSlot("editor"); err != nil {
		t.Fatal(err)
	}
	if manager.Contains(second) || !host.PaneHandle("editor").IsZero() {
		t.Fatal("closing pane slot should close the handle and clear its mapping")
	}
}

func TestHostRenderForwardsFocusActionsAndPaneContent(t *testing.T) {
	manager := hosting.NewManager(nil)
	content := &testContent{}
	handle, err := manager.Open(content, hosting.Placement{Host: MainHost, Pane: "editor", Layer: hosting.PaneContent})
	if err != nil {
		t.Fatal(err)
	}
	host := NewHost(Ports{Windows: manager})
	host.RegisterPane("editor", handle)
	state := domain.State{Version: 1, ActiveTab: "main", Tabs: []domain.Tab{{
		ID: "main", ActivePaneID: "editor",
		Layout: domain.Leaf(domain.Pane{ID: "editor", Document: domain.Document{Path: "/note.md"}}),
	}}}
	var actions []Action
	tester := ui.NewTester(func(c *ui.Context) {
		host.Render(c, state, func(action Action) { actions = append(actions, action) })
	}, 800, 600)
	tester.Frame()
	if content.rendered == 0 {
		t.Fatal("host did not project pane content")
	}
	tester.ClickAt(80, 80)
	if len(actions) == 0 || actions[len(actions)-1].Kind != FocusPane || actions[len(actions)-1].PaneID != "editor" {
		t.Fatalf("focus actions = %+v", actions)
	}
}

func TestHostRenderShowsDefaultPaneBeforeWorkspaceHasDurableTab(t *testing.T) {
	manager := hosting.NewManager(nil)
	content := &testContent{}
	handle, err := manager.Open(content, hosting.Placement{Host: MainHost, Pane: hosting.PaneID(appworkspace.DefaultPaneID), Layer: hosting.PaneContent})
	if err != nil {
		t.Fatal(err)
	}
	host := NewHost(Ports{Windows: manager})
	host.RegisterPane(appworkspace.DefaultPaneID, handle)
	tester := ui.NewTester(func(c *ui.Context) {
		host.Render(c, domain.State{Version: 1}, nil)
	}, 800, 600)
	tester.Frame()
	if content.rendered == 0 {
		t.Fatal("host did not render the default blank pane without a durable active tab")
	}
}

// TestHostActivateRestorePlanKeepsOtherTabsAlive is the pane-lifetime rule the
// per-pane autosave workflow depends on: activating a tab shows that tab's
// panes but must not close the surfaces (and buffers) of the tab left behind.
func TestHostActivateRestorePlanKeepsOtherTabsAlive(t *testing.T) {
	manager := hosting.NewManager(nil)
	var requests []PaneRequest
	host := NewHost(Ports{
		Windows: manager,
		OpenPane: func(request PaneRequest) (hosting.Handle, error) {
			requests = append(requests, request)
			return manager.Open(&testContent{}, hosting.Placement{Host: MainHost, Pane: hosting.PaneID(request.PaneID), Layer: hosting.PaneContent})
		},
	})
	firstTab := appworkspace.RestorePlan{
		ActiveTab: "one", ActivePane: "one-pane",
		Documents: []appworkspace.DocumentRestore{{TabID: "one", PaneID: "one-pane", Path: "/notes/one.md", Focused: true}},
	}
	if err := host.OpenRestorePlan(firstTab); err != nil {
		t.Fatal(err)
	}
	firstHandle := host.PaneHandle("one-pane")
	if firstHandle.IsZero() {
		t.Fatal("first tab pane did not open")
	}

	secondTab := appworkspace.RestorePlan{
		ActiveTab: "two", ActivePane: "two-pane",
		Documents: []appworkspace.DocumentRestore{{TabID: "two", PaneID: "two-pane", Path: "/notes/two.md", Focused: true}},
	}
	if err := host.ActivateRestorePlan(secondTab); err != nil {
		t.Fatal(err)
	}
	if host.PaneHandle("one-pane") != firstHandle || !manager.Contains(firstHandle) {
		t.Fatal("activating a tab disposed the previous tab's live pane")
	}
	if host.PaneHandle("two-pane").IsZero() {
		t.Fatal("activating a tab did not open its pane")
	}
	secondHandle := host.PaneHandle("two-pane")
	if pane, ok := manager.FocusedPane(MainHost); !ok || pane != "two-pane" {
		t.Fatalf("focused pane = %q, %t; want two-pane", pane, ok)
	}

	// Coming back reuses the live surface instead of reloading it.
	if err := host.ActivateRestorePlan(firstTab); err != nil {
		t.Fatal(err)
	}
	if host.PaneHandle("one-pane") != firstHandle {
		t.Fatal("reactivating a tab replaced its live pane")
	}
	if len(requests) != 2 {
		t.Fatalf("pane opener ran %d times, want one per created pane", len(requests))
	}

	// Opening a fresh workspace (startup or vault switch) still closes
	// everything the old workspace owned.
	if err := host.OpenRestorePlan(firstTab); err != nil {
		t.Fatal(err)
	}
	if manager.Contains(firstHandle) || manager.Contains(secondHandle) {
		t.Fatal("replacing the workspace kept the previous panes alive")
	}
}
