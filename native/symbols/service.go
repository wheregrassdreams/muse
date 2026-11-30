package symbols

import (
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// DefaultJournalDir lives inside the vault so a rename can be recovered on any
// machine that opens the same vault.
const DefaultJournalDir = ".muse/migrations"

type Options struct {
	FS       FS
	Index    Index
	Registry Registry
	// JournalDir is vault-relative; empty means DefaultJournalDir.
	JournalDir string
}

type Service struct {
	fs         FS
	index      Index
	registry   Registry
	journalDir string
}

func New(opts Options) (*Service, error) {
	if opts.FS == nil {
		return nil, errors.New("symbols: FS is required")
	}
	if opts.Index == nil {
		return nil, errors.New("symbols: Index is required")
	}
	journalDir := opts.JournalDir
	if journalDir == "" {
		journalDir = DefaultJournalDir
	}
	journalDir = path.Clean(journalDir)
	if journalDir == "." || path.IsAbs(journalDir) || journalDir == ".." || strings.HasPrefix(journalDir, "../") {
		return nil, fmt.Errorf("symbols: invalid journal directory %q", opts.JournalDir)
	}
	return &Service{fs: opts.FS, index: opts.Index, registry: opts.Registry, journalDir: journalDir}, nil
}

// documents returns a clean, deduplicated, sorted view of the index.
func (s *Service) documents() []string {
	raw := s.index.Documents()
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		clean := path.Clean(strings.TrimSpace(p))
		if clean == "" || clean == "." || seen[clean] {
			continue
		}
		seen[clean] = true
		out = append(out, clean)
	}
	sort.Strings(out)
	return out
}

func validateSymbol(sym Symbol) error {
	if !sym.Kind.supported() {
		return fmt.Errorf("%w: %s", ErrUnsupportedKind, sym.Kind)
	}
	if sym.Name == "" || strings.TrimSpace(sym.Name) != sym.Name {
		return fmt.Errorf("%w: name must be non-empty and have no leading/trailing space", ErrInvalidSymbol)
	}
	if !utf8.ValidString(sym.Name) || strings.ContainsAny(sym.Name, "\r\n\t") {
		return fmt.Errorf("%w: name contains invalid characters", ErrInvalidSymbol)
	}
	return nil
}

func validateNewName(name string) error {
	if name == "" || strings.TrimSpace(name) != name {
		return fmt.Errorf("%w: new name must be non-empty and have no leading/trailing space", ErrInvalidSymbol)
	}
	if !utf8.ValidString(name) {
		return fmt.Errorf("%w: new name is not valid UTF-8", ErrInvalidSymbol)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return fmt.Errorf("%w: new name contains a control character", ErrInvalidSymbol)
		}
	}
	return nil
}

// References lists every note the index says carries the symbol, with the byte
// range of the authored value. Notes whose frontmatter cannot be parsed or no
// longer agrees with the index are omitted; Diagnostics reports those.
func (s *Service) References(sym Symbol) ([]Location, error) {
	if err := validateSymbol(sym); err != nil {
		return nil, err
	}
	key := sym.Kind.frontmatterKey()
	var locations []Location
	for _, p := range s.documents() {
		if s.index.Type(p) != sym.Name {
			continue
		}
		src, err := s.fs.ReadFile(p)
		if err != nil {
			return nil, &FileError{Path: p, Err: err}
		}
		doc, err := parseFrontmatter(src)
		if err != nil || doc.Duplicates[key] > 1 {
			continue
		}
		field, ok := doc.first(key)
		if !ok || field.Null || !field.Ranged || field.Value != sym.Name {
			continue
		}
		locations = append(locations, Location{Path: p, Range: Range{Start: field.Start, End: field.End}})
	}
	sort.Slice(locations, func(i, j int) bool {
		if locations[i].Path != locations[j].Path {
			return locations[i].Path < locations[j].Path
		}
		return locations[i].Range.Start < locations[j].Range.Start
	})
	return locations, nil
}

// Definition is what "go to declaration" means for a semantic value: the
// registry entry when one exists, otherwise the frontmatter occurrences
// themselves.
type Definition struct {
	Symbol    Symbol
	Label     string
	Icon      string
	Declared  bool
	Locations []Location
}

func (s *Service) Definition(sym Symbol) (Definition, error) {
	if err := validateSymbol(sym); err != nil {
		return Definition{}, err
	}
	def := Definition{Symbol: sym, Label: sym.Name}
	if s.registry != nil {
		if decl, ok := s.registry.Lookup(sym); ok {
			def.Icon, def.Declared = decl.Icon, true
			if decl.Label != "" {
				def.Label = decl.Label
			}
			if decl.Path != "" {
				def.Locations = []Location{{Path: decl.Path, Range: decl.Range}}
			}
			return def, nil
		}
	}
	locations, err := s.References(sym)
	if err != nil {
		return def, err
	}
	def.Locations = locations
	return def, nil
}

// Diagnostic codes are stable enough for the app to map to messages.
const (
	DiagnosticReadError     = "read-error"
	DiagnosticNoFrontmatter = "missing-frontmatter"
	DiagnosticUnparseable   = "unparseable-frontmatter"
	DiagnosticMissingType   = "missing-type"
	DiagnosticDuplicateKey  = "duplicate-key"
	DiagnosticStaleIndex    = "stale-index"
	DiagnosticDanglingLink  = "dangling-link"
)

type Diagnostic struct {
	Path    string `json:"path"`
	Range   Range  `json:"range"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Diagnostics is intentionally cheap and read-only: it never repairs anything.
func (s *Service) Diagnostics() ([]Diagnostic, error) {
	docs := s.documents()
	known := make(map[string]bool, len(docs))
	for _, p := range docs {
		known[path.Clean(p)] = true
	}
	linkIndex, hasLinks := s.index.(LinkIndex)

	var out []Diagnostic
	for _, p := range docs {
		src, err := s.fs.ReadFile(p)
		if err != nil {
			out = append(out, Diagnostic{Path: p, Code: DiagnosticReadError, Message: err.Error()})
			continue
		}
		doc, err := parseFrontmatter(src)
		if err != nil {
			code := DiagnosticUnparseable
			if errors.Is(err, errNoFrontmatter) {
				code = DiagnosticNoFrontmatter
			}
			out = append(out, Diagnostic{Path: p, Code: code, Message: err.Error()})
			continue
		}
		for key, count := range doc.Duplicates {
			if count > 1 {
				out = append(out, Diagnostic{Path: p, Code: DiagnosticDuplicateKey, Message: fmt.Sprintf("duplicate key %q (%d times)", key, count)})
			}
		}
		field, ok := doc.first("type")
		switch {
		case !ok || field.Null:
			out = append(out, Diagnostic{Path: p, Code: DiagnosticMissingType, Message: "note has no type"})
		case field.Value == "":
			out = append(out, Diagnostic{Path: p, Code: DiagnosticMissingType, Message: "note has an empty type"})
		default:
			if indexed := s.index.Type(p); indexed != "" && indexed != field.Value {
				out = append(out, Diagnostic{
					Path:    p,
					Range:   Range{Start: field.Start, End: field.End},
					Code:    DiagnosticStaleIndex,
					Message: fmt.Sprintf("index has type %q, frontmatter has %q", indexed, field.Value),
				})
			}
		}
		if hasLinks {
			for _, target := range linkIndex.Links(p) {
				target = strings.TrimSpace(target)
				if target == "" {
					continue
				}
				if i := strings.IndexAny(target, "#^"); i >= 0 {
					target = target[:i]
				}
				target = path.Clean(target)
				if target == "." || known[target] {
					continue
				}
				out = append(out, Diagnostic{Path: p, Code: DiagnosticDanglingLink, Message: fmt.Sprintf("link target %q is not in the vault", target)})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		if out[i].Code != out[j].Code {
			return out[i].Code < out[j].Code
		}
		return out[i].Range.Start < out[j].Range.Start
	})
	return out, nil
}
