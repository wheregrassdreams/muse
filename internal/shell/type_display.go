package shell

import (
	"errors"
	"strings"

	"github.com/egoist/mygo/ui"

	library "github.com/wheregrassdreams/tarn/internal/application/library"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	naviconpicker "github.com/wheregrassdreams/tarn/internal/shell/features/naviconpicker"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	vaulticons "github.com/wheregrassdreams/tarn/vault/iconpreferences"
)

// typeDisplayLabelPrefix namespaces a type's display label beside its icon in
// the per-vault icon store. The icon takes the type collection's own ID
// ("type:project"), so the label needs a key of its own.
const typeDisplayLabelPrefix = "type-label:"

// vaultDisplayLabelKey names the vault's shown name in the same per-vault
// store. It is not a type: the key has no collection ID after it, so it can
// never collide with a type's entry.
const vaultDisplayLabelKey = "vault-label"

// typeDisplay is the per-vault display registry of the sidebar's type rows:
// the icon and the label shown for a frontmatter type. It shares the icon
// store's map and cache with the icon picker, so a type's icon and label land
// in the same atomic save as the file icons and read back after a restart.
//
// Nothing here touches a note: the registry answers how a type is shown, while
// the type's frontmatter value stays the collection ID the row filters by.
type typeDisplay struct {
	store *vaulticons.IconPreferences
	root  func() string
}

func newTypeDisplay(store *vaulticons.IconPreferences, root func() string) *typeDisplay {
	if store == nil || root == nil {
		return nil
	}
	return &typeDisplay{store: store, root: root}
}

func (d *typeDisplay) iconID(collectionID string) string {
	if d == nil || d.store == nil {
		return ""
	}
	root := d.root()
	if root == "" {
		return ""
	}
	return d.store.Get(root, collectionID)
}

func (d *typeDisplay) label(collectionID string) string {
	if d == nil || d.store == nil {
		return ""
	}
	root := d.root()
	if root == "" {
		return ""
	}
	return d.store.Get(root, typeDisplayLabelKey(collectionID))
}

func (d *typeDisplay) setLabel(collectionID, label string) error {
	if d == nil || d.store == nil || collectionID == "" {
		return errors.New("type display storage is not configured")
	}
	return d.store.Set(d.root(), typeDisplayLabelKey(collectionID), strings.TrimSpace(label))
}

func (d *typeDisplay) clearLabel(collectionID string) error {
	if d == nil || d.store == nil {
		return nil
	}
	return d.store.Delete(d.root(), typeDisplayLabelKey(collectionID))
}

func typeDisplayLabelKey(collectionID string) string {
	return typeDisplayLabelPrefix + collectionID
}

// vaultLabel is the name the brand row shows for this vault, or "" when the
// folder's own name is shown.
func (d *typeDisplay) vaultLabel() string {
	if d == nil || d.store == nil {
		return ""
	}
	root := d.root()
	if root == "" {
		return ""
	}
	return d.store.Get(root, vaultDisplayLabelKey)
}

func (d *typeDisplay) setVaultLabel(label string) error {
	if d == nil || d.store == nil {
		return errors.New("vault display storage is not configured")
	}
	root := d.root()
	if root == "" {
		return errors.New("vault display storage is not configured")
	}
	return d.store.Set(root, vaultDisplayLabelKey, strings.TrimSpace(label))
}

func (d *typeDisplay) clearVaultLabel() error {
	if d == nil || d.store == nil {
		return nil
	}
	root := d.root()
	if root == "" {
		return nil
	}
	return d.store.Delete(root, vaultDisplayLabelKey)
}

// migrateType moves a type row's display entries from one collection ID to
// another. IconPreferences has no rename, so the new keys are written before
// the old ones are dropped: a failed write leaves the old row visible instead
// of losing the icon and label, and reports the failure to the caller.
func (d *typeDisplay) migrateType(oldID, newID string) error {
	if d == nil || d.store == nil || oldID == "" || newID == "" || oldID == newID {
		return nil
	}
	root := d.root()
	if root == "" {
		return nil
	}
	icon := d.store.Get(root, oldID)
	label := d.store.Get(root, typeDisplayLabelKey(oldID))
	if icon == "" && label == "" {
		return nil
	}
	wroteIcon := false
	if icon != "" {
		if err := d.store.Set(root, newID, icon); err != nil {
			return err
		}
		wroteIcon = true
	}
	if label != "" {
		if err := d.store.Set(root, typeDisplayLabelKey(newID), label); err != nil {
			// The icon already moved; drop its new key so the pair stays
			// together under the old ID.
			if wroteIcon {
				_ = d.store.Delete(root, newID)
			}
			return err
		}
	}
	if icon != "" {
		if err := d.store.Delete(root, oldID); err != nil {
			return err
		}
	}
	if label != "" {
		if err := d.store.Delete(root, typeDisplayLabelKey(oldID)); err != nil {
			return err
		}
	}
	return nil
}

// wireNavIcons builds the per-vault icon and type-display stores the picker
// and the sidebar share. One store instance keeps their caches in step, since
// a type's icon and its label are entries of one saved map.
func (a *App) wireNavIcons(repository vaulticons.NavigationIconRepository) {
	var store *vaulticons.IconPreferences
	if repository != nil {
		if created, err := vaulticons.NewIconPreferences(repository); err == nil {
			store = created
			a.renameState.display = newTypeDisplay(store, func() string { return a.root })
		}
	}
	a.surfaces.navIconPicker = naviconpicker.NewNativeHost(naviconpicker.NativePorts{
		Repository: repository, Store: store,
		VaultRoot:    func() string { return a.root },
		RelativePath: func(path string) (string, bool) { return a.vaultRelativePath(path) },
		Invalidate:   a.invalidate, Notify: a.notice,
	})
}

// typeLabel is the name a type shows to a reader: the display label the user
// chose, or the label the library gave the type. The sidebar's type row and
// the type's own home page both read it, so a rename reads the same in both.
func (a *App) typeLabel(collection library.Collection) string {
	if a.renameState.display != nil {
		if display := a.renameState.display.label(collection.ID); display != "" {
			return display
		}
	}
	return a.collectionLabel(collection)
}

// typeRowIcon is the icon chosen for the type, or its own default.
func (a *App) typeRowIcon(collection library.Collection) *ui.SVG {
	if a.renameState.display != nil {
		if id := a.renameState.display.iconID(collection.ID); id != "" {
			if icon, ok := componenticons.Lookup(id); ok {
				return icon
			}
		}
	}
	return a.collectionIcon(collection)
}

// typeShownLabel resolves a type's shown label from its ID alone, for a row
// whose collection is no longer at hand.
func (a *App) typeShownLabel(collectionID string) string {
	if collection, ok := a.library.snapshot.Collection(collectionID); ok {
		return a.typeLabel(collection)
	}
	if a.renameState.display != nil {
		return a.renameState.display.label(collectionID)
	}
	return ""
}

// commitTypeLabel stores the typed display label. A name that repeats the
// type's own label drops the override, so the row falls back to the type's
// value. No note is written either way.
func (a *App) commitTypeLabel(collectionID, label string) {
	if a == nil || collectionID == "" || a.renameState.display == nil {
		return
	}
	var err error
	if label == "" || label == a.typeShownLabelWithoutOverride(collectionID) {
		err = a.renameState.display.clearLabel(collectionID)
	} else {
		err = a.renameState.display.setLabel(collectionID, label)
	}
	if err != nil {
		a.notice(i18n.CommonSettingSaveError(err.Error()))
	}
}

// typeShownLabelWithoutOverride is the label the library gave the type.
func (a *App) typeShownLabelWithoutOverride(collectionID string) string {
	if collection, ok := a.library.snapshot.Collection(collectionID); ok {
		return a.collectionLabel(collection)
	}
	return ""
}

// openTypeIconPicker reuses the navigation icon picker for a type row. The
// type's collection ID is its key in the icon store, and its shown label names
// the entry in the picker's header.
func (a *App) openTypeIconPicker(collectionID string) {
	if a == nil || a.surfaces.navIconPicker == nil || collectionID == "" {
		return
	}
	if a.surfaces.navIconPicker.OpenItem(collectionID, a.typeShownLabel(collectionID)) {
		a.renameState.inline = nil
		a.invalidate()
	}
}
