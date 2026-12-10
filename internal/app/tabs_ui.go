package app

import (
	"github.com/egoist/mygo/ui"

	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/internal/app/tabs"
	noteeditor "github.com/wheregrassdreams/tarn/internal/editor/surface"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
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
			a.persistWorkspace(a.workspaceState)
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

// tabMenuAction is one command of the strip's document menu. The id is the
// string the menu reports back, so rendering, filtering and dispatch all read
// the same row instead of three parallel lists.
type tabMenuAction uint8

const (
	tabMenuInvalid tabMenuAction = iota
	tabMenuSave
	tabMenuExportMarkdown
	tabMenuExportHTML
	tabMenuExportPDF
	tabMenuCopyPath
	tabMenuProperties
	tabMenuHome
	tabMenuClose
)

type tabMenuItem struct {
	action   tabMenuAction
	id       string
	label    func() string
	noteOnly bool
}

// tabMenuItems is the strip's document menu, in order. noteOnly marks the
// commands that write a note: an image tab has no editor, so they are absent.
var tabMenuItems = [...]tabMenuItem{
	{action: tabMenuSave, id: "save", label: i18n.MenuSave, noteOnly: true},
	{action: tabMenuExportMarkdown, id: "export-md", label: i18n.DocumentExportMarkdown, noteOnly: true},
	{action: tabMenuExportHTML, id: "export-html", label: i18n.DocumentExportHTML, noteOnly: true},
	{action: tabMenuExportPDF, id: "export-pdf", label: i18n.DocumentExportPDF, noteOnly: true},
	{action: tabMenuCopyPath, id: "copy-path", label: i18n.DocumentCopyPathMenu},
	{action: tabMenuProperties, id: "properties", label: i18n.DocumentInfo},
	{action: tabMenuHome, id: "home", label: i18n.CollectionHome},
	{action: tabMenuClose, id: "close", label: i18n.CommonClose},
}

func tabMenuItemByID(id string) (tabMenuItem, bool) {
	for _, item := range tabMenuItems {
		if item.id == id {
			return item, true
		}
	}
	return tabMenuItem{}, false
}

// tabMoreItems is the strip's document menu. Save and export belong to a note
// the editor can write; an image tab has no editor, so those items are absent
// rather than disabled: a greyed Save would still say the picture could be
// saved. The document actions a picture does have — its path, its properties,
// the collection home and close — stay.
func (a *App) tabMoreItems(activeTab workspace.TabID) []tabs.MenuItem {
	image := a.imageDocumentOpen()
	items := make([]tabs.MenuItem, 0, len(tabMenuItems))
	for _, item := range tabMenuItems {
		if image && item.noteOnly {
			continue
		}
		items = append(items, tabs.MenuItem{
			ID:      item.id,
			Label:   item.label(),
			Enabled: item.action != tabMenuClose || activeTab != "",
		})
	}
	return items
}

// dispatchTabMore runs one item of the strip's document menu for the window
// that drew it: withSession has already pointed the app at that window's pane.
// The note-only guard stays here too, so a stale menu or a direct caller
// cannot reach a command the current document does not have.
func (a *App) dispatchTabMore(item string, activeTab workspace.TabID) {
	entry, ok := tabMenuItemByID(item)
	if !ok {
		return
	}
	if entry.noteOnly && a.imageDocumentOpen() {
		return
	}
	switch entry.action {
	case tabMenuSave:
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderSave})
	case tabMenuExportMarkdown:
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderExportMarkdown})
	case tabMenuExportHTML:
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderExportHTML})
	case tabMenuExportPDF:
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderExportPDF})
	case tabMenuCopyPath:
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderCopyPath})
	case tabMenuProperties:
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderOpenProperties})
	case tabMenuHome:
		a.showHome()
	case tabMenuClose:
		if activeTab != "" {
			a.closeTab(activeTab)
		}
	}
}
