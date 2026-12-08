package migration

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"

	"fmt"
	"github.com/wheregrassdreams/tarn/document/frontmatter"
	"io/fs"
	"path"
	"strings"
	"time"
)

const JournalVersion = 1

type MigrationState string

const (
	StatePlanned     MigrationState = "planned"
	StateApplying    MigrationState = "applying"
	StateApplied     MigrationState = "applied"
	StateRollingBack MigrationState = "rolling-back"
	StateRolledBack  MigrationState = "rolled-back"
	StateUndone      MigrationState = "undone"
	StateFailed      MigrationState = "failed"
)

type FileState string

const (
	FilePending FileState = "pending"
	FileApplied FileState = "applied"
)

// FileRecord is the durable half of a FileEdit. OldContent is the full old file,
// base64-encoded, so undo and rollback can restore exact bytes rather than
// re-rendering a guess.
type FileRecord struct {
	Path       string    `json:"path"`
	Offset     int       `json:"offset"`
	Old        string    `json:"old"`
	New        string    `json:"new"`
	OldHash    string    `json:"oldHash"`
	NewHash    string    `json:"newHash,omitempty"`
	OldContent string    `json:"oldContent"`
	State      FileState `json:"state"`
}

type Migration struct {
	Version   int            `json:"version"`
	ID        string         `json:"id"`
	Symbol    Symbol         `json:"symbol"`
	NewName   string         `json:"newName"`
	State     MigrationState `json:"state"`
	Files     []FileRecord   `json:"files"`
	CreatedAt time.Time      `json:"createdAt"`
	UpdatedAt time.Time      `json:"updatedAt"`
	Error     string         `json:"error,omitempty"`
}

func NewMigrationID() string {
	return time.Now().UTC().Format("20060102T150405.000000000Z") + "-" + strings.ToLower(rand.Text()[:10])
}

func HashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func ValidID(id string) bool {
	if id == "" || len(id) > 128 || id == "." || id == ".." {
		return false
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-', r == '_', r == '.':
		default:
			return false
		}
	}
	return true
}

func (s *Engine) JournalPath(id string) string {
	return path.Join(s.journalDir, id+".json")
}

func (s *Engine) WriteJournal(m *Migration) error {
	m.Version = JournalVersion
	m.UpdatedAt = time.Now().UTC()
	if m.CreatedAt.IsZero() {
		m.CreatedAt = m.UpdatedAt
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := s.fs.MkdirAll(s.journalDir); err != nil {
		return err
	}
	return s.fs.WriteFile(s.JournalPath(m.ID), data)
}

func (s *Engine) ReadJournal(id string) (Migration, error) {
	var m Migration
	if !ValidID(id) {
		return m, fmt.Errorf("%w: invalid id %q", ErrNotFound, id)
	}
	data, err := s.fs.ReadFile(s.JournalPath(id))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return m, fmt.Errorf("%w: %s", ErrNotFound, id)
		}
		return m, err
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return m, fmt.Errorf("%w: %s: %v", ErrCorruptJournal, id, err)
	}
	if m.Version != JournalVersion || m.ID != id {
		return m, fmt.Errorf("%w: %s has an unexpected version or id", ErrCorruptJournal, id)
	}
	return m, nil
}

func (r FileRecord) oldBytes() ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(r.OldContent)
	if err != nil {
		return nil, fmt.Errorf("%w: %s has invalid old content: %v", ErrCorruptJournal, r.Path, err)
	}
	if HashBytes(data) != r.OldHash {
		return nil, fmt.Errorf("%w: %s old content does not match its hash", ErrCorruptJournal, r.Path)
	}
	return data, nil
}

// expectedNewBytes reconstructs what a successful write must look like. Recovery
// uses it when a crash happened after the write but before the journal recorded
// NewHash.
func (r FileRecord) expectedNewBytes() ([]byte, error) {
	old, err := r.oldBytes()
	if err != nil {
		return nil, err
	}
	if r.Offset < 0 || r.Offset+len(r.Old) > len(old) {
		return nil, fmt.Errorf("%w: %s has an out-of-range edit", ErrCorruptJournal, r.Path)
	}
	if string(old[r.Offset:r.Offset+len(r.Old)]) != r.Old {
		return nil, fmt.Errorf("%w: %s old bytes do not match the recorded edit", ErrCorruptJournal, r.Path)
	}
	return frontmatter.SpliceBytes(old, r.Offset, r.Offset+len(r.Old), r.New), nil
}

func (r FileRecord) expectedNewHash() (string, error) {
	data, err := r.expectedNewBytes()
	if err != nil {
		return "", err
	}
	return HashBytes(data), nil
}
