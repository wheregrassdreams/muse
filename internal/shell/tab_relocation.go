package shell

import (
	"path/filepath"

	workspaceapp "github.com/wheregrassdreams/tarn/internal/core/workspace"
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
	if a.workspace.session != nil {
		state, relocations, err := a.workspace.session.RemapDocuments(func(path string) string {
			return remapMovedPath(path, move)
		})
		if err == nil && len(relocations) > 0 {
			a.workspace.state = state
			for _, relocation := range relocations {
				a.relocatePaneDocument(relocation)
			}
			a.persistWorkspace(state)
			moved = true
		}
	}
	// A pane's editor can show a document its durable tab has not recorded
	// yet — an open written straight into the pane. The file moved anyway, so
	// the editor follows it by the path it already holds. A pane the remap
	// above carried now shows the target and is not matched here.
	for _, open := range a.workspace.paneDocuments {
		if open == nil || open.content == nil || a.documents.repository == nil {
			continue
		}
		if filepath.Clean(open.content.Snapshot().Path) != filepath.Clean(move.Source) {
			continue
		}
		note, err := a.documents.repository.Read(move.Target)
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
	if open := a.surfaces.imagePanes[relocation.PaneID]; open != nil {
		open.path = relocation.To
		open.content.Relocate(relocation.To)
		return
	}
	open := a.workspace.paneDocuments[relocation.PaneID]
	if open == nil || open.content == nil || a.documents.repository == nil {
		return
	}
	note, err := a.documents.repository.Read(relocation.To)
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
