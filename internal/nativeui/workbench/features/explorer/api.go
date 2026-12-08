// Package explorer is the public NativeUI boundary for vault navigation.
//
// It exposes the tree's stable presentation handle and value types without
// exposing the implementation package path to workbench composition code.
// Product actions are represented as typed intents and routed by the shell;
// catalog and mutation policy remain in application/vault.
package explorer

import (
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/explorer/filetree"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/interactions/commands"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/interactions/dragdrop"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/interactions/keybindings"
)

// Controller owns Explorer's per-window transient presentation state. It is
// safe to retain for the lifetime of the native window and contains no vault
// or application object.
type Controller struct {
	state         *filetree.Handle
	treeSequences *keybindings.KeySequenceMatcher
	keymap        string
}

// Row and RecentItem are detached values used by the workbench projection.
type Row = filetree.Row
type RecentItem = filetree.RecentItem

// DragItem is the Explorer-owned semantic payload. Other features adapt it to
// their own transfer representation at the workbench boundary.
type DragItem = dragdrop.VaultItem

func NewController() *Controller { return &Controller{state: filetree.NewHandle()} }

func (controller *Controller) handle() *filetree.Handle {
	if controller == nil {
		return nil
	}
	if controller.state == nil {
		controller.state = filetree.NewHandle()
	}
	return controller.state
}

// CreateTarget resolves the directory in which a create command should run.
// The caller supplies the cached selected-entry kind so this presentation
// controller does not perform filesystem I/O.
func (controller *Controller) CreateTarget(root, selected string, selectedDirectory bool) string {
	if controller == nil {
		return root
	}
	return controller.handle().CreateTarget(root, selected, selectedDirectory)
}

// The value aliases below are the public Explorer vocabulary. Callers build a
// snapshot from application-owned data, render it, and route the typed action
// to the application/workbench owner.
type (
	Command              = filetree.Command
	CommandID            = filetree.CommandID
	CatalogEntry         = filetree.CatalogEntry
	CatalogPort          = filetree.CatalogPort
	Clipboard            = filetree.Clipboard
	ClipboardKind        = filetree.ClipboardKind
	DragOperationDisplay = filetree.DragOperationDisplay
	DragOperationKind    = filetree.DragOperationKind
	DragPreviewState     = filetree.DragPreviewState
	DropHoverState       = filetree.DropHoverState
	DropTargetRange      = filetree.DropTargetRange
	Entry                = filetree.Entry
	KeyCommand           = filetree.KeyCommand
	KeyOperation         = filetree.KeyOperation
	TreeBindingArgs      = filetree.TreeBindingArgs
	TreeBinding          = filetree.TreeBinding
	StandardTreeBindings = filetree.StandardTreeBindings
	VimTreeBindings      = filetree.VimTreeBindings
)

type ActionKind uint8

const (
	SelectEntry ActionKind = iota + 1
	NavigateEntry
	SubmitEntry
	ToggleEntry
	OpenEntry
	OpenRecent
	InvokeCommand
	DropEntries
	InvokeContextCommand
	HoverEntry
	LeaveEntry
	StartDrag
	BeginNativeHandoff
	EndDrag
	DropNative
	ImportFiles
	CreateFile
	CreateFolder
	TrashEntries
)

// Action is a feature-owned, typed presentation intent. The root router maps
// cross-feature intents to application/workspace APIs.
type Action struct {
	Kind      ActionKind
	ID        string
	Index     int
	CommandID CommandID
	ItemIDs   []string
	Payload   DragItem
	Modifiers ui.Modifiers
	Offer     transfer.Offer
	Drop      transfer.Drop
	Paths     []string
	Directory string
	Bounds    ui.Rect
	Recent    RecentItem
}

type DragPort struct {
	Make func(entryID string, selectedIDs []string) DragItem
	IDs  func(DragItem) []string
}

// ActionPorts are narrow application capabilities used by Explorer's action
// workflow. Root composition supplies them; Explorer owns the feature flow.
type ActionPorts struct {
	CreateNote   func(directory string) (string, error)
	CreateFolder func(directory string) error
	Open         func(string)
	OnError      func(error)
	Invalidate   func()
}

// HandleAction runs Explorer-owned file creation requests through injected
// application capabilities. It returns whether the action was consumed.
func HandleAction(action Action, ports ActionPorts) bool {
	if action.Kind != CreateFile && action.Kind != CreateFolder {
		return false
	}
	if action.Directory == "" {
		return true
	}
	var err error
	switch action.Kind {
	case CreateFile:
		if ports.CreateNote == nil {
			return true
		}
		var path string
		path, err = ports.CreateNote(action.Directory)
		if err == nil && ports.Open != nil {
			ports.Open(path)
		}
	case CreateFolder:
		if ports.CreateFolder == nil {
			return true
		}
		err = ports.CreateFolder(action.Directory)
	}
	if err != nil {
		if ports.OnError != nil {
			ports.OnError(err)
		}
	} else if ports.Invalidate != nil {
		ports.Invalidate()
	}
	return true
}

// TrashAction resolves a dropped row to the selected group when the row is
// already selected; otherwise only that row is included.
func (c *Controller) TrashAction(item DragItem) Action {
	paths := []string{item.Path}
	if item.Path != "" && c.IsSelected(item.Path) {
		paths = c.SelectedIDs()
	}
	if item.Path == "" {
		paths = nil
	}
	return Action{Kind: TrashEntries, ItemIDs: paths, Payload: item}
}

const (
	CommandCreateFile   = filetree.CommandCreateFile
	CommandCreateFolder = filetree.CommandCreateFolder
	CommandPaste        = filetree.CommandPaste
	CommandCollapse     = filetree.CommandCollapse
	CommandCopy         = filetree.CommandCopy
	CommandCut          = filetree.CommandCut
	CommandChangeIcon   = filetree.CommandChangeIcon
	CommandCopyRelative = filetree.CommandCopyRelative
	CommandCopyAbsolute = filetree.CommandCopyAbsolute
	CommandRename       = filetree.CommandRename
	CommandTrash        = filetree.CommandTrash
	CommandReveal       = filetree.CommandReveal
	CommandOpenFile     = filetree.CommandOpenFile
	CommandOpenFolder   = filetree.CommandOpenFolder

	KeyEnsureFocus                = filetree.KeyEnsureFocus
	KeyFocus                      = filetree.KeyFocus
	KeyToggleExpanded             = filetree.KeyToggleExpanded
	KeyNavigate                   = filetree.KeyNavigate
	KeySelectRange                = filetree.KeySelectRange
	KeyCloseNode                  = filetree.KeyCloseNode
	KeyCollapseAll                = filetree.KeyCollapseAll
	KeySelectAll                  = filetree.KeySelectAll
	KeyToggleSelection            = filetree.KeyToggleSelection
	KeyInvertSelection            = filetree.KeyInvertSelection
	ClipboardCopy                 = filetree.ClipboardCopy
	ClipboardCut                  = filetree.ClipboardCut
	DragOperationNone             = filetree.DragOperationNone
	DragOperationMoveToFolder     = filetree.DragOperationMoveToFolder
	DragOperationMoveToTrash      = filetree.DragOperationMoveToTrash
	DragOperationInsertIntoEditor = filetree.DragOperationInsertIntoEditor

	CatalogFile      = filetree.CatalogFile
	CatalogDirectory = filetree.CatalogDirectory
)

// HandleKey maps a panel keystroke to a typed Explorer command. The caller
// supplies the active keymap and routes any returned workbench action.
func (controller *Controller) HandleKey(mods ui.Modifiers, key ui.Key, keymap string) (TreeBinding, bool) {
	if controller == nil {
		return TreeBinding{}, false
	}
	if controller.keymap != "" && controller.keymap != keymap {
		controller.CancelKeySequence()
	}
	controller.keymap = keymap
	if keymap == "vim" {
		if name := keyStrokeName(key); name != "" {
			if binding, handled := controller.feedTreeSequence(keybindings.KeyStroke{Key: name, Mods: keybindingModifiers(mods)}); handled {
				return binding, true
			}
		}
	} else {
		controller.CancelKeySequence()
	}
	binding := StandardTreeBindings{}.Resolve(mods, key)
	if !binding.Handled && keymap == "vim" {
		binding = VimTreeBindings{}.Resolve(mods, key)
	}
	return binding, binding.Handled
}

func (controller *Controller) CancelKeySequence() {
	if controller != nil && controller.treeSequences != nil {
		controller.treeSequences.Cancel()
	}
}

func (controller *Controller) SetKeymap(keymap string) bool {
	if controller == nil {
		return false
	}
	changed := controller.keymap != "" && controller.keymap != keymap
	if changed {
		controller.CancelKeySequence()
	}
	controller.keymap = keymap
	return changed
}

func (controller *Controller) TreeSequencePending() bool {
	return controller != nil && controller.treeSequences != nil && controller.treeSequences.Pending()
}

func (controller *Controller) feedTreeSequence(stroke keybindings.KeyStroke) (TreeBinding, bool) {
	if controller.treeSequences == nil {
		controller.treeSequences, _ = keybindings.NewKeySequenceMatcher(800*time.Millisecond, nil, VimTreeBindings{}.Sequences()...)
	}
	for attempt := 0; attempt < 2; attempt++ {
		result := controller.treeSequences.Match(stroke)
		if result.ActionID != "" {
			args := TreeBindingArgs{}
			args.Delta, _ = result.Values["delta"].(int)
			args.Direction, _ = result.Values["direction"].(int)
			args.Index, args.HasIndex = result.Values["index"].(int)
			args.TargetID, _ = result.Values["path"].(string)
			return TreeBinding{Action: result.ActionID, Args: args, Handled: true}, true
		}
		if !result.Reprocess {
			return TreeBinding{}, result.Handled
		}
	}
	return TreeBinding{}, true
}

func keyStrokeName(key ui.Key) string {
	if key >= ui.KeyA && key <= ui.KeyZ {
		return string(rune('A' + key - ui.KeyA))
	}
	if key >= ui.Key0 && key <= ui.Key9 {
		return string(rune('0' + key - ui.Key0))
	}
	switch key {
	case ui.KeyEscape:
		return "Escape"
	case ui.KeyLeft:
		return "Left"
	case ui.KeyRight:
		return "Right"
	case ui.KeyUp:
		return "Up"
	case ui.KeyDown:
		return "Down"
	}
	return ""
}

func keybindingModifiers(mods ui.Modifiers) uint32 {
	var value uint32
	if mods&ui.Shift != 0 {
		value |= keybindings.ModShift
	}
	if mods&ui.Alt != 0 {
		value |= keybindings.ModAlt
	}
	if mods&ui.Cmd != 0 {
		value |= keybindings.ModPrimary
	}
	if ui.Cmd != ui.Ctrl && mods&ui.Ctrl != 0 {
		value |= keybindings.ModCtrl
	}
	if ui.Cmd != ui.Super && mods&ui.Super != 0 {
		value |= keybindings.ModSuper
	}
	return value
}

func BuildRows(controller *Controller, root string, catalog CatalogPort) []Row {
	return filetree.BuildRows(controller.handle(), root, catalog)
}

func ProjectChildren(root string, children []CatalogEntry, visible func(string) bool) []string {
	return filetree.ProjectChildren(root, children, visible)
}

func KeyCommandForAction(id commands.ActionID, args TreeBindingArgs, paths []string) (KeyCommand, bool) {
	return filetree.KeyCommandForAction(id, args, paths)
}

// Rows projects the current catalog snapshot through Explorer's expansion
// state and visible-row policy.
func (c *Controller) Rows(root string, catalog CatalogPort) []Row {
	return filetree.BuildRows(c.handle(), root, catalog)
}

// ApplyKeyAction translates a shared workbench action into a tree-owned state
// transition. It returns false when the action is not owned by Explorer.
func (c *Controller) ApplyKeyAction(id commands.ActionID, args TreeBindingArgs, preferredIDs []string, rows []Row) bool {
	command, ok := filetree.KeyCommandForAction(id, args, preferredIDs)
	if !ok {
		return false
	}
	c.handle().ApplyKey(command, rows)
	return true
}

// ActionForKeyBinding translates a resolved tree binding into a typed feature
// intent. Navigation and selection state transitions are applied separately
// through ApplyKeyAction so the host can keep editor routing explicit.
func (c *Controller) ActionForKeyBinding(binding TreeBinding, root, selected string, isDirectory func(string) bool) Action {
	switch binding.Action {
	case commands.ActionOpen:
		return Action{Kind: OpenEntry, ID: c.FocusID()}
	case commands.ActionCreateFile:
		return c.CreateAction(CreateFile, root, selected, isDirectory)
	case commands.ActionCreateFolder:
		return c.CreateAction(CreateFolder, root, selected, isDirectory)
	default:
		return Action{Kind: InvokeCommand, ID: string(binding.Action)}
	}
}

// ActionPaths returns selected paths in visible row order, with the focused
// row as fallback. The caller supplies the primary row for drag semantics.
func (c *Controller) ActionPaths(rows []Row, primary string) []string {
	return c.handle().SelectedPaths(rows, primary)
}

// DraggedPaths returns the selected set for a tree drag and drops descendants
// when their selected ancestor directory already covers them.
func (c *Controller) DraggedPaths(rows []Row, primary string, normalize func([]string) []string) []string {
	paths := []string{primary}
	if c.handle().IsSelected(primary) {
		paths = c.handle().SelectedPaths(rows, primary)
	}
	if normalize != nil {
		return normalize(paths)
	}
	return paths
}

func (c *Controller) ApplyKey(command KeyCommand, rows []Row) bool {
	return c.handle().ApplyKey(command, rows)
}
func (c *Controller) CaptureClipboard(paths []string, cut bool) Clipboard {
	return c.handle().CaptureClipboard(paths, cut)
}
func (c *Controller) ClearDropHover()       { c.handle().ClearDropHover() }
func (c *Controller) ClearDropTargetRange() { c.handle().ClearDropTargetRange() }
func (c *Controller) Clipboard() Clipboard  { return c.handle().Clipboard() }
func (c *Controller) CollapseAll()          { c.handle().CollapseAll() }
func (c *Controller) CreateAction(kind ActionKind, root, selected string, isDirectory func(string) bool) Action {
	if kind != CreateFile && kind != CreateFolder {
		return Action{}
	}
	selectedDirectory := selected != "" && isDirectory != nil && isDirectory(selected)
	return Action{Kind: kind, Directory: c.handle().CreateTarget(root, selected, selectedDirectory)}
}
func (c *Controller) DragOperationDisplay() DragOperationDisplay {
	return c.handle().DragOperationDisplay()
}
func (c *Controller) DragActive() bool                    { return c.handle().DragActive() }
func (c *Controller) DragPreview() DragPreviewState       { return c.handle().DragPreview() }
func (c *Controller) DropHover() DropHoverState           { return c.handle().DropHover() }
func (c *Controller) DropTargetRange() DropTargetRange    { return c.handle().DropTargetRange() }
func (c *Controller) ExpandedIDs() []string               { return c.handle().ExpandedIDs() }
func (c *Controller) FocusID() string                     { return c.handle().FocusID() }
func (c *Controller) InvalidateRows()                     { c.handle().InvalidateRows() }
func (c *Controller) IsExpanded(id string) bool           { return c.handle().IsExpanded(id) }
func (c *Controller) IsSelected(id string) bool           { return c.handle().IsSelected(id) }
func (c *Controller) PreviewBounds() ui.Rect              { return c.handle().PreviewBounds() }
func (c *Controller) PreviewID() string                   { return c.handle().PreviewID() }
func (c *Controller) RemapIDs(mapper func(string) string) { c.handle().RemapIDs(mapper) }
func (c *Controller) RemoveSelected(id string)            { c.handle().RemoveSelected(id) }
func (c *Controller) RetainCutPaths(moved []string)       { c.handle().RetainCutPaths(moved) }
func (c *Controller) SelectID(id string, mods ui.Modifiers, entries []Entry) {
	c.handle().SelectID(id, mods, entries)
}
func (c *Controller) SelectedIDs() []string { return c.handle().SelectedIDs() }
func (c *Controller) SelectedPaths(rows []Row, fallback string) []string {
	return c.handle().SelectedPaths(rows, fallback)
}
func (c *Controller) SetDragOperationDisplay(display DragOperationDisplay) {
	c.handle().SetDragOperationDisplay(display)
}
func (c *Controller) SetDragPreview(preview DragPreviewState) { c.handle().SetDragPreview(preview) }
func (c *Controller) SetDropTargetRange(target string, start, end int) {
	c.handle().SetDropTargetRange(target, start, end)
}
func (c *Controller) SetExpanded(id string, expanded bool) { c.handle().SetExpanded(id, expanded) }
func (c *Controller) SetFocusID(id string)                 { c.handle().SetFocusID(id) }
func (c *Controller) SetPreviewPopupHovered(hovered bool)  { c.handle().SetPreviewPopupHovered(hovered) }
func (c *Controller) SetScrollOffset(offset ui.Point)      { c.handle().SetScrollOffset(offset) }
func (c *Controller) SetSelection(ids []string)            { c.handle().SetSelection(ids) }
func (c *Controller) TrashTargetActive() bool              { return c.handle().TrashTargetActive() }
