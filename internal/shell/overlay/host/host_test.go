package host_test

import (
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/contract"
	overlayhost "github.com/wheregrassdreams/tarn/internal/shell/overlay/host"
)

const (
	windowW float32 = 800
	windowH float32 = 600
)

// testWindow is one window's page and overlay host. The page is a full-window
// box that counts pointer input, with a base button and a low anchor over it.
type testWindow struct {
	host *overlayhost.Host

	// base and low are the page's elements; tests use them as placement
	// anchors, the way a feature would after its view made them.
	base, low ui.Element

	pageClicks  int
	pageHovers  int
	baseClicks  int
	baseHovers  int
	panelClicks map[string]int
	closed      []string
}

func newTestWindow(t *testing.T) (*testWindow, *ui.Tester) {
	t.Helper()
	w := &testWindow{host: overlayhost.New(), panelClicks: map[string]int{}}
	tt := ui.NewTester(func() {
		ui.Box().Label("Page").Style(
			s.Position(s.Absolute),
			s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
			s.Background(s.RGB(30, 60, 120)),
		).OnHover(func(in bool) {
			if in {
				w.pageHovers++
			}
		}).OnClick(func() { w.pageClicks++ })
		w.base = ui.Button("Base").Style(
			s.Position(s.Absolute),
			s.Left(40), s.Top(40), s.Width(120), s.Height(32),
		).OnHover(func(in bool) {
			if in {
				w.baseHovers++
			}
		}).OnClick(func() { w.baseClicks++ })
		// An anchor at the window's bottom edge, where a panel has no room
		// below and must flip above.
		w.low = ui.Box().Label("Low anchor").Style(
			s.Position(s.Absolute),
			s.Left(40), s.Top(560), s.Width(120), s.Height(32),
			s.Background(s.RGB(40, 80, 40)),
		)
		// The window composes its overlay host after the page, as
		// renderWindow does, so the layer is above every page element.
		w.host.Bind()
	}, windowW, windowH)
	tt.SetScale(1)
	tt.Frame()
	tt.Frame()
	return w, tt
}

// panelFactory labels the host-owned panel and gives it a click handler and a
// button, so a test can tell "inside the panel" from "the page under it".
func (w *testWindow) panelFactory(id string) func(ui.Element) {
	return func(panel ui.Element) {
		panel.Label("Panel " + id)
		panel.Style(s.Background(s.RGB(240, 240, 240)))
		panel.OnClick(func() { w.panelClicks[id]++ })
		ui.Button("Action "+id).Style(
			s.Position(s.Absolute), s.Left(8), s.Top(6), s.Width(100), s.Height(26),
		).OnClick(func() { w.panelClicks[id]++ })
	}
}

func (w *testWindow) open(t *testing.T, req overlayhost.Request) {
	t.Helper()
	if req.Panel == nil {
		req.Panel = w.panelFactory(req.ID)
	}
	if err := w.host.Open(req); err != nil {
		t.Fatalf("open %q: %v", req.ID, err)
	}
}

func rectOf(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no element labelled %q among %v", label, tt.Texts())
	}
	return r
}

// TestEmptyHostLeavesHoverAndClickToThePage is the pass-through contract: the
// host layer spans the window but takes nothing while it holds no entry.
func TestEmptyHostLeavesHoverAndClickToThePage(t *testing.T) {
	w, tt := newTestWindow(t)
	defer tt.Close()
	if w.host.Len() != 0 {
		t.Fatalf("a fresh host holds %d entries", w.host.Len())
	}

	if err := tt.Hover("Base"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.baseHovers == 0 {
		t.Fatal("the page button never saw the hover under the empty host")
	}
	if err := tt.Click("Base"); err != nil {
		t.Fatal(err)
	}
	if w.baseClicks != 1 {
		t.Fatalf("base clicks = %d, want 1: the empty host swallowed the press", w.baseClicks)
	}
	// A point the page paints, under the host layer, reaches the page too.
	tt.ClickAt(ui.Point{X: 400, Y: 300})
	if w.pageClicks != 1 {
		t.Fatalf("page clicks = %d, want 1: the empty host swallowed a page press", w.pageClicks)
	}
}

// TestFloatingPanelBlocksOnlyItsOwnRect: the panel is the hit area; the rest
// of the window still belongs to the page.
func TestFloatingPanelBlocksOnlyItsOwnRect(t *testing.T) {
	w, tt := newTestWindow(t)
	defer tt.Close()
	w.open(t, overlayhost.Request{
		ID:        "palette",
		Layer:     contract.LayerFloatingPanel,
		Placement: contract.Placement{Kind: contract.PlacementCentered},
		Size:      ui.Size{Width: 240, Height: 120},
		Dismiss:   contract.DismissPolicy{Outside: true, Escape: true},
		Focus:     contract.FocusFirst,
	})
	tt.Frame()

	panel := rectOf(t, tt, "Panel palette")
	if panel.W != 240 || panel.H != 120 {
		t.Fatalf("panel = %v, want 240x120", panel)
	}
	// Inside the panel, its own button takes the press; the page under it
	// does not.
	if err := tt.Click("Action palette"); err != nil {
		t.Fatal(err)
	}
	if w.panelClicks["palette"] != 1 {
		t.Fatalf("panel clicks = %d, want 1", w.panelClicks["palette"])
	}
	if w.pageClicks != 0 || w.baseClicks != 0 {
		t.Fatalf("a press inside the panel reached the page: page=%d base=%d", w.pageClicks, w.baseClicks)
	}
	// Inside the panel's empty rect, the panel itself blocks the page.
	tt.ClickAt(ui.Point{X: panel.X + 200, Y: panel.Y + 100})
	if w.panelClicks["palette"] != 2 {
		t.Fatalf("the panel's empty rect did not take the press: %d", w.panelClicks["palette"])
	}
	if w.pageClicks != 0 {
		t.Fatalf("the panel's empty rect let the press through: page=%d", w.pageClicks)
	}
	// Outside the panel, the page takes the press as if no overlay existed.
	tt.ClickAt(ui.Point{X: 600, Y: 400})
	if w.pageClicks != 1 || w.panelClicks["palette"] != 2 {
		t.Fatalf("outside press: page=%d panel=%d, want page 1, panel 2", w.pageClicks, w.panelClicks["palette"])
	}
}

// TestLayerOrderWinsOverOpenOrder: the host, not the feature, decides that a
// drag ghost paints and hits above a toast, whichever opened first.
func TestLayerOrderWinsOverOpenOrder(t *testing.T) {
	w, tt := newTestWindow(t)
	defer tt.Close()
	// Open the higher layer first, then the lower one over the same rect.
	w.open(t, overlayhost.Request{
		ID: "ghost", Layer: contract.LayerDrag,
		Placement: contract.Placement{Kind: contract.PlacementCentered},
		Size:      ui.Size{Width: 200, Height: 100},
	})
	tt.Frame()
	w.open(t, overlayhost.Request{
		ID: "toast", Layer: contract.LayerToast,
		Placement: contract.Placement{Kind: contract.PlacementCentered},
		Size:      ui.Size{Width: 200, Height: 100},
	})
	tt.Frame()

	entries := w.host.Entries()
	if len(entries) != 2 || entries[0].ID != "toast" || entries[1].ID != "ghost" {
		t.Fatalf("paint order = %+v, want toast below ghost", entries)
	}
	top, ok := w.host.Top()
	if !ok || top.ID != "ghost" {
		t.Fatalf("top = %+v, want ghost", top)
	}
	// Both panels cover the same centre; the drag layer must take it.
	tt.ClickAt(ui.Point{X: 400, Y: 300})
	if w.panelClicks["ghost"] != 1 || w.panelClicks["toast"] != 0 {
		t.Fatalf("overlap went to ghost=%d toast=%d, want ghost 1 toast 0", w.panelClicks["ghost"], w.panelClicks["toast"])
	}
}

// TestEscapeClosesOnlyTheTopEntry: one listener dismisses the top entry while
// its policy allows Escape; a lower entry stays until its turn.
func TestEscapeClosesOnlyTheTopEntry(t *testing.T) {
	w, tt := newTestWindow(t)
	defer tt.Close()
	w.open(t, overlayhost.Request{
		ID: "first", Layer: contract.LayerPopover,
		Placement: contract.Placement{Kind: contract.PlacementAtPoint, Offset: ui.Point{X: 100, Y: 100}},
		Size:      ui.Size{Width: 120, Height: 80},
		Dismiss:   contract.DismissPolicy{Escape: true},
	})
	w.open(t, overlayhost.Request{
		ID: "second", Layer: contract.LayerFloatingPanel,
		Placement: contract.Placement{Kind: contract.PlacementAtPoint, Offset: ui.Point{X: 300, Y: 100}},
		Size:      ui.Size{Width: 120, Height: 80},
		Dismiss:   contract.DismissPolicy{Escape: true},
	})
	tt.Frame()

	tt.Key(0, ui.KeyEscape)
	if w.host.Has("second") || !w.host.Has("first") {
		t.Fatalf("first Escape closed the wrong entry: %+v", w.host.Entries())
	}
	tt.Key(0, ui.KeyEscape)
	if w.host.Len() != 0 {
		t.Fatalf("second Escape left %d entries", w.host.Len())
	}
	// With nothing open the key goes on to the window, not to the host.
	tt.Key(0, ui.KeyEscape)
	if w.host.Len() != 0 {
		t.Fatal("Escape with an empty host changed the stack")
	}
}

// TestEscapePolicyCanKeepAnEntryOpen: the host owns the listener, the entry
// owns the policy.
func TestEscapePolicyCanKeepAnEntryOpen(t *testing.T) {
	w, tt := newTestWindow(t)
	defer tt.Close()
	w.open(t, overlayhost.Request{
		ID: "sticky", Layer: contract.LayerPopover,
		Placement: contract.Placement{Kind: contract.PlacementAtPoint, Offset: ui.Point{X: 100, Y: 100}},
		Size:      ui.Size{Width: 120, Height: 80},
		Dismiss:   contract.DismissPolicy{Escape: false},
	})
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	if !w.host.Has("sticky") {
		t.Fatal("Escape closed an entry whose DismissPolicy says it may not")
	}
}

// TestOutsidePressClosesTheTopEntryOnly: a press on the page dismisses the
// top permitted entry, and the press still reaches the page.
func TestOutsidePressClosesTheTopEntryOnly(t *testing.T) {
	w, tt := newTestWindow(t)
	defer tt.Close()
	w.open(t, overlayhost.Request{
		ID: "first", Layer: contract.LayerPopover,
		Placement: contract.Placement{Kind: contract.PlacementAtPoint, Offset: ui.Point{X: 100, Y: 100}},
		Size:      ui.Size{Width: 120, Height: 80},
		Dismiss:   contract.DismissPolicy{Outside: true},
	})
	w.open(t, overlayhost.Request{
		ID: "second", Layer: contract.LayerPopover,
		Placement: contract.Placement{Kind: contract.PlacementAtPoint, Offset: ui.Point{X: 300, Y: 100}},
		Size:      ui.Size{Width: 120, Height: 80},
		Dismiss:   contract.DismissPolicy{Outside: true},
	})
	tt.Frame()

	tt.ClickAt(ui.Point{X: 600, Y: 400})
	if w.host.Has("second") || !w.host.Has("first") {
		t.Fatalf("outside press closed the wrong entry: %+v", w.host.Entries())
	}
	if w.pageClicks != 1 {
		t.Fatalf("the outside press did not reach the page: %d", w.pageClicks)
	}
	tt.ClickAt(ui.Point{X: 650, Y: 420})
	if w.host.Len() != 0 {
		t.Fatalf("second outside press left %d entries", w.host.Len())
	}
}

// TestModalBackdropSwallowsPressesUnderIt: a modal entry's backdrop takes the
// press, so the page behind cannot be clicked, and an outside press never
// closes the modal.
func TestModalBackdropSwallowsPressesUnderIt(t *testing.T) {
	w, tt := newTestWindow(t)
	defer tt.Close()
	w.open(t, overlayhost.Request{
		ID: "dialog", Layer: contract.LayerModal, Modal: true,
		Placement: contract.Placement{Kind: contract.PlacementCentered},
		Size:      ui.Size{Width: 260, Height: 140},
		Dismiss:   contract.DismissPolicy{Escape: true, Outside: true},
	})
	tt.Frame()
	if !w.host.BlocksInput() {
		t.Fatal("a modal entry does not report BlocksInput")
	}

	// The base button is outside the dialog panel: the backdrop covers it.
	tt.ClickAt(ui.Point{X: 100, Y: 56})
	if w.baseClicks != 0 || w.pageClicks != 0 {
		t.Fatalf("the modal backdrop let a press through: base=%d page=%d", w.baseClicks, w.pageClicks)
	}
	if !w.host.Has("dialog") {
		t.Fatal("an outside press closed a modal, which the stack forbids")
	}
	// Escape closes it, and then the page is interactive again.
	tt.Key(0, ui.KeyEscape)
	if w.host.Has("dialog") {
		t.Fatal("Escape did not close the modal")
	}
	if err := tt.Click("Base"); err != nil {
		t.Fatal(err)
	}
	if w.baseClicks != 1 {
		t.Fatalf("after the modal closed, base clicks = %d, want 1", w.baseClicks)
	}
}

// TestFocusMovesIntoThePanelAndReturnsToTheAnchor: FocusFirst takes the
// keyboard and the host gives it back to the anchor on close.
func TestFocusMovesIntoThePanelAndReturnsToTheAnchor(t *testing.T) {
	w, tt := newTestWindow(t)
	defer tt.Close()
	if err := tt.Focus("Base"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("Base") {
		t.Fatal("the base button did not take the focus")
	}
	w.open(t, overlayhost.Request{
		ID: "menu", Layer: contract.LayerPopover,
		Placement: contract.Placement{
			Kind: contract.PlacementAnchored, Anchor: &w.base,
			Side: contract.SideBelow, Align: contract.AlignStart, Margin: 4,
		},
		Size:    ui.Size{Width: 120, Height: 80},
		Focus:   contract.FocusFirst,
		Dismiss: contract.DismissPolicy{Escape: true},
	})
	tt.Frame()
	if !tt.Focused("Panel menu") {
		t.Fatalf("the panel did not take the focus: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if w.host.Has("menu") {
		t.Fatal("Escape did not close the menu")
	}
	if !tt.Focused("Base") {
		t.Fatalf("the focus did not return to the anchor: %v", tt.Texts())
	}
}

// TestAnchoredPanelSitsBelowAndFlipsAbove: the host uses overlay.Place, so the
// panel is beside its anchor and turns around at the window's bottom edge.
func TestAnchoredPanelSitsBelowAndFlipsAbove(t *testing.T) {
	w, tt := newTestWindow(t)
	defer tt.Close()
	w.open(t, overlayhost.Request{
		ID: "below", Layer: contract.LayerPopover,
		Placement: contract.Placement{
			Kind: contract.PlacementAnchored, Anchor: &w.base,
			Side: contract.SideBelow, Align: contract.AlignStart, Margin: 4,
		},
		Size: ui.Size{Width: 100, Height: 50},
	})
	tt.Frame()
	panel := rectOf(t, tt, "Panel below")
	if panel.X != 40 || panel.Y != 40+32+4 || panel.W != 100 || panel.H != 50 {
		t.Fatalf("anchored panel = %v, want x=40 y=76 100x50", panel)
	}

	// An anchor at the bottom of the window has no room below; the panel
	// flips above it.
	w.open(t, overlayhost.Request{
		ID: "flip", Layer: contract.LayerPopover,
		Placement: contract.Placement{
			Kind: contract.PlacementAnchored, Anchor: &w.low,
			Side: contract.SideBelow, Align: contract.AlignStart, Margin: 4,
		},
		Size: ui.Size{Width: 100, Height: 50},
	})
	tt.Frame()
	flipped := rectOf(t, tt, "Panel flip")
	if flipped.Y+flipped.H > 560-4+0.5 {
		t.Fatalf("panel at %v did not flip above the bottom anchor", flipped)
	}
}

// TestAnchorLostClosesWhenThePolicyAllows: the host tracks the anchor each
// frame and closes an entry whose anchor left the window.
func TestAnchorLostClosesWhenThePolicyAllows(t *testing.T) {
	w, tt := newTestWindow(t)
	defer tt.Close()
	w.open(t, overlayhost.Request{
		ID: "menu", Layer: contract.LayerPopover,
		Placement: contract.Placement{
			Kind: contract.PlacementAnchored, Anchor: &w.base,
			Side: contract.SideBelow, Align: contract.AlignStart, Margin: 4,
		},
		Size:    ui.Size{Width: 100, Height: 50},
		Dismiss: contract.DismissPolicy{AnchorLost: true},
		OnClose: func() { w.closed = append(w.closed, "menu") },
	})
	tt.Frame()
	if !w.host.Has("menu") {
		t.Fatal("the menu was closed before its anchor went")
	}
	w.base.Remove()
	tt.Frame()
	tt.Frame()
	if w.host.Has("menu") {
		t.Fatal("the menu stayed open after its anchor was removed")
	}
	if len(w.closed) != 1 || w.closed[0] != "menu" {
		t.Fatalf("OnClose = %v, want one menu", w.closed)
	}
}

// TestDragImagePaintsAboveThePageWithoutClipping: a drag ghost entry is a
// window layer, so a clipped tab band cannot cut it, and it stays on top.
func TestDragImagePaintsAboveThePageWithoutClipping(t *testing.T) {
	w := &testWindow{host: overlayhost.New(), panelClicks: map[string]int{}}
	tt := ui.NewTester(func() {
		ui.Box().Label("Page").Style(
			s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
			s.Background(s.RGB(20, 40, 80)),
		).OnClick(func() { w.pageClicks++ })
		// A tab band: 40 high, clipping its content, as the strip's row is.
		ui.Box().Label("Band").Style(
			s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Height(40),
			s.Background(s.RGB(90, 90, 90)), s.Overflow(s.Clip),
		).Children(func() {
			// A box inside the band would be cut at 40: the control that
			// proves the host is not painting inside the band.
			ui.Box().Label("Band ghost").Style(
				s.Position(s.Absolute), s.Left(500), s.Top(20), s.Width(160), s.Height(64),
				s.Background(s.RGB(0, 200, 0)),
			)
		})
		w.host.Bind()
	}, windowW, windowH)
	defer tt.Close()
	tt.SetScale(1)
	tt.Frame()

	w.open(t, overlayhost.Request{
		ID: "drag", Layer: contract.LayerDrag,
		Placement: contract.Placement{Kind: contract.PlacementAtPoint, Offset: ui.Point{X: 200, Y: 20}},
		Size:      ui.Size{Width: 160, Height: 64},
		// A ghost is a picture of the hand, not a hit target.
		Panel: func(panel ui.Element) {
			panel.Label("Drag ghost")
			panel.Style(s.Background(s.RGB(200, 20, 20)))
			panel.IgnoreInput(true)
		},
	})
	tt.Frame()

	ghost := rectOf(t, tt, "Drag ghost")
	if ghost.H != 64 || ghost.Y != 20 {
		t.Fatalf("ghost = %v, want y=20 h=64 (the band must not clip it)", ghost)
	}
	// The band's own child is cut at y=40; the ghost is not.
	if got := tt.Image().RGBAAt(550, 50); got == colorOf(0, 200, 0) {
		t.Fatalf("the band clipped nothing: its child painted at y=50")
	}
	if got := tt.Image().RGBAAt(550, 30); got != colorOf(0, 200, 0) {
		t.Fatalf("the band's child does not paint inside the band: %v", got)
	}
	if got := tt.Image().RGBAAt(250, 50); got != colorOf(200, 20, 20) {
		t.Fatalf("the drag ghost does not paint below the band at (250,50): %v", got)
	}
	// And it takes no pointer: the page under it still receives the press.
	tt.ClickAt(ui.Point{X: 250, Y: 50})
	if w.pageClicks != 1 {
		t.Fatalf("the drag ghost swallowed the press: page=%d", w.pageClicks)
	}
}

// TestCloseCleansUpOnce: closing the window removes every entry, runs each
// callback once and leaves the host unbound.
func TestCloseCleansUpOnce(t *testing.T) {
	w, tt := newTestWindow(t)
	defer tt.Close()
	for _, id := range []string{"a", "b"} {
		w.open(t, overlayhost.Request{
			ID: id, Layer: contract.LayerFloatingPanel,
			Placement: contract.Placement{Kind: contract.PlacementCentered},
			Size:      ui.Size{Width: 120, Height: 80},
			OnClose:   func() { w.closed = append(w.closed, id) },
		})
	}
	tt.Frame()
	w.host.Close()
	w.host.Close()
	if w.host.Len() != 0 {
		t.Fatalf("after Close: %d entries", w.host.Len())
	}
	if w.host.Bound() {
		t.Fatal("a closed host still reports Bound")
	}
	if len(w.closed) != 2 {
		t.Fatalf("OnClose ran %v, want two entries once each", w.closed)
	}
	if _, ok := tt.Find("Panel a"); ok {
		t.Fatal("a panel survived Close")
	}
	if err := w.host.Open(overlayhost.Request{
		ID: "late", Layer: contract.LayerModal, Panel: func(ui.Element) {},
	}); err == nil {
		t.Fatal("Open on a closed host returned nil")
	}
}

func colorOf(r, g, b uint8) color.RGBA { return color.RGBA{R: r, G: g, B: b, A: 255} }

// TestPanelSizesToItsContent: a request that leaves the size zero gets the
// content's measured size, so a caller without an eye-tuned size still gets a
// placed panel rather than a zero box.
func TestPanelSizesToItsContent(t *testing.T) {
	w, tt := newTestWindow(t)
	defer tt.Close()
	w.open(t, overlayhost.Request{
		ID:        "auto",
		Layer:     contract.LayerPopover,
		Placement: contract.Placement{Kind: contract.PlacementCentered},
		Panel: func(panel ui.Element) {
			panel.Label("Panel auto")
			ui.Box().Style(s.Width(150), s.Height(40))
		},
	})
	tt.Frame()
	r := rectOf(t, tt, "Panel auto")
	if r.W != 150 || r.H != 40 {
		t.Fatalf("measured panel = %v, want 150x40", r)
	}
	if r.X != (windowW-150)/2 || r.Y != (windowH-40)/2 {
		t.Fatalf("measured panel at %v is not centred", r)
	}
}

// TestEmptyHostLeavesEscapeToTheWindow: the host registers Escape per entry,
// so an empty layer cannot swallow the key the window's own shortcut needs.
func TestEmptyHostLeavesEscapeToTheWindow(t *testing.T) {
	w := &testWindow{host: overlayhost.New(), panelClicks: map[string]int{}}
	windowEscapes := 0
	tt := ui.NewTester(func() {
		ui.Box().Label("Page").Style(
			s.Position(s.Absolute),
			s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
		)
		ui.Shortcut(0, ui.KeyEscape, func() { windowEscapes++ })
		w.host.Bind()
	}, windowW, windowH)
	defer tt.Close()
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	if windowEscapes != 1 {
		t.Fatalf("with an empty host the window saw Escape %d times, want 1", windowEscapes)
	}
	// With an entry open the host takes it first and the window does not see
	// it until the stack is empty.
	w.open(t, overlayhost.Request{
		ID: "card", Layer: contract.LayerPopover,
		Placement: contract.Placement{Kind: contract.PlacementAtPoint, Offset: ui.Point{X: 100, Y: 100}},
		Size:      ui.Size{Width: 120, Height: 80},
		Dismiss:   contract.DismissPolicy{Escape: true},
	})
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	if w.host.Len() != 0 || windowEscapes != 1 {
		t.Fatalf("host entries=%d window escapes=%d after the first Escape", w.host.Len(), windowEscapes)
	}
	tt.Key(0, ui.KeyEscape)
	if windowEscapes != 2 {
		t.Fatalf("after the host emptied, the window saw Escape %d times, want 2", windowEscapes)
	}
}

// TestClearBackdropTakesThePressAndClosesOnlyWhenAsked: a dialog may keep the
// old dialog's clear backdrop and cancel on it, without the stack's outside
// rule closing every modal.
func TestClearBackdropTakesThePressAndClosesOnlyWhenAsked(t *testing.T) {
	w, tt := newTestWindow(t)
	defer tt.Close()
	w.open(t, overlayhost.Request{
		ID: "clear", Layer: contract.LayerModal, Modal: true,
		Placement:       contract.Placement{Kind: contract.PlacementCentered},
		Size:            ui.Size{Width: 200, Height: 120},
		BackdropClear:   true,
		BackdropDismiss: true,
		Dismiss:         contract.DismissPolicy{Escape: true},
	})
	tt.Frame()
	tt.ClickAt(ui.Point{X: 20, Y: 20})
	if w.host.Has("clear") {
		t.Fatal("a clear backdrop that cancels did not close the dialog")
	}
	if w.pageClicks != 0 || w.baseClicks != 0 {
		t.Fatalf("the clear backdrop let the press through: page=%d base=%d", w.pageClicks, w.baseClicks)
	}

	w.open(t, overlayhost.Request{
		ID: "still", Layer: contract.LayerModal, Modal: true,
		Placement:       contract.Placement{Kind: contract.PlacementCentered},
		Size:            ui.Size{Width: 200, Height: 120},
		BackdropClear:   true,
		BackdropDismiss: false,
		Dismiss:         contract.DismissPolicy{Escape: true},
	})
	tt.Frame()
	tt.ClickAt(ui.Point{X: 20, Y: 20})
	if !w.host.Has("still") {
		t.Fatal("a clear backdrop without BackdropDismiss closed the modal")
	}
}

// TestCenteredEntryAsksForNoFrames: a dialog that follows the window is laid
// out by the size signal and closed by its own events, not a frame loop.
func TestCenteredEntryAsksForNoFrames(t *testing.T) {
	w, tt := newTestWindow(t)
	defer tt.Close()
	w.open(t, overlayhost.Request{
		ID: "dialog", Layer: contract.LayerModal, Modal: true,
		Placement: contract.Placement{Kind: contract.PlacementCentered},
		SizeOf: func(window ui.Size) ui.Size {
			return ui.Size{Width: window.Width - 120, Height: window.Height - 120}
		},
		Dismiss: contract.DismissPolicy{Escape: true},
	})
	tt.Frame()
	if w.host.Following() {
		t.Fatal("a centered dialog is asking for follow frames")
	}
	if got := rectOf(t, tt, "Panel dialog"); got.W != windowW-120 {
		t.Fatalf("dialog width = %v, want %v", got.W, windowW-120)
	}
	tt.Resize(500, 400)
	tt.Frame()
	// The resize re-placed the panel through the window's size signal.
	if got := rectOf(t, tt, "Panel dialog"); got.W != 500-120 {
		t.Fatalf("after the resize dialog width = %v, want %v", got.W, 500-120)
	}
	if w.host.Following() {
		t.Fatal("the resize started a follow loop on a centered dialog")
	}
}
