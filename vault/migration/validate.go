package migration

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/wheregrassdreams/tarn/document/frontmatter"
)

func ValidateSymbol(sym Symbol) error {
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

func ValidateNewName(name string) error {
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

func VerifyCandidate(src []byte, key, want string) error {
	doc, err := frontmatter.ParseScalarFields(src)
	if err != nil {
		return fmt.Errorf("%w: post-splice frontmatter does not parse: %v", ErrUnsafeValue, err)
	}
	if doc.Duplicates[key] > 1 {
		return ErrDuplicateKey
	}
	field, ok := doc.First(key)
	if !ok || !field.Ranged {
		return fmt.Errorf("%w: post-splice value is not a rewritable scalar", ErrUnsafeValue)
	}
	if field.Value != want {
		return fmt.Errorf("%w: post-splice value reads back as %q", ErrUnsafeValue, field.Value)
	}
	return nil
}
