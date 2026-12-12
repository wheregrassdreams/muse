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
	c := ui.Current()
	if pane, ok := node.Leaf(); ok {
		paneID := pane.ID
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		paneContext := c.Key(paneUIKey{tab: tabID, pane: paneID})
		// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
		ui.Box(paneContext).Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown && dispatch != nil {
				dispatch(Action{Kind: FocusPane, TabID: tabID, PaneID: paneID})
			}
			return false
		}).Children(func() { renderPane(host, hosting.PaneID(paneID)) })
		return
	}
	if !node.IsSplit() {
		return
	}
	split := node.Split
	// The durable workspace model is authoritative. The toolkit mutates this
	// frame-local value while dragging and the typed action writes it back.
	percent := float32(split.Ratio * 100)
	firstPath, nextPath := path+"/first", path+"/next"
	first := func() { p.renderNode(tabID, firstPath, split.First, host, renderPane, dispatch) }
	next := func() { p.renderNode(tabID, nextPath, split.Next, host, renderPane, dispatch) }
	splitContext := c.Key(splitUIKey{tab: tabID, path: path})
	var element ui.Element
	if split.Axis == workspace.Vertical {
		// TODO(mygo 1.0): ui.SplitVerticalPercent takes a signal in 1.0, not a pointer: keep percent in a *ui.Signal and pass it
		element = ui.SplitVerticalPercent(splitContext, &percent, first, next)
	} else {
		// TODO(mygo 1.0): ui.SplitPercent takes a signal in 1.0, not a pointer: keep percent in a *ui.Signal and pass it
		element = ui.SplitPercent(splitContext, &percent, first, next)
	}
	// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
	element.Grow(1).MinWidth(0).MinHeight(0)
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if element.Changed() && dispatch != nil {
		dispatch(Action{Kind: SplitRatioChanged, TabID: tabID, SplitPath: path, Ratio: float64(percent) / 100})
	}
}

type paneUIKey struct {
	tab  workspace.TabID
	pane workspace.PaneID
}

type splitUIKey struct {
	tab  workspace.TabID
	path string
}
