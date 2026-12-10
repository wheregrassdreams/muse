package blockcaps

import (
	"fmt"
	"math/bits"
)

// Kind is a block or construct kind, as the editor names it. The framework
// does not enumerate kinds: the editor owns that table, because it owns the
// leaves.
type Kind string

// Names is a set of capability names.
type Names uint16

// Has reports whether the set holds n.
func (s Names) Has(n Name) bool { return s&Names(n) != 0 }

// Registry is the kind → capability table, compiled once. It declares which
// capabilities a kind has; the editor's adapter supplies the values for them.
type Registry struct {
	byKind map[Kind]Names
}

// NewRegistry compiles the table. A nil table is an empty registry.
func NewRegistry(table map[Kind][]Name) *Registry {
	r := &Registry{byKind: make(map[Kind]Names, len(table))}
	for kind, names := range table {
		var set Names
		for _, n := range names {
			if !n.one() {
				panic(fmt.Sprintf("blockcaps: %q is not one capability", n))
			}
			set |= Names(n)
		}
		r.byKind[kind] = set
	}
	return r
}

// Declared is the set of capability names a kind declares. An unknown kind
// declares nothing.
func (r *Registry) Declared(kind Kind) Names {
	if r == nil {
		return 0
	}
	return r.byKind[kind]
}

// For returns a kind's declared capabilities, plus any per-block overrides.
// The values are attached by the adapter with Capabilities.With; this call
// only states which names are allowed, so a block that has no business
// dragging cannot grow a DragPayload one leaf at a time.
func (r *Registry) For(kind Kind, overrides ...Capability) Capabilities {
	c := Capabilities{names: r.Declared(kind)}
	return c.With(overrides...)
}

// Capabilities is one block's answer for one frame: a bitmask of names plus
// the at most one value per name. It is a value, not a map, so copying it and
// asking Has cost one word.
type Capabilities struct {
	names Names
	items [capabilityCount]Capability
}

// Has reports whether the block declares n. A declared name always has a
// value in a well-formed adapter; Get tells the two apart.
func (c Capabilities) Has(n Name) bool { return c.names.Has(n) }

// Names is the whole declared set.
func (c Capabilities) Names() Names { return c.names }

// Len is how many capabilities the block declares.
func (c Capabilities) Len() int { return bits.OnesCount16(uint16(c.names)) }

// Get returns the value of one capability, if it was attached.
func (c Capabilities) Get(n Name) (Capability, bool) {
	if !c.Has(n) {
		return nil, false
	}
	v := c.items[bits.TrailingZeros16(uint16(n))]
	return v, v != nil
}

// With returns the set with these capabilities attached. A later value for the
// same name replaces the earlier one, which is how a per-block override works.
// A name that is not one bit is a programming error and panics at the first
// frame that builds the block.
func (c Capabilities) With(caps ...Capability) Capabilities {
	for _, cap := range caps {
		if cap == nil {
			continue
		}
		n := cap.Name()
		if !n.one() || bits.TrailingZeros16(uint16(n)) >= capabilityCount {
			panic(fmt.Sprintf("blockcaps: %q is not one capability", n))
		}
		c.names |= Names(n)
		c.items[bits.TrailingZeros16(uint16(n))] = cap
	}
	return c
}

// Draggable returns the drag capability, if the block has one.
func (c Capabilities) Draggable() (Draggable, bool) { return capabilityAs[Draggable](c, CapDraggable) }

// Selectable returns the selection capability, if the block has one.
func (c Capabilities) Selectable() (Selectable, bool) {
	return capabilityAs[Selectable](c, CapSelectable)
}

// Expandable returns the expansion capability, if the block has one.
func (c Capabilities) Expandable() (Expandable, bool) {
	return capabilityAs[Expandable](c, CapExpandable)
}

// HoverCard returns the hover-card capability, if the block has one.
func (c Capabilities) HoverCard() (HoverCard, bool) {
	return capabilityAs[HoverCard](c, CapHoverCard)
}

// CaretHost returns the Vim standing capability, if the block has one.
func (c Capabilities) CaretHost() (CaretHost, bool) { return capabilityAs[CaretHost](c, CapCaretHost) }

// CopySource returns the copy capability, if the block has one.
func (c Capabilities) CopySource() (CopySource, bool) {
	return capabilityAs[CopySource](c, CapCopySource)
}

// SourceView returns the source-view capability, if the block has one.
func (c Capabilities) SourceView() (SourceView, bool) {
	return capabilityAs[SourceView](c, CapSourceView)
}

// Clickable returns the click capability, if the block has one.
func (c Capabilities) Clickable() (Clickable, bool) { return capabilityAs[Clickable](c, CapClickable) }

// ClickAction asks the block what a press means. A block with no Clickable, or
// one that returns ClickDefault, gets ClickDefault: the caller falls back to
// entering the caret, so a click handler never switches on kind.
func (c Capabilities) ClickAction(ctx ClickContext) ClickAction {
	if x, ok := c.Clickable(); ok {
		if action := x.Click(ctx); action != ClickDefault {
			return action
		}
	}
	return ClickDefault
}

// capabilityAs is the one place a typed accessor unwraps the stored value.
func capabilityAs[T Capability](c Capabilities, n Name) (T, bool) {
	var zero T
	v, ok := c.Get(n)
	if !ok {
		return zero, false
	}
	t, ok := v.(T)
	if !ok {
		return zero, false
	}
	return t, true
}
