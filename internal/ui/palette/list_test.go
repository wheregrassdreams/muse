package palette

import "testing"

func TestListClampsTheSelectionAndMovesWithinTheRows(t *testing.T) {
	list := NewList(3, 9)
	if got := list.Len(); got != 3 {
		t.Fatalf("len = %d, want 3", got)
	}
	if got := list.Selected(); got != 2 {
		t.Fatalf("initial selection = %d, want the last row 2", got)
	}
	if got := list.Clamp(); got != 2 {
		t.Fatalf("clamp = %d, want 2", got)
	}
	if index, ok := list.Current(); index != 2 || !ok {
		t.Fatalf("current = %d,%v, want 2,true", index, ok)
	}
	if next, moved := list.Up(); next != 1 || !moved {
		t.Fatalf("up = %d,%v, want 1,true", next, moved)
	}
	if next, moved := list.Down(); next != 2 || !moved {
		t.Fatalf("down = %d,%v, want 2,true", next, moved)
	}
	if next, moved := list.Down(); next != 2 || moved {
		t.Fatalf("down at the last row = %d,%v, want 2,false", next, moved)
	}
	if got := list.Select(-4); got != 0 {
		t.Fatalf("select(-4) = %d, want 0", got)
	}
	if next, moved := list.Up(); next != 0 || moved {
		t.Fatalf("up at the first row = %d,%v, want 0,false", next, moved)
	}
}

// TestListMovesFromTheStoredRowThenClamps pins Quick Open's order: it adds
// the step to its raw selection and clamps afterwards, as its keys did before
// the list was shared.
func TestListMovesFromTheStoredRowThenClamps(t *testing.T) {
	list := NewList(3, 9)
	if next, moved := list.Up(); next != 2 || moved {
		t.Fatalf("up from an out-of-range start = %d,%v, want 2,false", next, moved)
	}
}

func TestListKeepsItsRowWithinTheCount(t *testing.T) {
	list := NewList(3, 1)
	if got := list.Selected(); got != 1 {
		t.Fatalf("initial selection = %d, want 1", got)
	}
	if got := list.Select(8); got != 2 {
		t.Fatalf("select past the end = %d, want 2", got)
	}
}

func TestEmptyListHasNoCurrentRow(t *testing.T) {
	list := NewList(0, 4)
	if index, ok := list.Current(); index != 0 || ok {
		t.Fatalf("current = %d,%v, want 0,false", index, ok)
	}
	if next, moved := list.Down(); next != 0 || moved {
		t.Fatalf("down on an empty list = %d,%v, want 0,false", next, moved)
	}
	if got := list.Select(3); got != 0 {
		t.Fatalf("select on an empty list = %d, want 0", got)
	}
	if got := list.Selected(); got != 0 {
		t.Fatalf("selected on an empty list = %d, want 0", got)
	}
}
