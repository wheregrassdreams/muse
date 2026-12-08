// Package types owns backend-neutral file classification, parser selection,
// and editability policy. The composition root binds each type to a concrete
// document surface.
//
// This is the plugin seam: registering a Type is what makes a new kind of
// file openable in Muse. Markdown and plain text are built in, and any
// extension not known to be binary falls back to plain text, so a .txt,
// .log, .csv or .conf opens and is editable the same way Markdown is.
package types

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// Parser identifies a parsing strategy without coupling the registry to a
// document representation or rendering backend.
type Parser string

const (
	MarkdownParser Parser = "markdown"
	TextParser     Parser = "text"
)

// Surface is the document surface a type opens in. The composition root binds
// a type to one surface; a feature never decides for itself that a file is a
// picture or a note.
type Surface string

const (
	// NoteSurface is the writable Markdown or plain-text page.
	NoteSurface Surface = "note"
	// MediaSurface is a media document: the page presents the file's own
	// content and the preview overlay offers the close look. Pictures are the
	// first member; video and audio join the same type without a rename.
	MediaSurface Surface = "media"
)

// Type is one kind of openable document.
type Type struct {
	// ID is a stable identifier, such as "markdown" or "media".
	ID string
	// Name is the name shown to the user.
	Name string
	// Category is the flat coarse classification that drives defaults such as
	// the mark icon, preview strategy and indexing behaviour. The zero value
	// means unspecified.
	Category Category
	// Extensions are the suffixes this type claims, lowercase and with
	// the leading dot.
	Extensions []string
	// Parser selects the parser the composition root binds to this type. A
	// media type has no text parser.
	Parser Parser
	// Editable reports whether the type can be edited and written back.
	Editable bool
	// Surface is the surface the composition root opens for this type.
	Surface Surface
	// Icon is the registered icon mark the type wears in tabs, pickers and
	// headers. It is an icon id, not a path, so every surface draws the same
	// shape.
	Icon string
	// Previewable reports whether the type has a close-look overlay of its
	// own (a picture's zoom/pan/fit overlay).
	Previewable bool
	// Embeddable reports whether a note can link or embed the type.
	Embeddable bool
}

// Unknown is the empty type object returned when a path names no file type the
// registry knows: a known-binary format no type claims, an empty path, or a
// directory. It is a read-only sentinel and is deliberately not registered, so
// it never appears in Types, Lookup or EditableExtensions. Every path lookup
// returns a non-nil object, and Unknown is what lets callers stop writing
// extension switches and nil checks.
var Unknown = &Type{
	ID:       "unknown",
	Name:     "File",
	Category: CategoryData,
	Icon:     "file",
}

// PreviewKind is the coarse preview strategy a type asks the UI to draw. It is
// derived from Category and Previewable instead of stored on Type, so adding a
// preview strategy never changes the registration surface.
type PreviewKind uint8

const (
	// PreviewNone means the type has no close-look presentation of its own.
	PreviewNone PreviewKind = iota
	// PreviewImage is the zoom/pan/fit picture overlay.
	PreviewImage
	// PreviewWaveform is the audio waveform scrubber.
	PreviewWaveform
	// PreviewPlayer is the video player.
	PreviewPlayer
	// PreviewDocument is the paginated or rendered document view.
	PreviewDocument
)

// String returns the stable spelling used by tests and diagnostics.
func (k PreviewKind) String() string {
	switch k {
	case PreviewImage:
		return "image"
	case PreviewWaveform:
		return "waveform"
	case PreviewPlayer:
		return "player"
	case PreviewDocument:
		return "document"
	default:
		return "none"
	}
}

// Is reports whether the type's category is one of categories. It is the
// replacement for comparing Category at each call site. A nil type belongs to
// none of them.
func (t *Type) Is(categories ...Category) bool {
	if t == nil {
		return false
	}
	for _, category := range categories {
		if t.Category == category {
			return true
		}
	}
	return false
}

// IsMedia reports whether the type opens on the media surface: the page shows
// the file's own content rather than the text editor.
func (t *Type) IsMedia() bool { return t != nil && t.Surface == MediaSurface }

// IsUnknown reports whether the type is the empty object. A nil type is
// treated as unknown so a lookup that forgot the empty-object entry still
// answers the predicate rather than panicking.
func (t *Type) IsUnknown() bool { return t == nil || t.ID == Unknown.ID }

// CanEdit reports whether the type can be edited and written back.
func (t *Type) CanEdit() bool { return t != nil && t.Editable }

// IndexesText reports whether the type's content takes part in full-text
// indexing. Binary categories stay out.
func (t *Type) IndexesText() bool { return t.Is(CategoryText) }

// Preview returns the close-look strategy for the type. Category chooses the
// strategy; data only previews as a document when the type declares
// Previewable, so an unclaimed file stays without a preview.
func (t *Type) Preview() PreviewKind {
	if t == nil {
		return PreviewNone
	}
	switch t.Category {
	case CategoryImage:
		return PreviewImage
	case CategoryAudio:
		return PreviewWaveform
	case CategoryVideo:
		return PreviewPlayer
	case CategoryData:
		if t.Previewable {
			return PreviewDocument
		}
	}
	return PreviewNone
}

// Registry resolves extensions and paths to a Type.
type Registry struct {
	byExt map[string]*Type
	text  *Type // the fallback for unknown but non-binary extensions
	list  []*Type
}

// NewRegistry returns a registry with the built-in types registered.
func NewRegistry() *Registry {
	r := &Registry{byExt: map[string]*Type{}}

	r.Register(&Type{
		ID:         "markdown",
		Name:       "Markdown",
		Category:   CategoryText,
		Extensions: []string{".md", ".markdown", ".mdx", ".mdown", ".mkd"},
		Parser:     MarkdownParser,
		Editable:   true,
		Surface:    NoteSurface,
		Icon:       "wiki-note",
		// A note can be embedded in another note and is not previewed in a
		// close-look overlay: the page is already the reading surface.
		Embeddable: true,
	})

	r.Register(&Type{
		ID:       "text",
		Name:     "Plain text",
		Category: CategoryText,
		Extensions: []string{
			".txt", ".text", ".log", ".csv", ".tsv", ".ini", ".conf", ".cfg", ".env", ".yaml", ".yml", ".toml", ".json",
			".jsonc", ".json5", ".go", ".rs", ".py", ".rb", ".php", ".java", ".kt", ".kts", ".c", ".h", ".cc", ".cpp", ".cxx", ".hpp", ".m", ".mm", ".swift",
			".js", ".jsx", ".ts", ".tsx", ".css", ".scss", ".sass", ".less", ".html", ".htm", ".xml", ".sh", ".bash", ".zsh", ".fish", ".ps1", ".bat", ".cmd",
			".sql", ".graphql", ".gql", ".proto", ".vue", ".svelte", ".astro", ".tex", ".bib", ".org", ".rst", ".adoc", ".properties", ".mod", ".sum", ".gradle", ".mk", ".cmake", ".plist", ".diff", ".patch",
		},
		Parser:   TextParser,
		Editable: true,
		Surface:  NoteSurface,
		Icon:     "wiki-note",
	})

	// Query is a note whose frontmatter holds a search expression. It claims no
	// extension: a query document is an ordinary Markdown note, and the type is
	// only how the collection model recognises it.
	r.Register(&Type{
		ID:       "query",
		Name:     "Query",
		Category: CategoryText,
		Parser:   MarkdownParser,
		Editable: true,
		Surface:  NoteSurface,
		Icon:     "search",
	})

	// Media is the document type for files whose page is their own content.
	// Pictures are the first member; the ID is deliberately broader than the
	// current surface so video and audio can join without renaming the type.
	r.Register(&Type{
		ID:          "media",
		Name:        "Media",
		Category:    CategoryImage,
		Extensions:  ImageExtensions(),
		Editable:    false,
		Surface:     MediaSurface,
		Icon:        "wiki-image",
		Previewable: true,
		Embeddable:  true,
	})

	r.text = r.byExt[".txt"]
	return r
}

// Register adds or replaces a type. Later registrations win, which is how a
// plugin overrides a built-in.
func (r *Registry) Register(t *Type) {
	if t == nil || t.ID == "" {
		return
	}
	// A plugin that names no surface gets the note surface: the text editor is
	// the default document presentation, and a media surface is opt-in.
	if t.Surface == "" {
		t.Surface = NoteSurface
	}
	replaced := false
	for i, e := range r.list {
		if e.ID == t.ID {
			r.list[i] = t
			replaced = true
			break
		}
	}
	if !replaced {
		r.list = append(r.list, t)
	}
	for _, ext := range t.Extensions {
		r.byExt[strings.ToLower(ext)] = t
	}
}

// Types returns the registered types, ordered by name.
func (r *Registry) Types() []*Type {
	out := append([]*Type(nil), r.list...)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ByID resolves a stable type identifier, such as "markdown" or "media".
// Registration order does not matter here; a later registration that replaced
// a built-in wins because the registry list holds the replacement.
func (r *Registry) ByID(id string) (*Type, bool) {
	if r == nil {
		return nil, false
	}
	for _, t := range r.list {
		if t.ID == id {
			return t, true
		}
	}
	return nil, false
}

// Lookup resolves a file extension to a type. An unknown extension still
// resolves to plain text unless it is a known binary, so any text-editable
// file opens rather than being refused. A registered binary format wins over
// the binary refusal: an image extension resolves to the Media type, whose
// surface is not the text editor.
func (r *Registry) Lookup(ext string) (*Type, bool) {
	ext = strings.ToLower(ext)
	if t, ok := r.byExt[ext]; ok {
		return t, true
	}
	if binaryExts[ext] {
		return nil, false
	}
	return r.text, r.text != nil
}

// IsEditablePath reports whether the path has an explicitly registered,
// editable extension. Unlike Lookup, it does not apply the plain-text
// fallback; callers use it for workspace visibility and file dialogs.
func (r *Registry) IsEditablePath(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	if ext == "" {
		return editableNames[strings.ToLower(filepath.Base(path))]
	}
	t, ok := r.byExt[ext]
	return ok && t.Editable
}

// EditableExtensions returns the explicit editable extensions in registration
// order, with duplicates removed.
func (r *Registry) EditableExtensions() []string {
	seen := make(map[string]bool)
	var extensions []string
	for _, t := range r.list {
		if !t.Editable {
			continue
		}
		for _, ext := range t.Extensions {
			ext = strings.ToLower(ext)
			if !seen[ext] {
				seen[ext] = true
				extensions = append(extensions, strings.TrimPrefix(ext, "."))
			}
		}
	}
	return extensions
}

// Resolve selects a registered type for a path. Parsing and document creation
// are supplied by the composition root using the returned parser identifier.
func (r *Registry) Resolve(path string) (*Type, error) {
	t, ok := r.Lookup(filepath.Ext(path))
	if !ok {
		return nil, fmt.Errorf("doc: %s is not a text document", filepath.Base(path))
	}
	return t, nil
}

// binaryExts are the suffixes that must not be opened as text.
var binaryExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true,
	".ico": true, ".bmp": true, ".tiff": true, ".pdf": true, ".zip": true,
	".gz": true, ".tar": true, ".7z": true, ".rar": true, ".exe": true,
	".dll": true, ".dmg": true, ".app": true, ".so": true, ".dylib": true,
	".mp3": true, ".mp4": true, ".mov": true, ".avi": true, ".wav": true,
	".flac": true, ".ttf": true, ".otf": true, ".woff": true, ".woff2": true,
	".db": true, ".sqlite": true, ".class": true, ".o": true, ".a": true,
}

// imageExtensions mirrors the engine list (the formats the renderer draws as
// pictures): PNG, JPEG, GIF, WebP, BMP, and SVG through the canvas rasterizer,
// plus the ones the vault treats as image documents though no decoder is
// registered yet (TIFF, ICO, AVIF, HEIC, HEIF). It is copied here so document
// production code stays free of the engine; parity test enforces it. The
// document registry and the drop writers share this list, so an embed always
// draws the picture a drop named.
var imageExtensions = []string{
	".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp",
	".tif", ".tiff", ".ico", ".avif", ".heic", ".heif",
	".svg",
}

// IsImagePath reports whether a path is one the app treats as an image: it is
// shown in the tree, opened by the image viewer, and embedded as a picture when
// dropped. Decoding is narrower than this classification: markdown/images
// rasterises PNG, JPEG, GIF, BMP, WebP and SVG only, so an .ico, .tif/.tiff,
// .avif, .heic or .heif card shows the image document's decode-failure state.
func IsImagePath(path string) bool { return isImageFileName(path) }

// ImageExtensions returns the extensions the renderer draws as images.
func ImageExtensions() []string { return append([]string(nil), imageExtensions...) }

// isImageFileName classifies a wiki-embed target by extension. Resolution and
// loading are owned by the host.
func isImageFileName(target string) bool {
	ext := strings.ToLower(filepath.Ext(target))
	for _, candidate := range imageExtensions {
		if ext == candidate {
			return true
		}
	}
	return false
}

var builtins = NewRegistry()

var editableNames = map[string]bool{
	"readme": true, "license": true, "licence": true, "changelog": true,
	"authors": true, "notice": true, "makefile": true, "dockerfile": true,
	"procfile": true, "gemfile": true, "rakefile": true,
}

// IsEditablePath reports whether a path is part of the built-in editable
// file set. Unknown extensions may still be opened through Lookup's text
// fallback, but are not shown as workspace files.
func IsEditablePath(path string) bool { return builtins.IsEditablePath(path) }

// IsMarkdownPath reports whether a path uses the Markdown parser. An empty or
// extensionless path is treated as Markdown because untitled notes and
// README-like files use the rich note surface.
func IsMarkdownPath(path string) bool {
	if path == "" || filepath.Ext(path) == "" {
		return true
	}
	t, err := builtins.Resolve(path)
	return err == nil && t.Parser == MarkdownParser
}

// IsMarkdownDocumentPath reports whether an existing path has a registered
// Markdown extension. Unlike IsMarkdownPath it does not treat an extensionless
// path as Markdown: callers that classify an existing file (icons, backlinks,
// drag-and-drop) must keep README, a directory, or an unknown name a file.
func IsMarkdownDocumentPath(path string) bool {
	t := TypeOfPath(path)
	return t != nil && t.Parser == MarkdownParser
}

// TypeOfPath resolves a path to its registered type, or nil when the path is
// a known-binary format no type claims. It applies the plain-text fallback for
// unknown but text-shaped extensions, exactly as Lookup does.
func TypeOfPath(path string) *Type {
	t, ok := builtins.Lookup(filepath.Ext(path))
	if !ok {
		return nil
	}
	return t
}

// ForPath resolves a path to its type and always returns a non-nil object. An
// empty path or a path ending in a separator names a directory, not a file, so
// it resolves to Unknown. An extension no type claims also resolves to
// Unknown, while an unknown but text-shaped extension keeps Lookup's
// plain-text fallback. TypeOfPath stays the nil-returning entry point for
// callers that must distinguish "no type" from the empty object.
func ForPath(path string) *Type {
	if path == "" || strings.HasSuffix(path, "/") {
		return Unknown
	}
	t, ok := builtins.Lookup(filepath.Ext(path))
	if !ok || t == nil {
		return Unknown
	}
	return t
}

// IsMediaPath reports whether a path opens on the media surface. It is the
// document-type question; IsImagePath stays the engine question (what the
// renderer draws and what a drop embeds).
func IsMediaPath(path string) bool {
	t := TypeOfPath(path)
	return t != nil && t.Surface == MediaSurface
}

// EditableExtensions returns the built-in explicit editable extensions.
func EditableExtensions() []string { return builtins.EditableExtensions() }
