package nativeui

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo"

	doctypes "muse/document/types"
	"muse/locales"
	"muse/nativeui/workbench/features/explorer"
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

// moveVaultItem moves one vault-relative item into a vault-relative folder,
// with an empty target naming the vault root. A drop and the Move To menus all
// end here, so both paths share one implementation.
func (a *App) moveVaultItem(relative, target string) {
	if a == nil || relative == "" {
		return
	}
	source, ok := a.absoluteVaultPath(relative)
	if !ok {
		return
	}
	destination := a.root
	if target != "" {
		absolute, ok := a.absoluteVaultPath(target)
		if !ok {
			return
		}
		destination = absolute
	}
	a.moveTreeEntries([]string{source}, destination)
}

// moveVaultFolders lists every folder in the vault as a vault-relative path,
// in the order the tree shows folders: depth first, names compared without
// case. The catalog is walked when a Move To menu opens, so a large vault
// costs one walk per menu rather than one per frame.
func (a *App) moveVaultFolders() []string {
	if a == nil || a.root == "" || a.vault == nil {
		return nil
	}
	var folders []string
	var walk func(directory string)
	walk = func(directory string) {
		children := a.catalogChildren(directory)
		dirs := make([]explorer.CatalogEntry, 0, len(children))
		for _, child := range children {
			if child.Kind != explorer.CatalogDirectory {
				continue
			}
			name := filepath.Base(child.Path)
			if strings.HasPrefix(name, ".") || name == "node_modules" {
				continue
			}
			dirs = append(dirs, child)
		}
		sort.SliceStable(dirs, func(i, j int) bool {
			return strings.ToLower(filepath.Base(dirs[i].Path)) < strings.ToLower(filepath.Base(dirs[j].Path))
		})
		for _, child := range dirs {
			folders = append(folders, filepath.ToSlash(child.Path))
			walk(filepath.Join(a.root, filepath.FromSlash(child.Path)))
		}
	}
	walk(a.root)
	return folders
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
