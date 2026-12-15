package editor

import (
	"image/color"
	"io/fs"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/editor/core/markdown/diagrams"
	tablemodel "github.com/wheregrassdreams/tarn/editor/core/markdown/table"
	core "github.com/wheregrassdreams/tarn/internal/editor"
	"github.com/wheregrassdreams/tarn/internal/editor/provider"
)

// Options configures an editor. The zero value is usable: it produces the
// default Markdown editor with the current window theme and localized labels.
type Options struct {
	Behavior Behavior
	Theme    Theme
	Text     Text
	Assets   Assets
	Links    Links
	Host     Host
}

// BlockWalk selects how modal (Vim) navigation crosses a block holding no
// text. The zero value ("") follows the core's default, BlockWalkLines.
type BlockWalk string

const (
	BlockWalkLines   BlockWalk = "lines"
	BlockWalkOneStop BlockWalk = "one-stop"
)

// Behavior holds typography, editing and interaction settings.
//
// Every field here maps to a field of the core's current Options. Search
// pulses, cursor animation, smart typography, soft breaks and the rest of the
// existing behavior surface are already supported by the core.
type Behavior struct {
	// FontSize is the body text's size in DIPs (15 when 0), LineHeight its
	// line height as a multiple of it (1.5 when 0).
	FontSize   float32
	LineHeight float32
	// DisableSmartTypography opts out of bounded Knuth-Plass paragraph layout.
	DisableSmartTypography bool
	// SoftBreaksAsSpaces projects ordinary Markdown newlines as spaces.
	SoftBreaksAsSpaces bool
	// PreserveTypedLineBreaks retains user-created source line boundaries in
	// this editing session.
	PreserveTypedLineBreaks bool
	// VimBlockWalk chooses how Vim crosses a block with no text.
	VimBlockWalk BlockWalk
	// HeadingMarkerReveal reveals a heading's Markdown prefix when the caret
	// moves left from the first heading character into its source prefix.
	HeadingMarkerReveal bool
	// CursorFade softens caret blink transitions. SmoothCursor animates visual
	// caret movement in Vim and Helix normal mode.
	CursorFade   bool
	SmoothCursor bool
	// HideMouseCursor hides the native pointer while the editor receives
	// keyboard input.
	HideMouseCursor bool
	// SmoothPageJumps animates long, explicit in-document navigation jumps.
	SmoothPageJumps bool
	// SearchMatchPulse briefs a newly selected current search match.
	SearchMatchPulse bool
	// VimYankFlash briefly marks ranges yanked through Vim commands.
	VimYankFlash bool
	// Font and MonoFont are the families of text and code: the theme's font
	// and the system's monospaced one when empty.
	Font, MonoFont string
	// HeadingFont overrides the heading scale's family; empty keeps the
	// body's. BodyWeight and MonoWeight override the body's and code's text
	// weight; zero keeps the shared typography defaults.
	HeadingFont            string
	BodyWeight, MonoWeight int
	// HeadingWeightH12 and HeadingWeightH36 override the heading scale's two
	// weights; zero keeps the shared typography defaults.
	HeadingWeightH12, HeadingWeightH36 int
	// MaxWidth caps the column of text (820 when 0); PadX is the least room
	// beside it (40 when 0). TopInset reserves space for an overlaid host
	// header, in DIPs.
	MaxWidth float32
	PadX     float32
	TopInset float32
	// HideFrontmatter omits the YAML frontmatter leaf from the layout while
	// keeping it in the source, parser offsets, and undo history.
	HideFrontmatter bool
	// SourceFilter finds the note's frontmatter span. A nil filter uses the
	// core's self-contained delimiter scan.
	SourceFilter SourceFilter
	// Code makes the document code rather than Markdown, as a .json or a .go
	// file is. Empty means Markdown. Assets.FileKindResolver classifies paths.
	Code string
	// OnChange is called after every change of the source, the user's and the
	// host's. OnClose runs once when Close releases the editor. OnCopied
	// reports what a successful copy put on the clipboard.
	OnChange func()
	OnClose  func()
	OnCopied func(label string)
}

// CodeToken names a syntax token category for Theme.CodeTokens.
type CodeToken string

// Syntax token names accepted by Theme.CodeTokens.
const (
	CodeTokenText        CodeToken = "text"
	CodeTokenKeyword     CodeToken = "keyword"
	CodeTokenType        CodeToken = "type"
	CodeTokenFunction    CodeToken = "function"
	CodeTokenVariable    CodeToken = "variable"
	CodeTokenProperty    CodeToken = "property"
	CodeTokenConstant    CodeToken = "constant"
	CodeTokenNumber      CodeToken = "number"
	CodeTokenString      CodeToken = "string"
	CodeTokenEscape      CodeToken = "escape"
	CodeTokenRegexp      CodeToken = "regexp"
	CodeTokenComment     CodeToken = "comment"
	CodeTokenOperator    CodeToken = "operator"
	CodeTokenPunctuation CodeToken = "punctuation"
	CodeTokenTag         CodeToken = "tag"
	CodeTokenAttribute   CodeToken = "attribute"
	CodeTokenMeta        CodeToken = "meta"
	CodeTokenHeading     CodeToken = "heading"
	CodeTokenEmphasis    CodeToken = "emphasis"
	CodeTokenStrong      CodeToken = "strong"
	CodeTokenLink        CodeToken = "link"
	CodeTokenCode        CodeToken = "code"
	CodeTokenInserted    CodeToken = "inserted"
	CodeTokenDeleted     CodeToken = "deleted"
	CodeTokenInvalid     CodeToken = "invalid"
)

// Theme holds the editor's appearance. The zero value keeps the current window
// theme's colors, heading scale, card radius and code token colors, so the
// zero Theme renders the same editor as before. A non-zero color field must be
// an opaque or translucent color.RGBA (alpha 0 is treated as unset).
type Theme struct {
	// Radius is the page card's corner radius in DIPs; zero clips square.
	Radius float32
	// CardRadius and BorderWidth control floating cards (picker, rail panel and
	// toolbar) and their hairline; zero keeps 12 and 1.
	CardRadius  float32
	BorderWidth float32

	// Surfaces and text.
	Background color.RGBA
	Paper      color.RGBA
	Slot       color.RGBA
	Foreground color.RGBA
	Heading    color.RGBA
	Muted      color.RGBA
	Marker     color.RGBA

	// Accent, selection and links.
	Accent         color.RGBA
	OnAccent       color.RGBA
	Caret          color.RGBA
	Selection      color.RGBA
	Link           color.RGBA
	LinkHover      color.RGBA
	MarkBackground color.RGBA

	// Borders and chrome tokens.
	Border            color.RGBA
	PaperBorder       color.RGBA
	CardBorder        color.RGBA
	Divider           color.RGBA
	RowSelected       color.RGBA
	RowHover          color.RGBA
	SidebarSelected   color.RGBA
	SidebarIcon       color.RGBA
	SidebarIconActive color.RGBA
	SidebarIconQuiet  color.RGBA
	SidebarText       color.RGBA

	// Code and Markdown content colors.
	CodeBackground         color.RGBA
	CodeText               color.RGBA
	CodePanel              color.RGBA
	Rule                   color.RGBA
	TableRule              color.RGBA
	TableControlBackground color.RGBA
	TableControlInk        color.RGBA

	// HeadingSizes and HeadingWeights override the H1..H6 scale in DIPs and
	// font weights; a zero entry keeps the shared typography default.
	HeadingSizes   [6]float32
	HeadingWeights [6]int

	// CodeTokens overrides syntax token colors. A zero entry keeps MyGo's
	// default code theme color.
	CodeTokens map[CodeToken]color.RGBA
}

// Text holds user-visible strings supplied by the host. Any zero field or nil
// callback falls back to the editor's self-contained source-language labels,
// so the zero value renders without any host wiring or global catalog.
type Text struct {
	// Placeholder shows in an empty document.
	Placeholder string
	// Label names the editor to assistive technology.
	Label string
	// Collapse collapses a block or panel.
	Collapse string
	// CopiedCode reports that code was copied.
	CopiedCode string
	// CopiedImage reports that an image was copied.
	CopiedImage string
	// CopiedTable reports that a table was copied.
	CopiedTable string
	// CopiedText reports that text was copied.
	CopiedText string
	// Copy copies the selection.
	Copy string
	// CopyAsMarkdown copies as Markdown.
	CopyAsMarkdown string
	// CopyAsPlainText copies as plain text.
	CopyAsPlainText string
	// CopyLinkAddress copies a link address.
	CopyLinkAddress string
	// Cut cuts the selection.
	Cut string
	// OpenLink opens a link.
	OpenLink string
	// Paste pastes from the clipboard.
	Paste string
	// PastePlainText pastes as plain text.
	PastePlainText string
	// SelectAll selects everything.
	SelectAll string
	// DocumentLabel is the document surface's accessible name when Label is empty.
	DocumentLabel string
	// MissingImage replaces a missing image.
	MissingImage string
	// MissingImageNamed replaces a missing image with its source path.
	MissingImageNamed func(source string) string
	// AddColumnRight is the add-column action.
	AddColumnRight string
	// AddRowBelow is the add-row action.
	AddRowBelow string
	// AlignCenter aligns centered.
	AlignCenter string
	// AlignCenterColumn aligns this column centered.
	AlignCenterColumn string
	// AlignLeft aligns left.
	AlignLeft string
	// AlignLeftColumn aligns this column left.
	AlignLeftColumn string
	// AlignRight aligns right.
	AlignRight string
	// AlignRightColumn aligns this column right.
	AlignRightColumn string
	// ChartAction switches a diagram to its rendered chart.
	ChartAction string
	// CircularEmbedBlocked reports a blocked circular embed.
	CircularEmbedBlocked func(name string) string
	// CopyBlockAction copies the block contents.
	CopyBlockAction string
	// DeleteColumn deletes a column.
	DeleteColumn string
	// DeleteRow deletes a row.
	DeleteRow string
	// DeleteTable deletes a table.
	DeleteTable string
	// DiagramPreviewAction opens a diagram preview.
	DiagramPreviewAction string
	// DragBlock is the block drag handle label.
	DragBlock string
	// FormatMenu names the format submenu.
	FormatMenu string
	// HeadingLevelLabel labels a heading in the navigation rail.
	HeadingLevelLabel func(level int, heading string) string
	// HeadingNavigation names the heading navigation rail.
	HeadingNavigation string
	// ImageLoading shows while an image loads.
	ImageLoading string
	// InsertColumnLeft inserts a column to the left.
	InsertColumnLeft string
	// InsertColumnRight inserts a column to the right.
	InsertColumnRight string
	// InsertRowAbove inserts a row above.
	InsertRowAbove string
	// InsertRowBelow inserts a row below.
	InsertRowBelow string
	// LinkSuggestionClose is the link picker close hint.
	LinkSuggestionClose string
	// LinkSuggestionCreate is the create-note row.
	LinkSuggestionCreate func(title string) string
	// LinkSuggestionInsert is the link picker insert hint.
	LinkSuggestionInsert string
	// LinkSuggestionLabel is the link suggestion accessible label.
	LinkSuggestionLabel func(item string) string
	// LinkSuggestionMove is the link picker move hint.
	LinkSuggestionMove string
	// MathRenderError reports a math render failure.
	MathRenderError string
	// ParagraphMenu names the paragraph submenu.
	ParagraphMenu string
	// RailOpenSidebar offers to open the outline in the sidebar.
	RailOpenSidebar string
	// RailOutlineShown says the outline is already in the sidebar.
	RailOutlineShown string
	// SelectColumn labels a column selection handle.
	SelectColumn func(index int) string
	// SelectRow labels a row selection handle.
	SelectRow func(index int) string
	// SourceAction switches a block to source.
	SourceAction string
	// TableCellAlignment labels a cell alignment menu.
	TableCellAlignment func(row int, column int) string
	// TableClearCells clears table cell contents.
	TableClearCells string
	// TableColumnAlignment labels the column alignment menu.
	TableColumnAlignment string
	// TableInsertHorizontal inserts a row at a table boundary.
	TableInsertHorizontal string
	// TableInsertVertical inserts a column at a table boundary.
	TableInsertVertical string
	// TableMenu names the table submenu.
	TableMenu string
	// TablePreviewAction opens a table preview.
	TablePreviewAction string
	// VimSearch labels the Vim search prompt.
	VimSearch string
	// WikiLinkSuggestions labels the wiki-link suggestion panel.
	WikiLinkSuggestions string
	// FormatBold is the bold format action.
	FormatBold string
	// FormatHighlight is the highlight format action.
	FormatHighlight string
	// FormatInlineCode is the inline-code format action.
	FormatInlineCode string
	// FormatItalic is the italic format action.
	FormatItalic string
	// FormatLink is the link format action.
	FormatLink string
	// FormatStrike is the strikethrough format action.
	FormatStrike string
	// FormatUnderline is the underline format action.
	FormatUnderline string
	// ImagePreviewTitle titles the image preview.
	ImagePreviewTitle string
	// ImageTooLarge reports an image too large to display.
	ImageTooLarge string
	// ParagraphBody is the paragraph body action.
	ParagraphBody string
	// ParagraphCodeBlock is the code-block action.
	ParagraphCodeBlock string
	// ParagraphHeading1 is the heading 1 action.
	ParagraphHeading1 string
	// ParagraphHeading2 is the heading 2 action.
	ParagraphHeading2 string
	// ParagraphHeading3 is the heading 3 action.
	ParagraphHeading3 string
	// ParagraphHeading4 is the heading 4 action.
	ParagraphHeading4 string
	// ParagraphHeading5 is the heading 5 action.
	ParagraphHeading5 string
	// ParagraphHeading6 is the heading 6 action.
	ParagraphHeading6 string
	// ParagraphMathBlock is the math-block action.
	ParagraphMathBlock string
	// ParagraphOrderedList is the ordered-list action.
	ParagraphOrderedList string
	// ParagraphQuote is the quote action.
	ParagraphQuote string
	// ParagraphRule is the horizontal-rule action.
	ParagraphRule string
	// ParagraphTable is the table action.
	ParagraphTable string
	// ParagraphTaskList is the task-list action.
	ParagraphTaskList string
	// ParagraphUnorderedList is the unordered-list action.
	ParagraphUnorderedList string
}

// ImageCache is the optional disk cache used for remote image bytes. It has
// the same method set as markdown/images.CacheStore.
type ImageCache interface {
	Read(key string) ([]byte, error)
	Write(key string, data []byte) error
	Delete(key string) error
}

// LocalFiles is the optional filesystem capability used for local image
// sources. It has the same method set as markdown/images.LocalFiles.
type LocalFiles interface {
	Stat(path string) (fs.FileInfo, error)
	ReadFile(path string) ([]byte, error)
	EvalSymlinks(path string) (string, error)
}

// Assets holds image, filesystem and clipboard capabilities.
//
// ImageCache, LocalFiles, ResolveImage and the clipboard callbacks map to the
// core options of the same names. Saving a pasted image is a Host method
// (Host.SaveImage), matching §7.4. A nil capability keeps the core's default
// behavior (for example, no local image reads without LocalFiles).
type Assets struct {
	// BaseDir resolves the relative paths of images. AssetRoot confines local
	// image paths to a root directory when set.
	BaseDir   string
	AssetRoot string
	// ResolveImage uses the host's shared path catalog when set.
	ResolveImage func(src, base, root string) string
	// ImageCache stores remote image bytes when set.
	ImageCache ImageCache
	// LocalFiles is the filesystem capability used by local image sources.
	LocalFiles LocalFiles
	// ReadClipboard and WriteClipboard replace the window's clipboard, as
	// tests and embedding hosts do.
	ReadClipboard  func() transfer.Data
	WriteClipboard func(transfer.Data)
	// FileKindResolver classifies paths for picture, Markdown and code
	// presentation. A nil resolver uses the core's built-in classification.
	FileKindResolver FileKindResolver
}

// Links holds link and wiki-link integration settings.
//
// The callback fields map directly to the core's public-signature link hooks,
// while WikiLinkProvider, LinkResolver and SuggestionRanker expose the E4
// domain extension ports. A nil port keeps the editor usable with degraded
// wiki features.
type Links struct {
	// Wikilinks writes a dropped item as [[target]] rather than a Markdown
	// link.
	Wikilinks bool
	// CurrentPath is the absolute path of this editor's Markdown source;
	// LinkContext identifies the document/workspace context for relative wiki
	// resolution. LinkRevision changes when the target index changes.
	CurrentPath  string
	LinkContext  string
	LinkRevision uint64
	// LinkNavigates is the ordinary-click policy: a press on a link opens it
	// only when this reports true. A nil callback navigates.
	LinkNavigates func(url string) bool
	// WikiLinkSuggestions returns vault-relative targets for the partial text
	// after [[. The editor owns filtering presentation and selection.
	WikiLinkSuggestions func(query string) []string
	// WikiLinkSuggestionThumbnail supplies a ready picture for an image
	// candidate at the picker's indicator edge; nil keeps the type glyph.
	WikiLinkSuggestionThumbnail func(target string, size float32) *ui.Bitmap
	// WikiLinkCreateNote makes the note an empty picker's create row names.
	WikiLinkCreateNote func(target string) (linkTarget string, err error)
	// OnWikiLinkHover reports a wiki target and the link's source range. An
	// empty target ends the hover.
	OnWikiLinkHover func(target string, from, to int)
	// ResolveWikiEmbed loads a target note using the source document's path as
	// its resolution context. LinkResolver.ResolveEmbed takes precedence when
	// both are set.
	ResolveWikiEmbed func(currentPath, target string) (path, source string, ok bool)
	// WikiLinkProvider supplies wiki suggestion details and the link-text
	// policy that chooses a short stem or a full target.
	WikiLinkProvider WikiLinkProvider
	// LinkResolver resolves wiki-link target state and embedded note content.
	LinkResolver LinkResolver
	// SuggestionRanker filters and orders wiki-link suggestion candidates.
	SuggestionRanker SuggestionRanker
}

// PreviewKind identifies the payload passed to Host.Preview.
//
// PreviewImage carries a string holding the resolved local path or URL.
// PreviewDiagram carries a DiagramPreview. PreviewTable carries a
// TablePreview. Both preview types are detached, public copies of the core's
// snapshots, so a host preview never exposes an internal type.
type PreviewKind uint8

const (
	// PreviewImage carries a string path or URL.
	PreviewImage PreviewKind = iota + 1
	// PreviewDiagram carries a DiagramPreview.
	PreviewDiagram
	// PreviewTable carries a TablePreview.
	PreviewTable
)

// DiagramPreview is the payload for PreviewDiagram: the diagram source and a
// detached copy of its backend-neutral vector/label snapshot.
type DiagramPreview struct {
	Source        string
	Width, Height float32
	Shapes        string
	Labels        []DiagramLabel
}

// DiagramLabel is one text run in a diagram snapshot's coordinate space.
type DiagramLabel struct {
	X, Y, Size float32
	Bold       bool
	Color      color.RGBA
	Anchor     int
	Text       string
}

// Alignment is a table column's semantic horizontal alignment.
type Alignment uint8

const (
	AlignmentNone Alignment = iota
	AlignmentLeft
	AlignmentCenter
	AlignmentRight
)

// TablePreview is a detached, read-only copy of one Markdown table for a host
// preview. Cells are padded to Columns by the core snapshot.
type TablePreview struct {
	Cells      [][]string
	Alignments []Alignment
	HeaderRows int
}

// Rows returns the snapshot's row count.
func (s TablePreview) Rows() int { return len(s.Cells) }

// Columns returns the widest row's cell count.
func (s TablePreview) Columns() int {
	cols := 0
	for _, row := range s.Cells {
		if len(row) > cols {
			cols = len(row)
		}
	}
	return cols
}

// Host is the callback surface a window or embedding application supplies to
// the editor. All five methods are mapped to the core's existing callbacks:
// Invalidate, OpenLink, SaveImage, DropFiles and Preview (image, diagram and
// table previews).
//
// A host with only some callbacks can use HostFuncs, whose nil callbacks are
// left unset in the core so the editor keeps its default behavior.
type Host interface {
	Invalidate()
	OpenLink(url string)
	SaveImage(data []byte, ext string) (string, error)
	DropFiles(paths []string)
	Preview(kind PreviewKind, payload any)
}

// HostFuncs adapts optional callbacks to Host. A nil field is treated as
// absent: the corresponding core callback remains nil.
type HostFuncs struct {
	InvalidateFunc func()
	OpenLinkFunc   func(url string)
	SaveImageFunc  func(data []byte, ext string) (string, error)
	DropFilesFunc  func(paths []string)
	PreviewFunc    func(kind PreviewKind, payload any)
}

func (h HostFuncs) Invalidate() {
	if h.InvalidateFunc != nil {
		h.InvalidateFunc()
	}
}

func (h HostFuncs) OpenLink(url string) {
	if h.OpenLinkFunc != nil {
		h.OpenLinkFunc(url)
	}
}

func (h HostFuncs) SaveImage(data []byte, ext string) (string, error) {
	if h.SaveImageFunc != nil {
		return h.SaveImageFunc(data, ext)
	}
	return "", errHostSaveImageUnavailable
}

func (h HostFuncs) DropFiles(paths []string) {
	if h.DropFilesFunc != nil {
		h.DropFilesFunc(paths)
	}
}

func (h HostFuncs) Preview(kind PreviewKind, payload any) {
	if h.PreviewFunc != nil {
		h.PreviewFunc(kind, payload)
	}
}

type hostCallbacks struct {
	invalidate func()
	openLink   func(string)
	saveImage  func([]byte, string) (string, error)
	dropFiles  func([]string)
	preview    func(PreviewKind, any)
}

func callbacksFromHost(h Host) hostCallbacks {
	if h == nil {
		return hostCallbacks{}
	}
	switch v := h.(type) {
	case HostFuncs:
		return hostCallbacks{
			invalidate: v.InvalidateFunc,
			openLink:   v.OpenLinkFunc,
			saveImage:  v.SaveImageFunc,
			dropFiles:  v.DropFilesFunc,
			preview:    v.PreviewFunc,
		}
	case *HostFuncs:
		if v == nil {
			return hostCallbacks{}
		}
		return hostCallbacks{
			invalidate: v.InvalidateFunc,
			openLink:   v.OpenLinkFunc,
			saveImage:  v.SaveImageFunc,
			dropFiles:  v.DropFilesFunc,
			preview:    v.PreviewFunc,
		}
	default:
		return hostCallbacks{
			invalidate: h.Invalidate,
			openLink:   h.OpenLink,
			saveImage:  h.SaveImage,
			dropFiles:  h.DropFiles,
			preview:    h.Preview,
		}
	}
}

func providerTheme(t Theme) provider.Theme {
	pt := provider.Theme{
		BackgroundOverride:             t.Background,
		PaperOverride:                  t.Paper,
		SlotOverride:                   t.Slot,
		ForegroundOverride:             t.Foreground,
		HeadingOverride:                t.Heading,
		MutedOverride:                  t.Muted,
		MarkerOverride:                 t.Marker,
		AccentOverride:                 t.Accent,
		OnAccentOverride:               t.OnAccent,
		CaretOverride:                  t.Caret,
		SelectionOverride:              t.Selection,
		LinkOverride:                   t.Link,
		LinkHoverOverride:              t.LinkHover,
		MarkBackgroundOverride:         t.MarkBackground,
		BorderOverride:                 t.Border,
		PaperBorderOverride:            t.PaperBorder,
		CardBorderOverride:             t.CardBorder,
		DividerOverride:                t.Divider,
		RowSelectedOverride:            t.RowSelected,
		RowHoverOverride:               t.RowHover,
		SidebarSelectedOverride:        t.SidebarSelected,
		SidebarIconOverride:            t.SidebarIcon,
		SidebarIconActiveOverride:      t.SidebarIconActive,
		SidebarIconQuietOverride:       t.SidebarIconQuiet,
		SidebarTextOverride:            t.SidebarText,
		CodeBackgroundOverride:         t.CodeBackground,
		CodeTextOverride:               t.CodeText,
		CodePanelOverride:              t.CodePanel,
		RuleOverride:                   t.Rule,
		TableRuleOverride:              t.TableRule,
		TableControlBackgroundOverride: t.TableControlBackground,
		TableControlInkOverride:        t.TableControlInk,
		CardRadius:                     t.CardRadius,
		BorderWidth:                    t.BorderWidth,
		HeadingSizesOverride:           t.HeadingSizes,
		HeadingWeightsOverride:         t.HeadingWeights,
	}
	for name, c := range t.CodeTokens {
		if idx, ok := provider.CodeTokenIndex(string(name)); ok {
			pt.CodeTokensOverride[idx] = c
		}
	}
	return pt
}

func providerText(t Text) provider.Text {
	return provider.Text{
		CollapseOverride:               t.Collapse,
		CopiedCodeOverride:             t.CopiedCode,
		CopiedImageOverride:            t.CopiedImage,
		CopiedTableOverride:            t.CopiedTable,
		CopiedTextOverride:             t.CopiedText,
		CopyOverride:                   t.Copy,
		CopyAsMarkdownOverride:         t.CopyAsMarkdown,
		CopyAsPlainTextOverride:        t.CopyAsPlainText,
		CopyLinkAddressOverride:        t.CopyLinkAddress,
		CutOverride:                    t.Cut,
		OpenLinkOverride:               t.OpenLink,
		PasteOverride:                  t.Paste,
		PastePlainTextOverride:         t.PastePlainText,
		SelectAllOverride:              t.SelectAll,
		DocumentLabelOverride:          t.DocumentLabel,
		MissingImageOverride:           t.MissingImage,
		MissingImageNamedOverride:      t.MissingImageNamed,
		AddColumnRightOverride:         t.AddColumnRight,
		AddRowBelowOverride:            t.AddRowBelow,
		AlignCenterOverride:            t.AlignCenter,
		AlignCenterColumnOverride:      t.AlignCenterColumn,
		AlignLeftOverride:              t.AlignLeft,
		AlignLeftColumnOverride:        t.AlignLeftColumn,
		AlignRightOverride:             t.AlignRight,
		AlignRightColumnOverride:       t.AlignRightColumn,
		ChartActionOverride:            t.ChartAction,
		CircularEmbedBlockedOverride:   t.CircularEmbedBlocked,
		CopyBlockActionOverride:        t.CopyBlockAction,
		DeleteColumnOverride:           t.DeleteColumn,
		DeleteRowOverride:              t.DeleteRow,
		DeleteTableOverride:            t.DeleteTable,
		DiagramPreviewActionOverride:   t.DiagramPreviewAction,
		DragBlockOverride:              t.DragBlock,
		FormatMenuOverride:             t.FormatMenu,
		HeadingLevelLabelOverride:      t.HeadingLevelLabel,
		HeadingNavigationOverride:      t.HeadingNavigation,
		ImageLoadingOverride:           t.ImageLoading,
		InsertColumnLeftOverride:       t.InsertColumnLeft,
		InsertColumnRightOverride:      t.InsertColumnRight,
		InsertRowAboveOverride:         t.InsertRowAbove,
		InsertRowBelowOverride:         t.InsertRowBelow,
		LinkSuggestionCloseOverride:    t.LinkSuggestionClose,
		LinkSuggestionCreateOverride:   t.LinkSuggestionCreate,
		LinkSuggestionInsertOverride:   t.LinkSuggestionInsert,
		LinkSuggestionLabelOverride:    t.LinkSuggestionLabel,
		LinkSuggestionMoveOverride:     t.LinkSuggestionMove,
		MathRenderErrorOverride:        t.MathRenderError,
		ParagraphMenuOverride:          t.ParagraphMenu,
		RailOpenSidebarOverride:        t.RailOpenSidebar,
		RailOutlineShownOverride:       t.RailOutlineShown,
		SelectColumnOverride:           t.SelectColumn,
		SelectRowOverride:              t.SelectRow,
		SourceActionOverride:           t.SourceAction,
		TableCellAlignmentOverride:     t.TableCellAlignment,
		TableClearCellsOverride:        t.TableClearCells,
		TableColumnAlignmentOverride:   t.TableColumnAlignment,
		TableInsertHorizontalOverride:  t.TableInsertHorizontal,
		TableInsertVerticalOverride:    t.TableInsertVertical,
		TableMenuOverride:              t.TableMenu,
		TablePreviewActionOverride:     t.TablePreviewAction,
		VimSearchOverride:              t.VimSearch,
		WikiLinkSuggestionsOverride:    t.WikiLinkSuggestions,
		FormatBoldOverride:             t.FormatBold,
		FormatHighlightOverride:        t.FormatHighlight,
		FormatInlineCodeOverride:       t.FormatInlineCode,
		FormatItalicOverride:           t.FormatItalic,
		FormatLinkOverride:             t.FormatLink,
		FormatStrikeOverride:           t.FormatStrike,
		FormatUnderlineOverride:        t.FormatUnderline,
		ImagePreviewTitleOverride:      t.ImagePreviewTitle,
		ImageTooLargeOverride:          t.ImageTooLarge,
		ParagraphBodyOverride:          t.ParagraphBody,
		ParagraphCodeBlockOverride:     t.ParagraphCodeBlock,
		ParagraphHeading1Override:      t.ParagraphHeading1,
		ParagraphHeading2Override:      t.ParagraphHeading2,
		ParagraphHeading3Override:      t.ParagraphHeading3,
		ParagraphHeading4Override:      t.ParagraphHeading4,
		ParagraphHeading5Override:      t.ParagraphHeading5,
		ParagraphHeading6Override:      t.ParagraphHeading6,
		ParagraphMathBlockOverride:     t.ParagraphMathBlock,
		ParagraphOrderedListOverride:   t.ParagraphOrderedList,
		ParagraphQuoteOverride:         t.ParagraphQuote,
		ParagraphRuleOverride:          t.ParagraphRule,
		ParagraphTableOverride:         t.ParagraphTable,
		ParagraphTaskListOverride:      t.ParagraphTaskList,
		ParagraphUnorderedListOverride: t.ParagraphUnorderedList,
	}
}

// coreOptions translates the public option groups to the core's flat Options.
// Theme and Text are mapped to the core provider contract. Unmapped core
// fields (outline/sidebar hooks, Header, Edge and Capabilities) keep their
// zero values here; doc.go tracks them as E3/E4 work.
func coreOptions(opts Options) core.Options {
	b := opts.Behavior
	co := core.Options{
		Theme:                       providerTheme(opts.Theme),
		Text:                        providerText(opts.Text),
		FontSize:                    b.FontSize,
		LineHeight:                  b.LineHeight,
		DisableSmartTypography:      b.DisableSmartTypography,
		SoftBreaksAsSpaces:          b.SoftBreaksAsSpaces,
		PreserveTypedLineBreaks:     b.PreserveTypedLineBreaks,
		VimBlockWalk:                core.VimBlockWalkFromString(string(b.VimBlockWalk)),
		HeadingMarkerReveal:         b.HeadingMarkerReveal,
		CursorFade:                  b.CursorFade,
		SmoothCursor:                b.SmoothCursor,
		HideMouseCursor:             b.HideMouseCursor,
		SmoothPageJumps:             b.SmoothPageJumps,
		SearchMatchPulse:            b.SearchMatchPulse,
		VimYankFlash:                b.VimYankFlash,
		Font:                        b.Font,
		MonoFont:                    b.MonoFont,
		HeadingFont:                 b.HeadingFont,
		BodyWeight:                  b.BodyWeight,
		MonoWeight:                  b.MonoWeight,
		HeadingWeightH12:            b.HeadingWeightH12,
		HeadingWeightH36:            b.HeadingWeightH36,
		MaxWidth:                    b.MaxWidth,
		PadX:                        b.PadX,
		TopInset:                    b.TopInset,
		HideFrontmatter:             b.HideFrontmatter,
		SourceFilter:                b.SourceFilter,
		Code:                        b.Code,
		OnChange:                    b.OnChange,
		OnClose:                     b.OnClose,
		OnCopied:                    b.OnCopied,
		MainRadius:                  opts.Theme.Radius,
		Placeholder:                 opts.Text.Placeholder,
		Label:                       opts.Text.Label,
		BaseDir:                     opts.Assets.BaseDir,
		AssetRoot:                   opts.Assets.AssetRoot,
		ResolveImage:                opts.Assets.ResolveImage,
		ReadClipboard:               opts.Assets.ReadClipboard,
		WriteClipboard:              opts.Assets.WriteClipboard,
		FileKindResolver:            opts.Assets.FileKindResolver,
		Wikilinks:                   opts.Links.Wikilinks,
		CurrentPath:                 opts.Links.CurrentPath,
		LinkContext:                 opts.Links.LinkContext,
		LinkRevision:                opts.Links.LinkRevision,
		LinkNavigates:               opts.Links.LinkNavigates,
		WikiLinkSuggestions:         opts.Links.WikiLinkSuggestions,
		WikiLinkSuggestionThumbnail: opts.Links.WikiLinkSuggestionThumbnail,
		WikiLinkCreateNote:          opts.Links.WikiLinkCreateNote,
		OnWikiLinkHover:             opts.Links.OnWikiLinkHover,
		ResolveWikiEmbed:            opts.Links.ResolveWikiEmbed,
		WikiLinkProvider:            opts.Links.WikiLinkProvider,
		LinkResolver:                opts.Links.LinkResolver,
		SuggestionRanker:            opts.Links.SuggestionRanker,
	}
	if opts.Assets.ImageCache != nil {
		co.ImageCacheStore = opts.Assets.ImageCache
	}
	if opts.Assets.LocalFiles != nil {
		co.ImageLocalFiles = opts.Assets.LocalFiles
	}

	host := callbacksFromHost(opts.Host)
	co.Invalidate = host.invalidate
	co.OnLink = host.openLink
	co.SaveImage = host.saveImage
	co.OnDropFiles = host.dropFiles
	if host.preview != nil {
		preview := host.preview
		co.OnImagePreview = func(pathOrURL string) {
			preview(PreviewImage, pathOrURL)
		}
		co.OnDiagramPreview = func(source string, result diagrams.Result) {
			p := DiagramPreview{
				Source: source,
				Width:  result.Width,
				Height: result.Height,
				Shapes: result.Shapes,
			}
			if len(result.Labels) > 0 {
				p.Labels = make([]DiagramLabel, len(result.Labels))
				for i, label := range result.Labels {
					p.Labels[i] = DiagramLabel{
						X:      label.X,
						Y:      label.Y,
						Size:   label.Size,
						Bold:   label.Bold,
						Color:  label.Color,
						Anchor: label.Anchor,
						Text:   label.Text,
					}
				}
			}
			preview(PreviewDiagram, p)
		}
		co.OnTablePreview = func(snapshot core.TableSnapshot) {
			preview(PreviewTable, tablePreviewFromCore(snapshot))
		}
	}
	return co
}

func tablePreviewFromCore(snapshot core.TableSnapshot) TablePreview {
	out := TablePreview{
		Cells:      snapshot.Cells,
		HeaderRows: snapshot.HeaderRows,
	}
	if len(snapshot.Alignments) > 0 {
		out.Alignments = make([]Alignment, len(snapshot.Alignments))
		for i, a := range snapshot.Alignments {
			switch a {
			case tablemodel.AlignmentLeft:
				out.Alignments[i] = AlignmentLeft
			case tablemodel.AlignmentCenter:
				out.Alignments[i] = AlignmentCenter
			case tablemodel.AlignmentRight:
				out.Alignments[i] = AlignmentRight
			default:
				out.Alignments[i] = AlignmentNone
			}
		}
	}
	return out
}
