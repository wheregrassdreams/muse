package vault

import (
	"context"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/wheregrassdreams/tarn/document/frontmatter"
	"github.com/wheregrassdreams/tarn/vault/migration"
)

var errMissingValue = errors.New("value is missing")

type typeRenamePlanner struct {
	engine   *migration.Engine
	index    migration.Index
	registry Registry
}

func newTypeRenamePlanner(fs migration.FS, index migration.Index, registry Registry, journalDir string) (*typeRenamePlanner, error) {
	if index == nil {
		return nil, errors.New("vault: type rename index is required")
	}
	eng, err := migration.NewEngine(migration.EngineOptions{FS: fs, JournalDir: journalDir})
	if err != nil {
		return nil, err
	}
	return &typeRenamePlanner{engine: eng, index: index, registry: registry}, nil
}

func (e *typeRenamePlanner) Apply(ctx context.Context, edit migration.WorkspaceEdit, opts migration.ApplyOptions) (migration.Migration, error) {
	return e.engine.Apply(ctx, edit, opts)
}

func (e *typeRenamePlanner) Undo(id string) (migration.Migration, error) {
	return e.engine.Undo(id)
}

func (e *typeRenamePlanner) JournalPath(id string) string { return e.engine.JournalPath(id) }
func (e *typeRenamePlanner) ReadJournal(id string) (migration.Migration, error) {
	return e.engine.ReadJournal(id)
}
func (e *typeRenamePlanner) WriteJournal(m *migration.Migration) error {
	return e.engine.WriteJournal(m)
}

func (e *typeRenamePlanner) Recover(ctx context.Context) ([]migration.Recovery, error) {
	return e.engine.Recover(ctx)
}

// documents returns a clean, deduplicated, sorted view of the index.
func (s *typeRenamePlanner) documents() []string {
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

// References lists every note the index says carries the symbol, with the byte
// range of the authored value. Notes whose frontmatter cannot be parsed or no
// longer agrees with the index are omitted; Diagnostics reports those.
func (s *typeRenamePlanner) References(sym migration.Symbol) ([]migration.Location, error) {
	if err := migration.ValidateSymbol(sym); err != nil {
		return nil, err
	}
	key := sym.Kind.FrontmatterKey()
	var locations []migration.Location
	for _, p := range s.documents() {
		if s.index.Type(p) != sym.Name {
			continue
		}
		src, err := s.engine.FS().ReadFile(p)
		if err != nil {
			return nil, &migration.FileError{Path: p, Err: err}
		}
		doc, err := frontmatter.ParseScalarFields(src)
		if err != nil || doc.Duplicates[key] > 1 {
			continue
		}
		field, ok := doc.First(key)
		if !ok || field.Null || !field.Ranged || field.Value != sym.Name {
			continue
		}
		locations = append(locations, migration.Location{Path: p, Range: migration.Range{Start: field.Start, End: field.End}})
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
	Symbol    migration.Symbol
	Label     string
	Icon      string
	Declared  bool
	Locations []migration.Location
}

func (s *typeRenamePlanner) Definition(sym migration.Symbol) (Definition, error) {
	if err := migration.ValidateSymbol(sym); err != nil {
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
				def.Locations = []migration.Location{{Path: decl.Path, Range: decl.Range}}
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
	Path    string          `json:"path"`
	Range   migration.Range `json:"range"`
	Code    string          `json:"code"`
	Message string          `json:"message"`
}

// Diagnostics is intentionally cheap and read-only: it never repairs anything.
func (s *typeRenamePlanner) Diagnostics() ([]Diagnostic, error) {
	docs := s.documents()
	known := make(map[string]bool, len(docs))
	for _, p := range docs {
		known[path.Clean(p)] = true
	}
	linkIndex, hasLinks := s.index.(migration.LinkIndex)

	var out []Diagnostic
	for _, p := range docs {
		src, err := s.engine.FS().ReadFile(p)
		if err != nil {
			out = append(out, Diagnostic{Path: p, Code: DiagnosticReadError, Message: err.Error()})
			continue
		}
		doc, err := frontmatter.ParseScalarFields(src)
		if err != nil {
			code := DiagnosticUnparseable
			if errors.Is(err, frontmatter.ErrNoFrontmatter) {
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
		field, ok := doc.First("type")
		switch {
		case !ok || field.Null:
			out = append(out, Diagnostic{Path: p, Code: DiagnosticMissingType, Message: "note has no type"})
		case field.Value == "":
			out = append(out, Diagnostic{Path: p, Code: DiagnosticMissingType, Message: "note has an empty type"})
		default:
			if indexed := s.index.Type(p); indexed != "" && indexed != field.Value {
				out = append(out, Diagnostic{
					Path:    p,
					Range:   migration.Range{Start: field.Start, End: field.End},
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

// Rename plans a workspace edit. It reads every candidate file but writes
// nothing; a file it cannot understand is skipped and reported in Skipped, while
// an ambiguous duplicate key refuses the whole plan because the intended value
// cannot be identified.
func (s *typeRenamePlanner) Rename(sym migration.Symbol, newName string) (migration.WorkspaceEdit, error) {
	if err := migration.ValidateSymbol(sym); err != nil {
		return migration.WorkspaceEdit{}, err
	}
	if err := migration.ValidateNewName(newName); err != nil {
		return migration.WorkspaceEdit{}, err
	}
	edit := migration.WorkspaceEdit{ID: migration.NewMigrationID(), Symbol: sym, NewName: newName}
	if sym.Name == newName {
		return edit, migration.ErrNoChange
	}
	key := sym.Kind.FrontmatterKey()

	for _, p := range s.documents() {
		if s.index.Type(p) != sym.Name {
			continue
		}
		src, err := s.engine.FS().ReadFile(p)
		if err != nil {
			edit.Skipped = append(edit.Skipped, migration.FileIssue{Path: p, Err: err})
			continue
		}
		doc, err := frontmatter.ParseScalarFields(src)
		if err != nil {
			edit.Skipped = append(edit.Skipped, migration.FileIssue{Path: p, Err: err})
			continue
		}
		if doc.Duplicates[key] > 1 {
			return edit, &migration.FileError{Path: p, Err: migration.ErrDuplicateKey}
		}
		field, ok := doc.First(key)
		if !ok {
			edit.Skipped = append(edit.Skipped, migration.FileIssue{Path: p, Err: errMissingValue})
			continue
		}
		if field.Null {
			edit.Skipped = append(edit.Skipped, migration.FileIssue{Path: p, Err: fmt.Errorf("%w: empty value", migration.ErrUnsupported)})
			continue
		}
		if !field.Ranged {
			edit.Skipped = append(edit.Skipped, migration.FileIssue{Path: p, Err: fmt.Errorf("%w: %s", migration.ErrUnsupported, field.Reason)})
			continue
		}
		if field.Value != sym.Name {
			edit.Skipped = append(edit.Skipped, migration.FileIssue{Path: p, Err: errors.New("index is stale")})
			continue
		}
		newRaw, err := encodeScalar(field.Style, newName)
		if err != nil {
			return edit, &migration.FileError{Path: p, Err: err}
		}
		candidate := frontmatter.SpliceBytes(src, field.Start, field.End, newRaw)
		if err := migration.VerifyCandidate(candidate, key, newName); err != nil {
			return edit, &migration.FileError{Path: p, Err: err}
		}
		edit.Files = append(edit.Files, migration.FileEdit{
			Path:       p,
			Offset:     field.Start,
			Old:        field.Text(src),
			New:        newRaw,
			BeforeHash: migration.HashBytes(src),
		})
	}
	sort.Slice(edit.Files, func(i, j int) bool { return edit.Files[i].Path < edit.Files[j].Path })
	if len(edit.Files) == 0 {
		return edit, migration.ErrNoReferences
	}
	return edit, nil
}

// verifyCandidate re-parses the bytes that would be written. It catches an
// unsafe plain value, broken escaping, or a value that would turn into null.

// encodeScalar writes the new value in the old quoting style. A plain scalar
// that cannot be written plainly is refused rather than silently re-quoted,
// which would change more than the value's bytes.
func encodeScalar(style yaml.Style, value string) (string, error) {
	switch {
	case style&yaml.SingleQuotedStyle != 0:
		return strings.ReplaceAll(value, "'", "''"), nil
	case style&yaml.DoubleQuotedStyle != 0:
		return encodeDoubleQuoted(value), nil
	default:
		if !plainRepresents(value) {
			return "", fmt.Errorf("%w: %q cannot be a plain YAML scalar", migration.ErrUnsafeValue, value)
		}
		return value, nil
	}
}

func encodeDoubleQuoted(value string) string {
	var b strings.Builder
	for _, r := range value {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\u%04X`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

// plainRepresents asks yaml.v3 whether the text round-trips as exactly one
// plain string scalar. This is the conservative answer; quoting is left to the
// author's existing style.
func plainRepresents(value string) bool {
	var root yaml.Node
	if err := yaml.Unmarshal([]byte("value: "+value+"\n"), &root); err != nil {
		return false
	}
	if len(root.Content) == 0 {
		return false
	}
	mapping := root.Content[0]
	if mapping.Kind != yaml.MappingNode || len(mapping.Content) != 2 {
		return false
	}
	scalar := mapping.Content[1]
	return scalar.Kind == yaml.ScalarNode && scalar.Tag == "!!str" &&
		scalar.Style == 0 && scalar.Value == value
}
