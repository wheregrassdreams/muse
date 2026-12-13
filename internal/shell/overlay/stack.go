// Package overlay holds the pure state and geometry of the shell overlay
// layer: which panels are open, which one is on top, whether they block the
// window underneath, whether a dismiss gesture may close one and where a
// panel is painted.
//
// It imports only the shared contract and ui geometry types. It reads no app
// state, no feature package and never asks for the active window, so the
// overlay host can drive it from unit tests with plain rectangles.
package overlay

import (
	"sort"

	"github.com/wheregrassdreams/tarn/internal/shell/contract"
)

// Entry is one open overlay. The host owns the element tree and the backdrop;
// an Entry only records the intent the component declared.
type Entry struct {
	ID        string
	Layer     contract.OverlayLayer
	Modal     bool
	Focus     contract.FocusPolicy
	Dismiss   contract.DismissPolicy
	Placement contract.Placement
}

// DismissReason is the gesture that asks the top overlay to close.
type DismissReason uint8

const (
	// DismissOutside is a pointer press outside the panel.
	DismissOutside DismissReason = iota + 1
	// DismissEscape is the Escape key.
	DismissEscape
	// DismissAnchorLost is the anchor element leaving its window.
	DismissAnchorLost
)

// String names the reason in test failures and logs.
func (r DismissReason) String() string {
	switch r {
	case DismissOutside:
		return "outside"
	case DismissEscape:
		return "escape"
	case DismissAnchorLost:
		return "anchor-lost"
	default:
		return "unknown"
	}
}

// Allows reports whether p permits the dismiss gesture r. It is the raw policy
// check; Stack.DismissTop adds the framework rule that a backdrop press never
// closes a modal.
func Allows(p contract.DismissPolicy, r DismissReason) bool {
	switch r {
	case DismissOutside:
		return p.Outside
	case DismissEscape:
		return p.Escape
	case DismissAnchorLost:
		return p.AnchorLost
	default:
		return false
	}
}

// Stack is the overlay stack, ordered by layer first and insertion second.
// The zero value is an empty stack and is ready to use. A Stack is not safe
// for concurrent use: the host mutates it on the UI thread only.
type Stack struct {
	entries []Entry
}

// Push adds e. Pushing an ID that is already open replaces the old entry and
// counts as the newest entry of its layer, so re-opening a panel raises it
// above its siblings without duplicating it.
func (s *Stack) Push(e Entry) {
	for i := range s.entries {
		if s.entries[i].ID == e.ID {
			s.entries = append(s.entries[:i], s.entries[i+1:]...)
			break
		}
	}
	s.entries = append(s.entries, e)
}

// Remove closes the entry with id. It reports whether an entry was removed.
func (s *Stack) Remove(id string) bool {
	for i := range s.entries {
		if s.entries[i].ID == id {
			s.entries = append(s.entries[:i], s.entries[i+1:]...)
			return true
		}
	}
	return false
}

// Top returns the visually topmost entry: the highest layer, and the most
// recently pushed entry within that layer.
func (s *Stack) Top() (Entry, bool) {
	best := -1
	for i := range s.entries {
		if best < 0 || s.entries[i].Layer >= s.entries[best].Layer {
			best = i
		}
	}
	if best < 0 {
		return Entry{}, false
	}
	return s.entries[best], true
}

// TopModal returns the topmost modal entry, which owns the focus trap. A
// toast or drag ghost above the modal does not change the answer.
func (s *Stack) TopModal() (Entry, bool) {
	best := -1
	for i := range s.entries {
		if !s.entries[i].Modal {
			continue
		}
		if best < 0 || s.entries[i].Layer >= s.entries[best].Layer {
			best = i
		}
	}
	if best < 0 {
		return Entry{}, false
	}
	return s.entries[best], true
}

// BlocksInput reports whether input must stop before the window layout. Any
// open modal blocks, even when an inert layer such as a toast or drag ghost
// sits above it; those layers paint but do not make the window interactive
// again.
func (s *Stack) BlocksInput() bool {
	_, ok := s.TopModal()
	return ok
}

// CanDismissTop reports whether DismissTop would close the top entry for r.
// The top entry must allow the gesture. In addition, DismissOutside never
// closes a modal: its backdrop swallows the press.
func (s *Stack) CanDismissTop(r DismissReason) bool {
	top, ok := s.Top()
	if !ok {
		return false
	}
	if r == DismissOutside && top.Modal {
		return false
	}
	return Allows(top.Dismiss, r)
}

// DismissTop closes the top entry when its policy allows r. Only the top
// overlay is considered: Escape and outside presses never reach entries below
// it. It reports whether an entry was closed.
func (s *Stack) DismissTop(r DismissReason) bool {
	if !s.CanDismissTop(r) {
		return false
	}
	top, _ := s.Top()
	return s.Remove(top.ID)
}

// Len returns the number of open overlays.
func (s *Stack) Len() int { return len(s.entries) }

// Entries returns a copy of the stack in paint order, lowest layer first and
// insertion order within a layer. Mutating the result does not change the
// stack.
func (s *Stack) Entries() []Entry {
	out := make([]Entry, len(s.entries))
	copy(out, s.entries)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Layer < out[j].Layer
	})
	return out
}

// LayerOrder returns every overlay layer from lowest to highest. The order is
// the contract's stacking order, not the numeric order a feature invents.
func LayerOrder() []contract.OverlayLayer {
	return []contract.OverlayLayer{
		contract.LayerPopover,
		contract.LayerFloatingPanel,
		contract.LayerModal,
		contract.LayerToast,
		contract.LayerDrag,
	}
}

// CompareLayer compares two layers by stacking order: negative when a is
// below b, positive when a is above b and zero when they share a layer.
func CompareLayer(a, b contract.OverlayLayer) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}
