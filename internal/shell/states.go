package shell

import (
	"github.com/egoist/mygo/ui"
	library "github.com/wheregrassdreams/tarn/internal/application/library"
	"github.com/wheregrassdreams/tarn/internal/shell/features/sidebar"
	"github.com/wheregrassdreams/tarn/internal/shell/features/tabstrip"
	tabsui "github.com/wheregrassdreams/tarn/internal/shell/features/tabstriplegacy"
	"github.com/wheregrassdreams/tarn/internal/shell/features/vaulthome"
	shellui "github.com/wheregrassdreams/tarn/internal/shell/workbench"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dragdrop"
	edgefade "github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

// panelState is the context panel and page-layout state: which surface the
// sidebar shows, how wide it slides, and the pane and page the last frame
// laid out. Grouping it keeps the App's panel bookkeeping in one place.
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

	// context panel
	panel      shellui.Surface
	panelOpen  bool
	panelWidth float32
	// panelW is the animated width the last frame drew, 0 when collapsed.
	// The canvas reads it instead of panelOpen so it moves with the slide
	// instead of jumping at the ends.
	panelW float32
	// paneRect is the content pane the last first-window frame laid its canvas
	// out in. The shell measures it; nothing derives a canvas from the window.
	paneRect ui.Rect
	// drawnPage is the page surface the canvas actually drew in the last
	// frame: the value the shell handed down, not a second decision. Layout
	// tests read it to prove the chrome and the content saw one value.
	drawnPage shellui.PageSurface
	// overlayPane is the same pane as the overlay pass saw it. A floating
	// preview anchored to a note that has just been replaced by the overview
	// is placed against it, not against the editor's old insets.
	overlayPane ui.Rect
	// editorEdgePage/Scroll are the editor page rect the last draw reported:
	// the shell draws its top edge and header in that same page box.
	editorEdgePage   ui.Rect
	editorEdgeScroll float32
	editorEdgeValid  bool
	// panelFitted records that the sidebar took its opening width from the
	// window's first frame; a later resize leaves the user's width alone.
	panelFitted bool
	// treeRevealedFor is the vault-relative note the sidebar tree last opened
	// its folders for.
	treeRevealedFor string
	// panelPrevTarget 是上一帧的宽度目标，用来识别「开着切换模块」。
	panelPrevTarget float32
	// panelDrag 累计一次边缘拖动，拖动期间面板宽度逐帧跟手；
	// panelNarrow 记录这次拖动已经越过了收起的阈值。
	// After edge-triggered opening, resize waits for the held pointer to
	// catch the final handle position rather than following its initial delta.
	panelDrag   float32
	panelNarrow bool
}

// tabsState owns the strip's interaction state: its scroll, the reorder in
// flight, the pill's press and hover, the join a frame chose, and the preview
// card with the page snapshots it draws.
type tabsState struct {
	scroll *ui.ScrollState
	// drag is the strip's reorder in flight: the tab out of the flow and
	// the gap where it would land.
	drag  tabsui.DragState
	clean *tabstrip.State
	// press is the pill's squeeze while it is held, pressed what the
	// strip reported this frame, and hover the pill the pointer rests on;
	// preview owns the card's dwell, slide and leave grace.
	press   tabsui.Press
	pressed tabsui.Pressed
	hold    tabPressState
	hover   tabsui.Hover
	// join is the chosen pill this frame, which the editor's own surface
	// reads to grow the joined tab's tongue under it.
	join    tabsui.Join
	preview tabPreviewState
	// snapshots keeps the page canvases of the tab under the pointer
	// and the few it just left, so returning to one is one image draw. It is
	// bounded; a snapshot is only ever taken on a miss, inside the card's
	// paint.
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
	dragItem dragdrop.VaultItem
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
