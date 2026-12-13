package layout

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

const (
	windowW float32 = 1200
	windowH float32 = 800
	bandMin float32 = 40
)

var (
	// macOS: traffic lights on the left, no caption buttons.
	macBar = ui.TitleBar{Height: 28, Left: 78, Right: 0, Bottom: 28, ControlsLeft: 78, ControlsRight: 0}
	// Windows/Linux: caption buttons on the right, no left controls.
	windowsBar = ui.TitleBar{Height: 32, Left: 0, Right: 138, Bottom: 32, ControlsLeft: 0, ControlsRight: 138}
	// Full screen hides both.
	fullscreenBar = ui.TitleBar{}
)

func baseInput() Input {
	return Input{
		WindowW:     windowW,
		WindowH:     windowH,
		BandMin:     bandMin,
		TabHeight:   30,
		TabGap:      8,
		CanvasInset: 4,
		ToggleInset: 8,
	}
}

func near(t *testing.T, name string, got, want float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > 0.001 {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func rectEqual(a, b ui.Rect) bool {
	const eps = 0.001
	return math.Abs(float64(a.X-b.X)) < eps &&
		math.Abs(float64(a.Y-b.Y)) < eps &&
		math.Abs(float64(a.W-b.W)) < eps &&
		math.Abs(float64(a.H-b.H)) < eps
}

func positiveOverlap(a, b ui.Rect) bool {
	return !a.Intersect(b).Empty()
}

// checkInvariants holds for every input, including the degenerate ones.
func checkInvariants(t *testing.T, in Input, out Output) {
	t.Helper()

	windowW := max(in.WindowW, 0)
	windowH := max(in.WindowH, 0)
	leadingSidebar := max(in.LeadingSidebarWidth, 0)
	trailingSidebar := max(in.TrailingSidebarWidth, 0)
	band := max(max(in.Bar.Height, in.BandMin), 0)
	systemLeading := clamp(max(in.Bar.Left, in.Bar.ControlsLeft), 0, windowW)
	systemTrailing := clamp(max(in.Bar.Right, in.Bar.ControlsRight), 0, windowW)

	rects := map[string]ui.Rect{
		"MainArea":       out.MainArea,
		"LeadingSystem":  out.LeadingSystem,
		"TrailingSystem": out.TrailingSystem,
		"LeadingApp":     out.LeadingApp,
		"TrailingApp":    out.TrailingApp,
		"Tabs":           out.Tabs,
	}
	for name, r := range rects {
		if r.W < 0 || r.H < 0 {
			t.Errorf("%s has negative size: %+v", name, r)
		}
	}
	for i, r := range out.Drag {
		if r.W <= 0 || r.H <= 0 {
			t.Errorf("Drag[%d] is empty: %+v", i, r)
		}
		if r.X < 0 || r.X+r.W > windowW+0.001 {
			t.Errorf("Drag[%d] outside window: %+v (window %v)", i, r, windowW)
		}
	}

	near(t, "BandHeight", out.BandHeight, band)
	near(t, "MainArea.X", out.MainArea.X, leadingSidebar)
	near(t, "MainArea.Y", out.MainArea.Y, band)
	near(t, "MainArea.W", out.MainArea.W, max(windowW-leadingSidebar-trailingSidebar, 0))
	near(t, "MainArea.H", out.MainArea.H, max(windowH-band, 0))
	if out.PaneArea != out.MainArea {
		t.Errorf("PaneArea = %+v, want MainArea %+v", out.PaneArea, out.MainArea)
	}

	// The sidebar columns and their divider strips must agree with the
	// animated widths, the window and the body height.
	hit := in.DividerHit
	if hit <= 0 {
		hit = DefaultDividerHit
	}
	columns := []struct {
		name string
		col  ui.Rect
		div  ui.Rect
		edge float32
	}{
		{"LeadingSidebar", out.LeadingSidebar, out.LeadingDivider,
			out.LeadingSidebar.X + out.LeadingSidebar.W},
		{"TrailingSidebar", out.TrailingSidebar, out.TrailingDivider,
			out.TrailingSidebar.X},
	}
	for _, c := range columns {
		if c.col.W < 0 || c.col.H < 0 || c.div.W < 0 || c.div.H < 0 {
			t.Errorf("%s/divider has negative size: %+v %+v", c.name, c.col, c.div)
		}
		if c.col.W == 0 {
			if c.div != (ui.Rect{}) {
				t.Errorf("%s divider = %+v with a closed column", c.name, c.div)
			}
			continue
		}
		near(t, c.name+".Y", c.col.Y, band)
		near(t, c.name+".H", c.col.H, out.MainArea.H)
		if c.col.X < 0 || c.col.X+c.col.W > windowW+0.001 {
			t.Errorf("%s %+v escapes the window %v", c.name, c.col, windowW)
		}
		if c.div.W < hit-0.001 {
			t.Errorf("%s divider width = %v, want at least %v", c.name, c.div.W, hit)
		}
		if c.div.X < 0 {
			t.Errorf("%s divider starts at %v, want non-negative", c.name, c.div.X)
		}
		near(t, c.name+" divider Y", c.div.Y, band)
		near(t, c.name+" divider H", c.div.H, out.MainArea.H)
		if c.div.X > 0 {
			near(t, c.name+" divider centre", c.div.X+c.div.W/2, c.edge)
		}
	}

	near(t, "LeadingSystem.X", out.LeadingSystem.X, 0)
	near(t, "LeadingSystem.W", out.LeadingSystem.W, systemLeading)
	near(t, "TrailingSystem.W", out.TrailingSystem.W, systemTrailing)
	if systemTrailing > 0 {
		near(t, "TrailingSystem.X", out.TrailingSystem.X, windowW-systemTrailing)
	}
	if out.BandHeight > 0 && systemLeading > 0 {
		near(t, "LeadingSystem.H", out.LeadingSystem.H, band)
	}
	if out.BandHeight > 0 && systemTrailing > 0 {
		near(t, "TrailingSystem.H", out.TrailingSystem.H, band)
	}

	if out.LeadingApp.W > 0 {
		near(t, "LeadingApp.X", out.LeadingApp.X, systemLeading)
		if in.PanelOpen {
			near(t, "LeadingApp right", out.LeadingApp.X+out.LeadingApp.W,
				max(max(in.PanelReveal, leadingSidebar), systemLeading))
		} else {
			near(t, "LeadingApp.W", out.LeadingApp.W, in.LeadingAppWidth)
		}
	}
	if out.TrailingApp.W > 0 {
		near(t, "TrailingApp right", out.TrailingApp.X+out.TrailingApp.W,
			windowW-systemTrailing)
	}
	near(t, "Trailing", out.Trailing, systemTrailing+out.TrailingApp.W)

	if !in.TabsInside {
		if !out.TabsVisible {
			t.Error("TabsVisible = false with TabsInside = false")
		}
		if out.Tabs.W > 0 && out.Tabs.X+out.Tabs.W > windowW-systemTrailing+0.001 {
			t.Errorf("Tabs right %v crosses system trailing at %v",
				out.Tabs.X+out.Tabs.W, windowW-systemTrailing)
		}
		if in.TabHeight > 0 {
			near(t, "Tabs.Y", out.Tabs.Y, max((band-in.TabHeight)/2, 0))
			near(t, "Tabs.H", out.Tabs.H, in.TabHeight)
		}
		if positiveOverlap(out.Tabs, out.LeadingSystem) {
			t.Errorf("Tabs overlaps LeadingSystem: %+v vs %+v", out.Tabs, out.LeadingSystem)
		}
		if positiveOverlap(out.Tabs, out.TrailingSystem) {
			t.Errorf("Tabs overlaps TrailingSystem: %+v vs %+v", out.Tabs, out.TrailingSystem)
		}
		if positiveOverlap(out.Tabs, out.LeadingApp) {
			t.Errorf("Tabs overlaps LeadingApp: %+v vs %+v", out.Tabs, out.LeadingApp)
		}
		if positiveOverlap(out.Tabs, out.TrailingApp) {
			t.Errorf("Tabs overlaps TrailingApp: %+v vs %+v", out.Tabs, out.TrailingApp)
		}
	} else {
		if out.TabsVisible {
			t.Error("TabsVisible = true with TabsInside = true")
		}
		if out.Tabs != (ui.Rect{}) {
			t.Errorf("Tabs = %+v with TabsInside = true, want zero", out.Tabs)
		}
	}

	// Drag must avoid every occupied slot and never double-cover itself.
	blocked := []ui.Rect{out.LeadingSystem, out.TrailingSystem, out.LeadingApp, out.TrailingApp, out.Tabs}
	for i, d := range out.Drag {
		near(t, "Drag.Y", d.Y, 0)
		near(t, "Drag.H", d.H, band)
		for j, other := range out.Drag {
			if i != j && positiveOverlap(d, other) {
				t.Errorf("Drag[%d] %+v overlaps Drag[%d] %+v", i, d, j, other)
			}
		}
		for _, b := range blocked {
			if positiveOverlap(d, b) {
				t.Errorf("Drag[%d] %+v overlaps blocked %+v", i, d, b)
			}
		}
	}

	// Drag plus occupied space must tile the band exactly.
	if band > 0 && windowW > 0 {
		var dragW float32
		for _, d := range out.Drag {
			dragW += d.W
		}
		occupied := mergedWidth(windowW, blocked)
		near(t, "drag+occupied", dragW+occupied, windowW)
	}
}

// mergedWidth is the width the union of rects covers in [0,width].
func mergedWidth(width float32, rects []ui.Rect) float32 {
	type span struct{ x0, x1 float32 }
	var spans []span
	for _, r := range rects {
		if r.W <= 0 || r.H <= 0 {
			continue
		}
		x0, x1 := clamp(r.X, 0, width), clamp(r.X+r.W, 0, width)
		if x1 > x0 {
			spans = append(spans, span{x0, x1})
		}
	}
	for i := 1; i < len(spans); i++ {
		for j := i; j > 0 && spans[j].x0 < spans[j-1].x0; j-- {
			spans[j], spans[j-1] = spans[j-1], spans[j]
		}
	}
	var total, cursor float32
	for _, s := range spans {
		if s.x0 > cursor {
			cursor = s.x0
		}
		if s.x1 > cursor {
			total += s.x1 - cursor
			cursor = s.x1
		}
	}
	return total
}

func TestComputePlatforms(t *testing.T) {
	tests := []struct {
		name string
		in   Input
		want func(*testing.T, Output)
	}{
		{
			name: "macOS panel closed",
			in: func() Input {
				in := baseInput()
				in.Bar = macBar
				return in
			}(),
			want: func(t *testing.T, out Output) {
				near(t, "ContentLeading", out.ContentLeading, 78)
				near(t, "Tabs.X", out.Tabs.X, 78+4)
				near(t, "PanelToggleX", out.PanelToggleX, 78+8)
				near(t, "Trailing", out.Trailing, 0)
			},
		},
		{
			name: "Windows panel closed",
			in: func() Input {
				in := baseInput()
				in.Bar = windowsBar
				return in
			}(),
			want: func(t *testing.T, out Output) {
				near(t, "ContentLeading", out.ContentLeading, 0)
				near(t, "Tabs.X", out.Tabs.X, 4)
				near(t, "PanelToggleX", out.PanelToggleX, 8)
				near(t, "Trailing", out.Trailing, 138)
				if out.Tabs.X+out.Tabs.W > windowW-138 {
					t.Errorf("tabs cross caption buttons: %+v", out.Tabs)
				}
			},
		},
		{
			name: "Windows with trailing app slot",
			in: func() Input {
				in := baseInput()
				in.Bar = windowsBar
				in.TrailingAppWidth = 96
				return in
			}(),
			want: func(t *testing.T, out Output) {
				near(t, "Trailing", out.Trailing, 138+96)
				near(t, "TrailingApp.X", out.TrailingApp.X, windowW-138-96)
				near(t, "Tabs right", out.Tabs.X+out.Tabs.W, windowW-138-96)
			},
		},
		{
			name: "fullscreen",
			in: func() Input {
				in := baseInput()
				in.Bar = fullscreenBar
				return in
			}(),
			want: func(t *testing.T, out Output) {
				near(t, "ContentLeading", out.ContentLeading, 0)
				near(t, "Tabs.X", out.Tabs.X, 4)
				near(t, "PanelToggleX", out.PanelToggleX, 8)
				near(t, "Trailing", out.Trailing, 0)
				if out.LeadingSystem != (ui.Rect{}) || out.TrailingSystem != (ui.Rect{}) {
					t.Errorf("fullscreen has system zones: %+v %+v", out.LeadingSystem, out.TrailingSystem)
				}
			},
		},
		{
			name: "ordinary title bar keeps app band",
			in: func() Input {
				in := baseInput()
				in.Bar = ui.TitleBar{}
				in.BandMin = 44
				return in
			}(),
			want: func(t *testing.T, out Output) {
				near(t, "BandHeight", out.BandHeight, 44)
				if out.LeadingSystem != (ui.Rect{}) || out.TrailingSystem != (ui.Rect{}) {
					t.Errorf("ordinary title bar has system zones: %+v %+v", out.LeadingSystem, out.TrailingSystem)
				}
			},
		},
		{
			name: "inspector reserves trailing slot",
			in: func() Input {
				in := baseInput()
				in.Bar = macBar
				in.InspectorOpen = true
				in.InspectorToggleWidth = 36
				return in
			}(),
			want: func(t *testing.T, out Output) {
				near(t, "TrailingApp.W", out.TrailingApp.W, 36)
				near(t, "Trailing", out.Trailing, 36)
				near(t, "Tabs right", out.Tabs.X+out.Tabs.W, windowW-36)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := Compute(tt.in)
			tt.want(t, out)
			checkInvariants(t, tt.in, out)
		})
	}
}

func TestComputePanelReveal(t *testing.T) {
	// macOS, panel open, animated 0/50/100%.
	in := baseInput()
	in.Bar = macBar
	in.PanelOpen = true
	in.TabGap = 8
	in.LeadingSidebarWidth = 0
	in.TrailingAppWidth = 72

	var last edgeState
	for _, step := range []struct {
		name   string
		reveal float32
	}{
		{"0%", 0},
		{"50%", 140},
		{"100%", 280},
	} {
		in.PanelReveal = step.reveal
		in.LeadingSidebarWidth = step.reveal
		out := Compute(in)
		checkInvariants(t, in, out)

		t.Run(step.name, func(t *testing.T) {
			near(t, "ContentLeading", out.ContentLeading, step.reveal)
			near(t, "MainArea.X", out.MainArea.X, step.reveal)
			near(t, "PanelToggleX", out.PanelToggleX, step.reveal+in.ToggleInset)
			near(t, "Tabs.X", out.Tabs.X, max(step.reveal, 78)+in.TabGap)
			near(t, "LeadingApp.W", out.LeadingApp.W, max(step.reveal-78, 0))
			if out.Tabs.X < out.LeadingApp.X+out.LeadingApp.W {
				t.Errorf("tabs start %v before leading app ends %v",
					out.Tabs.X, out.LeadingApp.X+out.LeadingApp.W)
			}
		})

		edge := edgeState{out.ContentLeading, out.Tabs.X, out.PanelToggleX, out.LeadingApp.W}
		if step.reveal > 0 && (edge.content < last.content || edge.tabs < last.tabs || edge.toggle < last.toggle) {
			t.Errorf("layout not monotonic at %s: %+v after %+v", step.name, edge, last)
		}
		last = edge
	}
}

type edgeState struct {
	content, tabs, toggle, appW float32
}

// TestComputeSidebarColumnsAndDividers covers the SidebarHost/PaneHost rects:
// open, closed and animating leading sidebars, a trailing sidebar, divider
// hit widths, and degenerate windows.
func TestComputeSidebarColumnsAndDividers(t *testing.T) {
	type want struct {
		leading, leadingDivider   ui.Rect
		trailing, trailingDivider ui.Rect
		pane                      ui.Rect
	}
	tests := []struct {
		name string
		in   Input
		want want
	}{
		{
			name: "leading open",
			in: func() Input {
				in := baseInput()
				in.Bar = macBar
				in.PanelOpen = true
				in.PanelReveal = 280
				in.LeadingSidebarWidth = 280
				return in
			}(),
			want: want{
				leading:        ui.Rect{X: 0, Y: 40, W: 280, H: 760},
				leadingDivider: ui.Rect{X: 274, Y: 40, W: 12, H: 760},
				pane:           ui.Rect{X: 280, Y: 40, W: 920, H: 760},
			},
		},
		{
			name: "leading closed has no divider",
			in: func() Input {
				in := baseInput()
				in.Bar = macBar
				return in
			}(),
			want: want{pane: ui.Rect{X: 0, Y: 40, W: 1200, H: 760}},
		},
		{
			name: "leading animating half open",
			in: func() Input {
				in := baseInput()
				in.Bar = macBar
				in.PanelOpen = true
				in.PanelReveal = 140
				in.LeadingSidebarWidth = 140
				return in
			}(),
			want: want{
				leading:        ui.Rect{X: 0, Y: 40, W: 140, H: 760},
				leadingDivider: ui.Rect{X: 134, Y: 40, W: 12, H: 760},
				pane:           ui.Rect{X: 140, Y: 40, W: 1060, H: 760},
			},
		},
		{
			name: "trailing open",
			in: func() Input {
				in := baseInput()
				in.Bar = macBar
				in.TrailingSidebarWidth = 320
				return in
			}(),
			want: want{
				trailing:        ui.Rect{X: 880, Y: 40, W: 320, H: 760},
				trailingDivider: ui.Rect{X: 874, Y: 40, W: 12, H: 760},
				pane:            ui.Rect{X: 0, Y: 40, W: 880, H: 760},
			},
		},
		{
			name: "both sidebars open",
			in: func() Input {
				in := baseInput()
				in.Bar = macBar
				in.PanelOpen = true
				in.PanelReveal = 280
				in.LeadingSidebarWidth = 280
				in.TrailingSidebarWidth = 320
				return in
			}(),
			want: want{
				leading:         ui.Rect{X: 0, Y: 40, W: 280, H: 760},
				leadingDivider:  ui.Rect{X: 274, Y: 40, W: 12, H: 760},
				trailing:        ui.Rect{X: 880, Y: 40, W: 320, H: 760},
				trailingDivider: ui.Rect{X: 874, Y: 40, W: 12, H: 760},
				pane:            ui.Rect{X: 280, Y: 40, W: 600, H: 760},
			},
		},
		{
			name: "divider hit width follows input",
			in: func() Input {
				in := baseInput()
				in.Bar = macBar
				in.PanelOpen = true
				in.PanelReveal = 280
				in.LeadingSidebarWidth = 280
				in.DividerHit = 20
				return in
			}(),
			want: want{
				leading:        ui.Rect{X: 0, Y: 40, W: 280, H: 760},
				leadingDivider: ui.Rect{X: 270, Y: 40, W: 20, H: 760},
				pane:           ui.Rect{X: 280, Y: 40, W: 920, H: 760},
			},
		},
		{
			name: "negative divider hit uses default",
			in: func() Input {
				in := baseInput()
				in.Bar = macBar
				in.PanelOpen = true
				in.PanelReveal = 280
				in.LeadingSidebarWidth = 280
				in.DividerHit = -20
				return in
			}(),
			want: want{
				leading:        ui.Rect{X: 0, Y: 40, W: 280, H: 760},
				leadingDivider: ui.Rect{X: 274, Y: 40, W: 12, H: 760},
				pane:           ui.Rect{X: 280, Y: 40, W: 920, H: 760},
			},
		},
		{
			name: "narrow window",
			in: func() Input {
				in := baseInput()
				in.WindowW = 200
				in.WindowH = 300
				in.Bar = macBar
				in.PanelOpen = true
				in.PanelReveal = 100
				in.LeadingSidebarWidth = 100
				in.TrailingSidebarWidth = 60
				return in
			}(),
			want: want{
				leading:         ui.Rect{X: 0, Y: 40, W: 100, H: 260},
				leadingDivider:  ui.Rect{X: 94, Y: 40, W: 12, H: 260},
				trailing:        ui.Rect{X: 140, Y: 40, W: 60, H: 260},
				trailingDivider: ui.Rect{X: 134, Y: 40, W: 12, H: 260},
				pane:            ui.Rect{X: 100, Y: 40, W: 40, H: 260},
			},
		},
		{
			name: "zero window",
			in: func() Input {
				in := baseInput()
				in.WindowW = 0
				in.WindowH = 0
				in.Bar = macBar
				in.PanelOpen = true
				in.PanelReveal = 100
				in.LeadingSidebarWidth = 100
				in.TrailingSidebarWidth = 60
				return in
			}(),
			want: want{pane: ui.Rect{X: 100, Y: 40, W: 0, H: 0}},
		},
		{
			name: "negative sizes are clamped",
			in: func() Input {
				in := baseInput()
				in.WindowW = -100
				in.WindowH = -100
				in.Bar = macBar
				in.LeadingSidebarWidth = -10
				in.TrailingSidebarWidth = -20
				return in
			}(),
			want: want{pane: ui.Rect{X: 0, Y: 40, W: 0, H: 0}},
		},
		{
			name: "band leaves no body",
			in: func() Input {
				in := baseInput()
				in.WindowW = 800
				in.WindowH = 40
				in.Bar = macBar
				in.PanelOpen = true
				in.PanelReveal = 100
				in.LeadingSidebarWidth = 100
				in.TrailingSidebarWidth = 50
				return in
			}(),
			want: want{pane: ui.Rect{X: 100, Y: 40, W: 650, H: 0}},
		},
		{
			name: "sidebars wider than window are clipped",
			in: func() Input {
				in := baseInput()
				in.WindowW = 200
				in.WindowH = 300
				in.Bar = macBar
				in.PanelOpen = true
				in.PanelReveal = 280
				in.LeadingSidebarWidth = 280
				in.TrailingSidebarWidth = 260
				return in
			}(),
			want: want{
				leading:         ui.Rect{X: 0, Y: 40, W: 200, H: 260},
				leadingDivider:  ui.Rect{X: 194, Y: 40, W: 12, H: 260},
				trailing:        ui.Rect{X: 0, Y: 40, W: 200, H: 260},
				trailingDivider: ui.Rect{X: 0, Y: 40, W: 12, H: 260},
				pane:            ui.Rect{X: 280, Y: 40, W: 0, H: 260},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := Compute(tt.in)
			checkInvariants(t, tt.in, out)

			rects := []struct {
				name string
				got  ui.Rect
				want ui.Rect
			}{
				{"LeadingSidebar", out.LeadingSidebar, tt.want.leading},
				{"LeadingDivider", out.LeadingDivider, tt.want.leadingDivider},
				{"TrailingSidebar", out.TrailingSidebar, tt.want.trailing},
				{"TrailingDivider", out.TrailingDivider, tt.want.trailingDivider},
				{"PaneArea", out.PaneArea, tt.want.pane},
			}
			for _, r := range rects {
				if !rectEqual(r.got, r.want) {
					t.Errorf("%s = %+v, want %+v", r.name, r.got, r.want)
				}
			}
		})
	}
}

func TestComputeTabsInside(t *testing.T) {
	in := baseInput()
	in.Bar = macBar
	in.TabsInside = true
	in.LeadingAppWidth = 120

	out := Compute(in)
	checkInvariants(t, in, out)

	if out.TabsVisible {
		t.Error("TabsVisible = true")
	}
	if out.Tabs != (ui.Rect{}) {
		t.Errorf("Tabs = %+v, want zero", out.Tabs)
	}
	near(t, "ContentLeading", out.ContentLeading, 78)
	near(t, "LeadingApp.W", out.LeadingApp.W, 120)
	// The band is now: lights, app slot, then free drag space.
	near(t, "LeadingApp right", out.LeadingApp.X+out.LeadingApp.W, 198)
	if len(out.Drag) != 1 {
		t.Fatalf("Drag = %+v, want one region", out.Drag)
	}
	near(t, "Drag.X", out.Drag[0].X, 198)
	near(t, "Drag.W", out.Drag[0].W, windowW-198)
}

func TestComputeNarrowWindow(t *testing.T) {
	tests := []struct {
		name string
		in   Input
	}{
		{
			name: "panel open",
			in: func() Input {
				in := baseInput()
				in.WindowW = 420
				in.Bar = windowsBar
				in.PanelOpen = true
				in.PanelReveal = 280
				in.LeadingSidebarWidth = 280
				in.TrailingAppWidth = 72
				in.InspectorOpen = true
				in.InspectorToggleWidth = 36
				return in
			}(),
		},
		{
			name: "no room at all",
			in: func() Input {
				in := baseInput()
				in.WindowW = 120
				in.Bar = windowsBar
				in.TrailingAppWidth = 96
				in.LeadingAppWidth = 96
				return in
			}(),
		},
		{
			name: "zero window",
			in: func() Input {
				in := baseInput()
				in.WindowW = 0
				in.WindowH = 0
				in.Bar = macBar
				return in
			}(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := Compute(tt.in)
			checkInvariants(t, tt.in, out)
			if out.MainArea.W < 0 || out.Tabs.W < 0 {
				t.Errorf("negative width: %+v %+v", out.MainArea, out.Tabs)
			}
		})
	}
}

func TestComputeDragRegions(t *testing.T) {
	tests := []struct {
		name string
		in   Input
		want []ui.Rect
	}{
		{
			name: "macOS panel open leaves the gap",
			in: func() Input {
				in := baseInput()
				in.Bar = macBar
				in.PanelOpen = true
				in.PanelReveal = 280
				in.LeadingSidebarWidth = 280
				in.TrailingAppWidth = 72
				return in
			}(),
			want: []ui.Rect{{X: 280, Y: 0, W: 8, H: bandMin}},
		},
		{
			name: "windows panel closed keeps the inset",
			in: func() Input {
				in := baseInput()
				in.Bar = windowsBar
				return in
			}(),
			want: []ui.Rect{{X: 0, Y: 0, W: 4, H: bandMin}},
		},
		{
			name: "fullscreen leaves only the canvas inset",
			in: func() Input {
				in := baseInput()
				in.Bar = fullscreenBar
				return in
			}(),
			want: []ui.Rect{{X: 0, Y: 0, W: 4, H: bandMin}},
		},
		{
			name: "tabs inside leaves the whole band",
			in: func() Input {
				in := baseInput()
				in.Bar = fullscreenBar
				in.TabsInside = true
				return in
			}(),
			want: []ui.Rect{{X: 0, Y: 0, W: windowW, H: bandMin}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := Compute(tt.in)
			checkInvariants(t, tt.in, out)
			if len(out.Drag) != len(tt.want) {
				t.Fatalf("Drag = %+v, want %+v", out.Drag, tt.want)
			}
			for i := range tt.want {
				if !rectEqual(out.Drag[i], tt.want[i]) {
					t.Errorf("Drag[%d] = %+v, want %+v", i, out.Drag[i], tt.want[i])
				}
			}
		})
	}
}

func TestComputeNegativeInputsAreClamped(t *testing.T) {
	in := baseInput()
	in.WindowW = -100
	in.WindowH = -100
	in.Bar = ui.TitleBar{Height: -10, Left: -20, Right: -30, ControlsLeft: -20, ControlsRight: -30}
	in.BandMin = -5
	in.PanelReveal = -40
	in.LeadingSidebarWidth = -10
	in.TrailingSidebarWidth = -10
	in.TabHeight = -30
	in.TabGap = -8
	in.CanvasInset = -4
	in.LeadingAppWidth = -10
	in.TrailingAppWidth = -10
	in.InspectorToggleWidth = -36
	in.ToggleInset = -8

	out := Compute(in)
	checkInvariants(t, in, out)
	near(t, "BandHeight", out.BandHeight, 0)
	near(t, "MainArea.W", out.MainArea.W, 0)
	near(t, "MainArea.H", out.MainArea.H, 0)
	near(t, "ContentLeading", out.ContentLeading, 0)
	near(t, "PanelToggleX", out.PanelToggleX, 0)
	if out.LeadingSystem != (ui.Rect{}) || out.TrailingSystem != (ui.Rect{}) {
		t.Errorf("negative bar produced system zones: %+v %+v", out.LeadingSystem, out.TrailingSystem)
	}
}
