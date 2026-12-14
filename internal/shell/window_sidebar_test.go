package shell

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/sidebarhost"
	"github.com/wheregrassdreams/tarn/internal/shell/workbench"
)

// TestSidebarQueriesReadTheCurrentWindowsHost: the outline row, the header's
// panel width and the reveal all ask the window the app is acting for. A
// second window's folded sidebar must not be read as the first window's, and
// the first window's must not answer for the focused one.
func TestSidebarQueriesReadTheCurrentWindowsHost(t *testing.T) {
	a, root := windowTestApp(t, map[string]string{
		"Alpha.md": "# Alpha\n\nalpha body\n",
		"Beta.md":  "# Beta\n\nbeta body\n",
	})
	betaTab, _, ok := a.tabForPath(filepath.Join(root, "Beta.md"))
	if !ok {
		t.Fatal("Beta.md has no tab")
	}
	opened := recordWindows(a)
	a.openTabWindow(betaTab, "")
	if len(*opened) != 1 {
		t.Fatalf("opened %d windows, want one", len(*opened))
	}
	window := (*opened)[0]
	// Rendering the window makes its workbench (and sidebar host).
	ui.NewTester(a.viewFor(window), 900, 700).Frame()
	host := a.sidebarHost(window)
	if host == nil {
		t.Fatal("the second window has no sidebar host")
	}
	host.SetSurface(sidebarhost.Leading, workbench.SurfaceOutline)

	// The first window is the app's window when no other is focused.
	a.windowing.focused = nil
	if !a.panelOpen() {
		t.Fatal("the first window's sidebar should be open")
	}
	if got := a.sidebarReveal(); got <= 0 {
		t.Fatalf("the first window's reveal = %.1f", got)
	}
	options := a.editorOptions()
	if options.OutlineInSidebar() {
		t.Fatal("the outline reports open for the first window, which shows files")
	}

	// Focus the second window: the same queries now read its own host.
	host.SetWidth(sidebarhost.Leading, 300)
	a.windowing.focused = window
	if got := a.sidebarReveal(); absSidebar(got-300) > 0.5 {
		t.Fatalf("the focused window's reveal = %.1f, want its own 300", got)
	}
	model := a.editorHeaderModel(false)
	if absSidebar(model.PanelWidth-300) > 0.5 {
		t.Fatalf("the header's PanelWidth = %.1f, want the focused window's 300", model.PanelWidth)
	}
	if !a.editorOptions().OutlineInSidebar() {
		t.Fatal("the outline is in the focused window's sidebar but the row says no")
	}
	host.SetOpen(sidebarhost.Leading, false)
	if a.panelOpen() {
		t.Fatal("the focused window's folded sidebar reads as open")
	}

	// The first window kept its own open state throughout.
	a.windowing.focused = nil
	if !a.panelOpen() {
		t.Fatal("closing the second window's sidebar folded the first one")
	}
}

func absSidebar(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// TestSurfaceSwitchesLiveInTheWindowHost: selecting a module writes the
// window's sidebar host, and the app's queries read it back. Nothing keeps a
// second panel field to mirror.
func TestSurfaceSwitchesLiveInTheWindowHost(t *testing.T) {
	a := New()
	if err := a.noteEditor().ReplaceUser("# A\n\nx\n"); err != nil {
		t.Fatal(err)
	}
	ui.NewTester(a.View, 1000, 700).Frame()
	host := a.sidebarHost(nil)
	if host == nil {
		t.Fatal("the first window has no sidebar host")
	}
	a.selectPanel(workbench.SurfaceOutline)
	if got, _ := host.Surface(sidebarhost.Leading).(workbench.Surface); got != workbench.SurfaceOutline {
		t.Fatalf("host surface = %v, want the outline", got)
	}
	if !a.panelOpen() || a.shellSurface() != workbench.SurfaceOutline {
		t.Fatalf("selecting the outline left the window at %v open=%v", a.shellSurface(), a.panelOpen())
	}
	// The same module folds, another module is a surface switch, not a fold.
	a.togglePanel(workbench.SurfaceOutline)
	if a.panelOpen() {
		t.Fatal("toggling the showing module did not fold the sidebar")
	}
	a.selectPanel(workbench.SurfaceFiles)
	if got, _ := host.Surface(sidebarhost.Leading).(workbench.Surface); got != workbench.SurfaceFiles {
		t.Fatalf("host surface = %v, want files", got)
	}
	if !a.panelOpen() {
		t.Fatal("selecting another module did not reopen the sidebar")
	}
}

// TestInspectorIsTheWindowsTrailingHost: the properties inspector's open and
// close are the trailing sidebar host's, one reveal, and a trailing gesture
// leaves the leading preference alone.
func TestInspectorIsTheWindowsTrailingHost(t *testing.T) {
	a := New()
	if err := a.noteEditor().ReplaceUser("# A\n\nx\n"); err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(a.View, 1200, 800)
	for range 2 {
		tester.Frame()
	}
	host := a.sidebarHost(nil)
	before := host.Persist()

	a.toggleInspector()
	if !a.features.properties.IsOpen() {
		t.Fatal("the toggle did not open the properties feature")
	}
	tester.Advance(260 * time.Millisecond)
	tester.Frame()
	trailing := host.State(sidebarhost.Trailing)
	if !trailing.Open || absSidebar(trailing.Reveal-trailing.Width) > 0.5 {
		t.Fatalf("open inspector = %+v, want the host open at its width", trailing)
	}
	if !tester.HasText("关联笔记") {
		t.Fatalf("the open inspector drew no card: trailing=%+v texts=%q", trailing, tester.Texts())
	}
	if got := host.Persist(); got != before {
		t.Fatalf("the inspector rewrote the leading preference: %+v -> %+v", before, got)
	}

	a.toggleInspector()
	tester.Advance(260 * time.Millisecond)
	tester.Frame()
	trailing = host.State(sidebarhost.Trailing)
	if trailing.Open || trailing.Reveal > 0.5 {
		t.Fatalf("closed inspector = %+v, want the host closed", trailing)
	}
	if a.features.properties.IsOpen() {
		t.Fatal("the toggle did not close the properties feature")
	}
}

// TestTrailingHostsArePerWindow: one window's inspector does not open another
// window's trailing column. Each session composes its own host over its own
// state.
func TestTrailingHostsArePerWindow(t *testing.T) {
	a, root := windowTestApp(t, map[string]string{
		"Beta.md": "# Beta\n\nbeta body\n",
	})
	tab, _, ok := a.tabForPath(filepath.Join(root, "Beta.md"))
	if !ok {
		t.Fatal("Beta.md has no tab")
	}
	opened := recordWindows(a)
	a.openTabWindow(tab, "")
	if len(*opened) != 1 {
		t.Fatalf("opened %d windows, want one", len(*opened))
	}
	second := (*opened)[0]
	ui.NewTester(a.viewFor(second), 900, 700).Frame()
	ui.NewTester(a.View, 1100, 700).Frame()
	firstHost, secondHost := a.sidebarHost(nil), a.sidebarHost(second)
	if firstHost == nil || secondHost == nil {
		t.Fatal("a window has no sidebar host")
	}
	secondHost.SetRestWidth(sidebarhost.Trailing, 300)
	secondHost.SetOpen(sidebarhost.Trailing, true)
	if firstHost.State(sidebarhost.Trailing).Open {
		t.Fatal("the second window's inspector opened the first window's")
	}
	if !secondHost.State(sidebarhost.Trailing).Open {
		t.Fatal("the second window's inspector did not open")
	}
}
