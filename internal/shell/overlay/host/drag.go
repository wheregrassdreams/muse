package host

import (
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/shell/contract"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/layer"
)

// DragSurface is the window's overlay host as a drag layer's painting surface.
// It keeps the layer free of shell types: the layer says "show this ghost"
// and this adapter turns that into one LayerDrag entry that spans the window
// and takes no pointer.
//
// Create one per window beside the host and keep it for as long as the host
// lives:
//
//	overlays := overlayhost.New()
//	drag := draglayer.New(overlayhost.NewDragSurface(overlays))
type DragSurface struct {
	host *Host
}

var _ draglayer.Surface = (*DragSurface)(nil)

// NewDragSurface adapts h to draglayer.Surface. h may be bound after this
// call; ShowGhost reports the host's own error until Bind has run.
func NewDragSurface(h *Host) *DragSurface {
	return &DragSurface{host: h}
}

// ShowGhost opens the ghost on contract.LayerDrag. The panel spans the window
// so no band or scroll container can clip the ghost, and both the panel and
// its content ignore input: a ghost is a picture of the hand, not a target.
func (d *DragSurface) ShowGhost(g draglayer.Ghost) error {
	if d == nil || d.host == nil {
		return ErrNotBound
	}
	var size ui.Size
	if c := ui.Current(); c != nil {
		size = c.Size().Get()
	}
	return d.host.Open(Request{
		ID:    g.ID,
		Layer: contract.LayerDrag,
		// AtPoint with no offset and a window-sized panel pins the entry to
		// the window origin; the layer poses the ghost inside it.
		Placement: contract.Placement{Kind: contract.PlacementAtPoint},
		Size:      size,
		Focus:     contract.FocusNone,
		OnClose:   g.OnClose,
		Panel: func(panel ui.Element) {
			panel.IgnoreInput(true)
			if g.Content != nil {
				g.Content(panel)
			}
		},
	})
}

// HideGhost removes the ghost entry. It reports whether the entry was open.
func (d *DragSurface) HideGhost(id string) bool {
	if d == nil || d.host == nil {
		return false
	}
	return d.host.CloseEntry(id)
}
