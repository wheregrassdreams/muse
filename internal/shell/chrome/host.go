package chrome

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/contract"
	"github.com/wheregrassdreams/tarn/internal/shell/layout"
	"github.com/wheregrassdreams/tarn/internal/shell/titlebar"
)

// Host is one window's retained title band: the ChromeHost of the model in
// docs/mygo-v1-ui-architecture.md §20.6. The package-level Render and
// RenderSlots stay as one-off helpers; a window owns a Host instead, so the
// band's geometry, the slots inside it, the tab strip's box and the area other
// hosts must avoid are all read from one place.
//
// The host owns placement only. A slot paints its own content and the tab
// renderer paints its own pills; no feature state, no feature type and no
// second geometry engine enters here. Every rect comes from
// layout.Compute through the existing Inputs.Compute, so the host cannot
// disagree with the pure layout, and the tab strip, sidebar and page content
// stay with their own hosts.
//
// All methods run on the window's UI thread; a Host has no lock, like the
// overlay host. Create one per window with New.
type Host struct {
	in                Inputs
	leading, trailing []contract.Slot
	tabs              func(ui.Rect)
	// rev wakes the band when the caller replaces the slot lists or the tab
	// renderer. The inputs' readers wake it by themselves, which is why this
	// one signal is read inside the same Dynamic: the band is one retained
	// subtree and follows both kinds of change in place.
	rev *ui.Signal[uint64]
}

// New makes a window's chrome host over the readers it should follow. It does
// not read them yet: Render does, once per view run.
func New(in Inputs) *Host {
	return &Host{in: in, rev: ui.NewSignal[uint64](0)}
}

// SetSlots replaces the two slot lists. The slices are kept, not copied: the
// app owns them, as it owns the views they close over. A window normally sets
// them once before its first Render; calling it later wakes the band and
// re-places the slots without remaking the window or any content beside it.
func (h *Host) SetSlots(leading, trailing []contract.Slot) {
	if h == nil {
		return
	}
	h.leading, h.trailing = leading, trailing
	h.touch()
}

// SetTabs sets the tab strip's renderer. It receives the strip rect the host
// computed, untouched, and is not called at all while the tabs are docked in
// the page header (Geometry().TabsVisible false).
func (h *Host) SetTabs(view func(ui.Rect)) {
	if h == nil {
		return
	}
	h.tabs = view
	h.touch()
}

// Render makes the band and keeps it: the background, the window-drag
// regions, the leading and trailing slots and the tab strip, every one of
// them placed by Geometry. It installs one Dynamic, so call it once per
// window view run; afterwards the band re-runs only when a reader it reads
// changes, and a frame that changes nothing invokes no slot and no tab
// renderer. That is what makes the band retained instead of rebuilt each
// frame.
func (h *Host) Render() {
	if h == nil {
		return
	}
	ui.Dynamic(func() {
		h.followRevision()
		titlebar.Render(titlebar.Model{
			Geometry:   h.Geometry(),
			Leading:    h.leading,
			Trailing:   h.trailing,
			Tabs:       h.tabs,
			Background: h.in.Background,
		})
	})
}

// RenderSlots is Render without the band: it places the same slots in the
// same rects and hands the same tab strip its box, for a workbench that still
// paints its own band surface. It follows the same readers and is retained
// the same way.
func (h *Host) RenderSlots() {
	if h == nil {
		return
	}
	ui.Dynamic(func() {
		h.followRevision()
		titlebar.RenderSlots(h.Geometry(), h.leading, h.trailing, h.tabs)
	})
}

// Geometry is the band for the readers' current values. It is the same
// layout.Output the package-level helpers draw, so a Host and a bare Render
// can never hold different numbers.
func (h *Host) Geometry() layout.Output {
	if h == nil {
		return layout.Output{}
	}
	return h.in.Compute()
}

// TabsRect is the tab strip's box for the current dock, exactly
// Geometry().Tabs. It is the zero rect while the tabs are docked in the page
// header. The host returns the box rather than the tab content so a tab strip
// can be a separately retained view that only receives its rect.
func (h *Host) TabsRect() ui.Rect {
	return h.Geometry().Tabs
}

// Avoid is the band's forbidden area for anything a window floats above it:
// the native controls' clear zones and the band itself. An overlay host
// passes it as its request's avoid list, so a menu or palette never covers a
// traffic light or a caption button. The band rect spans the window and so
// already contains the two system zones; they are listed as well because a
// caller that only subtracts control areas must not have to rebuild them, and
// because a platform may report a clear zone wider than the band's own paint.
func (h *Host) Avoid() []ui.Rect {
	if h == nil {
		return nil
	}
	g := h.Geometry()
	avoid := make([]ui.Rect, 0, 3)
	for _, zone := range []ui.Rect{g.LeadingSystem, g.TrailingSystem} {
		if !zone.Empty() {
			avoid = append(avoid, zone)
		}
	}
	if g.WindowW > 0 && g.BandHeight > 0 {
		avoid = append(avoid, ui.Rect{X: 0, Y: 0, W: g.WindowW, H: g.BandHeight})
	}
	return avoid
}

// followRevision is read inside the band's Dynamic, so SetSlots and SetTabs
// re-run the band in place. A host without a revision signal (only a nil or
// hand-made value) still follows the inputs' readers.
func (h *Host) followRevision() {
	if h.rev != nil {
		h.rev.Get()
	}
}

func (h *Host) touch() {
	if h.rev != nil {
		h.rev.Set(h.rev.Peek() + 1)
	}
}
