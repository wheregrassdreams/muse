package editor

import (
	"testing"

	editormodel "github.com/wheregrassdreams/muse-editor/text/session"
)

// takeChanges returns the change records queued since the last call. Session
// is the only writer: every editor mutation must arrive here as one
// revision-tagged record, which is also the seam a CRDT update log would
// subscribe to.
func takeChanges(e *Editor) []editormodel.Change {
	e.changeMu.Lock()
	defer e.changeMu.Unlock()
	changes := e.pendingChanges
	e.pendingChanges = nil
	return changes
}

func TestEveryEditorEditIsOneRevisionTaggedChange(t *testing.T) {
	e := New("alpha\n", Options{})
	takeChanges(e)

	before := e.Session.Revision()
	e.Replace(0, 5, "beta")

	changes := takeChanges(e)
	if len(changes) != 1 {
		t.Fatalf("Replace emitted %d changes, want 1", len(changes))
	}
	change := changes[0]
	if change.Kind != editormodel.ChangeEdit {
		t.Fatalf("Replace change kind = %v, want edit", change.Kind)
	}
	if change.BeforeRevision != before || change.Revision != before+1 {
		t.Fatalf("Replace revision %d->%d, want %d->%d", change.BeforeRevision, change.Revision, before, before+1)
	}
	if len(change.Edits) == 0 {
		t.Fatal("Replace change carries no text edits")
	}
	if e.Source() != "beta\n" {
		t.Fatalf("source after Replace = %q", e.Source())
	}

	result, err := e.Session.Undo()
	if err != nil || !result.Changed {
		t.Fatalf("Undo = %+v, %v", result, err)
	}
	undo := takeChanges(e)
	if len(undo) != 1 || undo[0].Kind != editormodel.ChangeUndo {
		t.Fatalf("Undo emitted %+v, want one undo change", undo)
	}
	if e.Source() != "alpha\n" {
		t.Fatalf("source after Undo = %q", e.Source())
	}
}

func TestSelectionOnlyMutationIsNotAContentChange(t *testing.T) {
	e := New("alpha\n", Options{})
	takeChanges(e)
	before := e.Session.Revision()

	e.setSessionSelection(1, 3)
	changes := takeChanges(e)
	if len(changes) != 1 || changes[0].Kind != editormodel.ChangeSelection {
		t.Fatalf("selection emitted %+v, want one selection change", changes)
	}
	if e.Session.Revision() != before {
		t.Fatalf("selection changed content revision %d -> %d", before, e.Session.Revision())
	}
}
