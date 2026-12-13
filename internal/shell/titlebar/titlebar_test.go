package titlebar

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/contract"
	"github.com/wheregrassdreams/tarn/internal/shell/geometry"
)

const eps = 0.01

// recorder collects the rects slots and tabs receive during a frame.
type recorder struct {
	rects map[contract.SlotID]ui.Rect
	tabs  []ui.Rect
}

func newRecorder() *recorder {
	return &recorder{rects: make(map[contract.SlotID]ui.Rect)}
}

func (r *recorder) view(id contract.SlotID) func(ui.Rect) {
	return func(rect ui.Rect) { r.rects[id] = rect }
}

func (r *recorder) tabsView(rect ui.Rect) {
	r.tabs = append(r.tabs, rect)
}

func fixedSlot(id contract.SlotID, width float32, rec *recorder) contract.Slot {
	return contract.Slot{
		ID:   id,
		Size: contract.SlotSize{Fixed: width},
		View: rec.view(id),
	}
}

func flexSlot(id contract.SlotID, minWidth, maxWidth float32, rec *recorder) contract.Slot {
	return contract.Slot{
		ID:   id,
		Size: contract.SlotSize{Min: minWidth, Max: maxWidth, Flex: true},
		View: rec.view(id),
	}
}

// macInput is a macOS hidden-title-bar window: traffic lights on the left.
func macInput(width, height float32) geometry.Input {
	return geometry.Input{
		WindowW: width, WindowH: height,

		BandMin: 38,
		Bar:     ui.TitleBar{Height: 38, Left: 78, ControlsLeft: 78, Bottom: 38},

		LeadingAppWidth:  240,
		TrailingAppWidth: 120,
		TabHeight:        28,
		TabGap:           8,
		CanvasInset:      8,
	}
}

// windowsInput is a Windows/Linux hidden-title-bar window: caption buttons on
// the right.
func windowsInput(width, height float32) geometry.Input {
	return geometry.Input{
		WindowW: width, WindowH: height,

		BandMin: 38,
		Bar:     ui.TitleBar{Height: 38, Right: 138, ControlsRight: 138, Bottom: 38},

		LeadingAppWidth:  160,
		TrailingAppWidth: 160,
		TabHeight:        28,
		TabGap:           8,
		CanvasInset:      8,
	}
}

func fullscreenInput(width, height float32) geometry.Input {
	return geometry.Input{
		WindowW: width, WindowH: height,

		BandMin:         38,
		Bar:             ui.TitleBar{},
		TabHeight:       28,
		TabGap:          8,
		CanvasInset:     8,
		LeadingAppWidth: 0, TrailingAppWidth: 0,
	}
}

func narrowInput(width, height float32) geometry.Input {
	in := macInput(width, height)
	in.LeadingAppWidth = 140
	in.TrailingAppWidth = 100
	return in
}

// tabsInsideInput keeps the tab strip out of the band, which leaves the band's
// middle as drag space between the app slots.
func tabsInsideInput(width, height float32) geometry.Input {
	in := macInput(width, height)
	in.TabsInside = true
	in.LeadingAppWidth = 180
	in.TrailingAppWidth = 120
	return in
}

func testSlots(rec *recorder) (leading, trailing []contract.Slot) {
	leading = []contract.Slot{
		fixedSlot("intro", 40, rec),
		flexSlot("grow", 20, 80, rec),
		fixedSlot("tail", 32, rec),
	}
	trailing = []contract.Slot{
		fixedSlot("right", 28, rec),
		flexSlot("middle", 24, 60, rec),
		fixedSlot("left", 36, rec),
	}
	return leading, trailing
}

func within(r, zone ui.Rect) bool {
	return r.X >= zone.X-eps && r.Y >= zone.Y-eps &&
		r.X+r.W <= zone.X+zone.W+eps && r.Y+r.H <= zone.Y+zone.H+eps
}

func overlap(a, b ui.Rect) bool {
	if a.W <= 0 || a.H <= 0 || b.W <= 0 || b.H <= 0 {
		return false
	}
	return a.X < b.X+b.W-eps && b.X < a.X+a.W-eps &&
		a.Y < b.Y+b.H-eps && b.Y < a.Y+a.H-eps
}

func checkRect(t *testing.T, name string, got, want ui.Rect) {
	t.Helper()
	if got != want {
		t.Fatalf("%s rect = %+v, want %+v", name, got, want)
	}
}

func TestRenderSlotsStayInsideTheirZonesAndDoNotOverlap(t *testing.T) {
	cases := []struct {
		name string
		in   geometry.Input
	}{
		{"macOS left", macInput(1200, 800)},
		{"Windows right", windowsInput(1200, 800)},
		{"fullscreen", fullscreenInput(1200, 800)},
		{"narrow", narrowInput(520, 600)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := geometry.Compute(tc.in)
			rec := newRecorder()
			leading, trailing := testSlots(rec)
			_ = ui.NewTester(func() {
				Render(Model{
					Geometry: g,
					Leading:  leading,
					Trailing: trailing,
					Tabs:     rec.tabsView,
				})
			}, tc.in.WindowW, tc.in.WindowH)

			var all []ui.Rect
			for _, slot := range leading {
				r, ok := rec.rects[slot.ID]
				if !ok {
					continue
				}
				if !within(r, g.LeadingApp) {
					t.Fatalf("leading slot %q at %+v is outside %+v", slot.ID, r, g.LeadingApp)
				}
				all = append(all, r)
			}
			for _, slot := range trailing {
				r, ok := rec.rects[slot.ID]
				if !ok {
					continue
				}
				if !within(r, g.TrailingApp) {
					t.Fatalf("trailing slot %q at %+v is outside %+v", slot.ID, r, g.TrailingApp)
				}
				all = append(all, r)
			}
			if len(rec.tabs) > 0 {
				all = append(all, rec.tabs...)
			}

			for i := range all {
				for j := i + 1; j < len(all); j++ {
					if overlap(all[i], all[j]) {
						t.Fatalf("rects overlap: %+v and %+v", all[i], all[j])
					}
				}
			}

			// Leading slots keep request order from left to right.
			prevRight := g.LeadingApp.X
			for _, slot := range leading {
				r, ok := rec.rects[slot.ID]
				if !ok {
					continue
				}
				if r.X < prevRight-eps {
					t.Fatalf("leading slot %q starts at %v before %v", slot.ID, r.X, prevRight)
				}
				prevRight = r.X + r.W
			}

			// Trailing slots keep request order from right to left.
			prevLeft := g.TrailingApp.X + g.TrailingApp.W
			for _, slot := range trailing {
				r, ok := rec.rects[slot.ID]
				if !ok {
					continue
				}
				if r.X+r.W > prevLeft+eps {
					t.Fatalf("trailing slot %q ends at %v after %v", slot.ID, r.X+r.W, prevLeft)
				}
				prevLeft = r.X
			}

			// System clear zones receive neither app slots nor tabs.
			for _, system := range []ui.Rect{g.LeadingSystem, g.TrailingSystem} {
				for _, r := range all {
					if overlap(r, system) {
						t.Fatalf("slot or tab %+v overlaps system zone %+v", r, system)
					}
				}
			}
		})
	}
}

func TestRenderFixedAndFlexWidths(t *testing.T) {
	g := geometry.Compute(macInput(1200, 800))
	rec := newRecorder()
	leading, trailing := testSlots(rec)
	_ = ui.NewTester(func() {
		Render(Model{Geometry: g, Leading: leading, Trailing: trailing, Tabs: rec.tabsView})
	}, 1200, 800)

	// LeadingApp is 240 wide: 40 fixed + 32 fixed leaves 168, and the flex
	// slot caps at 80.
	x := g.LeadingApp.X
	checkRect(t, "leading intro", rec.rects["intro"], ui.Rect{X: x, Y: 0, W: 40, H: 38})
	checkRect(t, "leading grow", rec.rects["grow"], ui.Rect{X: x + 40, Y: 0, W: 80, H: 38})
	checkRect(t, "leading tail", rec.rects["tail"], ui.Rect{X: x + 120, Y: 0, W: 32, H: 38})

	// TrailingApp is 120 wide: 28 + 36 fixed leaves 56 for the flex slot,
	// laid out from the right edge.
	right := g.TrailingApp.X + g.TrailingApp.W
	checkRect(t, "trailing right", rec.rects["right"], ui.Rect{X: right - 28, Y: 0, W: 28, H: 38})
	checkRect(t, "trailing middle", rec.rects["middle"], ui.Rect{X: right - 28 - 56, Y: 0, W: 56, H: 38})
	checkRect(t, "trailing left", rec.rects["left"], ui.Rect{X: right - 28 - 56 - 36, Y: 0, W: 36, H: 38})
}

func TestRenderCallsTabsWithExactRect(t *testing.T) {
	cases := []struct {
		name string
		in   geometry.Input
	}{
		{"macOS left", macInput(1200, 800)},
		{"Windows right", windowsInput(1200, 800)},
		{"fullscreen", fullscreenInput(1200, 800)},
		{"narrow", narrowInput(520, 600)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := geometry.Compute(tc.in)
			if !g.TabsVisible || g.Tabs.W <= 0 {
				t.Fatalf("test geometry has no visible tabs: %+v", g.Tabs)
			}
			rec := newRecorder()
			_ = ui.NewTester(func() {
				Render(Model{Geometry: g, Tabs: rec.tabsView})
			}, tc.in.WindowW, tc.in.WindowH)

			if len(rec.tabs) != 1 {
				t.Fatalf("tabs called %d times, want 1", len(rec.tabs))
			}
			checkRect(t, "tabs", rec.tabs[0], g.Tabs)
		})
	}
}

func TestRenderSkipsTabsInsideAndZeroWidth(t *testing.T) {
	t.Run("tabs inside", func(t *testing.T) {
		g := geometry.Compute(tabsInsideInput(1000, 700))
		if g.TabsVisible {
			t.Fatalf("TabsInside geometry still reports tabs visible")
		}
		calls := 0
		_ = ui.NewTester(func() {
			Render(Model{Geometry: g, Tabs: func(ui.Rect) { calls++ }})
		}, 1000, 700)
		if calls != 0 {
			t.Fatalf("tabs called %d times with TabsInside, want 0", calls)
		}
	})

	t.Run("zero width", func(t *testing.T) {
		g := geometry.Output{
			BandHeight:  38,
			MainArea:    ui.Rect{W: 400, H: 300},
			LeadingApp:  ui.Rect{W: 400, H: 38},
			Tabs:        ui.Rect{X: 400, Y: 5, W: 0, H: 28},
			TabsVisible: true,
		}
		calls := 0
		_ = ui.NewTester(func() {
			Render(Model{Geometry: g, Tabs: func(ui.Rect) { calls++ }})
		}, 400, 300)
		if calls != 0 {
			t.Fatalf("tabs called %d times with zero width, want 0", calls)
		}
	})
}

func TestRenderSystemZonesStayEmpty(t *testing.T) {
	cases := []struct {
		name string
		in   geometry.Input
		zone func(geometry.Output) []ui.Rect
	}{
		{"macOS left", macInput(1200, 800), func(g geometry.Output) []ui.Rect { return []ui.Rect{g.LeadingSystem} }},
		{"Windows right", windowsInput(1200, 800), func(g geometry.Output) []ui.Rect { return []ui.Rect{g.TrailingSystem} }},
		{"fullscreen", fullscreenInput(1200, 800), func(g geometry.Output) []ui.Rect {
			return []ui.Rect{g.LeadingSystem, g.TrailingSystem}
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := geometry.Compute(tc.in)
			rec := newRecorder()
			leading, trailing := testSlots(rec)
			tt := ui.NewTester(func() {
				Render(Model{Geometry: g, Leading: leading, Trailing: trailing, Tabs: rec.tabsView})
			}, tc.in.WindowW, tc.in.WindowH)

			for _, zone := range tc.zone(g) {
				if zone.W <= 0 || zone.H <= 0 {
					continue
				}
				p := zone.Center()
				if tt.DragRegionAt(p) {
					t.Fatalf("system zone %+v is a drag region", zone)
				}
				before := tt.WindowDrags()
				tt.Drag(p, ui.Point{X: p.X + 30, Y: p.Y + 20})
				if got := tt.WindowDrags(); got != before {
					t.Fatalf("drag in system zone %+v moved the window %d times", zone, got-before)
				}

				for _, r := range rec.rects {
					if overlap(r, zone) {
						t.Fatalf("app slot %+v painted in system zone %+v", r, zone)
					}
				}
			}
		})
	}
}

func TestRenderDragBoxes(t *testing.T) {
	g := geometry.Compute(tabsInsideInput(1000, 700))
	if len(g.Drag) == 0 {
		t.Fatalf("test geometry has no drag region: %+v", g)
	}

	var clicks int
	var slotRect ui.Rect
	leading := []contract.Slot{{
		ID:   "menu",
		Size: contract.SlotSize{Fixed: 100},
		View: func(r ui.Rect) {
			slotRect = r
			ui.Box().
				Style(style.Position(style.Absolute), style.Left(r.X), style.Top(r.Y),
					style.Width(r.W), style.Height(r.H)).
				OnClick(func() { clicks++ })
		},
	}}

	tabs := 0
	tt := ui.NewTester(func() {
		Render(Model{
			Geometry: g,
			Leading:  leading,
			Tabs:     func(ui.Rect) { tabs++ },
		})
	}, 1000, 700)

	if tabs != 0 {
		t.Fatalf("tabs called %d times with TabsInside, want 0", tabs)
	}

	for _, r := range g.Drag {
		if r.W <= 0 || r.H <= 0 {
			continue
		}
		p := r.Center()
		if !tt.DragRegionAt(p) {
			t.Fatalf("drag rect %+v is not a drag region", r)
		}
		if overlap(r, slotRect) {
			t.Fatalf("drag rect %+v overlaps app slot %+v", r, slotRect)
		}
	}

	// A slot in the leading accessory area still takes its own press.
	if slotRect.W <= 0 || slotRect.H <= 0 {
		t.Fatalf("leading slot was not painted: %+v", slotRect)
	}
	if tt.DragRegionAt(slotRect.Center()) {
		t.Fatalf("app slot %+v was swallowed by a drag box", slotRect)
	}
	tt.ClickAt(slotRect.Center())
	if clicks != 1 {
		t.Fatalf("app slot clicks = %d, want 1", clicks)
	}

	// The empty middle of the band still moves the window.
	before := tt.WindowDrags()
	p := g.Drag[0].Center()
	tt.Drag(p, ui.Point{X: p.X + 40, Y: p.Y})
	if got := tt.WindowDrags(); got == before {
		t.Fatalf("drag in empty band did not move the window")
	}
}

func TestRenderClampsOverflowingSlots(t *testing.T) {
	g := geometry.Output{
		BandHeight: 40,
		MainArea:   ui.Rect{W: 100, H: 100},
		LeadingApp: ui.Rect{X: 0, Y: 0, W: 100, H: 40},
	}
	rec := newRecorder()
	leading := []contract.Slot{
		fixedSlot("first", 80, rec),
		fixedSlot("second", 80, rec),
	}
	_ = ui.NewTester(func() {
		Render(Model{Geometry: g, Leading: leading})
	}, 100, 100)

	checkRect(t, "first", rec.rects["first"], ui.Rect{X: 0, Y: 0, W: 80, H: 40})
	checkRect(t, "second", rec.rects["second"], ui.Rect{X: 80, Y: 0, W: 20, H: 40})
	if overlap(rec.rects["first"], rec.rects["second"]) {
		t.Fatalf("clamped slots overlap: %+v and %+v", rec.rects["first"], rec.rects["second"])
	}
}

func TestRenderSkipsZeroAndNegativeRects(t *testing.T) {
	t.Run("empty band", func(t *testing.T) {
		views, tabs := 0, 0
		g := geometry.Output{
			BandHeight: 0,
			MainArea:   ui.Rect{W: 400, H: 300},
			// A non-empty zone must still be ignored: there is no band.
			LeadingApp:  ui.Rect{W: 400, H: 20},
			Tabs:        ui.Rect{W: 400, H: 20},
			TabsVisible: true,
		}
		_ = ui.NewTester(func() {
			Render(Model{
				Geometry: g,
				Leading:  []contract.Slot{{ID: "x", Size: contract.SlotSize{Fixed: 20}, View: func(ui.Rect) { views++ }}},
				Tabs:     func(ui.Rect) { tabs++ },
			})
		}, 400, 300)
		if views != 0 || tabs != 0 {
			t.Fatalf("empty band painted %d slots and %d tab strips", views, tabs)
		}
	})

	t.Run("empty slot sizes and zones", func(t *testing.T) {
		rec := newRecorder()
		g := geometry.Output{
			BandHeight:  40,
			MainArea:    ui.Rect{W: 400, H: 300},
			LeadingApp:  ui.Rect{X: 0, Y: 0, W: 100, H: 40},
			TrailingApp: ui.Rect{X: 300, Y: 0, W: -20, H: 40},
			Tabs:        ui.Rect{X: 0, Y: 5, W: -1, H: 28},
			TabsVisible: true,
		}
		leading := []contract.Slot{
			fixedSlot("ok", 40, rec),
			fixedSlot("zero", 0, rec),
			fixedSlot("negative", -10, rec),
			fixedSlot("tail", 30, rec),
		}
		trailing := []contract.Slot{fixedSlot("hidden", 20, rec)}
		tabs := 0
		_ = ui.NewTester(func() {
			Render(Model{
				Geometry: g,
				Leading:  leading,
				Trailing: trailing,
				Tabs:     func(ui.Rect) { tabs++ },
			})
		}, 400, 300)

		if _, ok := rec.rects["zero"]; ok {
			t.Fatal("zero-width slot got a rect")
		}
		if _, ok := rec.rects["negative"]; ok {
			t.Fatal("negative-width slot got a rect")
		}
		if _, ok := rec.rects["hidden"]; ok {
			t.Fatal("slot in an empty trailing zone got a rect")
		}
		checkRect(t, "ok", rec.rects["ok"], ui.Rect{X: 0, Y: 0, W: 40, H: 40})
		checkRect(t, "tail", rec.rects["tail"], ui.Rect{X: 40, Y: 0, W: 30, H: 40})
		if tabs != 0 {
			t.Fatalf("tabs called %d times with negative width, want 0", tabs)
		}
	})
}
