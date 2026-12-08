package document

import (
	"crypto/sha256"
	"encoding/hex"
)

type Revision string

// Record is the durable path-identified note record. This repository does not
// persist a separate stable note ID: moving a note changes its identity and is
// represented as delete plus create. Path may be blank for an untitled note.
// Source is an immutable Go string, so copying a Record does not copy a large
// Markdown buffer.
//
// Record owns only path, source, and revision. Authored properties and metadata
// are obtained from InspectDocument/PropertiesSnapshot; NewRecord deliberately
// does not parse the source, so constructing a record is cheap and never fails
// on malformed frontmatter.
type Record struct {
	Path     string
	Source   string
	Revision Revision
}

func NewRecord(path, source string, revision Revision) Record {
	return Record{Path: path, Source: source, Revision: revision}
}

func (n Record) DirtyComparedTo(saved Revision) bool { return n.Revision != saved }

// RevisionOf computes a disk-conflict fingerprint. Call it at load/save or
// confirmed external-change boundaries, never for each editor transaction.
func RevisionOf(source string) Revision {
	sum := sha256.Sum256([]byte(source))
	return Revision(hex.EncodeToString(sum[:]))
}
