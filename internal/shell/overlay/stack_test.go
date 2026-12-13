package overlay

import (
	"reflect"
	"testing"

	"github.com/wheregrassdreams/tarn/internal/shell/contract"
)

func topID(t *testing.T, s *Stack) string {
	t.Helper()
	top, ok := s.Top()
	if !ok {
		t.Fatal("Top reported an empty stack")
	}
	return top.ID
}

func entryIDs(es []Entry) []string {
	ids := make([]string, len(es))
	for i, e := range es {
		ids[i] = e.ID
	}
	return ids
}

func TestPushOrdersByLayerThenInsertion(t *testing.T) {
	var s Stack
	if s.Len() != 0 {
		t.Fatalf("zero stack Len = %d, want 0", s.Len())
	}
	if _, ok := s.Top(); ok {
		t.Fatal("empty stack has a top")
	}

	s.Push(Entry{ID: "pop", Layer: contract.LayerPopover})
	s.Push(Entry{ID: "dialog", Layer: contract.LayerModal})
	s.Push(Entry{ID: "toast", Layer: contract.LayerToast})
	s.Push(Entry{ID: "palette", Layer: contract.LayerFloatingPanel})

	if got := topID(t, &s); got != "toast" {
		t.Fatalf("top = %q, want toast: layer beats insertion", got)
	}
	if got, want := entryIDs(s.Entries()), []string{"pop", "palette", "dialog", "toast"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("paint order = %v, want %v", got, want)
	}

	s.Push(Entry{ID: "toast2", Layer: contract.LayerToast})
	if got := topID(t, &s); got != "toast2" {
		t.Fatalf("top = %q, want toast2: later insertion wins within a layer", got)
	}

	if !s.Remove("toast2") {
		t.Fatal("Remove(toast2) = false")
	}
	if !s.Remove("toast") {
		t.Fatal("Remove(toast) = false")
	}
	if got := topID(t, &s); got != "dialog" {
		t.Fatalf("top = %q, want dialog", got)
	}
	if !s.Remove("dialog") {
		t.Fatal("Remove(dialog) = false")
	}
	if got := topID(t, &s); got != "palette" {
		t.Fatalf("top = %q, want palette", got)
	}
	if s.Remove("missing") {
		t.Fatal("Remove(missing) = true")
	}
	if !s.Remove("palette") || !s.Remove("pop") {
		t.Fatal("Remove of remaining entries failed")
	}
	if s.Len() != 0 {
		t.Fatalf("Len = %d, want 0", s.Len())
	}
	if _, ok := s.Top(); ok {
		t.Fatal("drained stack still has a top")
	}
}

func TestPushReplacesDuplicateIDAsNewest(t *testing.T) {
	var s Stack
	s.Push(Entry{ID: "a", Layer: contract.LayerPopover, Focus: contract.FocusNone})
	s.Push(Entry{ID: "b", Layer: contract.LayerModal})
	s.Push(Entry{ID: "a", Layer: contract.LayerModal, Modal: true, Focus: contract.FocusTrap})

	if s.Len() != 2 {
		t.Fatalf("Len = %d, want 2 after re-push", s.Len())
	}
	top, ok := s.Top()
	if !ok || top.ID != "a" || !top.Modal || top.Focus != contract.FocusTrap {
		t.Fatalf("top after re-push = %+v, want refreshed a", top)
	}
	if got, want := entryIDs(s.Entries()), []string{"b", "a"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}

func TestTopModalIgnoresHigherInertLayers(t *testing.T) {
	var s Stack
	if _, ok := s.TopModal(); ok {
		t.Fatal("empty stack has a modal")
	}
	if s.BlocksInput() {
		t.Fatal("empty stack blocks input")
	}

	s.Push(Entry{ID: "tip", Layer: contract.LayerPopover})
	s.Push(Entry{ID: "toast", Layer: contract.LayerToast})
	if _, ok := s.TopModal(); ok {
		t.Fatal("non-modal stack has a modal")
	}
	if s.BlocksInput() {
		t.Fatal("non-modal stack blocks input")
	}

	s.Push(Entry{ID: "dialog", Layer: contract.LayerModal, Modal: true})
	modal, ok := s.TopModal()
	if !ok || modal.ID != "dialog" {
		t.Fatalf("TopModal = %+v, %v; want dialog", modal, ok)
	}
	if got := topID(t, &s); got != "toast" {
		t.Fatalf("Top = %q, want toast", got)
	}
	if !s.BlocksInput() {
		t.Fatal("stack with a modal must block input even below a toast")
	}

	s.Push(Entry{ID: "ghost", Layer: contract.LayerDrag})
	modal, ok = s.TopModal()
	if !ok || modal.ID != "dialog" {
		t.Fatalf("TopModal below drag = %+v, %v; want dialog", modal, ok)
	}
	if !s.BlocksInput() {
		t.Fatal("drag ghost above a modal unblocked input")
	}

	if !s.Remove("dialog") {
		t.Fatal("Remove(dialog) = false")
	}
	if s.BlocksInput() {
		t.Fatal("stack without a modal still blocks input")
	}

	s.Push(Entry{ID: "dialog2", Layer: contract.LayerModal, Modal: true})
	s.Push(Entry{ID: "dialog3", Layer: contract.LayerModal, Modal: true})
	modal, ok = s.TopModal()
	if !ok || modal.ID != "dialog3" {
		t.Fatalf("TopModal = %+v, %v; want dialog3", modal, ok)
	}
}

func TestDismissEscapeClosesOnlyTop(t *testing.T) {
	var s Stack
	s.Push(Entry{ID: "first", Layer: contract.LayerPopover, Dismiss: contract.DismissPolicy{Escape: true}})
	s.Push(Entry{ID: "second", Layer: contract.LayerPopover, Dismiss: contract.DismissPolicy{Escape: true}})
	s.Push(Entry{ID: "tooltip", Layer: contract.LayerPopover, Dismiss: contract.DismissPolicy{Escape: false}})

	if s.DismissTop(DismissEscape) {
		t.Fatal("escape closed a tooltip that forbids it")
	}
	if s.Len() != 3 {
		t.Fatalf("Len = %d, want 3", s.Len())
	}
	if got := topID(t, &s); got != "tooltip" {
		t.Fatalf("top = %q, want tooltip", got)
	}

	s.Remove("tooltip")
	if !s.DismissTop(DismissEscape) {
		t.Fatal("escape did not close the second popover")
	}
	if got := topID(t, &s); got != "first" {
		t.Fatalf("top = %q, want first; escape must not close lower entries", got)
	}
	if !s.DismissTop(DismissEscape) {
		t.Fatal("escape did not close the first popover")
	}
	if s.Len() != 0 {
		t.Fatalf("Len = %d, want 0", s.Len())
	}
}

func TestDismissOutsideClosesOnlyTopNonModal(t *testing.T) {
	var s Stack
	s.Push(Entry{ID: "menu", Layer: contract.LayerPopover, Dismiss: contract.DismissPolicy{Outside: true}})
	s.Push(Entry{ID: "dialog", Layer: contract.LayerModal, Modal: true, Dismiss: contract.DismissPolicy{Outside: true, Escape: true}})

	if s.DismissTop(DismissOutside) {
		t.Fatal("outside press closed a modal through its backdrop")
	}
	if s.Len() != 2 {
		t.Fatalf("Len = %d, want 2", s.Len())
	}
	if got := topID(t, &s); got != "dialog" {
		t.Fatalf("top = %q, want dialog", got)
	}

	if !s.DismissTop(DismissEscape) {
		t.Fatal("escape did not close the dialog")
	}
	if !s.DismissTop(DismissOutside) {
		t.Fatal("outside did not close the non-modal menu")
	}
	if s.Len() != 0 {
		t.Fatalf("Len = %d, want 0", s.Len())
	}

	s.Push(Entry{ID: "dialog2", Layer: contract.LayerModal, Modal: true, Dismiss: contract.DismissPolicy{Outside: true}})
	if s.DismissTop(DismissOutside) {
		t.Fatal("outside closed a top modal that allows it")
	}
}

func TestDismissPolicyFlags(t *testing.T) {
	tests := []struct {
		name   string
		policy contract.DismissPolicy
		reason DismissReason
		want   bool
	}{
		{"outside on", contract.DismissPolicy{Outside: true}, DismissOutside, true},
		{"outside off", contract.DismissPolicy{}, DismissOutside, false},
		{"escape on", contract.DismissPolicy{Escape: true}, DismissEscape, true},
		{"escape off", contract.DismissPolicy{}, DismissEscape, false},
		{"anchor lost on", contract.DismissPolicy{AnchorLost: true}, DismissAnchorLost, true},
		{"anchor lost off", contract.DismissPolicy{}, DismissAnchorLost, false},
		{"zero reason", contract.DismissPolicy{Outside: true, Escape: true, AnchorLost: true}, 0, false},
		{"unknown reason", contract.DismissPolicy{Outside: true, Escape: true, AnchorLost: true}, DismissReason(99), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Allows(tt.policy, tt.reason); got != tt.want {
				t.Fatalf("Allows(%+v, %v) = %v, want %v", tt.policy, tt.reason, got, tt.want)
			}
		})
	}
}

func TestDeniedDismissLeavesStackUntouched(t *testing.T) {
	var s Stack
	s.Push(Entry{ID: "panel", Layer: contract.LayerFloatingPanel})
	for _, reason := range []DismissReason{DismissOutside, DismissEscape, DismissAnchorLost, DismissReason(42)} {
		if s.CanDismissTop(reason) {
			t.Fatalf("CanDismissTop(%v) = true for a closed policy", reason)
		}
		if s.DismissTop(reason) {
			t.Fatalf("DismissTop(%v) = true for a closed policy", reason)
		}
	}
	if s.Len() != 1 {
		t.Fatalf("Len = %d, want 1", s.Len())
	}
}

func TestAnchorLost(t *testing.T) {
	var s Stack
	s.Push(Entry{ID: "preview", Layer: contract.LayerFloatingPanel, Dismiss: contract.DismissPolicy{AnchorLost: true}})
	s.Push(Entry{ID: "hover", Layer: contract.LayerToast, Dismiss: contract.DismissPolicy{AnchorLost: false}})

	if s.DismissTop(DismissAnchorLost) {
		t.Fatal("anchor loss closed an entry that forbids it")
	}
	if s.Len() != 2 {
		t.Fatalf("Len = %d, want 2", s.Len())
	}

	s.Remove("hover")
	if !s.DismissTop(DismissAnchorLost) {
		t.Fatal("anchor loss did not close the preview")
	}
	if s.Len() != 0 {
		t.Fatalf("Len = %d, want 0", s.Len())
	}
}

func TestDismissEmptyStack(t *testing.T) {
	var s Stack
	for _, reason := range []DismissReason{DismissOutside, DismissEscape, DismissAnchorLost} {
		if s.CanDismissTop(reason) || s.DismissTop(reason) {
			t.Fatalf("%v dismissed an empty stack", reason)
		}
	}
}

func TestEntriesReturnsCopy(t *testing.T) {
	var s Stack
	s.Push(Entry{ID: "a", Layer: contract.LayerPopover})
	s.Push(Entry{ID: "b", Layer: contract.LayerPopover})

	got := s.Entries()
	if want := []string{"a", "b"}; !reflect.DeepEqual(entryIDs(got), want) {
		t.Fatalf("Entries = %v, want %v", entryIDs(got), want)
	}
	got[0].ID = "mutated"
	if next := s.Entries(); next[0].ID != "a" {
		t.Fatalf("Entries exposes stack storage, got %q", next[0].ID)
	}
}

func TestLayerOrder(t *testing.T) {
	want := []contract.OverlayLayer{
		contract.LayerPopover,
		contract.LayerFloatingPanel,
		contract.LayerModal,
		contract.LayerToast,
		contract.LayerDrag,
	}
	got := LayerOrder()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LayerOrder = %v, want %v", got, want)
	}
	got[0] = 0
	if again := LayerOrder(); again[0] != contract.LayerPopover {
		t.Fatal("LayerOrder returns shared storage")
	}

	if CompareLayer(contract.LayerPopover, contract.LayerModal) >= 0 {
		t.Fatal("popover should compare below modal")
	}
	if CompareLayer(contract.LayerDrag, contract.LayerToast) <= 0 {
		t.Fatal("drag ghost should compare above toast")
	}
	if CompareLayer(contract.LayerModal, contract.LayerModal) != 0 {
		t.Fatal("same layer should compare equal")
	}
}

func TestDismissReasonString(t *testing.T) {
	for reason, want := range map[DismissReason]string{
		DismissOutside:    "outside",
		DismissEscape:     "escape",
		DismissAnchorLost: "anchor-lost",
		DismissReason(0):  "unknown",
	} {
		if got := reason.String(); got != want {
			t.Fatalf("%d.String() = %q, want %q", reason, got, want)
		}
	}
}
