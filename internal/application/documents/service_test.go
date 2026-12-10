package documents

import (
	"errors"
	"os"
	"testing"

	"github.com/wheregrassdreams/tarn/document"
)

// fakeRepository is an in-memory document.Repository. It records reads so a
// rejected path can be proven not to reach disk.
type fakeRepository struct {
	records map[string]document.Record
	err     error
	reads   []string
}

func (f *fakeRepository) Read(path string) (document.Record, error) {
	f.reads = append(f.reads, path)
	if f.err != nil {
		return document.Record{}, f.err
	}
	record, ok := f.records[path]
	if !ok {
		return document.Record{}, os.ErrNotExist
	}
	return record, nil
}

func (f *fakeRepository) Save(path, source string, expected document.Revision) (document.Revision, error) {
	return "", errors.New("fakeRepository: Save is not part of the read-only facade")
}

// fakeRecovery is an in-memory document.RecoveryRepository.
type fakeRecovery struct {
	drafts []document.Draft
	err    error
}

func (f *fakeRecovery) WriteDraft(key, path, source string) error {
	return errors.New("fakeRecovery: WriteDraft is not part of the read-only facade")
}

func (f *fakeRecovery) ListDrafts() ([]document.Draft, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.drafts, nil
}

func (f *fakeRecovery) ReadDraft(key string) (document.Draft, error) {
	return document.Draft{}, errors.New("fakeRecovery: ReadDraft is not part of the read-only facade")
}

func (f *fakeRecovery) DeleteDraft(key string) error {
	return errors.New("fakeRecovery: DeleteDraft is not part of the read-only facade")
}

// fakeHistory is an in-memory document.HistoryRepository.
type fakeHistory struct {
	entries []document.HistoryEntry
	records map[string]document.Record
	err     error
}

func (f *fakeHistory) ListHistory(path string) ([]document.HistoryEntry, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.entries, nil
}

func (f *fakeHistory) ReadHistory(path, id string) (document.Record, error) {
	if f.err != nil {
		return document.Record{}, f.err
	}
	record, ok := f.records[id]
	if !ok {
		return document.Record{}, os.ErrNotExist
	}
	return record, nil
}

func (f *fakeHistory) DeleteHistory(path, id string) error {
	return errors.New("fakeHistory: DeleteHistory is not part of the read-only facade")
}

func TestOpen(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		repository := &fakeRepository{records: map[string]document.Record{
			"note.md": document.NewRecord("note.md", "# Note", "rev-1"),
		}}
		service := New(Ports{Repository: repository})

		record, err := service.Open("note.md")
		if err != nil {
			t.Fatalf("Open() error = %v, want nil", err)
		}
		if record.Path != "note.md" || record.Source != "# Note" || record.Revision != "rev-1" {
			t.Fatalf("Open() record = %+v, want note.md/# Note/rev-1", record)
		}
		if len(repository.reads) != 1 || repository.reads[0] != "note.md" {
			t.Fatalf("repository reads = %v, want [note.md]", repository.reads)
		}
	})

	t.Run("unsupported type does not touch disk", func(t *testing.T) {
		repository := &fakeRepository{}
		service := New(Ports{Repository: repository})

		_, err := service.Open("photo.png")
		if !errors.Is(err, ErrUnsupported) {
			t.Fatalf("Open() error = %v, want ErrUnsupported", err)
		}
		if len(repository.reads) != 0 {
			t.Fatalf("repository reads = %v, want none", repository.reads)
		}
	})

	t.Run("directory does not touch disk", func(t *testing.T) {
		repository := &fakeRepository{}
		service := New(Ports{Repository: repository})

		_, err := service.Open(t.TempDir())
		if !errors.Is(err, ErrUnsupported) {
			t.Fatalf("Open() error = %v, want ErrUnsupported", err)
		}
		if len(repository.reads) != 0 {
			t.Fatalf("repository reads = %v, want none", repository.reads)
		}
	})

	t.Run("ErrNotText passes through", func(t *testing.T) {
		repository := &fakeRepository{records: map[string]document.Record{
			"note.md": document.NewRecord("note.md", "before\x00after", "rev-1"),
		}}
		service := New(Ports{Repository: repository})

		_, err := service.Open("note.md")
		if !errors.Is(err, document.ErrNotText) {
			t.Fatalf("Open() error = %v, want document.ErrNotText", err)
		}
	})

	t.Run("repository error passes through", func(t *testing.T) {
		want := errors.New("disk exploded")
		service := New(Ports{Repository: &fakeRepository{err: want}})

		_, err := service.Open("note.md")
		if !errors.Is(err, want) {
			t.Fatalf("Open() error = %v, want %v", err, want)
		}
	})

	t.Run("nil repository", func(t *testing.T) {
		service := New(Ports{})

		_, err := service.Open("note.md")
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("Open() error = %v, want ErrUnavailable", err)
		}
	})

	t.Run("nil service", func(t *testing.T) {
		var service *Service

		_, err := service.Open("note.md")
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("Open() error = %v, want ErrUnavailable", err)
		}
	})
}

func TestEditable(t *testing.T) {
	service := New(Ports{})
	directory := t.TempDir()

	tests := []struct {
		name string
		path string
		want error
	}{
		{name: "markdown", path: "note.md"},
		{name: "plain text", path: "note.txt"},
		{name: "README without extension", path: "README"},
		{name: "image", path: "photo.png", want: ErrUnsupported},
		{name: "extensionless non-name", path: "notes", want: ErrUnsupported},
		{name: "directory", path: directory, want: ErrUnsupported},
		{name: "empty path", path: "", want: ErrUnsupported},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := service.Editable(test.path)
			if !errors.Is(err, test.want) {
				t.Fatalf("Editable(%q) error = %v, want %v", test.path, err, test.want)
			}
		})
	}

	t.Run("nil service", func(t *testing.T) {
		var nilService *Service
		if err := nilService.Editable("note.md"); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("Editable() error = %v, want ErrUnavailable", err)
		}
	})
}

func TestDrafts(t *testing.T) {
	stored := []document.Draft{{Key: "draft-1", Path: "note.md", Text: "unsaved"}}

	t.Run("success returns a copy", func(t *testing.T) {
		recovery := &fakeRecovery{drafts: stored}
		service := New(Ports{Recovery: recovery})

		drafts, err := service.Drafts()
		if err != nil {
			t.Fatalf("Drafts() error = %v, want nil", err)
		}
		if len(drafts) != 1 || drafts[0].Key != "draft-1" {
			t.Fatalf("Drafts() = %+v, want draft-1", drafts)
		}
		drafts[0].Key = "mutated"
		again, err := service.Drafts()
		if err != nil {
			t.Fatalf("Drafts() second error = %v, want nil", err)
		}
		if again[0].Key != "draft-1" {
			t.Fatalf("Drafts() second = %+v, want repository draft unchanged", again)
		}
	})

	t.Run("empty", func(t *testing.T) {
		service := New(Ports{Recovery: &fakeRecovery{}})

		drafts, err := service.Drafts()
		if err != nil {
			t.Fatalf("Drafts() error = %v, want nil", err)
		}
		if len(drafts) != 0 {
			t.Fatalf("Drafts() = %+v, want empty", drafts)
		}
	})

	t.Run("nil port", func(t *testing.T) {
		service := New(Ports{})

		_, err := service.Drafts()
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("Drafts() error = %v, want ErrUnavailable", err)
		}
	})

	t.Run("error passes through", func(t *testing.T) {
		want := errors.New("recovery failed")
		service := New(Ports{Recovery: &fakeRecovery{err: want}})

		_, err := service.Drafts()
		if !errors.Is(err, want) {
			t.Fatalf("Drafts() error = %v, want %v", err, want)
		}
	})

	t.Run("nil service", func(t *testing.T) {
		var service *Service

		_, err := service.Drafts()
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("Drafts() error = %v, want ErrUnavailable", err)
		}
	})
}

func historyEntries() []document.HistoryEntry {
	return []document.HistoryEntry{{ID: "rev-1", Path: "note.md", Revision: "rev-1"}}
}

func TestHistory(t *testing.T) {
	t.Run("success returns a copy", func(t *testing.T) {
		history := &fakeHistory{entries: historyEntries()}
		service := New(Ports{History: history})

		entries, err := service.History("note.md")
		if err != nil {
			t.Fatalf("History() error = %v, want nil", err)
		}
		if len(entries) != 1 || entries[0].ID != "rev-1" {
			t.Fatalf("History() = %+v, want rev-1", entries)
		}
		entries[0].ID = "mutated"
		again, err := service.History("note.md")
		if err != nil {
			t.Fatalf("History() second error = %v, want nil", err)
		}
		if again[0].ID != "rev-1" {
			t.Fatalf("History() second = %+v, want repository entry unchanged", again)
		}
	})

	t.Run("empty", func(t *testing.T) {
		service := New(Ports{History: &fakeHistory{}})

		entries, err := service.History("note.md")
		if err != nil {
			t.Fatalf("History() error = %v, want nil", err)
		}
		if len(entries) != 0 {
			t.Fatalf("History() = %+v, want empty", entries)
		}
	})

	t.Run("nil port", func(t *testing.T) {
		service := New(Ports{})

		_, err := service.History("note.md")
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("History() error = %v, want ErrUnavailable", err)
		}
	})

	t.Run("error passes through", func(t *testing.T) {
		want := errors.New("history failed")
		service := New(Ports{History: &fakeHistory{err: want}})

		_, err := service.History("note.md")
		if !errors.Is(err, want) {
			t.Fatalf("History() error = %v, want %v", err, want)
		}
	})

	t.Run("nil service", func(t *testing.T) {
		var service *Service

		_, err := service.History("note.md")
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("History() error = %v, want ErrUnavailable", err)
		}
	})
}

func TestReadHistory(t *testing.T) {
	want := document.NewRecord("note.md", "# Old", "rev-1")
	service := New(Ports{History: &fakeHistory{records: map[string]document.Record{"rev-1": want}}})

	t.Run("success", func(t *testing.T) {
		record, err := service.ReadHistory("note.md", "rev-1")
		if err != nil {
			t.Fatalf("ReadHistory() error = %v, want nil", err)
		}
		if record != want {
			t.Fatalf("ReadHistory() = %+v, want %+v", record, want)
		}
	})

	t.Run("nil port", func(t *testing.T) {
		_, err := New(Ports{}).ReadHistory("note.md", "rev-1")
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("ReadHistory() error = %v, want ErrUnavailable", err)
		}
	})

	t.Run("error passes through", func(t *testing.T) {
		wantErr := errors.New("history failed")
		_, err := New(Ports{History: &fakeHistory{err: wantErr}}).ReadHistory("note.md", "rev-1")
		if !errors.Is(err, wantErr) {
			t.Fatalf("ReadHistory() error = %v, want %v", err, wantErr)
		}
	})

	t.Run("nil service", func(t *testing.T) {
		var nilService *Service

		_, err := nilService.ReadHistory("note.md", "rev-1")
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("ReadHistory() error = %v, want ErrUnavailable", err)
		}
	})
}
