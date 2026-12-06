// Package sidebar renders the application sidebar of the redesigned shell:
// the brand row, the collection navigation, top-level folder types and the
// note list.
//
// The package is a pure renderer. It receives a plain view model and
// dispatches typed user intents; navigation, collection membership, note
// loading and window operations belong to the application shell.
package sidebar

import (
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	doctypes "muse/document/types"
	"muse/locales"
	"muse/nativeui/workbench/framework/components/chrome"
	"muse/nativeui/workbench/framework/components/icons"
	"muse/nativeui/workbench/framework/components/reveal"
	"muse/nativeui/workbench/framework/components/thumbnail"
	"muse/nativeui/workbench/framework/dnd"
	"muse/nativeui/workbench/framework/motion"
	"muse/nativeui/workbench/framework/overflowfade"
	"muse/stylelab"
	"muse/theme"
	"muse/ui/scrollbar"
)

// Collection is one clickable organisational row: a built-in collection or a
// top-level vault folder. ID is opaque to this package.
type Collection struct {
	ID       string
	Label    string
	Icon     *ui.SVG
	Selected bool
	// Count is how many notes the collection holds; zero draws no number.
	Count int
	// Anchor receives the drawn row so the host can open a picker beside it,
	// as a tree row's does.
	Anchor func(ui.Element)
}

// TreeRow is one visible row of the vault's file tree: a folder with its
// depth and expansion, or a file. Path is opaque to this package and is
// handed back unchanged when the row is used.
type TreeRow struct {
	Path      string
	Title     string
	Depth     int
	Directory bool
	Expanded  bool
	Selected  bool
	// Count is how many items the folder holds directly; the host fills it
	// from the catalog it already walks, and zero shows nothing.
	Count int
	Icon  *ui.SVG
	// Thumbnail is a picture's ready thumbnail, drawn in the icon slot in
	// place of Icon. Nil keeps the icon: while the picture loads, when it is
	// not an image, or when it cannot be decoded.
	Thumbnail *ui.Bitmap
	// ContextCommands is the row's context menu, in the order it shows.
	ContextCommands []ContextCommand
	// Anchor receives the drawn row so the host can open a picker beside it.
	Anchor func(ui.Element)
}

// ContextCommand is one row context-menu entry. ID is opaque to this package.
type ContextCommand struct {
	ID      string
	Label   string
	Enabled bool
}

// ViewModel is the caller's projection of the sidebar. The host owns vault
// discovery, filtering, selection and localized labels.
type ViewModel struct {
	AppName   string
	VaultName string
	// VaultPath is the vault's absolute folder, named under its name in the
	// switcher's tooltip: two vaults can share a name.
	VaultPath   string
	ShowAI      bool
	Collections []Collection
	Types       []Collection
	// Tree is the vault's visible file rows, already ordered and indented.
	Tree []TreeRow
	// MoveFolders lists the vault's folders as vault-relative paths, in the
	// order the tree shows them. It is called when a row's Move To menu opens,
	// not every frame: a large vault's folder list should cost one walk per
	// menu, not one per frame.
	MoveFolders func() []string
	// Rename is the one row being renamed in place, with its draft. The host
	// owns it so the field keeps its text between frames; the row it names
	// draws its own label as the field.
	Rename *RenameEdit
	Labels Labels
	// Width is the panel's own width. The brand row derives its name's room
	// from it: the panel less the sidebar's edge padding, the badge, the
	// chevron and the action cluster, with the gap between them reserved.
	Width float32
	// ScrollEdge softens the rows as they scroll under the brand row.
	ScrollEdge bool
	// Scroll keeps the rows' place.
	Scroll *ui.ScrollState
	// ScrollIndicator shows the list's bar only while a real offset change is
	// recent. A nil indicator draws no bar; it never falls back to a hover
	// one.
	ScrollIndicator *scrollbar.Indicator
	// ScrollBar is the bar's press in flight, owned by the host so a thumb
	// dragged between frames keeps its grab. A nil one paints but cannot drag.
	ScrollBar *BarDrag
	// TypesCollapsed and FoldersCollapsed fold a section's rows away behind
	// its label; the label and its controls stay.
	TypesCollapsed   bool
	FoldersCollapsed bool
	// TreeReflow slides the tree rows a drop pushed aside. The host owns it,
	// so the rows keep their places between frames.
	TreeReflow *dnd.Reflow
	// Drop is the drag presentation that outlives a frame: which closed folder
	// a drag is springing open. The host owns it, like the reflow.
	Drop *DropState
}

// BarDrag is the list's scroll bar press in flight: whether the thumb is held
// and where the pointer took it.
type BarDrag struct {
	Dragging bool
	Grab     float32
}

// DropState is what a drag over the tree has to remember between frames: the
// folder it is resting on, and since when. A drag that rests on a closed
// folder opens it, so its contents can be reached without letting go.
type DropState struct {
	SpringPath string
	SpringAt   time.Time
	// OverPath is the row the drag is over this frame, set by that row's own
	// zone and cleared by the tree at each frame's start. It is how an
	// expanded folder's scope container learns the pointer is among its
	// descendants: the innermost zone wins the pointer, so the container is
	// never asked — its descendants tell it.
	OverPath string
	// OverInside is whether that row judges the pointer to be on its inside
	// band — a folder row's top and bottom slivers mean "beside it", and a
	// scope must not light for a drop that would not land in it.
	OverInside bool
	// The scope's transfer spring. The lit container records its dashed box
	// as ScopeTarget at paint time; the tree advances ScopeSpring — the
	// position axes only — and paints the box over the whole tree, with the
	// target's own size. A box that changed size while it flew read as a bag
	// blown off its line; a box that keeps its frame and slides reads as the
	// highlight it is.
	ScopeTarget  ui.Rect
	ScopeSpring  motion.Vec2Spring
	ScopeLit     bool
	ScopeStarted bool
	// seen is this frame's report: a row that claims the spring sets it, and
	// the tree clears the spring when no row did.
	seen bool
}

// Labels carries the visible text of the sidebar. Empty fields fall back to
// DefaultLabels, so a host only overrides what it wants to change.
type Labels struct {
	Types       string
	Folders     string
	EmptyTree   string
	Search      string
	New         string
	NewMenu     string
	SwitchVault string
	Settings    string
	AI          string
	NewNote     string
	NewFolder   string
	// Collapse and Expand name the eyebrow's fold control. The locale catalog
	// has no expand key yet, so its default is the English word.
	Collapse string
	Expand   string

	// OpenFolder, OpenFile and Outline label the vault menu.
	OpenFolder string
	OpenFile   string
	Outline    string
	// Trash names the footer's drop target and the row menu's last item.
	Trash string
	// TypeChangeIcon, TypeRename and TypeRenameEverywhere are the type row's
	// own menu entries: two display choices and the vault-wide rename.
	TypeChangeIcon       string
	TypeRename           string
	TypeRenameEverywhere string
}

// DefaultLabels returns locale-backed defaults for the sidebar chrome.
func DefaultLabels() Labels {
	return Labels{
		Types:                "Types",
		Folders:              "Folders",
		EmptyTree:            "No folders yet",
		Search:               locales.MenuSearchWorkspace(),
		New:                  locales.DocumentNew(),
		NewMenu:              locales.MenuNew(),
		SwitchVault:          locales.MenuOpenFolder(),
		Settings:             locales.SettingsTitle(),
		AI:                   locales.AiAssistant(),
		NewNote:              locales.DocumentNew(),
		NewFolder:            locales.FilesNewFolderMenu(),
		Collapse:             locales.FilesCollapseMenu(),
		Expand:               "Expand",
		OpenFolder:           locales.MenuOpenFolder(),
		OpenFile:             locales.CommonOpenFile(),
		Outline:              locales.MenuOutline(),
		Trash:                locales.CommonMoveToTrash(),
		TypeChangeIcon:       locales.SidebarTypeChangeIcon(),
		TypeRename:           locales.SidebarTypeRename(),
		TypeRenameEverywhere: locales.SidebarTypeRenameEverywhere(),
	}
}

func (l Labels) withDefaults() Labels {
	d := DefaultLabels()
	l.Types = or(l.Types, d.Types)
	l.Folders = or(l.Folders, d.Folders)
	l.EmptyTree = or(l.EmptyTree, d.EmptyTree)
	l.Search = or(l.Search, d.Search)
	l.New = or(l.New, d.New)
	l.NewMenu = or(l.NewMenu, d.NewMenu)
	l.SwitchVault = or(l.SwitchVault, d.SwitchVault)
	l.Settings = or(l.Settings, d.Settings)
	l.AI = or(l.AI, d.AI)
	l.NewNote = or(l.NewNote, d.NewNote)
	l.NewFolder = or(l.NewFolder, d.NewFolder)
	l.Collapse = or(l.Collapse, d.Collapse)
	l.Expand = or(l.Expand, d.Expand)
	l.OpenFolder = or(l.OpenFolder, d.OpenFolder)
	l.OpenFile = or(l.OpenFile, d.OpenFile)
	l.Outline = or(l.Outline, d.Outline)
	l.Trash = or(l.Trash, d.Trash)
	l.TypeChangeIcon = or(l.TypeChangeIcon, d.TypeChangeIcon)
	l.TypeRename = or(l.TypeRename, d.TypeRename)
	l.TypeRenameEverywhere = or(l.TypeRenameEverywhere, d.TypeRenameEverywhere)
	return l
}

func or(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

// ActionKind is the kind of a sidebar intent.
type ActionKind uint8

const (
	// SelectCollection opens a collection home; CollectionID is set.
	SelectCollection ActionKind = iota + 1
	// OpenNote opens a note or file in the editor; Path is set.
	OpenNote
	// ToggleFolder expands or collapses a tree folder; Path is set.
	ToggleFolder
	// Search opens workspace search.
	Search
	// NewNote creates a note in the active collection.
	NewNote
	// NewFolder creates a top-level folder.
	NewFolder
	// SwitchVault asks the host for its own vault switcher. Render does not
	// emit it: the brand menu is rendered in place.
	SwitchVault
	// Settings opens the settings window.
	Settings
	// ToggleAI shows or hides the AI assistant.
	ToggleAI
	// OpenFolder opens a folder as the vault.
	OpenFolder
	// OpenFile opens a file in the editor.
	OpenFile
	// ToggleOutline shows or hides the outline panel.
	ToggleOutline
	// ToggleTypes folds the types section's rows away behind its label.
	ToggleTypes
	// ToggleFolders folds the folders section's rows away behind its label.
	ToggleFolders
	// MoveInto moves the item at Path into the folder at TargetPath, as a
	// drop on that folder row.
	MoveInto
	// ArchiveNote archives the note at Path, as a drop on the archive row:
	// the archive is a view of the note's own `archived` field, so the drop
	// writes that field and the view follows.
	ArchiveNote
	// AssignType sets the note at Path's `type` to the type row's own type
	// (CollectionID), as a drop on that type row.
	AssignType
	// CopyPath puts the row's vault-relative path on the clipboard.
	CopyPath
	// CopyLink puts a link to the row's file on the clipboard.
	CopyLink
	// NewNoteIn creates a note inside the folder at Path.
	NewNoteIn
	// NewFolderIn creates a folder inside the folder at Path.
	NewFolderIn
	// ExpandFolder opens the closed folder at Path, as a drag resting on it
	// does, so a drop can reach what is inside.
	ExpandFolder
	// InvokeContextCommand invokes a row context-menu entry; Path and
	// CommandID are set.
	InvokeContextCommand
	// Trash moves the item at Path into the vault's .trash folder, as a drop
	// on the footer's trash target does. Restoring is out of scope.
	Trash
	// ChangeTypeIcon asks the host for the icon picker of a type row's display
	// entry; CollectionID is set.
	ChangeTypeIcon
	// RenameType starts editing a type row's display label; CollectionID is
	// set.
	RenameType
	// RenameTypeEverywhere opens the vault-wide type rename; CollectionID is
	// set. Unlike RenameType it rewrites every note's frontmatter value.
	RenameTypeEverywhere
	// RenameTreeRow starts editing a folder's or a note's name in place; Path
	// is set.
	RenameTreeRow
	// RenameVault starts editing the vault's shown name in the brand row.
	RenameVault
	// RenameDraft carries the name being typed.
	RenameDraft
	// CommitRename stores the typed name; an empty one keeps the previous
	// name.
	CommitRename
	// CancelRename drops the draft without storing it.
	CancelRename
)

// Action is a typed sidebar intent. Only the fields the kind needs are set.
type Action struct {
	Kind         ActionKind
	CollectionID string
	Path         string
	TargetPath   string
	CommandID    string
	// Label carries the typed name of a rename, or the row's shown title for
	// the text of a copied link.
	Label string
}

const (
	dragRowMinHeight = 44
	brandRowHeight   = theme.ChromeBand
	rowHeight        = 32
	// sidebarEdgePad is the room the sidebar keeps on either side of its rows:
	// the panel's own four DIP plus the window's optical correction, so a row's
	// fill stands off the frame by the same ring the card does. It is a
	// function, not a constant, because the correction has one owner in theme;
	// a copy here is exactly how the sidebar's outer edge once missed its two
	// DIP while the card kept them. The brand row is laid out inside it, and
	// the name's arithmetic starts from the width it leaves.

	// A folder's chevron rides in the row's own left padding: eight DIP is all
	// the room a disclosure mark needs, and spending it outside the flow keeps
	// the folder's icon in the collections' column instead of one slot to the
	// right of it.
	rowSlot = 8
	// rowIndent is how far one level of the tree moves a row in.
	rowIndent    = 16
	rowRadius    = 12
	footerHeight = 32
	// The brand row is one group — badge, vault name, its menu — set in from
	// the panel's edge by as much as a navigation row sets its own contents,
	// so the badge stands over the row icons rather than out at the edge.
	brandInset   = 0
	brandGap     = 6
	brandPillPad = 6
	// The badge is a mark, not a button: it reads as one with the name beside
	// it only while it stays close to the name's size.
	brandBadge    = 20
	brandChevron  = 14
	brandPillH    = 28
	brandPillPadH = 7
	// brandPillFixed is the pill's width around the name: the pad, the badge,
	// the gap, the chevron, the gap, the pad. Both gaps count because the
	// name sits between them; when the name folds the two collapse into one
	// and the pill is 52, which is why folding is never a squeeze.
	brandPillFixed = 2*brandPillPad + brandBadge + 2*brandGap + brandChevron

	// chromeButtonSize is the square one chrome action takes. The cluster's
	// width is what the name's room subtracts, so the two numbers cannot
	// drift apart.
	chromeButtonSize = 28

	// sidebarTypeSize is the panel's one text size: rows, sections and the
	// brand name all set at it, and hierarchy comes from ink, weight and air
	// rather than from three sizes a half point apart.
	sidebarTypeSize float32 = 12.5
	// brandTypeSize is the panel's title: one step over its items, which is the
	// whole of their difference in size — ink, weight and air do the rest.
	brandTypeSize float32 = 13

	// brandNewMenuGap and brandNewMenu are the plus's menu: the gap to its
	// corner and the corner itself, which the row counts with the actions.
	brandNewMenuGap   float32 = 2
	brandNewMenuShift float32 = -5
	brandNewMenu      float32 = 14
	// chromeGlyph is a chrome action's mark; brandNewGlyphStep is how much
	// smaller the plus draws, so it sits under the corner it owns.
	chromeGlyph          float32 = 16
	brandSearchGlyphStep float32 = 1
	brandNewGlyphStep    float32 = 1
	// brandTrailingShift takes the action cluster toward the panel's trailing
	// edge: the row bleeds out of the panel's own padding by this much, so the
	// cluster sits nearer the divider without moving the pill.
	brandTrailingShift float32 = 2
	// brandActionDim is how far the row's verbs sit under the chrome's action
	// ink: a small step, not a tier.
	brandActionDim float32 = 0.88
	// brandCornerGlyph is the plus's menu corner. The plus stays the size it
	// was; the corner is set as a fraction of it — about six tenths — so the
	// pair reads as one mark with a quieter tail rather than two buttons.
	brandCornerGlyph float32 = 12

	// brandSearchGap is the total air between the search action and the
	// new-note action: the plus is pinned to the trailing edge, so this gap is
	// what places search. The row's own gap is already between them, so only
	// the difference is added.
	brandSearchGap float32 = 7

	// brandActionsGap is the room the row keeps between the pill and the
	// right-hand action cluster. Eight is the sidebar's own gap: a row sets
	// its icon eight from its label and a folder heading sets its controls
	// eight apart, so the brand row's two groups breathe like every other
	// pair in the panel. It is reserved before the name gets a pixel; it is
	// not leftover space.
	brandActionsGap = 8

	// brandNameMinReadable is the narrowest name box that still names
	// something. At the row's 12 DIP face "muse…" measures 41.7 DIP and a
	// glyph plus the ellipsis measures about 21, so 48 holds four letters and
	// the ellipsis with a little air: the cut still reads as a word. Under
	// that the box holds one or two glyphs and a dot — a stub — so the name
	// folds and the badge alone carries the identity.
	brandNameMinReadable = 48

	// An eyebrow is a quiet label until the pointer is in it, then a row with
	// its own controls: craft puts a plus and a fold chevron on the folder
	// heading, and the label alone would leave the section's two actions
	// homeless.
	eyebrowHeight = 28
	// sectionBreak is the room between two groups of the list, now that no
	// rule divides them.
	sectionBreak = 12
	// A section divider is inset from both sides and fainter than the theme's
	// 9% black, which reads as a border. The colour's own alpha is multiplied,
	// so 0.78 of it lands at about 7%: enough to see, not enough to box the
	// groups in.
	dividerInset      = 12
	dividerFade       = 0.78
	eyebrowRadius     = 6
	eyebrowButtonSize = 20

	// maxTypeNameRunes bounds a type's display label: it fits the row's field
	// and stays inside the icon store's 256-byte value limit even in a script
	// that spends four bytes per rune.
	maxTypeNameRunes = 64
	// maxTreeNameRunes bounds a folder's or note's typed name; the file
	// system's 255-byte limit is the real one, and the field counts runes.
	maxTreeNameRunes = 128
	// maxVaultNameRunes bounds the vault's shown name, which is a display
	// name and not a path segment.
	maxVaultNameRunes = 128
)

// navRowOptions are the parts a navigation row shows only when its host asks:
// a context menu, and the anchor a host places the icon picker beside.
type navRowOptions struct {
	Menu   func(*ui.Menu)
	Anchor func(ui.Element)
	// Count is the number at the row's trailing edge, drawn like a folder's.
	Count int
	// Drop, when set, makes the row a zone for carried notes: the carried
	// path becomes the action's path, and the dashed overlay names the row
	// as the place a drop would land. Rows without it take nothing.
	Drop func(path string) Action
}

// sidebarEdgePad is the room the sidebar keeps on either side of its rows: the
// panel's own four DIP plus the frame's correction.
func sidebarEdgePad() float32 { return 4 + theme.FrameInset() }

// Render draws the sidebar into the area its parent gives it: the full height
// of the panel, transparent so the shell's canvas or material shows through.
func Render(c *ui.Context, model ViewModel, dispatch func(Action)) {
	if c == nil {
		return
	}
	labels := model.Labels.withDefaults()
	// Four a side: the list's content starts twelve from the window's edge
	// (four here plus a row's own eight), and the gutter to the card is
	// twelve as well. The sidebar is measured from the window, not from the
	// card, so a panel this narrow does not inherit the card's columns.
	// Four of the list's own margin plus the window's edge correction, so the
	// row fill keeps the same ring from the frame that the card does. The same
	// correction goes on top: the brand row then starts where the card does and
	// its centre line meets the document header's instead of sitting two DIP
	// above it.
	// The panel's two sides are not the same measure: the window's own edge on
	// the outer side, and half the seam on the side that faces the page, which
	// gives the other half. The rows' eight DIP then sits inside those, not on
	// top of them.
	// The frame's correction is given once to the panel by the shell's root
	// inset and once to the band that starts on its rim (see chrome.Band). The
	// column below keeps its own four DIP on either side plus the correction on
	// the outside; its bottom takes the frame's rim, the one edge no band
	// carries.
	ui.Column(c).Fill().Background(ui.Transparent).
		Padding(0, sidebarEdgePad(), theme.FrameInset(), sidebarEdgePad()).Children(func() {
		dragRow(c)
		_ = brandRow(c, model, labels, model.Rename, dispatch)
		// The rule is kept as a component but not drawn for now: the sections
		// are separated by room alone, and the eyebrow above each one names
		// it. divider(c) is where it goes if the space stops being enough.
		// Collections, types and the vault's tree scroll as one page, so the
		// sections keep their place together. The brand row above and the
		// settings at the foot stay put.
		// The list keeps its full width in every state. The bar lives in the
		// rows' own 8 DIP trailing padding and, where the theme's 12 DIP track
		// needs more, the panel's trailing margin: the scroll's bars paint
		// after its clip, so a negative right inset puts the track on the
		// panel edge without narrowing a row or clipping the thumb. The rows'
		// washes stop at the track's inner edge so a thumb never sits on a lit
		// row; that is a paint inset, not a layout width, so text and ellipsis
		// are unchanged by the bar.
		body := ui.Scroll(c).Scrollbars(false)
		if model.Scroll != nil {
			body = body.TrackScroll(model.Scroll)
		}
		body = body.FillWidth().Grow(1).MinHeight(0)
		if model.ScrollEdge && model.Scroll != nil {
			// Rows dissolve into the sidebar's material where the scroll still
			// has somewhere to go: a short reach, so the signal costs no row.
			// It is a mask, not a painted tint: the sidebar is transparent, so
			// any tint would add light to the window material behind it. The
			// container's own bar paints after the mask, so it stays clear.
			top, bottom := overflowfade.Cut(model.Scroll.Y, model.Scroll.MaxY, model.Scroll.MaxY > 0.5)
			viewport := model.Scroll.Bounds(c)
			if viewport.H <= 0 {
				// The container has not committed a box yet; ask for the frame
				// that measures it, so the mask lands on the next pass.
				c.After(16 * time.Millisecond)
			}
			body = overflowfade.ScrollEdge{
				Edges:     overflowfade.Edges{Top: top, Bottom: bottom},
				Treatment: overflowfade.Dissolve,
				Reach:     overflowfade.SmallReach,
			}.Apply(body, viewport)
		}
		body.Children(func() {
			collectionRows(c, model.Collections, dispatch)
			if len(model.Types) > 0 {
				sectionGap(c)
				eyebrow(c, labels.Types, eyebrowControls{
					collapseLabel: labels.Collapse, expandLabel: labels.Expand,
					collapsed: model.TypesCollapsed,
					onToggle:  func() { emit(dispatch, Action{Kind: ToggleTypes}) },
				})
				if !model.TypesCollapsed {
					typeRows(c, model.Types, model.Rename, labels, dispatch)
				}
			}
			sectionGap(c)
			eyebrow(c, labels.Folders, eyebrowControls{
				newLabel:      labels.NewFolder,
				collapseLabel: labels.Collapse, expandLabel: labels.Expand,
				collapsed: model.FoldersCollapsed,
				onNew:     func() { emit(dispatch, Action{Kind: NewFolder}) },
				onToggle:  func() { emit(dispatch, Action{Kind: ToggleFolders}) },
			})
			if !model.FoldersCollapsed {
				treeRows(c, model.Tree, model.Rename, model.TreeReflow, model.Drop, model.MoveFolders, labels, dispatch)
			}
		})
		footer(c, labels, dispatch)
		listBar(c, model)
	})
}

// dragRow is the window drag band. It paints nothing: the system traffic
// lights and the shell's absolute panel toggle own the left area. Its height
// stays dragRowMinHeight: the lights are placed inside this band, so moving
// them down must not push the brand row with them.
func dragRow(c *ui.Context) {
	// The window's title band: the one band the sidebar owns, and the reason
	// the identity row starts on the frame's floor rather than on its rim.
	bar := c.TitleBar()
	band := chrome.Window()
	band.Row(c, chrome.Spec{
		Top: band.Rim(), Leading: bar.Left, Trailing: bar.Right, Drag: true,
	})
}

// brandRects is where the brand row put its three parts, for the test that
// keeps them one group: the badge, the name and the menu belong together, and
// the geometry is the only thing that says so.
type brandRects struct {
	badge, name, menu ui.Rect
	nameShown         bool
}

func brandRow(c *ui.Context, model ViewModel, labels Labels, rename *RenameEdit, dispatch func(Action)) brandRects {
	t := c.Theme()
	dark := t.Dark
	var rects brandRects
	// The name's room is an arithmetic, not a width guess: the row's own
	// width, less the pill's fixed parts, less the action cluster, less the
	// gap between them. The label is measured with the face the row draws it
	// in, so a short name keeps its width and a long one knows what the cut
	// costs.
	label := vaultLabel(model)
	textWidth, _ := c.MeasureText(0, ui.Span{Text: label, Size: brandTypeSize, Weight: 500})
	layout := brandNameAt(brandRowWidth(model.Width), brandActionWidth(model.ShowAI), textWidth)
	rects.nameShown = layout.Shown
	// The row clips to its own box. Its height is 44 and its content 28, and
	// no future change to either may paint over the rows below; the
	// arithmetic above keeps the name inside the row, and the clip is the
	// guarantee that the row never lends its ink to a neighbour.
	chrome.Window().Row(c, chrome.Spec{Center: true}).
		Margin(0, -brandTrailingShift, 0, 0).
		Padding(0, 0, 0, brandInset).Clip().Children(func() {
		// The badge, the name and the menu are one control, as a vault switcher
		// is: the pointer anywhere in it lights the whole pill, and a click
		// opens the menu the chevron points at. Lighting only the chevron would
		// say the name beside it is text, which nobody can click.
		// The pill is the vault switcher and is named by what it does — the
		// menu's own first action — while the tooltip says which vault it is.
		pill := ui.Row(c).Key("sidebar-brand").Shrink(0).Height(brandPillH).Radius(brandPillPadH).
			Padding(0, brandPillPad).Gap(brandGap).AlignItems(ui.Center).
			Cursor(ui.CursorPointer)
		// While the name is the field, the pill is not one named control: a
		// named group treats its text as the group's, and a menu button prunes
		// its subtree, so the field inside it would vanish from the
		// accessibility tree. The row keeps its fill and its place.
		vaultEditing := rename != nil && rename.Kind == RenameKindVault
		if !vaultEditing {
			pill.Label(labels.SwitchVault).Tooltip(brandTooltip(model))
			pill.Menu(func(menu *ui.Menu) { vaultMenuItems(menu, model, labels, dispatch) })
		}
		if pill.Hovered() {
			pill.Background(hoverFill(t))
		}
		pill.Children(func() {
			rects.badge = logo(c, dark)
			if layout.Shown {
				// The vault is a place, not a product: its name is set at the
				// weight of the list below, so the eye reads it as a location
				// rather than as a masthead. The box is the room the gap rule
				// left it: wider text truncates with an ellipsis here, and the
				// name never reaches the action cluster.
				// The panel's title runs at the same size as its items: the row's
				// air and its position carry the hierarchy, and a smaller title
				// read as one more item rather than as the column's name.
				if vaultEditing {
					rects.name = vaultRenameField(c, rename, textWidth, layout.Width, dark, dispatch).Bounds()
				} else {
					rects.name = ui.Text(c, label).FontSize(brandTypeSize).FontWeight(500).
						TextColor(theme.SidebarText(dark)).SingleLine().
						MaxWidth(layout.Width).Bounds()
				}
			}
			rects.menu = vaultChevron(c, dark)
		})
		ui.Spacer(c)
		if model.ShowAI {
			iconButton(c, icons.AI(), labels.AI, brandActionInk(dark), func() {
				emit(dispatch, Action{Kind: ToggleAI})
			})
		}
		iconButtonSized(c, icons.Search(), labels.Search, brandActionInk(dark), chromeGlyph-brandSearchGlyphStep, func() {
			emit(dispatch, Action{Kind: Search})
		})
		// New note is pinned to the row's trailing edge and search sits one
		// step away from it: the two verbs are not a single cluster, and the
		// gap belongs to search's trailing side so the plus never moves.
		if pad := brandSearchPad(); pad > 0 {
			ui.Box(c).Width(pad).Shrink(0)
		}
		iconButtonSized(c, icons.New(), labels.New, brandActionInk(dark), chromeGlyph-brandNewGlyphStep, func() {
			emit(dispatch, Action{Kind: NewNote})
		})
		// The plus's menu corner rides on its trailing side, two DIP away, so
		// the pair reads as one control that can make more than a note.
		ui.Box(c).Width(brandNewMenuGap).Shrink(0)
		// The corner tucks under the plus's edge: a translation, not a negative
		// gap, so the row still lays out a positive width. Their hit boxes
		// overlap by that much, which is the price of the mark reading as one
		// control; the clickable split can be redrawn later without moving it.
		ui.Box(c).Translate(brandNewMenuShift, 0).Shrink(0).Children(func() {
			newNoteMenu(c, dark, labels, dispatch)
		})
	})
	return rects
}

// logo is the vault's mark. The vault is a folder, and the app has no brand
// of its own to put here: a saturated tile carrying an initial reads as a
// product logo, which is the one thing a place in the sidebar is not.
func logo(c *ui.Context, dark bool) ui.Rect {
	box := ui.Box(c).Size(brandBadge, brandBadge).Shrink(0).
		Justify(ui.Center).AlignItems(ui.Center)
	rect := box.Bounds()
	box.Children(func() {
		ui.Icon(c, icons.Library()).Size(16, 16).TextColor(theme.SidebarIconQuiet(dark))
	})
	return rect
}

func appName(name string) string {
	if name == "" {
		return "Muse"
	}
	return name
}

// vaultLabel names what the sidebar is showing: the vault's own folder, which
// is what the user opened, and the application only when no vault is open.
func vaultLabel(model ViewModel) string {
	if name := strings.TrimSpace(model.VaultName); name != "" {
		return name
	}
	return appName(model.AppName)
}

// vaultRenameField draws the brand row's name as the in-place field. Its ring
// hugs the name rather than the row: the name's room is the pill's, not the
// panel's, so a short vault does not get a ring wide enough to look like a
// second pill.
func vaultRenameField(c *ui.Context, rename *RenameEdit, textWidth, maxWidth float32, dark bool, dispatch func(Action)) ui.Element {
	// The brand row's gap between the badge and the name is the bleed the
	// ring spends to the name's left, so the name keeps its column.
	const bleed float32 = brandGap
	width := min(textWidth+2*bleed, maxWidth+bleed)
	return inlineRenameField(c, inlineRename{
		Edit: rename, Label: locales.FilesRenameTitle(),
		Size: brandTypeSize, Weight: 500, Ink: theme.SidebarText(dark),
		MaxLength: maxVaultNameRunes,
		Height:    brandPillH - 2*inlineRenameInset,
		Bleed:     bleed, Width: width,
		OnDraft: func(name string) {
			emit(dispatch, Action{Kind: RenameDraft, Label: name})
		},
		OnCommit: func(name string) {
			emit(dispatch, Action{Kind: CommitRename, Label: name})
		},
		OnCancel: func() { emit(dispatch, Action{Kind: CancelRename}) },
	})
}

// brandRowWidth is the width the brand row is laid out in: the panel's width
// less the sidebar's own edge padding on both sides, which the root column
// takes before the row ever sees the space.
// brandSearchPad is the extra air between search and the pinned plus, on top of
// the row's own gap. Never negative: a row gap wider than the target simply
// means no extra padding.
func brandSearchPad() float32 {
	return max(brandSearchGap-brandGap, 0)
}

func brandRowWidth(panelWidth float32) float32 {
	return panelWidth - 2*sidebarEdgePad()
}

// brandActionWidth is the right-hand cluster's width: one chrome button per
// action the panel shows. The assistant is the one action that comes and
// goes, and it costs the name its own button plus nothing else.
func brandActionWidth(showAI bool) float32 {
	actions := float32(2)
	if showAI {
		actions = 3
	}
	// The cluster carries the extra air between search and the pinned plus, so
	// the name's room has to pay for it or the fold arrives a step late.
	return actions*chromeButtonSize + brandSearchPad() + brandNewMenuGap + brandNewMenu
}

// brandNameLayout is what the brand row decides about the vault's name from
// widths alone: whether it is drawn, how wide its text box may be, and whether
// that box cuts the text. The whole rule is here:
//
//	available = rowWidth - brandPillFixed - actionsWidth - brandActionsGap
//
// and the name is drawn while available is at least brandNameMinReadable. So
// the name folds when the gap to the action cluster runs out, not when the
// panel crosses some arbitrary width: a wider cluster (the assistant button)
// moves the fold inward by exactly its own width, and a wider panel moves it
// out until the measured name no longer needs the ellipsis.
type brandNameLayout struct {
	// Shown reports whether the name is drawn at all.
	Shown bool
	// Width is the text box's maximum width in DIP; zero when the name folds.
	Width float32
	// Truncated reports that the measured name is wider than Width, so the
	// row draws it with an ellipsis.
	Truncated bool
}

// brandNameAt applies the brand row's rule to measured widths. It is pure so
// the policy can be tested at any width without laying out a window.
func brandNameAt(rowWidth, actionsWidth, textWidth float32) brandNameLayout {
	available := rowWidth - brandPillFixed - actionsWidth - brandActionsGap
	if available < brandNameMinReadable {
		return brandNameLayout{}
	}
	return brandNameLayout{Shown: true, Width: available, Truncated: textWidth > available}
}

// vaultMenu is the small chevron beside the brand name. The menu is rendered
// here; choosing an item dispatches its intent.
// vaultChevron points at the menu the pill opens; it is a mark, not a button,
// so the pill around it is the one thing the pointer has to find.
func vaultChevron(c *ui.Context, dark bool) ui.Rect {
	// Two chevrons facing away read as "choose / switch", where one pointing
	// down reads as "expand this section".
	icon := ui.Box(c).Size(brandChevron, brandChevron).Shrink(0).Justify(ui.Center).AlignItems(ui.Center)
	rect := icon.Bounds()
	icon.Children(func() {
		ui.Icon(c, icons.ChevronsUpDown()).Size(12, 12).TextColor(theme.SidebarIconQuiet(dark))
	})
	return rect
}

// brandTooltip names the vault and where it lives: a name alone cannot tell two
// vaults called "notes" apart.
func brandTooltip(model ViewModel) string {
	name, path := strings.TrimSpace(model.VaultName), strings.TrimSpace(model.VaultPath)
	switch {
	case name != "" && path != "":
		return name + "\n" + path
	case name != "":
		return name
	}
	return appName(model.AppName)
}

// vaultMenuItems is the switcher's menu: what to open and the surfaces it
// toggles.
func vaultMenuItems(menu *ui.Menu, model ViewModel, labels Labels, dispatch func(Action)) {
	if model.VaultName != "" {
		menu.Item(model.VaultName).Disabled(true)
		menu.Separator()
		if menu.Item(locales.FilesRenameTitle()).Chosen() {
			emit(dispatch, Action{Kind: RenameVault})
		}
		menu.Separator()
	}
	if menu.Item(labels.OpenFolder).Chosen() {
		emit(dispatch, Action{Kind: OpenFolder})
	}
	if menu.Item(labels.OpenFile).Chosen() {
		emit(dispatch, Action{Kind: OpenFile})
	}
	if menu.Item(labels.Outline).Chosen() {
		emit(dispatch, Action{Kind: ToggleOutline})
	}
	menu.Separator()
	if menu.Item(labels.Search).Chosen() {
		emit(dispatch, Action{Kind: Search})
	}
	menu.Separator()
	if menu.Item(labels.NewFolder).Chosen() {
		emit(dispatch, Action{Kind: NewFolder})
	}
	if model.ShowAI && menu.Item(labels.AI).Chosen() {
		emit(dispatch, Action{Kind: ToggleAI})
	}
}

// newNoteMenu is the plus's corner: the mark that says the button has more than
// one thing to make. It opens a menu rather than acting, so the plus can stay a
// plus.
func newNoteMenu(c *ui.Context, dark bool, labels Labels, dispatch func(Action)) {
	button := ui.ButtonBase(c).Size(brandNewMenu, chromeButtonSize).Shrink(0).Radius(7).Padding(0).
		Justify(ui.Center).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Label(labels.New).Tooltip(labels.New)
	button.Menu(func(m *ui.Menu) {
		if m.Item(labels.New).Chosen() {
			emit(dispatch, Action{Kind: NewNote})
		}
		if m.Item(labels.NewFolder).Chosen() {
			emit(dispatch, Action{Kind: NewFolder})
		}
	})
	if button.Hovered() {
		button.Background(hoverFill(c.Theme()))
	}
	button.Children(func() {
		// The corner is the second half of one control: like the reference,
		// it is smaller and quieter than the mark it hangs from.
		ui.Icon(c, icons.ChevronDownMark()).Size(brandCornerGlyph, brandCornerGlyph).
			TextColor(theme.SidebarIconQuiet(dark).Alpha(0.65))
	})
}

// iconButton is the chrome button shared by the brand and footer rows: one
// chromeButtonSize square, so the brand row can count the cluster it leaves.
func iconButton(c *ui.Context, icon *ui.SVG, label string, tint ui.Color, onClick func()) {
	iconButtonSized(c, icon, label, tint, chromeGlyph, onClick)
}

// iconButtonSized is iconButton with a mark of its own size: the plus draws a
// step smaller than search so the pair reads as a mark and its tail rather than
// two equal verbs.
// brandActionInk is the brand row's verbs: the chrome's action ink, one small
// step down, so the row sits under the title it belongs to rather than level
// with it.
func brandActionInk(dark bool) ui.Color {
	return theme.SidebarActionIcon(dark).Alpha(brandActionDim)
}

func iconButtonSized(c *ui.Context, icon *ui.SVG, label string, tint ui.Color, size float32, onClick func()) {
	// The chrome's buttons read at the size of the row they sit over: a 24 box
	// with a 14 icon left the brand row looking like it was drawn at 80%.
	button := ui.ButtonBase(c).Size(chromeButtonSize, chromeButtonSize).Shrink(0).Radius(7).Padding(0).
		Justify(ui.Center).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Label(label).Tooltip(label)
	if button.Hovered() && onClick != nil {
		button.Background(hoverFill(c.Theme()))
	}
	if onClick != nil {
		button.OnClick(onClick)
	}
	button.Children(func() {
		ui.Icon(c, icon).Size(size, size).TextColor(tint)
	})
}

func collectionRows(c *ui.Context, collections []Collection, dispatch func(Action)) {
	if len(collections) == 0 {
		return
	}
	ui.Column(c).FillWidth().Shrink(0).Gap(0).Children(func() {
		for _, collection := range collections {
			collection := collection
			navRow(c, collectionIcon(collection), collection.Label, collection.Selected, func() {
				emit(dispatch, Action{Kind: SelectCollection, CollectionID: collection.ID})
			}, collectionDropOptions(collection), dispatch)
		}
	})
}

func typeRows(c *ui.Context, types []Collection, rename *RenameEdit, labels Labels, dispatch func(Action)) {
	ui.Column(c).FillWidth().Shrink(0).Gap(0).Children(func() {
		for _, folder := range types {
			folder := folder
			if rename != nil && rename.Kind == RenameKindType && rename.ID == folder.ID {
				typeRenameRow(c, folder, rename, labels, dispatch)
				continue
			}
			navRow(c, folderIcon(folder), folder.Label, folder.Selected, func() {
				emit(dispatch, Action{Kind: SelectCollection, CollectionID: folder.ID})
			}, navRowOptions{
				Anchor: folder.Anchor,
				// A type row takes a carried note: the drop assigns the row's
				// own type (its ID is the frontmatter value the collection
				// filters by). One action, like a folder row's MoveInto.
				Drop: func(path string) Action {
					return Action{Kind: AssignType, Path: path, CollectionID: folder.ID, Label: folder.Label}
				},
				Menu: func(m *ui.Menu) {
					// A type's icon and label are display choices: the row keeps
					// its collection ID, which is the frontmatter value it filters.
					if m.Item(labels.TypeChangeIcon).Chosen() {
						emit(dispatch, Action{Kind: ChangeTypeIcon, CollectionID: folder.ID})
					}
					if m.Item(labels.TypeRename).Chosen() {
						emit(dispatch, Action{Kind: RenameType, CollectionID: folder.ID})
					}
					if m.Item(labels.TypeRenameEverywhere).Chosen() {
						emit(dispatch, Action{Kind: RenameTypeEverywhere, CollectionID: folder.ID})
					}
				},
			}, dispatch)
		}
	})
}

// collectionDropOptions is the archive row's zone: a carried note dropped on
// it archives — the row is a view of the notes' own `archived` field, so the
// drop writes that field and the count follows. Inbox and All notes take no
// drop yet: their behaviour on a carried note is not decided.
func collectionDropOptions(collection Collection) navRowOptions {
	if collection.ID != "archive" {
		return navRowOptions{Count: collection.Count}
	}
	return navRowOptions{
		Count: collection.Count,
		Drop: func(path string) Action {
			return Action{Kind: ArchiveNote, Path: path}
		},
	}
}

// typeRenameRow draws a type row with its own label as the field: the same
// row, icon, ink and metrics, with the accent ring around the text region.
// Enter commits, Escape cancels, clicking away commits, and an empty name
// keeps the label the row had.
func typeRenameRow(c *ui.Context, row Collection, rename *RenameEdit, labels Labels, dispatch func(Action)) ui.Element {
	t := c.Theme()
	dark := t.Dark
	line := ui.Row(c).Key("sidebar-type-rename").FillWidth().Height(rowHeight).Shrink(0).
		Radius(rowRadius).Padding(0, 8).Gap(8).AlignItems(ui.Center)
	switch {
	case row.Selected:
		rowWash(line, theme.RowSelected(dark), rowRadius, t)
	case line.Hovered():
		// The row keeps the fill it had at rest; only the ring is new.
		rowWash(line, hoverFill(t), rowRadius, t)
	}
	labelInk, labelWeight := theme.SidebarTextQuiet(dark), 450
	if row.Selected {
		labelInk, labelWeight = theme.SidebarText(dark), 500
	}
	line.Children(func() {
		ui.Icon(c, folderIcon(row)).Size(14, 14).Shrink(0).TextColor(theme.SidebarIcon(dark))
		ui.Column(c).FillWidth().MinWidth(0).Children(func() {
			inlineRenameField(c, inlineRename{
				Edit: rename, Label: labels.TypeRename,
				Size: sidebarTypeSize, Weight: labelWeight, Ink: labelInk,
				MaxLength: maxTypeNameRunes,
				Height:    rowHeight - 2*inlineRenameInset,
				Bleed:     8, Fill: true,
				OnDraft: func(name string) {
					emit(dispatch, Action{Kind: RenameDraft, CollectionID: row.ID, Label: name})
				},
				OnCommit: func(name string) {
					emit(dispatch, Action{Kind: CommitRename, CollectionID: row.ID, Label: name})
				},
				OnCancel: func() {
					emit(dispatch, Action{Kind: CancelRename, CollectionID: row.ID})
				},
			})
		})
	})
	return line
}

func collectionIcon(collection Collection) *ui.SVG {
	if collection.Icon != nil {
		return collection.Icon
	}
	switch collection.ID {
	case "inbox":
		return icons.Inbox()
	case "recent":
		return icons.Clock()
	case "archive":
		return icons.Archive()
	case "all":
		return icons.Files()
	}
	return icons.Folder()
}

func folderIcon(folder Collection) *ui.SVG {
	if folder.Icon != nil {
		return folder.Icon
	}
	return icons.Folder()
}

func rowIcon(row TreeRow) *ui.SVG {
	if row.Icon != nil {
		return row.Icon
	}
	if row.Directory {
		return icons.Folder()
	}
	return icons.Note()
}

// navRow is a collection or folder row: 32 high, 8 radius, 16 icon, 14 label.
func navRow(c *ui.Context, icon *ui.SVG, label string, selected bool, onClick func(), opts navRowOptions, dispatch func(Action)) ui.Element {
	t := c.Theme()
	dark := t.Dark
	row := ui.ButtonBase(c).Label(label).FillWidth().Height(rowHeight).Shrink(0).
		Radius(rowRadius).Padding(0, 8).Gap(8).AlignItems(ui.Center).
		Cursor(ui.CursorPointer)
	switch {
	case selected:
		rowWash(row, theme.RowSelected(dark), rowRadius, t)
	case row.Hovered():
		rowWash(row, hoverFill(t), rowRadius, t)
	}
	if opts.Menu != nil {
		row.ContextMenu(opts.Menu)
	}
	if opts.Anchor != nil {
		opts.Anchor(row)
	}
	// The business-action rows take a carried note the same way a folder row
	// takes a file: the zone accepts, the dashed overlay names the row while
	// the pointer is over it, and the drop becomes one action the host
	// dispatches. The row itself stays a plain click target.
	dropping := false
	if opts.Drop != nil {
		dropping = dnd.Takes(row, dnd.Zone{
			Accepts: []dnd.Kind{dnd.Note},
			// The strip's rows also carry dnd.Carried; a zone that refuses
			// non-note carries keeps the drop unambiguous when two zones
			// could match (see dnd.Takes's nesting note).
			Refuse: func(carried dnd.Carried) bool { return carried.Kind != dnd.Note },
			Drop: func(carried dnd.Carried) {
				emit(dispatch, opts.Drop(carried.ID))
			},
		})
	}
	row.OnClick(onClick)
	// A row that is not the current one sits a step below it, so the list has
	// one lit row instead of twenty equally loud ones.
	labelInk := theme.SidebarTextQuiet(dark)
	iconInk := theme.SidebarIcon(dark)
	labelWeight := 450
	if selected {
		labelInk = theme.SidebarText(dark)
		iconInk = theme.SidebarIconActive(dark)
		labelWeight = 500
	}
	var iconEl, textEl ui.Element
	row.Children(func() {
		iconEl = ui.Icon(c, icon).Size(14, 14).TextColor(iconInk)
		ui.Column(c).FillWidth().MinWidth(0).Children(func() {
			textEl = ui.Text(c, label).FontSize(12.5).FontWeight(labelWeight).
				TextColor(labelInk).SingleLine().Ellipsis("…")
		})
		if opts.Count > 0 {
			drawRowCount(c, opts.Count, dark)
		}
	})
	if dropping {
		// The same dashed overlay a folder row shows: the row names itself as
		// the place a drop would land. Its box is the row's own; the row's
		// padding is the band's inner air.
		row.DrawOver(func(p *ui.Painter, box ui.Rect) {
			dnd.DropOverlay(p, box, rowRadius, dark)
		})
	}
	if stylelab.Enabled() {
		// The row audits as three boxes: the container, the icon's square and
		// the label's run. The bounds are the previous frame's, which is what a
		// guide should show anyway — the box that was actually drawn.
		stylelab.RegisterBox(stylelab.Box{Group: stylelab.GroupSidebar, Name: "row " + label, Rect: row.Bounds(), Container: true})
		stylelab.RegisterBox(stylelab.Box{Group: stylelab.GroupSidebar, Name: "icon", Rect: iconEl.Bounds()})
		stylelab.RegisterBox(stylelab.Box{Group: stylelab.GroupSidebar, Name: "text", Rect: textEl.Bounds()})
	}
	return row
}

// Zen's folder morph: 300 ms on a sharp ease-out, back and front leaning
// opposite ways. The duration is Zen's own, longer than the 200 ms a row
// takes to unfold, so the mark finishes after the list has settled.
var folderOpenAnimation = ui.Animation{
	Duration: 300 * time.Millisecond,
	Ease:     ui.CubicBezier(0.42, 0, 0, 1),
}

const (
	// folderMark is the artwork's optical size. Zen draws the mark in a 28 px
	// box; at 22 DIP the folder's ink is 14.3 DIP wide, a fifth over the 11.7
	// DIP ink of the set's folder glyph and half again a note's 9.3, so it
	// reads as the row's container without filling the 32 DIP row the way
	// Zen's 28 does. The row still reserves folderSlot, so labels and the icon
	// column keep their places.
	folderMark = 22
	// folderSlot is the flow width every row's icon reserves: the 14 DIP the
	// other marks take.
	folderSlot = 14
)

// drawFolderIcon is the row's mark. A folder in the lab's Zen set animates
// between its two layers the way Zen's tab-group folder does: the same artwork
// skewed apart, so the icon opens with the row instead of swapping glyphs.
func drawFolderIcon(c *ui.Context, line ui.Element, row TreeRow, tint ui.Color) {
	if row.Directory && icons.ZenFolderBack() != nil {
		target := float32(0)
		if row.Expanded {
			target = 1
		}
		k := line.AnimateTo("folder-open", target, folderOpenAnimation)
		// The mark keeps the row's ink, so a folder sits in the sidebar's
		// hierarchy rather than becoming a second accent beside it.
		drawFolderMark(c, k, tint)
		return
	}
	ui.Icon(c, rowIcon(row)).Size(14, 14).Shrink(0).TextColor(tint)
}

// drawFolderMark paints the two layers at progress k, 0 closed and 1 open.
//
// Zen's translations are in the SVG's own units, so they scale with the mark:
// at 22/27 of a DIP per unit, the back's -4 moves -3.26 DIP and the front's 8
// moves +6.52. The transform origin is the viewBox's top-left, as it is for
// Zen's paths inside the SVG, not the element's centre: the scale and skew turn
// about the folder's upper-left corner, which is what makes the open pose lean
// out to the left the way the reference does.
func drawFolderMark(c *ui.Context, k float32, tint ui.Color) {
	size := float32(folderMark)
	unit := size / 27
	// The artwork has 5.625 units of empty field around it; nudge the larger
	// box so its ink starts where the 14 DIP folder glyph's ink does.
	left := size*5.625/27 - folderSlot*2.0/24
	top := (folderSlot - size) / 2
	box := ui.Box(c).Size(folderSlot, folderSlot).Shrink(0)
	box.Children(func() {
		// The two layers sit on top of each other, each as large as the mark;
		// a box would otherwise stack them in flow.
		back := ui.Image(c, icons.ZenFolderBack()).Absolute().
			Left(-left).Top(top).Size(size, size).TextColor(tint)
		back.Transform(ui.Scaling(1-0.15*k, 1-0.15*k).
			Then(ui.Translation(-4*unit*k, 2*unit*k)).
			Then(ui.Skewing(16*k, 0))).
			TransformOrigin(0, 0)
		front := ui.Image(c, icons.ZenFolderFront()).Absolute().
			Left(-left).Top(top).Size(size, size).TextColor(tint)
		front.Transform(ui.Scaling(1-0.15*k, 1-0.15*k).
			Then(ui.Translation(8*unit*k, 2*unit*k)).
			Then(ui.Skewing(-16*k, 0))).
			TransformOrigin(0, 0)
	})
}

// treeRows draws the vault's visible rows: folders carry a chevron and their
// depth's indent, files line their icons up under the folder's.
func treeRows(c *ui.Context, rows []TreeRow, rename *RenameEdit, reflow *dnd.Reflow, drop *DropState, moveFolders func() []string, labels Labels, dispatch func(Action)) {
	now := c.Now()
	if drop != nil {
		// A row that wants the spring claims it below; no claim means the drag
		// left the folder it was opening. The over-path is the same kind of
		// per-frame report: this frame's hovered row sets it below. The
		// scope's lit flag is the same: last frame's containers set it at
		// paint, this frame reads it to keep or retire the transfer.
		lit := drop.ScopeLit
		drop.seen = false
		drop.OverPath, drop.OverInside = "", false
		drop.ScopeLit = false
		if !lit {
			// The drag left the tree: the next lit folder snaps rather than
			// flying in from where the old scope died.
			drop.ScopeStarted = false
		}
		if drop.ScopeSpring.Value != (motion.Vec2{}) {
			drop.ScopeSpring.Advance(now)
			if !drop.ScopeSpring.Landed() || lit {
				c.After(16 * time.Millisecond)
			}
		}
		defer func() {
			if !drop.seen {
				drop.SpringPath, drop.SpringAt = "", time.Time{}
			}
		}()
	}
	if len(rows) == 0 {
		ui.Row(c).FillWidth().Padding(8, 8).Children(func() {
			ui.Text(c, labels.EmptyTree).FontSize(12).
				TextColor(c.Theme().TextMuted.Alpha(0.8)).Wrap()
		})
		return
	}
	if drop != nil {
		if c.Preferences().ReduceMotion {
			if drop.ScopeLit {
				drop.ScopeSpring.Value, drop.ScopeStarted = motion.Vec2{X: drop.ScopeTarget.X, Y: drop.ScopeTarget.Y}, true
			}
		} else {
			drop.ScopeSpring.Advance(now)
		}
		if drop.ScopeLit && !drop.ScopeStarted {
			// First light snaps: a scope is where the drop lands, not a
			// traveller arriving from nowhere.
			drop.ScopeSpring.Value, drop.ScopeStarted = motion.Vec2{X: drop.ScopeTarget.X, Y: drop.ScopeTarget.Y}, true
		}
	}
	ui.Box(c).FillWidth().DrawOver(func(p *ui.Painter, rect ui.Rect) {
		if drop == nil || !drop.ScopeLit {
			return
		}
		if !drop.ScopeStarted {
			// First light snaps: a scope is where the drop lands, not a
			// traveller arriving from nowhere. Snapping at paint keeps the
			// very first lit frame on the box.
			drop.ScopeSpring.Value, drop.ScopeStarted = motion.Vec2{X: drop.ScopeTarget.X, Y: drop.ScopeTarget.Y}, true
		}
		if !drop.ScopeStarted {
			return
		}
		// The spring runs in tree coordinates — the column's top-left as
		// origin, Y down the row pitch — while the DrawOver painter is in
		// surface coordinates, so the tree box's own origin moves the box
		// to where the tree is. The box keeps the target's own height as it
		// slides: the size lands with the drop, and only the place travels.
		at := ui.Rect{
			X: rect.X + drop.ScopeSpring.Value.X,
			Y: rect.Y + drop.ScopeSpring.Value.Y,
			W: max(rect.W-rowWashInset(c.Theme()), 0),
			H: drop.ScopeTarget.H,
		}
		dnd.DropOverlay(p, at, rowRadius, c.Theme().Dark)
	}).Children(func() {
		ui.Column(c).FillWidth().Gap(0).Children(func() {
			renderTreeRuns(c, rows, 0, 0, now, rename, reflow, drop, moveFolders, labels, dispatch)
		})
	})
	if reflow != nil && reflow.Moving() {
		c.After(16 * time.Millisecond)
	}
}

// renderTreeRuns renders the run of rows at childDepth and deeper, nesting an
// expanded folder's descendants inside a container that carries the folder's
// own drop scope. The scope is structural: it grows and shrinks with the
// expansion, follows the hierarchy's indent, and a nested expanded folder's
// container simply wins the pointer over its ancestor's — the tree's shape is
// the zones' shape, not a second geometry kept in step with it.
func renderTreeRuns(c *ui.Context, rows []TreeRow, from, childDepth int, now time.Time, rename *RenameEdit, reflow *dnd.Reflow, drop *DropState, moveFolders func() []string, labels Labels, dispatch func(Action)) int {
	i := from
	for i < len(rows) && rows[i].Depth >= childDepth {
		row := rows[i]
		// A row the tree pushed aside — a folder opened, a note moved in
		// or out — starts where it showed and slides to its new place.
		// Not while a drag is in flight: a sliding row's hit box sweeps
		// across the pointer, and the drag-over judgment fires on rows the
		// hand is not on — the scope lights a folder the drop would never
		// land in. During the drag the rows take their places at once.
		dy := float32(0)
		if reflow != nil && !c.HoverSuppressed() {
			dy = reflow.Slide(now, row.Path, float32(i)*(rowHeight+1))
		}
		// An expanded folder's whole visible body — its row and its
		// descendants — lives in its scope container: one element carrying
		// the folder as a drop target across everything it shows, so the
		// dashed scope includes the parent row itself, the way the tree
		// already reads. The scope is structural: it grows and shrinks with
		// the expansion, follows the hierarchy's indent, and a nested
		// expanded folder's container wins the pointer over its ancestor's.
		if row.Directory && row.Expanded && i+1 < len(rows) && rows[i+1].Depth > row.Depth {
			folder := row
			folderIdx := i
			place := treeDropPlace{target: folder.Path, inside: true}
			box := ui.Box(c).Translate(0, dy).FillWidth()
			// The zone stays registered so the container keeps answering for
			// its subtree (a future gap between rows, a touch hit); today's
			// pointer is always over a row, and the row's zone wins.
			dnd.Takes(box, dnd.Zone{
				Accepts: []dnd.Kind{dnd.Note, dnd.File, dnd.Folder},
				// The folder row's own zone sits inside and wins the pointer
				// wherever the row's band precision matters; this container
				// is the fallback the rest of the subtree answers to.
				Refuse: func(carried dnd.Carried) bool {
					if carried.Kind != dnd.Note && carried.Kind != dnd.File && carried.Kind != dnd.Folder {
						return true
					}
					return place.refuses(carried.ID)
				},
				Drop: func(carried dnd.Carried) {
					emit(dispatch, Action{Kind: MoveInto, Path: carried.ID, TargetPath: place.target})
				},
			})
			box.Children(func() {
				// The folder row itself is inside the scope, the way the box
				// reads: the row first, then the run of descendants.
				ui.Box(c).Children(func() {
					if rename != nil && rename.Kind == RenameKindTree && rename.ID == folder.Path {
						treeRenameRow(c, folder, rename, labels, dispatch)
						return
					}
					treeRow(c, folder, folderIdx, drop, moveFolders, dispatch)
				})
				i = renderTreeRuns(c, rows, i+1, folder.Depth+1, now, rename, reflow, drop, moveFolders, labels, dispatch)
			})
			// The innermost zone wins the pointer, so this container is
			// never "dropping" while a row is under the hand; the frame's
			// over-path tells it where the hand is. The scope lights when
			// the pointer is on a DIRECT child row, or on this folder's own
			// inside band — a drop that would land here. Over the row's
			// beside bands the drop would land in the folder around it, so
			// the scope stays dark. Deepest container wins: over a deeper
			// expanded folder's rows this ancestor stays dark. The judgment
			// runs after the children have built, because the over-path is
			// their output this frame.
			var lit bool
			if drop != nil {
				onRow := drop.OverPath == folder.Path && drop.OverInside
				inSubtree := !drop.OverInside &&
					strings.HasPrefix(drop.OverPath, folder.Path+"/") &&
					path.Dir(drop.OverPath) == folder.Path
				lit = onRow || inSubtree
			}
			if lit {
				// The scope's target in tree coordinates: the folder's own
				// indent for the left edge, the row pitch from the column's
				// top for the top edge, and one pitch per subtree row for
				// the height. Coordinates the whole tree shares, so the
				// spring's boxes mean the same thing wherever they were
				// aimed.
				drop.ScopeTarget = motion.Rect{
					X: 0, Y: float32(folderIdx) * (rowHeight + 1),
					// The folder's own row plus its descendants: the box the
					// tree shows is the body the folder visibly occupies.
					H: float32(countSubtreeRows(rows, folderIdx+1, folder.Depth)+1) * (rowHeight + 1),
				}
				drop.ScopeLit = true
			}
			continue
		}
		ui.Box(c).Translate(0, dy).Children(func() {
			if rename != nil && rename.Kind == RenameKindTree && rename.ID == row.Path {
				treeRenameRow(c, row, rename, labels, dispatch)
				return
			}
			treeRow(c, row, i, drop, moveFolders, dispatch)
		})
		i++
	}
	return i
}

const (
	// rowInsideBand is the share of a folder row's height that means "inside
	// this folder". The bands above and below it mean "beside it", in the
	// folder that holds the row.
	rowInsideBand = 0.36
	// rowBandStay is how far a collapsed folder's band edge forgives: a
	// pointer resting on the edge between "into this folder" and "beside it"
	// jitters by a pixel or two, and the two answers light different
	// indicators — one a dashed box, the other a line — so the last judgment
	// holds until the pointer has moved this far past the edge.
	rowBandStay = float32(3)
	// springDelay is how long a drag rests on a closed folder before it opens.
	// Long enough not to open folders a drag only passes over, short enough to
	// reach a note two levels down without waiting on purpose.
	springDelay = 500 * time.Millisecond
)

// treeDropPlace is where a drop on a row would put what it carries: the folder
// that takes it, and which part of the row said so. A drop beside a row lands
// in the folder around it, which is what makes the tree's own levels the drop
// targets instead of only the rows themselves.
type treeDropPlace struct {
	target string
	inside bool
	// below says the line marking a drop beside the row sits under it, because
	// the item would follow it.
	below bool
}

// placeOf judges a row at the point y of height: a folder holds what lands on
// its middle, and everything else — a file's row, the bands of a folder's row —
// belongs to the folder around it.
func placeOf(row TreeRow, y, height float32) treeDropPlace {
	parent := ""
	if dir := path.Dir(row.Path); dir != "." && dir != "/" {
		parent = dir
	}
	if !row.Directory {
		// A file holds nothing: the half of its row the pointer is in says
		// whether the item would come before or after it.
		return treeDropPlace{target: parent, below: y > height/2}
	}
	if row.Expanded {
		// An expanded folder's row is its scope's header: the whole row means
		// "into this folder", so the scope box and the row never disagree at
		// a band edge. A hand resting on the row's top sliver cannot flip the
		// tree between this folder's box and its parent's frame by frame —
		// the flicker that read as a bag blown off its line.
		return treeDropPlace{target: row.Path, inside: true}
	}
	if y >= height*rowInsideBand && y <= height*(1-rowInsideBand) {
		return treeDropPlace{target: row.Path, inside: true}
	}
	return treeDropPlace{target: parent, below: y > height/2}
}

// refuses reports why the item at id cannot land here: it has no name to move,
// a folder cannot go into itself or its own subtree, and a move that would not
// change the place is not a drop.
func (p treeDropPlace) refuses(id string) bool {
	if id == "" || id == p.target {
		return true
	}
	if p.target != "" && strings.HasPrefix(p.target, id+"/") {
		return true
	}
	dir := ""
	if d := path.Dir(id); d != "." && d != "/" {
		dir = d
	}
	return dir == p.target
}

// springOpen opens a closed folder a drag is resting inside, and holds the
// wait across frames so a still pointer is what opens it, not a frame rate.
func springOpen(c *ui.Context, drop *DropState, row TreeRow, dispatch func(Action)) {
	if drop == nil || !row.Directory || row.Expanded {
		return
	}
	now := c.Now()
	drop.seen = true
	if drop.SpringPath != row.Path {
		drop.SpringPath, drop.SpringAt = row.Path, now
		c.After(springDelay)
		return
	}
	if waited := now.Sub(drop.SpringAt); waited < springDelay {
		c.After(springDelay - waited)
		return
	}
	drop.SpringPath, drop.SpringAt = "", time.Time{}
	emit(dispatch, Action{Kind: ExpandFolder, Path: row.Path})
}

// treeRenameRow is a tree line whose own title is the field: same height,
// indent, icon and trailing count, with the accent ring around the text
// region alone. The row keeps its place; only its label becomes editable.
func treeRenameRow(c *ui.Context, row TreeRow, rename *RenameEdit, labels Labels, dispatch func(Action)) ui.Element {
	t := c.Theme()
	dark := t.Dark
	indent := float32(max(row.Depth, 0)) * rowIndent
	line := ui.Row(c).Key("sidebar-tree-rename").FillWidth().Height(rowHeight).Shrink(0).
		Radius(rowRadius).Padding(0, 8, 0, 8+indent).Gap(6).AlignItems(ui.Center)
	switch {
	case row.Selected:
		line.Background(theme.RowSelected(dark))
	case line.Hovered():
		line.Background(hoverFill(t))
	}
	ink, weight := theme.SidebarTextQuiet(dark), 450
	iconInk := theme.SidebarIcon(dark)
	if row.Selected {
		ink, weight = theme.SidebarText(dark), 500
		iconInk = theme.SidebarIconActive(dark)
	}
	line.Children(func() {
		if row.Directory {
			glyph := icons.Chevron()
			if row.Expanded {
				glyph = icons.ChevronDown()
			}
			ui.Box(c).Absolute().Left(indent).Top((rowHeight - 12) / 2).Width(rowSlot).Height(12).
				Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, glyph).Size(9, 9).TextColor(theme.SidebarIconQuiet(dark))
			})
		}
		drawFolderIcon(c, line, row, iconInk)
		ui.Column(c).FillWidth().MinWidth(0).Children(func() {
			inlineRenameField(c, inlineRename{
				Edit: rename, Label: locales.FilesRenameTitle(),
				Size: sidebarTypeSize, Weight: weight, Ink: ink,
				MaxLength: maxTreeNameRunes,
				Height:    rowHeight - 2*inlineRenameInset,
				Bleed:     6, Fill: true,
				OnDraft: func(name string) {
					emit(dispatch, Action{Kind: RenameDraft, Path: row.Path, Label: name})
				},
				OnCommit: func(name string) {
					emit(dispatch, Action{Kind: CommitRename, Path: row.Path, Label: name})
				},
				OnCancel: func() {
					emit(dispatch, Action{Kind: CancelRename, Path: row.Path})
				},
			})
		})
		if row.Directory && row.Count > 0 && line.Hovered() {
			drawRowCount(c, row.Count, dark)
		}
	})
	return line
}

// treeRow is one tree line: 28 high, indented by depth, a chevron for a
// folder, the file's own icon for a note.
func treeRow(c *ui.Context, row TreeRow, rowIdx int, drop *DropState, moveFolders func() []string, dispatch func(Action)) ui.Element {
	t := c.Theme()
	dark := t.Dark
	title := row.Title
	if title == "" {
		title = row.Path
	}
	indent := float32(max(row.Depth, 0)) * rowIndent
	line := ui.ButtonBase(c).Label(title).FillWidth().Height(rowHeight).Shrink(0).
		Radius(rowRadius).Padding(0, 8, 0, 8+indent).Gap(6).AlignItems(ui.Center).
		Cursor(ui.CursorPointer)
	// Every row can be dragged: a note into a folder, a folder onto another
	// folder, a file anywhere a zone takes files.
	kind := dnd.File
	switch {
	case row.Directory:
		kind = dnd.Folder
	case doctypes.IsMarkdownPath(row.Path):
		kind = dnd.Note
	}
	line = dnd.Carries(line, dnd.Item{Kind: kind, ID: row.Path, Label: title}, "tree")
	// Every row is a place things land, and the pointer's part of the row says
	// where: inside a folder, or beside the row in the folder that holds it.
	place := treeDropPlace{}
	judged, accepted := false, false
	decide := func(carried dnd.Carried) bool {
		// A zone is asked before its kinds are: a tab names no path to move.
		if carried.Kind != dnd.Note && carried.Kind != dnd.File && carried.Kind != dnd.Folder {
			return true
		}
		if !judged {
			judged = true
			_, y, over := line.PointerPosition()
			if !over {
				return true
			}
			place = placeOf(row, y, rowHeight)
			// The band edge forgives: a collapsed folder row's inside and
			// beside answers light different indicators, so while the hand
			// rests on the same row it held last frame, a judgment within a
			// few pixels of the edge keeps the judgment it had.
			if drop != nil && drop.OverPath == row.Path && place.inside != drop.OverInside {
				edge := float32(rowHeight) * rowInsideBand
				if y >= edge-rowBandStay && y <= edge+rowBandStay ||
					y >= rowHeight-edge-rowBandStay && y <= rowHeight-edge+rowBandStay {
					place.inside, place.target = drop.OverInside, func() string {
						if drop.OverInside {
							return row.Path
						}
						if dir := path.Dir(row.Path); dir != "." && dir != "/" {
							return dir
						}
						return ""
					}()
				}
			}
			accepted = !place.refuses(carried.ID)
			if accepted {
				// The row tells its ancestor containers where the pointer is
				// and which band it is on; a drop the row refuses lights
				// nothing (§24n's no welcome).
				if drop != nil {
					drop.OverPath, drop.OverInside = row.Path, place.inside
				}
				if place.inside {
					springOpen(c, drop, row, dispatch)
				}
			}
		}
		return !accepted
	}
	dropping := dnd.Takes(line, dnd.Zone{
		Accepts: []dnd.Kind{dnd.Note, dnd.File, dnd.Folder},
		Refuse:  decide,
		Drop: func(carried dnd.Carried) {
			emit(dispatch, Action{Kind: MoveInto, Path: carried.ID, TargetPath: place.target})
		},
	})
	switch {
	case dropping && place.inside && !row.Expanded:
		rowWash(line, theme.RowSelected(dark), rowRadius, t)
		// The collapsed folder's target is the scope's own body at row
		// size: the row reports its box to the same spring the expanded
		// folders use, so a scope that moves between an expanded folder's
		// body and a collapsed folder's row glides there and shrinks onto
		// the row — one body changing place, not one box vanishing while
		// another appears.
		if drop != nil {
			drop.ScopeTarget = motion.Rect{
				X: 0, Y: float32(rowIdx) * (rowHeight + 1),
				H: rowHeight + 1,
			}
			drop.ScopeLit = true
		}
	case row.Selected:
		rowWash(line, theme.RowSelected(dark), rowRadius, t)
	case line.Hovered():
		rowWash(line, hoverFill(t), rowRadius, t)
	}
	if row.Directory {
		line.OnClick(func() {
			emit(dispatch, Action{Kind: ToggleFolder, Path: row.Path})
		})
	} else {
		line.OnClick(func() {
			emit(dispatch, Action{Kind: OpenNote, Path: row.Path})
		})
	}
	line.ContextMenu(func(m *ui.Menu) {
		if row.Directory {
			fold := locales.CommonExpand()
			if row.Expanded {
				fold = locales.CommonCollapse()
			}
			if m.Item(fold).Chosen() {
				emit(dispatch, Action{Kind: ToggleFolder, Path: row.Path})
			}
			m.Separator()
			if m.Item(locales.DocumentNew()).Chosen() {
				emit(dispatch, Action{Kind: NewNoteIn, Path: row.Path})
			}
			if m.Item(locales.FilesNewFolderMenu()).Chosen() {
				emit(dispatch, Action{Kind: NewFolderIn, Path: row.Path})
			}
		} else {
			if m.Item(locales.CommonOpen()).Chosen() {
				emit(dispatch, Action{Kind: OpenNote, Path: row.Path})
			}
		}
		// The name edits where it is, so the menu opens the row rather than a
		// dialog: the row stays put and its label becomes the field.
		m.Separator()
		if m.Item(locales.FilesRenameTitle()).Chosen() {
			emit(dispatch, Action{Kind: RenameTreeRow, Path: row.Path})
		}
		moveToMenu(m, row.Path, row.Directory, moveFolders, dispatch)
		m.Separator()
		// A folder is a place, not a target: it has no link to copy.
		if !row.Directory && m.Item(locales.CommonCopyLink()).Chosen() {
			emit(dispatch, Action{Kind: CopyLink, Path: row.Path, Label: title})
		}
		if m.Item(locales.DocumentCopyPathMenu()).Chosen() {
			emit(dispatch, Action{Kind: CopyPath, Path: row.Path})
		}
		// Host commands (the icon picker today) follow the row's own items.
		for _, command := range row.ContextCommands {
			command := command
			m.Separator()
			if m.Item(command.Label).Disabled(!command.Enabled).Chosen() && command.Enabled {
				emit(dispatch, Action{Kind: InvokeContextCommand, Path: row.Path, CommandID: command.ID})
			}
		}
		// Trash stays the last item: it takes the row away, so it must not sit
		// between the commands that still act on it.
		m.Separator()
		if m.Item(locales.CommonMoveToTrash()).Danger().Chosen() {
			emit(dispatch, Action{Kind: Trash, Path: row.Path})
		}
	})
	if row.Anchor != nil {
		row.Anchor(line)
	}
	line.Children(func() {
		if dropping && !place.inside {
			// A line at the row's edge says the item joins this level, and the
			// line's indent says which level that is.
			y := float32(0)
			if place.below {
				y = rowHeight - 2
			}
			ui.Box(c).Absolute().Top(y).Left(4 + indent).Right(6).Height(2).Radius(1).
				Background(t.Accent)
		}
		// The chevron rides in the row's own left padding, over the indent the
		// row already spent, so a folder's icon keeps the collections' column
		// instead of standing one disclosure slot to the right of it.
		if row.Directory {
			glyph := icons.Chevron()
			if row.Expanded {
				glyph = icons.ChevronDown()
			}
			ui.Box(c).Absolute().Left(indent).Top((rowHeight - 12) / 2).Width(rowSlot).Height(12).
				Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, glyph).Size(9, 9).TextColor(theme.SidebarIconQuiet(dark))
			})
		}
		rowIconInk := theme.SidebarIcon(dark)
		if row.Selected {
			rowIconInk = theme.SidebarIconActive(dark)
		}
		if row.Directory {
			drawFolderIcon(c, line, row, rowIconInk)
		} else {
			// A note's own picture replaces its glyph in the same 14 DIP slot;
			// until the pixels are ready the glyph is exactly what it was.
			thumbnail.Draw(c, thumbnail.Request{
				Bitmap: row.Thumbnail, Size: thumbnail.SlotSize,
				Fallback: rowIcon(row), Tint: rowIconInk,
				Edge: theme.PaperBorder(dark),
			})
		}
		ui.Column(c).FillWidth().MinWidth(0).Children(func() {
			ink := theme.SidebarTextQuiet(dark)
			weight := 450
			if row.Selected {
				ink = theme.SidebarText(dark)
				weight = 500
			}
			ui.Text(c, title).FontSize(12.5).FontWeight(weight).
				TextColor(ink).SingleLine().Ellipsis("…")
		})
		if row.Directory && row.Count > 0 && line.Hovered() {
			// What the folder holds, quiet at its edge and only while the row is
			// under the pointer: fixed width, so the title takes the trim and the
			// number never moves.
			drawRowCount(c, row.Count, dark)
		}
	})
	return line
}

// rowCountSize and rowCountInk are the number a row shows at its trailing edge.
// Measured off the reference: the count's glyph is 86 on a 45 field where the
// label is 210, i.e. about 1.9:1 against the row — it is a hint of weight, not
// a second label. Ours was 4.5:1, which read as a value in its own right.
const (
	rowCountSize float32 = 12
	// rowCountInk is the fraction of the row's quiet ink: the reference's count
	// sits at roughly a fifth of the label's contrast.
	rowCountInk float32 = 0.36
	// rowCountInset is the air the count keeps from the row's rounded edge: the
	// row's own padding is not enough, because the corner curves away beneath
	// the number and makes it look pinned to the edge.
	rowCountInset float32 = 2
	// rowCountWashAir restores the gap the number had before the wash learned
	// to stop short of the row: the air is read against the wash's edge, and
	// the wash moved six DIP left of where the number was tuned.
	rowCountWashAir float32 = 2
)

func drawRowCount(c *ui.Context, count int, dark bool) {
	ui.Text(c, strconv.Itoa(count)).FontSize(rowCountSize).FontWeight(400).
		TextColor(theme.SidebarTextQuiet(dark).Alpha(rowCountInk)).
		// The wash stops short of the row by rowWashInset so a scrolling
		// thumb never sits on a lit row. The count keeps its air from the
		// wash's edge, not the row's, or that inset would eat into the gap the
		// number was tuned to.
		FontFeatures("tnum").SingleLine().Shrink(0).
		Padding(0, rowCountInset+rowWashInset(c.Theme())+rowCountWashAir, 0, 0)
}

// parentPath is the folder holding a vault-relative path, empty at the root.
func parentPath(id string) string {
	if dir := path.Dir(id); dir != "." && dir != "/" {
		return dir
	}
	return ""
}

// moveToMenu fills a row's Move To submenu. It offers the vault's folders and,
// for a nested row, the vault root; it would change nothing to offer the
// row's current parent, so that entry shows disabled, and a folder cannot go
// into itself or its own subtree, which is what a drop refuses too. The
// entries choose the same MoveInto action a drop emits.
func moveToMenu(m *ui.Menu, rowPath string, directory bool, moveFolders func() []string, dispatch func(Action)) {
	if moveFolders == nil {
		return
	}
	parent := parentPath(rowPath)
	folders := moveFolders()
	targets := make([]string, 0, len(folders)+1)
	if parent != "" {
		// An empty target is the vault root; a root row has no further root.
		targets = append(targets, "")
	}
	for _, folder := range folders {
		if folder == "" || folder == rowPath {
			continue
		}
		if directory && strings.HasPrefix(folder, rowPath+"/") {
			continue
		}
		targets = append(targets, folder)
	}
	if len(targets) == 0 {
		return
	}
	m.Submenu(locales.CommonMoveTo(), func(sub *ui.Menu) {
		for _, target := range targets {
			label := target
			if target == "" {
				label = locales.CommonVaultRoot()
			}
			item := sub.Item(label).Disabled(target == parent)
			if item.Chosen() && target != parent {
				emit(dispatch, Action{Kind: MoveInto, Path: rowPath, TargetPath: target})
			}
		}
	})
}

func footer(c *ui.Context, labels Labels, dispatch func(Action)) {
	t := c.Theme()
	ui.Row(c).Height(footerHeight).Shrink(0).AlignItems(ui.Center).Children(func() {
		// The settings glyph is quiet ink, not muted text with an alpha on it:
		// chaining took it below the floor the trash beside it keeps.
		iconButton(c, icons.Settings(), labels.Settings,
			theme.SidebarIconQuiet(t.Dark), func() { emit(dispatch, Action{Kind: Settings}) })
		trashTarget(c, labels, dispatch)
	})
}

// trashTarget is the footer's quiet trash button and the zone a row or a tab
// can be dropped on. Its armed look is derived from this frame's drag, never
// stored: the frame the press ends it is quiet again, with no cleanup path to
// forget.
func trashTarget(c *ui.Context, labels Labels, dispatch func(Action)) {
	t := c.Theme()
	button := ui.ButtonBase(c).Height(28).Shrink(0).Radius(7).AlignItems(ui.Center).
		Gap(6).Cursor(ui.CursorPointer).Label(labels.Trash).Tooltip(labels.Trash)
	// The trash keeps its place in the footer so nothing moves when a drag
	// starts, and shows itself only while one is in flight: at rest there is
	// nothing to drop, and a quiet footer says so.
	_, dragging := c.Drag()
	over := dnd.Takes(button, dnd.Zone{
		// The row drag and the tab strip both carry dnd.Carried; the strip's
		// note is the same Note kind, so one zone takes both.
		Accepts: []dnd.Kind{dnd.Note, dnd.File, dnd.Folder},
		Refuse: func(carried dnd.Carried) bool {
			// A tab without a document names no path, and an item already in
			// the trash has nowhere to go.
			return carried.ID == "" || carried.ID == ".trash" ||
				strings.HasPrefix(carried.ID, ".trash/")
		},
		Drop: func(carried dnd.Carried) {
			emit(dispatch, Action{Kind: Trash, Path: carried.ID})
		},
	})
	tint := theme.SidebarIconQuiet(t.Dark)
	if !dragging && !over {
		button = button.Opacity(0)
	}
	label := ""
	switch {
	case over:
		// The pointer is holding something this target can take: name what
		// letting go does, in the colour that marks a destructive action.
		tint = t.Danger
		label = labels.Trash
		width, _ := c.MeasureText(0, ui.Span{Text: label, Size: 11, Weight: 500})
		button = button.Width(28+6+width+12).Padding(0, 8).
			Background(t.Danger.Alpha(0.12))
	case button.Hovered():
		button.Background(hoverFill(t))
	}
	if !over {
		button = button.Size(28, 28).Padding(0)
	}
	button.Children(func() {
		ui.Icon(c, icons.TrashOpen()).Size(16, 16).TextColor(tint)
		if label != "" {
			ui.Text(c, label).FontSize(11).FontWeight(500).
				TextColor(tint).SingleLine().Ellipsis("…")
		}
	})
}

// eyebrowControls are the actions a section label shows while the pointer is
// in its row. A nil handler leaves that control out.
type eyebrowControls struct {
	newLabel      string
	collapseLabel string
	expandLabel   string
	collapsed     bool
	onNew         func()
	onToggle      func()
}

// eyebrow draws a section label. It stays a quiet caption until the pointer
// enters the row, when it grows a fill and its controls: a plus that makes a
// new item and a chevron that folds the section, as Craft's folder heading
// does.
func eyebrow(c *ui.Context, label string, controls eyebrowControls) {
	t := c.Theme()
	dark := t.Dark
	row := ui.Row(c).FillWidth().Shrink(0).Height(eyebrowHeight).Radius(eyebrowRadius).
		Padding(0, 6, 0, 8).Gap(2).AlignItems(ui.Center)
	// A drag crossing the label does not light it: the controls are a hover,
	// and a hover is not the drop the drag is showing.
	shown := row.Hovered()
	if shown {
		rowWash(row, hoverFill(t), eyebrowRadius, t)
	}
	row.Children(func() {
		ui.Text(c, label).FontSize(10.5).FontWeight(650).
			TextColor(theme.Eyebrow(dark)).SingleLine().Ellipsis("…").Grow(1)
		if controls.onNew != nil {
			eyebrowButton(c, label, icons.Plus(), controls.newLabel, shown, controls.onNew)
		}
		if controls.onToggle != nil {
			glyph, name := icons.ChevronDown(), controls.collapseLabel
			if controls.collapsed {
				glyph, name = icons.Chevron(), controls.expandLabel
			}
			eyebrowButton(c, label, glyph, name, shown, controls.onToggle)
		}
	})
}

// eyebrowButton is one control of a section label. It keeps its place while
// hidden, so the label never shifts as the controls fade in. Its accessible
// name carries the section, so the two sections' controls stay distinct.
func eyebrowButton(c *ui.Context, section string, glyph *ui.SVG, name string, shown bool, onClick func()) {
	b := reveal.Control(ui.ButtonBase(c).Size(eyebrowButtonSize, eyebrowButtonSize).Shrink(0).Padding(0).
		Radius(5).Label(section+": "+name).Tooltip(name), shown)
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.OnClick(onClick)
	b.Children(func() {
		ui.Icon(c, glyph).Size(12, 12).TextColor(theme.SidebarIconQuiet(c.Theme().Dark))
	})
}

// divider is the line between two groups of rows. It is air, not a border: it
// stops short of the rows it separates and stays fainter than them, so the eye
// reads a group break rather than an edge. A row carries it because FillWidth
// takes the parent's whole width and would ignore a margin of its own.
func divider(c *ui.Context) {
	ui.Row(c).FillWidth().Shrink(0).Padding(8, dividerInset).Children(func() {
		ui.Box(c).FillWidth().Height(1).Background(theme.Divider(c.Theme().Dark).Alpha(dividerFade))
	})
}

// sectionGap is the room the rule used to give: the list's sections are
// separated by space alone now, and the eyebrow above each one is what names
// it, so the gap is sized like a break rather than like a row.
func sectionGap(c *ui.Context) {
	ui.Box(c).Height(sectionBreak).Shrink(0)
}

// listBar paints the list's scroll bar as an absolute overlay on the panel's
// trailing edge. The rows keep their full width; the bar's 12 DIP track spends
// the rows' 8 DIP trailing padding and the panel's margin, and the thumb sits
// where no text or count does. The overlay is inside the panel, so all of it
// takes a press, and it paints after the rows because it is added after them.
func listBar(c *ui.Context, model ViewModel) {
	state, ind := model.Scroll, model.ScrollIndicator
	if state == nil || ind == nil {
		return
	}
	show := ind.Visible(c.Now(), state.X, state.Y)
	if show {
		c.After(ind.Remaining(c.Now()))
	}
	drag := model.ScrollBar
	if drag != nil && drag.Dragging {
		show = true
	}
	if !show {
		return
	}
	viewport := state.Bounds(c)
	if viewport.H <= 0 {
		return
	}
	style := ui.ScrollbarStyle{}.Resolve(c.Theme())
	bar := ui.Scrollbar{
		Box:  ui.Rect{W: style.TrackWidth, H: viewport.H},
		View: viewport.H, Content: viewport.H + state.MaxY, Offset: state.Y, Style: style,
	}
	el := ui.Box(c).Absolute().Background(ui.Transparent).
		Right(0).
		Top(viewport.Y).
		Width(style.TrackWidth).Height(viewport.H)
	if drag != nil {
		el.HandleInput(func(ev ui.InputEvent) bool {
			return listBarInput(c, ev, state, ind, drag, bar)
		})
	}
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		paint := bar
		paint.Box = r
		p.Scrollbar(paint, ui.ScrollbarState{Dragging: drag != nil && drag.Dragging})
	})
}

// listBarInput handles the overlay's presses, drags and wheel. The event
// coordinates are local to the bar, whose box spans the track's width and the
// list's viewport.
func listBarInput(c *ui.Context, ev ui.InputEvent, state *ui.ScrollState, ind *scrollbar.Indicator, drag *BarDrag, bar ui.Scrollbar) bool {
	redraw := func() { c.After(time.Millisecond) }
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button != 0 {
			return false
		}
		start, length := bar.Thumb()
		if ev.Y >= start && ev.Y <= start+length {
			drag.Grab = ev.Y - start
		} else {
			state.Y = bar.OffsetAt(ev.Y)
			drag.Grab = length / 2
		}
		drag.Dragging = true
		ind.Hold(c.Now())
		redraw()
		return true
	case ui.InputPointerMove:
		if !drag.Dragging {
			return false
		}
		state.Y = bar.OffsetAt(ev.Y - drag.Grab)
		ind.Hold(c.Now())
		redraw()
		return true
	case ui.InputPointerUp:
		if !drag.Dragging {
			return false
		}
		drag.Dragging = false
		ind.Hold(c.Now())
		redraw()
		return true
	case ui.InputScroll:
		state.Y = min(max(state.Y+ev.DY, 0), state.MaxY)
		redraw()
		return true
	}
	return false
}

// hoverFill is the row hover the whole app shares (theme.RowHover): one
// weight, so a hovered row is the same wash in the tree and in every list.
func hoverFill(t *ui.Theme) ui.Color {
	return theme.RowHover(t.SurfaceHover)
}

// rowWashInset is how far a row's fill stops before its trailing edge: the
// bar's track starts there. With the default 12 DIP track and the sidebar's
// 6 DIP trailing margin that is 6 DIP inside the row, leaving the thumb in
// space no text owns. A theme with a narrower track moves the wash outward.
func rowWashInset(t *ui.Theme) float32 {
	return max(ui.ScrollbarStyle{}.Resolve(t).TrackWidth-sidebarEdgePad(), 0)
}

// rowWash paints a row's hover or selection fill up to the bar's inner edge.
// The fill is a paint inset, not a layout width: the row's box, padding,
// label and ellipsis stay at their full width whether the bar is up or not.
func rowWash(row ui.Element, fill ui.Color, radius float32, t *ui.Theme) {
	row.Draw(func(p *ui.Painter, box ui.Rect) {
		p.Fill(ui.Rect{X: box.X, Y: box.Y, W: max(box.W-rowWashInset(t), 0), H: box.H}, fill, radius)
	})
}

// laneSignature names the list's content for the bar lane's measurement. The
// rows all take a fixed height and the text never wraps, so the row counts
// and the two folds are what decide whether the list overflows; a rename or a
// selection changes no height and must not ask for a measuring frame.

func emit(dispatch func(Action), action Action) {
	if dispatch != nil {
		dispatch(action)
	}
}

// countSubtreeRows is how many visible rows belong to an expanded folder's
// scope: the run of rows deeper than the folder, from its first child until
// the tree climbs back to the folder's own depth.
func countSubtreeRows(rows []TreeRow, from, folderDepth int) int {
	n := 0
	for i := from; i < len(rows) && rows[i].Depth > folderDepth; i++ {
		n++
	}
	return n
}
