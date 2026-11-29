package nativeui

import (
	"github.com/egoist/mygo/ui"

	"muse/locales"
	noteeditor "muse/nativeui/workbench/features/editor/surface"
	"muse/nativeui/workbench/features/tabs"
	"muse/theme"
	"muse/workspace"
)

// renderTabsBar projects the durable workspace tabs onto the global tab strip.
// Card mode keeps the document header inside the card; flat mode moves
// history, info and the document menu into this strip.
func (a *App) renderTabsBar(c *ui.Context) {
	if a == nil || c == nil {
		return
	}
	flat := a.flat && !a.homeVisible
	strip := flat && !a.tabsInside
	mode := tabs.Card
	style := tabs.Floating
	switch {
	case strip:
		mode, style = tabs.Strip, tabs.Chrome
	case flat:
		mode, style = tabs.Flat, tabs.Inline
	case a.tabsInside:
		style = tabs.Inline
	}
	activeID := a.workspaceState.ActiveTab
	dirty := false
	if !a.homeVisible && activeID != "" {
		dirty = a.documentSnapshot().Dirty
	}
	model := tabs.ViewModel{
		Mode: mode, Style: style, HomeActive: a.homeVisible,
		ShowHome: !flat, ShowHistory: flat && a.tabsInside,
		CanBack:    a.navigationHistory != nil && a.navigationHistory.CanMove(-1),
		CanForward: a.navigationHistory != nil && a.navigationHistory.CanMove(1),
		ShowInfo:   flat && a.tabsInside, ShowMore: flat && a.tabsInside,
		Scroll: &a.tabsScroll,
		Drag:   &a.tabsDrag,
	}
	switch style {
	case tabs.Chrome:
		model.Surface = theme.Chrome(c.Theme().Dark)
	case tabs.Inline:
		model.Surface = theme.Paper(c.Theme().Dark)
	default:
		model.Surface = theme.Canvas(c.Theme().Dark)
	}
	for _, tab := range a.workspaceState.Tabs {
		path := ""
		if panes := tab.Panes(); len(panes) > 0 {
			if relative, ok := a.vaultRelativePath(panes[0].Document.Path); ok {
				path = relative
			}
		}
		model.Tabs = append(model.Tabs, tabs.Tab{
			ID: string(tab.ID), Title: a.tabTitle(tab),
			Active: !a.homeVisible && tab.ID == activeID,
			Dirty:  dirty && tab.ID == activeID,
			Path:   path,
		})
	}
	if flat && a.tabsInside {
		model.MoreItems = []tabs.MenuItem{
			{ID: "save", Label: locales.MenuSave(), Enabled: true},
			{ID: "export-md", Label: locales.DocumentExportMarkdown(), Enabled: true},
			{ID: "export-html", Label: locales.DocumentExportHTML(), Enabled: true},
			{ID: "export-pdf", Label: locales.DocumentExportPDF(), Enabled: true},
			{ID: "copy-path", Label: locales.DocumentCopyPathMenu(), Enabled: true},
			{ID: "properties", Label: locales.DocumentInfo(), Enabled: true},
			{ID: "home", Label: locales.CollectionHome(), Enabled: true},
			{ID: "close", Label: locales.CommonClose(), Enabled: activeID != ""},
		}
	}
	tabs.Render(c, model, func(action tabs.Action) {
		switch action.Kind {
		case tabs.Activate:
			a.activateTab(workspace.TabID(action.TabID))
		case tabs.Close:
			a.closeTab(workspace.TabID(action.TabID))
		case tabs.CloseOthers:
			a.closeOtherTabs(workspace.TabID(action.TabID))
		case tabs.CopyPath:
			a.copyVaultPath(action.Path)
		case tabs.CopyLink:
			a.copyVaultLink(action.Path, action.Label)
		case tabs.Reveal:
			a.revealInSidebar(action.Path)
		case tabs.MoveTab:
			if a.workspaceSession == nil {
				return
			}
			if err := a.workspaceSession.MoveTab(workspace.TabID(action.TabID), action.Index); err != nil {
				return
			}
			a.workspaceState = a.workspaceSession.Snapshot()
			if a.workspaceRestorer != nil {
				_ = a.workspaceRestorer.Persist(a.workspaceState)
			}
			a.invalidate()
		case tabs.OpenPath:
			if absolute, ok := a.absoluteVaultPath(action.Path); ok {
				a.openNoteInTab(absolute)
			}
		case tabs.OpenInNewWindow:
			// The shell owns one OS window (shell.Runtime.openWindow reuses
			// it) and this App is all of that window's state. A second window
			// over the same App would draw the same workspace twice, so the
			// intent stops here until a window gets an App of its own.
			_ = action.Path
		case tabs.New:
			if a.root != "" {
				a.newFileIn(a.activeDirectory())
			} else {
				a.newDoc()
			}
		case tabs.Home:
			a.showHome()
		case tabs.Back:
			a.navigateDocumentHistory(-1)
		case tabs.Forward:
			a.navigateDocumentHistory(1)
		case tabs.Info:
			a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderOpenProperties})
		case tabs.More:
			a.dispatchTabMore(action.ItemID)
		}
	})
}

func (a *App) dispatchTabMore(item string) {
	switch item {
	case "save":
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderSave})
	case "export-md":
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderExportMarkdown})
	case "export-html":
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderExportHTML})
	case "export-pdf":
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderExportPDF})
	case "copy-path":
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderCopyPath})
	case "properties":
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderOpenProperties})
	case "home":
		a.showHome()
	case "close":
		if a.workspaceState.ActiveTab != "" {
			a.closeTab(a.workspaceState.ActiveTab)
		}
	}
}
