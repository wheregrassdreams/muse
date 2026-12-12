// Package reveal is the one way a control appears only while its container is
// under the pointer or holds the keyboard focus.
//
// The pattern is the app's, not any one surface's: a section's chevron and its
// new-note button in the sidebar, a folder's count, a property row's pin and
// hide. They all keep their place while hidden, so the row never shifts as the
// controls fade in, and they all become reachable the moment the row is
// focused rather than pointed at.
//
// Written down because it was invented three times separately and once
// rejected as "clutter" when it was the established idiom.
package reveal

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Shown answers whether a reveal control is visible for its container: the
// pointer is over it, or the keyboard focus is somewhere inside it.
//
// A surface passes its own two facts rather than the package guessing them,
// because "hovered" belongs to the row, the label or the band, and only the
// caller knows which.
func Shown(pointerInside, focusInside bool) bool {
	return pointerInside || focusInside
}

// Control returns the control with its visibility applied: hidden controls keep
// their space and take no input. It never changes the element's geometry, which
// is the whole point — a control that appears must not move the text beside it.
func Control(control ui.Element, shown bool) ui.Element {
	if shown {
		return control
	}
	// v1: opacity is a style attribute. A caller whose shown state changes
	// while the element stays mounted passes a binding rather than this
	// snapshot (Style(s.Opacity(func() float32 { … }))); Control keeps the
	// original signature for callers that rebuild the control on each state.
	return control.Style(s.Opacity(0)).IgnoreInput(true)
}
