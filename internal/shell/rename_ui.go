package shell

import (
	"os"
	"path/filepath"
	"strings"

	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/shell/features/sidebar"
)

// The sidebar renames in place: the row that names something turns its own
// label into the field, and the host keeps the draft so the field's text
// survives between frames. These are the four rows the panel can rename: a
// type's display label, a folder, a note in the tree, and the vault's shown
// name. A type is display-only; a folder and a note are renamed on disk; the
// vault's shown name is a per-vault display name, since moving the vault root
// would reset the window's workspace identity.

// beginTypeRename opens a type row's display label as the field.
func (a *App) beginTypeRename(collectionID string) {
	if a == nil || collectionID == "" {
		return
	}
	a.renameState.inline = &sidebar.RenameEdit{
		Kind: sidebar.RenameKindType, ID: collectionID,
		Draft: a.typeShownLabel(collectionID),
	}
	a.invalidate()
}

// beginTreeRename opens a folder's or a note's own title as the field. The
// draft is what the row shows: a note drops its extension, as its row does.
func (a *App) beginTreeRename(relative string) {
	if a == nil || strings.TrimSpace(relative) == "" {
		return
	}
	title := filepath.Base(filepath.FromSlash(relative))
	if doctypes.IsMarkdownPath(relative) {
		title = strings.TrimSuffix(title, filepath.Ext(title))
	}
	a.renameState.inline = &sidebar.RenameEdit{
		Kind: sidebar.RenameKindTree, ID: relative,
		Draft: title,
	}
	a.invalidate()
}

// beginVaultRename opens the vault's shown name as the field.
func (a *App) beginVaultRename() {
	if a == nil || a.root == "" {
		return
	}
	a.renameState.inline = &sidebar.RenameEdit{
		Kind: sidebar.RenameKindVault, Draft: a.vaultShownName(),
	}
	a.invalidate()
}

// updateRenameDraft keeps what the row's field holds, so the next frame shows
// the same text.
func (a *App) updateRenameDraft(draft string) {
	if a == nil || a.renameState.inline == nil {
		return
	}
	a.renameState.inline.Draft = draft
	a.invalidate()
}

// commitRename stores the typed name. An empty one keeps the name the row
// had: the field falls back rather than accepting a name no row can show.
// Enter, a click away and the host's own commands all come through here.
func (a *App) commitRename(label string) {
	if a == nil || a.renameState.inline == nil {
		return
	}
	edit := a.renameState.inline
	a.renameState.inline = nil
	label = strings.TrimSpace(label)
	if label == "" {
		a.invalidate()
		return
	}
	switch edit.Kind {
	case sidebar.RenameKindType:
		a.commitTypeLabel(edit.ID, label)
	case sidebar.RenameKindTree:
		a.commitTreeRename(edit.ID, label)
	case sidebar.RenameKindVault:
		a.commitVaultRename(label)
	}
	a.invalidate()
}

// cancelRename closes the field without storing anything.
func (a *App) cancelRename() {
	if a == nil {
		return
	}
	a.renameState.inline = nil
	a.invalidate()
}

// commitTreeRename renames one vault entry in its own folder. A file keeps its
// extension; a folder is just a name. The move use case rejects collisions
// and path separators, so a bad name changes nothing and says why.
func (a *App) commitTreeRename(relative, name string) {
	if a == nil || a.root == "" || relative == "" {
		return
	}
	source, ok := a.absoluteVaultPath(relative)
	if !ok {
		return
	}
	info, err := os.Lstat(source)
	if err != nil {
		return
	}
	if !info.IsDir() {
		ext := filepath.Ext(source)
		if ext != "" && !strings.EqualFold(filepath.Ext(name), ext) {
			name += ext
		}
	}
	if name == filepath.Base(source) {
		return
	}
	mutation, err := a.vaultFileUseCases().RenameFile(source, name)
	if err != nil {
		a.notice(i18n.CommonMoveFailed(err.Error()))
		return
	}
	a.applyTreeMoves(mutation.Moves)
	a.invalidate()
}

// commitVaultRename stores the vault's shown name. It is a display name, not
// a path segment: the vault's folder keeps its place on disk, and the store
// keeps the name for this vault across restarts.
func (a *App) commitVaultRename(label string) {
	if a == nil || a.root == "" || a.renameState.display == nil {
		return
	}
	base := filepath.Base(a.root)
	var err error
	if label == base {
		err = a.renameState.display.clearVaultLabel()
	} else {
		err = a.renameState.display.setVaultLabel(label)
	}
	if err != nil {
		a.notice(i18n.CommonSettingSaveError(err.Error()))
	}
}

// vaultShownName is the name the brand row shows: the vault's display name
// when it has one, otherwise the folder's own.
func (a *App) vaultShownName() string {
	if a == nil || a.root == "" {
		return ""
	}
	if a.renameState.display != nil {
		if label := a.renameState.display.vaultLabel(); label != "" {
			return label
		}
	}
	return filepath.Base(a.root)
}
