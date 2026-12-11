package workspace

import (
	"fmt"
	"testing"
)

func TestDocumentHistoryBackForwardAndTruncation(t *testing.T) {
	h := NewDocumentHistory()
	h.Push("/vault/a.md")
	h.Push("/vault/b.md")
	h.Push("/vault/c.md")

	back, ok := h.Plan(-1)
	if !ok || back.Path != "/vault/b.md" || !h.Commit(back) {
		t.Fatalf("one step back = %+v ok=%v, want /vault/b.md", back, ok)
	}
	back, ok = h.Plan(-1)
	if !ok || back.Path != "/vault/a.md" || !h.Commit(back) {
		t.Fatalf("two steps back = %+v ok=%v, want /vault/a.md", back, ok)
	}
	if h.CanMove(-1) {
		t.Fatal("back at the first entry must be disabled")
	}
	forward, ok := h.Plan(1)
	if !ok || forward.Path != "/vault/b.md" || !h.Commit(forward) {
		t.Fatalf("one step forward = %+v ok=%v, want /vault/b.md", forward, ok)
	}
	// Going back then forward returns to where the user was and does not
	// drop the branch ahead.
	if current, ok := h.Current(); !ok || current != "/vault/b.md" {
		t.Fatalf("current after back then forward = %q ok=%v", current, ok)
	}
	forward, ok = h.Plan(1)
	if !ok || forward.Path != "/vault/c.md" || !h.Commit(forward) {
		t.Fatalf("forward to the last entry = %+v ok=%v, want /vault/c.md", forward, ok)
	}

	// A new navigation from the middle drops the branch ahead of it.
	back, _ = h.Plan(-1)
	h.Commit(back)
	h.Push("/vault/d.md")
	if got := h.Paths(); len(got) != 3 || got[0] != "/vault/a.md" || got[1] != "/vault/b.md" || got[2] != "/vault/d.md" {
		t.Fatalf("history after a new navigation = %v, want [a b d]", got)
	}
	if h.CanMove(1) {
		t.Fatalf("the dropped forward branch is still reachable: %v", h.Paths())
	}
}

func TestDocumentHistorySkipsTheSamePathInARow(t *testing.T) {
	h := NewDocumentHistory()
	h.Push("/vault/a.md")
	h.Push("/vault/a.md")
	h.Push("/vault/b.md")
	h.Push("/vault/b.md")
	if got := h.Paths(); len(got) != 2 || got[0] != "/vault/a.md" || got[1] != "/vault/b.md" {
		t.Fatalf("history = %v, want one entry per shown document", got)
	}
}

func TestDocumentHistoryCarriesThePositionOfTheDocumentLeft(t *testing.T) {
	h := NewDocumentHistory()
	h.Push("/vault/a.md")
	h.Push("/vault/b.md")
	if !h.SetCurrentPosition(50, 300) {
		t.Fatal("capturing the current document's position failed")
	}
	if got := h.Entries(); len(got) != 2 || got[1].Caret != 50 || got[1].Scroll != 300 {
		t.Fatalf("entries after capture = %+v, want b at caret 50 scroll 300", got)
	}
	back, ok := h.Plan(-1)
	if !ok || back.Path != "/vault/a.md" || back.Caret != 0 || back.Scroll != 0 {
		t.Fatalf("back target = %+v ok=%v, want a at its zero position", back, ok)
	}
	// A target is a copy: committing it must keep the entry's own position.
	back.Caret = 999
	if !h.Commit(back) {
		t.Fatal("commit failed")
	}
	if current, ok := h.CurrentEntry(); !ok || current.Path != "/vault/a.md" || current.Caret != 0 {
		t.Fatalf("commit wrote the target copy into the entry: %+v ok=%v", current, ok)
	}
	// A new navigation drops the forward branch, positions included.
	if !h.SetCurrentPosition(7, 8) {
		t.Fatal("capturing the current document's position failed")
	}
	h.Push("/vault/c.md")
	if got := h.Entries(); len(got) != 2 || got[1].Path != "/vault/c.md" || got[1].Caret != 0 || got[1].Scroll != 0 {
		t.Fatalf("truncated history = %+v, want [a c] with a at 7/8", got)
	}
	if !h.SetCurrentPosition(-3, -1) {
		t.Fatal("capturing the current document's position failed")
	}
	if current, _ := h.CurrentEntry(); current.Caret != 0 || current.Scroll != 0 {
		t.Fatalf("negative position stored as %d/%v, want 0/0", current.Caret, current.Scroll)
	}
}

func TestDocumentHistoryCapsItsLength(t *testing.T) {
	h := NewDocumentHistory()
	for i := 0; i < MaxDocumentHistory+25; i++ {
		h.Push(fmt.Sprintf("/vault/%03d.md", i))
	}
	got := h.Paths()
	if len(got) != MaxDocumentHistory {
		t.Fatalf("history length = %d, want cap %d", len(got), MaxDocumentHistory)
	}
	if got[0] != "/vault/025.md" || got[len(got)-1] != fmt.Sprintf("/vault/%03d.md", MaxDocumentHistory+24) {
		t.Fatalf("capped history = %v..%v, want the newest %d entries", got[0], got[len(got)-1], MaxDocumentHistory)
	}
	back, ok := h.Plan(-1)
	if !ok || back.Path != fmt.Sprintf("/vault/%03d.md", MaxDocumentHistory+23) {
		t.Fatalf("back from the capped history = %+v ok=%v", back, ok)
	}
}
