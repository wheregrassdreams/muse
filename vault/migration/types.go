// Package symbols is a headless language service for the semantic values a
// vault keeps in note frontmatter: `type` today, `status` and `tags` later.
//
// A note is a document, the vault is the workspace, and its YAML frontmatter is
// the header. References come from an index; renames are planned as byte edits
// over the original files and applied as one recoverable transaction.
//
// The package depends only on stdlib and gopkg.in/yaml.v3. It must not import
// the app, nativeui, or any toolkit types so it can run headlessly and later
// become its own module.
//
// Editing is deliberately narrow. Rename replaces only the authored bytes of
// the value (preserving quote style and line endings) and never reserializes the
// YAML, so comments, key order, indentation, and the body survive. Block
// scalars, multiline quoted values, anchored or tagged values, and non-scalar
// values are reported rather than guessed at. A duplicate target key refuses the
// plan; a file whose frontmatter does not parse is skipped and reported.
//
// Applying is a transaction. The journal in .muse/migrations records the old
// bytes and the state before the first write and before every later write. Any
// error or context cancellation restores every file already written. Recovery
// completes the migration only when every intended write is present; otherwise
// it restores every old file. Neither rollback nor undo overwrites a file that
// matches neither the old nor the expected new bytes.
package migration

import (
	"errors"
	"fmt"
)

// Kind is the frontmatter field a symbol lives in. Type is the only kind the
// engine can rewrite today; Tag and Status are reserved so callers and the
// registry schema do not have to change when they arrive.
type Kind uint8

const (
	// Type is the frontmatter `type` scalar.
	Type Kind = iota + 1
	// Tag is the frontmatter `tags` sequence. Not implemented: a sequence needs
	// per-item ranges, not one scalar per key.
	Tag
	// Status is the frontmatter `status` scalar. Reserved.
	Status
)

func (k Kind) String() string {
	switch k {
	case Type:
		return "type"
	case Tag:
		return "tag"
	case Status:
		return "status"
	default:
		return fmt.Sprintf("kind(%d)", uint8(k))
	}
}

// frontmatterKey is the authored top-level key for the kind. Future list-valued
// kinds (Tag) need a different edit model, not just another key.
func (k Kind) FrontmatterKey() string {
	switch k {
	case Type:
		return "type"
	case Status:
		return "status"
	case Tag:
		return "tags"
	default:
		return ""
	}
}

func (k Kind) supported() bool { return k == Type }

// Symbol is one semantic value: `type: Note` is Symbol{Kind: Type, Name: "Note"}.
type Symbol struct {
	Kind Kind   `json:"kind"`
	Name string `json:"name"`
}

// Range is a half-open byte range [Start, End) into the file's original bytes.
// For a quoted scalar it covers the content inside the quotes, so a slice of
// the source yields the value rather than the YAML punctuation.
type Range struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// Location is one place a symbol's value appears.
type Location struct {
	Path  string `json:"path"`
	Range Range  `json:"range"`
}

// FS is everything the engine needs from a vault. WriteFile must publish
// atomically (temp file plus rename); Apply relies on a failed write leaving the
// old file untouched. Paths are vault-relative and slash-separated. List
// returns the base names in dir.
type FS interface {
	ReadFile(path string) ([]byte, error)
	WriteFile(path string, data []byte) error
	Remove(path string) error
	List(dir string) ([]string, error)
	MkdirAll(dir string) error
}

// Index is the vault's document index. Type returns the frontmatter `type`
// value of a note, or "" when the note has none or is not indexed.
type Index interface {
	Documents() []string
	Type(path string) string
}

// LinkIndex is an optional capability. Diagnostics reports links whose target
// is not a known document when the index can list them; targets are
// vault-relative paths.
type LinkIndex interface {
	Links(path string) []string
}

// FileEdit replaces the bytes at Offset with Old and expects New. The offset and
// Old are checked against the file at apply time; BeforeHash additionally catches
// edits outside the scalar.
type FileEdit struct {
	Path       string `json:"path"`
	Offset     int    `json:"offset"`
	Old        string `json:"old"`
	New        string `json:"new"`
	BeforeHash string `json:"beforeHash"`
}

// FileIssue explains why a reference was skipped instead of edited. A file the
// engine cannot parse is never rewritten.
type FileIssue struct {
	Path string `json:"path"`
	Err  error  `json:"-"`
}

func (i FileIssue) Error() string {
	if i.Err == nil {
		return i.Path
	}
	return i.Path + ": " + i.Err.Error()
}

// WorkspaceEdit is a rename plan. Applying it is the only step that writes.
type WorkspaceEdit struct {
	ID      string      `json:"id"`
	Symbol  Symbol      `json:"symbol"`
	NewName string      `json:"newName"`
	Files   []FileEdit  `json:"files"`
	Skipped []FileIssue `json:"-"`
}

// Err... values are sentinels for callers; per-file failures wrap them in
// FileError so errors.Is and errors.As both work.
var (
	ErrInvalidSymbol   = errors.New("symbols: invalid symbol")
	ErrUnsupportedKind = errors.New("symbols: unsupported symbol kind")
	ErrNoReferences    = errors.New("symbols: no references to rename")
	ErrNoChange        = errors.New("symbols: new name equals the old name")
	ErrNoFiles         = errors.New("symbols: workspace edit has no files")
	ErrDuplicateKey    = errors.New("symbols: duplicate frontmatter key")
	ErrUnsupported     = errors.New("symbols: unsupported frontmatter value")
	ErrUnsafeValue     = errors.New("symbols: value cannot be written safely")
	ErrConflict        = errors.New("symbols: file changed since the plan was made")
	ErrNotFound        = errors.New("symbols: migration not found")
	ErrNotApplied      = errors.New("symbols: migration is not applied")
	ErrMigrationExists = errors.New("symbols: migration already exists")
	ErrCorruptJournal  = errors.New("symbols: corrupt migration journal")
	ErrCorruptRegistry = errors.New("symbols: corrupt symbol registry")
)

// FileError attaches a path to a sentinel without losing errors.Is.
type FileError struct {
	Path string
	Err  error
}

func (e *FileError) Error() string { return e.Path + ": " + e.Err.Error() }
func (e *FileError) Unwrap() error { return e.Err }
