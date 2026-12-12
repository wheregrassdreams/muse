// Package workspaceui projects tab/split state onto MyGo and coordinates the
// lifecycle of content slots hosted in workspace panes.
package workspaceui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	hosting "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	"github.com/wheregrassdreams/tarn/workspace"
)

type ActionKind uint8

const (
	FocusPane ActionKind = iota
	SplitRatioChanged
)

type Action struct {
	Kind      ActionKind
	TabID     workspace.TabID
	PaneID    workspace.PaneID
	SplitPath string
	Ratio     float64
}

type presenter struct{}

func newPresenter() *presenter { return &presenter{} }

// Render shows the active tab's full split tree. Each leaf delegates its
// content to renderPane; the presenter never inspects the content state.
func (p *presenter) Render(

	state workspace.State,
	host hosting.HostID,
	renderPane func(hosting.HostID, hosting.PaneID),
	dispatch func(Action),
) {
	if p == nil || renderPane == nil || state.ActiveTab == "" {
		return
	}
	var active *workspace.Tab
	for i := range state.Tabs {
		if state.Tabs[i].ID == state.ActiveTab {
			active = &state.Tabs[i]
			break
		}
	}
	if active == nil {
		return
	}
	p.renderNode(state.ActiveTab, "root", active.Layout, host, renderPane, dispatch)
}

func (p *presenter) renderNode(

	tabID workspace.TabID,
	path string,
	node workspace.LayoutNode,
	host hosting.HostID,
	renderPane func(hosting.HostID, hosting.PaneID),
	dispatch func(Action),
) {
	if pane, ok := node.Leaf(); ok {
		paneID := pane.ID
		ui.Box().Key(paneUIKey{tab: tabID, pane: paneID}).
			Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).
			OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind == ui.PointerPress && dispatch != nil {
					dispatch(Action{Kind: FocusPane, TabID: tabID, PaneID: paneID})
				}
			}).
			Children(func() { renderPane(host, hosting.PaneID(paneID)) })
		return
	}
	if !node.IsSplit() {
		return
	}
	split := node.Split
	// The durable workspace model is authoritative. The toolkit mutates this
	// view's signal while dragging and the typed action writes it back.
	percent := ui.NewSignal(float32(split.Ratio * 100))
	firstPath, nextPath := path+"/first", path+"/next"
	first := func() { p.renderNode(tabID, firstPath, split.First, host, renderPane, dispatch) }
	next := func() { p.renderNode(tabID, nextPath, split.Next, host, renderPane, dispatch) }
	var element *ui.SplitElement
	if split.Axis == workspace.Vertical {
		element = ui.SplitVerticalPercent(percent, first, next)
	} else {
		element = ui.SplitPercent(percent, first, next)
	}
	element.Key(splitUIKey{tab: tabID, path: path}).
		Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).
		OnChange(func() {
			if dispatch != nil {
				dispatch(Action{Kind: SplitRatioChanged, TabID: tabID, SplitPath: path, Ratio: float64(percent.Peek()) / 100})
			}
		})
}

type paneUIKey struct {
	tab  workspace.TabID
	pane workspace.PaneID
}

type splitUIKey struct {
	tab  workspace.TabID
	path string
}
