package nativeui

import (
	"github.com/egoist/mygo"

	"muse/locales"
	"muse/workspace"
)

// copyVaultPath puts a vault file's path on the clipboard, as the document
// header's Copy Path does: the absolute path, which is what the Finder, a
// shell and another editor all take.
func (a *App) copyVaultPath(relative string) {
	if a == nil || relative == "" {
		return
	}
	absolute, ok := a.absoluteVaultPath(relative)
	if !ok {
		return
	}
	mygo.Clipboard.WriteText(absolute)
	a.notice(locales.DocumentCopiedPath())
	a.invalidate()
}

// closeOtherTabs closes every tab but keep. Each close goes through closeTab,
// so panes, documents and the persisted workspace follow the same path a
// click on a tab's close button takes.
func (a *App) closeOtherTabs(keep workspace.TabID) {
	if a == nil || keep == "" {
		return
	}
	// The range reads the tabs as they are now; closeTab replaces the slice.
	for _, tab := range a.workspaceState.Tabs {
		if tab.ID != keep {
			a.closeTab(tab.ID)
		}
	}
	if a.workspaceState.ActiveTab != keep {
		a.activateTab(keep)
	}
}
