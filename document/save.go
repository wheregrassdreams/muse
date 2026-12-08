// Package document contains user workflows that cross document persistence
// and recovery boundaries.
package document

import (
	"github.com/wheregrassdreams/tarn/internal/events"
)

type Saver struct {
	repository Repository
	recovery   RecoveryRepository
	dispatcher *events.Dispatcher[DocumentSaved]
}

func NewSaver(repository Repository, recovery RecoveryRepository, dispatcher *events.Dispatcher[DocumentSaved]) *Saver {
	return &Saver{repository: repository, recovery: recovery, dispatcher: dispatcher}
}

// Save preserves a recovery copy before replacing the durable source. A failed
// revision check leaves the draft available and publishes no saved event.
func (s *Saver) Save(key, path, source string, expected Revision) (Record, error) {
	if key != "" {
		if err := s.recovery.WriteDraft(key, path, source); err != nil {
			return Record{}, err
		}
	}
	revision, err := s.repository.Save(path, source, expected)
	if err != nil {
		return Record{}, err
	}
	if key != "" {
		_ = s.recovery.DeleteDraft(key)
	}
	note := NewRecord(path, source, revision)
	s.dispatcher.Publish(DocumentSaved{Path: note.Path, Revision: note.Revision})
	return note, nil
}
