package editor

import (
	"image/color"
	"io/fs"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/markdown/diagrams"
	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
	core "github.com/wheregrassdreams/tarn/internal/editor"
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
	// Code makes the document code rather than Markdown, as a .json or a .go
	// file is. Empty means Markdown. File-kind resolution is an E4 follow-up.
	Code string
	// OnChange is called after every change of the source, the user's and the
	// host's. OnClose runs once when Close releases the editor. OnCopied
	// reports what a successful copy put on the clipboard.
	OnChange func()
	OnClose  func()
	OnCopied func(label string)
}

// Theme holds appearance settings.
//
// E1 maps only Radius (the core's MainRadius). The core still reads its
// palette, heading scale and code token colors from the window theme
// (ui.Current().Theme()); injecting a complete Theme is E2. Keeping those
// fields out until they are honored means a caller never sets a color that is
// quietly ignored.
type Theme struct {
	// Radius is the page card's corner radius in DIPs; zero clips square.
	Radius float32
}

// Text holds user-visible strings supplied by the host.
//
// E1 maps Placeholder and Label. The rest of the editor's UI strings still
// come from the global i18n package (E2 will add the Text provider).
type Text struct {
	// Placeholder shows in an empty document.
	Placeholder string
	// Label names the editor to assistive technology.
	Label string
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
}

// Links holds link and wiki-link integration settings.
//
// The fields here map directly to the core's public-signature link hooks.
// WikiLinkSuggestionDetails (needs vault/links.Suggestion) and
// ResolveWikiLink (needs the core's internal link-target state enum) stay in
// the core for now; exposing them as public link contracts is E4.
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
	// its resolution context.
	ResolveWikiEmbed func(currentPath, target string) (path, source string, ok bool)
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

// coreOptions translates the public option groups to the core's flat Options.
// Unmapped core fields (Theme/Text providers, outline/sidebar hooks, Header,
// Edge and Capabilities) keep their zero values here; doc.go tracks them as
// E2/E3/E4 work.
func coreOptions(opts Options) core.Options {
	b := opts.Behavior
	co := core.Options{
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
