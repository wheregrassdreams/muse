// Package blockactions draws the generic chrome every block type reuses: the
// row of small icon buttons at a block's top-right corner, shown while the
// block is hovered or selected. It is drawing code only: the caller says what
// the actions are and runs them through Run, so no block type owns a private
// overlay look.
package blockactions

import (
	"github.com/egoist/mygo/ui"
	"muse/nativeui/workbench/framework/components/actionbutton"
	"muse/nativeui/workbench/framework/zlayers"
)

const (
	// DefaultPadding is the inset from the block's top and right edges when
	// Model.Padding is left zero.
	DefaultPadding float32 = 8
	// Gap is the room between two buttons. Six DIPs keeps a row of three
	// compact while their rounded corners stay apart.
	Gap float32 = 6
)

// Action is one thing a block offers while it is hovered or selected.
type Action struct {
	ID     string // stable across frames, unique in the row
	Label  string
	Icon   *ui.SVG
	Danger bool
	Run    func()
}

// Model is a block's action row.
type Model struct {
	// Bounds is the block's box in the caller's coordinate space; the actions
	// sit at its top-right corner, inset by Padding. Render places them in an
	// Overlay, so that space is the window's DIPs: a caller that scrolls its
	// blocks converts their box before calling.
	Bounds  ui.Rect
	Actions []Action
	// Dark is the appearance the block is drawn on: the buttons take it even
	// when the theme around them has not caught up.
	Dark bool
	// Frost is the surface every button in the row wears: paper on flat paper,
	// glass where the row floats over a picture or another backdrop.
	Frost   actionbutton.Frost
	Visible bool
	Padding float32 // 0 = DefaultPadding
	Size    float32 // 0 = 30
}

// Render draws the block's actions in one row at the block's top-right corner,
// right to left as they are listed, and reports whether any was clicked.
//
// It draws nothing when the block is not Visible or has no actions. Dark is
// the appearance the caller sees the block on: the buttons take it even when
// the surrounding theme has not caught up, while the caller's accent and
// danger colours still come from its theme.
func Render(c *ui.Context, m Model) bool {
	if !m.Visible || len(m.Actions) == 0 || m.Bounds.W <= 0 || m.Bounds.H <= 0 {
		return false
	}
	padding := m.Padding
	if padding <= 0 {
		padding = DefaultPadding
	}
	size := actionbutton.Size(m.Size)
	rowWidth := float32(len(m.Actions))*size + float32(len(m.Actions)-1)*Gap
	left := m.Bounds.X + m.Bounds.W - padding - rowWidth
	top := m.Bounds.Y + padding

	clicked := false
	zlayers.Build(c, zlayers.BlockToolbar, func() {
		// The buttons read their paper, ink and border from the theme. Turn
		// the caller's theme to the block's appearance for the row, and leave
		// the frame transparent: a Themed fills with the theme's background by
		// default, which would paint over the block it decorates.
		t := *c.Theme()
		t.Dark = m.Dark
		frame := ui.Themed(c, &t).Absolute().Left(left).Top(top).
			Width(rowWidth).Height(size).Background(ui.Transparent)
		frame.Children(func() {
			// Reverse, so the first action listed is the rightmost: a block's
			// first action is its primary one, nearest the corner.
			row := ui.Row(c).Width(rowWidth).Height(size).Gap(Gap).
				AlignItems(ui.Center).Reverse()
			row.Children(func() {
				for _, action := range m.Actions {
					action := action
					button := actionbutton.Render(c, actionbutton.Model{
						Key:    action.ID,
						Icon:   action.Icon,
						Label:  action.Label,
						Shape:  actionbutton.Squircle,
						Size:   size,
						Frost:  m.Frost,
						Danger: action.Danger,
						OnClick: func() {
							clicked = true
							if action.Run != nil {
								action.Run()
							}
						},
					})
					button.Shrink(0)
				}
			})
		})
	})
	return clicked
}
