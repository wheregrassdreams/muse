// Package layout turns the window's title-bar numbers and the shell's
// sidebar state into rectangles. It is a pure function of its input: it reads
// no platform, no ui.Current and no feature state, so every platform and
// animation frame can be tested with a table.
//
// The model follows docs/mygo-v1-ui-architecture.md sections 9-19. The band is
// split from the outside in: native window controls first, then the app's own
// slots, then whatever is left for tabs and for dragging the window. Sidebars
// own the area below the band, and the caller passes their animated widths so
// a reveal does not have to rebuild anything per frame.
//
// The package has two layers. Compute is the window layer: the title band, the
// sidebar columns and the PaneArea they leave. ComputeContent (content.go) is the
// content layer below it: it takes PaneArea and the content's own numbers and returns
// the canvas, card, content and content-header rects. The layers are independent
// functions with separate inputs; Output is unchanged, and the workbench still
// composes its content geometry itself until it migrates to ComputeContent.
package layout

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// DefaultDividerHit is the divider hit width used when Input.DividerHit is
// zero or negative.
const DefaultDividerHit float32 = 12

// Input is one window state. Widths that animate (PanelReveal,
// LeadingSidebarWidth, TrailingSidebarWidth) are the values for this frame,
// not their targets.
type Input struct {
	WindowW, WindowH float32
	Bar              ui.TitleBar

	// BandMin is the app's chrome band, used when the platform reports no
	// title-bar height (ordinary title bars and full screen).
	BandMin float32

	// PanelOpen is the leading sidebar's target state. PanelReveal is its
	// animated width, 0..target; LeadingSidebarWidth/TrailingSidebarWidth are
	// the animated widths used below the band.
	PanelOpen                                 bool
	PanelReveal                               float32
	LeadingSidebarWidth, TrailingSidebarWidth float32

	// TabsInside moves the tab strip out of the band and into the main area's
	// header. False, the default, keeps tabs in the band.
	TabsInside                     bool
	TabHeight, TabGap, CanvasInset float32

	// LeadingAppWidth/TrailingAppWidth are the app's own title-band slots
	// (brand, toggles, menu). They sit inside the native controls.
	LeadingAppWidth, TrailingAppWidth float32

	// InspectorOpen reserves at least InspectorToggleWidth in the trailing app
	// slot so the toggle never lands under a caption button.
	InspectorOpen        bool
	InspectorToggleWidth float32

	// ToggleInset is the leading pixel of the panel toggle's box after the
	// panel edge (or the native controls when the panel is closed).
	ToggleInset float32

	// DividerHit is the hit width of a sidebar divider strip. Zero or a
	// negative value means DefaultDividerHit.
	DividerHit float32
}

// Output is the geometry of one frame. Zero rects mean "not shown".
type Output struct {
	// WindowW is the window width the input described: titlebar uses it for
	// the band instead of inferring it from right-edge rects.
	WindowW    float32
	BandHeight float32
	MainArea   ui.Rect

	// PaneArea is where PaneHost lays out its split tree. It is MainArea under
	// the name of its consumer, so a host never has to remember the mapping.
	PaneArea ui.Rect

	// LeadingSidebar/TrailingSidebar are the body-height columns owned by the
	// animated sidebar widths. Each is zero when that sidebar is closed (or
	// the body has no height), and its width is clipped to the window. When
	// both sidebars together are wider than the window they may overlap:
	// there is no room for both, and PaneArea is already zero.
	LeadingSidebar, TrailingSidebar ui.Rect

	// LeadingDivider/TrailingDivider are hit strips centred on each sidebar's
	// inner edge. A strip is DividerHit wide (12 unless DividerHit says
	// otherwise), spans the body height, and is zero when its sidebar is
	// closed. X is never negative; the width is never reduced.
	LeadingDivider, TrailingDivider ui.Rect

	// LeadingSystem/TrailingSystem are the native window-control clear zones:
	// nothing may paint or hit-test in them.
	LeadingSystem, TrailingSystem ui.Rect
	// LeadingApp/TrailingApp are the app-visible title-band slots.
	LeadingApp, TrailingApp ui.Rect

	Tabs        ui.Rect
	TabsVisible bool

	// Drag is the empty band left after controls, app slots and tabs. It is
	// returned as disjoint rects so a hit test never has to subtract twice.
	Drag []ui.Rect

	// ContentLeading is where the main content starts: the leading sidebar's
	// edge when the panel is open, the native controls' clear zone when it is
	// closed.
	ContentLeading float32
	// Trailing is the total right inset: native controls plus the trailing app
	// slot.
	Trailing float32

	// PanelToggleX is the leading edge of the panel toggle's box.
	PanelToggleX float32
}

// SystemLeading is the room the native controls take at the window's leading
// edge, clipped to the window: the first step Compute takes, exposed so a
// caller that keeps the band's slots out of that zone reads the same number
// instead of recomposing the clamp.
func SystemLeading(bar ui.TitleBar, windowW float32) float32 {
	return clamp(max(bar.Left, bar.ControlsLeft), 0, max(windowW, 0))
}

// Compute lays out the title band and the main area below it. It never panics
// on zero or negative sizes and never returns a negative width or height.
func Compute(in Input) Output {
	windowW := max(in.WindowW, 0)
	windowH := max(in.WindowH, 0)

	band := max(max(in.Bar.Height, in.BandMin), 0)

	// The native controls' occupied space and their actual boxes are separate
	// numbers; either may be the larger one, and both have to be cleared.
	systemLeading := SystemLeading(in.Bar, windowW)
	systemTrailing := clamp(max(in.Bar.Right, in.Bar.ControlsRight), 0, windowW)

	leadingSidebar := max(in.LeadingSidebarWidth, 0)
	trailingSidebar := max(in.TrailingSidebarWidth, 0)

	// The panel's leading edge, whichever animated number is further along.
	// During a reveal the two normally agree; taking the larger one keeps the
	// band from overwriting the panel if a caller only animates one of them.
	panelEdge := max(in.PanelReveal, leadingSidebar)

	out := Output{
		WindowW:    windowW,
		BandHeight: band,
		MainArea: ui.Rect{
			X: leadingSidebar,
			Y: band,
			W: max(windowW-leadingSidebar-trailingSidebar, 0),
			H: max(windowH-band, 0),
		},
		LeadingSystem:  bandRect(0, systemLeading, band),
		TrailingSystem: bandRect(windowW-systemTrailing, systemTrailing, band),
		ContentLeading: systemLeading,
	}
	out.PaneArea = out.MainArea

	// The sidebars own body-height columns, not band strips: the band still
	// spans the window. Their widths are the animated widths, clipped to the
	// window so a rect never starts at a negative coordinate.
	bodyH := max(windowH-band, 0)
	leadingColW := min(leadingSidebar, windowW)
	trailingColW := min(trailingSidebar, windowW)
	out.LeadingSidebar = bodyColumn(0, leadingColW, band, bodyH)
	out.TrailingSidebar = bodyColumn(windowW-trailingColW, trailingColW, band, bodyH)
	dividerHit := dividerHitWidth(in.DividerHit)
	if out.LeadingSidebar.W > 0 {
		out.LeadingDivider = dividerStrip(
			out.LeadingSidebar.X+out.LeadingSidebar.W,
			dividerHit, band, bodyH,
		)
	}
	if out.TrailingSidebar.W > 0 {
		out.TrailingDivider = dividerStrip(
			out.TrailingSidebar.X,
			dividerHit, band, bodyH,
		)
	}

	if in.PanelOpen {
		out.ContentLeading = panelEdge
	}

	out.LeadingApp = bandRect(
		systemLeading,
		max(panelEdge-systemLeading, 0),
		band,
	)
	if !in.PanelOpen {
		out.LeadingApp = bandRect(
			systemLeading,
			max(in.LeadingAppWidth, 0),
			band,
		)
	}

	// The inspector toggle lives in the trailing app slot. Reserving it here
	// keeps tabs and drag regions off the caption buttons as well as the
	// toggle.
	trailingAppW := max(in.TrailingAppWidth, 0)
	if in.InspectorOpen {
		trailingAppW = max(trailingAppW, max(in.InspectorToggleWidth, 0))
	}
	trailingAppW = min(trailingAppW, max(windowW-systemTrailing, 0))
	out.TrailingApp = bandRect(
		windowW-systemTrailing-trailingAppW,
		trailingAppW,
		band,
	)
	out.Trailing = systemTrailing + trailingAppW

	if !in.TabsInside {
		tabH := max(in.TabHeight, 0)
		tabRight := max(windowW-out.Trailing, 0)

		var tabX float32
		if in.PanelOpen {
			tabX = max(panelEdge, systemLeading) + max(in.TabGap, 0)
		} else {
			tabX = systemLeading + max(in.CanvasInset, 0)
		}
		// App slots are placed before tabs: a narrow window may leave the
		// strip no width, but it may never put it under a slot.
		tabX = max(tabX, out.LeadingApp.X+out.LeadingApp.W)

		out.Tabs = ui.Rect{
			X: tabX,
			Y: max((band-tabH)/2, 0),
			W: max(tabRight-tabX, 0),
			H: tabH,
		}
		out.TabsVisible = true
	} else {
		// Tabs are the main area's header now; the band keeps only controls,
		// app slots and drag space.
		out.Tabs = ui.Rect{}
		out.TabsVisible = false
	}

	if in.PanelOpen {
		out.PanelToggleX = panelEdge + max(in.ToggleInset, 0)
	} else {
		out.PanelToggleX = systemLeading + max(in.ToggleInset, 0)
	}
	out.PanelToggleX = max(out.PanelToggleX, 0)

	out.Drag = dragRegions(windowW, band, []ui.Rect{
		out.LeadingSystem,
		out.TrailingSystem,
		out.LeadingApp,
		out.TrailingApp,
		out.Tabs,
	})

	return out
}

// dragRegions returns the parts of [0,width] x [0,band] that no blocked rect
// covers. Blocked rects are clipped to the band, merged, and the gaps between
// them become full-height drag rects. It returns nil when nothing is free.
func dragRegions(width, band float32, blocked []ui.Rect) []ui.Rect {
	if width <= 0 || band <= 0 {
		return nil
	}

	type interval struct{ x0, x1 float32 }
	intervals := make([]interval, 0, len(blocked))
	for _, r := range blocked {
		if r.W <= 0 || r.H <= 0 {
			continue
		}
		x0 := clamp(r.X, 0, width)
		x1 := clamp(r.X+r.W, 0, width)
		if x1 <= x0 {
			continue
		}
		intervals = append(intervals, interval{x0, x1})
	}
	if len(intervals) == 0 {
		return []ui.Rect{{X: 0, Y: 0, W: width, H: band}}
	}

	// Insertion sort: the list is tiny and already roughly ordered.
	for i := 1; i < len(intervals); i++ {
		for j := i; j > 0 && intervals[j].x0 < intervals[j-1].x0; j-- {
			intervals[j], intervals[j-1] = intervals[j-1], intervals[j]
		}
	}

	var drag []ui.Rect
	cursor := float32(0)
	for _, iv := range intervals {
		if iv.x0 > cursor {
			drag = append(drag, ui.Rect{X: cursor, Y: 0, W: iv.x0 - cursor, H: band})
		}
		cursor = max(cursor, iv.x1)
	}
	if cursor < width {
		drag = append(drag, ui.Rect{X: cursor, Y: 0, W: width - cursor, H: band})
	}
	return drag
}

// bandRect returns a rect in the title band, empty when it has no area.
func bandRect(x, w, band float32) ui.Rect {
	w = max(w, 0)
	if w <= 0 || band <= 0 {
		return ui.Rect{}
	}
	return ui.Rect{X: max(x, 0), Y: 0, W: w, H: band}
}

// bodyColumn returns a body-height column, empty when it has no width or the
// body has no height.
func bodyColumn(x, w, band, bodyH float32) ui.Rect {
	if w <= 0 || bodyH <= 0 {
		return ui.Rect{}
	}
	return ui.Rect{X: max(x, 0), Y: band, W: w, H: bodyH}
}

// dividerHitWidth resolves the configured hit width, treating zero, negative
// and non-finite values as the default.
func dividerHitWidth(v float32) float32 {
	if v > 0 && v <= math.MaxFloat32 {
		return v
	}
	return DefaultDividerHit
}

// dividerStrip returns a body-height hit strip centred on edge. The width is
// always hit; X is clamped at zero so the strip never starts outside the
// window, which only shifts its centre when the sidebar covers the edge.
func dividerStrip(edge, hit, band, bodyH float32) ui.Rect {
	if edge < 0 || hit <= 0 || bodyH <= 0 {
		return ui.Rect{}
	}
	return ui.Rect{X: max(edge-hit/2, 0), Y: band, W: hit, H: bodyH}
}

func clamp(v, lo, hi float32) float32 {
	if hi < lo {
		hi = lo
	}
	return min(max(v, lo), hi)
}
