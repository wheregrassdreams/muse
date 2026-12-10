// Package documents owns the read-only document use cases: opening an
// editable text document, listing recovery drafts and history, and reading a
// history entry. It works only against the document module's ports; the
// workbench, MyGo window, shell and editor remain adapters outside this
// package. Saving, recovery and conflict resolution are deliberately not part
// of this facade yet.
package documents

import (
	"errors"

	"github.com/wheregrassdreams/tarn/document"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
)

// Ports are the document module repositories the service reads through.
// Repository may be nil for a draft- or history-only service; the methods
// that need a missing port report ErrUnavailable instead of panicking.
type Ports struct {
	Repository document.Repository
	Recovery   document.RecoveryRepository
	History    document.HistoryRepository
}

// Service is the read-only document facade. It holds no UI state and no
// editor buffers: callers pass paths and receive plain document records.
type Service struct {
	ports Ports
}

var (
	// ErrUnavailable reports that the service or the port a method needs is
	// nil.
	ErrUnavailable = errors.New("documents: service unavailable")
	// ErrUnsupported reports that a path's type has no editable text
	// presentation, so the document must open in a non-text surface.
	ErrUnsupported = errors.New("documents: unsupported document type")
)

// New returns a service over ports. A nil port is allowed; the methods that
// need it report ErrUnavailable.
func New(ports Ports) *Service {
	return &Service{ports: ports}
}

// Open reads a text document through the repository. It rejects paths with no
// editable text presentation before touching disk. document.ErrNotText and
// repository errors pass through.
func (s *Service) Open(path string) (document.Record, error) {
	if s == nil {
		return document.Record{}, ErrUnavailable
	}
	if err := s.Editable(path); err != nil {
		return document.Record{}, err
	}
	if s.ports.Repository == nil {
		return document.Record{}, ErrUnavailable
	}
	return document.OpenDocument(s.ports.Repository, path)
}

// Editable checks the path's type only (no disk read): ErrUnsupported when the
// type has no editable text surface.
func (s *Service) Editable(path string) error {
	if s == nil {
		return ErrUnavailable
	}
	if !doctypes.IsEditablePath(path) {
		return ErrUnsupported
	}
	return nil
}

// Drafts returns the recoverable editing snapshots. The result is a copy, so
// callers may keep or reorder it without affecting the repository.
func (s *Service) Drafts() ([]document.Draft, error) {
	if s == nil || s.ports.Recovery == nil {
		return nil, ErrUnavailable
	}
	drafts, err := s.ports.Recovery.ListDrafts()
	if err != nil {
		return nil, err
	}
	return append([]document.Draft(nil), drafts...), nil
}

// History returns the saved revisions of path. The result is a copy, so
// callers may keep or reorder it without affecting the repository.
func (s *Service) History(path string) ([]document.HistoryEntry, error) {
	if s == nil || s.ports.History == nil {
		return nil, ErrUnavailable
	}
	entries, err := s.ports.History.ListHistory(path)
	if err != nil {
		return nil, err
	}
	return append([]document.HistoryEntry(nil), entries...), nil
}

// ReadHistory reads one saved revision of path.
func (s *Service) ReadHistory(path, id string) (document.Record, error) {
	if s == nil || s.ports.History == nil {
		return document.Record{}, ErrUnavailable
	}
	return s.ports.History.ReadHistory(path, id)
}
