package symbols

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
)

const DefaultRegistryPath = ".muse/symbols.json"

// Declaration is one registry entry: the presentation metadata for a symbol and
// the byte range of the entry's name in the registry file.
type Declaration struct {
	Symbol Symbol
	Icon   string
	Label  string
	Path   string
	Range  Range
}

type Registry interface {
	Lookup(sym Symbol) (Declaration, bool)
}

// FileRegistry reads the vault's registry file:
//
//	{"types": {"Note": {"icon": "note", "label": "Note"}}}
//
// The file is optional; a missing one means every symbol falls back to its
// frontmatter occurrences for definition.
type FileRegistry struct {
	declarations map[string]Declaration
}

func NewFileRegistry(fsys FS, file string) (*FileRegistry, error) {
	r := &FileRegistry{declarations: make(map[string]Declaration)}
	data, err := fsys.ReadFile(file)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return r, nil
		}
		return nil, err
	}
	if err := r.load(file, data); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *FileRegistry) Lookup(sym Symbol) (Declaration, bool) {
	decl, ok := r.declarations[declarationKey(sym.Kind, sym.Name)]
	return decl, ok
}

func declarationKey(kind Kind, name string) string {
	return fmt.Sprintf("%d\x00%s", uint8(kind), name)
}

func (r *FileRegistry) load(file string, data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	open, err := dec.Token()
	if err != nil {
		return fmt.Errorf("%w: %s: %v", ErrCorruptRegistry, file, err)
	}
	if delim, ok := open.(json.Delim); !ok || delim != '{' {
		return fmt.Errorf("%w: %s: root is not an object", ErrCorruptRegistry, file)
	}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return fmt.Errorf("%w: %s: %v", ErrCorruptRegistry, file, err)
		}
		section, _ := tok.(string)
		if section != "types" {
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return fmt.Errorf("%w: %s: %v", ErrCorruptRegistry, file, err)
			}
			continue
		}
		if err := r.loadTypes(file, data, dec); err != nil {
			return err
		}
	}
	return nil
}

func (r *FileRegistry) loadTypes(file string, data []byte, dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("%w: %s: %v", ErrCorruptRegistry, file, err)
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return fmt.Errorf("%w: %s: types is not an object", ErrCorruptRegistry, file)
	}
	for dec.More() {
		before := dec.InputOffset()
		tok, err := dec.Token()
		if err != nil {
			return fmt.Errorf("%w: %s: %v", ErrCorruptRegistry, file, err)
		}
		name, ok := tok.(string)
		if !ok {
			return fmt.Errorf("%w: %s: type key is not a string", ErrCorruptRegistry, file)
		}
		after := dec.InputOffset()
		var meta struct {
			Icon  string `json:"icon"`
			Label string `json:"label"`
		}
		if err := dec.Decode(&meta); err != nil {
			return fmt.Errorf("%w: %s: %v", ErrCorruptRegistry, file, err)
		}
		start, end := jsonKeyRange(data, before, after)
		sym := Symbol{Kind: Type, Name: name}
		r.declarations[declarationKey(Type, name)] = Declaration{
			Symbol: sym, Icon: meta.Icon, Label: meta.Label, Path: file,
			Range: Range{Start: start, End: end},
		}
	}
	if _, err := dec.Token(); err != nil {
		return fmt.Errorf("%w: %s: %v", ErrCorruptRegistry, file, err)
	}
	return nil
}

// jsonKeyRange trims the decoder's offset range down to the key's content,
// excluding quotes and surrounding whitespace.
func jsonKeyRange(data []byte, before, after int64) (int, int) {
	start, end := int(before), int(after)
	for start < end && (data[start] == ' ' || data[start] == '\t' || data[start] == '\n' || data[start] == '\r') {
		start++
	}
	if start < end && data[start] == '"' {
		start++
	}
	if end > start && data[end-1] == '"' {
		end--
	}
	return start, end
}
