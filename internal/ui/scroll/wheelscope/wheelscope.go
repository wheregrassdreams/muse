// Package wheelscope keeps the wheel inside a floating surface: what the
// pointer is over moves, and what it cannot move it swallows. A wheel over a
// card, a popup or a pane never scrolls the page behind it.
//
// The toolkit passes the wheel outward. A wheel event is offered to what is
// under the pointer, topmost first (ui/input.go:906, engine.scroll): the
// surface's chain takes it or not (scrollChain, ui/input.go:938), and when
// nothing of the surface can move, the event goes on to what lies under it
// (ui/input.go:928), where the page's own container takes it. Within one chain
// the same walk happens outward, from the innermost container to the page.
// That is right for a list under a floating header and wrong for a surface
// floating over a page: the card reaches its end and hands the rest of the
// notch to the page, which drifts behind it.
//
// A toolkit that scopes the wheel per surface fixes the fall-through itself:
// menus, popovers and dialogs mark their backdrop and panel with
// ui.WheelScope(true) (ui/base.go:665, ui/base.go:698, ui/popovermenu.go:495,
// ui/combobox.go:297). That boundary lands after the release the app pins
// (v0.10.0-muse.4), so until a release carries it only the app's own surfaces
// are covered here — the toolkit's are its own business, and a future bump
// makes them covered without touching this package. A tooltip is not claimable
// at all: the toolkit builds it with IgnoreInput(true) (ui/tooltip.go:86), so
// the pointer, and the wheel with it, passes through to what lies under it.
// So an app surface claims the wheel here, in one place: every floating
// surface routes its wheel through Claim and Take, and none of them restates
// the rule.
//
// One hazard makes the claim a handler rather than a flag. A surface's body
// may hold a scroll container of its own that overflows by a sub-pixel, as the
// preview card's Markdown List does, and the engine gives the notch to that
// container first: the surface would swallow the wheel without its own content
// moving. Over its body, a claim moves the body's offset itself, so the
// surface scrolls and a container inside it cannot absorb the notch at its
// hairline end.
//
// The one stated exception is the rail's expanded pane (§24k): it shows the
// page's own outline, so it deliberately claims nothing and the wheel goes on
// to the page. See features/editor/navigationrail/panel.go.
package wheelscope

import "github.com/egoist/mygo/ui"

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// Claim makes el a surface that owns the wheel. body is the element that
// scrolls the surface's content, or the zero ui.Element when it has none;
// state is the offset that element scrolls.
//
// Over body the offset moves by the wheel; anywhere else on the surface the
// offset moves too, so a card's own padding scrolls the card. A wheel with
// nothing left to move is swallowed, and a surface with no offset to move
// swallows whatever is not its body. So a card with no scrollable content
// changes nothing under it, and a scrolling card reaches its end and stops
// there.
//
// Call it while building the surface, after body is built. It keeps the boxes
// as plain rectangles: a ui.Element belongs to the pass that made it, and the
// handler runs between passes.
//
//	card := previewcard.Render(c, model)
//	card = wheelscope.Claim(card, scroller, model.Scroll.State)
func Claim(el, body ui.Element, state *ui.ScrollState) ui.Element {
	over, inner := el.Bounds(), body.Bounds()
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	return el.HandleInput(func(ev ui.InputEvent) bool {
		return Take(ev, over, inner, state)
	})
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// Take reports whether a surface whose box is over, and whose scrolling
// body's box is inner, took a wheel event ev that came to it. Both boxes
// are in window DIPs, as they were when the handler was built. A surface
// that already handles its input composes this with its own handler rather
// than replacing it with Claim.
func Take(ev ui.InputEvent, over, inner ui.Rect, state *ui.ScrollState) bool {
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	if ev.Kind != ui.InputScroll || ev.DY == 0 {
		// A horizontal gesture is an inner horizontal container's, as a
		// code fence's; a surface of its own does not take it.
		return false
	}
	// ev is in the surface's own coordinates; the body's box is the window's.
	x, y := over.X+ev.X, over.Y+ev.Y
	overBody := inner.Contains(x, y)
	if ev.Mods&ui.Shift != 0 && ev.DX == 0 {
		// Shift turns the wheel sideways. Over the body an inner horizontal
		// container, as a code fence, may still take it; anywhere on the
		// surface nothing scrolls sideways, and the page under it must not.
		return !overBody
	}
	if state == nil {
		// The surface kept no offset: over its body the container itself can
		// still take the wheel, and elsewhere the surface swallows it.
		return !overBody
	}
	state.Y = min(max(state.Y+ev.DY, 0), max(state.MaxY, 0))
	return true
}
