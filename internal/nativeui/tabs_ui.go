package nativeui

import (
	"github.com/egoist/mygo/ui"

	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	noteeditor "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/surface"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/tabs"
	"github.com/wheregrassdreams/tarn/internal/theme"
	"github.com/wheregrassdreams/tarn/internal/workspace"
)

// renderTabsBar projects the durable workspace tabs onto the frame's strip.
// Card mode keeps the document header inside the card; flat mode moves
// history, info and the document menu into this strip.
func (a *App) renderTabsBar(c *ui.Context) { a.renderTabsBarFor(c, a.viewing) }

// renderTabsBarFor draws the strip a window shows. The tabs are the shared
// workspace's, but the active one is the window's own: a torn-out note keeps
// its pill in the source strip and highlights it in its own window.
func (a *App) renderTabsBarFor(c *ui.Context, session *windowSession) {
	if a == nil || c == nil {
		return
	}
	home := a.homeVisible && session == nil
	flat := a.flat && !home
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
	if session != nil {
		activeID = session.tab
	}
	dirty := false
	if !home && activeID != "" {
		dirty = a.documentSnapshotFor(session).Dirty
	}
	history := a.historyFor(session)
	model := tabs.ViewModel{
		Mode: mode, Style: style, HomeActive: home,
		// Style experiment: the strip is tabs only. Home stays a rail
		// destination, so the pill no longer takes the first slot.
		ShowHome: false, ShowHistory: flat && a.tabsInside,
		CanBack:    history != nil && history.CanMove(-1),
		CanForward: history != nil && history.CanMove(1),
		ShowInfo:   flat && a.tabsInside, ShowMore: flat && a.tabsInside,
		Scroll: &a.tabsScroll,
		Drag:   &a.tabsDrag,
		// The strip's own motion memory rides with the reorder state, which
		// this window already hands it every frame.
		Motion:  &a.tabsDrag.Motion,
		Press:   &a.tabPress,
		Pressed: &a.tabPressed,
		Hover:   &a.tabHover,
		Join:    &a.tabJoin,
		// The card and the tooltip are two channels for the same answer, so
		// only the one the user chose shows: no tip while the card is enabled.
		HideTooltip: a.tabPreviewCardEnabled(),
		// Window controls drawn by the platform sit outside the strip; the bar
		// must not pad a second time next to them.
		RightInset: c.TitleBar().Right,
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
		path, absolute := "", ""
		if panes := tab.Panes(); len(panes) > 0 {
			absolute = panes[0].Document.Path
			if relative, ok := a.vaultRelativePath(absolute); ok {
				path = relative
			}
		}
		var thumb *ui.Bitmap
		// The registered type answers both questions: its ID labels the tab,
		// and IsMedia says whether the body is the file's own content rather
		// than the editor's. The strip must not re-derive that from the
		// surface field, or a type that changes how it opens would still draw
		// an image tab.
		typeID, isImage := tabTypeFacts(absolute)
		if isImage {
			thumb = a.thumbnailFor(absolute)
		}
		model.Tabs = append(model.Tabs, tabs.Tab{
			ID: string(tab.ID), Title: a.tabTitle(tab),
			Active: !home && tab.ID == activeID,
			Dirty:  dirty && tab.ID == activeID,
			Path:   path, Type: typeID, Image: isImage, Thumbnail: thumb,
		})
	}
	if flat && a.tabsInside {
		model.MoreItems = a.tabMoreItems(activeID)
	}
	// The strip fills Hover and Pressed while it draws; clear them whole, so a
	// pill that stopped hovering or a press that ended cannot survive as a
	// stale id after the frame that reported it.
	a.tabHover, a.tabPressed = tabs.Hover{}, tabs.Pressed{}
	tabs.Render(c, model, func(action tabs.Action) {
		switch action.Kind {
		case tabs.Activate:
			// The click speaks for the pill: a card describing where it goes
			// would arrive after the jump it describes.
			a.tabPreview.muted = action.TabID
			a.tabPreview.mutedSeen = c.Now()
			// A click on a pill moves that window's tab, not the shared
			// workspace's: the source window keeps the tab it was showing.
			if session != nil {
				a.showSessionTab(session, workspace.TabID(action.TabID))
				return
			}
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
			// The pill stays in this strip and the note opens in a window of
			// its own: the same workspace, viewed twice.
			a.openTabWindow(workspace.TabID(action.TabID), action.Path)
		case tabs.New:
			if a.root != "" {
				a.newFileIn(a.activeDirectory())
			} else {
				a.newDoc()
			}
		case tabs.Home:
			a.showHome()
		case tabs.Back:
			a.withSession(session, func() { a.navigateDocumentHistory(-1) })
		case tabs.Forward:
			a.withSession(session, func() { a.navigateDocumentHistory(1) })
		case tabs.Info:
			a.withSession(session, func() {
				a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderOpenProperties})
			})
		case tabs.More:
			a.withSession(session, func() { a.dispatchTabMore(action.ItemID, activeID) })
		}
	})
	// The card lives after the strip so it can sit over the page below it, and
	// follows the hover the strip reported while drawing.
	a.updateTabPress(c)
	a.updateTabPreview(c)
	ui.Overlay(c, func() { a.renderTabPreview(c) })
}

// tabTypeFacts resolves what the strip draws about a tab's document: the
// registered type's ID and whether its body opens on the media surface. A path
// no type claims has no type and is not media; IsMedia owns the answer so the
// strip cannot drift from the surface the composition root opens.
func tabTypeFacts(absolute string) (typeID string, isImage bool) {
	if absolute == "" {
		return "", false
	}
	tp := doctypes.TypeOfPath(absolute)
	if tp == nil {
		return "", false
	}
	return tp.ID, tp.IsMedia()
}

// tabMoreItems is the strip's document menu. Save and export belong to a note
// the editor can write; an image tab has no editor, so those items are absent
// rather than disabled: a greyed Save would still say the picture could be
// saved. The document actions a picture does have — its path, its properties,
// the collection home and close — stay.
func (a *App) tabMoreItems(activeTab workspace.TabID) []tabs.MenuItem {
	items := make([]tabs.MenuItem, 0, 8)
	if !a.imageDocumentOpen() {
		items = append(items,
			tabs.MenuItem{ID: "save", Label: i18n.MenuSave(), Enabled: true},
			tabs.MenuItem{ID: "export-md", Label: i18n.DocumentExportMarkdown(), Enabled: true},
			tabs.MenuItem{ID: "export-html", Label: i18n.DocumentExportHTML(), Enabled: true},
			tabs.MenuItem{ID: "export-pdf", Label: i18n.DocumentExportPDF(), Enabled: true},
		)
	}
	return append(items,
		tabs.MenuItem{ID: "copy-path", Label: i18n.DocumentCopyPathMenu(), Enabled: true},
		tabs.MenuItem{ID: "properties", Label: i18n.DocumentInfo(), Enabled: true},
		tabs.MenuItem{ID: "home", Label: i18n.CollectionHome(), Enabled: true},
		tabs.MenuItem{ID: "close", Label: i18n.CommonClose(), Enabled: activeTab != ""},
	)
}

// noteOnlyTabMenuItem reports the strip menu items that describe writing a
// note. The image filter above should already have kept them out; this guard
// keeps a stale menu or a direct caller from reaching one anyway.
func noteOnlyTabMenuItem(item string) bool {
	switch item {
	case "save", "export-md", "export-html", "export-pdf":
		return true
	}
	return false
}

// dispatchTabMore runs one item of the strip's document menu for the window
// that drew it: withSession has already pointed the app at that window's pane.
func (a *App) dispatchTabMore(item string, activeTab workspace.TabID) {
	if a.imageDocumentOpen() && noteOnlyTabMenuItem(item) {
		return
	}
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
		if activeTab != "" {
			a.closeTab(activeTab)
		}
	}
}
