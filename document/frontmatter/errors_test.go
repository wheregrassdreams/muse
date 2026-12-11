package frontmatter

import (
	"errors"
	"testing"
)

func TestErrorsCarryStableCodeAndMessage(t *testing.T) {
	_, err := Set("# no frontmatter\n", "", "value")
	var fe *Error
	if !errors.As(err, &fe) || fe.Code != ErrorKeyEmpty || fe.Message == "" || err.Error() != fe.Message {
		t.Fatalf("empty key error = %#v (%v)", fe, err)
	}

	parsed := Parse("---\nkey: [unterminated\n---\n")
	if !errors.As(parsed.Err, &fe) || fe.Code != ErrorYAMLParse {
		t.Fatalf("yaml error = %#v (%v)", fe, parsed.Err)
	}
}
