// Package typerename adapts the headless symbols engine to one open vault.
//
// The adapter is deliberately thin: the vault session already owns the
// document index and the catalog, so Index only projects what the session
// knows, and FS writes through the platform's atomic writer instead of
// building a second file walker. Renaming policy, the journal and rollback all
// stay in muse/symbols, which never sees an app or UI type.
package typerename

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"muse/platform/filesystem/atomicfile"
	"muse/symbols"
	vaultindex "muse/vault/index"
)

// JournalDir keeps a rename's journal inside the vault, so opening the same
// vault elsewhere can still recover a rename interrupted by a crash.
const JournalDir = ".muse/migrations"

// Vault is the narrow index capability the engine needs. The vault session
// and the library projection already speak it, so the adapter adds no scan of
// its own.
type Vault interface {
	Paths() []string
	Document(path string) (vaultindex.Document, bool)
}

type Options struct {
	Root  string
	Vault Vault
	// Write publishes data at an absolute path. Nil uses the platform's atomic
	// writer. Tests inject a failure here to exercise the engine's rollback.
	Write func(path string, data []byte) error
}

// Service owns one adapter pair for the lifetime of an operation. The engine
// is stateless besides its journal, so a fresh Service per run is cheap.
type Service struct {
	engine *symbols.Service
}

func New(opts Options) (*Service, error) {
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
	engine, err := symbols.New(symbols.Options{
		FS: &vaultFS{root: abs, write: opts.Write},
		// The engine only needs documents and their authored type, which is
		// exactly the session's projection.
		Index:      vaultIndex{vault: opts.Vault},
		JournalDir: JournalDir,
	})
	if err != nil {
		return nil, err
	}
	return &Service{engine: engine}, nil
}

// References is the preview: every note the index says carries the symbol.
func (s *Service) References(sym symbols.Symbol) ([]symbols.Location, error) {
	if s == nil {
		return nil, errors.New("typerename: service is not configured")
	}
	return s.engine.References(sym)
}

// Rename plans the byte edits without writing anything.
func (s *Service) Rename(sym symbols.Symbol, newName string) (symbols.WorkspaceEdit, error) {
	if s == nil {
		return symbols.WorkspaceEdit{}, errors.New("typerename: service is not configured")
	}
	return s.engine.Rename(sym, newName)
}

// Apply runs the plan as one transaction: every file preflighted, the journal
// written before the first write, any failure or cancellation rolls back.
func (s *Service) Apply(ctx context.Context, edit symbols.WorkspaceEdit, progress func(done, total int)) (symbols.Migration, error) {
	if s == nil {
		return symbols.Migration{}, errors.New("typerename: service is not configured")
	}
	var opts symbols.ApplyOptions
	if progress != nil {
		opts.Progress = progress
	}
	return s.engine.Apply(ctx, edit, opts)
}

// Undo restores the files of a completed migration; a file edited since then
// refuses the whole undo rather than overwriting newer work.
func (s *Service) Undo(id string) (symbols.Migration, error) {
	if s == nil {
		return symbols.Migration{}, errors.New("typerename: service is not configured")
	}
	return s.engine.Undo(id)
}

// Recover resolves journals left by an interrupted run.
func (s *Service) Recover(ctx context.Context) ([]symbols.Recovery, error) {
	if s == nil {
		return nil, errors.New("typerename: service is not configured")
	}
	return s.engine.Recover(ctx)
}

// vaultIndex speaks the engine's Index in the app's own vocabulary: the
// session's path catalog and its detached document projection.
type vaultIndex struct {
	vault Vault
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

// vaultFS is the engine's FS over the vault directory. Note paths are given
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
	_, err = atomicfile.Write(abs, ".muse-rename-*.tmp", data, perm)
	return err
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

var _ symbols.FS = (*vaultFS)(nil)
