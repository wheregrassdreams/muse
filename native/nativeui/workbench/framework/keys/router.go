package keys

import "github.com/egoist/mygo/ui"

// FocusSnapshot is the small input the router needs from the frame. It does
// not mirror the focus model: OverlayOpen pauses window-level bindings, and
// TextFocused/IMEComposing guard bare keys. Everything else is the toolkit's
// focus chain.
type FocusSnapshot struct {
	// OverlayOpen is true while a palette, Quick Open, workspace search,
	// settings sheet, properties editor or a modal is up. Window-level
	// bindings pause: the overlay owns the keyboard.
	OverlayOpen bool
	// TextFocused is the toolkit's FocusTakesText.
	TextFocused bool
	// IMEComposing is true between InputCompose and its commitment.
	IMEComposing bool
}

// Result is what a router dispatch did. It is for tests and debug logging;
// consumption itself is the toolkit's delivered-key bookkeeping.
type Result struct {
	Handled bool
	ID      ID
	Scope   Scope
}

// Router declares bindings to the toolkit. It never invents focus: window
// bindings go through Context.Shortcut, element bindings through
// Element.OnShortcut, and the toolkit's focus chain decides precedence.
type Router struct {
	reg *Registry
}

// NewRouter returns a router over a frozen registry.
func NewRouter(r *Registry) *Router { return &Router{reg: r} }

// Registry returns the router's registry.
func (rt *Router) Registry() *Registry {
	if rt == nil {
		return nil
	}
	return rt.reg
}

// runnable reports whether the router may execute a binding in this frame.
func runnable(b Binding, snapshot FocusSnapshot) bool {
	if b.Owner != OwnerExecutor || b.Run == nil {
		return false
	}
	if !b.EnabledNow() {
		return false
	}
	if b.AllowBare && (snapshot.TextFocused || snapshot.IMEComposing) {
		return false
	}
	return true
}

// RouteWindow handles the window-level (global) scope. Bindings are declared
// through Context.Shortcut, which registers them for the next frame's routing
// as the toolkit's shortcut path has always done.
func (rt *Router) RouteWindow(c *ui.Context, snapshot FocusSnapshot) Result {
	if rt == nil || rt.reg == nil || c == nil || snapshot.OverlayOpen {
		return Result{}
	}
	for _, b := range rt.reg.ByScope(ScopeGlobal) {
		if !runnable(b, snapshot) {
			continue
		}
		for _, chord := range b.ChordsFor(rt.reg.platform) {
			mods, key := chord.UI()
			if !c.Shortcut(mods, key) {
				continue
			}
			if b.Repeat == RepeatReject && c.ShortcutRepeated() {
				return Result{Handled: true, ID: b.ID, Scope: b.Scope}
			}
			b.Run()
			return Result{Handled: true, ID: b.ID, Scope: b.Scope}
		}
	}
	return Result{}
}

// BindElement declares a scope's bindings on an element using the
// process-wide registry. Feature packages call this where their scope's root
// is built.
func BindElement(c *ui.Context, e ui.Element, scope Scope) ui.Element {
	return NewRouter(Current()).BindElement(c, e, scope)
}

// BindElement declares a scope's bindings on an element. The shortcut fires
// only while focus is inside that element, which is how scopes are ordered:
// inside a dialog the window-level Context.Shortcut already returns false, and
// a focused panel's element is nearer in the chain than the window.
func (rt *Router) BindElement(c *ui.Context, e ui.Element, scope Scope) ui.Element {
	if rt == nil || rt.reg == nil || c == nil {
		return e
	}
	for _, b := range rt.reg.ByScope(scope) {
		if b.Owner != OwnerExecutor || b.Run == nil || !b.EnabledNow() {
			continue
		}
		binding := b
		for _, chord := range binding.ChordsFor(rt.reg.platform) {
			mods, key := chord.UI()
			e = e.OnShortcut(mods, key, func() {
				if binding.Repeat == RepeatReject && c.ShortcutRepeated() {
					return
				}
				if !binding.EnabledNow() {
					return
				}
				binding.Run()
			})
		}
	}
	return e
}
