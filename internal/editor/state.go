package editor

import (
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	inlineblock "github.com/wheregrassdreams/tarn/editor/core/markdown/inline"
	paragraph "github.com/wheregrassdreams/tarn/editor/core/markdown/paragraph"
	editorprojection "github.com/wheregrassdreams/tarn/editor/core/markdown/render"
	"github.com/wheregrassdreams/tarn/editor/core/markdown/source"
	tablemodel "github.com/wheregrassdreams/tarn/editor/core/markdown/table"
	helix "github.com/wheregrassdreams/tarn/editor/core/text/helix"
	"github.com/wheregrassdreams/tarn/editor/core/text/input"
	layoutindex "github.com/wheregrassdreams/tarn/editor/core/text/layout"
	textnav "github.com/wheregrassdreams/tarn/editor/core/text/navigation"
	"github.com/wheregrassdreams/tarn/editor/ports"
	inlineui "github.com/wheregrassdreams/tarn/internal/editor/blocks/inline"
	media "github.com/wheregrassdreams/tarn/internal/editor/blocks/media"
	"github.com/wheregrassdreams/tarn/internal/editor/floattoolbar"
	editornavigation "github.com/wheregrassdreams/tarn/internal/editor/navigation"
	"github.com/wheregrassdreams/tarn/internal/editor/navigationrail"
	"github.com/wheregrassdreams/tarn/internal/editor/render"
	"github.com/wheregrassdreams/tarn/internal/editor/textlayout"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

// editorState is the part of Editor that holds the parsed document and the
// feature state derived from the session: leaves, folds, caches, selection
// presentation, table/rail/wiki/search ownership. Editor embeds it so the
// controller methods keep their direct field selectors while the type itself
// stays a controller over two explicit halves, state and view.
type editorState struct {
	// folded is presentation state keyed by a heading's source line start.
	// A source edit clears it so offsets can never fold an unrelated section.
	folded                 map[int]bool
	foldRevision           uint64
	foldCacheStamp         contentStamp
	foldSectionsCache      []foldSection
	inlineMath             inlineblock.MathSession
	diagrams               []diagramPainterCacheEntry
	diagramClock           uint64
	rail                   *navigationrail.Handle
	typedBreaks            paragraph.Breaks
	preserveInsertedBreaks bool

	leaves []*leaf
	// visibleLeaves is the layout-ordered subset of leaves that participate in
	// document geometry. Hidden folded leaves stay in leaves for source access,
	// but are excluded here so painting can binary-search the viewport.
	visibleLeaves []*leaf
	visibleIndex  viewStamp
	virtualIndex  layoutindex.VirtualIndex
	// p is what the parser reads, and what the editor derives from the
	// source for it: the document, the masked source it holds, the comments
	// that mask hides, where the front matter ends. Only p.set and p.edit
	// write it (see parsed.go); everything else reads it.
	p *source.Document
	// frontmatter is the note's canonical span. The parser's mask, the paint
	// filter, the body caret and every clamp derive from it; sync refreshes
	// it with the source, so there is no second scan in the editor.
	frontmatter ports.SourceSpan
	// largeDataImageCache keeps a source-backed synthetic inline projection for
	// one parsed block. The source module owns its revision lifetime.
	largeDataImageCache source.ImageInlineCache
	// arena holds the leaves of the parse before and the one being built:
	// a leaf the edit did not change keeps its view, so the leaves of the
	// parse before have to stay whole while the next is built.
	arena              [2]leafArena
	arenaCur           int
	documentProjection editorprojection.SourceProjector
	// leafSrc is the source the leaves were built from, which an edit has
	// usually moved on from by the time they are compared with the next.
	leafSrc string
	// leafComment is the comment the leaves were built for: a comment's own
	// leaves are dropped from the layout unless the caret is in it, and the
	// caret moving in or out rebuilds the leaves (never the parse).
	leafComment   source.Comment
	leafCommentOK bool
	// pending is the one source edit not yet given to the parser;
	// pendingMulti says a committed step changed more than one range, which
	// has to be replayed from the whole source.
	pending      *pendingEdit
	pendingMulti bool
	// parsed is the source revision the leaves reflect. It is invalid after
	// any mutation that the next sync has to rebuild.
	parsed contentStamp
	// parserRevision is the source revision currently held by p. It is advanced
	// from committed text-engine deltas, independently of layout's parsed rev.
	parserRevision uint64

	vimImageRows  media.VirtualImageRows
	vimImageEnter vimImageEnter
	vimImageExit  vimImageExit
	vimOneStop    vimOneStop
	vimBlockSlide vimBlockSlide
	// selectedObject marks the block a plain press on the gutter grip or a
	// click on a picture selected. It is presentation, not the caret: the
	// session selection carries the range the next edit acts on. nil means the
	// selection is ordinary text.
	selectedObject    *objectSelection
	block             *blockSelection
	blockAnchorOffset int
	blockInput        *blockInput
	graphemeCache     textnav.GraphemeBoundaryCache
	wordIndexCache    editornavigation.WordIndexCache
	// tableSelection owns table-cell presentation. anchor/caret retain the
	// document range, whose outside-table text and table structure are projected
	// independently.
	tableController    tablemodel.Controller
	tableNavigating    bool
	tableSelection     *tableSelection
	tableSelectionMode helix.Mode
	// tableDocumentRegion preserves the 2D cell focus when an extended
	// selection leaves its table; anchor/caret alone cannot encode a rectangle.
	tableDocumentRegion *tableSelection
	tableVirtualEdit    *tableVirtualEditState
	// tableHandles is each table handle's growth, keyed by its phase key. The
	// values are made when the pointer arrives, on the window's frame clock,
	// so the strip-to-plate travel is mygo's, not a clock of the editor's.
	tableHandles        map[string]*ui.Animated
	tableHandleSettleAt time.Time
	tableHandleDrag     *tableHandleDrag
	// tableToolbarClock and tableToolbarBar are the axis toolbar's host-side
	// state: the clock books its motion, and the bar is what a dismissed
	// toolbar fades out as, its selection already gone by then.
	tableToolbarClock floattoolbar.Clock
	tableToolbarBar   floattoolbar.Model
	// tableInsertMark is the boundary insert pair a strip's click left
	// standing, on one table's one boundary hover.
	tableInsertMark *tableInsertMark
	tableBridge     *tableContentBridge
	// phantom is the empty paragraph the caret is in, if it is in one.
	phantom *phantom
	// goalX is the x a run of Up and Down keeps the caret at.
	goalX   float32
	hasGoal bool
	// upstream draws the caret at the end of the line before when it sits
	// where a line wraps.
	upstream bool

	views           map[viewKey]*leafView
	dataImageAssets media.DataImageAssets
	typographyCache textlayout.Cache
	assetGen        atomic.Uint64
	// imageAlignments stores per-image presentation overrides by source offset.
	// Standalone images default to centered; false is an explicit left alignment.
	imageAlignments media.ImageAlignmentState

	// highlights are ranges of the source drawn as found, as a search's
	// matches; current is the one chosen.
	highlights []Range
	current    int
	// sourceRevealRanges is a sorted, merged index of the active search
	// highlights. Virtual layout asks whether many small syntax ranges overlap
	// a match, so keeping this index avoids rescanning every match per leaf.
	sourceRevealRanges []Range
	searchGeneration   uint64
	// Vim search highlights share the same painter but retain separate
	// ownership, so cancelling a Vim search cannot erase Cmd+F results.
	vimHighlights       []Range
	vimCurrent          int
	vimHighlightsActive bool

	// phantomStays keeps the phantom an edit made through its commit.
	phantomStays bool
	// layoutPlan is the cached exact-or-virtual decision of virtualLayout.
	layoutPlan layoutPlan
	// unitList is the leaves and table cells the caret moves through,
	// built again when the source changes (see units).
	unitList       []*leaf
	unitStamp      contentStamp
	unitIndexCache struct {
		rev, folds uint64
		off        int
		first      *leaf
		length     int
		index      int
		valid      bool
	}
	// tableEdgeIndex is rebuilt with the parse and lets caret geometry query
	// table boundary stops without scanning every table on each frame.
	tableEdgeIndex []tableEdgePosition
	tableEdgeStamp contentStamp

	// The navigation rail's heading list, plus the next content block for
	// each preview. Pointer, animation and paint state live in nativeui.
	railLeaves     []*leaf
	railNext       []*leaf
	railStamp      contentStamp
	railItems      []navigationrail.Item
	railItemsStamp contentStamp
	// railTitles is the list panel's headings, projected only while the panel
	// is on screen and kept until the revision changes.
	railTitles      []string
	railTitlesStamp contentStamp
	// railFlash is the heading the last jump landed on: a wash that fades,
	// so the page answers the rail's jump without the rail staying marked.
	railFlash railFlash
	// railPin is the heading an explicit jump is travelling to. While the page
	// is still moving, the caret can sit off screen and the scroll position can
	// still belong to the old section, so asking those would make the rail
	// answer with a heading in between. The pin holds the destination until the
	// jump lands.
	railPin    int
	railPinned bool
	// railJumpIdx/Frame debounce a heading jumped to twice by one press: the
	// rail's own handler and the panel row can both see the same click.
	railJumpIdx   int
	railJumpFrame uint64
	wikiPopup     inlineui.Popup
	// wikiRevision is the document revision the popup's rows and token range
	// were built from. A system edit (the managed frontmatter a save writes)
	// bumps it while the popup keeps its old offsets; the accept compares it
	// to the live revision before trusting the range it was handed.
	wikiStamp      contentStamp
	wikiHover      string
	wikiHoverRange Range
	wikiHoverX     float32
	wikiHoverY     float32
	wikiEmbeds     map[string]*wikiEmbedCache
	wikiEmbedStack []string
	// sourceAt is the block the source control was last used on, while it
	// shows its Markdown source instead of the block it draws, and sourceOK
	// says it does. The caret leaving the block stops it.
	sourceAt int
	sourceOK bool
	// A table's source view is a raw leaf; sourceTable remembers that it came
	// from a table so it can wear the slot, and sourceTableHeight keeps the
	// rendered table's height so revealing the source does not move what
	// follows.
	sourceTable       bool
	sourceTableAt     int
	sourceTableHeight float32
	railText          string
	railDesc          string
	railTextRev       uint64
	railTextIdx       int

	// heights remembers what blocks measured, so a block laid out once is
	// never estimated again.
	heights heightCache
}

// editorView is the part of Editor that belongs to the frame: layout geometry,
// scroll and caret presentation, pointer interaction, chrome handles and
// render caches. It carries no authoritative document state; everything here
// can be rebuilt from the session and editorState.
type editorView struct {
	viewport      media.Viewport
	lk            look
	frame         uint64
	frameClock    time.Time
	renderScratch editorRenderScratch
	// containerPainted is the block whose own surface and edge are painted
	// outside the scroller's clip for the draw in progress.
	containerPainted *leaf
	renderer         render.Renderer
	imageHits        []imageHit
	imageDrag        *imageResizeDrag

	// The element's size and where the column of text is in it.
	elemW, viewH float32
	colX, colW   float32
	// paintScrollY is how far the content is scrolled in the paint pass
	// running now. ScrollState is written after present, so during a pass
	// that only scrolled a child scroll.Y() is one frame behind the pixels:
	// the draw translation is the live offset. The layout reads it through
	// contentScroll while inPaint, which keeps the shaped band on the frame
	// the reader sees rather than the one before it.
	paintScrollY float32
	inPaint      bool
	contentH     *ui.Signal[float32]
	// repaintTick is the clock timers bump when what the page draws changes
	// (a scrollbar leaving, an asset's next frame). View keeps one effect
	// that reads it and repaints the surface: a timer changes state, it does
	// not ask for a frame itself.
	repaintTick *ui.Signal[uint64]
	// caretOverlayTick is bumped when the caret's own retained overlay must
	// paint again, as a caret move does without a rebuild. The smooth
	// cursor's overlay element keeps an effect that follows it.
	caretOverlayTick *ui.Signal[uint64]
	padTop           float32
	padBottom        float32
	docH             float32
	// anchor keeps the block the view shows under the same pixel while the
	// document above it is measured.
	anchor scrollAnchor
	// headerHandle is the optional document header's box. Its committed
	// height is the page's header reservation: a row that draws nothing
	// reserves nothing.
	headerHandle ui.Element
	headerLaid   bool
	// viewTop and viewBottom bound the shaped band in content coordinates:
	// a large document shapes only leaves near them (see layoutDoc). They
	// remain fixed while the viewport scrolls inside this band.
	viewTop, viewBottom float32
	// estW, estSize and estLH are the width and text size the heights of
	// the leaves that are not shaped were last estimated at. A layout at
	// another width or size measures them again: their text wraps
	// differently, and what is below them would sit where the old look put
	// it.
	estW, estSize, estLH float32

	scroll          *ui.ScrollState
	scrollIndicator scrollbar.Indicator
	scrollbarThumb  scrollbarThumbState
	scrollbarShown  bool
	scrollHandle    ui.Element
	handle          ui.Element
	// caretOverlay is the smooth cursor's retained drawing, when it is shown:
	// a viewport-sized element whose Draw paints only the caret, so a caret
	// move repaints it alone instead of the whole document surface.
	caretOverlay ui.Element
	// focusQuiet asks View for the focus without the reveal ui gives a
	// Focus since v0.10.0, which would scroll the page back to the caret.
	focusQuiet bool
	focused    bool
	// caretStillSince is when the caret came to rest, the one clock its blink
	// measures from. It moves whenever the caret's offset, painted box or
	// scroll changes, while a caret animation travels, and when an input places
	// the caret again. A caret at rest for less than a blink period is solid.
	caretStillSince time.Time
	// caretPainted says the caret was drawn in the last frame, and where, so
	// the next frame can tell whether it moved.
	caretPainted       bool
	caretPaintedOffset int
	caretPaintedRect   ui.Rect
	caretPaintedScroll ui.Point
	// wantReveal scrolls the caret into view at the next frame.
	wantReveal bool
	// revealFirstLine, armed by an upward keyboard move that reaches the
	// first line, eases the view back to the document's top at the next
	// frame: the caret cannot stand in the top inset above that line.
	revealFirstLine bool
	// centerReveal, armed by a click on an image, centres centerBox -- the
	// image's box as it was clicked -- in the viewport at the next frame.
	centerReveal bool
	centerBox    ui.Rect
	// scrollTo, when set, scrolls an offset to the top of the view at the
	// next frame; scrollCenter centers it there instead, as the rail does.
	scrollTo        int
	hasScrollTo     bool
	scrollCenter    bool
	scrollPlacement input.CaretLinePlacement
	pageJump        bool
	pageJumpFrame   uint64
	pageJumpAlign   layoutindex.PageJumpAlignment

	// The pointer: a drag selecting by characters, words or blocks, from
	// the range it started on; the syntax shown is frozen meanwhile, so
	// that the text does not move under it.
	pointerDrag dragState
	frozen      bool
	frozenAt    int
	pointerX    float32
	pointerY    float32
	// pointerInside says the pointer was last seen over the document surface.
	// A retained view runs once, so this outlives the build that saw the move:
	// the gutter's grip and the block drag read the pointer from it instead of
	// a build-local copy that the next frame resets.
	pointerInside        bool
	contextImagePath     string
	contextImageAt       int
	contextDiagramSource string
	hoverLink            Range
	// linkGlow is the live hover lift of each link, 0 at rest and 1 at the
	// hover ink. The caret inside a link is a target too, so entering a link
	// by keyboard lifts it the same way. linkGlowClock is the frame time of
	// the last step.
	linkGlow      map[Range]float32
	linkGlowClock time.Time
	// diagDrag is a diagram's scroll bar being dragged, if one is; diagPan
	// is the pointer dragging a rendered diagram itself sideways.
	diagDrag       *diagDrag
	diagPan        *diagPan
	horizontalDrag *blockHorizontalDrag
	// elemRect is the element's box in the window, as the last frame drew it.
	elemRect ui.Rect
	// linkPreview is the link drop preview of the frame being rendered: where
	// a dragged item would write, and how far its preview has opened. It is
	// cleared whenever no legal place is under the pointer, so a preview
	// cannot outlive the drag that showed it.
	linkPreview linkDropPreview
	// blockDrag is the block move in flight, if one is: the gutter grip that
	// starts it and the bar that shows where it lands read it every frame
	// (see block_drag.go).
	blockDrag blockDragState
	// cursor is the pointer's shape where it rests.
	cursor style.CursorShape

	laidKey    laid
	leavesLaid bool
	// measureOnly tells a layout pass that the window has not resolved its
	// width yet: the pass estimates geometry but shapes nothing, and the draw
	// callback lays the document out exactly at the width it actually paints.
	measureOnly bool
	// previewFrame marks the pass that builds a read-only frame for the tab
	// preview (DrawPreview): the page's blocks, never the caret, the selection,
	// search/vim marks, fold affordances, grips or scrollbars.
	previewFrame bool
	// hoverBlock is the start of the block the pointer is on, or -1: a
	// block shows its source control there (see showsSourceControl).
	hoverBlock int
	// foldHover is the source offset of the heading under the pointer, or -1.
	// Its control is shown only while this heading owns the pointer.
	foldHover int
}
