package migration

import (
	"context"
	"encoding/base64"
	"errors"

	"fmt"
	"github.com/wheregrassdreams/tarn/document/frontmatter"
	"io/fs"
	"sort"
	"strings"
	"time"
)

type ApplyOptions struct {
	// Progress is called with (0, total) before the first write and after each
	// completed file. It runs on the caller's goroutine.
	Progress func(done, total int)
}

// Apply writes the plan. Every file is preflighted, the journal records the old
// bytes before the first write, and any error (including context cancellation)
// rolls the already-written files back. The returned Migration is also the
// handle for Undo.
func (s *Engine) Apply(ctx context.Context, edit WorkspaceEdit, opts ApplyOptions) (Migration, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var m Migration
	if err := ValidateSymbol(edit.Symbol); err != nil {
		return m, err
	}
	if err := ValidateNewName(edit.NewName); err != nil {
		return m, err
	}
	if len(edit.Files) == 0 {
		return m, ErrNoFiles
	}
	id := edit.ID
	if id == "" {
		id = NewMigrationID()
	} else if !ValidID(id) {
		return m, fmt.Errorf("%w: invalid id %q", ErrInvalidSymbol, id)
	}
	if _, err := s.fs.ReadFile(s.JournalPath(id)); err == nil {
		return m, fmt.Errorf("%w: %s", ErrMigrationExists, id)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return m, err
	}

	m = Migration{
		Version:   JournalVersion,
		ID:        id,
		Symbol:    edit.Symbol,
		NewName:   edit.NewName,
		State:     StatePlanned,
		CreatedAt: nowUTC(),
	}
	key := edit.Symbol.Kind.FrontmatterKey()

	// Preflight everything before the journal or the first write. A plan built
	// from an older index must fail here, not halfway through.
	for _, fe := range edit.Files {
		if fe.Path == "" {
			return m, fmt.Errorf("%w: edit has an empty path", ErrInvalidSymbol)
		}
		data, err := s.fs.ReadFile(fe.Path)
		if err != nil {
			return m, &FileError{Path: fe.Path, Err: err}
		}
		if fe.BeforeHash != "" && HashBytes(data) != fe.BeforeHash {
			return m, &FileError{Path: fe.Path, Err: ErrConflict}
		}
		if fe.Offset < 0 || fe.Offset+len(fe.Old) > len(data) || string(data[fe.Offset:fe.Offset+len(fe.Old)]) != fe.Old {
			return m, &FileError{Path: fe.Path, Err: ErrConflict}
		}
		doc, derr := frontmatter.ParseScalarFields(data)
		if derr != nil {
			return m, &FileError{Path: fe.Path, Err: fmt.Errorf("%w: %v", ErrUnsupported, derr)}
		}
		if doc.Duplicates[key] > 1 {
			return m, &FileError{Path: fe.Path, Err: ErrDuplicateKey}
		}
		field, ok := doc.First(key)
		if !ok || field.Null || !field.Ranged {
			return m, &FileError{Path: fe.Path, Err: fmt.Errorf("%w: target is not a rewritable scalar", ErrUnsupported)}
		}
		if field.Value != edit.Symbol.Name || field.Start != fe.Offset || field.Text(data) != fe.Old {
			return m, &FileError{Path: fe.Path, Err: ErrConflict}
		}
		candidate := frontmatter.SpliceBytes(data, fe.Offset, fe.Offset+len(fe.Old), fe.New)
		if err := VerifyCandidate(candidate, key, edit.NewName); err != nil {
			return m, &FileError{Path: fe.Path, Err: err}
		}
		m.Files = append(m.Files, FileRecord{
			Path:       fe.Path,
			Offset:     fe.Offset,
			Old:        fe.Old,
			New:        fe.New,
			OldHash:    HashBytes(data),
			OldContent: base64.StdEncoding.EncodeToString(data),
			State:      FilePending,
		})
	}
	if err := s.WriteJournal(&m); err != nil {
		return m, err
	}
	if opts.Progress != nil {
		opts.Progress(0, len(m.Files))
	}

	for i := range m.Files {
		if err := ctx.Err(); err != nil {
			return s.rollback(&m, err)
		}
		rec := &m.Files[i]
		data, err := s.fs.ReadFile(rec.Path)
		if err != nil {
			return s.rollback(&m, &FileError{Path: rec.Path, Err: err})
		}
		if HashBytes(data) != rec.OldHash {
			return s.rollback(&m, &FileError{Path: rec.Path, Err: ErrConflict})
		}
		// The state update is the write intent: a crash from here on can tell
		// that this file may have been touched.
		m.State = StateApplying
		if err := s.WriteJournal(&m); err != nil {
			return s.rollback(&m, err)
		}
		next := frontmatter.SpliceBytes(data, rec.Offset, rec.Offset+len(rec.Old), rec.New)
		if err := s.fs.WriteFile(rec.Path, next); err != nil {
			return s.rollback(&m, &FileError{Path: rec.Path, Err: err})
		}
		rec.State = FileApplied
		rec.NewHash = HashBytes(next)
		if err := s.WriteJournal(&m); err != nil {
			return s.rollback(&m, err)
		}
		if opts.Progress != nil {
			opts.Progress(i+1, len(m.Files))
		}
	}
	m.State = StateApplied
	if err := s.WriteJournal(&m); err != nil {
		return s.rollback(&m, err)
	}
	return m, nil
}

func nowUTC() time.Time { return time.Now().UTC() }

// rollback restores every file that matches the old or the intended new bytes.
// A file that matches neither was edited underneath us; it is left alone and the
// journal stays Failed so a later recovery can decide.
func (s *Engine) rollback(m *Migration, cause error) (Migration, error) {
	m.State = StateRollingBack
	if cause != nil && m.Error == "" {
		m.Error = cause.Error()
	}
	var errs []error
	if err := s.WriteJournal(m); err != nil {
		errs = append(errs, fmt.Errorf("record rollback intent: %w", err))
	}
	for i := len(m.Files) - 1; i >= 0; i-- {
		rec := &m.Files[i]
		old, err := rec.oldBytes()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		data, err := s.fs.ReadFile(rec.Path)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				if werr := s.fs.WriteFile(rec.Path, old); werr != nil {
					errs = append(errs, &FileError{Path: rec.Path, Err: werr})
					continue
				}
				rec.State = FilePending
				continue
			}
			errs = append(errs, &FileError{Path: rec.Path, Err: err})
			continue
		}
		current := HashBytes(data)
		switch current {
		case rec.OldHash:
			rec.State = FilePending
		case rec.NewHash:
			if err := s.fs.WriteFile(rec.Path, old); err != nil {
				errs = append(errs, &FileError{Path: rec.Path, Err: err})
				continue
			}
			rec.State = FilePending
		default:
			expected, eerr := rec.expectedNewHash()
			if eerr != nil || current != expected {
				errs = append(errs, &FileError{Path: rec.Path, Err: ErrConflict})
				continue
			}
			if err := s.fs.WriteFile(rec.Path, old); err != nil {
				errs = append(errs, &FileError{Path: rec.Path, Err: err})
				continue
			}
			rec.State = FilePending
		}
	}
	if len(errs) > 0 {
		m.State = StateFailed
		if err := s.WriteJournal(m); err != nil {
			errs = append(errs, err)
		}
		return *m, errors.Join(append([]error{cause}, errs...)...)
	}
	m.State = StateRolledBack
	if err := s.WriteJournal(m); err != nil {
		return *m, errors.Join(cause, err)
	}
	return *m, cause
}

// Undo reverses a completed migration exactly. It refuses if any file changed
// after the rename, rather than overwriting newer work.
func (s *Engine) Undo(id string) (Migration, error) {
	m, err := s.ReadJournal(id)
	if err != nil {
		return m, err
	}
	if m.State != StateApplied {
		return m, fmt.Errorf("%w: %s is %s", ErrNotApplied, id, m.State)
	}
	expected := make([]string, len(m.Files))
	for i, rec := range m.Files {
		if _, err := rec.oldBytes(); err != nil {
			return m, err
		}
		hash := rec.NewHash
		if hash == "" {
			hash, err = rec.expectedNewHash()
			if err != nil {
				return m, err
			}
		}
		data, rerr := s.fs.ReadFile(rec.Path)
		if rerr != nil {
			return m, &FileError{Path: rec.Path, Err: rerr}
		}
		if HashBytes(data) != hash {
			return m, &FileError{Path: rec.Path, Err: ErrConflict}
		}
		expected[i] = hash
	}

	m.State = StateRollingBack
	if err := s.WriteJournal(&m); err != nil {
		return m, err
	}
	for i := len(m.Files) - 1; i >= 0; i-- {
		rec := &m.Files[i]
		old, derr := rec.oldBytes()
		if derr != nil {
			return m, derr
		}
		data, rerr := s.fs.ReadFile(rec.Path)
		if rerr != nil {
			return m, &FileError{Path: rec.Path, Err: rerr}
		}
		if HashBytes(data) != expected[i] {
			m.State = StateFailed
			_ = s.WriteJournal(&m)
			return m, &FileError{Path: rec.Path, Err: ErrConflict}
		}
		if werr := s.fs.WriteFile(rec.Path, old); werr != nil {
			m.State = StateFailed
			_ = s.WriteJournal(&m)
			return m, &FileError{Path: rec.Path, Err: werr}
		}
		rec.State = FilePending
		if jerr := s.WriteJournal(&m); jerr != nil {
			return m, jerr
		}
	}
	m.State = StateUndone
	m.Error = ""
	if err := s.WriteJournal(&m); err != nil {
		return m, err
	}
	return m, nil
}

type RecoveryOutcome string

const (
	RecoveryCompleted RecoveryOutcome = "completed"
	RecoveryRestored  RecoveryOutcome = "restored"
	RecoveryFailed    RecoveryOutcome = "failed"
)

type Recovery struct {
	ID      string
	Outcome RecoveryOutcome
	Err     error
}

// Recover resolves unfinished journals. If every file already matches the
// intended new bytes, the rename is completed; otherwise every file is restored
// to its old bytes. There is no state in between.
func (s *Engine) Recover(ctx context.Context) ([]Recovery, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	names, err := s.fs.List(s.journalDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	sort.Strings(names)
	var out []Recovery
	for _, name := range names {
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		id := strings.TrimSuffix(name, ".json")
		if !ValidID(id) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return out, err
		}
		m, rerr := s.ReadJournal(id)
		if rerr != nil {
			out = append(out, Recovery{ID: id, Outcome: RecoveryFailed, Err: rerr})
			continue
		}
		switch m.State {
		case StateApplied, StateRolledBack, StateUndone:
			continue
		}
		result := s.recoverOne(&m)
		out = append(out, result)
	}
	return out, nil
}

func (s *Engine) recoverOne(m *Migration) Recovery {
	allNew := len(m.Files) > 0
	for _, rec := range m.Files {
		expected, err := rec.expectedNewHash()
		if err != nil {
			return Recovery{ID: m.ID, Outcome: RecoveryFailed, Err: err}
		}
		if rec.NewHash != "" && rec.NewHash != expected {
			return Recovery{ID: m.ID, Outcome: RecoveryFailed, Err: fmt.Errorf("%w: %s recorded new hash disagrees with its edit", ErrCorruptJournal, rec.Path)}
		}
		data, err := s.fs.ReadFile(rec.Path)
		if err != nil || HashBytes(data) != expected {
			allNew = false
			break
		}
	}
	if allNew {
		for i := range m.Files {
			expected, err := m.Files[i].expectedNewHash()
			if err != nil {
				return Recovery{ID: m.ID, Outcome: RecoveryFailed, Err: err}
			}
			m.Files[i].State = FileApplied
			m.Files[i].NewHash = expected
		}
		m.State = StateApplied
		m.Error = ""
		if err := s.WriteJournal(m); err != nil {
			return Recovery{ID: m.ID, Outcome: RecoveryFailed, Err: err}
		}
		return Recovery{ID: m.ID, Outcome: RecoveryCompleted}
	}

	m.State = StateRollingBack
	if err := s.WriteJournal(m); err != nil {
		return Recovery{ID: m.ID, Outcome: RecoveryFailed, Err: err}
	}
	var errs []error
	for i := len(m.Files) - 1; i >= 0; i-- {
		rec := &m.Files[i]
		old, err := rec.oldBytes()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		expected, err := rec.expectedNewHash()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		data, err := s.fs.ReadFile(rec.Path)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				if werr := s.fs.WriteFile(rec.Path, old); werr != nil {
					errs = append(errs, &FileError{Path: rec.Path, Err: werr})
					continue
				}
				rec.State = FilePending
				continue
			}
			errs = append(errs, &FileError{Path: rec.Path, Err: err})
			continue
		}
		switch HashBytes(data) {
		case rec.OldHash:
			rec.State = FilePending
		case expected, rec.NewHash:
			if werr := s.fs.WriteFile(rec.Path, old); werr != nil {
				errs = append(errs, &FileError{Path: rec.Path, Err: werr})
				continue
			}
			rec.State = FilePending
		default:
			errs = append(errs, &FileError{Path: rec.Path, Err: ErrConflict})
		}
	}
	if len(errs) > 0 {
		m.State = StateFailed
		m.Error = errors.Join(errs...).Error()
		if err := s.WriteJournal(m); err != nil {
			errs = append(errs, err)
		}
		return Recovery{ID: m.ID, Outcome: RecoveryFailed, Err: errors.Join(errs...)}
	}
	m.State = StateRolledBack
	m.Error = ""
	if err := s.WriteJournal(m); err != nil {
		return Recovery{ID: m.ID, Outcome: RecoveryFailed, Err: err}
	}
	return Recovery{ID: m.ID, Outcome: RecoveryRestored}
}
