// Package floattoolbar draws the floating toolbar family: one long pill of
// icon buttons that stands over a selection, springs to its place and fades
// away when the selection ends. The table's axis toolbar is the family's
// first member; a later one styles markdown selections, on the same pill and
// the same motion.
//
// The family is drawing and motion math only. It keeps no state between
// frames — the host owns a Clock (see clock.go) and passes the animated
// place and veil back in — so a toolbar behaves the same in the editor's
// frame loop and in a test's.
package floattoolbar

import (
	"github.com/egoist/mygo/ui"
	"muse/nativeui/workbench/framework/components/actionbutton"
	"muse/nativeui/workbench/framework/zlayers"
	"muse/theme"
)

const (
	// ButtonGap is the bar's only distance: the inset at both ends, the air
	// above and below a chip, and the room between two chips. One number on
	// the app's 4 DIP step, so the bar is evenly spaced by construction; the
	// spacing test reads the drawn pixels back to hold it.
	ButtonGap float32 = 4
	// Gap is the air between the bar and the selection it serves.
	Gap float32 = 8
	// Rise is how far below its place the bar is seeded on its first frame,
	// so opening reads as a small rise rather than an appearance.
	Rise float32 = 4

	// ChipSize is one step above the block action's rank: the action's own
	// square plus the bar's air on each side, so a chip is the target and the
	// hover wash is exactly its box.
	ChipSize = actionbutton.DefaultSize + 2*ButtonGap
	// IconSize is the registered glyph the block action already uses, at the
	// chip's own scale rather than a second icon rank.
	IconSize = actionbutton.IconSize
	// ChipRadius is the action's own corner rule at this size, and BarRadius
	// is the page card's corner: the bar is a floating card, so it takes the
	// card's radius rather than its own.
	ChipRadius = ChipSize / actionbutton.RadiusDivisor
	BarRadius  = theme.CardRadius
)

// Button is one icon control on the bar.
type Button struct {
	ID     string // stable across frames, unique in the row
	Icon   *ui.SVG
	Label  string // accessible name and tooltip
	Active bool   // the state the selection holds now, drawn as a lifted chip
	Danger bool
	Run    func()
}

// Model is one toolbar's drawing order for this frame. Rect and Veil come
// from the host's Clock; Open says whether the bar is in, or heading to, its
// shown state — a bar on its way out stops taking presses and drops its
// shadow, so the surface never outlives itself.
type Model struct {
	// Key is the bar's element identity: scope and table together, so hover
	// state survives across frames and a moved selection drives one bar.
	Key     any
	Rect    ui.Rect
	Veil    float32 // 0..1
	Open    bool
	Dark    bool
	Buttons []Button
}

// BarSize is the pill that a row of n buttons needs: the chips' own squares
// and one ButtonGap between every pair of neighbours and at both ends.
func BarSize(buttons int) (float32, float32) {
	if buttons <= 0 {
		return 0, 0
	}
	w := float32(buttons+1)*ButtonGap + float32(buttons)*ChipSize
	h := ChipSize + 2*ButtonGap
	return w, h
}

// Place is where the bar stands for an anchor: a gap above the anchor's top
// edge and left-aligned to it, flipped below when the page has no room there,
// and clamped inside bounds with the shared float inset on every edge the
// clamp touches — the same margin a floating panel keeps anywhere in the app.
func Place(anchor ui.Rect, barW, barH float32, bounds ui.Rect) ui.Rect {
	inset := theme.FloatPanelInset
	x := max(anchor.X, bounds.X+inset)
	x = min(x, bounds.X+bounds.W-inset-barW)
	y := anchor.Y - Gap - barH
	if y < bounds.Y+inset {
		y = min(max(anchor.Y+anchor.H+Gap, bounds.Y+inset), bounds.Y+bounds.H-inset-barH)
	}
	return ui.Rect{X: x, Y: y, W: barW, H: barH}
}

// Render draws the pill and its buttons. The caller resolves the animated
// rect and veil through a Clock and schedules the frames while the motion
// runs; Render only ever draws one frame of it.
func Render(ctx *ui.Context, m Model) {
	if m.Veil <= 0.01 || m.Rect.W <= 0 || m.Rect.H <= 0 || len(m.Buttons) == 0 {
		return
	}
	// The lift is the trail panel's: a wide, soft shadow while the bar is
	// open, and none on the way out — a shadow that faded on its own curve
	// left a ghost behind the frame for a beat.
	shade := ui.RGBA(0, 0, 0, 0.12)
	if m.Dark {
		shade = ui.RGBA(0, 0, 0, 0.4)
	}
	t := *ctx.Theme()
	t.Dark = m.Dark
	zlayers.Build(ctx, zlayers.BlockToolbar, func() {
		box := ui.Box(ctx.Key(m.Key)).Absolute().
			Left(m.Rect.X).Top(m.Rect.Y).Width(m.Rect.W).Height(m.Rect.H).
			Radius(BarRadius).
			// The bar is dark in both appearances, so it reads the dark
			// appearance's own surfaces: Slot is the raised non-text surface
			// the dark theme gives a block, and CardBorder is the hairline a
			// floating card wears. It borrows them rather than owning a third
			// dark material; the over-media plate is translucent, which we
			// ruled out.
			Background(theme.Slot(true)).
			Border(1, theme.CardBorder(true)).
			Opacity(m.Veil).
			IgnoreInput(!m.Open)
		if m.Open {
			box = box.Shadow(0, 8, 24, -2, ui.RGBA(shade.R, shade.G, shade.B, float32(shade.A)*m.Veil))
		}
		// The buttons are flat on the bar: the surface is their ground, and
		// only the pointer or the selection lifts one into a chip. The frame
		// stays transparent: a Themed fills with its background by default,
		// which would paint over the pill.
		box.Children(func() {
			ui.Themed(ctx, &t).Fill().Background(ui.Transparent).Children(func() {
				// Fill, not an explicit height: the hairline is laid out inside the
				// box, so the content area is the bar less two DIP. A row
				// written to the outer height would overflow it by the same
				// two and clip the bottom, leaving the chip high in the bar.
				ui.Row(ctx).Fill().Justify(ui.Center).AlignItems(ui.Center).Gap(ButtonGap).Children(func() {
					for _, b := range m.Buttons {
						barButton(ctx, b)
					}
				})
			})
		})
	})
}
