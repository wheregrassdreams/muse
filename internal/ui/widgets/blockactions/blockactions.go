// Package blockactions draws the generic chrome every block type reuses: the
// row of small controls at a block's own top-right corner, shown while the
// block is hovered or focused. It is drawing code only: the caller says what
// the actions are and runs them through Run, so no block type owns a private
// overlay look.
package blockactions

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/actionbutton"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/reveal"
	"github.com/wheregrassdreams/tarn/internal/ui/zlayers"
)

const (
	// DefaultPadding is the inset from the block's top and right edges when
	// Model.Padding is left zero. One inset, 8, for every block type: the
	// anchor is the block's own box, not the viewport's edge.
	DefaultPadding float32 = 8
	// Gap is the room between two controls. Four DIPs is the inspector row's
	// gap, and the row-action rank's own step on the 4 DIP grid.
	Gap float32 = 4
)

// Action is one thing a block offers while it is hovered or focused. An
// action with Text draws as a text chip in the same plate; one with Icon draws
// the 14 DIP mark. Text and Icon are alternatives, not a pair.
type Action struct {
	ID       string // stable across frames, unique in the row
	Label    string
	Icon     *ui.SVG
	Text     string
	Selected bool
	Danger   bool
	// Hidden reserves the action's place without showing it, for a state in
	// which the action cannot run (the diagram preview while the source
	// shows). The row does not move when it comes back (§24g).
	Hidden bool
	Run    func()
}

// Model is a block's action row.
type Model struct {
	// Bounds is the block's own box in the caller's coordinate space; the
	// actions sit at its top-right corner, inset by Padding. Render places
	// them in an Overlay, so that space is the window's DIPs: a caller that
	// scrolls its blocks converts their box before calling.
	Bounds  ui.Rect
	Actions []Action
	// Dark is the appearance the block is drawn on: the buttons take it even
	// when the theme around them has not caught up.
	Dark bool
	// Plate is the surface every control in the row wears: paper on flat
	// paper, the over-media plate where the row floats over a picture.
	Plate   actionbutton.Plate
	Visible bool
	Padding float32 // 0 = DefaultPadding
	Size    float32 // 0 = DefaultSize
}

// Width is how much room a row of actions needs, so a caller can decide
// whether the block is wide enough to hold it before drawing.
func Width(actions []Action, size float32) float32 {
	if len(actions) == 0 {
		return 0
	}
	width := float32(0)
	for _, action := range actions {
		width += actionbutton.Width(action.Text, size)
	}
	return width + float32(len(actions)-1)*Gap
}

// Render draws the block's actions in one row at the block's top-right corner,
// right to left as they are listed, and reports whether any was clicked.
//
// It draws nothing when the block is not Visible or has no actions. Dark is
// the appearance the caller sees the block on: the buttons take it even when
// the surrounding theme has not caught up, while the caller's accent and
// danger colours still come from its theme.
func Render(m Model) bool {
	c := ui.Current()
	if !m.Visible || len(m.Actions) == 0 || m.Bounds.W <= 0 || m.Bounds.H <= 0 {
		return false
	}
	padding := m.Padding
	if padding <= 0 {
		padding = DefaultPadding
	}
	size := actionbutton.Size(m.Size)
	rowWidth := Width(m.Actions, size)
	left := m.Bounds.X + m.Bounds.W - padding - rowWidth
	top := m.Bounds.Y + padding

	clicked := false
	zlayers.Build(zlayers.BlockToolbar, func() {
		// The buttons read their paper, ink and border from the theme. Turn
		// the caller's theme to the block's appearance for the row, and leave
		// the frame transparent: a Themed fills with the theme's background by
		// default, which would paint over the block it decorates.
		t := *c.Theme()
		t.Dark = m.Dark
		// TODO(mygo 1.0): ui.Themed takes a signal in 1.0, not a pointer: keep t in a *ui.Signal and pass it
		// TODO(mygo 1.0): .Left(left) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Width(rowWidth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		frame := ui.Themed(&t).Style(s.Position(s.Absolute), s.Left(left), s.Top(top), s.Width(rowWidth), s.Height(size), s.Background(s.Transparent))
		frame.Children(func() {
			// Reverse, so the first action listed is the rightmost: a block's
			// first action is its primary one, nearest the corner.
			// TODO(mygo 1.0): .Width(rowWidth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Height(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			row := ui.Row().Style(s.Width(rowWidth), s.Height(size), s.Gap(Gap), s.Align(s.Center), s.Reverse(true))
			row.Children(func() {
				for _, action := range m.Actions {
					action := action
					shown := !action.Hidden
					if action.Text != "" {
						chip := actionbutton.RenderChip(actionbutton.Chip{
							Key:      action.ID,
							Text:     action.Text,
							Label:    action.Label,
							Plate:    m.Plate,
							Selected: action.Selected,
							Size:     size,
							OnClick: func() {
								clicked = true
								if action.Run != nil {
									action.Run()
								}
							},
						})
						reveal.Control(chip, shown)
					} else {
						button := actionbutton.Render(actionbutton.Model{
							Key:      action.ID,
							Icon:     action.Icon,
							Label:    action.Label,
							Shape:    actionbutton.Squircle,
							Size:     size,
							Plate:    m.Plate,
							Selected: action.Selected,
							Danger:   action.Danger,
							OnClick: func() {
								clicked = true
								if action.Run != nil {
									action.Run()
								}
							},
						})
						button.Shrink(0)
						reveal.Control(button, shown)
					}
				}
			})
		})
	})
	return clicked
}
