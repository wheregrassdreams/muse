package migration

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

// DefaultJournalDir lives inside the vault so a migration can be recovered on
// any machine that opens the same vault.
const DefaultJournalDir = ".muse/migrations"

type EngineOptions struct {
	FS FS
	// JournalDir is vault-relative; empty means DefaultJournalDir.
	JournalDir string
}

// Engine applies, undoes, and recovers multi-file migrations using an on-disk
// journal. It owns no rename or symbol policy.
type Engine struct {
	fs         FS
	journalDir string
}

func NewEngine(opts EngineOptions) (*Engine, error) {
	if opts.FS == nil {
		return nil, errors.New("migration: FS is required")
	}
	journalDir := opts.JournalDir
	if journalDir == "" {
		journalDir = DefaultJournalDir
	}
	journalDir = path.Clean(journalDir)
	if journalDir == "." || path.IsAbs(journalDir) || journalDir == ".." || strings.HasPrefix(journalDir, "../") {
		return nil, fmt.Errorf("migration: invalid journal directory %q", opts.JournalDir)
	}
	return &Engine{fs: opts.FS, journalDir: journalDir}, nil
}

func (e *Engine) FS() FS             { return e.fs }
func (e *Engine) JournalDir() string { return e.journalDir }
