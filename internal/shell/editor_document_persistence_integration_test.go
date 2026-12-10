package shell

import (
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/wheregrassdreams/tarn/document"
)

type countingDocumentRepository struct {
	document.Repository
	saves atomic.Int32
}

func (r *countingDocumentRepository) Save(path, source string, expected document.Revision) (document.Revision, error) {
	r.saves.Add(1)
	return r.Repository.Save(path, source, expected)
}

func TestAutosavePersistsEditAndTimestampInOneWrite(t *testing.T) {
	a, tester, path := runtimeFixture(t)
	repository := &countingDocumentRepository{Repository: a.documents.repository}
	a.SetDependencies(Dependencies{Documents: repository, Recovery: a.documents.recovery, History: a.documents.history})
	// Reopen so the active pane is created from the repository being counted.
	a.openPathNow(path)
	if err := a.noteEditor().ReplaceUser("one edit"); err != nil {
		t.Fatal(err)
	}
	expireAutosave(a)
	waitDocument(t, tester, func() bool {
		state := a.noteEditor().PersistenceState()
		return !state.IsSaving() && state.AutosaveDue.IsZero() && state.MetadataDue.IsZero() && !a.noteEditor().Snapshot().Dirty
	})
	if got := repository.saves.Load(); got != 1 {
		t.Fatalf("durable save count = %d, want exactly one", got)
	}
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), "updated_at:") || !strings.HasSuffix(string(source), "\n\none edit") {
		t.Fatalf("saved source does not contain the edit and its timestamp: %q", source)
	}
}
