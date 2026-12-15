package sidebar

import (
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/shell/contract"
	"github.com/wheregrassdreams/tarn/internal/shell/layout"
)

const (
	testWindowW float32 = 1200
	testWindowH float32 = 700
)

// hostCase is one host under a tester, with the geometry and frame widths the
// last build read.
type hostCase struct {
	host    *Host
	tester  *ui.Tester
	out     layout.Output
	frame   contract.ComponentFrame
	reveals []float32
	changes []State
}

// newHostCase builds a host and a minimal window: one row with the host's
// leading sidebar. Fit runs in the view, as the workbench runs it.
func newHostCase(t *testing.T, cfg Config) *hostCase {
	t.Helper()
	hc := &hostCase{}
	hc.host = New(cfg)
	seen := hc.host.cfg.OnChange
	hc.host.cfg.OnChange = func(side Side, state State) {
		hc.changes = append(hc.changes, state)
		if seen != nil {
			seen(side, state)
		}
	}
	hc.tester = ui.NewTester(func() {
		hc.host.Fit(testWindowW)
		st := hc.host.State(Leading)
		hc.out = layout.Compute(layout.Input{
			WindowW: testWindowW, WindowH: testWindowH, BandMin: 44,
			PanelOpen: st.Open, PanelReveal: st.Reveal,
			LeadingSidebarWidth: st.Reveal,
			DividerHit:          hc.host.leading.lim.DividerHit,
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			hc.host.Render(Leading, hc.out, func(frame contract.ComponentFrame) {
				hc.frame = frame
				ui.Box().Key("sidebar-content").Label("sidebar-content").
					Style(s.Width(s.Fill), s.Height(s.Fill))
			})
		})
	}, testWindowW, testWindowH)
	return hc
}

func (hc *hostCase) body(t *testing.T) ui.Rect {
	t.Helper()
	body, ok := hc.tester.Find("侧栏正文")
	if !ok {
		t.Fatalf("the sidebar body is missing; reveals=%v", hc.reveals)
	}
	return body
}

// checkBodyMatchesReveal is the jitter fix as an assertion: every frame's body
// is exactly the animated width, and never wider than the column that clips
// it.
func (hc *hostCase) checkBodyMatchesReveal(t *testing.T) {
	t.Helper()
	reveal := hc.host.State(Leading).Reveal
	body := hc.body(t)
	if math.Abs(float64(body.W-reveal)) > 0.5 {
		t.Fatalf("body width %.2f != reveal %.2f (frame %+v)", body.W, reveal, body)
	}
	if body.W > reveal+0.5 {
		t.Fatalf("body is wider than its column: body=%.2f reveal=%.2f", body.W, reveal)
	}
	if column, ok := hc.tester.Find("侧栏列"); ok {
		if math.Abs(float64(column.W-reveal)) > 0.5 {
			t.Fatalf("column width %.2f != reveal %.2f", column.W, reveal)
		}
		if body.W > column.W+0.5 {
			t.Fatalf("body %.2f is wider than the column %.2f that clips it", body.W, column.W)
		}
	}
	if hc.frame.Width != nil {
		if got := hc.frame.Width.Get(); math.Abs(float64(got-reveal)) > 0.5 && math.Abs(float64(got-body.W)) > 0.5 {
			t.Fatalf("content width reader = %.2f, want the reveal %.2f", got, reveal)
		}
	}
}

func TestBodyRectEqualsRevealEveryFrame(t *testing.T) {
	hc := newHostCase(t, Config{
		Leading:  Limits{Min: 216, Max: 440, FoldAt: 120, OpenAt: 36, Default: 264},
		Trailing: Limits{Min: 240, Max: 640, FoldAt: 160, OpenAt: 48, Default: 340},
		Default:  Persisted{Open: false, Width: 264},
	})
	// Closed at first: the body is absent until there is a width to show.
	hc.tester.Frame()
	if got := hc.host.State(Leading).Reveal; got != 0 {
		t.Fatalf("closed reveal = %v, want 0", got)
	}
	hc.host.Toggle(Leading)
	for i := 0; i < 30; i++ {
		hc.tester.Frame()
		if _, ok := hc.tester.Find("侧栏正文"); !ok {
			// Before half a DIP there is no body: the reveal is the assertion.
			if hc.host.State(Leading).Reveal > 0.5 {
				t.Fatalf("body missing at reveal %v", hc.host.State(Leading).Reveal)
			}
			continue
		}
		hc.checkBodyMatchesReveal(t)
	}
	hc.tester.Advance(250 * time.Millisecond)
	hc.tester.Frame()
	hc.checkBodyMatchesReveal(t)
	if got := hc.host.State(Leading); !got.Open || math.Abs(float64(got.Reveal-264)) > 0.5 {
		t.Fatalf("opened state = %+v, want open at 264", got)
	}
}

func TestWidthReaderIsTheReveal(t *testing.T) {
	hc := newHostCase(t, Config{
		Leading: Limits{Min: 216, Max: 440, Default: 264},
		Default: Persisted{Open: true, Width: 264},
	})
	hc.tester.Frame()
	hc.host.SetOpen(Leading, false)
	for i := 0; i < 12; i++ {
		hc.tester.Frame()
		hc.tester.Advance(16 * time.Millisecond)
		reveal := hc.host.State(Leading).Reveal
		if got := hc.host.Width(Leading).Peek(); math.Abs(float64(got-reveal)) > 0.001 {
			t.Fatalf("width reader %.3f != reveal %.3f", got, reveal)
		}
	}
}

func TestDragIsOneForOneAndClamps(t *testing.T) {
	h := New(Config{
		Leading: Limits{Min: 216, Max: 300, FoldAt: 120, OpenAt: 36, Default: 260},
		Default: Persisted{Open: true, Width: 260},
	})
	var changes []State
	h.cfg.OnChange = func(_ Side, st State) { changes = append(changes, st) }
	h.BeginDrag(Leading, 500)
	x := float32(500)
	for i := 0; i < 4; i++ {
		before := h.State(Leading).Width
		x++
		h.DragTo(x)
		if got, want := h.State(Leading).Width, before+1; math.Abs(float64(got-want)) > 0.001 {
			t.Fatalf("drag +1 from %.1f = %.1f, want %.1f", before, got, want)
		}
		if len(changes) != 0 {
			t.Fatalf("drag move notified %d times, want none until the release", len(changes))
		}
	}
	h.DragTo(2000)
	if got := h.State(Leading).Width; got != 300 {
		t.Fatalf("over-drag width = %v, want max 300", got)
	}
	h.DragTo(-2000)
	if got := h.State(Leading); got.Open || got.Reveal != 0 {
		t.Fatalf("fold past min = %+v, want closed at 0", got)
	}
	h.EndDrag()
	if len(changes) != 1 {
		t.Fatalf("a drag notified %d times, want exactly once", len(changes))
	}
	if changes[0].Open {
		t.Fatalf("the folded gesture reported open: %+v", changes[0])
	}
}

func TestDragFoldAndReopenAtMin(t *testing.T) {
	h := New(Config{
		Leading: Limits{Min: 216, Max: 440, FoldAt: 120, OpenAt: 36, Default: 264},
		Default: Persisted{Open: true, Width: 264},
	})
	h.BeginDrag(Leading, 264)
	// 264 -> 121: still open, clamped width is Min.
	h.DragTo(121)
	if st := h.State(Leading); !st.Open || st.Width != 216 {
		t.Fatalf("at 121 = %+v, want open clamped at 216", st)
	}
	// 121 -> 119: folds.
	h.DragTo(119)
	if st := h.State(Leading); st.Open || st.Reveal != 0 {
		t.Fatalf("below FoldAt = %+v, want folded", st)
	}
	// Reverse to 35: still folded.
	h.DragTo(35)
	if st := h.State(Leading); st.Open {
		t.Fatalf("reverse above OpenAt reopened early: %+v", st)
	}
	// 35 -> 37: reopens at Min, not at the pointer's 37.
	h.DragTo(37)
	if st := h.State(Leading); !st.Open || st.Width != 216 {
		t.Fatalf("reopen at OpenAt = %+v, want open at Min 216", st)
	}
	// A further left move keeps it open; the reopen reset the drag width to
	// Min, so the fold threshold is not re-crossed by hysteresis.
	h.DragTo(36)
	if st := h.State(Leading); !st.Open {
		t.Fatalf("a one DIP reverse folded the reopened sidebar: %+v", st)
	}
	h.EndDrag()
}

func TestCancelDragRestoresTheSidebarAsItWas(t *testing.T) {
	h := New(Config{
		Leading: Limits{Min: 216, Max: 440, FoldAt: 120, OpenAt: 36, Default: 264},
		Default: Persisted{Open: true, Width: 264},
	})
	h.BeginDrag(Leading, 264)
	h.DragTo(40)
	if st := h.State(Leading); st.Open {
		t.Fatalf("drag did not fold: %+v", st)
	}
	h.CancelDrag()
	if st := h.State(Leading); !st.Open || st.Width != 264 {
		t.Fatalf("cancel left %+v, want the open 264 it started with", st)
	}
}

func TestDividerHitFocusRoleAndArrows(t *testing.T) {
	hc := newHostCase(t, Config{
		Leading: Limits{Min: 216, Max: 440, FoldAt: 120, OpenAt: 36, Default: 264, DividerHit: 8},
		Default: Persisted{Open: true, Width: 264},
	})
	hc.tester.Frame()
	edge, ok := hc.tester.Find("调整面板宽度")
	if !ok {
		t.Fatal("the divider is missing")
	}
	if edge.W < 12 {
		t.Fatalf("divider hit width = %v, want at least 12 DIP", edge.W)
	}
	if edge.Y < hc.out.BandHeight {
		t.Fatalf("divider top %v is inside the title band (band %v)", edge.Y, hc.out.BandHeight)
	}
	if _, ok := hc.tester.Find("侧栏把手"); !ok {
		t.Fatal("the divider has no grip")
	}
	if err := hc.tester.Focus("调整面板宽度"); err != nil {
		t.Fatalf("the divider cannot take focus: %v", err)
	}
	if !hc.tester.Focused("调整面板宽度") {
		t.Fatal("the divider did not keep focus")
	}
	if _, ok := hc.tester.AccessByRole(ui.RoleSplitter, "调整面板宽度"); !ok {
		t.Fatal("the divider is not a splitter in the accessibility tree")
	}
	start := hc.host.State(Leading).Width
	hc.tester.Key(0, ui.KeyRight)
	if got, want := hc.host.State(Leading).Width, start+10; got != want {
		t.Fatalf("right arrow width = %v, want %v", got, want)
	}
	hc.tester.Key(0, ui.KeyLeft)
	if got := hc.host.State(Leading).Width; got != start {
		t.Fatalf("left arrow width = %v, want %v", got, start)
	}
	if len(hc.changes) != 2 {
		t.Fatalf("two arrow steps reported %d changes, want 2", len(hc.changes))
	}
	edge, _ = hc.tester.Find("调整面板宽度")
	hc.tester.PressButton(edge.Center(), 0, 2)
	hc.tester.ReleaseButton(edge.Center(), 0)
	if got := hc.host.State(Leading).Width; got != 264 {
		t.Fatalf("double click width = %v, want the default 264", got)
	}
}

func TestDividerDoubleClickResetsAndOpens(t *testing.T) {
	hc := newHostCase(t, Config{
		Leading: Limits{Min: 216, Max: 440, FoldAt: 120, OpenAt: 36, Default: 264},
		Default: Persisted{Open: false, Width: 240},
	})
	hc.tester.Frame()
	edge, ok := hc.tester.Find("调整面板宽度")
	if !ok {
		t.Fatal("a closed sidebar has no divider; it must have one to pull")
	}
	hc.tester.PressButton(edge.Center(), 0, 2)
	hc.tester.ReleaseButton(edge.Center(), 0)
	hc.tester.Advance(250 * time.Millisecond)
	hc.tester.Frame()
	if st := hc.host.State(Leading); !st.Open || math.Abs(float64(st.Reveal-264)) > 0.5 {
		t.Fatalf("double click on a closed divider = %+v, want open at 264", st)
	}
}

func TestPersistenceRoundTripAndClamp(t *testing.T) {
	h := New(Config{
		Leading: Limits{Min: 216, Max: 440, Default: 268},
		Default: Persisted{Open: true, Width: 2000},
	})
	if got := h.State(Leading).Width; got != 440 {
		t.Fatalf("oversized persisted width = %v, want clamped to 440", got)
	}
	if got, want := h.Persist(), (Persisted{Open: true, Width: 440}); got != want {
		t.Fatalf("persist = %+v, want %+v", got, want)
	}
	h.Restore(Persisted{Open: false, Width: 3})
	p := h.Persist()
	if p.Open || p.Width != 216 {
		t.Fatalf("corrupt restore persisted %+v, want closed at the floor 216", p)
	}
	h.Restore(Persisted{Open: true, Width: 300})
	if got := h.State(Leading); !got.Open || got.Width != 300 {
		t.Fatalf("round trip = %+v, want open at 300", got)
	}
}

// TestClosingBeforeTheFirstFitStillPersistsAWidth: a window closed from the
// environment before it ever laid out must not persist Width 0, which the next
// boot would read as "never chosen" and open.
func TestClosingBeforeTheFirstFitStillPersistsAWidth(t *testing.T) {
	h := New(Config{Leading: Limits{Min: 216, Max: 440, Default: 268}})
	h.SetOpen(Leading, false)
	p := h.Persist()
	if p.Open || p.Width != 268 {
		t.Fatalf("persist = %+v, want closed at the 268 default", p)
	}
}

func TestTwoHostsResizeIndependently(t *testing.T) {
	newHost := func() *Host {
		return New(Config{
			Leading: Limits{Min: 216, Max: 440, FoldAt: 120, OpenAt: 36, Default: 264},
			Default: Persisted{Open: true, Width: 264},
		})
	}
	a, b := newHost(), newHost()
	a.BeginDrag(Leading, 300)
	a.DragTo(360)
	a.EndDrag()
	if got := a.State(Leading).Width; got != 324 {
		t.Fatalf("window A width = %v, want 324", got)
	}
	if got := b.State(Leading); !got.Open || got.Width != 264 {
		t.Fatalf("resizing A changed B: %+v", got)
	}
}

// TestRevealIsMonotoneAndNeverRebuildsTheView is the jitter fix's other half:
// the reveal only moves toward its target, and following it costs bindings,
// never a remake of the view (no root Dynamic, no per-frame invalidate).
func TestRevealIsMonotoneAndNeverRebuildsTheView(t *testing.T) {
	hc := newHostCase(t, Config{
		Leading: Limits{Min: 216, Max: 440, FoldAt: 120, OpenAt: 36, Default: 264},
		Default: Persisted{Open: false, Width: 264},
	})
	hc.tester.Frame()
	remakes := len(hc.tester.Remakes())
	hc.host.Toggle(Leading)
	last := float32(0)
	for i := 0; i < 25; i++ {
		hc.tester.Frame()
		reveal := hc.host.State(Leading).Reveal
		if reveal < last-0.001 {
			t.Fatalf("reveal went backwards: %.3f -> %.3f", last, reveal)
		}
		last = reveal
		if reveal > 0.5 {
			hc.checkBodyMatchesReveal(t)
		}
	}
	for _, r := range hc.tester.Remakes()[remakes:] {
		if r.Cause == ui.RemakeRead {
			t.Fatalf("the reveal remade the view at %s: %+v", r.At, r)
		}
	}
	if last < 263.5 {
		t.Fatalf("reveal settled at %.2f, want 264", last)
	}
}

func TestFitUsesOneFloorAndOneDefault(t *testing.T) {
	for _, tc := range []struct {
		window float32
		want   float32
	}{
		{500, 216}, {900, 216}, {1200, 264}, {1400, 268}, {3000, 268},
	} {
		h := New(Config{Leading: Limits{Min: 216, Max: 440, Default: 268}})
		h.Fit(tc.window)
		if got := h.State(Leading).Width; got != tc.want {
			t.Fatalf("window %v fit width = %v, want %v", tc.window, got, tc.want)
		}
	}
}

// TestOpenReaderFollowsTheHost: the toggle's binding reads the host's open
// flag before and after the first build, and a state change moves it.
func TestOpenReaderFollowsTheHost(t *testing.T) {
	h := New(Config{Default: Persisted{Open: true, Width: 248}})
	if !h.OpenReader(Leading).Get() {
		t.Fatal("the reader says closed before the first build")
	}
	reader := h.OpenReader(Leading)
	h.SetOpen(Leading, false)
	if reader.Get() {
		t.Fatal("the reader still says open after the fold")
	}
	// The first build makes the signal; later changes still reach it.
	hc := newHostCase(t, Config{Default: Persisted{Open: true, Width: 248}})
	hc.tester.Frame()
	built := hc.host.OpenReader(Leading)
	if !built.Get() {
		t.Fatal("the reader says closed on the first build")
	}
	hc.host.SetOpen(Leading, false)
	if built.Get() {
		t.Fatal("the built reader did not follow the fold")
	}
	hc.host.SetOpen(Leading, true)
	if !built.Get() {
		t.Fatal("the built reader did not follow the reopen")
	}
	if hc.host.OpenReader(Trailing).Get() {
		t.Fatal("the trailing sidebar starts closed")
	}
}

// TestSetRestWidthConfiguresTheOpenColumnQuietly: the shell states a derived
// width (the inspector's card plus its seams) and the host carries it without
// reporting a gesture, because no user gesture happened.
func TestSetRestWidthConfiguresTheOpenColumnQuietly(t *testing.T) {
	calls := 0
	h := New(Config{Default: Persisted{Open: true, Width: 248}, OnChange: func(Side, State) { calls++ }})
	h.SetRestWidth(Trailing, 354)
	if got := h.State(Trailing).Width; got != 354 {
		t.Fatalf("trailing width = %.1f, want the configured 354", got)
	}
	if calls != 0 {
		t.Fatalf("configuring a width reported %d gestures", calls)
	}
	h.SetRestWidth(Leading, 300)
	if got := h.State(Leading).Width; got != 300 {
		t.Fatalf("leading width = %.1f, want 300", got)
	}
	if calls != 0 {
		t.Fatalf("configuring the open width reported %d gestures", calls)
	}
}

// TestOneDividerDragMachineBothSides: only one divider can be under the
// pointer, so a second BeginDrag while one is held is ignored and every move
// goes to the held side. The trailing edge moves the other way, as the shared
// machine defines.
func TestOneDividerDragMachineBothSides(t *testing.T) {
	h := New(Config{
		Leading:  Limits{Min: 216, Max: 440, FoldAt: 120, OpenAt: 36, Default: 268},
		Trailing: Limits{Min: 240, Max: 640, FoldAt: 160, OpenAt: 48, Default: 354},
		Default:  Persisted{Open: true, Width: 248},
	})
	h.SetRestWidth(Trailing, 354)
	h.SetOpen(Trailing, true)
	h.BeginDrag(Leading, 248)
	h.BeginDrag(Trailing, 1000) // ignored: the leading divider owns the drag
	h.DragTo(238)
	if got := h.State(Leading).Width; got != 238 {
		t.Fatalf("leading width after the drag = %.1f, want 238", got)
	}
	if got := h.State(Trailing).Width; got != 354 {
		t.Fatalf("the ignored trailing press moved its width to %.1f", got)
	}
	h.EndDrag()
	if h.Dragging() {
		t.Fatal("the drag stayed held after release")
	}
	// The trailing edge grows toward the left: a leftward move widens it.
	h.BeginDrag(Trailing, 1000)
	h.DragTo(900)
	h.EndDrag()
	if got := h.State(Trailing).Width; got != 454 {
		t.Fatalf("trailing width after a 100 DIP left drag = %.1f, want 454", got)
	}
}

// TestTrailingGesturesDoNotRewriteTheLeadingPreference: Persist is the leading
// sidebar's opening preference; the inspector's open/close is a window state,
// not a second persisted pair.
func TestTrailingGesturesDoNotRewriteTheLeadingPreference(t *testing.T) {
	var sides []Side
	h := New(Config{
		Leading:  Limits{Default: 268},
		Trailing: Limits{Default: 354},
		Default:  Persisted{Open: true, Width: 248},
		OnChange: func(side Side, _ State) { sides = append(sides, side) },
	})
	h.SetRestWidth(Trailing, 354)
	h.Toggle(Trailing)
	h.SetWidth(Trailing, 400)
	if len(sides) != 2 || sides[0] != Trailing || sides[1] != Trailing {
		t.Fatalf("trailing gestures reported %v, want two trailing changes", sides)
	}
	if got := h.Persist(); got != (Persisted{Open: true, Width: 248}) {
		t.Fatalf("Persist = %+v, want the leading 248", got)
	}
}

// TestSurfacesAreTheHosts: the leading surface is host state, and reading it
// after a switch is the one answer the shell uses.
func TestSurfacesAreTheHosts(t *testing.T) {
	h := New(Config{Default: Persisted{Open: true, Width: 248}})
	if got := h.Surface(Leading); got != nil {
		t.Fatalf("the host started with surface %v", got)
	}
	h.SetSurface(Leading, "outline")
	if got := h.Surface(Leading); got != "outline" {
		t.Fatalf("Surface = %v, want outline", got)
	}
	if got := h.Surface(Trailing); got != nil {
		t.Fatalf("the trailing sidebar borrowed the leading surface: %v", got)
	}
}

// TestTheTrailingDividerStaysInsideItsEdge: the right divider's strip is
// painted on the sidebar's own side of the seam, below the title band, exactly
// as the leading one is. It never starts outside the column that owns it.
func TestTheTrailingDividerStaysInsideItsEdge(t *testing.T) {
	h := New(Config{Trailing: Limits{Min: 240, Max: 640, Default: 354}})
	h.SetRestWidth(Trailing, 354)
	h.SetOpen(Trailing, true)
	out := layout.Compute(layout.Input{
		WindowW: testWindowW, WindowH: testWindowH, BandMin: 44,
		TrailingSidebarWidth: 354,
	})
	tester := ui.NewTester(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			h.Render(Trailing, out, func(contract.ComponentFrame) {
				ui.Box().Key("inspector-body").Label("inspector-body").
					Style(s.Width(s.Fill), s.Height(s.Fill))
			})
		})
	}, testWindowW, testWindowH)
	tester.Frame()
	divider, ok := tester.Find("调整面板宽度")
	if !ok {
		t.Fatal("the trailing divider is missing")
	}
	if divider.W < 12 {
		t.Fatalf("trailing divider width = %.1f, want at least 12", divider.W)
	}
	if divider.X < out.TrailingSidebar.X-0.5 {
		t.Fatalf("trailing divider starts at %.1f, outside its column %.1f", divider.X, out.TrailingSidebar.X)
	}
	if divider.X+divider.W > out.TrailingSidebar.X+out.TrailingSidebar.W+0.5 {
		t.Fatalf("trailing divider ends at %.1f, past its column's %.1f",
			divider.X+divider.W, out.TrailingSidebar.X+out.TrailingSidebar.W)
	}
	if divider.Y < 44 {
		t.Fatalf("trailing divider top %.1f is inside the title band", divider.Y)
	}
}

// TestDividerPointerDragFoldsOnRealPointerEvents drives the divider through
// window pointer events, as a user does: the pointer leaves the 12 DIP strip
// while the press is held, crosses FoldAt, and keeps moving narrower through
// the hysteresis band before release. It must stay folded, not reopen just
// because the tracked width is still above OpenAt.
func TestDividerPointerDragFoldsOnRealPointerEvents(t *testing.T) {
	hc := newHostCase(t, Config{
		Leading: Limits{Min: 216, Max: 440, FoldAt: 120, OpenAt: 36, Default: 264},
		Default: Persisted{Open: true, Width: 264},
	})
	hc.tester.Frame()
	edge, ok := hc.tester.Find("调整面板宽度")
	if !ok {
		t.Fatal("the divider is missing")
	}
	start := ui.Point{X: edge.X + edge.W - 1, Y: edge.Y + edge.H/2}
	hc.tester.PressButton(start, 0, 1)
	if !hc.host.Dragging() {
		t.Fatal("pressing the divider did not begin a drag")
	}
	for _, x := range []float32{230, 180, 140, 100, 80, 40} {
		hc.tester.MoveTo(ui.Point{X: x, Y: start.Y})
		if got := hc.host.State(Leading); x == 230 && math.Abs(float64(got.Width-231)) > 1 {
			t.Fatalf("drag did not follow one-for-one: width %.1f at x=230, want about 231", got.Width)
		}
		if got := hc.host.State(Leading); x <= 100 && got.Open {
			t.Fatalf("pointer drag at x=%v folded then reopened: %+v", x, got)
		}
	}
	hc.tester.ReleaseButton(ui.Point{X: 40, Y: start.Y}, 0)
	if hc.host.Dragging() {
		t.Fatal("release left the drag held")
	}
	hc.tester.Advance(250 * time.Millisecond)
	hc.tester.Frame()
	st := hc.host.State(Leading)
	if st.Open || st.Reveal != 0 || st.Width != 216 {
		t.Fatalf("folded state after drag = %+v, want closed at Min 216", st)
	}
	if len(hc.changes) != 1 || hc.changes[0].Open || hc.changes[0].Width != 216 {
		t.Fatalf("release changes = %+v, want one closed 216 change", hc.changes)
	}
}

// TestDividerPointerDragReopensAtOpenAt starts from a folded sidebar and
// drags its divider wider through window pointer events: it stays folded
// below OpenAt and opens at Min once the widening drag reaches it.
func TestDividerPointerDragReopensAtOpenAt(t *testing.T) {
	hc := newHostCase(t, Config{
		Leading: Limits{Min: 216, Max: 440, FoldAt: 120, OpenAt: 36, Default: 264},
		Default: Persisted{Open: false, Width: 264},
	})
	hc.tester.Frame()
	edge, ok := hc.tester.Find("调整面板宽度")
	if !ok {
		t.Fatal("a folded sidebar has no divider")
	}
	start := edge.Center()
	hc.tester.PressButton(start, 0, 1)
	hc.tester.MoveTo(ui.Point{X: start.X + 14, Y: start.Y})
	if got := hc.host.State(Leading); got.Open {
		t.Fatalf("reopened below OpenAt: %+v", got)
	}
	hc.tester.MoveTo(ui.Point{X: start.X + 35, Y: start.Y})
	if got := hc.host.State(Leading); got.Open {
		t.Fatalf("reopened just below OpenAt: %+v", got)
	}
	hc.tester.MoveTo(ui.Point{X: start.X + 38, Y: start.Y})
	if got := hc.host.State(Leading); !got.Open || got.Width != 216 {
		t.Fatalf("reopen at OpenAt = %+v, want open at Min 216", got)
	}
	hc.tester.ReleaseButton(ui.Point{X: start.X + 38, Y: start.Y}, 0)
	if len(hc.changes) != 1 || !hc.changes[0].Open || hc.changes[0].Width != 216 {
		t.Fatalf("reopen changes = %+v, want one open 216 change", hc.changes)
	}
}

// TestDividerPointerCancelRestoresGesture sends PointerCancel through the
// toolkit and checks the sidebar returns to the width and open state the drag
// began from, with no persisted change.
func TestDividerPointerCancelRestoresGesture(t *testing.T) {
	hc := newHostCase(t, Config{
		Leading: Limits{Min: 216, Max: 440, FoldAt: 120, OpenAt: 36, Default: 264},
		Default: Persisted{Open: true, Width: 264},
	})
	hc.tester.Frame()
	edge, _ := hc.tester.Find("调整面板宽度")
	start := ui.Point{X: edge.X + edge.W - 1, Y: edge.Y + edge.H/2}
	hc.tester.PressButton(start, 0, 1)
	hc.tester.MoveTo(ui.Point{X: 180, Y: start.Y})
	hc.tester.MoveTo(ui.Point{X: 80, Y: start.Y})
	if hc.host.State(Leading).Open {
		t.Fatal("drag did not fold before cancel")
	}
	hc.tester.CancelPress()
	if hc.host.Dragging() {
		t.Fatal("cancel left the drag held")
	}
	if got := hc.host.State(Leading); !got.Open || got.Width != 264 {
		t.Fatalf("cancelled drag left %+v, want open 264", got)
	}
	if len(hc.changes) != 0 {
		t.Fatalf("cancelled drag reported changes: %+v", hc.changes)
	}
	hc.tester.Advance(250 * time.Millisecond)
	hc.tester.Frame()
	if got := hc.host.State(Leading); !got.Open || math.Abs(float64(got.Reveal-264)) > 0.5 {
		t.Fatalf("cancelled drag settled at %+v, want open 264", got)
	}
}

// TestTrailingDividerPointerDragFoldsAndReopens covers the shared drag machine
// from the right-hand sidebar: dragging right narrows and folds, continuing
// right through the hysteresis band stays folded, and dragging left past
// OpenAt reopens at Min.
func TestTrailingDividerPointerDragFoldsAndReopens(t *testing.T) {
	host := New(Config{
		Leading:  Limits{Min: 216, Max: 440, FoldAt: 120, OpenAt: 36, Default: 268},
		Trailing: Limits{Min: 240, Max: 640, FoldAt: 160, OpenAt: 48, Default: 340},
		Default:  Persisted{Open: false, Width: 268},
	})
	var changes []State
	host.SetRestWidth(Trailing, 340)
	host.SetOpen(Trailing, true)
	host.cfg.OnChange = func(_ Side, st State) { changes = append(changes, st) }
	const windowW, windowH = testWindowW, testWindowH
	var out layout.Output
	tester := ui.NewTester(func() {
		st := host.State(Trailing)
		out = layout.Compute(layout.Input{
			WindowW: windowW, WindowH: windowH, BandMin: 44,
			TrailingSidebarWidth: st.Reveal,
			DividerHit:           host.Limits(Trailing).DividerHit,
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			host.Render(Trailing, out, func(contract.ComponentFrame) {
				ui.Box().Key("inspector-body").Label("inspector-body").
					Style(s.Width(s.Fill), s.Height(s.Fill))
			})
		})
	}, windowW, windowH)
	tester.Frame()
	edge, ok := tester.Find("调整面板宽度")
	if !ok {
		t.Fatal("trailing divider is missing")
	}
	start := edge.Center()
	tester.PressButton(start, 0, 1)
	for _, x := range []float32{900, 950, 1020, 1070, 1100} {
		tester.MoveTo(ui.Point{X: x, Y: start.Y})
		if x >= 1070 {
			if got := host.State(Trailing); got.Open {
				t.Fatalf("trailing drag at x=%v folded then reopened: %+v", x, got)
			}
		}
	}
	tester.ReleaseButton(ui.Point{X: 1100, Y: start.Y}, 0)
	if st := host.State(Trailing); st.Open || st.Width != 240 {
		t.Fatalf("trailing folded state = %+v, want closed at Min 240", st)
	}
	if len(changes) != 1 || changes[0].Open || changes[0].Width != 240 {
		t.Fatalf("trailing release changes = %+v, want one closed 240 change", changes)
	}
	// Folded, pull the trailing divider left past OpenAt: reopen at Min.
	edge, _ = tester.Find("调整面板宽度")
	start = edge.Center()
	tester.PressButton(start, 0, 1)
	for _, x := range []float32{start.X - 10, start.X - 34} {
		tester.MoveTo(ui.Point{X: x, Y: start.Y})
		if host.State(Trailing).Open {
			t.Fatalf("trailing reopened below OpenAt at x=%v", x)
		}
	}
	tester.MoveTo(ui.Point{X: start.X - 60, Y: start.Y})
	if st := host.State(Trailing); !st.Open || st.Width != 240 {
		t.Fatalf("trailing reopen = %+v, want open at Min 240", st)
	}
	tester.ReleaseButton(ui.Point{X: start.X - 60, Y: start.Y}, 0)
	if len(changes) != 2 || !changes[1].Open || changes[1].Width != 240 {
		t.Fatalf("trailing reopen changes = %+v, want open 240", changes)
	}
}

// TestDividerGripIsCenteredInTheWindow pins the capsule's vertical center to
// the window's midpoint for both sidebars, at the default and a taller
// window, while the hit strip stays below the title band.
func TestDividerGripIsCenteredInTheWindow(t *testing.T) {
	for _, side := range []Side{Leading, Trailing} {
		for _, windowH := range []float32{testWindowH, 900} {
			name := side.String() + "-" + string(rune('0'+int(windowH/100)))
			t.Run(name, func(t *testing.T) {
				host := New(Config{
					Leading:  Limits{Min: 216, Max: 440, FoldAt: 120, OpenAt: 36, Default: 264},
					Trailing: Limits{Min: 240, Max: 640, FoldAt: 160, OpenAt: 48, Default: 354},
					Default:  Persisted{Open: false, Width: 264},
				})
				if side == Trailing {
					host.SetRestWidth(Trailing, 354)
					host.SetOpen(Trailing, true)
				} else {
					host.SetOpen(Leading, true)
				}
				var out layout.Output
				tester := ui.NewTester(func() {
					st := host.State(side)
					in := layout.Input{
						WindowW: testWindowW, WindowH: windowH, BandMin: 44,
						PanelOpen:  side == Leading && st.Open,
						DividerHit: host.Limits(side).DividerHit,
					}
					if side == Leading {
						in.PanelReveal = st.Reveal
						in.LeadingSidebarWidth = st.Reveal
					} else {
						in.TrailingSidebarWidth = st.Reveal
					}
					out = layout.Compute(in)
					ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
						host.Render(side, out, func(contract.ComponentFrame) {
							ui.Box().Key("sidebar-content").Label("sidebar-content").
								Style(s.Width(s.Fill), s.Height(s.Fill))
						})
					})
				}, testWindowW, windowH)
				tester.Frame()
				divider, ok := tester.Find("调整面板宽度")
				if !ok {
					t.Fatal("divider is missing")
				}
				if divider.Y < out.BandHeight {
					t.Fatalf("divider top %.1f is inside the title band %.1f", divider.Y, out.BandHeight)
				}
				grip, ok := tester.Find("侧栏把手")
				if !ok {
					t.Fatal("grip is missing")
				}
				center := grip.Y + grip.H/2
				if want := windowH / 2; math.Abs(float64(center-want)) > 0.75 {
					t.Fatalf("grip center y = %.2f, want window center %.2f (grip=%+v)", center, want, grip)
				}
			})
		}
	}
}
