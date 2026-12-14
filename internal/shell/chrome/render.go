// Title band rendering paints the title band and the app slots inside it.
//
// It knows only geometry and slots: the band, the native-control clear zones,
// the app slot zones, the tab strip and the drag regions all arrive in a
// layout.Output, and every item is a contract.Slot whose View paints inside
// the rect it is given. The package imports no feature and no editor, and it
// reads no ui.Current: theme colors and window state stay with the caller,
// which passes the band color in Model.Background.
//
// RenderBand draws the band children in document order: the band background, the
// window-drag boxes, the leading slots, the trailing slots and finally the tab
// strip. There is no z-index. Drag boxes are drawn before the slots so that a
// slot which legitimately overlaps an empty band region still wins the
// pointer; with layout.Compute the regions are disjoint anyway.
package chrome

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/contract"
	"github.com/wheregrassdreams/tarn/internal/shell/layout"
)

// Model is one frame of the title band. Geometry owns every rectangle; the
// slots only paint, and Tabs receives the tab strip rect untouched.
//
// Background fills the band. The zero color paints nothing, so a caller that
// wants the window material to show through can leave it unset; a caller that
// wants chrome supplies its own color.
type Model struct {
	Geometry   layout.Output
	Leading    []contract.Slot
	Trailing   []contract.Slot
	Tabs       func(rect ui.Rect)
	Background style.Color
}

// RenderBand draws the title band described by m.
//
// Leading slots are placed left to right inside Geometry.LeadingApp and
// trailing slots right to left inside Geometry.TrailingApp. Fixed slots take
// their width, flex slots share what is left between Min and Max, and a slot
// that does not fit is skipped rather than overflowing the zone or another
// slot. System-control zones are never allocated to app slots and never
// receive a drag handle.
func RenderBand(m Model) {
	bandHeight := m.Geometry.BandHeight
	width := bandWidth(m.Geometry)
	if bandHeight <= 0 || width <= 0 {
		return
	}

	background := m.Background
	if !background.IsSet() {
		background = style.Transparent
	}

	band := ui.Rect{X: 0, Y: 0, W: width, H: bandHeight}
	ui.Box().
		Style(append(rectStyle(band), style.Background(background))...).
		// The band itself is only a background and a parent: presses travel
		// through it to the main area, while the drag boxes and slots inside
		// still take their own.
		PassThrough(true).
		Children(func() {
			for _, r := range m.Geometry.Drag {
				if r.W <= 0 || r.H <= 0 {
					continue
				}
				ui.Box().Style(rectStyle(r)...).DragWindow()
			}

			RenderBandSlots(m.Geometry, m.Leading, m.Trailing, m.Tabs)
		})
}

// renderSlots allocates slots inside zone and calls each View with its final
// rect. fromRight places the first slot at the zone's right edge and walks
// left, which is how the trailing app zone is ordered.
func renderSlots(slots []contract.Slot, zone ui.Rect, fromRight bool) {
	if zone.W <= 0 || zone.H <= 0 {
		return
	}

	widths := measureSlots(slots, zone.W)
	cursor := zone.X
	if fromRight {
		cursor = zone.X + zone.W
	}
	remaining := zone.W

	for i, slot := range slots {
		if slot.View == nil {
			continue
		}
		w := widths[i]
		if w > remaining {
			w = remaining
		}
		if w <= 0 {
			continue
		}

		var r ui.Rect
		if fromRight {
			cursor -= w
			r = ui.Rect{X: cursor, Y: zone.Y, W: w, H: zone.H}
		} else {
			r = ui.Rect{X: cursor, Y: zone.Y, W: w, H: zone.H}
			cursor += w
		}
		remaining -= w
		slot.View(r)
	}
}

// measureSlots returns the width each slot asks for inside avail. Fixed slots
// reserve their width first; flex slots then share what remains, held between
// Min and Max. Widths are computed in slot order so that placement can walk
// the same order and never cross a neighbour.
func measureSlots(slots []contract.Slot, avail float32) []float32 {
	widths := make([]float32, len(slots))
	flex := make([]int, 0, len(slots))
	var fixedTotal float32

	for i, slot := range slots {
		if slot.View == nil {
			continue
		}
		if slot.Size.Flex {
			flex = append(flex, i)
			continue
		}
		w := max(slot.Size.Fixed, 0)
		widths[i] = w
		fixedTotal += w
	}
	if len(flex) == 0 {
		return widths
	}

	remaining := max(avail-fixedTotal, 0)
	mins := make([]float32, len(flex))
	maxs := make([]float32, len(flex))
	var minTotal float32
	for k, i := range flex {
		lo := max(slots[i].Size.Min, 0)
		hi := slots[i].Size.Max
		if hi <= 0 {
			// No upper bound: the flex slot may take all the room left.
			hi = float32(math.Inf(1))
		} else {
			hi = max(hi, lo)
		}
		mins[k], maxs[k] = lo, hi
		minTotal += lo
	}

	if minTotal > remaining {
		// The minimums do not fit. Share the room proportionally rather than
		// letting early slots take everything and later ones overlap.
		if minTotal <= 0 {
			share := remaining / float32(len(flex))
			for _, i := range flex {
				widths[i] = share
			}
			return widths
		}
		scale := remaining / minTotal
		for k, i := range flex {
			widths[i] = mins[k] * scale
		}
		return widths
	}

	for k, i := range flex {
		widths[i] = mins[k]
	}
	extra := remaining - minTotal
	for extra > 1e-4 {
		active := 0
		for k, i := range flex {
			if widths[i] < maxs[k]-1e-4 {
				active++
			}
		}
		if active == 0 {
			break
		}
		share := extra / float32(active)
		if share <= 0 {
			break
		}
		progressed := false
		for k, i := range flex {
			room := maxs[k] - widths[i]
			if room <= 1e-4 {
				continue
			}
			add := min(min(share, room), extra)
			if add <= 0 {
				continue
			}
			widths[i] += add
			extra -= add
			progressed = true
			if extra <= 1e-4 {
				break
			}
		}
		if !progressed {
			break
		}
	}
	return widths
}

// bandWidth returns the window width the band must span. layout.Output does
// not carry the window width, so it is recovered from the band's own right
// edges: the trailing system zone reaches the edge when it exists, else the
// trailing app zone does, else the tab strip plus the trailing inset does.
// With no right-edge rect (tabs are inside, no trailing slots), the drag
// regions and finally the main area give the best available edge.
func bandWidth(o layout.Output) float32 {
	if o.TrailingSystem.W > 0 {
		return o.TrailingSystem.X + o.TrailingSystem.W
	}
	if o.TrailingApp.W > 0 {
		return o.TrailingApp.X + o.TrailingApp.W
	}
	if o.TabsVisible && o.Tabs.W > 0 {
		return o.Tabs.X + o.Tabs.W + o.Trailing
	}

	right := o.MainArea.X + o.MainArea.W
	for _, r := range o.Drag {
		if r.W > 0 {
			right = max(right, r.X+r.W)
		}
	}
	return max(right, 0)
}

// rectStyle places r absolutely inside its parent.
func rectStyle(r ui.Rect) []style.Attr {
	return []style.Attr{
		style.Position(style.Absolute),
		style.Left(r.X),
		style.Top(r.Y),
		style.Width(r.W),
		style.Height(r.H),
	}
}

// RenderBandSlots paints only the app slots and the tab strip, without the band
// background or the window-drag boxes. A host that already draws its own band
// uses this to hand placement to the framework without painting a second
// band.
func RenderBandSlots(g layout.Output, leading, trailing []contract.Slot, tabs func(ui.Rect)) {
	renderSlots(leading, g.LeadingApp, false)
	renderSlots(trailing, g.TrailingApp, true)
	if g.TabsVisible && g.Tabs.W > 0 && tabs != nil {
		tabs(g.Tabs)
	}
}
