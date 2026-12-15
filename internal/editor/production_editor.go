package editor

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	uieditor "github.com/egoist/mygo/ui/editor"
	"github.com/wheregrassdreams/muse-editor/markdown/diagrams"
	inlineblock "github.com/wheregrassdreams/muse-editor/markdown/inline"
	paragraph "github.com/wheregrassdreams/muse-editor/markdown/paragraph"
	editorprojection "github.com/wheregrassdreams/muse-editor/markdown/render"
	"github.com/wheregrassdreams/muse-editor/markdown/source"
	"github.com/wheregrassdreams/muse-editor/markdown/syntax"
	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
	helix "github.com/wheregrassdreams/muse-editor/text/helix"
	"github.com/wheregrassdreams/muse-editor/text/input"
	layoutindex "github.com/wheregrassdreams/muse-editor/text/layout"
	textnav "github.com/wheregrassdreams/muse-editor/text/navigation"
	editormodel "github.com/wheregrassdreams/muse-editor/text/session"
	"github.com/wheregrassdreams/tarn/editor/ports"
	"github.com/wheregrassdreams/tarn/internal/editor/blockcaps"
	inlineui "github.com/wheregrassdreams/tarn/internal/editor/blocks/inline"
	media "github.com/wheregrassdreams/tarn/internal/editor/blocks/media"
	tableui "github.com/wheregrassdreams/tarn/internal/editor/blocks/table"
	"github.com/wheregrassdreams/tarn/internal/editor/feedback"
	"github.com/wheregrassdreams/tarn/internal/editor/floattoolbar"
	"github.com/wheregrassdreams/tarn/internal/editor/ime"
	editornavigation "github.com/wheregrassdreams/tarn/internal/editor/navigation"
	"github.com/wheregrassdreams/tarn/internal/editor/navigationrail"
	"github.com/wheregrassdreams/tarn/internal/editor/provider"
	"github.com/wheregrassdreams/tarn/internal/editor/render"
	"github.com/wheregrassdreams/tarn/internal/editor/textlayout"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	"github.com/wheregrassdreams/tarn/internal/ui/zlayers"
	"github.com/wheregrassdreams/tarn/markdown/images"
	texmath "github.com/wheregrassdreams/tarn/markdown/render/math"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// CodeLanguageFor adapts a document path to MyGo's syntax-highlighting
// language identifier. Markdown and extensionless note names use the rich
// Markdown surface and therefore return an empty language.
func CodeLanguageFor(path string) string {
	if path == "" {
		return ""
	}
	base := filepath.Base(path)
	ext := strings.ToLower(filepath.Ext(base))
	switch ext {
	case ".md", ".markdown", ".mdx":
		return ""
	}
	if language := uieditor.LanguageFor(base); language != nil {
		if strings.EqualFold(language.Name, "markdown") {
			return ""
		}
		return language.Name
	}
	if ext == "" {
		return ""
	}
	return "text"
}

var nextEditorScopeID atomic.Uint64

// Options configure an editor. The app sets them before building the
// editor and changes them as its settings change.
// The page's own type: 15 DIP on a 1.5 line, the shipped default the Settings
// panel shows and persists. The column is set for reading a sentence at a
// time, and at this size the paragraph holds about a hand's span of words
// before it wraps.
const (
	defaultBodySize   float32 = 15
	defaultLineHeight float32 = 1.5
)

type Options struct {
	// FontSize is the body text's size in DIPs (15 when 0), LineHeight its
	// line height as a multiple of it (1.5 when 0).
	FontSize   float32
	LineHeight float32
	// DisableSmartTypography opts out of bounded Knuth-Plass paragraph layout.
	// The zero value enables it for prose; code, headings and tables stay native.
	DisableSmartTypography bool
	// SoftBreaksAsSpaces projects ordinary Markdown newlines as spaces.
	// Explicit hard breaks and blank-line paragraph boundaries remain visible.
	SoftBreaksAsSpaces bool
	// PreserveTypedLineBreaks retains user-created source line boundaries in
	// this editing session. Focus/caret changes never toggle paragraph wrapping.
	PreserveTypedLineBreaks bool
	// VimBlockWalk is how Vim crosses a block that holds no text: by the
	// block's virtual lines, or as one stop whose exit is covered by a slide.
	VimBlockWalk VimBlockWalk
	// HeadingMarkerReveal reveals a heading's Markdown prefix when the caret
	// moves left from the first heading character into its source prefix.
	HeadingMarkerReveal bool
	// CursorFade softens the caret's blink transitions. SmoothCursor animates
	// visual caret movement in Vim and Helix normal mode.
	CursorFade   bool
	SmoothCursor bool
	// HideMouseCursor hides the native pointer while the editor is receiving
	// keyboard input; the app restores it after the idle interval.
	HideMouseCursor bool
	// SmoothPageJumps animates long, explicit in-document navigation jumps.
	// Ordinary caret movement and small scroll adjustments remain immediate.
	SmoothPageJumps bool
	// SearchMatchPulse briefly emphasizes a newly selected current match.
	SearchMatchPulse bool
	// VimYankFlash briefly marks ranges yanked through Vim commands.
	VimYankFlash bool
	// Font and MonoFont are the families of text and of code: the
	// theme's font and the system's monospaced one when empty.
	Font, MonoFont string
	// HeadingFont overrides the heading scale's family; empty keeps the
	// body's. BodyWeight and MonoWeight override the body's and code's text
	// weight; zero keeps the shared typography defaults. The app fills them
	// from the saved font choices, so a change reaches leaves that are
	// already laid out.
	HeadingFont            string
	BodyWeight, MonoWeight int
	// HeadingWeightH12 and HeadingWeightH36 override the heading scale's two
	// weights. Zero keeps the shared typography defaults; a saved heading
	// choice sets them so a weight change reaches leaves that are already
	// laid out.
	HeadingWeightH12, HeadingWeightH36 int
	// MaxWidth caps the column of text (820 when 0); PadX is the least room
	// beside it.
	MaxWidth float32
	PadX     float32
	// TopInset reserves space for an overlaid header, in DIPs.
	TopInset float32
	// HideFrontmatter omits the YAML frontmatter leaf from the layout while
	// keeping it in the source, parser offsets, and undo history. SourceFilter
	// finds the span; a nil filter uses the core's built-in delimiter scan.
	HideFrontmatter bool
	// SourceFilter finds and masks the note's frontmatter span.
	SourceFilter ports.SourceFilter
	// FileKindResolver classifies paths for image, Markdown and code
	// presentation. A nil resolver uses the core's built-in classification.
	FileKindResolver ports.FileKindResolver
	// SuggestionRanker filters and orders wiki-link suggestion candidates. A nil
	// ranker keeps matching candidates in their original order.
	SuggestionRanker ports.SuggestionRanker
	// Wikilinks writes a dropped item as the vault's own link, [[target]],
	// rather than as a Markdown [title](path). It is the editor's half of the
	// global preference Obsidian calls "Use [[Wikilinks]]".
	Wikilinks bool
	// Header is an optional document header that scrolls with the body.
	// HeaderHeight is its height until it has drawn once: after that the
	// page uses the height the header actually takes, which may be zero.
	Header       func()
	HeaderHeight float32
	// MainRadius is the page card's corner radius: the editor clips every
	// block-owned layer to the page viewport, rounded by it, so no handle or
	// toolbar can paint above the page's top edge. Zero clips square.
	MainRadius float32
	// Theme overrides the editor's colors, heading scale, card radius and code
	// tokens. Its zero value keeps the window theme defaults.
	Theme provider.Theme
	// Text overrides the editor's user-visible labels. Its zero value keeps
	// the global i18n strings.
	Text provider.Text
	// Edge, unless nil, paints the page's scroll edge: the app passes it, so
	// the edge treatment lives outside the editor and can change without the
	// editor knowing which effect it is. It is handed the page's box as the
	// last frame measured it and the page's scrolling, and paints in the
	// window's overlay layer at the page-edge rung of zlayers, so it stays
	// above every block's chrome.
	Edge func(page ui.Rect, scrollY float32)
	// BaseDir resolves the relative paths of images.
	BaseDir   string
	AssetRoot string
	// ImageCacheStore is an application supplied store for remote image bytes.
	ImageCacheStore images.CacheStore
	// ImageLocalFiles is the filesystem capability used by local image sources.
	ImageLocalFiles images.LocalFiles
	// ResolveImage uses the application's shared vault path catalog when set.
	ResolveImage func(src, base, root string) string
	// Placeholder shows in an empty document.
	Placeholder string
	// Label names the editor to assistive technology.
	Label string
	// Invalidate asks the window for a frame, from any goroutine, as an
	// image loaded in the background does.
	Invalidate func()
	// OnChange is called after every change of the source, the user's and
	// the app's.
	OnChange func()
	// OnClose runs once when Dispose releases the editor surface UI resources.
	OnClose func()
	// OnCopied reports what a successful copy put on the clipboard, for the
	// app's "已复制图片" toast. The label is already localized.
	OnCopied func(label string)
	// OnLink opens a link the user Cmd-clicked (Ctrl-clicked).
	OnLink func(url string)
	// LinkNavigates is the ordinary-click policy: a press on a link opens it
	// only when this reports true. A nil callback keeps the old behavior and
	// navigates. Returning false lets the press place the caret and start a
	// text selection instead, which a link that resolves to the note being
	// edited needs: following it would only move the caret inside that note.
	LinkNavigates func(url string) bool
	// WikiLinkSuggestions returns vault-relative targets for the partial
	// text after [[. The editor owns filtering presentation and selection.
	WikiLinkSuggestions func(query string) []string
	// WikiLinkProvider supplies wiki-link completion details and link text
	// policy. A nil provider falls back to WikiLinkSuggestions and the core's
	// built-in link-text rule.
	WikiLinkProvider ports.WikiLinkProvider
	// WikiLinkSuggestionThumbnail supplies a ready picture for an image
	// candidate at the picker's indicator edge. A nil result keeps the type
	// glyph, so a loading or undecodable picture never empties the tile.
	WikiLinkSuggestionThumbnail func(target string, size float32) *ui.Bitmap
	// WikiLinkCreateNote makes the note an empty picker's create row names.
	// It returns the vault-relative link target to insert, which may differ
	// from the query when the file name had to take a collision suffix. A nil
	// callback leaves the create row inert; an error leaves the source
	// untouched and is the host's to report.
	WikiLinkCreateNote func(target string) (linkTarget string, err error)
	// OnWikiLinkHover reports a wiki target and the link's source range. The
	// range, not a screen rect, is what a host anchors its preview to: a
	// preview resolved from this range follows the page when it scrolls. An
	// empty target ends the hover. Embedded links are excluded.
	OnWikiLinkHover func(target string, from, to int)
	// ResolveWikiEmbed loads a target note using the source document's path as
	// its resolution context. The returned path must identify that note.
	ResolveWikiEmbed func(currentPath, target string) (path, source string, ok bool)
	// CurrentPath is the absolute path of this editor's Markdown source.
	CurrentPath string
	// ResolveWikiLink reports the current index status of a wiki link target.
	// A nil callback or an unavailable index means LinkTargetUnknown.
	ResolveWikiLink func(currentPath, target string) ports.LinkTargetState
	// LinkResolver resolves wiki targets and embedded note content. When set it
	// takes precedence over ResolveWikiLink and ResolveWikiEmbed.
	LinkResolver ports.LinkResolver
	// LinkRevision changes when the target index changes; it refreshes cached link styles.
	LinkRevision uint64
	// LinkContext identifies the current document/workspace context for relative wiki resolution.
	LinkContext string
	// OutlineInSidebar reports whether the outline is the sidebar's surface
	// now, so the heading rail's panel offers to show it only while it is not.
	OutlineInSidebar func() bool
	// OpenOutlineInSidebar shows the outline in the sidebar, from the rail's
	// panel. The rail owns the row; the app owns what it does.
	OpenOutlineInSidebar func()
	// OnImagePreview opens an image preview for its resolved local path or URL.
	OnImagePreview func(pathOrURL string)
	// OnDiagramPreview opens the selected Mermaid block in an app-owned
	// surface. Result is a detached backend-neutral diagram snapshot.
	OnDiagramPreview func(source string, result diagrams.Result)
	// OnTablePreview opens a whole table in an app-owned full-window preview.
	// The snapshot is detached from the editor: it holds the cells, their
	// alignments and the header row count, never a parser leaf or the caret.
	OnTablePreview func(snapshot TableSnapshot)
	// Code makes the document code rather than Markdown, as a .json or a
	// .go file is: its lines show as they are, highlighted as the language
	// of that name, or plain when the name is "text".
	Code string
	// SaveImage stores an image pasted into the document and returns the
	// path a Markdown image links it by; nil keeps pasted images out.
	SaveImage func(data []byte, ext string) (string, error)
	// OnDropFiles takes the files dropped on the editor that are not
	// images, as a document to open.
	OnDropFiles func(paths []string)
	// OnVaultItemDragOver reports that an in-process tree item is over the editor.
	OnVaultItemDragOver func()
	// ReadClipboard and WriteClipboard replace the system's clipboard, as
	// tests do.
	ReadClipboard  func() transfer.Data
	WriteClipboard func(transfer.Data)
	// Capabilities is the block lookup the surface registers for the chrome
	// that asks by source range: the context menu derives a block's items from
	// it instead of reaching into the leaves. Nil means no block items, which
	// leaves the editor's default menu untouched.
	Capabilities blockcaps.Provider
}

// MathRenderer is an optional host painter for a math raster. It allows an
// embedding surface to share its own math visual cache with the editor.
type MathRenderer func(p *ui.Painter, rect ui.Rect, raster *texmath.Raster, dark bool, font string)

// Editor is the state of a Markdown editor, kept by the app across frames:
// the source and its parse, the selection, the history of undo and what
// the editor laid out. View builds it.
// contentStamp ties a derived projection to the Session revision it was
// built from. The zero value is invalid; there is no sentinel revision.
type contentStamp struct {
	revision uint64
	valid    bool
}

func (s contentStamp) is(revision uint64) bool { return s.valid && s.revision == revision }
func (s *contentStamp) set(revision uint64)    { s.revision, s.valid = revision, true }
func (s *contentStamp) clear()                 { s.revision, s.valid = 0, false }

// viewStamp keys a derived view (layout index, visible leaves) to both the
// content revision and the fold generation it was built from.
type viewStamp struct {
	content uint64
	folds   uint64
	valid   bool
}

func (s viewStamp) matches(content, folds uint64) bool {
	return s.valid && s.content == content && s.folds == folds
}
func (s *viewStamp) set(content, folds uint64) { s.content, s.folds, s.valid = content, folds, true }
func (s *viewStamp) clear()                    { s.content, s.folds, s.valid = 0, 0, false }

// dragState is the one pointer gesture the editor is running: text drag with
// its unit and origin, or a table cell-rectangle capture.
type dragState struct {
	active bool
	unit   int
	from   [2]int
	table  *tableCellDragState
}

// objectSelection is the block picked as a whole, keyed by its source line.
// The selection's range stays in Session; this value only records provenance.
type objectSelection struct{ lineStart int }

// Editor keeps its element handles with Element.Ref: an Element lasts as
// long as the element it names. Its scroll position is a *ui.ScrollState,
// bound with TrackScroll and read through X, Y, MaxX and MaxY; a scroll is
// state.ScrollTo(x, y), where math.MaxFloat32 is the end.
type Editor struct {
	// Session is the single owner of source, revision, selection and undo state.
	// Presentation caches below derive from its source revision.
	*editormodel.Session
	// uiScopeID gives keyed child controls a stable scalar namespace without
	// retaining the Editor through toolkit-owned keys.
	uiScopeID uint64
	// paintMu keeps a frame's leaves and parser snapshot together. MyGo calls
	// Draw after the app's View callback returns, so an app edit can otherwise
	// replace the parser while paint is still walking the previous leaves.
	paintMu         paintMutex
	changePending   atomic.Bool
	changeMu        sync.Mutex
	pendingChanges  []editormodel.Change
	editBatch       *editormodel.EditBatch
	modal           modalState
	vimState        *helix.Controller
	keymapName      string
	vimModeOverride helix.Mode
	// folded is presentation state keyed by a heading's source line start.
	// A source edit clears it so offsets can never fold an unrelated section.
	folded                 map[int]bool
	foldRevision           uint64
	foldCacheStamp         contentStamp
	foldSectionsCache      []foldSection
	opts                   Options
	mathRenderer           MathRenderer
	viewport               media.Viewport
	inlineMath             inlineblock.MathSession
	closed                 bool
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

	smoothCursorNavigation bool
	feedbackState          feedback.Handle
	vimImageRows           media.VirtualImageRows
	vimImageEnter          vimImageEnter
	vimImageExit           vimImageExit
	vimOneStop             vimOneStop
	vimBlockSlide          vimBlockSlide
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

	lk              look
	views           map[viewKey]*leafView
	dataImageAssets media.DataImageAssets
	typographyCache textlayout.Cache
	frame           uint64
	frameClock      time.Time
	renderScratch   editorRenderScratch
	// containerPainted is the block whose own surface and edge are painted
	// outside the scroller's clip for the draw in progress.
	containerPainted *leaf
	renderer         render.Renderer
	assetGen         atomic.Uint64
	imageHits        []imageHit
	imageDrag        *imageResizeDrag
	// imageAlignments stores per-image presentation overrides by source offset.
	// Standalone images default to centered; false is an explicit left alignment.
	imageAlignments media.ImageAlignmentState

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
	// heights remembers what blocks measured, so a block laid out once is
	// never estimated again.
	heights heightCache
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
	services       ui.Clipboard
	lastChange     time.Time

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

	// phantomStays keeps the phantom an edit made through its commit.
	phantomStays bool
	imeClient    *ime.Client
	laidKey      laid
	leavesLaid   bool
	// measureOnly tells a layout pass that the window has not resolved its
	// width yet: the pass estimates geometry but shapes nothing, and the draw
	// callback lays the document out exactly at the width it actually paints.
	measureOnly bool
	// previewFrame marks the pass that builds a read-only frame for the tab
	// preview (DrawPreview): the page's blocks, never the caret, the selection,
	// search/vim marks, fold affordances, grips or scrollbars.
	previewFrame bool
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
	// hoverBlock is the start of the block the pointer is on, or -1: a
	// block shows its source control there (see showsSourceControl).
	hoverBlock int
	// foldHover is the source offset of the heading under the pointer, or -1.
	// Its control is shown only while this heading owns the pointer.
	foldHover int
	wikiPopup inlineui.Popup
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
}

// wordsForDisplay keeps a small feature-owned cache of immutable navigation
// indexes. The index semantics themselves live in the navigation subsystem.
func (e *Editor) wordsForDisplay(text string) *editornavigation.WordIndex {
	return e.wordIndexCache.Get(text)
}

// tableByLineStart resolves a parsed table leaf by its source line. Table
// behavior lives in the table subsystem; this lookup is an editor-host detail.
func (e *Editor) tableByLineStart(lineStart int) *leaf {
	for _, candidate := range e.leaves {
		if candidate.kind == kTable && candidate.tab != nil && candidate.lineStart == lineStart {
			return candidate
		}
	}
	return nil
}

// SetMathRenderer installs the presentation adapter used to paint math
// rasters. Pass nil when the host releases the editor.
func (e *Editor) SetMathRenderer(renderer MathRenderer) {
	if e == nil {
		return
	}
	e.paintMu.Lock()
	e.mathRenderer = renderer
	e.paintMu.Unlock()
}

// Range is a range of the source, in bytes.
type Range struct{ Start, End int }

// pendingEdit is a change of the source not yet given to the parser: the
// bytes from to were replaced by text.
type pendingEdit struct {
	from, to int
	text     string
}

// diagDrag is the dragging of a diagram's scroll bar: the leaf it belongs
// to, the pointer's x as the drag began, and the scroll offset then.
type diagDrag struct {
	leaf  *leaf
	start float32
	from  float32
}

// diagPan is the dragging of a rendered diagram itself: the leaf, the
// pointer's x as the drag began, and the scroll offset then.
type diagPan struct {
	leaf  *leaf
	start float32
	from  float32
}

// phantom is an empty paragraph the caret is in: Markdown has no empty
// paragraphs, so it is not in the source until text is typed in it, which
// goes in at at with pre before it and post after it.
type phantom struct {
	at        int
	pre, post string
	conts     []cont
	// before places it above the leaf starting at at, rather than below
	// the one ending there.
	before bool
}

// New returns an editor of src with a new session.
func New(src string, opts Options) *Editor {
	e := NewFromSession(editormodel.NewSession(src), opts)
	// Preserve the historical constructor behavior: a newly opened document
	// starts at its first editable stop (for example, after a list marker),
	// while NewFromSession keeps the caller's explicit restored selection.
	e.setSessionHead(e.firstStop())
	e.setSessionAnchor(e.Caret())
	return e
}

// NewFromSession attaches the production renderer/input adapter to the
// caller's authoritative session. It does not create a second source,
// selection, or history owner.
func NewFromSession(session *editormodel.Session, opts Options) *Editor {
	if session == nil {
		session = editormodel.NewSession("")
	}
	e := &Editor{Session: session, opts: opts, uiScopeID: nextEditorScopeID.Add(1), views: map[viewKey]*leafView{}, current: -1, cursor: style.CursorText, keymapName: "default",
		hoverBlock: -1, foldHover: -1, rail: navigationrail.NewHandle(), scroll: ui.NewScrollState(), contentH: ui.NewSignal(float32(0)), repaintTick: ui.NewSignal(uint64(0)), caretOverlayTick: ui.NewSignal(uint64(0))}
	e.paintMu.owner = e
	e.imeClient = ime.NewClient(e, e)
	e.p = source.New(exts, source.ParserText)
	e.bindSessionAdapters()
	e.Session.BindHistoryParticipant(e)
	// The window's theme comes with the first frame; until then, the light
	// one, so that a document opened before it lays out.
	e.setLook(ui.LightTheme())
	e.resetParserForSource(session.Source())
	e.sync()
	if session.Source() == "" {
		e.phantom = &phantom{at: 0}
		e.sync()
	}
	return e
}

// SetOptions changes the editor's options.
func (e *Editor) SetOptions(opts Options) {
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	if !opts.SmoothCursor {
		e.feedbackState.CancelCursor()
	}
	if !opts.SearchMatchPulse {
		e.feedbackState.CancelSearchPulse()
	}
	if !opts.VimYankFlash {
		e.feedbackState.CancelYankFlash()
	}
	if opts.DisableSmartTypography && !e.opts.DisableSmartTypography {
		e.typographyCache.Clear()
	}
	codeChanged := opts.Code != e.opts.Code
	frontmatterChanged := opts.HideFrontmatter != e.opts.HideFrontmatter
	imageBaseChanged := opts.BaseDir != e.opts.BaseDir || opts.AssetRoot != e.opts.AssetRoot
	linkRevisionChanged := opts.LinkRevision != e.opts.LinkRevision
	linkContextChanged := opts.LinkContext != e.opts.LinkContext
	currentPathChanged := opts.CurrentPath != e.opts.CurrentPath
	embedResolverChanged := (opts.ResolveWikiEmbed == nil) != (e.opts.ResolveWikiEmbed == nil) || (opts.LinkResolver == nil) != (e.opts.LinkResolver == nil)
	headingWeightChanged := opts.HeadingWeightH12 != e.opts.HeadingWeightH12 || opts.HeadingWeightH36 != e.opts.HeadingWeightH36
	headingMarkerRevealChanged := opts.HeadingMarkerReveal != e.opts.HeadingMarkerReveal
	if codeChanged || frontmatterChanged {
		e.parsed.clear()
		if codeChanged {
			e.parsed.clear()
			e.pending, e.pendingMulti = nil, false
		}
	}
	blockWalkChanged := opts.VimBlockWalk != e.opts.VimBlockWalk
	e.opts = opts
	if e.elemW > 0 {
		e.setElementWidth(e.elemW)
	} else {
		e.colW = min(e.columnMaxWidth(), 720)
	}
	e.leavesLaid = false
	if blockWalkChanged {
		e.clearVimImageRow()
		e.syncVimBlockVisit()
	}
	if imageBaseChanged {
		e.assetGen.Add(1)
	}
	if codeChanged || frontmatterChanged {
		// Keep leaves and parser paired when the parse mode or visibility
		// changes, including callers that inspect the editor before the next View.
		e.sync()
	}
	hideFMEnd := 0
	if opts.HideFrontmatter {
		hideFMEnd = e.frontmatter.BodyStart
	}
	if frontmatterChanged && hideFMEnd > 0 && e.Caret() < hideFMEnd {
		e.setSessionHead(e.firstStop())
		if e.Session.Selection().Anchor < hideFMEnd {
			e.setSessionAnchor(e.Caret())
		}
		e.hasGoal = false
		e.wantReveal = true
	}
	if linkContextChanged || currentPathChanged {
		e.wikiEmbeds = nil
	}
	if linkRevisionChanged || linkContextChanged || currentPathChanged || embedResolverChanged || headingMarkerRevealChanged || headingWeightChanged {
		e.leavesLaid = false
		e.invalidate()
	}
}

// Options returns the editor's options.
func (e *Editor) Options() Options { return e.opts }

// sourceSpan returns the frontmatter span through the host's SourceFilter, or
// the core's self-contained default when no filter is installed.
func (e *Editor) sourceSpan(src string) ports.SourceSpan {
	if e != nil && e.opts.SourceFilter != nil {
		return e.opts.SourceFilter.SpanOf(src)
	}
	return defaultSourceFilter{}.SpanOf(src)
}

// fileKinds returns the host's FileKindResolver or the conservative default.
func (e *Editor) fileKinds() ports.FileKindResolver {
	if e != nil && e.opts.FileKindResolver != nil {
		return e.opts.FileKindResolver
	}
	return defaultFileKinds{}
}

// isImagePath reports whether p names a picture.
func (e *Editor) isImagePath(p string) bool { return e.fileKinds().IsImagePath(p) }

// isMarkdownVaultItem reports whether p names an existing Markdown note.
func (e *Editor) isMarkdownVaultItem(p string) bool {
	return e.fileKinds().IsMarkdownDocumentPath(p)
}

// wikiTargetState reports the link status through the host's LinkResolver,
// then the legacy callback, or unknown when neither is installed.
func (e *Editor) wikiTargetState(target string) ports.LinkTargetState {
	if e.opts.LinkResolver != nil {
		return e.opts.LinkResolver.TargetState(e.opts.CurrentPath, target)
	}
	if e.opts.ResolveWikiLink != nil {
		return e.opts.ResolveWikiLink(e.opts.CurrentPath, target)
	}
	return ports.LinkTargetUnknown
}

// hasWikiEmbedResolver reports whether a resolver can load embedded notes.
func (e *Editor) hasWikiEmbedResolver() bool {
	return e.opts.LinkResolver != nil || e.opts.ResolveWikiEmbed != nil
}

// resolveWikiEmbed asks the LinkResolver, then the legacy callback, for an
// embedded note's path and source.
func (e *Editor) resolveWikiEmbed(currentPath, target string) (path, source string, ok bool) {
	if e.opts.LinkResolver != nil {
		return e.opts.LinkResolver.ResolveEmbed(currentPath, target)
	}
	if e.opts.ResolveWikiEmbed != nil {
		return e.opts.ResolveWikiEmbed(currentPath, target)
	}
	return "", "", false
}

// wikiSuggestions returns the provider's candidates, the simple target
// callback's candidates, or empty when no wiki source is installed.
func (e *Editor) wikiSuggestions(query string) []ports.WikiSuggestion {
	if e.opts.WikiLinkProvider != nil {
		return e.opts.WikiLinkProvider.Suggestions(query)
	}
	if e.opts.WikiLinkSuggestions == nil {
		return nil
	}
	targets := e.opts.WikiLinkSuggestions(query)
	out := make([]ports.WikiSuggestion, 0, len(targets))
	for _, target := range targets {
		out = append(out, ports.WikiSuggestion{Target: target})
	}
	return out
}

// wikiLinkTexts chooses the write form of every target in catalogue.
func (e *Editor) wikiLinkTexts(catalogue []string) map[string]string {
	if e.opts.WikiLinkProvider != nil {
		return e.opts.WikiLinkProvider.LinkTexts(catalogue)
	}
	return defaultWikiLinkTexts(catalogue)
}

// wikiLinkText chooses the write form of one target among catalogue.
func (e *Editor) wikiLinkText(target string, catalogue []string) string {
	if e.opts.WikiLinkProvider != nil {
		return e.opts.WikiLinkProvider.LinkText(target, catalogue)
	}
	return defaultWikiLinkText(target, catalogue)
}

// actCaretStill runs an action that is not the text — a control on a block,
// a box of a task — without asking the view to follow the caret: the person
// is looking at what they clicked, not at where the caret was left.
func (e *Editor) actCaretStill(f func()) {
	want, goal, hasGoal := e.wantReveal, e.goalX, e.hasGoal
	f()
	e.wantReveal, e.goalX, e.hasGoal = want, goal, hasGoal
}

// Source returns the Markdown being edited.
func (e *Editor) Source() string { return e.Session.Source() }

// SetSource replaces the document, as opening another file does: the
// caret goes to its start and the history of undo is cleared.
func (e *Editor) SetSource(src string) {
	e.ResetForDocumentOpen()
	e.Session.ReplaceSource(src)
	e.setSessionSelection(0, 0)
	e.sync()
	if src == "" {
		// The empty document is the one line the source does not hold: a
		// line break is content, and gives the document its lines.
		e.phantom = &phantom{at: 0}
		e.sync()
	}
	e.setSessionHead(e.firstStop())
	e.setSessionAnchor(e.Caret())
	for _, l := range e.leaves {
		l.horizontal = blockHorizontalState{}
	}
}

// ResetForDocumentOpen releases editor-local state from the current document
// without changing the shared source session. The note surface calls it before
// replacing that session, so transient placeholders and document caches cannot
// leak across opens.
func (e *Editor) ResetForDocumentOpen() {
	e.finishBlockInput()
	if e.editBatch != nil {
		e.commit(e.Caret(), e.Caret())
	}
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	// Opening a document is a lifetime boundary. Incremental edits reuse these
	// arenas and caches, but carrying them across notes can retain the old
	// document's views, images, and peak-sized backing arrays indefinitely.
	e.leafSrc = ""
	e.leaves, e.visibleLeaves = nil, nil
	e.views = make(map[viewKey]*leafView)
	e.imageHits = nil
	e.wikiEmbeds = nil
	e.wikiPopup.Reset()
	e.wikiHover = ""
	e.wikiHoverRange = Range{}
	e.wikiHoverX, e.wikiHoverY = 0, 0
	e.railLeaves, e.railNext = nil, nil
	e.railText, e.railDesc = "", ""
	e.railTextRev, e.railTextIdx = 0, 0
	e.wordIndexCache.Reset()
	e.tableEdgeIndex = nil
	e.typographyCache.Clear()
	e.virtualIndex.Release()
	e.visibleIndex.clear()
	e.unitList = nil
	e.unitIndexCache.first, e.unitIndexCache.valid = nil, false
	e.arena[0].release()
	e.arena[1].release()
	e.documentProjection.Release()
	e.clearTableVirtualEdit()
	e.inlineMath.SetPreviewHidden(false)
	e.clearVimImageRow()
	e.clearTableSelectionSession()
	e.inlineMath.Clear()
	e.hoverLink = Range{}
	e.foldHover = -1
	e.typedBreaks.Clear()
	e.resetFolds()
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	e.block, e.blockInput = nil, nil
	e.tableHandleDrag = nil
	e.horizontalDrag = nil
	e.phantom = nil
	e.imageAlignments.Clear()
	e.largeDataImageCache.Reset()
	e.vimImageEnter = vimImageEnter{}
	e.vimImageExit.active = false
	e.p.Clear()
	e.parsed.clear()
	e.imeClient.Reset()
	e.pending, e.pendingMulti = nil, false
	e.setSessionSelection(0, 0)
	e.phantom = nil
	e.highlights, e.current = nil, -1
	e.vimHighlights, e.vimCurrent, e.vimHighlightsActive = nil, -1, false
	e.feedbackState.CancelYankFlash()
	e.feedbackState.CancelSearchPulse()
	e.scroll.ScrollTo(e.scroll.X(), 0)
	e.hasGoal = false
}

// sync parses the source again when it changed, and makes the leaves.
func (e *Editor) sync() {
	e.drainSessionChanges()
	e.frontmatter = e.sourceSpan(e.Source())
	e.dataImageAssets.ResetForRevision(e.Session.Revision())
	e.largeDataImageCache.ResetForRevision(e.Session.Revision())
	if e.parsed.is(e.Session.Revision()) && e.leaves != nil {
		// The caret may have moved into or out of a comment: the leaves are
		// built for the comment it is in (its own show, the others do not),
		// so that a caret moving there rebuilds leaves, not the parse.
		if f, ok := source.FindComment(e.p.Comments(), e.Caret()); ok != e.leafCommentOK || (ok && f != e.leafComment) {
			e.parsed.clear()
		} else {
			return
		}
	}
	if e.opts.Code != "" {
		old := e.leaves
		e.arenaCur ^= 1
		a := &e.arena[e.arenaCur]
		a.reset()
		e.leaves = []*leaf{codeDocLeaf(a, e.Source(), e.opts.Code)}
		carryViews(e.leafSrc, e.Source(), old, e.leaves)
		e.leafSrc = e.Source()
		e.parsed.set(e.Session.Revision())
		e.p.Clear()
		e.pending, e.pendingMulti = nil, false
		return
	}
	// The parser's input is made here and nowhere else: one edit it can
	// follow, or the whole source again. The choice is the same for every
	// field of it, so a fast path cannot leave one of them behind.
	if e.p.Source() != e.Source() {
		fm := e.frontmatter.End
		if e.pending == nil || e.pendingMulti || fm != e.p.FrontmatterEnd() || !e.p.Edit(e.Source(), e.pending.from, e.pending.to, e.pending.text) {
			var imageInlines []syntax.IncrementalInline
			if fm == 0 {
				imageInlines, _ = syntax.LargeDataImageOnlySource(e.Source())
			}
			e.p.Set(e.Source(), fm, imageInlines)
		}
	}
	e.pending, e.pendingMulti = nil, false
	old := e.leaves
	e.arenaCur ^= 1
	e.leaves = buildLeaves(e.Source(), e.p.Parser(), e.p.FrontmatterEnd(), &e.arena[e.arenaCur], &e.documentProjection)
	if e.opts.HideFrontmatter {
		bodyStart := e.frontmatter.BodyStart
		if bodyStart > 0 {
			kept := e.leaves[:0]
			for _, l := range e.leaves {
				if l.lineStart >= bodyStart {
					kept = append(kept, l)
				}
			}
			e.leaves = kept
			// A frontmatter-only document still has an editable body position.
			if len(e.leaves) == 0 {
				e.leaves = insertPhantom(e.leaves, &phantom{at: bodyStart})
			}
		}
	}
	// The block shown as its source is a block of lines, not the block it
	// draws: a table stops being cells and becomes the Markdown it is
	// written as. Its control opened it and closes it, like a fold: the
	// caret going elsewhere is not the control.
	if e.sourceOK {
		i := e.blockAt(e.sourceAt)
		switch {
		case i < 0:
			e.sourceOK = false
			e.sourceTable = false
		case e.leaves[i].kind == kTable:
			// A table draws as a grid, not as the lines it is written in: it
			// becomes a block of lines to show its source at all.
			l := e.leaves[i]
			if !e.sourceTable || e.sourceTableAt != l.lineStart {
				e.sourceTable, e.sourceTableAt = true, l.lineStart
				e.sourceTableHeight = max(l.h, 0)
			}
			e.leaves[i] = rawLeaf(&e.arena[e.arenaCur], e.Source(), l.lineStart, blockEnd(e.Source(), l), false)
		case e.leaves[i].kind == kCode:
			// A block of code shows its source in place, fence and all: its
			// view asks sourceOpen (see codeView).
		case e.leaves[i].kind == kMath:
			// Math shows its TeX in place too: the source action is the
			// CapSourceView its block always declared, and mathView asks
			// sourceOpen (see mathView).
		case !e.pictureBlock(e.leaves[i]):
			e.sourceOK = false
			e.sourceTable = false
		}
	} else {
		e.sourceTable = false
	}
	// An entered picture follows the block it opened on: an edit that leaves
	// a block there that is no longer one picture puts the Markdown away. A
	// picture never goes through sourceOK: it is entered for its own line.
	if e.vimImageEnter.active {
		if i := e.blockAt(e.vimImageEnter.lineStart); i < 0 || !e.pictureBlock(e.leaves[i]) {
			e.vimImageEnter.active = false
		}
	}
	// A comment covers its lines whole: the parser reads blanks there, which
	// used to become raw leaves showing the comment's own text. With the
	// comment blanked, its lines are a gap the caret reaches through the
	// phantom — and the comment shows when the caret is in it.
	if len(e.p.Comments()) > 0 {
		kept := e.leaves[:0]
		e.leafComment, e.leafCommentOK = source.FindComment(e.p.Comments(), e.Caret())
		for _, l := range e.leaves {
			if e.insideComment(l.start, l.end) {
				continue
			}
			kept = append(kept, l)
		}
		e.leaves = kept
	}
	if p := e.phantom; p != nil {
		// A line of the source at the phantom's offset is that line: the
		// phantom was the line while the source held none.
		if lineAt(e.leaves, p.at) != nil {
			e.phantom = nil
		} else {
			e.leaves = insertPhantom(e.leaves, p)
		}
	}
	// A parser/presentation rebuild can happen without a source revision
	// change (for example, revealing a code block's Markdown source). The
	// visible-leaf index stores pointers into the previous leaf slice, so it
	// must be rebuilt alongside the new leaves.
	e.visibleIndex.clear()
	// Caret units also retain leaf pointers. They can change when a comment is
	// revealed or a table switches to source view without a source revision.
	e.unitList = nil
	e.unitIndexCache.valid = false
	carryViews(e.leafSrc, e.Source(), old, e.leaves)
	e.leafSrc = e.Source()
	e.parsed.set(e.Session.Revision())
}

// carryViews gives the leaves of the new parse the views of the leaves of
// the parse before where the two show the same thing. Without it a
// document laid out after every keystroke would look up the view of every
// leaf, hashing all of its text to find it.
//
// An edit that changes the number of leaves (Enter, deleting a line) moves
// every block after it, so the leaves are not paired by index. Instead they
// are paired from the two ends around the edit: the prefix whose line starts
// did not move, and the suffix, all of it moved by the same number of bytes.
// The leaves the edit made or changed are the ones left in the middle, and
// they alone are shaped again. Losing the measurements of the rest would
// re-estimate them and move the whole page below the edit by the difference
// between an estimate and a measured line.
func carryViews(oldSrc, src string, old, next []*leaf) {
	for i := 0; i < min(len(old), len(next)); i++ {
		o, l := old[i], next[i]
		if o.kind == l.kind && o.lineStart == l.lineStart && (l.kind == kCode || l.kind == kMath || l.kind == kTable) {
			// The horizontal origin is presentation state. Keep it while an
			// existing block is edited in place, then let layout clamp it to
			// that block's new content width.
			l.horizontal = o.horizontal
		}
	}
	if len(old) == len(next) {
		for i, l := range next {
			o := old[i]
			if !sameLeaf(o, l) || !sameText(oldSrc, src, o, l) {
				continue
			}
			carryLeafView(o, l)
		}
		return
	}
	if len(old) == 0 || len(next) == 0 {
		return
	}
	// The prefix: the blocks the edit left where they were. The first leaf
	// of the two parses is the same while their line starts agree; the edit
	// changed the block it reached, so the run ends there and the block is
	// shaped again.
	pre := 0
	for pre < len(old) && pre < len(next) {
		o, l := old[pre], next[pre]
		if o.lineStart != l.lineStart || !sameLeaf(o, l) || !sameText(oldSrc, src, o, l) {
			break
		}
		carryLeafView(o, l)
		pre++
	}
	// The suffix: the blocks after the edit, all moved by the bytes it added
	// or removed. They keep their content, so their line starts are the old
	// ones plus that length. Matching from the end stops at the edit, and
	// never runs into the prefix it already carried.
	delta := len(src) - len(oldSrc)
	oj, nk := len(old)-1, len(next)-1
	for oj >= pre && nk >= pre {
		o, l := old[oj], next[nk]
		if o.lineStart+delta != l.lineStart || !sameMovedLeaf(oldSrc, src, o, l) {
			break
		}
		carryLeafView(o, l)
		oj--
		nk--
	}
}

// commentsStay reports whether an edit leaves the comments of the source as
// they were, moved by it at most. A comment is written with `%`, escaped
// with a `\`, and hidden inside a fence of ` or ~: an edit that keeps away
// from all of them can neither make a comment nor unmake one, nor change
// which fences hide the ones after it.
func commentsStay(oldSrc, newSrc string, from, to, newLen int) bool {
	marker := func(b byte) bool {
		return b == '%' || b == '\\' || b == '`' || b == '~'
	}
	for i := from; i < to && i < len(oldSrc); i++ {
		if marker(oldSrc[i]) {
			return false
		}
	}
	for i := from; i < from+newLen && i < len(newSrc); i++ {
		if marker(newSrc[i]) {
			return false
		}
	}
	if from > 0 && marker(oldSrc[from-1]) {
		return false
	}
	if to < len(oldSrc) && marker(oldSrc[to]) {
		return false
	}
	return true
}

// insideComment reports whether a source range lies wholly in a comment the
// caret is not in: that comment's leaves are dropped, so it takes no room
// and its source shows only while the caret is in it.
func (e *Editor) insideComment(start, end int) bool {
	for _, c := range e.p.Comments() {
		if e.leafCommentOK && c == e.leafComment {
			continue
		}
		if c.Start <= start && end <= c.End {
			return true
		}
	}
	return false
}

// touchesComment reports whether the edit range reached a comment.
func touchesComment(cmts []source.Comment, from, to int) bool {
	for _, c := range cmts {
		if from <= c.End && to >= c.Start {
			return true
		}
	}
	return false
}

// parserText returns whole lines of the source as the parser reads them.
func parserText(lines string) string { return source.ParserText(lines) }

// blockAt returns the index of the leaf whose first line starts at lineStart,
// or -1: the block a source control was used on, found again by its line.
func (e *Editor) blockAt(lineStart int) int {
	for i, l := range e.leaves {
		if l.lineStart == lineStart {
			return i
		}
	}
	return -1
}

// lineAt returns the line leaf that starts at off, if the source holds one
// there: a blank line, or the phantom paragraph another pass put there.
func lineAt(leaves []*leaf, off int) *leaf {
	for _, l := range leaves {
		if l.isLine() && l.start == off {
			return l
		}
	}
	return nil
}

// insertPhantom puts the phantom's leaf among the leaves, by its offset.
func insertPhantom(leaves []*leaf, p *phantom) []*leaf {
	pl := &leaf{kind: kPhantom, id: -1, start: p.at, end: p.at, lineStart: p.at, conts: p.conts}
	i := sort.Search(len(leaves), func(i int) bool {
		l := leaves[i]
		if p.before {
			return l.lineStart >= p.at
		}
		return l.lineStart > p.at || (l.lineStart >= p.at && l.end > p.at)
	})
	if !p.before {
		// After every leaf ending at or before it.
		for i < len(leaves) && leaves[i].end <= p.at && leaves[i].lineStart <= p.at && !leaves[i].isLine() {
			i++
		}
	}
	out := make([]*leaf, 0, len(leaves)+1)
	out = append(out, leaves[:i]...)
	out = append(out, pl)
	return append(out, leaves[i:]...)
}

// leafLo returns the first offset the caret can take in a leaf: a fenced
// code block's info string comes before its lines.
func leafLo(e *Editor, l *leaf) int {
	if l.kind == kPara {
		if start, _, ok := paragraph.SourcePrefix(e.Source(), l.lineStart, l.start); ok {
			return start
		}
	}
	if s, _, ok := containerPrefixRange(l); ok {
		return s
	}
	for _, r := range quoteSourcePrefixes(e, l) {
		if r.Start < l.start {
			return r.Start
		}
	}
	if l.kind == kHeading {
		return l.lineStart
	}
	if l.kind == kCode && l.fenced {
		return l.infoStartOffset()
	}
	return l.start
}

// leafIndex returns the index of the leaf the caret at off is in: the
// phantom when it is in it, else the leaf whose content holds off, else
// -1.
func (e *Editor) leafIndex(off int) int {
	// A line of its own owns its offset: a blank line, or the phantom
	// paragraph the caret opens below a block. It may come after the leaf
	// that ends where it starts, so it is found before that leaf is taken.
	line, cover := -1, -1
	for i, l := range e.leaves {
		if e.foldHidden(l) {
			continue
		}
		if l.isLine() {
			// A whitespace-only source line owns its complete editable span,
			// including the stop after its final space. Phantom lines remain a
			// single-position stop because their source span is empty.
			ownsOffset := off == l.start
			if l.kind == kBlank {
				ownsOffset = off >= l.start && off <= l.end
			}
			if line < 0 && ownsOffset {
				line = i
			}
			continue
		}
		if cover >= 0 {
			continue
		}
		if off >= leafLo(e, l) && off <= l.end {
			if l.kind == kCode && l.fenced && off > l.infoEndOffset() && off < l.start {
				continue
			}
			cover = i
		}
	}
	if line >= 0 {
		return line
	}
	return cover
}

// leafAt returns the leaf the caret at off is in, or nil.
func (e *Editor) leafAt(off int) *leaf {
	if i := e.leafIndex(off); i >= 0 {
		return e.leaves[i]
	}
	return nil
}

// cellAt returns the cell of a table holding off, with its row and column.
func cellAt(l *leaf, off int) (*leaf, int, int) {
	if l.tab == nil {
		return nil, -1, -1
	}
	for r, row := range l.tab.rows {
		for c, cell := range row {
			if off >= cell.start && off <= cell.end {
				return cell, r, c
			}
		}
	}
	return nil, -1, -1
}

// selection returns the selection's start and end.
func (e *Editor) selection() (int, int) {
	v := e.currentSelection()
	return v.envelope.Start, v.envelope.End
}

// textSelectionRange is the text envelope. textSelectionForUnit excludes the
// structures embedded in it; a dedicated structure has no active text envelope.
func (e *Editor) textSelectionRange() (int, int) {
	if e.tableSelection != nil || e.block != nil {
		return 0, 0
	}
	return e.textSelectionEnvelope()
}

// SelectionRange returns the selected range of the source.
func (e *Editor) SelectionRange() Range {
	a, z := e.selection()
	return Range{a, z}
}

// SelectedText returns the source the selection holds.
func (e *Editor) SelectedText() string {
	v := e.currentSelection()
	if v.block != nil {
		var selected strings.Builder
		for i, r := range v.ranges {
			if i > 0 {
				selected.WriteByte('\n')
			}
			selected.WriteString(e.Source()[r.Start:r.End])
		}
		return selected.String()
	}
	if v.table != nil && e.tableBridge == nil {
		if t := e.tableSelectionLeaf(); t != nil {
			if r := e.tableRegisterForSelection(t, v.table); r != nil {
				return r.Markdown()
			}
		}
	}
	var selected strings.Builder
	for _, part := range e.selectionParts() {
		if part.structure != nil {
			t := e.tableByLineStart(part.structure.lineStart)
			if reg := e.tableRegisterForSelection(t, part.structure); reg != nil && reg.Region() && part.structure.axis != tableWhole {
				selected.WriteString(reg.Markdown())
				continue
			}
		}
		selected.WriteString(e.Source()[part.source.Start:part.source.End])
	}
	return selected.String()
}

// revealCaret returns the offset whose syntax shows: the caret's, or where
// it was when a drag began. -1 while the editor does not have the focus.
func (e *Editor) revealCaret() int {
	if !e.focused {
		return -1
	}
	if e.frozen {
		return e.frozenAt
	}
	return e.selectionFocus()
}

// firstStop returns the first offset the caret can take.
func (e *Editor) firstStop() int {
	for _, l := range e.leaves {
		if e.foldHidden(l) {
			continue
		}
		// A recognized whole-document data image starts at a legal caret
		// boundary. Building its unit view just to discover that boundary
		// scans and shapes the enormous destination during editor startup.
		if l.kind == kPara && l.start == 0 && len(e.p.ImageInlines()) > 0 &&
			e.p.ImageInlines()[0].Start == l.start {
			return l.start
		}
		if s, ok := e.edgeStop(l, false); ok {
			return s
		}
	}
	return 0
}

// lastStop returns the last offset the caret can take.
func (e *Editor) lastStop() int {
	for i := len(e.leaves) - 1; i >= 0; i-- {
		if e.foldHidden(e.leaves[i]) {
			continue
		}
		if s, ok := e.edgeStop(e.leaves[i], true); ok {
			return s
		}
	}
	return len(e.Source())
}

// setCaret moves the caret to off, keeping the anchor when extend is set,
// and leaves the phantom unless the caret stays in it.
func (e *Editor) setCaret(off int, extend bool) {
	if e.pageJump && e.pageJumpFrame == e.frame {
		// The jump the reader asked for started on this frame. A caret
		// placement arriving in the same event is the page beneath the chrome
		// answering a press it does not own: its offset was computed before
		// the jump and would cancel it on the first step.
		return
	}
	previous := e.Caret()
	if !extend {
		e.tableDocumentRegion = nil
	}
	if e.pageJump || e.scroll.Scrolling() {
		e.cancelPageJump()
	}
	e.pageJump = false
	if !e.tableNavigating {
		_, _ = e.tableUI().Dispatch(tableui.Action{Kind: tableui.ResetNavigation})
	}
	if b := e.tableBridge; b != nil {
		inside := false
		for _, l := range e.leaves {
			if l.kind == kTable && l.lineStart == b.LineStart && b.Row < len(l.tab.rows) && b.Col < len(l.tab.rows[b.Row]) {
				cell := l.tab.rows[b.Row][b.Col]
				lo, hi := cell.start, cell.end
				if b.Axis == tableRows {
					row := l.tab.rows[b.Row]
					lo, hi = row[0].start, row[len(row)-1].end
				}
				inside = off >= lo && off <= hi
				break
			}
		}
		if !inside {
			e.tableBridge = nil
		}
	}
	if !extend && e.tableBridge == nil {
		e.tableSelection = nil
	}
	if e.inlineMath.Active() && !e.inlineMath.ContainsCaret(off) {
		e.inlineMath.Clear()
	}
	off = max(0, min(off, len(e.Source())))
	// No caret enters the hidden frontmatter, whatever path proposed it.
	off = e.clampToBody(off)
	if off != e.Caret() {
		// A virtual destination belongs to the current structural focus. Once
		// navigation moves the source caret, later puts resolve from that caret.
		e.clearTableVirtualEdit()
	}
	if state, ok := e.vimImageRowState(); ok && off != state.LineStart {
		// The walked rows belong to the block, and so does the Markdown line
		// they start on: moving the caret along that line is not leaving
		// them, moving it out of the block is.
		if l := e.leafAt(state.LineStart); l == nil || off < l.lineStart || off > l.end {
			e.clearVimImageRow()
		}
	}
	if e.Keymap() == "vim" && e.vimController().Mode() == helix.ModeNormal && !extend {
		off = e.vimNormalOffset(off)
	}
	if e.smoothCursorNavigation {
		e.beginSmoothCursorMove(e.Caret(), off, extend)
	} else {
		e.feedbackState.CancelCursor()
	}
	if e.phantom != nil && !(off == e.phantom.at && e.leafIsPhantom(off)) {
		e.dropPhantom()
	}
	e.setSessionHead(off)
	if !extend {
		e.setSessionAnchor(off)
	}
	e.wantReveal = true
	e.clearComposition()
	if extend && e.tableBridge == nil {
		e.structuralSelectionForRange()
	}
	e.noteVimBlockCaret(previous, extend)
}

// leafIsPhantom reports whether the caret at off stays in the phantom.
func (e *Editor) leafIsPhantom(off int) bool {
	i := e.leafIndex(off)
	return i >= 0 && e.leaves[i].kind == kPhantom
}

// dropPhantom takes the phantom away, as the caret leaves it.
func (e *Editor) dropPhantom() {
	if e.phantom == nil {
		return
	}
	e.phantom = nil
	e.parsed.clear()
	e.sync()
}

// setPhantom puts the caret in a phantom paragraph.
func (e *Editor) setPhantom(p *phantom) {
	e.clearTableSelection()
	e.phantom = p
	e.parsed.clear()
	e.sync()
	e.setSessionSelection(p.at, p.at)
	e.wantReveal = true
	e.clearComposition()
}

// Select selects a range of the source, as a search's match, and scrolls
// to it.
func (e *Editor) Select(start, end int) {
	e.finishBlockInput()
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	e.cancelPageJump()
	e.clearTableSelectionSession()
	e.dropPhantom()
	start = e.clampToBody(max(0, min(start, len(e.Source()))))
	end = max(start, e.clampToBody(min(end, len(e.Source()))))
	e.expandFoldsForRange(start, end)
	e.setSessionSelection(start, end)
	e.block, e.blockInput = nil, nil
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	e.wantReveal = true
	e.pageJump = false
	e.hasScrollTo = false
	e.hasGoal = false
	e.invalidate()
}

// ScrollToOffset scrolls the source offset off to the top of the view and
// puts the caret there, as an outline's heading is gone to.
func (e *Editor) ScrollToOffset(off int) {
	// Keep the long-standing outline navigation margin (two font sizes below
	// the viewport top); explicit zt uses the exact top placement operation.
	e.NavigateToOffset(off, layoutindex.PageJumpTopMargin)
}

// RestorePosition puts the caret and the view back where a document was left.
// It reports false until the document has been laid out: before that there is
// no height to clamp the scroll against, and a caller that applied it anyway
// would lose the position. Once it reports true the reveal-on-open and
// page-jump state is cleared, so later frames leave the restored place alone.
// The stored caret is clamped to the source, which a file edited since it was
// left may have shortened.
func (e *Editor) RestorePosition(caret int, scroll float32) bool {
	if e == nil || e.closed {
		return false
	}
	e.finishBlockInput()
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	if e.elemW <= 0 || e.viewH <= 0 {
		return false
	}
	e.clearTableSelectionSession()
	e.dropPhantom()
	caret = max(0, min(caret, len(e.Source())))
	e.expandFoldsAt(caret)
	caret = e.normalize(caret, 1)
	e.setSessionSelection(caret, caret)
	e.block, e.blockInput = nil, nil
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	// Opening reveals the caret and may schedule a page jump; the remembered
	// scroll is the authority here, so neither may move the view later.
	e.wantReveal = false
	e.revealFirstLine = false
	e.centerReveal = false
	e.hasScrollTo = false
	e.pageJump = false
	e.scrollCenter = false
	e.scrollPlacement = 0
	e.hasGoal = false
	scroll = max(0, scroll)
	if e.scroll.MaxY() > 0 && scroll > e.scroll.MaxY() {
		scroll = e.scroll.MaxY()
	}
	e.scroll.ScrollTo(e.scroll.X(), scroll)
	// Stop a page-jump glide at the restored offset rather than at the offset
	// the jump was heading for.
	e.cancelPageJump()
	e.invalidate()
	return true
}

// ScrollY returns how far the document is scrolled, in DIPs: 0 when its
// first line is at the top of the view, as the header's fade ramps in from.
func (e *Editor) ScrollY() float32 { return e.scroll.Y() }

func (e *Editor) cancelPageJump() {
	if e.scroll.Scrolling() {
		// ScrollState's one-nanosecond linear animation is its public way to
		// stop a glide while preserving the ScrollState/Handle binding.
		e.scroll.ScrollTo(e.scroll.X(), e.scroll.Y(), ui.Animation{Duration: time.Nanosecond, Ease: ui.Linear})
	}
}

// SetHighlights draws ranges of the source as found, current the one
// chosen (or -1).
func (e *Editor) SetHighlights(rs []Range, current int) {
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	old, oldOK := e.visibleCurrentHighlight()
	e.highlights, e.current = rs, current
	e.sourceRevealRanges = normalizeSourceRevealRanges(rs)
	e.vimHighlightsActive = false
	e.searchGeneration++
	e.noteSearchHighlightChange(old, oldOK)
	e.invalidate()
}

func (e *Editor) setVimSearchHighlights(rs []Range, current int) {
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	old, oldOK := e.visibleCurrentHighlight()
	e.vimHighlights, e.vimCurrent, e.vimHighlightsActive = rs, current, true
	e.sourceRevealRanges = normalizeSourceRevealRanges(rs)
	e.searchGeneration++
	e.noteSearchHighlightChange(old, oldOK)
	e.invalidate()
}

func (e *Editor) clearVimSearchHighlights() {
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	e.vimHighlights, e.vimCurrent, e.vimHighlightsActive = nil, -1, false
	e.sourceRevealRanges = normalizeSourceRevealRanges(e.highlights)
	e.searchGeneration++
	e.feedbackState.CancelSearchPulse()
	e.invalidate()
}

func (e *Editor) visibleCurrentHighlight() (Range, bool) {
	ranges, current := e.highlights, e.current
	if e.vimHighlightsActive {
		ranges, current = e.vimHighlights, e.vimCurrent
	}
	if current < 0 || current >= len(ranges) {
		return Range{}, false
	}
	return ranges[current], true
}

func (e *Editor) noteSearchHighlightChange(old Range, oldOK bool) {
	next, nextOK := e.visibleCurrentHighlight()
	e.feedbackState.UpdateSearchPulse(feedback.SearchPulseChange{
		Previous:      feedback.TextRange{Start: old.Start, End: old.End},
		Next:          feedback.TextRange{Start: next.Start, End: next.End},
		PreviousValid: oldOK, NextValid: nextOK, Enabled: e.opts.SearchMatchPulse,
		Now: time.Now(),
	})
}

func (e *Editor) searchMatchPulse(now time.Time) (float32, bool) {
	if !e.opts.SearchMatchPulse {
		return 0, false
	}
	return e.feedbackState.SearchPulseOpacity(now)
}

func (e *Editor) startVimYankFlash(ranges []Range) {
	converted := make([]feedback.TextRange, 0, len(ranges))
	for _, r := range ranges {
		converted = append(converted, feedback.TextRange{Start: r.Start, End: r.End})
	}
	if e.feedbackState.StartVimYankFlash(feedback.YankFlashInput{
		Ranges: converted, SourceLength: len(e.Source()), Enabled: e.opts.VimYankFlash,
		VimKeymap: e.Keymap() == "vim", Now: time.Now(),
	}) {
		e.invalidate()
	}
}

func (e *Editor) vimYankFlashOpacity(now time.Time) (float32, bool) {
	return e.feedbackState.VimYankFlashOpacity(e.opts.VimYankFlash, e.Keymap() == "vim", now)
}

// beginSmoothCursorMove records an optional visual transition from a host
// snapshot. Document selection and movement remain synchronous.
func (e *Editor) beginSmoothCursorMove(from, to int, extend bool) {
	e.beginSmoothCursorMoveAt(from, to, extend, time.Now())
}

func (e *Editor) beginSmoothCursorMoveAt(from, to int, extend bool, now time.Time) {
	mode := e.vimController().Mode()
	e.feedbackState.BeginCursorMove(feedback.CursorMove{
		From: from, To: to, SelectionAnchor: e.Session.Selection().Anchor,
		Enabled: e.opts.SmoothCursor, Navigation: e.smoothCursorNavigation,
		Extending: extend, ModalNormal: (e.Keymap() == "vim" || e.Keymap() == "helix") && mode == helix.ModeNormal,
		Now: now,
	})
}

// Focus gives the editor the keyboard focus.
func (e *Editor) Focus() {
	e.handle.Focus()
	e.invalidate()
	e.markCaretOverlay()
}

// focusWithoutScroll gives the editor the keyboard focus without moving the
// view: a block's control is not the text, so using one leaves the page
// where the person put it. View takes the focus, PreventScroll and all.
func (e *Editor) focusWithoutScroll() { e.focusQuiet = true }

// Focused reports whether the editor has the keyboard focus. The retained
// view is not rebuilt on a focus move, so the live element answer is the
// authority once the surface is attached.
func (e *Editor) Focused() bool {
	if e == nil {
		return false
	}
	if e.handle.Valid() {
		return e.handle.Focused()
	}
	return e.focused
}

// syncFocusState reads the live focus into the editor's cached focus flag,
// which paint and layout use. Before the view has a focused element (an
// embedded read-only editor, an unmounted test value) the field stands.
func (e *Editor) syncFocusState() {
	if e.handle.Valid() {
		e.focused = e.handle.Focused()
	}
}

// onFocusChanged keeps the cached focus flag, the caret's rest clock and the
// drawn surface in step with a focus or blur that arrives without rebuilding
// the retained view.
func (e *Editor) onFocusChanged(on bool) {
	was := e.focused
	e.focused = on
	if !on && e.pointerDrag.active {
		e.pointerDrag.active, e.frozen = false, false
	}
	if !on || !was {
		// Blur paints no caret, and a fresh focus brings it back from a fresh
		// rest rather than continuing an old blink phase.
		e.forgetCaretFrame()
	}
	e.invalidate()
	e.markCaretOverlay()
}

// ViewportBounds returns the last editor viewport as logical coordinates.
// It is updated while building a frame and is intended for the UI adapter.
func (e *Editor) ViewportBounds() media.Viewport { return e.viewport }

// repaintCaretOverlay marks the smooth cursor's retained overlay for the
// current frame, when the surface has one.
func (e *Editor) repaintCaretOverlay() {
	if e.caretOverlay.Valid() {
		e.caretOverlay.Repaint()
	}
}

func (e *Editor) invalidate() {
	// The document is drawn, not laid out as child elements: an edit, a caret
	// move or an animation changes only what its Draw paints. MyGo 1.0's
	// window invalidation runs no view again, so asking the window for a frame
	// is not enough here -- the drawn surface itself has to be marked for the
	// frame that follows. Mark it first, so the repaint exists even for a
	// window that is not attached yet.
	if e.handle.Valid() {
		e.handle.Repaint()
	}
	e.repaintCaretOverlay()
	if e.opts.Invalidate != nil {
		e.opts.Invalidate()
	}
}

// Headings returns the document's headings, in order: their level, text
// and offset.
func (e *Editor) Headings() []Heading {
	e.sync()
	var out []Heading
	for _, l := range e.leaves {
		if l.kind != kHeading || l.pending {
			continue
		}
		text := strings.TrimSpace(e.plainText(e.p.Parser().Inlines(l.id)))
		out = append(out, Heading{Level: l.level, Text: text, Offset: l.start})
	}
	return out
}

// Heading is a heading of the document.
type Heading struct {
	Level  int
	Text   string
	Offset int
}

// clearTableSelection hands ownership back to an explicit text/navigation action.
func (e *Editor) clearTableSelection() {
	e.tableSelection = nil
	e.tableBridge = nil
	if !e.tableNavigating {
		_, _ = e.tableUI().Dispatch(tableui.Action{Kind: tableui.ResetNavigation})
	}
	e.tableHandleDrag = nil
}

// clearTableSelectionSession ends both the active table selection and any
// region suspended while its caret was outside the table.
func (e *Editor) clearTableSelectionSession() {
	e.clearTableSelection()
	e.tableDocumentRegion = nil
}

const diagramPainterCacheLimit = 8

type diagramPainterCacheEntry struct {
	model   *diagrams.Model
	painter markdownui.Diagram
	used    uint64
}

// DrawPageChrome draws the editor-owned chrome that sits over the document
// view in a pane frame: the heading rail and the inline math preview. It runs
// after View has built the frame; the pane adapter owns hosting.Content.Render.
func (e *Editor) DrawPageChrome() {
	if e == nil || e.closed {
		return
	}
	viewport := e.ViewportBounds()
	bounds := ui.Rect{X: viewport.X, Y: viewport.Y, W: viewport.W, H: viewport.H}
	frame := e.HeadingRailSnapshot(navigationrail.ViewportSize{Width: bounds.W, Height: bounds.H})
	panel := navigationrail.Panel{
		Titles:      e.railPanelTitles,
		SidebarOpen: e.opts.OutlineInSidebar != nil && e.opts.OutlineInSidebar(),
		OpenSidebar: e.opts.OpenOutlineInSidebar,
		Jump:        e.JumpToHeadingOffset,
		Theme:       e.opts.Theme,
		Text:        e.opts.Text,
	}
	// The rail is page chrome, so it is drawn in the page's own clip box, not
	// in the window's overlay. View has just closed that box (it defers its
	// CloseMain), so reopen it for the rail with the same rect and radius:
	// OpenMain keys its boxes by rect+radius and hands back the box View
	// built, so the rail's rung lands under this page's header and is cut by
	// the card. The rail draws nothing outside the window layer's frame (a
	// component's own test), where OpenMain finds no root and Build falls
	// back to the single ui.Overlay it replaced.
	zlayers.OpenMain(bounds, e.opts.MainRadius)
	e.rail.Draw(bounds, frame, panel, e.HeadingRailPreview, func(revision uint64, offset int) {
		e.JumpToHeading(revision, offset)
	})
	zlayers.CloseMain()
	if frame, ok := e.InlineMathPreview(); ok {
		media.DrawInlineMathPreviewWith(frame, e.opts.Text)
	}
}

// diagramVisual returns the bounded cached painter for a neutral diagram
// model. The UI renderer borrows this capability for the current frame.
func (e *Editor) diagramVisual(model *diagrams.Model) markdownui.Diagram {
	if model == nil {
		return markdownui.Diagram{}
	}
	e.diagramClock++
	for i := range e.diagrams {
		entry := &e.diagrams[i]
		if entry.model == model {
			entry.used = e.diagramClock
			return entry.painter
		}
	}
	painter := markdownui.DiagramFromModel(*model)
	if len(e.diagrams) < diagramPainterCacheLimit {
		e.diagrams = append(e.diagrams, diagramPainterCacheEntry{model: model, painter: painter, used: e.diagramClock})
		return painter
	}
	lru := 0
	for i := range e.diagrams {
		if e.diagrams[i].used < e.diagrams[lru].used {
			lru = i
		}
	}
	e.diagrams[lru] = diagramPainterCacheEntry{model: model, painter: painter, used: e.diagramClock}
	return painter
}

// Dispose releases the editor's presentation resources and notifies OnClose
// once. It is the core's lifecycle method; the pane adapter's Close calls it.
func (e *Editor) Dispose() {
	if e == nil || e.closed {
		return
	}
	e.closed = true
	if e.Session != nil {
		e.Session.DetachPresentation()
	}
	e.SetMathRenderer(nil)
	e.diagrams = nil
	e.rail.Reset()
	if e.opts.OnClose != nil {
		e.opts.OnClose()
	}
}
