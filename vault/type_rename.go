// Package typerename adapts the headless symbols engine to one open vault.
//
// The adapter is deliberately thin: the vault session already owns the
// document index and the catalog, so Index only projects what the session
// knows, and migration.FS writes through the platform's atomic writer instead of
// building a second file walker. Renaming policy, the journal and rollback all
// stay in muse/symbols, which never sees an app or UI type.
package vault

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	vaultindex "github.com/wheregrassdreams/tarn/vault/index"
	"github.com/wheregrassdreams/tarn/vault/migration"
)

// migration.DefaultJournalDir keeps a rename's journal inside the vault, so opening the same
// vault elsewhere can still recover a rename interrupted by a crash.

// Vault is the narrow index capability the engine needs. The vault session
// and the library projection already speak it, so the adapter adds no scan of
// its own.
type TypeRenameVault interface {
	Paths() []string
	Document(path string) (vaultindex.Document, bool)
}

type TypeRenameOptions struct {
	Root  string
	Vault TypeRenameVault
	// Write publishes data at an absolute path. Nil uses the platform's atomic
	// writer. Tests inject a failure here to exercise the engine's rollback.
	Write func(path string, data []byte) error
}

// Service owns one adapter pair for the lifetime of an operation. The engine
// is stateless besides its journal, so a fresh Service per run is cheap.
type TypeRenameService struct {
	engine *typeRenamePlanner
	// fs reads journals back after the engine resolves them; the app needs
	// the rename's symbol and new name to finish the display move a crashed
	// process never made.
	fs *vaultFS
}

func NewTypeRenameService(opts TypeRenameOptions) (*TypeRenameService, error) {
	root := strings.TrimSpace(opts.Root)
	if root == "" {
		return nil, errors.New("typerename: vault root is required")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("typerename: vault root is not a directory: %s", root)
	}
	if opts.Vault == nil {
		return nil, errors.New("typerename: vault index is required")
	}
	fs := &vaultFS{root: abs, write: opts.Write}
	engine, err := newTypeRenamePlanner(fs, vaultIndex{vault: opts.Vault}, nil, migration.DefaultJournalDir)
	if err != nil {
		return nil, err
	}
	return &TypeRenameService{engine: engine, fs: fs}, nil
}

// References is the preview: every note the index says carries the symbol.
func (s *TypeRenameService) References(sym migration.Symbol) ([]migration.Location, error) {
	if s == nil {
		return nil, errors.New("typerename: service is not configured")
	}
	return s.engine.References(sym)
}

// Rename plans the byte edits without writing anything.
func (s *TypeRenameService) Rename(sym migration.Symbol, newName string) (migration.WorkspaceEdit, error) {
	if s == nil {
		return migration.WorkspaceEdit{}, errors.New("typerename: service is not configured")
	}
	return s.engine.Rename(sym, newName)
}

// Apply runs the plan as one transaction: every file preflighted, the journal
// written before the first write, any failure or cancellation rolls back.
func (s *TypeRenameService) Apply(ctx context.Context, edit migration.WorkspaceEdit, progress func(done, total int)) (migration.Migration, error) {
	if s == nil {
		return migration.Migration{}, errors.New("typerename: service is not configured")
	}
	var opts migration.ApplyOptions
	if progress != nil {
		opts.Progress = progress
	}
	return s.engine.Apply(ctx, edit, opts)
}

// Undo restores the files of a completed migration; a file edited since then
// refuses the whole undo rather than overwriting newer work.
func (s *TypeRenameService) Undo(id string) (migration.Migration, error) {
	if s == nil {
		return migration.Migration{}, errors.New("typerename: service is not configured")
	}
	return s.engine.Undo(id)
}

// Recovery is one journal the engine resolved, plus the journal's own record of
// the rename. The process that planned the rename is gone after a crash, so the
// recorded symbol and new name are the only way the app can map a recovered
// rename back to its type-display entries.
type TypeRenameRecovery struct {
	ID        string
	Symbol    migration.Symbol
	NewName   string
	CreatedAt time.Time
	Files     []string
	Outcome   migration.RecoveryOutcome
	Err       error
}

// Recover resolves journals left by an interrupted run. Each result carries the
// journal's symbol and new name as well, so a caller can finish the rename's
// display move without a second scan.
func (s *TypeRenameService) Recover(ctx context.Context) ([]TypeRenameRecovery, error) {
	if s == nil {
		return nil, errors.New("typerename: service is not configured")
	}
	resolved, err := s.engine.Recover(ctx)
	out := make([]TypeRenameRecovery, 0, len(resolved))
	for _, result := range resolved {
		rec := TypeRenameRecovery{ID: result.ID, Outcome: result.Outcome, Err: result.Err}
		// migration.Migration is the exported shape of the journal, so reading
		// it back adds no second schema and no engine accessor.
		if journal, jerr := s.readJournal(result.ID); jerr == nil {
			rec.Symbol, rec.NewName, rec.CreatedAt = journal.Symbol, journal.NewName, journal.CreatedAt
			for _, file := range journal.Files {
				rec.Files = append(rec.Files, file.Path)
			}
		}
		out = append(out, rec)
	}
	return out, err
}

// readJournal reads a journal the engine has already listed: ids come from
// file names Recover accepted, so the path cannot leave migration.DefaultJournalDir.
func (s *TypeRenameService) readJournal(id string) (migration.Migration, error) {
	var m migration.Migration
	data, err := s.fs.ReadFile(path.Join(migration.DefaultJournalDir, id+".json"))
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return m, fmt.Errorf("typerename: journal %s: %w", id, err)
	}
	return m, nil
}

// vaultIndex speaks the engine's Index in the app's own vocabulary: the
// session's path catalog and its detached document projection.
type vaultIndex struct {
	vault TypeRenameVault
}

func (i vaultIndex) Documents() []string {
	if i.vault == nil {
		return nil
	}
	return i.vault.Paths()
}

func (i vaultIndex) Type(p string) string {
	if i.vault == nil {
		return ""
	}
	doc, ok := i.vault.Document(p)
	if !ok {
		return ""
	}
	return doc.Type
}

// vaultFS is the engine's migration.FS over the vault directory. Note paths are given
// relative with slashes; every one is cleaned and joined under the root before
// any file operation.
type vaultFS struct {
	root  string
	write func(string, []byte) error
}

func (f *vaultFS) resolve(rel string) (string, error) {
	clean := path.Clean(strings.TrimSpace(rel))
	if clean == "." || clean == ".." || path.IsAbs(clean) || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("typerename: path escapes the vault: %q", rel)
	}
	return filepath.Join(f.root, filepath.FromSlash(clean)), nil
}

func (f *vaultFS) ReadFile(rel string) ([]byte, error) {
	abs, err := f.resolve(rel)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(abs)
}

// WriteFile publishes atomically: a reader never sees a half-written note, and
// an error leaves the previous bytes in place, which is what the engine's
// rollback assumes.
func (f *vaultFS) WriteFile(rel string, data []byte) error {
	abs, err := f.resolve(rel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	// Keep the mode a note already had; a rename should not change it.
	perm := os.FileMode(0o644)
	if info, statErr := os.Stat(abs); statErr == nil {
		perm = info.Mode().Perm()
	}
	if f.write != nil {
		return f.write(abs, data)
	}
	return os.WriteFile(abs, data, perm)
}

func (f *vaultFS) Remove(rel string) error {
	abs, err := f.resolve(rel)
	if err != nil {
		return err
	}
	return os.Remove(abs)
}

func (f *vaultFS) List(rel string) ([]string, error) {
	abs, err := f.resolve(rel)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names, nil
}

func (f *vaultFS) MkdirAll(rel string) error {
	abs, err := f.resolve(rel)
	if err != nil {
		return err
	}
	return os.MkdirAll(abs, 0o755)
}

var _ migration.FS = (*vaultFS)(nil)
