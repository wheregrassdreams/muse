package shell

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	mygotransfer "github.com/egoist/mygo/transfer"

	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"

	vaultfiles "github.com/wheregrassdreams/tarn/vault/files"
)

func (a *App) vaultRelativePath(path string) (string, bool) {
	if a == nil || a.root == "" || path == "" {
		return "", false
	}
	root, err := filepath.Abs(a.root)
	if err != nil {
		return "", false
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	relative, err := filepath.Rel(root, absolute)
	if err != nil || relative == "." || relative == ".." || filepath.IsAbs(relative) || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(relative), true
}

func (a *App) openDroppedDocuments(paths []string) {
	if a == nil {
		return
	}
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			a.setWorkspace(path)
			return
		}
		if doctypes.IsEditablePath(path) {
			a.openNoteInTab(path)
			return
		}
	}
}

// openNavIconPicker opens the navigation-icon picker for one tree row.
func (a *App) openNavIconPicker(path string) {
	if a == nil || a.surfaces.navIconPicker == nil || path == "" {
		return
	}
	if a.surfaces.navIconPicker.Open(path) {
		// The row the picker anchors to reports itself as the sidebar builds,
		// and the sidebar is retained: rebuild it so the anchor exists before
		// the host is asked to place the panel.
		a.refreshSidebar()
		a.refreshOverlays()
		a.invalidate()
	}
}

func (a *App) moveTreeEntries(paths []string, destination string) {
	if a == nil || destination == "" || len(paths) == 0 {
		return
	}
	mutation, err := a.vaultFileUseCases().MoveFiles(paths, destination)
	if err != nil {
		a.notice(i18n.CommonMoveFailed(err.Error()))
		return
	}
	a.applyTreeMoves(mutation.Moves)
	a.invalidate()
}

func (a *App) importExplorerFiles(paths []string, destination string) {
	if a == nil || destination == "" || len(paths) == 0 {
		return
	}
	if _, err := a.vaultFileUseCases().ImportFiles(paths, destination); err != nil {
		a.notice(i18n.CommonImportFailed(err.Error()))
		return
	}
	if a.storage.directoryCatalog != nil {
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		a.storage.directoryCatalog.Invalidate()
	}
	if a.features.fileTree != nil {
		a.features.fileTree.InvalidateRows()
	}
	a.invalidate()
}

func (a *App) dropExplorerTransfer(drop mygotransfer.Drop, destination string) {
	b, err := drop.Data.Read(mygotransfer.Format("application/x-tarn-vault-item+json"))
	if err != nil {
		return
	}
	var payload struct {
		Path  string `json:"path"`
		Items []struct {
			Path string `json:"path"`
		} `json:"items"`
	}
	if err := json.Unmarshal(b, &payload); err != nil {
		a.notice(i18n.FilesReadDropFailed())
		return
	}
	paths := make([]string, 0, len(payload.Items)+1)
	for _, item := range payload.Items {
		if item.Path != "" {
			paths = append(paths, item.Path)
		}
	}
	if len(paths) == 0 && payload.Path != "" {
		paths = append(paths, payload.Path)
	}
	if len(paths) == 0 {
		a.notice(i18n.FilesReadDropFailed())
		return
	}
	if drop.Operation == mygotransfer.Move {
		a.moveTreeEntries(paths, destination)
		return
	}
	a.importExplorerFiles(paths, destination)
}

func (a *App) applyTreeMoves(moves []vaultfiles.FileMove) {
	if a == nil {
		return
	}
	// A moved directory needs a full rescan, not the two changed paths a
	// file move needs: the catalog's incremental update enumerates the
	// directory but not the children that moved with it, so the tree would
	// show the folder and hide everything inside until a reset. The watcher
	// is no help — it reports the moved name, not the subtree beneath it.
	movedTree := false
	for _, move := range moves {
		remap := func(path string) string { return remapMovedPath(path, move) }
		if a.features.fileTree != nil {
			a.features.fileTree.RemapIDs(remap)
		}
		selected := remap(a.sidebar.selectedPath)
		// A document that left the vault's own tree — outside it, or in its
		// trash — cannot be a selection or a tab any more. Everything else
		// follows its file, whatever kind of document the pane shows.
		if a.tabTargetLeavesDocuments(move.Target) {
			if pathAtOrInside(move.Target, selected) {
				selected = ""
			}
			a.closeTabsUnder(move.Source)
		} else {
			if a.storage.recents != nil {
				_ = a.storage.recents.Add(move.Target, false)
			}
			a.relocateTabDocuments(move)
		}
		a.sidebar.selectedPath = selected
		if info, err := os.Stat(move.Target); err == nil && info.IsDir() {
			movedTree = true
		}
	}
	if a.workspace.vault != nil {
		if err := a.workspace.vault.ApplyMoves(moves); err == nil {
			// The catalog now holds the moved entries; take the matching
			// snapshot so the sidebar rebuilds against their new revision.
			a.workspace.vaultSnapshot = a.workspace.vault.Snapshot()
		} else {
			for _, move := range moves {
				_ = a.workspace.vault.Refresh(move.Source, move.Target)
			}
			if movedTree {
				_ = a.workspace.vault.Refresh()
			}
		}
	}
	if a.storage.directoryCatalog != nil {
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		a.storage.directoryCatalog.Invalidate()
	}
	if a.features.fileTree != nil {
		a.features.fileTree.InvalidateRows()
	}
	// A move is a model change the retained sidebar and overview must build
	// again; a repaint alone would keep the rows the old catalog projected.
	a.refreshSidebar()
	a.invalidate()
}

func remapMovedPath(path string, move vaultfiles.FileMove) string {
	rel, err := filepath.Rel(move.Source, path)
	if err != nil || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.Join(move.Target, rel)
}

func (a *App) vaultFileUseCases() *vaultfiles.FileUseCases {
	if a == nil {
		return vaultfiles.NewFileUseCases("", nil, nil)
	}
	return vaultfiles.NewFileUseCases(a.root, a.storage.fileOperations, func(path string) bool {
		if a.storage.fileOperations == nil {
			return false
		}
		kind, err := a.storage.fileOperations.Kind(path)
		return err == nil && kind == vaultfiles.EntryDirectory
	})
}
