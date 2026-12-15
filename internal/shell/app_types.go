package shell

import (
	"context"
	"errors"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	library "github.com/wheregrassdreams/tarn/internal/application/library"
	"github.com/wheregrassdreams/tarn/internal/editor/linkfmt"
	"github.com/wheregrassdreams/tarn/internal/shell/features/explorer"
	naviconpicker "github.com/wheregrassdreams/tarn/internal/shell/features/naviconpicker"
	"github.com/wheregrassdreams/tarn/internal/shell/features/vaulthome"
	"github.com/wheregrassdreams/tarn/internal/shell/sidebar"
	"github.com/wheregrassdreams/tarn/internal/shell/window"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/transfer"
	edgefade "github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	"github.com/wheregrassdreams/tarn/platform"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	vaulticons "github.com/wheregrassdreams/tarn/vault/iconpreferences"
	vaultmigration "github.com/wheregrassdreams/tarn/vault/migration"
	"github.com/wheregrassdreams/tarn/workspace"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// panelState is the content-layout and surface state: which surface the leading
// sidebar shows, and the pane and content the last frame laid out. The sidebar's
// open/width/reveal live in each window's sidebar, not here. Grouping the
// rest keeps the App's layout bookkeeping in one place.
type panelState struct {
	// flat 是"Anytype 那种扁平"：编辑器不再是一张浮起的卡片，没有描边、
	// 没有圆角、没有投影，和窗口同色，页面直接铺满。关掉就是现在的卡片。
	flat       bool
	flatForced bool
	// tabsInside keeps the tab strip on the editor surface. When false the
	// strip is a separate chrome bar above the editor.
	tabsInside bool
	tabsForced bool

	// headerFade 让扁平风格下的头部浮在文档上：页面滚到它下面时模糊、
	// 淡出，而不是被头部的边缘切断（见 edgefade/blur.go）。关掉就
	// 退回一块不透明的头部底色。
	// The component cache retains its shader resources for this window lifetime.
	headerFadeCache edgefade.FadeCache
	themeApplied    int

	// paneRect is the content column inside the content pane, measured after
	// layout by the canvas that painted it (ComposerPorts.ContentBounds): the card's
	// canvas below the tabs and inside its seams. The content pane handed to
	// the feature renderers is layout.Output's; this is the smaller content rect
	// the shell keeps for its anchors and the overlay clamp.
	paneRect ui.Rect
	// drawn is the main surface the canvas actually drew in the last
	// frame: the value the shell handed down, not a second decision. Layout
	// tests read it to prove the chrome and the content saw one value.
	drawn window.MainSurface
	// overlayPane is the same pane as the overlay pass saw it. A floating
	// preview anchored to a note that has just been replaced by the overview
	// is placed against it, not against the editor's old insets.
	overlayPane ui.Rect
	// editorEdgePage/Scroll are the editor page rect the last draw reported:
	// the shell draws its top edge and header in that same page box.
	editorEdgePage   ui.Rect
	editorEdgeScroll float32
	editorEdgeValid  bool
	// treeRevealedFor is the vault-relative note the sidebar tree last opened
	// its folders for.
	treeRevealedFor string
}

// tabsState owns the host's side of the tab strip: the preview card with the
// document snapshots it draws. The strip's own scroll, hover, press, drag and
// animation state lives in its per-window tabstrip.Strip.
type tabsState struct {
	preview tabPreviewState
	// snapshots keeps the preview canvases of the tab under the pointer and the
	// few it just left, so returning to one is one image draw. It is bounded;
	// a snapshot is only ever taken on a miss, inside the card's paint.
	snapshots tabPreviewSnapshots
}

// homeState owns the collection overview: whether it is showing, the search
// and presentation it is drawn in, its scroll, and the caches a frame reads.
type homeState struct {
	// visible shows the active collection's overview instead of the editor.
	// Tabs stay alive behind it; selecting a tab returns to the note.
	visible         bool
	search          string
	mode            int
	scroll          *ui.ScrollState
	scrollIndicator scrollbar.Indicator
	grid            vaulthome.GridState
	cards           map[homeCardKey]vaulthome.Card
	// view is the card slice the overview draws, rebuilt only when the
	// collection, the vault revision, the search text or the mode changes.
	viewKey      homeViewKey
	viewReady    bool
	viewCards    []vaulthome.Card
	viewCount    int
	viewRevision uint64
	// filter is the search-filtered note list the view is built from; it is
	// reused as the query grows, so typing does not rescan the collection from
	// scratch for every keystroke.
	filterKey   homeFilterKey
	filterReady bool
	filterNotes []library.Note
}

// sidebarState owns the sidebar's scroll and bar press, its folded sections,
// the tree's drag and drop state, and the vault path the tree has selected.
type sidebarState struct {
	scroll *ui.ScrollState
	// scrollIndicator keeps the sidebar's bar on screen only while a real
	// offset change is recent. The lane in the view reserves the bar's width
	// whenever the list overflows, so a bar appearing never narrows a row and
	// a bar fading never widens one.
	scrollIndicator scrollbar.Indicator
	// barDrag is the list bar's press in flight.
	barDrag sidebar.BarDrag
	// typesCollapsed, queriesCollapsed and foldersCollapsed fold a sidebar
	// section's rows away behind its label, as Craft's folder heading does.
	typesCollapsed   bool
	queriesCollapsed bool
	foldersCollapsed bool
	// reflow slides the tree rows that a drop, an open folder or a removed
	// note pushed aside.
	reflow dnd.Reflow
	// drop holds the drag a tree folder is springing open for, so a drop can
	// reach a folder inside a closed one.
	drop sidebar.DropState
	// dragItem is the vault item a tree drag carries.
	dragItem transfer.VaultItem
	// selectedPath is the vault path the tree and the shell's commands share.
	selectedPath string
}

// libraryState owns the collection-first projection: the snapshot derived
// from the vault, the key it was built under, and the collection the sidebar
// and overview show. Grouping it keeps that bookkeeping in one place.
type libraryState struct {
	snapshot library.CollectionSnapshot
	// root, filesRevision, indexRevision and recentKey are the cache key
	// refreshLibrary checks before rebuilding the snapshot.
	root          string
	filesRevision uint64
	indexRevision uint64
	recentKey     string
	ready         bool
	// activeCollection is the collection the overview shows; selecting a row
	// sets it, and a snapshot that loses it falls back to recent then all.
	activeCollection string
}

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
		// The picker's retained card follows its own revision: a completed
		// search (often on another goroutine) must remake its virtualized
		// rows, not merely repaint them.
		Invalidate: a.navIconPickerChanged, Notify: a.notice,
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
		a.refreshSidebar()
		a.refreshOverlays()
		a.invalidate()
	}
}

// ---- Rename everywhere ----

// typeRenameEverywhere is one "rename this type everywhere" operation: the
// dialog's projection, the vault it was opened on, and the cancellation of a
// run in flight. Every field is read and written on the UI thread; the worker
// reports back through onMain.
type typeRenameEverywhere struct {
	open         bool
	collectionID string
	// oldValue is the authored frontmatter spelling being renamed. The row
	// groups spellings case-insensitively, but only this exact value can be
	// rewritten byte-for-byte.
	oldValue string
	oldLabel string
	newName  string
	checking bool
	// paths are the notes the reference scan found, kept for the dirty-open-
	// note check before applying.
	paths   []string
	count   int
	running bool
	done    int
	total   int
	cancel  context.CancelFunc
	errText string
	result  string
	undoID  string
	session *applicationvault.VaultSession
	root    string
}

// lastTypeRename is what undo needs after a successful run: the journal id,
// the collection IDs whose display entries moved, and whether that move
// happened (a failed registry write must not be undone twice).
type lastTypeRename struct {
	id              string
	oldCollectionID string
	newCollectionID string
	oldValue        string
	newValue        string
	registryMoved   bool
}

// typeRenameService adapts the symbols engine to the vault the dialog was
// opened on. The session and root are captured by the caller so the worker
// never reads mutable App fields.
func (a *App) typeRenameService(session *applicationvault.VaultSession, root string) (*applicationvault.TypeRenameService, error) {
	write := a.renameState.write
	if write == nil {
		write = func(p string, data []byte) error {
			_, err := platform.WriteAtomic(p, ".muse-rename-*.tmp", data, 0o644)
			return err
		}
	}
	return applicationvault.NewTypeRenameService(applicationvault.TypeRenameOptions{
		Root: root, Vault: session, Write: write,
	})
}

// openTypeRenameEverywhere starts the dialog with an asynchronous reference
// count, so opening a large vault does not stall the frame.
func (a *App) openTypeRenameEverywhere(collectionID string) {
	if a == nil || collectionID == "" {
		return
	}
	if a.root == "" || a.workspace.vault == nil || !a.workspace.vaultSnapshot.Ready {
		a.notice(i18n.VaultOpenFirst())
		return
	}
	a.refreshLibrary()
	collection, ok := a.library.snapshot.Collection(collectionID)
	if !ok || collection.Kind != library.Type {
		return
	}
	st := &typeRenameEverywhere{
		open: true, collectionID: collectionID, oldLabel: a.typeLabel(collection),
		oldValue: a.typeFrontmatterValue(collection), count: -1,
		session: a.workspace.vault, root: a.root,
	}
	a.renameState.everywhere = st
	if st.oldValue == "" {
		// A type named by no note has nothing to rewrite; the dialog still
		// offers the display-only rename.
		st.count = 0
		a.refreshOverlays()
		a.invalidate()
		return
	}
	st.checking = true
	a.refreshOverlays()
	a.invalidate()
	go a.scanTypeRenameReferences(st)
}

// scanTypeRenameReferences asks the engine how many notes carry the type.
func (a *App) scanTypeRenameReferences(st *typeRenameEverywhere) {
	svc, err := a.typeRenameService(st.session, st.root)
	var locations []vaultmigration.Location
	if err == nil {
		locations, err = svc.References(vaultmigration.Symbol{Kind: vaultmigration.Type, Name: st.oldValue})
	}
	a.onMain(func() {
		if a.renameState.everywhere != st {
			return
		}
		st.checking = false
		if err != nil {
			st.errText = typeRenameErrorText(err)
			a.refreshOverlays()
			a.invalidate()
			return
		}
		st.paths = make([]string, 0, len(locations))
		for _, location := range locations {
			st.paths = append(st.paths, location.Path)
		}
		st.count = len(locations)
		a.refreshOverlays()
		a.invalidate()
	})
}

// updateTypeRenameEverywhereDraft keeps the typed name across frames.
func (a *App) updateTypeRenameEverywhereDraft(name string) {
	if a == nil || a.renameState.everywhere == nil || !a.renameState.everywhere.open {
		return
	}
	a.renameState.everywhere.newName = name
	a.invalidate()
}

// confirmTypeRenameEverywhere refuses while a note it would rewrite is open
// with unsaved edits: the engine cannot merge a buffer it cannot see, and
// saving for the user would hide the change. Everything else is planned and
// applied off the UI thread.
func (a *App) confirmTypeRenameEverywhere(name string) {
	st := a.renameState.everywhere
	if a == nil || st == nil || !st.open || st.checking || st.running || st.count <= 0 {
		return
	}
	name = strings.TrimSpace(name)
	st.newName = name
	if a.workspace.vault != st.session || a.root != st.root {
		st.errText = i18n.TypeRenameEverywhereVaultChanged()
		a.refreshOverlays()
		a.invalidate()
		return
	}
	switch {
	case name == "":
		st.errText = i18n.TypeRenameEverywhereEmptyName()
		a.refreshOverlays()
		a.invalidate()
		return
	case name == st.oldValue:
		st.errText = i18n.TypeRenameEverywhereNoChange()
		a.refreshOverlays()
		a.invalidate()
		return
	}
	if dirty := a.dirtyOpenNote(st.paths); dirty != "" {
		a.notice(i18n.TypeRenameEverywhereDirtyOpenNote(filepath.Base(dirty)))
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	st.running = true
	st.cancel = cancel
	st.errText = ""
	st.done, st.total = 0, st.count
	a.refreshOverlays()
	a.invalidate()
	go a.runTypeRenameEverywhere(ctx, st, name)
}

// runTypeRenameEverywhere plans from the current index, then applies the plan
// as one transaction. Progress is posted to the UI thread; cancellation is the
// engine's rollback.
func (a *App) runTypeRenameEverywhere(ctx context.Context, st *typeRenameEverywhere, newName string) {
	svc, err := a.typeRenameService(st.session, st.root)
	var edit vaultmigration.WorkspaceEdit
	var migration vaultmigration.Migration
	if err == nil {
		edit, err = svc.Rename(vaultmigration.Symbol{Kind: vaultmigration.Type, Name: st.oldValue}, newName)
	}
	if err == nil {
		migration, err = svc.Apply(ctx, edit, func(done, total int) {
			a.onMain(func() {
				if a.renameState.everywhere != st {
					return
				}
				st.done, st.total = done, total
				if total > 0 {
					a.notice(i18n.TypeRenameEverywhereProgress(done, total))
				}
			})
		})
	}
	a.onMain(func() {
		a.finishTypeRenameEverywhere(st, edit, migration, err)
	})
}

// finishTypeRenameEverywhere presents the outcome and, after a successful
// apply, moves the display registry and asks the vault to re-index the files.
// A rollback reaches here with an error, so the registry is untouched.
func (a *App) finishTypeRenameEverywhere(st *typeRenameEverywhere, edit vaultmigration.WorkspaceEdit, migration vaultmigration.Migration, err error) {
	if a == nil || a.renameState.everywhere != st {
		return
	}
	if st.cancel != nil {
		// Releasing the context is safe after a completed run too; a cancelled
		// one has already fired it.
		st.cancel()
		st.cancel = nil
	}
	st.running = false
	if err != nil {
		st.errText = typeRenameErrorText(err)
		a.notice(st.errText)
		a.refreshOverlays()
		a.invalidate()
		return
	}

	oldID := st.collectionID
	newID := library.TypeCollectionID(migration.NewName)
	registryErr := error(nil)
	// A vault switch while the worker ran means the display store now belongs
	// to another vault; leave it alone and report the rename's file result.
	if a.workspace.vault == st.session && a.renameState.display != nil {
		registryErr = a.renameState.display.migrateType(oldID, newID)
	}
	paths := make([]string, len(migration.Files))
	for i, file := range migration.Files {
		paths[i] = file.Path
	}
	a.refreshAfterTypeRename(st.session, paths)
	a.renameState.undo = &lastTypeRename{
		id: migration.ID, oldCollectionID: oldID, newCollectionID: newID,
		registryMoved: registryErr == nil && a.renameState.display != nil && a.workspace.vault == st.session,
	}

	completion := i18n.TypeRenameEverywhereDone(len(migration.Files))
	if len(edit.Skipped) > 0 {
		completion += " " + i18n.TypeRenameEverywhereSkipped(len(edit.Skipped), typeRenameSkipText(edit.Skipped))
	}
	if registryErr != nil {
		completion += " " + i18n.TypeRenameEverywhereRegistryFailed(registryErr.Error())
	}
	st.result = completion
	st.undoID = migration.ID
	if st.newName != migration.NewName {
		st.newName = migration.NewName
	}
	a.notice(completion)
	a.refreshOverlays()
	a.invalidate()
}

// cancelTypeRenameEverywhereRun asks the engine to stop; its rollback restores
// every file already written before the cancelled result arrives.
func (a *App) cancelTypeRenameEverywhereRun() {
	if a == nil || a.renameState.everywhere == nil || !a.renameState.everywhere.running || a.renameState.everywhere.cancel == nil {
		return
	}
	a.renameState.everywhere.cancel()
	a.notice(i18n.TypeRenameEverywhereCanceling())
}

// closeTypeRenameEverywhere dismisses the dialog. A run in flight is not
// cancelled here: its cancel button is the explicit way to stop it.
func (a *App) closeTypeRenameEverywhere() {
	if a == nil || a.renameState.everywhere == nil {
		return
	}
	if a.renameState.everywhere.running {
		return
	}
	a.renameState.everywhere = nil
	a.refreshOverlays()
	a.invalidate()
}

// dispatchTypeRenameEverywhere routes the dialog's typed intents.
func (a *App) dispatchTypeRenameEverywhere(action sidebar.TypeRenameEverywhereAction) {
	switch action.Kind {
	case sidebar.TypeRenameEverywhereDraft:
		a.updateTypeRenameEverywhereDraft(action.Name)
	case sidebar.TypeRenameEverywhereConfirm:
		a.confirmTypeRenameEverywhere(action.Name)
	case sidebar.TypeRenameEverywhereDismiss:
		a.closeTypeRenameEverywhere()
	case sidebar.TypeRenameEverywhereCancelRun:
		a.cancelTypeRenameEverywhereRun()
	case sidebar.TypeRenameEverywhereDisplayOnly:
		if a.renameState.everywhere == nil {
			return
		}
		collectionID := a.renameState.everywhere.collectionID
		a.renameState.everywhere = nil
		a.refreshOverlays()
		a.beginTypeRename(collectionID)
	case sidebar.TypeRenameEverywhereUndo:
		a.undoTypeRename()
	}
}

// typeRenameModel projects the dialog state for the view.
func (a *App) typeRenameModel() sidebar.TypeRenameEverywhereModel {
	st := a.renameState.everywhere
	if st == nil {
		return sidebar.TypeRenameEverywhereModel{}
	}
	return sidebar.TypeRenameEverywhereModel{
		Open: st.open, OldLabel: st.oldLabel, NewName: st.newName,
		Checking: st.checking, Count: st.count, Running: st.running,
		Done: st.done, Total: st.total, Error: st.errText, Result: st.result,
		UndoAvailable: st.undoID != "" && a.renameState.undo != nil && a.renameState.undo.id == st.undoID,
	}
}

// typeFrontmatterValue is the authored spelling the type row groups. The
// label is derived from the first note in the row's display order, so that
// note's value is the one a rename can rewrite exactly.
func (a *App) typeFrontmatterValue(collection library.Collection) string {
	if a == nil {
		return ""
	}
	for _, i := range collection.Notes {
		if i < 0 || i >= len(a.library.snapshot.Notes) {
			continue
		}
		if value := strings.TrimSpace(a.library.snapshot.Notes[i].Type); value != "" {
			return value
		}
	}
	return ""
}

// dirtyOpenNote names the open pane whose unsaved buffer overlaps the paths a
// rename would write. A pane that is saving counts as dirty: its write and the
// rename would race for the same bytes.
func (a *App) dirtyOpenNote(relPaths []string) string {
	if a == nil || len(relPaths) == 0 {
		return ""
	}
	wanted := make(map[string]bool, len(relPaths))
	for _, rel := range relPaths {
		if absolute, ok := a.absoluteVaultPath(rel); ok {
			wanted[filepath.Clean(absolute)] = true
		}
	}
	for _, pane := range a.paneDocumentsSnapshot() {
		if pane == nil || pane.content == nil {
			continue
		}
		snapshot := pane.content.Snapshot()
		if snapshot.Path == "" || !wanted[filepath.Clean(snapshot.Path)] {
			continue
		}
		if snapshot.Dirty || pane.content.PersistenceState().IsSaving() {
			return snapshot.Path
		}
	}
	return ""
}

// refreshAfterTypeRename re-indexes the written notes and reloads any open
// pane through the document workflow, which is the same external-change path
// the watcher uses. The buffers were clean when the run started, so this is a
// plain reload rather than a merge.
func (a *App) refreshAfterTypeRename(session *applicationvault.VaultSession, relPaths []string) {
	if a == nil || session == nil || a.workspace.vault != session {
		return
	}
	if a.workspace.vault != nil {
		_ = a.workspace.vault.Refresh(relPaths...)
	}
	if len(relPaths) == 0 {
		return
	}
	wanted := make(map[string]bool, len(relPaths))
	for _, rel := range relPaths {
		if absolute, ok := a.absoluteVaultPath(rel); ok {
			wanted[filepath.Clean(absolute)] = true
		}
	}
	for _, pane := range a.paneDocumentsSnapshot() {
		if pane == nil || pane.content == nil {
			continue
		}
		if wanted[filepath.Clean(pane.content.Snapshot().Path)] {
			a.reconcilePaneDocument(pane)
		}
	}
	a.refreshLibrary()
}

// undoTypeRename reverses the most recent successful rename, including the
// display entries when they moved. The engine refuses with ErrConflict if any
// file changed since; nothing is written in that case.
func (a *App) undoTypeRename() {
	if a == nil || a.renameState.undo == nil {
		a.notice(i18n.TypeRenameUndoUnavailable())
		return
	}
	last := *a.renameState.undo
	a.renameState.undo = nil
	if st := a.renameState.everywhere; st != nil && st.undoID == last.id {
		st.undoID = ""
		st.errText = ""
	}
	session, root := a.workspace.vault, a.root
	if session == nil {
		a.renameState.undo = &last
		a.notice(i18n.TypeRenameUndoUnavailable())
		return
	}
	a.notice(i18n.TypeRenameUndoing())
	go func() {
		svc, err := a.typeRenameService(session, root)
		var migration vaultmigration.Migration
		if err == nil {
			migration, err = svc.Undo(last.id)
		}
		a.onMain(func() {
			if err != nil {
				if a.renameState.undo == nil {
					a.renameState.undo = &last
				}
				if st := a.renameState.everywhere; st != nil {
					st.undoID = last.id
				}
				if errors.Is(err, vaultmigration.ErrConflict) {
					a.notice(i18n.TypeRenameUndoConflict())
				} else {
					a.notice(i18n.TypeRenameUndoFailed(err.Error()))
				}
				a.invalidate()
				return
			}
			if last.registryMoved && a.renameState.display != nil {
				if registryErr := a.renameState.display.migrateType(last.newCollectionID, last.oldCollectionID); registryErr != nil {
					a.notice(i18n.TypeRenameEverywhereRegistryFailed(registryErr.Error()))
				}
			}
			paths := make([]string, len(migration.Files))
			for i, file := range migration.Files {
				paths[i] = file.Path
			}
			a.refreshAfterTypeRename(session, paths)
			if st := a.renameState.everywhere; st != nil && st.undoID == "" {
				st.result = i18n.TypeRenameUndone(len(migration.Files))
			}
			a.notice(i18n.TypeRenameUndone(len(migration.Files)))
			a.invalidate()
		})
	}()
}

// typeRenameErrorText turns engine refusals into readable dialog text. The
// sentinels are matched, not the strings, so the messages stay localisable.
func typeRenameErrorText(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return i18n.TypeRenameEverywhereCanceled()
	case errors.Is(err, vaultmigration.ErrUnsafeValue):
		return i18n.TypeRenameEverywhereUnsafeValue()
	case errors.Is(err, vaultmigration.ErrDuplicateKey):
		var fileErr *vaultmigration.FileError
		if errors.As(err, &fileErr) {
			return i18n.TypeRenameEverywhereDuplicateKey(fileErr.Path)
		}
		return i18n.TypeRenameEverywhereDuplicateKey("")
	case errors.Is(err, vaultmigration.ErrConflict):
		return i18n.TypeRenameEverywhereConflict()
	case errors.Is(err, vaultmigration.ErrNoChange):
		return i18n.TypeRenameEverywhereNoChange()
	case errors.Is(err, vaultmigration.ErrNoReferences):
		return i18n.TypeRenameEverywhereNoReferences()
	case errors.Is(err, vaultmigration.ErrInvalidSymbol):
		return i18n.TypeRenameEverywhereInvalidName()
	default:
		return i18n.TypeRenameEverywhereFailed(err.Error())
	}
}

// typeRenameSkipText lists why notes were left alone. Paths come first so a
// user can open the note the engine could not rewrite.
func typeRenameSkipText(skipped []vaultmigration.FileIssue) string {
	// A large vault can skip many notes; name a few so the notice stays a
	// notice, and let the count carry the rest.
	parts := make([]string, 0, len(skipped))
	for i, issue := range skipped {
		if i == maxReportedSkips {
			parts = append(parts, "…")
			break
		}
		reason := "—"
		if issue.Err != nil {
			reason = issue.Err.Error()
		}
		parts = append(parts, fmt.Sprintf("%s: %s", issue.Path, reason))
	}
	return strings.Join(parts, "；")
}

const maxReportedSkips = 3

// ---- Recovery after an interrupted run ----

// typeRenameUndoWindow bounds how long a recovered rename is offered by the
// "撤销重命名" command. The run's in-memory handle died with the crashed
// process, so the journal stands in for it only while the rename is recent
// enough for the user to still mean it; an older journal is completed in the
// files and quietly left unundoable.
const typeRenameUndoWindow = 24 * time.Hour

// typeRenameRecovery is one startup pass over a vault's rename journals. It
// belongs to one vault session and runs off the UI thread; running and done are
// its life cycle, which a frame and a test both observe, and the counts are what
// it resolved.
type typeRenameRecovery struct {
	session *applicationvault.VaultSession
	root    string
	running bool
	done    bool
	// The counts are the journals Recover reported work on, by outcome.
	completed int
	restored  int
	failed    int
}

// startTypeRenameRecovery begins resolving the journals an interrupted rename
// left behind, once the vault index is ready to be refreshed after it. The pass
// is started, never awaited: recovery writes notes, and the frame that started
// it still has to paint.
func (a *App) startTypeRenameRecovery() {
	if a == nil || a.workspace.vault == nil || !a.workspace.vaultSnapshot.Ready {
		return
	}
	session := a.workspace.vault
	if pass := a.renameState.recover; pass != nil && pass.session == session {
		return
	}
	root := a.root
	if root == "" {
		root = a.workspace.vaultSnapshot.Root
	}
	if root == "" {
		return
	}
	pass := &typeRenameRecovery{session: session, root: root, running: true}
	a.renameState.recover = pass
	go a.recoverTypeRenameJournals(pass)
}

// recoverTypeRenameJournals resolves the journals on a worker goroutine. The
// seam is a test's only access to that goroutine: production leaves it nil.
func (a *App) recoverTypeRenameJournals(pass *typeRenameRecovery) {
	if seam := a.renameState.recoverSeam; seam != nil {
		seam()
	}
	svc, err := a.typeRenameService(pass.session, pass.root)
	var recovered []applicationvault.TypeRenameRecovery
	if err == nil {
		recovered, err = svc.Recover(context.Background())
	}
	a.onMain(func() { a.finishTypeRenameRecovery(pass, recovered, err) })
}

// finishTypeRenameRecovery reports the pass's one outcome and brings the app up
// to date. Nothing was interrupted is the common case and stays silent; any
// failure is a notice, never a dialog: a broken journal must not hold the app
// closed.
func (a *App) finishTypeRenameRecovery(pass *typeRenameRecovery, recovered []applicationvault.TypeRenameRecovery, err error) {
	if a == nil || a.renameState.recover != pass {
		return
	}
	pass.running, pass.done = false, true
	// A vault switch while the pass ran moved the files but took this
	// session's index with it; the next vault's own startup reads them.
	if a.workspace.vault != pass.session {
		return
	}
	parts := make([]string, 0, 3)
	var paths []string
	for _, result := range recovered {
		paths = append(paths, result.Files...)
		switch result.Outcome {
		case vaultmigration.RecoveryCompleted:
			pass.completed++
		case vaultmigration.RecoveryRestored:
			pass.restored++
		default:
			pass.failed++
			parts = append(parts, i18n.TypeRenameRecoveryJournalFailed(result.ID, recoveryReason(result.Err)))
		}
	}
	if err != nil {
		parts = append(parts, i18n.TypeRenameRecoveryFailed(err.Error()))
	}
	if len(recovered) == 0 && err == nil {
		return
	}

	// The notes changed underneath the open panes: reload them through the
	// same external-change path a rename's own finish uses, then rebuild the
	// library so the sidebar and the open notes agree.
	if len(paths) > 0 {
		a.refreshAfterTypeRename(pass.session, paths)
	} else if len(recovered) > 0 {
		// A journal whose file list could not be read still changed the disk;
		// rebuild the whole index rather than trust a partial path list.
		_ = pass.session.Refresh()
		a.refreshLibrary()
	}
	for _, result := range recovered {
		if moveErr := a.finishRecoveredTypeDisplay(result); moveErr != nil {
			parts = append(parts, i18n.TypeRenameEverywhereRegistryFailed(moveErr.Error()))
		}
	}
	if text := typeRenameRecoveryText(pass.completed, pass.restored); text != "" {
		parts = append([]string{text}, parts...)
	}
	if len(parts) > 0 {
		a.notice(strings.Join(parts, " "))
	}
	a.invalidate()
}

// finishRecoveredTypeDisplay completes what the interrupted process never got
// to. A completed recovery moved the notes, so display entries still keyed by
// the old collection ID belong to the new one; the journal's symbol and new
// name are the record of both IDs. A restored recovery put the notes back and
// leaves the registry alone.
func (a *App) finishRecoveredTypeDisplay(result applicationvault.TypeRenameRecovery) error {
	if a == nil || result.Outcome != vaultmigration.RecoveryCompleted || result.Symbol.Kind != vaultmigration.Type {
		return nil
	}
	oldID := library.TypeCollectionID(result.Symbol.Name)
	newID := library.TypeCollectionID(result.NewName)
	if oldID == "" || newID == "" || oldID == newID {
		return nil
	}
	var moveErr error
	moved := false
	if a.renameState.display != nil {
		pending := a.renameState.display.iconID(oldID) != "" || a.renameState.display.label(oldID) != ""
		moveErr = a.renameState.display.migrateType(oldID, newID)
		// A failed move left the pair under the old ID on purpose, so undo
		// must not try to move it back later.
		moved = pending && moveErr == nil
	}
	if time.Since(result.CreatedAt) <= typeRenameUndoWindow {
		a.renameState.undo = &lastTypeRename{
			id: result.ID, oldCollectionID: oldID, newCollectionID: newID,
			oldValue: result.Symbol.Name, newValue: result.NewName,
			registryMoved: moved,
		}
	}
	return moveErr
}

// typeRenameRecoveryText is the one notice a pass with work shows.
func typeRenameRecoveryText(completed, restored int) string {
	switch {
	case completed > 0 && restored > 0:
		return i18n.TypeRenameRecoveryMixed(completed, restored)
	case completed > 0:
		return i18n.TypeRenameRecoveryCompleted(completed)
	case restored > 0:
		return i18n.TypeRenameRecoveryRolledBack(restored)
	default:
		return ""
	}
}

// recoveryReason names why a journal could not be resolved. The journal is the
// only handle the user has, so an unnamed failure is not useful.
func recoveryReason(err error) string {
	if err == nil {
		return "—"
	}
	return err.Error()
}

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
	a.notice(i18n.DocumentCopiedPath())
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

// trashVaultItem moves one vault-relative item into the vault's own .trash
// folder. A dot-prefixed folder is already outside the tree, search and the
// agent's workspace, so the item leaves the UI without being deleted: it stays
// on disk, numbered if its name is taken there. Restoring it is deliberately
// out of scope; the user can move it back by hand.
func (a *App) trashVaultItem(relative string) {
	if a == nil || a.root == "" || strings.TrimSpace(relative) == "" {
		return
	}
	relative = filepath.ToSlash(filepath.Clean(filepath.FromSlash(relative)))
	if relative == ".trash" || strings.HasPrefix(relative, ".trash/") {
		return
	}
	source, ok := a.absoluteVaultPath(relative)
	if !ok {
		return
	}
	if _, err := os.Lstat(source); err != nil {
		return
	}
	trash := filepath.Join(a.root, ".trash")
	if err := os.MkdirAll(trash, 0o755); err != nil {
		a.notice(i18n.CommonMoveFailed(err.Error()))
		return
	}
	// Close before moving: applyTreeMoves would otherwise carry a tab showing
	// the document to its new path inside the trash, where nothing can show it.
	a.closeTabsUnder(source)
	// The selection follows the removed row; no row in .trash can keep it.
	if pathAtOrInside(source, a.sidebar.selectedPath) {
		a.sidebar.selectedPath = ""
	}
	// The move use case numbers a name already in the trash and drives the
	// tree, the catalog and the home projection the way any move does.
	a.moveTreeEntries([]string{source}, trash)
}

// closeTabsUnder closes every tab whose panes show source or a document inside
// it, through closeTab so panes and the persisted workspace follow the same
// path a click on a tab's close button takes.
func (a *App) closeTabsUnder(source string) {
	if a == nil || source == "" {
		return
	}
	var closing []workspace.TabID
	for _, tab := range a.tabsSnapshot().Tabs {
		for _, pane := range tab.Panes() {
			if pathAtOrInside(source, pane.Document.Path) {
				closing = append(closing, tab.ID)
				break
			}
		}
	}
	for _, id := range closing {
		a.closeTab(id)
	}
}

// pathAtOrInside reports whether path is parent or a document inside it.
func pathAtOrInside(parent, path string) bool {
	if parent == "" || path == "" {
		return false
	}
	parent, path = filepath.Clean(parent), filepath.Clean(path)
	return path == parent || strings.HasPrefix(path, parent+string(filepath.Separator))
}

// moveVaultFolders lists every folder in the vault as a vault-relative path,
// in the order the tree shows folders: depth first, names compared without
// case. The catalog is walked when a Move To menu opens, so a large vault
// costs one walk per menu rather than one per frame.
func (a *App) moveVaultFolders() []string {
	if a == nil || a.root == "" || a.workspace.vault == nil {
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
	for _, tab := range a.tabsSnapshot().Tabs {
		if tab.ID != keep {
			a.closeTab(tab.ID)
		}
	}
	if a.tabsSnapshot().ActiveTab != keep {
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
	if a.features.settings == nil || a.features.settings.Runtime().Editor.Wikilinks {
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
	a.notice(i18n.CommonCopiedLink())
	a.invalidate()
}

// revealInSidebar opens the folders around a vault file, so the tree shows it
// where it sits: the same reveal the document's own navigation does, forced
// again because the file may already be the one the tree last revealed.
func (a *App) revealInSidebar(relative string) {
	if a == nil || relative == "" {
		return
	}
	a.panelState.treeRevealedFor = ""
	a.revealSidebarNote(relative)
	a.invalidate()
}
