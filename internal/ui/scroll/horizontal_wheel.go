package scroll

import "github.com/egoist/mygo/ui"

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// HorizontalWheelTarget is where a wheel event would put state's horizontal
// offset, and whether the event asks to move it at all. It is the one rule the
// two sideways strips share: a code fence that does not wrap and the tab bar.
//
// Both have no vertical room to give, and a mouse wheel has only DY, so a plain
// notch means sideways. A trackpad's vertical gesture is the page's, not the
// strip's: Precise says the gesture is the platform's own, and a zero DX there
// means the finger moved up or down. Once the event is sideways, DY stands in
// for a mouse notch's DX.
//
// The result is clamped to the strip's own range, so a caller can write it
// straight back. It does not touch state — whether a wheel at an end is taken
// or passed on is the caller's policy, and the two callers differ: a fence at
// its end hands the notch back to the page, while the tab strip keeps it.
func HorizontalWheelTarget(ev ui.InputEvent, state *ui.ScrollState) (newX float32, ok bool) {
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	if ev.Kind != ui.InputScroll || state == nil || state.MaxX <= 0 {
		return 0, false
	}
	dx := ev.DX
	if ev.Precise && dx == 0 {
		return 0, false
	}
	if dx == 0 {
		dx = ev.DY
	}
	if dx == 0 {
		return 0, false
	}
	return max(0, min(state.X+dx, state.MaxX)), true
}
