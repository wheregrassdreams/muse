package sidebarhost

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
	frame   contract.Frame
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
			hc.host.Render(Leading, hc.out, func(frame contract.Frame) {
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
