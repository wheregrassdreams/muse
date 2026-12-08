package editor

import (
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/muse-editor/markdown/diagrams"
	media "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/blocks/media"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/navigationrail"
	hosting "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/hosting"
	markdownui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/markdown"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/zlayers"
)

const diagramPainterCacheLimit = 8

type diagramPainterCacheEntry struct {
	model   *diagrams.Model
	painter markdownui.Diagram
	used    uint64
}

// Render makes the production editor a generic pane content surface. The
// Editor remains the sole owner of its virtualized render and input state.
func (e *Editor) Render(ctx *ui.Context) {
	if e == nil || e.closed {
		return
	}
	e.View(ctx)
	viewport := e.ViewportBounds()
	bounds := ui.Rect{X: viewport.X, Y: viewport.Y, W: viewport.W, H: viewport.H}
	frame := e.HeadingRailSnapshot(navigationrail.ViewportSize{Width: bounds.W, Height: bounds.H})
	panel := navigationrail.Panel{
		Titles:      e.railPanelTitles,
		SidebarOpen: e.opts.OutlineInSidebar != nil && e.opts.OutlineInSidebar(),
		OpenSidebar: e.opts.OpenOutlineInSidebar,
		Jump:        e.JumpToHeadingOffset,
	}
	// The rail is page chrome, so it is drawn in the page's own clip box, not
	// in the window's overlay. View has just closed that box (it defers its
	// ClosePage), so reopen it for the rail with the same rect and radius:
	// OpenPage keys its boxes by rect+radius and hands back the box View
	// built, so the rail's rung lands under this page's header and is cut by
	// the card. The rail draws nothing outside the window layer's frame (a
	// component's own test), where OpenPage finds no root and Build falls
	// back to the single ui.Overlay it replaced.
	zlayers.OpenPage(ctx, bounds, e.opts.PageRadius)
	e.rail.Draw(ctx, bounds, frame, panel, e.HeadingRailPreview, func(revision uint64, offset int) {
		e.JumpToHeading(revision, offset)
	})
	zlayers.ClosePage()
	if frame, ok := e.InlineMathPreview(); ok {
		media.DrawInlineMathPreview(ctx, frame)
	}
}

// diagramVisual returns the bounded cached painter for a neutral diagram
// model. The UI renderer borrows this capability for the current frame.
func (e *Editor) diagramVisual(model *diagrams.Model) markdownui.Diagram {
	if model == nil {
		return markdownui.Diagram{}
	}
	e.diagramClock++
	for i := range e.diagrams {
		entry := &e.diagrams[i]
		if entry.model == model {
			entry.used = e.diagramClock
			return entry.painter
		}
	}
	painter := markdownui.DiagramFromModel(*model)
	if len(e.diagrams) < diagramPainterCacheLimit {
		e.diagrams = append(e.diagrams, diagramPainterCacheEntry{model: model, painter: painter, used: e.diagramClock})
		return painter
	}
	lru := 0
	for i := range e.diagrams {
		if e.diagrams[i].used < e.diagrams[lru].used {
			lru = i
		}
	}
	e.diagrams[lru] = diagramPainterCacheEntry{model: model, painter: painter, used: e.diagramClock}
	return painter
}

func (e *Editor) Close() {
	if e == nil || e.closed {
		return
	}
	e.closed = true
	if e.Session != nil {
		e.Session.DetachPresentation()
	}
	e.SetMathRenderer(nil)
	e.diagrams = nil
	e.rail.Reset()
	if e.opts.OnClose != nil {
		e.opts.OnClose()
	}
}

var _ hosting.Content = (*Editor)(nil)
