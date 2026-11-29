package nativeui

import (
	"path/filepath"

	"github.com/egoist/mygo"

	doctypes "muse/document/types"
	"muse/locales"
	"muse/nativeui/workbench/framework/dnd"
	"muse/nativeui/workbench/framework/linkfmt"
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

// copyVaultLink puts a link to a vault file on the clipboard, in the shape the
// vault's links are written in: the same linkfmt the editor writes when a note
// is dropped into a document, so a pasted link reads like a written one.
func (a *App) copyVaultLink(relative, label string) {
	if a == nil || relative == "" {
		return
	}
	kind := dnd.Note
	switch {
	case doctypes.IsImagePath(relative):
		kind = dnd.File
	case !doctypes.IsMarkdownPath(relative):
		kind = dnd.File
	}
	format := linkfmt.Markdown
	if a.settingsPanel == nil || a.settingsPanel.Runtime().Editor.Wikilinks {
		format = linkfmt.Wiki
	}
	// A Markdown link is written from the note being edited; without one,
	// from the vault's root.
	from := ""
	if path := a.documentPath(); path != "" {
		if dir, ok := a.vaultRelativePath(filepath.Dir(path)); ok {
			from = dir
		}
	}
	link := linkfmt.Link(dnd.Item{Kind: kind, ID: relative, Label: label}, format, from)
	if link == "" {
		return
	}
	mygo.Clipboard.WriteText(link)
	a.notice(locales.CommonCopiedLink())
	a.invalidate()
}

// revealInSidebar opens the folders around a vault file, so the tree shows it
// where it sits: the same reveal the document's own navigation does, forced
// again because the file may already be the one the tree last revealed.
func (a *App) revealInSidebar(relative string) {
	if a == nil || relative == "" {
		return
	}
	a.treeRevealedFor = ""
	a.revealSidebarNote(relative)
	a.invalidate()
}
