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

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/band"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	"github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/image/thumbnail"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/reveal"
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

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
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
	Queries     []Collection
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
	// Width is the panel's animated frame width as a reader, not a target
	// captured at build: a retained view reads the reveal the frame draws, so
	// a slide costs bindings rather than a rebuild. Use FixedWidth in a test,
	// or where there is no host.
	Width ui.Reader[float32]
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
	// TypesCollapsed, QueriesCollapsed and FoldersCollapsed fold a section's
	// rows away behind its label; the label and its controls stay.
	TypesCollapsed   bool
	QueriesCollapsed bool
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
	// SpringPath and SpringAt report the closed folder the drag is resting
	// on. Spring owns the timer; these two are the same fact for a view or a
	// test to read without reaching into the timer.
	SpringPath string
	SpringAt   time.Time
	// Spring is the resting hover that opens a closed folder. It lives with
	// the host so the wait survives a rebuilt view and is cancelled when the
	// drag leaves, not by a frame that finds nothing.
	Spring *dnd.SpringLoad
	// OverPath is the row the drag is over, set by that row's own zone as
	// the pointer moves and cleared when it leaves. It is how an expanded
	// folder's scope container learns the pointer is among its descendants:
	// the innermost zone wins the pointer, so the container is never asked —
	// its descendants tell it. It is a signal because the retained view must
	// follow the pointer without a rebuild; read it through OverPath.
	overPath *ui.Signal[string]
	// overInside is whether that row judges the pointer to be on its inside
	// band — a folder row's top and bottom slivers mean "beside it", and a
	// scope must not light for a drop that would not land in it.
	overInside *ui.Signal[bool]
	// dragging is whether a row of this panel is carrying something. A drag
	// is a move, not a hover: the rows it crosses keep their resting fill
	// while it is in flight.
	dragging *ui.Signal[bool]
}

// OverPath is the row the drag is over, or "".
func (d *DropState) OverPath() string {
	if d == nil || d.overPath == nil {
		return ""
	}
	return d.overPath.Get()
}

// OverInside is whether the row the drag is over holds it inside its band.
func (d *DropState) OverInside() bool {
	return d != nil && d.overInside != nil && d.overInside.Get()
}

// overPeek reads the over state without subscribing: a painter runs outside
// the reactive graph.
func (d *DropState) overPeek() (string, bool) {
	if d == nil || d.overPath == nil {
		return "", false
	}
	return d.overPath.Peek(), d.overInside.Peek()
}

// SetOver reports where the drag is. Writing the same report twice is a
// no-op, so a still pointer does not wake the view.
func (d *DropState) initOver() {
	if d == nil {
		return
	}
	if d.overPath == nil {
		d.overPath = ui.NewSignal("")
		d.overInside = ui.NewSignal(false)
	}
	if d.dragging == nil {
		d.dragging = ui.NewSignal(false)
	}
}

// SetDragging reports that a row is carrying something, so a row crossed by
// the drag paints no hover.
func (d *DropState) SetDragging(on bool) {
	if d == nil {
		return
	}
	d.initOver()
	if d.dragging.Peek() != on {
		d.dragging.Set(on)
	}
}

// Dragging reports whether a drag is in flight, for a binding to follow.
func (d *DropState) Dragging() bool {
	return d != nil && d.dragging != nil && d.dragging.Get()
}

func (d *DropState) draggingPeek() bool {
	return d != nil && d.dragging != nil && d.dragging.Peek()
}

func (d *DropState) SetOver(path string, inside bool) {
	if d == nil {
		return
	}
	d.initOver()
	if d.overPath.Peek() != path {
		d.overPath.Set(path)
	}
	if d.overInside.Peek() != inside {
		d.overInside.Set(inside)
	}
}

// Labels carries the visible text of the sidebar. Empty fields fall back to
// DefaultLabels, so a host only overrides what it wants to change.
type Labels struct {
	Types       string
	Queries     string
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
		Queries:              i18n.SidebarQueries(),
		Folders:              "Folders",
		EmptyTree:            "No folders yet",
		Search:               i18n.MenuSearchWorkspace(),
		New:                  i18n.DocumentNew(),
		NewMenu:              i18n.MenuNew(),
		SwitchVault:          i18n.MenuOpenFolder(),
		Settings:             i18n.SettingsTitle(),
		AI:                   i18n.AiAssistant(),
		NewNote:              i18n.DocumentNew(),
		NewFolder:            i18n.FilesNewFolderMenu(),
		Collapse:             i18n.FilesCollapseMenu(),
		Expand:               "Expand",
		OpenFolder:           i18n.MenuOpenFolder(),
		OpenFile:             i18n.CommonOpenFile(),
		Outline:              i18n.MenuOutline(),
		Trash:                i18n.CommonMoveToTrash(),
		TypeChangeIcon:       i18n.SidebarTypeChangeIcon(),
		TypeRename:           i18n.SidebarTypeRename(),
		TypeRenameEverywhere: i18n.SidebarTypeRenameEverywhere(),
	}
}

func (l Labels) withDefaults() Labels {
	d := DefaultLabels()
	l.Types = or(l.Types, d.Types)
	l.Queries = or(l.Queries, d.Queries)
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
	// ToggleQueries folds the queries section's rows away behind its label.
	ToggleQueries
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

// sidebarLeadingPad and sidebarTrailingPad are the room the sidebar keeps on
// either side of its rows: the panel's own four DIP plus the frame's correction
// on that edge.
func sidebarLeadingPad() float32  { return 4 + theme.FrameInsets().Left }
func sidebarTrailingPad() float32 { return 4 + theme.FrameInsets().Right }

// RenderView draws the sidebar into the area its parent gives it: the full height
// of the panel, transparent so the shell's canvas or material shows through.
func RenderView(model ViewModel, dispatch func(Action)) {
	c := ui.Current()
	if c == nil {
		return
	}
	labels := model.Labels.withDefaults()
	model.Drop.initOver()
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
	// inset and once to the band that starts on its rim (see theme.ChromeBand). The
	// column below keeps its own four DIP on either side plus the correction on
	// the outside; its bottom takes the frame's rim, the one edge no band
	// carries.
	// TODO(mygo 1.0): .Padding(sidebarTrailingPad()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Transparent), s.Padding(0, sidebarTrailingPad(), theme.FrameInsets().Bottom, sidebarLeadingPad())).Children(func() {
		dragRow()
		_ = brandRow(model, labels, model.Rename, dispatch)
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
		body := ui.ScrollView().Scrollbars(false)
		if model.Scroll != nil {
			body = body.TrackScroll(model.Scroll)
		}
		body = body.Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
		if model.ScrollEdge && model.Scroll != nil {
			// Rows dissolve into the sidebar's material where the scroll still
			// has somewhere to go: a short reach, so the signal costs no row.
			// It is a mask, not a painted tint: the sidebar is transparent, so
			// any tint would add light to the window material behind it. The
			// container's own bar paints after the mask, so it stays clear.
			// The cut is read inside the effect, not at build: a retained view
			// is made before its first layout, when the scroll has no MaxY yet,
			// and a band decided here would never arrive.
			body = edgefade.AttachEdge(body, model.Scroll, edgefade.ScrollEdge{
				Treatment: edgefade.Dissolve,
				Reach:     edgefade.SmallReach,
			})
		}
		body.Children(func() {
			collectionRows(model.Collections, model.Drop, dispatch)
			if len(model.Queries) > 0 {
				sectionGap()
				eyebrow(labels.Queries, eyebrowControls{
					collapseLabel: labels.Collapse, expandLabel: labels.Expand,
					collapsed: model.QueriesCollapsed,
					onToggle:  func() { emit(dispatch, Action{Kind: ToggleQueries}) },
				})
				if !model.QueriesCollapsed {
					collectionRows(model.Queries, model.Drop, dispatch)
				}
			}
			if len(model.Types) > 0 {
				sectionGap()
				eyebrow(labels.Types, eyebrowControls{
					collapseLabel: labels.Collapse, expandLabel: labels.Expand,
					collapsed: model.TypesCollapsed,
					onToggle:  func() { emit(dispatch, Action{Kind: ToggleTypes}) },
				})
				if !model.TypesCollapsed {
					typeRows(model.Types, model.Rename, labels, model.Drop, dispatch)
				}
			}
			sectionGap()
			eyebrow(labels.Folders, eyebrowControls{
				newLabel:      labels.NewFolder,
				collapseLabel: labels.Collapse, expandLabel: labels.Expand,
				collapsed: model.FoldersCollapsed,
				onNew:     func() { emit(dispatch, Action{Kind: NewFolder}) },
				onToggle:  func() { emit(dispatch, Action{Kind: ToggleFolders}) },
			})
			if !model.FoldersCollapsed {
				treeRows(model.Tree, model.Rename, model.TreeReflow, model.Drop, model.MoveFolders, labels, dispatch)
			}
		})
		footer(labels, dispatch)
		listBar(model, body)
	})
}

// dragRow is the window drag band. It paints nothing: the system traffic
// lights and the shell's absolute panel toggle own the left area. Its height
// stays dragRowMinHeight: the lights are placed inside this band, so moving
// them down must not push the brand row with them.
func dragRow() {
	// The window's title band: the one band the sidebar owns, and the reason
	// the identity row starts on the frame's floor rather than on its rim.
	c := ui.Current()
	bar := c.TitleBar().Get()
	frameBand := band.Window()
	frameBand.Rim(band.Spec{
		Leading: bar.Left, Trailing: bar.Right, Drag: true,
	})
}

// brandRects is where the brand row put its three parts, for the test that
// keeps them one group: the badge, the name and the menu belong together, and
// the geometry is the only thing that says so.
type brandRects struct {
	// The parts are the elements, not the boxes they showed when the row was
	// made: a retained view is built before its first layout, so only the
	// element can tell where it landed after a frame.
	badge, name, menu ui.Element
	nameShown         bool
}

func brandRow(model ViewModel, labels Labels, rename *RenameEdit, dispatch func(Action)) brandRects {
	c := ui.Current()
	t := c.Theme()
	dark := t.Dark
	var rects brandRects
	// The name's room is an arithmetic, not a width guess: the row's own
	// width, less the pill's fixed parts, less the action cluster, less the
	// gap between them. The label is measured with the face the row draws it
	// in, so a short name keeps its width and a long one knows what the cut
	// costs.
	label := vaultLabel(model)
	textWidth := c.ShapeText(label, s.Of(s.FontSize(brandTypeSize), s.FontWeight(500)), 0).Width
	layout := brandNameAt(brandRowWidth(modelWidth(model)), brandActionWidth(model.ShowAI), textWidth)
	rects.nameShown = layout.Shown
	// The row clips to its own box. Its height is 44 and its content 28, and
	// no future change to either may paint over the rows below; the
	// arithmetic above keeps the name inside the row, and the clip is the
	// guarantee that the row never lends its ink to a neighbour.
	band.Window().Row(band.Spec{Center: true}).
		Style(s.Margin(0, -brandTrailingShift, 0, 0), s.Padding(0, 0, 0, brandInset), s.Overflow(s.Clip)).Children(func() {
		// The badge, the name and the menu are one control, as a vault switcher
		// is: the pointer anywhere in it lights the whole pill, and a click
		// opens the menu the chevron points at. Lighting only the chevron would
		// say the name beside it is text, which nobody can click.
		// The pill is the vault switcher and is named by what it does — the
		// menu's own first action — while the tooltip says which vault it is.
		pill := ui.Row().Key("sidebar-brand").Style(s.NoShrink(true), s.Height(brandPillH), s.Radius(brandPillPadH), s.Padding(0, brandPillPad), s.Gap(brandGap), s.Align(s.Center), s.Cursor(s.CursorPointer))
		// While the name is the field, the pill is not one named control: a
		// named group treats its text as the group's, and a menu button prunes
		// its subtree, so the field inside it would vanish from the
		// accessibility tree. The row keeps its fill and its place.
		vaultEditing := rename != nil && rename.Kind == RenameKindVault
		if !vaultEditing {
			pill.Label(labels.SwitchVault).Tooltip(brandTooltip(model))
			pill.Menu(func(menu *ui.Menu) { vaultMenuItems(menu, model, labels, dispatch) })
		}
		pill.Style(s.Hover(s.Background(hoverFill(t))))
		pill.Children(func() {
			rects.badge = logo(dark)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
					rects.name = vaultRenameField(rename, textWidth, layout.Width, dark, dispatch)
				} else {
					// TODO(mygo 1.0): .MaxWidth(layout.Width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					rects.name = ui.Text(label).Style(s.FontSize(brandTypeSize), s.FontWeight(500), s.TextColor(theme.SidebarText(dark)), s.SingleLine(true), s.MaxWidth(layout.Width))
				}
			}
			rects.menu = vaultChevron(dark)
		})
		ui.Spacer()
		if model.ShowAI {
			iconButton(icons.AI(), labels.AI, brandActionInk(dark), func() {
				emit(dispatch, Action{Kind: ToggleAI})
			})
		}
		iconButtonSized(icons.Search(), labels.Search, brandActionInk(dark), chromeGlyph-brandSearchGlyphStep, func() {
			emit(dispatch, Action{Kind: Search})
		})
		// New note is pinned to the row's trailing edge and search sits one
		// step away from it: the two verbs are not a single cluster, and the
		// gap belongs to search's trailing side so the plus never moves.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if pad := brandSearchPad(); pad > 0 {
			// TODO(mygo 1.0): .Width(pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(pad), s.NoShrink(true))
		}
		iconButtonSized(icons.New(), labels.New, brandActionInk(dark), chromeGlyph-brandNewGlyphStep, func() {
			emit(dispatch, Action{Kind: NewNote})
		})
		// The plus's menu corner rides on its trailing side, two DIP away, so
		// the pair reads as one control that can make more than a note.
		ui.Box().Style(s.Width(brandNewMenuGap), s.NoShrink(true))
		// The corner tucks under the plus's edge: a translation, not a negative
		// gap, so the row still lays out a positive width. Their hit boxes
		// overlap by that much, which is the price of the mark reading as one
		// control; the clickable split can be redrawn later without moving it.
		ui.Box().Style(s.Translate(brandNewMenuShift, 0), s.NoShrink(true)).Children(func() {
			newNoteMenu(dark, labels, dispatch)
		})
	})
	return rects
}

// logo is the vault's mark. The vault is a folder, and the app has no brand
// of its own to put here: a saturated tile carrying an initial reads as a
// product logo, which is the one thing a place in the sidebar is not.
func logo(dark bool) ui.Element {
	box := ui.Box().Style(s.Width(brandBadge), s.Height(brandBadge), s.NoShrink(true), s.Justify(s.Center), s.Align(s.Center))
	box.Children(func() {
		ui.Icon(icons.Library()).Style(s.Width(16), s.Height(16), s.TextColor(theme.SidebarIconQuiet(dark)))
	})
	return box
}

func appName(name string) string {
	if name == "" {
		return "Tarn"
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
func vaultRenameField(rename *RenameEdit, textWidth, maxWidth float32, dark bool, dispatch func(Action)) ui.Element {
	// The brand row's gap between the badge and the name is the bleed the
	// ring spends to the name's left, so the name keeps its column.
	const bleed float32 = brandGap
	width := min(textWidth+2*bleed, maxWidth+bleed)
	return inlineRenameField(inlineRename{
		Edit: rename, Label: i18n.FilesRenameTitle(),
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

// FixedWidth is a width that does not move. A component test and a caller
// with no host use it; the shell passes the host's animated reveal.
func FixedWidth(w float32) ui.Reader[float32] { return fixedWidth(w) }

type fixedWidth float32

func (w fixedWidth) Get() float32  { return float32(w) }
func (w fixedWidth) Peek() float32 { return float32(w) }

// modelWidth is the panel width to lay the brand row out with. It is a Peek:
// the brand's room is decided once, at build, and must not make the sidebar
// rebuild on every frame of a reveal.
func modelWidth(model ViewModel) float32 {
	if model.Width == nil {
		return 268
	}
	return model.Width.Peek()
}

func brandRowWidth(panelWidth float32) float32 {
	return panelWidth - sidebarLeadingPad() - sidebarTrailingPad()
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
func vaultChevron(dark bool) ui.Element {
	// Two chevrons facing away read as "choose / switch", where one pointing
	// down reads as "expand this section".
	icon := ui.Box().Style(s.Width(brandChevron), s.Height(brandChevron), s.NoShrink(true), s.Justify(s.Center), s.Align(s.Center))
	icon.Children(func() {
		ui.Icon(icons.ChevronsUpDown()).Style(s.Width(12), s.Height(12), s.TextColor(theme.SidebarIconQuiet(dark)))
	})
	return icon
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
		menu.Item(i18n.FilesRenameTitle()).OnClick(func() {
			emit(dispatch, Action{Kind: RenameVault})
		})
		menu.Separator()
	}
	menu.Item(labels.OpenFolder).OnClick(func() {
		emit(dispatch, Action{Kind: OpenFolder})
	})
	menu.Item(labels.OpenFile).OnClick(func() {
		emit(dispatch, Action{Kind: OpenFile})
	})
	menu.Item(labels.Outline).OnClick(func() {
		emit(dispatch, Action{Kind: ToggleOutline})
	})
	menu.Separator()
	menu.Item(labels.Search).OnClick(func() {
		emit(dispatch, Action{Kind: Search})
	})
	menu.Separator()
	menu.Item(labels.NewFolder).OnClick(func() {
		emit(dispatch, Action{Kind: NewFolder})
	})
	if model.ShowAI {
		menu.Item(labels.AI).OnClick(func() {
			emit(dispatch, Action{Kind: ToggleAI})
		})
	}
}

// newNoteMenu is the plus's corner: the mark that says the button has more than
// one thing to make. It opens a menu rather than acting, so the plus can stay a
// plus.
func newNoteMenu(dark bool, labels Labels, dispatch func(Action)) {
	c := ui.Current()
	button := ui.ButtonBase().Style(s.Width(brandNewMenu), s.Height(chromeButtonSize), s.NoShrink(true), s.Radius(7), s.Padding(0), s.Justify(s.Center), s.Align(s.Center), s.Cursor(s.CursorPointer)).
		Label(labels.New).Tooltip(labels.New)
	button.Menu(func(m *ui.Menu) {
		m.Item(labels.New).OnClick(func() {
			emit(dispatch, Action{Kind: NewNote})
		})
		m.Item(labels.NewFolder).OnClick(func() {
			emit(dispatch, Action{Kind: NewFolder})
		})
	})
	button.Style(s.Hover(s.Background(hoverFill(c.Theme()))))
	button.Children(func() {
		// The corner is the second half of one control: like the reference,
		// it is smaller and quieter than the mark it hangs from.
		// TODO(mygo 1.0): .TextColor(theme.SidebarIconQuiet(dark).Alpha(0.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icons.ChevronDownMark()).Style(s.Width(brandCornerGlyph), s.Height(brandCornerGlyph), s.TextColor(theme.SidebarIconQuiet(dark).Alpha(0.65)))
	})
}

// iconButton is the chrome button shared by the brand and footer rows: one
// chromeButtonSize square, so the brand row can count the cluster it leaves.
func iconButton(icon *ui.SVG, label string, tint s.Color, onClick func()) {
	iconButtonSized(icon, label, tint, chromeGlyph, onClick)
}

// iconButtonSized is iconButton with a mark of its own size: the plus draws a
// step smaller than search so the pair reads as a mark and its tail rather than
// two equal verbs.
// brandActionInk is the brand row's verbs: the chrome's action ink, one small
// step down, so the row sits under the title it belongs to rather than level
// with it.
func brandActionInk(dark bool) s.Color {
	return theme.SidebarActionIcon(dark).Alpha(brandActionDim)
}

func iconButtonSized(icon *ui.SVG, label string, tint s.Color, size float32, onClick func()) {
	// The chrome's buttons read at the size of the row they sit over: a 24 box
	// with a 14 icon left the brand row looking like it was drawn at 80%.
	c := ui.Current()
	button := ui.ButtonBase().Style(s.Width(chromeButtonSize), s.Height(chromeButtonSize), s.NoShrink(true), s.Radius(7), s.Padding(0), s.Justify(s.Center), s.Align(s.Center), s.Cursor(s.CursorPointer)).
		Label(label).Tooltip(label)
	if onClick != nil {
		button.Style(s.Hover(s.Background(hoverFill(c.Theme()))))
	}
	if onClick != nil {
		button.OnClick(onClick)
	}
	button.Children(func() {
		ui.Icon(icon).Style(s.Width(size), s.Height(size), s.TextColor(tint))
	})
}

func collectionRows(collections []Collection, drop *DropState, dispatch func(Action)) {
	if len(collections) == 0 {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(0)).Children(func() {
		for _, collection := range collections {
			collection := collection
			navRow(collectionIcon(collection), collection.Label, collection.Selected, func() {
				emit(dispatch, Action{Kind: SelectCollection, CollectionID: collection.ID})
			}, collectionDropOptions(collection), drop, dispatch)
		}
	})
}

func typeRows(types []Collection, rename *RenameEdit, labels Labels, drop *DropState, dispatch func(Action)) {
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(0)).Children(func() {
		for _, folder := range types {
			folder := folder
			if rename != nil && rename.Kind == RenameKindType && rename.ID == folder.ID {
				typeRenameRow(folder, rename, labels, dispatch)
				continue
			}
			navRow(folderIcon(folder), folder.Label, folder.Selected, func() {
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
					m.Item(labels.TypeChangeIcon).OnClick(func() {
						emit(dispatch, Action{Kind: ChangeTypeIcon, CollectionID: folder.ID})
					})
					m.Item(labels.TypeRename).OnClick(func() {
						emit(dispatch, Action{Kind: RenameType, CollectionID: folder.ID})
					})
					m.Item(labels.TypeRenameEverywhere).OnClick(func() {
						emit(dispatch, Action{Kind: RenameTypeEverywhere, CollectionID: folder.ID})
					})
				},
			}, drop, dispatch)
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
func typeRenameRow(row Collection, rename *RenameEdit, labels Labels, dispatch func(Action)) ui.Element {
	c := ui.Current()
	t := c.Theme()
	dark := t.Dark
	line := ui.Row().Key("sidebar-type-rename").Style(s.Width(s.Fill), s.Height(rowHeight), s.NoShrink(true), s.Radius(rowRadius), s.Padding(0, 8), s.Gap(8), s.Align(s.Center))
	hovered := ui.NewSignal(false)
	line.OnHover(func(in bool) {
		hovered.Set(in)
		line.Repaint()
	})
	line.Draw(func(p *ui.Painter, box ui.Rect) {
		switch {
		case row.Selected:
			paintRowWash(p, box, theme.RowSelected(dark), rowRadius, t)
		case hovered.Peek() && !p.Pressed():
			paintRowWash(p, box, hoverFill(t), rowRadius, t)
		}
	})
	labelInk, labelWeight := theme.SidebarTextQuiet(dark), 450
	if row.Selected {
		labelInk, labelWeight = theme.SidebarText(dark), 500
	}
	line.Children(func() {
		ui.Icon(folderIcon(row)).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(theme.SidebarIcon(dark)))
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
			inlineRenameField(inlineRename{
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
	if strings.HasPrefix(collection.ID, "query:") {
		return icons.Search()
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
func navRow(icon *ui.SVG, label string, selected bool, onClick func(), opts navRowOptions, drop *DropState, dispatch func(Action)) ui.Element {
	c := ui.Current()
	t := c.Theme()
	dark := t.Dark
	row := ui.ButtonBase().Label(label).Style(s.Width(s.Fill), s.Height(rowHeight), s.NoShrink(true), s.Radius(rowRadius), s.Padding(0, 8), s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorPointer))
	// A row's wash is a paint, not a style background: it stops at the bar's
	// inner edge, and it is not a hover while a drag is in flight. The state
	// lives in the row so the retained view repaints only that row.
	hovered := ui.NewSignal(false)
	row.OnHover(func(in bool) {
		hovered.Set(in)
		row.Repaint()
	})
	row.Draw(func(p *ui.Painter, box ui.Rect) {
		switch {
		case selected:
			paintRowWash(p, box, theme.RowSelected(dark), rowRadius, t)
		case hovered.Peek() && !p.Pressed() && !drop.draggingPeek():
			paintRowWash(p, box, hoverFill(t), rowRadius, t)
		}
	})
	if drop != nil {
		ui.Watch(func() bool { return drop.Dragging() }, func(_, _ bool) { row.Repaint() })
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
	var dropping *ui.Signal[bool]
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
	row.Children(func() {
		iconEl := ui.Icon(icon).Style(s.Width(14), s.Height(14), s.TextColor(iconInk))
		iconEl.OnClick(onClick)
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
			labelEl := ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(s.Weight(labelWeight)), s.TextColor(labelInk), s.SingleLine(true), s.Ellipsis("…"))
			labelEl.OnClick(onClick)
		})
		if opts.Count > 0 {
			drawRowCount(opts.Count, dark)
		}
	})
	if dropping != nil {
		// The same dashed overlay a folder row shows: the row names itself as
		// the place a drop would land. Its box is the row's own; the row's
		// padding is the band's inner air.
		ui.Show(dropping, func() {
			row.DrawOver(func(p *ui.Painter, box ui.Rect) {
				dnd.DropOverlay(p, box, rowRadius, dark)
			})
		})
	}
	return row
}

// drawFolderIcon is the row's mark.
func drawFolderIcon(line ui.Element, row TreeRow, tint s.Color) {
	ui.Icon(rowIcon(row)).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(tint))
}

// treeRows draws the vault's visible rows: folders carry a chevron and their
// depth's indent, files line their icons up under the folder's.
func treeRows(rows []TreeRow, rename *RenameEdit, reflow *dnd.Reflow, drop *DropState, moveFolders func() []string, labels Labels, dispatch func(Action)) {
	c := ui.Current()
	now := c.Now()
	// A view may be built before the first report: make the place signals now,
	// so a Watch made below follows the drag instead of a nil signal.
	drop.initOver()
	// The hover and spring state is the host's, reported by the rows' own
	// drag events. A view runs once here, so clearing it at build time would
	// wipe what an event set after the previous frame — the wait would never
	// survive from "the drag rests" to "the folder opens".
	if len(rows) == 0 {
		ui.Row().Style(s.Width(s.Fill), s.Padding(8, 8)).Children(func() {
			// TODO(mygo 1.0): .TextColor(s.Palette.TextMuted.Alpha(0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(labels.EmptyTree).Style(s.FontSize(12), s.TextColor(s.Palette.
				TextMuted.Alpha(0.8)))
		})
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		renderTreeRuns(rows, 0, 0, now, rename, reflow, drop, moveFolders, labels, dispatch)
	})
	motion.Frame(reflow != nil && reflow.Moving())
}

// renderTreeRuns renders the run of rows at childDepth and deeper, nesting an
// expanded folder's descendants inside a container that carries the folder's
// own drop scope. The scope is structural: it grows and shrinks with the
// expansion, follows the hierarchy's indent, and a nested expanded folder's
// container simply wins the pointer over its ancestor's — the tree's shape is
// the zones' shape, not a second geometry kept in step with it.
func renderTreeRuns(rows []TreeRow, from, childDepth int, now time.Time, rename *RenameEdit, reflow *dnd.Reflow, drop *DropState, moveFolders func() []string, labels Labels, dispatch func(Action)) int {
	c := ui.Current()
	i := from
	for i < len(rows) && rows[i].Depth >= childDepth {
		row := rows[i]
		// A row the tree pushed aside — a folder opened, a note moved in
		// or out — starts where it showed and slides to its new place.
		// Not while a drag is in flight: a sliding row's hit box sweeps
		// across the pointer, and the drag-over judgment fires on rows the
		// hand is not on — the scope lights a folder the drop would never
		// land in. During the drag the rows take their places at once.
		// An expanded folder's whole visible body — its row and its
		// descendants — lives in its scope container: one element carrying
		// the folder as a drop target across everything it shows, so the
		// dashed scope includes the parent row itself, the way the tree
		// already reads. The scope is structural: it grows and shrinks with
		// the expansion, follows the hierarchy's indent, and a nested
		// expanded folder's container wins the pointer over its ancestor's.
		if row.Directory && row.Expanded && i+1 < len(rows) && rows[i+1].Depth > row.Depth {
			folder := row
			place := treeDropPlace{target: folder.Path, inside: true}
			box := ui.Column().Style(s.Width(s.Fill))
			// The box lays out the rows full-width, but its scope paints from
			// the folder's own indent column (§24p). The clip makes the hit
			// region that same shape: a pointer in the gutter left of the box
			// is the folder around it's to answer, at the level the eye
			// already reads — depth by indent, not by height alone.
			// The scope takes the pointer only inside the folder's own indent
			// column; the gutter to its left belongs to the folder around it.
			box.HitTest(func(x, _ float32, _ ui.Rect) bool { return x >= folderScopeLeft(folder.Depth) })
			// The container takes the drop for its whole visible body: a
			// file row holds nothing, so a drop resting on a child note is
			// the folder's to answer — the file rows themselves take no
			// zone, and the toolkit's innermost-zone rule hands the drag to
			// this container across everything it shows.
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
				// The release point judges the gutter too: left of this
				// folder's own column the drop belongs to the folder around
				// it, the same edge the row's own band and the painted box
				// read.
				DropAt: func(carried dnd.Carried, at ui.Point) {
					target := place.target
					if x, _, ok := box.WindowToLocal(at.X, at.Y); ok && x < folderScopeLeft(folder.Depth) {
						target = parentPath(folder.Path)
					}
					if (treeDropPlace{target: target, inside: true}).refuses(carried.ID) {
						return
					}
					emit(dispatch, Action{Kind: MoveInto, Path: carried.ID, TargetPath: target})
				},
			})
			// The body's own answer is a judgment too, and it says so: while
			// the pointer is inside this container, the live place is its
			// folder — unless the hand is in the gutter left of its column,
			// which belongs to the folder around it. A Effect could not see
			// the pointer, and a child row that takes no zone (a note) leaves
			// this the innermost answer, so the move is the one report.
			box.OnDragMove(func(_ dnd.Carried, at ui.Point) {
				if drop == nil {
					return
				}
				x, _, ok := box.WindowToLocal(at.X, at.Y)
				if !ok {
					return
				}
				if x < folderScopeLeft(folder.Depth) {
					if parent := parentPath(folder.Path); parent != "" {
						drop.SetOver(parent, true)
					} else {
						drop.SetOver("", false)
					}
					return
				}
				drop.SetOver(folder.Path, true)
			})
			// The container's own report is cleared when the pointer leaves
			// the whole body; a child row reports its own place while it is
			// under the hand, and this must not wipe that answer.
			box.OnDragOver(func(_ dnd.Carried, in bool) {
				if !in && drop != nil && drop.OverPath() == folder.Path {
					drop.SetOver("", false)
				}
			})
			box.Children(func() {
				// The folder row itself is inside the scope, the way the box
				// reads: the row first, then the run of descendants.
				ui.Box().Children(func() {
					if rename != nil && rename.Kind == RenameKindTree && rename.ID == folder.Path {
						treeRenameRow(folder, rename, labels, dispatch)
						return
					}
					treeRow(folder, i, drop, moveFolders, dispatch)
				})
				i = renderTreeRuns(rows, i+1, folder.Depth+1, now, rename, reflow, drop, moveFolders, labels, dispatch)
			})
			// The container lights for three equivalent "it lands here"
			// reports: its own zone is the innermost (the pointer rests on
			// a child note — notes take no zone), its own row is held by
			// its inside band, or a direct child folder's beside band was —
			// a drop that would land in this folder. A deeper expanded
			// folder's own box wins the pointer over this one: deepest box
			// on the deepest folder.
			// The dashed box is the folder's whole visible body — its row
			// and its descendants — painted in this element's own space,
			// where the rect and the painter cannot disagree. Its left edge
			// is the folder row's own content edge, so the box follows the
			// hierarchy's indent and a nested folder's box sits inside its
			// ancestor's. The painter stays registered and asks the live
			// state whether to paint: a Show around DrawOver would leave the
			// last callback on the retained node after it turned false.
			box.DrawOver(func(p *ui.Painter, body ui.Rect) {
				if !scopeOver(drop, folder.Path) {
					return
				}
				left := float32(max(folder.Depth, 0)) * rowIndent
				scope := ui.Rect{
					X: body.X + left, Y: body.Y,
					W: max(body.W-left-rowWashInset(c.Theme()), 0), H: body.H,
				}
				dnd.DropOverlay(p, scope, rowRadius, c.Theme().Dark)
			})
			// The painter asks the live place whether to show, so the box must
			// repaint when the place changes: a retained element is not
			// repainted just because a signal it read with Peek moved.
			if drop != nil {
				ui.WatchFunc(
					func() [2]any {
						return [2]any{drop.OverPath(), drop.OverInside()}
					},
					func(_, _ [2]any) { box.Repaint() },
					func(a, b [2]any) bool { return a == b },
				)
			}
			continue
		}
		ui.Column().Children(func() {
			if rename != nil && rename.Kind == RenameKindTree && rename.ID == row.Path {
				treeRenameRow(row, rename, labels, dispatch)
				return
			}
			treeRow(row, i, drop, moveFolders, dispatch)
		})
		i++
	}
	return i
}

// folderScopeLeft is the scope box's left edge for a folder at depth: the
// tree's own edge for a top-level folder, one indent step per level. The
// expanded container's box and the collapsed folder's row target share
// it — two paints, one number (§24d).
func folderScopeLeft(depth int) float32 {
	return float32(max(depth, 0)) * rowIndent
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
	springDelay = dnd.SpringDelay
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

// springOpen arms the resting hover that opens a closed folder. The wait is a
// dnd.SpringLoad timer owned by the host's DropState, so a still pointer opens
// the folder after springDelay and a rebuilt view does not restart the wait.
func springOpen(c *ui.Context, drop *DropState, row TreeRow, dispatch func(Action)) {
	if c == nil || drop == nil || !row.Directory || row.Expanded {
		return
	}
	if drop.Spring == nil {
		drop.Spring = dnd.NewSpringLoad()
	}
	now := c.Now()
	before := drop.Spring.Target()
	drop.Spring.Hover(c, row.Path, func(target string) {
		// The host's expansion of the folder is what the callback asks for.
		// SpringLoad clears the wait before it calls this, and the host may
		// replace the DropState that holds it, so only the path is reported.
		drop.SpringPath, drop.SpringAt = "", time.Time{}
		emit(dispatch, Action{Kind: ExpandFolder, Path: target})
	})
	if drop.Spring.Target() == row.Path && before != row.Path {
		drop.SpringPath, drop.SpringAt = row.Path, now
	}
}

// scopeOver reports whether the drag's live place says the folder's scope
// should paint: the folder's own row holds the inside band, or a direct
// child's beside band would land in it.
func scopeOver(drop *DropState, folder string) bool {
	if drop == nil {
		return false
	}
	overPath, overInside := drop.overPeek()
	return overPath == folder && overInside ||
		!overInside && path.Dir(overPath) == folder
}

// springCancel stops a wait a drag is no longer resting on.
func springCancel(drop *DropState) {
	if drop == nil {
		return
	}
	if drop.Spring != nil {
		drop.Spring.Leave()
	}
	drop.SpringPath, drop.SpringAt = "", time.Time{}
}

// treeRenameRow is a tree line whose own title is the field: same height,
// indent, icon and trailing count, with the accent ring around the text
// region alone. The row keeps its place; only its label becomes editable.
func treeRenameRow(row TreeRow, rename *RenameEdit, labels Labels, dispatch func(Action)) ui.Element {
	c := ui.Current()
	t := c.Theme()
	dark := t.Dark
	indent := float32(max(row.Depth, 0)) * rowIndent
	// TODO(mygo 1.0): .Padding(8 + indent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	line := ui.Row().Key("sidebar-tree-rename").Style(s.Width(s.Fill), s.Height(rowHeight), s.NoShrink(true), s.Radius(rowRadius), s.Padding(0, 8, 0, 8+indent), s.Gap(6), s.Align(s.Center))
	hovered := ui.NewSignal(false)
	line.OnHover(func(in bool) {
		hovered.Set(in)
		line.Repaint()
	})
	line.Draw(func(p *ui.Painter, box ui.Rect) {
		switch {
		case row.Selected:
			paintRowWash(p, box, theme.RowSelected(dark), rowRadius, t)
		case hovered.Peek() && !p.Pressed():
			paintRowWash(p, box, hoverFill(t), rowRadius, t)
		}
	})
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
			// TODO(mygo 1.0): .Left(indent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			chevron := ui.Box().Style(s.Position(s.Absolute), s.Left(indent), s.Top((rowHeight-12)/2), s.Width(rowSlot), s.Height(12), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
				ui.Icon(glyph).Style(s.Width(9), s.Height(9), s.TextColor(theme.SidebarIconQuiet(dark)))
			})
			chevron.OnClick(func() { emit(dispatch, Action{Kind: ToggleFolder, Path: row.Path}) })
		}
		drawFolderIcon(line, row, iconInk)
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
			inlineRenameField(inlineRename{
				Edit: rename, Label: i18n.FilesRenameTitle(),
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
		if row.Directory && row.Count > 0 {
			ui.Show(hovered, func() { drawRowCount(row.Count, dark) })
		}
	})
	return line
}

// treeRow is one tree line: 28 high, indented by depth, a chevron for a
// folder, the file's own icon for a note.
func treeRow(row TreeRow, rowIdx int, drop *DropState, moveFolders func() []string, dispatch func(Action)) ui.Element {
	c := ui.Current()
	t := c.Theme()
	dark := t.Dark
	title := row.Title
	if title == "" {
		title = row.Path
	}
	indent := float32(max(row.Depth, 0)) * rowIndent
	// TODO(mygo 1.0): .Padding(8 + indent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	line := ui.ButtonBase().Label(title).Style(s.Width(s.Fill), s.Height(rowHeight), s.NoShrink(true), s.Radius(rowRadius), s.Padding(0, 8, 0, 8+indent), s.Gap(6), s.Align(s.Center), s.Cursor(s.CursorPointer))
	hovered := ui.NewSignal(false)
	line.OnHover(func(in bool) {
		hovered.Set(in)
		line.Repaint()
	})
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
	line.OnDragging(func(on bool) { drop.SetDragging(on) })
	// A folder row is a place things land: its middle band means "into this
	// folder", its top and bottom slivers mean "beside it, in the folder
	// around it". A file row is not a place at all — the file holds nothing,
	// and a drop that rests on it belongs to the folder around it, which is
	// the expanded folder's container's job — so file rows take no zone and
	// can never steal the judgment from the folder that owns the subtree.
	var place treeDropPlace
	var dropping *ui.Signal[bool]
	// insideBand is the half of the judgment that needs the pointer's place:
	// OnDragOver arrives before OnDragMove on entry, so a Refuse that read
	// the band would always see the zero value and refuse every row. The
	// band is therefore judged on OnDragMove, and DropAt judges the release
	// point again, where the toolkit gives it.
	insideBand := ui.NewSignal(false)
	// A file row deeper than the root takes no zone: it holds nothing, and
	// a drop resting on it belongs to the expanded folder whose subtree it
	// sits in — that folder's container is the innermost zone there, and
	// its box lights across the whole body. A root-level file row keeps a
	// zone: the root itself has no container, and the row is where a drop
	// still lands.
	if row.Directory || row.Depth == 0 {
		// The row's zone judges by bands up and down, and by indent across:
		// left of the folder's own indent column is the folder around it's
		// gutter, the level the eye reads there — the same edge the row's
		// dashed target and its scope's box paint from (§24p).
		if row.Directory && row.Depth > 0 {
			line.HitTest(func(x, _ float32, _ ui.Rect) bool { return x >= folderScopeLeft(row.Depth) })
		}
		line.OnDragMove(func(carried dnd.Carried, at ui.Point) {
			_, y, ok := line.WindowToLocal(at.X, at.Y)
			if !ok {
				return
			}
			place = placeOf(row, y, rowHeight)
			// The band edge forgives: the inside and beside answers light
			// different indicators, so while the hand rests on the same row
			// it held last, a judgment within a few pixels of the edge keeps
			// the judgment it had.
			if drop != nil && drop.OverPath() == row.Path && place.inside != drop.OverInside() {
				edge := float32(rowHeight) * rowInsideBand
				if y >= edge-rowBandStay && y <= edge+rowBandStay ||
					y >= rowHeight-edge-rowBandStay && y <= rowHeight-edge+rowBandStay {
					place.inside, place.target = drop.OverInside(), func() string {
						if drop.OverInside() {
							return row.Path
						}
						if dir := path.Dir(row.Path); dir != "." && dir != "/" {
							return dir
						}
						return ""
					}()
				}
			}
			accepted := !place.refuses(carried.ID)
			insideBand.Set(accepted && place.inside)
			if drop != nil {
				if accepted && place.inside {
					drop.SetOver(row.Path, true)
				} else if drop.OverPath() == row.Path {
					drop.SetOver("", false)
				}
			}
			if accepted && place.inside && row.Directory && !row.Expanded {
				springOpen(c, drop, row, dispatch)
			} else if drop != nil && drop.SpringPath == row.Path {
				springCancel(drop)
			}
		})
		line.OnDragOver(func(_ dnd.Carried, in bool) {
			if in {
				// The band is not known until OnDragMove, which the toolkit
				// calls after this on entry; the move sets it.
				return
			}
			insideBand.Set(false)
			if drop == nil {
				return
			}
			if drop.OverPath() == row.Path {
				drop.SetOver("", false)
			}
			if drop.SpringPath == row.Path {
				springCancel(drop)
			}
		})
		dropping = dnd.Takes(line, dnd.Zone{
			Accepts: []dnd.Kind{dnd.Note, dnd.File, dnd.Folder},
			// Only the kind is refused here. The band and the home/subtree
			// judgment need the pointer's place, which Refuse cannot see: it
			// runs before OnDragMove on entry, so a coordinate-dependent
			// Refuse would judge every row against y=0 and refuse the drop.
			Refuse: func(carried dnd.Carried) bool {
				return carried.Kind != dnd.Note && carried.Kind != dnd.File && carried.Kind != dnd.Folder
			},
			DropAt: func(carried dnd.Carried, at ui.Point) {
				if drop != nil && drop.SpringPath == row.Path {
					springCancel(drop)
				}
				_, y, ok := line.WindowToLocal(at.X, at.Y)
				if !ok {
					return
				}
				released := placeOf(row, y, rowHeight)
				if released.refuses(carried.ID) {
					return
				}
				emit(dispatch, Action{Kind: MoveInto, Path: carried.ID, TargetPath: released.target})
			},
		})
	}
	inside := func() bool {
		return dropping != nil && dropping.Get() && insideBand.Get() && !row.Expanded
	}
	line.Draw(func(p *ui.Painter, box ui.Rect) {
		switch {
		case row.Selected:
			paintRowWash(p, box, theme.RowSelected(dark), rowRadius, t)
		case hovered.Peek() && !p.Pressed() && !drop.draggingPeek():
			paintRowWash(p, box, hoverFill(t), rowRadius, t)
		}
	})
	if drop != nil {
		ui.Watch(func() bool { return drop.Dragging() }, func(_, _ bool) { line.Repaint() })
	}
	// A collapsed folder's dashed target: the only "into this folder"
	// indicator a closed folder has. An expanded folder's container paints
	// its whole body over the row, so painting this too would stack two
	// boxes on one meaning.
	if dropping != nil {
		line.Style(s.Dynamic(func() s.Attr {
			if inside() {
				return s.Background(theme.RowSelected(dark))
			}
			return s.Attr{}
		}))
		line.DrawOver(func(p *ui.Painter, box ui.Rect) {
			if !inside() {
				return
			}
			left := folderScopeLeft(row.Depth)
			dnd.DropOverlay(p, ui.Rect{
				X: box.X + left, Y: box.Y,
				W: max(box.W-left-rowWashInset(t), 0), H: box.H,
			}, rowRadius, dark)
		})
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
			fold := i18n.CommonExpand()
			if row.Expanded {
				fold = i18n.CommonCollapse()
			}
			m.Item(fold).OnClick(func() {
				emit(dispatch, Action{Kind: ToggleFolder, Path: row.Path})
			})
			m.Separator()
			m.Item(i18n.DocumentNew()).OnClick(func() {
				emit(dispatch, Action{Kind: NewNoteIn, Path: row.Path})
			})
			m.Item(i18n.FilesNewFolderMenu()).OnClick(func() {
				emit(dispatch, Action{Kind: NewFolderIn, Path: row.Path})
			})
		} else {
			m.Item(i18n.CommonOpen()).OnClick(func() {
				emit(dispatch, Action{Kind: OpenNote, Path: row.Path})
			})
		}
		// The name edits where it is, so the menu opens the row rather than a
		// dialog: the row stays put and its label becomes the field.
		m.Separator()
		m.Item(i18n.FilesRenameTitle()).OnClick(func() {
			emit(dispatch, Action{Kind: RenameTreeRow, Path: row.Path})
		})
		moveToMenu(m, row.Path, row.Directory, moveFolders, dispatch)
		m.Separator()
		// A folder is a place, not a target: it has no link to copy.
		if !row.Directory {
			m.Item(i18n.CommonCopyLink()).OnClick(func() {
				emit(dispatch, Action{Kind: CopyLink, Path: row.Path, Label: title})
			})
		}
		m.Item(i18n.DocumentCopyPathMenu()).OnClick(func() {
			emit(dispatch, Action{Kind: CopyPath, Path: row.Path})
		})
		// Host commands (the icon picker today) follow the row's own items.
		for _, command := range row.ContextCommands {
			command := command
			m.Separator()
			if command.Enabled {
				m.Item(command.Label).OnClick(func() {
					emit(dispatch, Action{Kind: InvokeContextCommand, Path: row.Path, CommandID: command.ID})
				})
			} else {
				m.Item(command.Label).Disabled(true)
			}
		}
		// Trash stays the last item: it takes the row away, so it must not sit
		// between the commands that still act on it.
		m.Separator()
		m.Item(i18n.CommonMoveToTrash()).Danger().OnClick(func() {
			emit(dispatch, Action{Kind: Trash, Path: row.Path})
		})
	})
	if row.Anchor != nil {
		row.Anchor(line)
	}
	line.Children(func() {
		if dropping != nil {
			ui.Show(func() bool { return dropping.Get() && !insideBand.Get() }, func() {
				// A line at the row's edge says the item joins this level, and the
				// line's indent says which level that is.
				y := float32(0)
				if place.below {
					y = rowHeight - 2
				}
				// TODO(mygo 1.0): .Left(4 + indent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Position(s.Absolute), s.Top(y), s.Left(4+indent), s.Right(6), s.Height(2), s.Radius(1), s.Background(s.Palette.Accent))
			})
		}
		// The chevron rides in the row's own left padding, over the indent the
		// row already spent, so a folder's icon keeps the collections' column
		// instead of standing one disclosure slot to the right of it.
		if row.Directory {
			glyph := icons.Chevron()
			if row.Expanded {
				glyph = icons.ChevronDown()
			}
			// TODO(mygo 1.0): .Left(indent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			chevron := ui.Box().Style(s.Position(s.Absolute), s.Left(indent), s.Top((rowHeight-12)/2), s.Width(rowSlot), s.Height(12), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
				ui.Icon(glyph).Style(s.Width(9), s.Height(9), s.TextColor(theme.SidebarIconQuiet(dark)))
			})
			chevron.OnClick(func() { emit(dispatch, Action{Kind: ToggleFolder, Path: row.Path}) })
		}
		rowIconInk := theme.SidebarIcon(dark)
		if row.Selected {
			rowIconInk = theme.SidebarIconActive(dark)
		}
		if row.Directory {
			drawFolderIcon(line, row, rowIconInk)
		} else {
			// A note's own picture replaces its glyph in the same 14 DIP slot;
			// until the pixels are ready the glyph is exactly what it was.
			thumbnail.Draw(thumbnail.Request{
				Bitmap: row.Thumbnail, Size: thumbnail.SlotSize,
				Fallback: rowIcon(row), Tint: rowIconInk,
				Edge: theme.PaperBorder(dark),
			})
		}
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
			ink := theme.SidebarTextQuiet(dark)
			weight := 450
			if row.Selected {
				ink = theme.SidebarText(dark)
				weight = 500
			}
			label := ui.Text(title).Style(s.FontSize(12.5), s.FontWeight(s.Weight(weight)), s.TextColor(ink), s.SingleLine(true), s.Ellipsis("…"))
			kind := OpenNote
			if row.Directory {
				kind = ToggleFolder
			}
			label.OnClick(func() { emit(dispatch, Action{Kind: kind, Path: row.Path}) })
		})
		if row.Directory && row.Count > 0 {
			// What the folder holds, quiet at its edge and only while the row is
			// under the pointer: fixed width, so the title takes the trim and the
			// number never moves.
			ui.Show(hovered, func() { drawRowCount(row.Count, dark) })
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

func drawRowCount(count int, dark bool) {
	c := ui.Current()
	// TODO(mygo 1.0): .TextColor(theme.SidebarTextQuiet(dark).Alpha(rowCountInk)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(rowCountInset + rowWashInset(c.Theme()) + rowCountWashAir) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(strconv.Itoa(count)).Style(s.FontSize(rowCountSize), s.FontWeight(400), s.TextColor(theme.SidebarTextQuiet(dark).Alpha(rowCountInk)), s.FontFeatures("tnum"), s.SingleLine(true), s.NoShrink(true), s.Padding(0, rowCountInset+rowWashInset(c.Theme())+rowCountWashAir, 0, 0))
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
	m.Submenu(i18n.CommonMoveTo(), func(sub *ui.Menu) {
		for _, target := range targets {
			label := target
			if target == "" {
				label = i18n.CommonVaultRoot()
			}
			item := sub.Item(label).Disabled(target == parent)
			if target != parent {
				item.OnClick(func() {
					emit(dispatch, Action{Kind: MoveInto, Path: rowPath, TargetPath: target})
				})
			}
		}
	})
}

func footer(labels Labels, dispatch func(Action)) {
	c := ui.Current()
	t := c.Theme()
	ui.Row().Style(s.Height(footerHeight), s.NoShrink(true), s.Align(s.Center)).Children(func() {
		// The settings glyph is quiet ink, not muted text with an alpha on it:
		// chaining took it below the floor the trash beside it keeps.
		iconButton(icons.Settings(), labels.Settings,
			theme.SidebarIconQuiet(t.Dark), func() { emit(dispatch, Action{Kind: Settings}) })
		trashTarget(labels, dispatch)
	})
}

// trashTarget is the footer's quiet trash button and the zone a row or a tab
// can be dropped on. Its armed look is derived from this frame's drag, never
// stored: the frame the press ends it is quiet again, with no cleanup path to
// forget.
func trashTarget(labels Labels, dispatch func(Action)) {
	c := ui.Current()
	t := c.Theme()
	button := ui.ButtonBase().Style(s.Height(28), s.NoShrink(true), s.Radius(7), s.Align(s.Center), s.Gap(6), s.Cursor(s.CursorPointer), s.Hover(s.Background(hoverFill(t)))).Label(labels.Trash).Tooltip(labels.Trash)
	// The trash keeps its place in the footer so nothing moves when a drag
	// starts, and shows itself only while one is in flight: at rest there is
	// nothing to drop, and a quiet footer says so.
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
	button.Style(s.Opacity(func() float32 {
		if over.Get() {
			return 1
		}
		return 0
	}))
	label := labels.Trash
	width := c.ShapeText(label, s.Of(s.FontSize(11), s.FontWeight(500)), 0).Width
	button.Style(s.Dynamic(func() s.Attr {
		if over.Get() {
			return s.Of(s.Width(28+6+width+12), s.Padding(0, 8), s.Background(s.Palette.Danger.Alpha(0.12)))
		}
		return s.Of(s.Width(28), s.Height(28), s.Padding(0))
	}))
	button.Children(func() {
		tint := func() s.Color {
			if over.Get() {
				return s.Palette.Danger
			}
			return theme.SidebarIconQuiet(t.Dark)
		}
		ui.Icon(icons.TrashOpen()).Style(s.Width(16), s.Height(16), s.TextColor(tint))
		ui.Show(over, func() {
			ui.Text(label).Style(s.FontSize(11), s.FontWeight(500), s.TextColor(s.Palette.Danger), s.SingleLine(true), s.Ellipsis("…"))
		})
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
func eyebrow(label string, controls eyebrowControls) {
	c := ui.Current()
	t := c.Theme()
	dark := t.Dark
	row := ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Height(eyebrowHeight), s.Radius(eyebrowRadius), s.Padding(0, 6, 0, 8), s.Gap(2), s.Align(s.Center))
	// A drag crossing the label does not light it: the controls are a hover,
	// and a hover is not the drop the drag is showing.
	shown := ui.NewSignal(false)
	row.OnHover(shown.Set)
	row.Style(s.Dynamic(func() s.Attr {
		if shown.Get() {
			return s.Background(hoverFill(t))
		}
		return s.Attr{}
	}))
	row.Children(func() {
		ui.Text(label).Style(s.FontSize(10.5), s.FontWeight(650), s.TextColor(theme.SectionLabel(dark)), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1))
		if controls.onNew != nil {
			ui.Show(shown, func() { eyebrowButton(label, icons.Plus(), controls.newLabel, true, controls.onNew) })
		}
		if controls.onToggle != nil {
			glyph, name := icons.ChevronDown(), controls.collapseLabel
			if controls.collapsed {
				glyph, name = icons.Chevron(), controls.expandLabel
			}
			ui.Show(shown, func() { eyebrowButton(label, glyph, name, true, controls.onToggle) })
		}
	})
}

// eyebrowButton is one control of a section label. It keeps its place while
// hidden, so the label never shifts as the controls fade in. Its accessible
// name carries the section, so the two sections' controls stay distinct.
func eyebrowButton(section string, glyph *ui.SVG, name string, shown bool, onClick func()) {
	c := ui.Current()
	b := reveal.Control(ui.ButtonBase().Style(s.Width(eyebrowButtonSize), s.Height(eyebrowButtonSize), s.NoShrink(true), s.Padding(0), s.Radius(5)).Label(section+": "+name).Tooltip(name), shown)
	b.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
	b.OnClick(onClick)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(theme.SidebarIconQuiet(c.Theme().Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(glyph).Style(s.Width(12), s.Height(12), s.TextColor(theme.SidebarIconQuiet(c.Theme().Dark)))
	})
}

// divider is the line between two groups of rows. It is air, not a border: it
// stops short of the rows it separates and stays fainter than them, so the eye
// reads a group break rather than an edge. A row carries it because FillWidth
// takes the parent's whole width and would ignore a margin of its own.
func divider() {
	c := ui.Current()
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(8, dividerInset)).Children(func() {
		// TODO(mygo 1.0): .Background(theme.Divider(c.Theme().Dark).Alpha(dividerFade)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(theme.Divider(c.Theme().Dark).Alpha(dividerFade)))
	})
}

// sectionGap is the room the rule used to give: the list's sections are
// separated by space alone now, and the eyebrow above each one is what names
// it, so the gap is sized like a break rather than like a row.
func sectionGap() {
	ui.Box().Style(s.Height(sectionBreak), s.NoShrink(true))
}

// listBar paints the list's scroll bar as an absolute overlay on the panel's
// trailing edge. The rows keep their full width; the bar's 12 DIP track spends
// the rows' 8 DIP trailing padding and the panel's margin, and the thumb sits
// where no text or count does. The overlay is inside the panel, so all of it
// takes a press, and it paints after the rows because it is added after them.
func listBar(model ViewModel, body ui.Element) {
	c := ui.Current()
	state, ind := model.Scroll, model.ScrollIndicator
	if state == nil || ind == nil {
		return
	}
	drag := model.ScrollBar
	style := ui.ScrollbarStyle{}.Resolve(c.Theme())
	// The bar is an overlay the frame shows, hides and redraws on its own
	// schedule: a retained view runs once, so the indicator's window and the
	// thumb's offset cannot be read only at build. shown is the branch, and
	// the Watch below is what opens it when the wheel moves the list.
	shown := ui.NewSignal(false)
	var el ui.Element
	var close func()
	// barAt reads the scroll view's box as the last layout left it: the bar
	// spans that box, in the panel's trailing margin, and not the whole panel.
	// The old model-wide arithmetic put it under the title band.
	barAt := func() (ui.Scrollbar, ui.Rect) {
		vp := body.Bounds()
		return ui.Scrollbar{
			Box:  ui.Rect{W: style.TrackWidth, H: vp.H},
			View: vp.H, Content: vp.H + state.MaxY(), Offset: state.Y(), Style: style,
		}, vp
	}
	refresh := func() {
		now := c.Now()
		show := ind.Visible(now, state.X(), state.Y())
		if drag != nil && drag.Dragging {
			show = true
		}
		if show != shown.Peek() {
			shown.Set(show)
		}
		if show {
			// Every real move opens a fresh window: the old close must not
			// shut a newer window early, and the new one must not be lost.
			if close != nil {
				close()
				close = nil
			}
			close = c.After(max(ind.Remaining(now), time.Millisecond), func() {
				close = nil
				if drag != nil && drag.Dragging {
					return
				}
				if !ind.Visible(c.Now(), state.X(), state.Y()) {
					shown.Set(false)
				}
			})
		}
		el.Repaint()
	}
	ui.WatchFunc(
		func() [2]float32 { return [2]float32{state.X(), state.Y()} },
		func([2]float32, [2]float32) { refresh() },
		func(a, b [2]float32) bool { return a == b },
	)
	ui.Show(shown, func() {
		_, vp := barAt()
		if vp.H <= 0 {
			return
		}
		el = ui.Box().Style(
			s.Position(s.Absolute), s.Background(s.Transparent),
			s.Right(0), s.Top(vp.Y), s.Width(style.TrackWidth), s.Height(vp.H),
		)
		if drag != nil {
			el.OnPointer(func(ev ui.PointerEvent) {
				listBarInput(ev, state, ind, drag, barAt, refresh)
			})
			el.OnScroll(func(ev ui.ScrollEvent) bool {
				return listBarScroll(ev, state, ind)
			})
		}
		el.Draw(func(p *ui.Painter, r ui.Rect) {
			paint, _ := barAt()
			paint.Box = r
			p.Scrollbar(paint, ui.ScrollbarState{Dragging: drag != nil && drag.Dragging})
		})
	})
	if drag != nil && drag.Dragging {
		shown.Set(true)
	}
}

// listBarInput handles the overlay's pointer: pressing the thumb grabs it,
// pressing the track jumps there, and moving a held pointer drags the thumb.
// The event coordinates are local to the bar, whose box spans the track's
// width and the list's viewport.
func listBarInput(ev ui.PointerEvent, state *ui.ScrollState, ind *scrollbar.Indicator, drag *BarDrag, barAt func() (ui.Scrollbar, ui.Rect), refresh func()) {
	c := ui.Current()
	bar, _ := barAt()
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		start, length := bar.Thumb()
		if ev.Y >= start && ev.Y <= start+length {
			drag.Grab = ev.Y - start
		} else {
			state.ScrollTo(state.X(), bar.OffsetAt(ev.Y))
			drag.Grab = length / 2
		}
		drag.Dragging = true
		ind.Hold(c.Now())
		refresh()
	case ui.PointerMove:
		if !drag.Dragging {
			return
		}
		bar, _ = barAt()
		state.ScrollTo(state.X(), bar.OffsetAt(ev.Y-drag.Grab))
		ind.Hold(c.Now())
		refresh()
	case ui.PointerRelease, ui.PointerCancel:
		if !drag.Dragging {
			return
		}
		drag.Dragging = false
		ind.Hold(c.Now())
		refresh()
	}
}

// listBarScroll is the wheel over the bar: it moves the list by the event's
// vertical distance, clamped to its range.
func listBarScroll(ev ui.ScrollEvent, state *ui.ScrollState, ind *scrollbar.Indicator) bool {
	_, dy := ev.Distance()
	if dy == 0 {
		return false
	}
	state.ScrollTo(state.X(), min(max(state.Y()+dy, 0), state.MaxY()))
	ind.Hold(ui.Current().Now())
	return true
}

// hoverFill is the row hover the whole app shares (theme.RowHover): one
// weight, so a hovered row is the same wash in the tree and in every list.
func hoverFill(t *ui.Theme) s.Color {
	return theme.RowHover(t.SurfaceHover)
}

// rowWashInset is how far a row's fill stops before its trailing edge: the
// bar's track starts there. With the default 12 DIP track and the sidebar's
// 6 DIP trailing margin that is 6 DIP inside the row, leaving the thumb in
// space no text owns. A theme with a narrower track moves the wash outward.
func rowWashInset(t *ui.Theme) float32 {
	return max(ui.ScrollbarStyle{}.Resolve(t).TrackWidth-sidebarTrailingPad(), 0)
}

// paintRowWash paints a row's hover or selection fill up to the bar's inner
// edge. The fill is a paint inset, not a layout width: the row's box, padding,
// label and ellipsis stay at their full width whether the bar is up or not.
func paintRowWash(p *ui.Painter, box ui.Rect, fill s.Color, radius float32, t *ui.Theme) {
	p.Fill(ui.Rect{
		X: box.X, Y: box.Y,
		W: max(box.W-rowWashInset(t), 0), H: box.H,
	}, fill, radius)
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
