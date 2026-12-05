package navigationrail

// The list panel's behaviour: a rest opens it, the rail and the panel are one
// hover surface, the highlighted row is the frame's active heading, a row
// jumps and closes, and the action row shows the outline or says it is there.

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	appearance "muse/theme"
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
}

func newPanelHarness(t *testing.T, headings, active int, width, height float32) *panelHarness {
	return newPanelHarnessThemed(t, headings, active, width, height, true, 1)
}

func newPanelHarnessThemed(t *testing.T, headings, active int, width, height float32, dark bool, scale float32) *panelHarness {
	t.Helper()
	h := &panelHarness{t: t, dark: dark}
	items := make([]Item, headings)
	levels := make([]int, headings)
	for i := range items {
		items[i] = Item{Offset: 1000 + i*100, Level: i%3 + 1}
		levels[i] = items[i].Level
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
	h.tt = ui.NewTesterWith(func(c *ui.Context) {
		c.SetTheme(base)
		ui.Column(c).Fill().Background(appearance.Paper(dark)).Children(func() {
			h.handle.Draw(c, h.bounds, h.frame, Panel{
				Titles: titles, SidebarOpen: h.sidebarOpen,
				OpenSidebar: func() { h.opened++ },
			}, preview, jump)
		})
	}, int(width), int(height), ui.TesterOptions{})
	if scale != 1 {
		h.tt.SetScale(scale)
	}
	h.tt.Frame()
	h.tt.Frame()
	return h
}

func (h *panelHarness) snap() Snapshot { return h.handle.Snapshot() }

// toothX is a point on the rail's teeth; a tooth's row is 10 DIP tall, so the
// centre of the mark is the row's centre.
func (h *panelHarness) toothX() float32 { return h.strip.X + h.strip.W - Width/2 }

func (h *panelHarness) toothY(i int) float32 { return h.strip.Y + h.ys[i] }

// hoverTooth rests the pointer on one tooth.
func (h *panelHarness) hoverTooth(i int) {
	h.tt.Move(h.toothX(), h.toothY(i))
	h.tt.Frame()
}

// settle advances past the dwell and the spring so the panel is fully open.
func (h *panelHarness) settle() {
	h.tt.Advance(PanelDwell + 40*time.Millisecond)
	h.tt.Frame()
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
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

func TestTheRailAndThePanelAreOneHoverSurface(t *testing.T) {
	h := newPanelHarness(t, 8, 3, panelWindowW, panelWindowH)
	h.hoverTooth(3)
	h.settle()
	open := h.snap()
	if !open.PanelOn {
		t.Fatal("the panel did not open")
	}
	// Travel into the panel's body and wait well past the grace.
	h.tt.Move(open.PanelRect.X+60, open.PanelRect.Y+open.PanelRect.H/2)
	h.tt.Frame()
	h.tt.Advance(PanelGrace + 100*time.Millisecond)
	h.tt.Frame()
	if !h.snap().PanelOn {
		t.Fatal("the panel closed while the pointer was inside it: the rail and the panel are not one surface")
	}
	// Leave the surface entirely.
	h.tt.Move(4, 4)
	h.tt.Frame()
	h.tt.Frame()
	h.tt.Advance(PanelGrace + 40*time.Millisecond)
	h.tt.Frame()
	if h.snap().PanelOn {
		t.Fatalf("the panel is still open %v after the pointer left it", PanelGrace)
	}
	// Closing is the opening motion in reverse: the surface is still on its
	// way back into the rail, not gone on the frame the grace expires.
	if got := h.snap().PanelOpen; got <= 0 || got >= 1 {
		t.Fatalf("the closing panel is %.2f open, want it still travelling", got)
	}
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	if got := h.snap().PanelOpen; got != 0 {
		t.Fatalf("the closed panel is %.2f open, want 0", got)
	}
}

// TestThePanelHighlightsTheActiveHeading: the row wash follows Frame.Active,
// the same index the active tooth reads. It samples the row's own background
// clear of its text, and moves the active index to prove where it comes from.
func TestThePanelHighlightsTheActiveHeading(t *testing.T) {
	for _, active := range []int{1, 5} {
		h := newPanelHarness(t, 8, active, panelWindowW, panelWindowH)
		h.hoverTooth(active)
		h.settle()
		// Take the pointer off the surface so no hover wash can be mistaken
		// for the selection; the grace keeps the panel open while sampling.
		h.tt.Move(4, 4)
		h.tt.Frame()
		h.tt.Frame()
		h.tt.Advance(40 * time.Millisecond)
		h.tt.Frame()
		snap := h.snap()
		if !snap.PanelOn {
			t.Fatal("the panel closed before it could be sampled")
		}
		paper := appearance.Paper(true)
		highlighted := -1
		for i := 0; i < 8; i++ {
			y := snap.PanelRect.Y + PanelPadY + float32(i)*PanelRowHeight + PanelRowHeight/2
			if y > snap.PanelRect.Y+snap.PanelRect.H-PanelRowHeight {
				continue
			}
			x := snap.PanelRect.X + snap.PanelRect.W - 20
			if differs(pixelAt(h.tt.Image(), int(x), int(y)), paper) {
				if highlighted >= 0 {
					t.Fatalf("rows %d and %d both look selected", highlighted, i)
				}
				highlighted = i
			}
		}
		if highlighted != active {
			t.Fatalf("the panel highlighted row %d, want the frame's active heading %d", highlighted, active)
		}
	}
}

func TestThePanelJumpsToARowAndCloses(t *testing.T) {
	h := newPanelHarness(t, 8, 2, panelWindowW, panelWindowH)
	h.hoverTooth(2)
	h.settle()
	snap := h.snap()
	target := 5
	x := snap.PanelRect.X + 80
	y := snap.PanelRect.Y + PanelPadY + float32(target)*PanelRowHeight + PanelRowHeight/2
	h.tt.Move(x, y)
	h.tt.Frame()
	h.tt.ClickAt(x, y)
	h.tt.Frame()
	if len(h.jumped) != 1 || h.jumped[0] != h.frame.Items[target].Offset {
		t.Fatalf("jumped to %v, want the row's offset %d", h.jumped, h.frame.Items[target].Offset)
	}
	if h.snap().PanelOn {
		t.Fatal("the panel stayed open after a row was chosen")
	}
}

func TestTheActionRowShowsTheOutlineOrSaysItIsThere(t *testing.T) {
	h := newPanelHarness(t, 8, 2, panelWindowW, panelWindowH)
	h.hoverTooth(2)
	h.settle()
	snap := h.snap()
	actionY := snap.PanelRect.Y + snap.PanelRect.H - PanelRowHeight/2
	h.tt.Move(snap.PanelRect.X+80, actionY)
	h.tt.Frame()
	h.tt.ClickAt(snap.PanelRect.X+80, actionY)
	h.tt.Frame()
	if h.opened != 1 {
		t.Fatalf("the action row opened the outline %d times, want 1", h.opened)
	}
	// With the outline already in the sidebar the row is inert and says so.
	h2 := newPanelHarness(t, 8, 2, panelWindowW, panelWindowH)
	h2.sidebarOpen = true
	h2.hoverTooth(2)
	h2.settle()
	snap2 := h2.snap()
	h2.tt.Move(snap2.PanelRect.X+80, snap2.PanelRect.Y+snap2.PanelRect.H-PanelRowHeight/2)
	h2.tt.Frame()
	h2.tt.ClickAt(snap2.PanelRect.X+80, snap2.PanelRect.Y+snap2.PanelRect.H-PanelRowHeight/2)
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
	snap := h.snap()
	if snap.PanelScroll <= 0 {
		t.Fatalf("the list opened at %v, want the active row scrolled into view", snap.PanelScroll)
	}
	if maxScroll := float32(24)*PanelRowHeight - (snap.PanelRect.H - 2*PanelPadY - 2*PanelSeparatorGap - 1 - PanelRowHeight); snap.PanelScroll > maxScroll+1 {
		t.Fatalf("scroll %v is past the list's end %v", snap.PanelScroll, maxScroll)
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
			snap := h.snap()
			if got, want := snap.PanelRect.X+snap.PanelRect.W, h.strip.X+h.strip.W; math.Abs(float64(got-want)) > 0.01 {
				t.Fatalf("panel right edge %v, want the rail column's %v", got, want)
			}
		})
	}
}
