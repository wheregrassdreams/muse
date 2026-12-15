// Package copy turns a block into the representations a clipboard can carry.
// It owns no window and no toolkit types, so a block's copy flavours can be
// tested without a frame: a chat wants the picture, an editor the Markdown, a
// sheet the TSV.
package blockcopy

import (
	"errors"
	"slices"
)

// Kind names one representation of a copied thing.
type Kind uint8

const (
	// Plain is text with no markup, the fallback every destination takes.
	Plain Kind = iota
	// Markdown is the source an editor understands.
	Markdown
	// RichText is HTML, for word processors and rich editors.
	RichText
	// TSV is tab-separated cells, for spreadsheets.
	TSV
	// Image is encoded pixels, PNG on the clipboard.
	Image
	// FileURL is a local file, which pastes into the Finder as a file.
	FileURL
)

// MIME types carried with the flavours. The seam between this package and a
// toolkit maps them to platform type names; the names are the portable ones.
const (
	MIMEText     = "text/plain"
	MIMEMarkdown = "text/markdown"
	MIMEHTML     = "text/html"
	MIMETSV      = "text/tab-separated-values"
	MIMEImage    = "image/png"
	MIMEFileURL  = "text/uri-list"
)

func (k Kind) String() string {
	switch k {
	case Plain:
		return "plain"
	case Markdown:
		return "markdown"
	case RichText:
		return "rich-text"
	case TSV:
		return "tsv"
	case Image:
		return "image"
	case FileURL:
		return "file-url"
	default:
		return "unknown"
	}
}

// MIME returns the portable media type of the kind.
func (k Kind) MIME() string {
	switch k {
	case Plain:
		return MIMEText
	case Markdown:
		return MIMEMarkdown
	case RichText:
		return MIMEHTML
	case TSV:
		return MIMETSV
	case Image:
		return MIMEImage
	case FileURL:
		return MIMEFileURL
	default:
		return ""
	}
}

// Flavour is one representation of the same copied thing. A clipboard carries
// several at once and each destination picks the one it understands.
type Flavour struct {
	Kind  Kind
	MIME  string
	Text  string
	Bytes []byte
	Path  string
}

// CopyContext is what the host knows and the block cannot: whether the user
// wants styling, and how a document-relative path becomes an absolute one.
type CopyContext struct {
	// Styled false drops every RichText flavour, the "copy without styling"
	// switch; text flavours stay.
	Styled bool
	// AbsolutePath resolves a path the document links it by to a local path.
	// A nil resolver, or one that reports "", leaves FileURL out.
	AbsolutePath func(rel string) string
}

// DefaultContext is the ordinary copy: styled, with no path resolver.
func DefaultContext() CopyContext { return CopyContext{Styled: true} }

// Copyable is what a block knows about being copied: the flavours it can
// offer, best first, and the text a toast shows.
type Copyable interface {
	Flavours(CopyContext) []Flavour
	CopyLabel() string
}

// Clipboard is the write side of the system clipboard, as the copy path needs
// it. The toolkit adapter turns the flavours into platform representations;
// tests use a fake that records them.
type Clipboard interface {
	Write(flavours []Flavour) error
}

// ErrNothing means the copyable offers no representation, as an empty
// selection does.
var ErrNothing = errors.New("copy: nothing to copy")

// Copy asks c for its flavours and writes them. The context decides styling
// and path resolution; write order is c's order, richest first.
func Copy(clip Clipboard, c Copyable, ctx CopyContext) error {
	if c == nil || clip == nil {
		return ErrNothing
	}
	flavours := c.Flavours(ctx)
	kept := make([]Flavour, 0, len(flavours))
	for _, f := range flavours {
		if f.Text != "" || len(f.Bytes) > 0 || f.Path != "" {
			kept = append(kept, f)
		}
	}
	if len(kept) == 0 {
		return ErrNothing
	}
	return clip.Write(kept)
}

// Narrow keeps only the given kinds, preserving the original order. It is how
// "Copy as Markdown" or "Copy as Plain Text" turns a rich list into one
// flavour; an empty result means the block does not offer that kind.
func Narrow(flavours []Flavour, kinds ...Kind) []Flavour {
	out := make([]Flavour, 0, len(flavours))
	for _, f := range flavours {
		if slices.Contains(kinds, f.Kind) {
			out = append(out, f)
		}
	}
	return out
}

// Offers reports whether the flavours include kind, so a menu shows only the
// items the block can honour.
func Offers(flavours []Flavour, kind Kind) bool {
	for _, f := range flavours {
		if f.Kind == kind {
			return true
		}
	}
	return false
}

// Labeled replaces a copyable's label without touching its flavours, so the
// host can localize what a toast says.
func Labeled(c Copyable, label string) Copyable {
	if c == nil {
		return nil
	}
	return labeled{Copyable: c, label: label}
}

type labeled struct {
	Copyable
	label string
}

func (l labeled) CopyLabel() string { return l.label }

// Fixed returns a copyable that offers exactly flavours under label: the
// narrowed set is already chosen, so asking again changes nothing.
func Fixed(flavours []Flavour, label string) Copyable {
	return labeled{fixed{flavours: flavours}, label}
}

type fixed struct{ flavours []Flavour }

func (f fixed) Flavours(CopyContext) []Flavour { return f.flavours }
func (fixed) CopyLabel() string                { return "" }

// withKind fills a flavour's MIME from its kind, so implementations state the
// kind once and cannot drift from the media type.
func withKind(kind Kind, f Flavour) Flavour {
	f.Kind = kind
	if f.MIME == "" {
		f.MIME = kind.MIME()
	}
	return f
}
