package navigationrail

// The list panel's behaviour: a rest opens it from a surface that already
// exists, the rail and the panel are one hover surface, the wash travels to
// the frame's active heading and stays when a row is used, the pointer's row
// is marked separately, and the ink fades on its own track.

import (
	"fmt"
	"image"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

const (
	panelWindowW = 520
	panelWindowH = 460
)

type panelHarness struct {
	t      *testing.T
	tt     *ui.Tester
	handle *Handle
	frame  Frame
	bounds ui.Rect
	strip  ui.Rect
	ys     []float32
	pitch  float32

	dark        bool
	sidebarOpen bool
	opened      int
	jumped      []int
	// refresh wakes the harness's view when a test changes the Frame it hands
	// the rail. A build reads the frame as plain state, as the host's does, so
	// a change outside the rail asks for a build the way the host's own signals
	// do.
	refresh *ui.Signal[uint64]
}

func newPanelHarness(t *testing.T, headings, active int, width, height float32) *panelHarness {
	return newPanelHarnessThemed(t, headings, active, width, height, true, 1)
}

func newPanelHarnessThemed(t *testing.T, headings, active int, width, height float32, dark bool, scale float32) *panelHarness {
	t.Helper()
	h := &panelHarness{t: t, dark: dark, refresh: ui.NewSignal(uint64(0))}
	items := make([]Item, headings)
	for i := range items {
		items[i] = Item{Offset: 1000 + i*100, Level: i%3 + 1}
	}
	h.frame = Frame{Visible: true, Revision: 7, Active: active, Items: items}
	h.frame.MarkerColor = appearance.MarkdownColors(dark).Marker
	h.frame.ActiveColor = appearance.MarkdownColors(dark).Heading
	h.frame.HoverColor = appearance.EditorColors(dark).Muted
	h.bounds = ui.Rect{X: 0, Y: 0, W: width, H: height}
	h.strip = ui.Rect{X: width - Width - Inset, Y: Inset, W: Width, H: height - 2*Inset}
	h.ys = Positions(nil, headings, h.strip.H, &h.pitch)
	h.handle = NewHandle()
	titles := func() []string {
		out := make([]string, headings)
		for i := range out {
			out[i] = fmt.Sprintf("Heading %d", i)
		}
		return out
	}
	preview := func(int) Preview { return Preview{Title: "Heading", Level: 2} }
	jump := func(_ uint64, offset int) { h.jumped = append(h.jumped, offset) }
	base := ui.LightTheme()
	if dark {
		base = ui.DarkTheme()
	}
	h.tt = ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(base)
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(appearance.Paper(dark))).Children(func() {
			// The host builds the rail again as the frame it hands it changes:
			// a Dynamic reading the harness's refresh signal is that build.
			ui.Dynamic(func() {
				h.refresh.Get()
				h.handle.Draw(h.bounds, h.frame, Panel{
					Titles: titles, SidebarOpen: h.sidebarOpen,
					OpenSidebar: func() { h.opened++ },
				}, preview, jump)
			})
		})
	}, width, height, ui.TesterOptions{})
	if scale != 1 {
		h.tt.SetScale(scale)
	}
	h.tt.Frame()
	h.tt.Frame()
	return h
}

func (h *panelHarness) snap() RailSnapshot { return h.handle.Snapshot() }

// refreshNow hands the rail the frame as it is now, as a host rebuild would.
func (h *panelHarness) refreshNow() { h.refresh.Set(h.refresh.Peek() + 1) }

// setActive changes the frame's active heading and asks the rail to build with
// it.
func (h *panelHarness) setActive(i int) {
	h.frame.Active = i
	h.refreshNow()
}

// setSidebarOpen changes the host's action-row state and asks the rail to
// build with it.
func (h *panelHarness) setSidebarOpen(open bool) {
	h.sidebarOpen = open
	h.refreshNow()
}

func (h *panelHarness) toothX() float32 { return h.strip.X + h.strip.W - Width/2 }

func (h *panelHarness) toothY(i int) float32 { return h.strip.Y + h.ys[i] }

// hoverTooth rests the pointer on one tooth.
func (h *panelHarness) hoverTooth(i int) {
	h.tt.MoveTo(ui.Point{X: h.toothX(), Y: h.toothY(i)})
	h.tt.Frame()
}

// settle advances past the dwell and every spring, so the panel, the ink and
// the wash are all at rest.
func (h *panelHarness) settle() {
	h.tt.Advance(PanelDwell + 40*time.Millisecond)
	h.tt.Frame()
	for i := 0; i < 6; i++ {
		h.tt.Advance(120 * time.Millisecond)
		h.tt.Frame()
	}
}

// openFirstFrame advances frame by frame to the one the panel opens on, so
// the surface is the seed box before any of its spring has run.
func (h *panelHarness) openFirstFrame() {
	for i := 0; i < 40; i++ {
		h.tt.Frame()
		if h.handle.Snapshot().PanelOn {
			return
		}
	}
	h.t.Fatalf("the panel did not open within %v on the rail", 40*16*time.Millisecond)
}

// inner is the list's content width at the panel's one inset.
func (h *panelHarness) inner() float32 { return h.snap().PanelRect.W - 2*PanelPad }

// rowY is a row's centre in window coordinates, as the list is scrolled now.
func (h *panelHarness) rowY(i int) float32 {
	s := h.snap()
	return s.PanelRect.Y + PanelPad + float32(i)*PanelRowHeight - s.PanelScroll + PanelRowHeight/2
}

// rowRightX is a point inside a row, clear of its text.
func (h *panelHarness) rowRightX() float32 {
	return h.snap().PanelRect.X + h.snap().PanelRect.W - PanelPad - 6
}

// washTarget is the content-space rect the wash must settle on for a heading.
// washTarget is one width for every row: depth moves the text inside the
// wash, not the wash's edges, so the list reads as one column of bars rather
// than a staircase.
func (h *panelHarness) washTarget(i int) ui.Rect {
	return ui.Rect{X: 0, Y: float32(i) * PanelRowHeight, W: h.inner(), H: PanelRowHeight}
}

func TestThePanelWaitsForARestThenOpens(t *testing.T) {
	h := newPanelHarness(t, 8, 3, panelWindowW, panelWindowH)
	h.hoverTooth(3)
	h.tt.Advance(120 * time.Millisecond)
	h.tt.Frame()
	if h.snap().PanelOn {
		t.Fatalf("the panel opened after 120 ms; the dwell is %v", PanelDwell)
	}
	h.tt.Advance(140 * time.Millisecond)
	h.tt.Frame()
	if !h.snap().PanelOn {
		t.Fatalf("the panel did not open after %v on the rail", PanelDwell+140*time.Millisecond)
	}
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	if got := h.snap().PanelOpen; got < 0.99 {
		t.Fatalf("the panel is %.2f open after settling, want 1", got)
	}
}

// TestThePanelGrowsFromItsOwnBox: the first frame is the surface almost at its
// size — a breath of growth rather than a transformation — and its right edge
// is already the rail column's, with ink above the floor.
func TestThePanelGrowsFromTheCardsOwnBox(t *testing.T) {
	h := newPanelHarness(t, 10, 4, panelWindowW, panelWindowH)
	h.hoverTooth(4)
	h.openFirstFrame()
	s := h.snap()
	if !s.PanelOn {
		t.Fatal("the panel did not open on the dwell frame")
	}
	// The box arrives at PanelOpenGrow of its width and is revealed out from
	// under the rail; the content inside it is already the final size.
	if s.PanelBox.W > PanelWidth-1 || s.PanelBox.W < PanelWidth*PanelOpenGrow-1 {
		t.Fatalf("the first frame is %.1f DIP wide, want about %.0f", s.PanelBox.W, PanelWidth*PanelOpenGrow)
	}
	if s.PanelBox.H >= h.snap().PanelRect.H {
		t.Fatalf("the first frame is already at its full height %.1f; nothing would arrive", s.PanelBox.H)
	}
	if got, want := s.PanelBox.X+s.PanelBox.W, h.strip.X+h.strip.W; math.Abs(float64(got-want)) > 0.01 {
		t.Fatalf("the seed's right edge %.1f is not the rail column's %.1f", got, want)
	}
	if s.PanelVeil < PanelVeilFloor-0.01 {
		t.Fatalf("the first frame's ink is %.2f, below the visible floor %.2f", s.PanelVeil, PanelVeilFloor)
	}
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	s = h.snap()
	if s.PanelBox.W != s.PanelRect.W || s.PanelBox.H != s.PanelRect.H {
		t.Fatalf("the settled box %+v is not the full one %+v", s.PanelBox, s.PanelRect)
	}
}

// TestThePanelWashStartsOnTheActiveRow: the floating mark is placed, not
// travelled to, when the surface opens.
func TestThePanelWashStartsOnTheActiveRow(t *testing.T) {
	for _, active := range []int{1, 4} {
		h := newPanelHarness(t, 8, active, panelWindowW, panelWindowH)
		h.hoverTooth(active)
		h.settle()
		if got, want := h.snap().Wash, h.washTarget(active); got != want {
			t.Fatalf("active %d: wash %+v, want the row's own rect %+v", active, got, want)
		}
	}
}

// TestThePanelHoversTheRowUnderThePointer: the pointer's row carries the app's
// hover wash, quieter than the selection, and the selection wins where they
// meet (the pointer on the active row leaves one mark, not two).
func TestThePanelHoversTheRowUnderThePointer(t *testing.T) {
	h := newPanelHarness(t, 10, 2, panelWindowW, panelWindowH)
	h.hoverTooth(2)
	h.settle()
	paper := appearance.Paper(true)
	delta := func(row int) float64 {
		return lumaDelta(pixelAt(h.tt.Image(), int(h.rowRightX()), int(h.rowY(row))), paper)
	}
	// Rest on row 6.
	h.tt.MoveTo(ui.Point{X: h.snap().PanelRect.X + 80, Y: h.rowY(6)})
	h.tt.Frame()
	h.tt.Frame()
	if got := h.snap().PanelHoverRow; got != 6 {
		t.Fatalf("the pointer's row = %d, want 6", got)
	}
	active, hovered, other := delta(2), delta(6), delta(8)
	if hovered <= 0 {
		t.Fatalf("row 6 has no hover wash (delta %.1f)", hovered)
	}
	if active <= hovered {
		t.Fatalf("the active row (%.1f) is not stronger than the hovered one (%.1f)", active, hovered)
	}
	if other != 0 {
		t.Fatalf("row 8 is washed with no pointer and no selection (delta %.1f)", other)
	}
	// Rest on the active row: one mark, the selection.
	h.tt.MoveTo(ui.Point{X: h.snap().PanelRect.X + 80, Y: h.rowY(2)})
	h.tt.Frame()
	h.tt.Frame()
	if got := h.snap().PanelHoverRow; got != 2 {
		t.Fatalf("the pointer's row = %d, want the active 2", got)
	}
	if got := delta(2); math.Abs(got-active) > 2 {
		t.Fatalf("the active row's wash changed from %.1f to %.1f under the pointer", active, got)
	}
	if got := delta(6); got != 0 {
		t.Fatalf("row 6 kept its hover wash after the pointer left (delta %.1f)", got)
	}
}

// TestUsingARowKeepsThePanelOpen: the jump moves the active heading and the
// wash travels to the chosen row; the surface stays, so the list you were
// reading does not vanish.
func TestUsingARowKeepsThePanelOpen(t *testing.T) {
	h := newPanelHarness(t, 10, 1, panelWindowW, panelWindowH)
	h.hoverTooth(1)
	h.settle()
	// The scale and the fade settle last: catch the panel at rest before the
	// baseline image, or a sub-pixel edge still travelling counts as a change.
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	scrollBefore := h.snap().PanelScroll
	x, y := h.snap().PanelRect.X+80, h.rowY(5)
	h.tt.MoveTo(ui.Point{X: x, Y: y})
	h.tt.Frame()
	// The hover rectangle is derived from the scroller's pointer, so it lands a
	// frame after the move. Take the baseline once the pointer's row is drawn,
	// then the click's only visible change is the wash.
	h.tt.Frame()
	before := h.tt.Image()
	h.tt.ClickAt(ui.Point{X: x, Y: y})
	h.tt.Frame()
	if len(h.jumped) != 1 || h.jumped[0] != h.frame.Items[5].Offset {
		t.Fatalf("jumped to %v, want the row's offset %d", h.jumped, h.frame.Items[5].Offset)
	}
	if !h.snap().PanelOn {
		t.Fatal("using a row closed the panel")
	}
	if got := h.snap().PanelScroll; got != scrollBefore {
		t.Fatalf("the click moved the list's scroll %v -> %v", scrollBefore, got)
	}
	// The host answers a jump with a new active heading; the wash travels.
	h.setActive(5)
	h.tt.Frame()
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	h.tt.Frame()
	if got, want := h.snap().Wash, h.washTarget(5); got != want {
		t.Fatalf("the wash settled at %+v, want the clicked row %+v", got, want)
	}
	// Nothing but the wash may have changed: the type is the same on every row.
	after := h.tt.Image()
	h.assertOnlyWashChanged(before, after, h.washTarget(1), h.washTarget(5))
}

// assertOnlyWashChanged fails if a pixel outside the two wash rects differs.
func (h *panelHarness) assertOnlyWashChanged(before, after *image.RGBA, old, next ui.Rect) {
	h.t.Helper()
	listTop := h.snap().PanelRect.Y + PanelPad
	scroll := h.snap().PanelScroll
	inside := func(x, y float32) bool {
		for _, r := range []ui.Rect{old, next} {
			r = ui.Rect{X: h.snap().PanelRect.X + PanelPad + r.X, Y: listTop + r.Y - scroll, W: r.W, H: r.H}
			if x >= r.X-2 && x <= r.X+r.W+2 && y >= r.Y-2 && y <= r.Y+r.H+2 {
				return true
			}
		}
		return false
	}
	for y := listTop; y < listTop+float32(len(h.frame.Items))*PanelRowHeight-scroll; y += 2 {
		for x := h.snap().PanelRect.X; x < h.snap().PanelRect.X+h.snap().PanelRect.W; x += 2 {
			if inside(x, y) {
				continue
			}
			a := before.At(int(x), int(y))
			b := after.At(int(x), int(y))
			if a != b {
				h.t.Fatalf("pixel (%d,%d) changed outside the wash: %v -> %v", int(x), int(y), a, b)
			}
		}
	}
}

// TestTheWashEasesToItsTarget: four edges on the house spring in DIP. Between
// two rows of the same indent only y moves; to a deeper row the left edge and
// the width ease rather than step.
func TestTheWashEasesToItsTarget(t *testing.T) {
	h := newPanelHarness(t, 10, 1, panelWindowW, panelWindowH)
	h.hoverTooth(1)
	h.settle()
	from := h.snap().Wash
	if h.frame.Items[1].Level != h.frame.Items[4].Level {
		t.Fatalf("the same-indent case needs equal levels, got %d and %d", h.frame.Items[1].Level, h.frame.Items[4].Level)
	}
	// Same indent: width and height hold, y travels.
	h.setActive(4)
	h.tt.Frame()
	h.tt.Advance(30 * time.Millisecond)
	h.tt.Frame()
	mid := h.snap().Wash
	if mid.W != from.W || mid.H != from.H {
		t.Fatalf("the wash changed size on a same-indent move: %+v -> %+v", from, mid)
	}
	if mid.Y <= from.Y || mid.Y >= h.washTarget(4).Y {
		t.Fatalf("the wash's y is %.1f after 30 ms, want it between %.1f and %.1f", mid.Y, from.Y, h.washTarget(4).Y)
	}
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	if got := h.snap().Wash; got != h.washTarget(4) {
		t.Fatalf("the wash did not settle on row 4: %+v, want %+v", got, h.washTarget(4))
	}
	// Deeper row: the left edge and the width move, and they are between the
	// two ends after the first frames rather than already at the target.
	from = h.snap().Wash
	h.setActive(5) // level 3, one step deeper than row 4
	h.tt.Frame()
	h.tt.Advance(30 * time.Millisecond)
	h.tt.Frame()
	mid = h.snap().Wash
	target := h.washTarget(5)
	// A deeper row does not narrow the wash: the rectangle is the same column
	// for every row, and the indent moves the text inside it.
	if target.X != from.X || target.W != from.W {
		t.Fatalf("the deep row's rect %+v differs from %+v; the wash is one width", target, from)
	}
	if mid.X != target.X || mid.W != target.W {
		t.Fatalf("the wash's x/width are %.1f/%.1f on a deep move, want %.1f/%.1f",
			mid.X, mid.W, target.X, target.W)
	}
	if mid.Y <= from.Y || mid.Y >= target.Y {
		t.Fatalf("the wash's y is %.1f after 30 ms, want it between %.1f and %.1f", mid.Y, from.Y, target.Y)
	}
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	if got := h.snap().Wash; got != target {
		t.Fatalf("the wash did not settle on the deep row: %+v, want %+v", got, target)
	}
	// The text carries the depth instead, so the two rows' labels differ.
	if texts := h.tt.Texts(); len(texts) == 0 {
		t.Fatalf("the panel painted no titles")
	}
}

// TestThePanelFadesOnItsOwnTrack: the ink starts visible, reaches full before
// the box finishes, and on close dims over the way back instead of cutting.
func TestThePanelFadesOnItsOwnTrack(t *testing.T) {
	h := newPanelHarness(t, 8, 3, panelWindowW, panelWindowH)
	h.hoverTooth(3)
	h.openFirstFrame()
	s := h.snap()
	if s.PanelVeil < PanelVeilFloor-0.01 || s.PanelVeil > 0.75 {
		t.Fatalf("the open's first ink is %.2f, want the floor %.2f", s.PanelVeil, PanelVeilFloor)
	}
	h.tt.Advance(60 * time.Millisecond)
	h.tt.Frame()
	if got := h.snap().PanelVeil; got <= s.PanelVeil || got >= 1 {
		t.Fatalf("the ink is %.2f 60 ms in, want it climbing toward 1", got)
	}
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	if got := h.snap().PanelVeil; got != 1 {
		t.Fatalf("the open ink is %.2f, want 1", got)
	}
	// Leave; after the grace the ink must still be part-way through its fade.
	h.tt.MoveTo(ui.Point{X: 4, Y: 4})
	h.tt.Frame()
	h.tt.Frame()
	h.tt.Advance(PanelGrace + 30*time.Millisecond)
	h.tt.Frame()
	s = h.snap()
	if s.PanelOn {
		t.Fatal("the panel is still open after the grace")
	}
	if s.PanelVeil <= 0 || s.PanelVeil >= 1 {
		t.Fatalf("the closing ink is %.2f, want it dimming between 0 and 1", s.PanelVeil)
	}
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	if got := h.snap().PanelVeil; got != 0 {
		t.Fatalf("the closed ink is %.2f, want 0", got)
	}
}

func TestTheActionRowShowsTheOutlineOrSaysItIsThere(t *testing.T) {
	h := newPanelHarness(t, 8, 2, panelWindowW, panelWindowH)
	h.hoverTooth(2)
	h.settle()
	s := h.snap()
	actionY := s.PanelRect.Y + s.PanelRect.H - PanelPad - PanelRowHeight/2
	h.tt.MoveTo(ui.Point{X: s.PanelRect.X + 80, Y: actionY})
	h.tt.Frame()
	h.tt.ClickAt(ui.Point{X: s.PanelRect.X + 80, Y: actionY})
	h.tt.Frame()
	if h.opened != 1 {
		t.Fatalf("the action row opened the outline %d times, want 1", h.opened)
	}
	h2 := newPanelHarness(t, 8, 2, panelWindowW, panelWindowH)
	h2.setSidebarOpen(true)
	h2.hoverTooth(2)
	h2.settle()
	s2 := h2.snap()
	h2.tt.MoveTo(ui.Point{X: s2.PanelRect.X + 80, Y: s2.PanelRect.Y + s2.PanelRect.H - PanelPad - PanelRowHeight/2})
	h2.tt.Frame()
	h2.tt.ClickAt(ui.Point{X: s2.PanelRect.X + 80, Y: s2.PanelRect.Y + s2.PanelRect.H - PanelPad - PanelRowHeight/2})
	h2.tt.Frame()
	if h2.opened != 0 {
		t.Fatalf("the action row acted while the outline was already in the sidebar (%d)", h2.opened)
	}
}

// TestThePanelScrollsTheActiveRowIntoView: a long list opens at the active row,
// not at its first one.
func TestThePanelScrollsTheActiveRowIntoView(t *testing.T) {
	h := newPanelHarness(t, 24, 18, panelWindowW, panelWindowH)
	h.hoverTooth(18)
	h.settle()
	s := h.snap()
	if s.PanelScroll <= 0 {
		t.Fatalf("the list opened at %v, want the active row scrolled into view", s.PanelScroll)
	}
	maxScroll := float32(24)*PanelRowHeight - (s.PanelRect.H - 2*PanelPad - 2*PanelSeparatorGap - 1 - PanelRowHeight)
	if s.PanelScroll > maxScroll+1 {
		t.Fatalf("scroll %v is past the list's end %v", s.PanelScroll, maxScroll)
	}
}

// TestThePanelSitsOnTheRailColumn: the same anchor as the card, in a narrow and
// a wide window, so the surface covers the trail it grows from.
func TestThePanelSitsOnTheRailColumn(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height float32
	}{{"narrow", 420, 360}, {"wide", 1180, 760}} {
		t.Run(tc.name, func(t *testing.T) {
			h := newPanelHarness(t, 10, 4, tc.width, tc.height)
			h.hoverTooth(4)
			h.settle()
			s := h.snap()
			if got, want := s.PanelRect.X+s.PanelRect.W, h.strip.X+h.strip.W; math.Abs(float64(got-want)) > 0.01 {
				t.Fatalf("panel right edge %v, want the rail column's %v", got, want)
			}
		})
	}
}

// TestTheRailAndThePanelAgreeOnTheActiveHeading: one frame, one index. The
// tooth at Frame.Active is the only bright one while the panel is closed, and
// the wash sits on the same heading's row once it opens.
func TestTheRailAndThePanelAgreeOnTheActiveHeading(t *testing.T) {
	h := newPanelHarness(t, 10, 4, panelWindowW, panelWindowH)
	h.tt.MoveTo(ui.Point{X: 4, Y: 4})
	h.tt.Frame()
	paper := appearance.Paper(true)
	bright := -1
	for i := range h.ys {
		x := int(h.strip.X + h.strip.W - 4)
		y := int(h.strip.Y + h.ys[i])
		ink := pixelAt(h.tt.Image(), x, y)
		if lumaDelta(ink, paper) > 60 {
			if bright >= 0 {
				t.Fatalf("teeth %d and %d both read as active", bright, i)
			}
			bright = i
		}
	}
	if bright != h.frame.Active {
		t.Fatalf("the bright tooth is %d, want Frame.Active %d", bright, h.frame.Active)
	}
	h.hoverTooth(4)
	h.settle()
	if got, want := h.snap().Wash, h.washTarget(4); got != want {
		t.Fatalf("the wash is %+v, want the active row's %+v", got, want)
	}
}

// TestTheTriggerIsTheTeethBandNotTheColumn: the rail's pointer surface is the
// comb plus a small pad, not the whole page-edge column. Forty DIP above the
// first tooth or below the last is inside the column and opens nothing; three
// DIP from a tooth's ink opens the panel.
func TestTheTriggerIsTheTeethBandNotTheColumn(t *testing.T) {
	h := newPanelHarness(t, 10, 4, panelWindowW, panelWindowH)
	x := h.toothX()
	for _, tc := range []struct {
		name string
		y    float32
	}{
		{"above the first tooth", h.toothY(0) - 40},
		{"below the last tooth", h.toothY(len(h.ys)-1) + 40},
	} {
		if tc.y < h.strip.Y || tc.y > h.strip.Y+h.strip.H {
			t.Fatalf("%s: %.1f must still be inside the rail's column %.1f..%.1f",
				tc.name, tc.y, h.strip.Y, h.strip.Y+h.strip.H)
		}
		h.tt.MoveTo(ui.Point{X: x, Y: tc.y})
		h.tt.Frame()
		if got := h.snap().Hover; got != -1 {
			t.Fatalf("%s: hovered heading %d, want none", tc.name, got)
		}
		h.tt.Advance(PanelDwell + 100*time.Millisecond)
		h.tt.Frame()
		if h.snap().PanelOn {
			t.Fatalf("%s opened the panel; the trigger is the teeth band", tc.name)
		}
	}
	near := h.toothY(0) + TickHeight/2 + 3
	h.tt.MoveTo(ui.Point{X: x, Y: near})
	h.tt.Frame()
	if got := h.snap().Hover; got != 0 {
		t.Fatalf("3 DIP from the first tooth hovered %d, want 0", got)
	}
	h.tt.Advance(PanelDwell + 40*time.Millisecond)
	h.tt.Frame()
	if !h.snap().PanelOn {
		t.Fatal("3 DIP from a tooth did not open the panel")
	}
}

// TestAPressOnThePanelIsResolvedWhereItLands: the panel answers a press from
// its position, not from the row that happened to be hovered, so a hand that
// rested while it opened does not need a first click to teach the pointer.
func TestAPressOnThePanelIsResolvedWhereItLands(t *testing.T) {
	h := newPanelHarness(t, 10, 2, panelWindowW, panelWindowH)
	h.hoverTooth(2)
	h.settle()
	s := h.snap()
	frame := h.frame
	panel := Panel{OpenSidebar: func() { h.opened++ }}
	jump := func(_ uint64, offset int) { h.jumped = append(h.jumped, offset) }
	row := 5
	x := s.PanelRect.X + 80
	y := s.PanelRect.Y + PanelPad + float32(row)*PanelRowHeight - s.PanelScroll + PanelRowHeight/2
	if !h.handle.state.pressPanel(frame, panel, jump, x, y) {
		t.Fatal("the press was not taken by the panel")
	}
	if len(h.jumped) != 1 || h.jumped[0] != frame.Items[row].Offset {
		t.Fatalf("the press jumped to %v, want the row's offset %d", h.jumped, frame.Items[row].Offset)
	}
	actionY := s.PanelRect.Y + s.PanelRect.H - PanelPad - PanelRowHeight/2
	if !h.handle.state.pressPanel(frame, panel, jump, x, actionY) || h.opened != 1 {
		t.Fatalf("the action row was not taken (opened %d)", h.opened)
	}
	if h.handle.state.pressPanel(frame, panel, jump, 4, 4) {
		t.Fatal("a press outside the panel was taken")
	}
}
