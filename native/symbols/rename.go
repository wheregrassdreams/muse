package symbols

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

var (
	errIndexStale   = errors.New("index type does not match the frontmatter")
	errMissingValue = errors.New("frontmatter has no such key")
)

// Rename plans a workspace edit. It reads every candidate file but writes
// nothing; a file it cannot understand is skipped and reported in Skipped, while
// an ambiguous duplicate key refuses the whole plan because the intended value
// cannot be identified.
func (s *Service) Rename(sym Symbol, newName string) (WorkspaceEdit, error) {
	if err := validateSymbol(sym); err != nil {
		return WorkspaceEdit{}, err
	}
	if err := validateNewName(newName); err != nil {
		return WorkspaceEdit{}, err
	}
	edit := WorkspaceEdit{ID: newMigrationID(), Symbol: sym, NewName: newName}
	if sym.Name == newName {
		return edit, ErrNoChange
	}
	key := sym.Kind.frontmatterKey()

	for _, p := range s.documents() {
		if s.index.Type(p) != sym.Name {
			continue
		}
		src, err := s.fs.ReadFile(p)
		if err != nil {
			edit.Skipped = append(edit.Skipped, FileIssue{Path: p, Err: err})
			continue
		}
		doc, err := parseFrontmatter(src)
		if err != nil {
			edit.Skipped = append(edit.Skipped, FileIssue{Path: p, Err: err})
			continue
		}
		if doc.Duplicates[key] > 1 {
			return edit, &FileError{Path: p, Err: ErrDuplicateKey}
		}
		field, ok := doc.first(key)
		if !ok {
			edit.Skipped = append(edit.Skipped, FileIssue{Path: p, Err: errMissingValue})
			continue
		}
		if field.Null {
			edit.Skipped = append(edit.Skipped, FileIssue{Path: p, Err: fmt.Errorf("%w: empty value", ErrUnsupported)})
			continue
		}
		if !field.Ranged {
			edit.Skipped = append(edit.Skipped, FileIssue{Path: p, Err: fmt.Errorf("%w: %s", ErrUnsupported, field.Reason)})
			continue
		}
		if field.Value != sym.Name {
			edit.Skipped = append(edit.Skipped, FileIssue{Path: p, Err: errIndexStale})
			continue
		}
		newRaw, err := encodeScalar(field.Style, newName)
		if err != nil {
			return edit, &FileError{Path: p, Err: err}
		}
		candidate := spliceBytes(src, field.Start, field.End, newRaw)
		if err := verifyCandidate(candidate, key, newName); err != nil {
			return edit, &FileError{Path: p, Err: err}
		}
		edit.Files = append(edit.Files, FileEdit{
			Path:       p,
			Offset:     field.Start,
			Old:        field.text(src),
			New:        newRaw,
			BeforeHash: hashBytes(src),
		})
	}
	sort.Slice(edit.Files, func(i, j int) bool { return edit.Files[i].Path < edit.Files[j].Path })
	if len(edit.Files) == 0 {
		return edit, ErrNoReferences
	}
	return edit, nil
}

// verifyCandidate re-parses the bytes that would be written. It catches an
// unsafe plain value, broken escaping, or a value that would turn into null.
func verifyCandidate(src []byte, key, want string) error {
	doc, err := parseFrontmatter(src)
	if err != nil {
		return fmt.Errorf("%w: post-splice frontmatter does not parse: %v", ErrUnsafeValue, err)
	}
	if doc.Duplicates[key] > 1 {
		return ErrDuplicateKey
	}
	field, ok := doc.first(key)
	if !ok || !field.Ranged {
		return fmt.Errorf("%w: post-splice value is not a rewritable scalar", ErrUnsafeValue)
	}
	if field.Value != want {
		return fmt.Errorf("%w: post-splice value reads back as %q", ErrUnsafeValue, field.Value)
	}
	return nil
}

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
			return "", fmt.Errorf("%w: %q cannot be a plain YAML scalar", ErrUnsafeValue, value)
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
