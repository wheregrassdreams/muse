package shell

import (
	"github.com/wheregrassdreams/tarn/internal/shell/features/palette"
	"github.com/wheregrassdreams/tarn/internal/shell/sidebar"
	"github.com/wheregrassdreams/tarn/internal/shell/window"

	"github.com/wheregrassdreams/tarn/internal/shell/features/settings"
)

// selectPanel brings one module forward. Selecting the module already on
// screen is a view switch, not a collapse: the rail icons and the sidebar's
// module rows never hide the panel they just selected. The window's host owns
// open/width; the app only names the surface and asks for it.
func (a *App) selectPanel(surface window.Surface) {
	if a == nil {
		return
	}
	host := a.sidebarHost(a.activeSession())
	if host == nil {
		return
	}
	if current, ok := host.Surface(sidebar.Leading).(window.Surface); ok && current == surface && a.panelOpen() {
		return
	}
	host.SelectPanel(surface)
	a.invalidate()
}

// togglePanel folds the panel away when its module is already showing. It is
// the one sidebar toggle's behaviour, not the module selectors'.
func (a *App) togglePanel(surface window.Surface) {
	if a == nil {
		return
	}
	host := a.sidebarHost(a.activeSession())
	if host == nil {
		return
	}
	current, _ := host.Surface(sidebar.Leading).(window.Surface)
	if a.panelOpen() && current == surface {
		host.TogglePanel()
	} else {
		host.SelectPanel(surface)
	}
	a.invalidate()
}

// setPanelOpen folds or opens the primary window's sidebar, for the startup
// environment and tests. The window's host is the one state.
func (a *App) setPanelOpen(open bool) {
	if a == nil {
		return
	}
	if host := a.sidebarHost(nil); host != nil {
		host.SetOpen(sidebar.Leading, open)
	}
	a.invalidate()
}

func (a *App) openSettings() {
	if a != nil && a.features.settings != nil {
		a.features.settings.OpenAt(settings.AppearanceSection)
		// The overlay scope reads this revision; without it the dialog would
		// only appear when something else happened to rebuild the pass.
		a.refreshOverlays()
		a.invalidate()
	}
}

func (a *App) openCommandPalette() {
	if a == nil || a.dialogs.commandPalette == nil {
		return
	}
	a.dialogs.commandPalette.Open(a.paletteCatalog())
	a.refreshOverlays()
	a.invalidate()
}

func (a *App) dispatchCommandPaletteAction(action palette.CommandPaletteAction) {
	if a == nil || a.dialogs.commandPalette == nil {
		return
	}
	routed := a.dialogs.commandPalette.Apply(action)
	switch routed.Kind {
	case palette.CommandPaletteExecute:
		a.runPaletteCommand(routed.ID)
		// Executing closes the palette in the controller and may open another
		// overlay or document state; rebuild the overlay pass once for both.
		a.refreshOverlays()
		a.invalidate()
	case palette.CommandPaletteDismiss:
		a.refreshOverlays()
		a.invalidate()
	case 0:
		if action.Kind == palette.CommandPaletteQueryChanged || action.Kind == palette.CommandPaletteMoveSelection {
			a.invalidate()
		}
	}
}

func (a *App) runPaletteCommand(id palette.CommandID) {
	if a.imageDocumentOpen() && (id == palette.DocumentSave || id == palette.DocumentSaveAs) {
		return
	}
	switch id {
	case palette.DocumentNew:
		a.newDoc()
	case palette.DocumentSave:
		a.save()
	case palette.DocumentSaveAs:
		if a.documents.save != nil {
			a.documents.save.RequestSaveAs()
		}
	case palette.WorkspaceSearch, palette.WorkspaceSearchAll:
		a.openWorkspaceSearch()
	case palette.WorkspaceQuickOpen:
		a.openQuickOpen()
	case palette.DocumentOpenFile:
		a.openFileDialog()
	case palette.WorkspaceOpenFolder:
		a.openFolderDialog()
	case palette.WorkspaceNewFile:
		a.newFileIn(a.features.fileTree.CreateTarget(a.root, a.sidebar.selectedPath, a.catalogIsDirectory(a.sidebar.selectedPath)))
	case palette.WorkspaceNewFolder:
		a.newFolderIn(a.features.fileTree.CreateTarget(a.root, a.sidebar.selectedPath, a.catalogIsDirectory(a.sidebar.selectedPath)))
	case palette.PanelFiles:
		a.togglePanel(window.SurfaceFiles)
	case palette.PanelOutline:
		a.togglePanel(window.SurfaceOutline)
	case palette.AppSettings:
		a.openSettings()
	case palette.PanelAssistant:
		a.togglePanel(window.SurfaceAgent)
	case palette.UndoTypeRename:
		a.undoTypeRename()
	default:
		// The host emits Execute only for an ID in its visible candidate list.
		a.invalidate()
	}
}
