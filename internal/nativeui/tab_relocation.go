package nativeui

import (
	"path/filepath"

	workspaceapp "github.com/wheregrassdreams/tarn/internal/workspace"
	vaultfileapp "github.com/wheregrassdreams/tarn/vault/files"
)

// relocateTabDocuments carries every open tab through one completed vault
// move. The durable workspace is the authority on which document a tab shows,
// so the remap happens there first and then reaches the live surfaces: a note
// pane keeps its buffer and caret, an image pane reopens the picture it showed
// from its new path. A move that produced no relocated pane changes nothing.
func (a *App) relocateTabDocuments(move vaultfileapp.FileMove) bool {
	if a == nil || move.Source == "" || move.Target == "" {
		return false
	}
	moved := false
	if a.workspaceSession != nil {
		state, relocations, err := a.workspaceSession.RemapDocuments(func(path string) string {
			return remapMovedPath(path, move)
		})
		if err == nil && len(relocations) > 0 {
			a.workspaceState = state
			for _, relocation := range relocations {
				a.relocatePaneDocument(relocation)
			}
			if a.workspaceRestorer != nil {
				_ = a.workspaceRestorer.Persist(state)
			}
			moved = true
		}
	}
	// A pane's editor can show a document its durable tab has not recorded
	// yet — an open written straight into the pane. The file moved anyway, so
	// the editor follows it by the path it already holds. A pane the remap
	// above carried now shows the target and is not matched here.
	for _, open := range a.paneDocuments {
		if open == nil || open.content == nil || a.documentRepository == nil {
			continue
		}
		if filepath.Clean(open.content.Snapshot().Path) != filepath.Clean(move.Source) {
			continue
		}
		note, err := a.documentRepository.Read(move.Target)
		if err != nil {
			continue
		}
		if err := open.content.Relocate(note); err == nil {
			moved = true
		}
	}
	if !moved {
		return false
	}
	a.configureActiveNote(0)
	a.queueLinkIndexSnapshot()
	a.invalidate()
	return true
}

// relocatePaneDocument moves one pane's live surface to the document its tab
// now names. The image branch is checked first because an image pane has no
// note editor and no pane document: it owns a viewer, and the viewer reopens
// the picture at the new path while keeping its zoom.
func (a *App) relocatePaneDocument(relocation workspaceapp.DocumentRelocation) {
	if a == nil {
		return
	}
	if open := a.imagePanes[relocation.PaneID]; open != nil {
		open.path = relocation.To
		open.content.Relocate(relocation.To)
		return
	}
	open := a.paneDocuments[relocation.PaneID]
	if open == nil || open.content == nil || a.documentRepository == nil {
		return
	}
	note, err := a.documentRepository.Read(relocation.To)
	if err != nil {
		return
	}
	_ = open.content.Relocate(note)
}

// tabTargetLeavesDocuments reports whether target is a path no tab should
// follow: outside the active vault, or inside the vault's own .trash. The
// tree, search and the agent never offer such a document, and a tab that kept
// one would show a file the workspace does not own. Callers close the tab
// instead of remapping it, which is also what the tree's trash already does.
func (a *App) tabTargetLeavesDocuments(target string) bool {
	if a == nil || a.root == "" || target == "" {
		return false
	}
	root := filepath.Clean(a.root)
	if !pathAtOrInside(root, target) {
		return true
	}
	return pathAtOrInside(filepath.Join(root, ".trash"), target)
}
