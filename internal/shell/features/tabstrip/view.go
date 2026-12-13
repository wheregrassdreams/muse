// Package tabsview is the thin tab strip. It draws a row of pills, routes
// activate/close/reorder intents and nothing else: no reorder springs, no
// join/clip geometry, no strip-owned animation state.
package tabstrip

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// Tab is one pill.
type Tab struct {
	ID     string
	Title  string
	Active bool
	Dirty  bool
}

// Kind is the intent a pill emits.
type Kind uint8

const (
	Activate Kind = iota + 1
	Close
	Move
	Back
	Forward
	New
)

// Action is one tab intent. Index is the target position for Move.
type Action struct {
	Kind  Kind
	TabID string
	Index int
}

// Model is one frame of the strip.
type Model struct {
	Tabs        []Tab
	ShowHistory bool
	CanBack     bool
	CanForward  bool
	State       *State
	Dispatch    func(Action)
}

// State is the drag in flight. The strip reads it through bindings, so the
// ghost follows the pointer without rebuilding the row.
type State struct {
	Dragging *ui.Signal[string]
	Pointer  *ui.Signal[ui.Point]
	From     *ui.Signal[int]
	Target   *ui.Signal[int]
	Scroll   *ui.ScrollState
}

// NewState makes an idle drag state.
func NewState() *State {
	return &State{
		Dragging: ui.NewSignal(""),
		Pointer:  ui.NewSignal(ui.Point{}),
		From:     ui.NewSignal(-1),
		Target:   ui.NewSignal(-1),
		Scroll:   ui.NewScrollState(),
	}
}

const (
	pillH   float32 = 36
	pillW   float32 = 168
	pillPad float32 = 10
	gap     float32 = 6
)

// Render draws the strip. The caller owns the rect; the row fills it.
func Render(m Model) {
	root := ui.Box().Style(s.Width(s.Fill), s.Height(pillH), s.NoShrink(true))
	root.Children(func() {
		row := ui.Row().Style(
			s.Height(pillH), s.NoShrink(true),
			s.Gap(gap), s.Align(s.Center), s.Padding(0, 0, 0, 0),
		)
		if m.State != nil {
			row.OnDragMove(func(carried dnd.Carried, at ui.Point) {
				if carried.From != dnd.FromTabs || carried.Tab == "" {
					return
				}
				if x, y, ok := row.WindowToLocal(at.X, at.Y); ok {
					m.State.Dragging.Set(carried.Tab)
					m.State.Pointer.Set(ui.Point{X: x, Y: y})
					from := -1
					for i, tab := range m.Tabs {
						if tab.ID == carried.Tab {
							from = i
							break
						}
					}
					if from >= 0 {
						m.State.From.Set(from)
						target := int((x + 1) / (pillW + gap))
						if target < 0 {
							target = 0
						}
						if target > len(m.Tabs)-1 {
							target = len(m.Tabs) - 1
						}
						m.State.Target.Set(target)
					}
				}
			})
		}
		row.Children(func() {
			if m.ShowHistory {
				navButton("‹", "后退", m.CanBack, func() { emit(m.Dispatch, Action{Kind: Back}) })
				navButton("›", "前进", m.CanForward, func() { emit(m.Dispatch, Action{Kind: Forward}) })
			}
			for i, tab := range m.Tabs {
				renderPill(m, tab, i, root)
			}
			plus := ui.ButtonBase().Key("tabstrip-new").Label("新建文档").Tooltip("新建文档").
				Style(s.Width(32), s.Height(pillH), s.Padding(0), s.Radius(6),
					s.Hover(s.Background(s.Palette.SurfaceHover)))
			plus.OnClick(func() { emit(m.Dispatch, Action{Kind: New}) })
			plus.Children(func() {
				ui.Text("+").Style(s.FontSize(16), s.TextColor(s.Palette.Text))
			})
		})
		if m.State != nil {
			renderGhost(m)
		}
	})
}

func renderPill(m Model, tab Tab, index int, root ui.Element) {
	dark := ui.Current().Theme().Dark
	active := tab.Active
	ink := theme.SidebarText(dark)
	if !active {
		ink = theme.SidebarIcon(dark)
	}
	bg := s.Color{}
	if active {
		bg = theme.Paper(dark)
	}

	pill := ui.ButtonBase().Key("tabsview-pill-"+tab.ID).Style(
		s.Height(pillH), s.NoShrink(true),
		s.Padding(0, pillPad, 0, pillPad), s.Gap(8),
		s.Align(s.Center), s.Radius(6), s.Cursor(s.CursorPointer),
		ui.Animate(&ui.Transition{Position: true, Width: true, Opacity: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}),
	)
	if m.State != nil {
		pill.Style(
			s.Width(pillW),
			s.Opacity(func() float32 {
				if m.State.Dragging.Get() == tab.ID {
					return 0.35
				}
				return 1
			}),
			s.MarginLeft(func() float32 {
				return gapShift(index, m.State.From.Get(), m.State.Target.Get())
			}),
		)
	} else {
		pill.Style(s.Width(pillW))
	}
	if bg != (s.Color{}) {
		pill.Style(s.Background(bg))
	} else {
		pill.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
	}
	pill.OnClick(func() { emit(m.Dispatch, Action{Kind: Activate, TabID: tab.ID}) })
	pill.OnDrop(func(carried dnd.Carried, _ ui.Point) {
		defer func() {
			if m.State != nil {
				m.State.Dragging.Set("")
			}
		}()
		if carried.From == dnd.FromTabs && carried.Tab != "" {
			emit(m.Dispatch, Action{Kind: Move, TabID: carried.Tab, Index: index})
		}
	})
	pill = dnd.Carries(pill, dnd.Item{Tab: tab.ID}, dnd.FromTabs)
	if m.State != nil {
		pill.OnDragging(func(on bool) {
			if on {
				m.State.Dragging.Set(tab.ID)
				m.State.From.Set(index)
				m.State.Target.Set(index)
			} else {
				m.State.Dragging.Set("")
			}
		})
		pill.OnDragMove(func(_ dnd.Carried, at ui.Point) {
			if x, y, ok := root.WindowToLocal(at.X, at.Y); ok {
				m.State.Dragging.Set(tab.ID)
				m.State.Pointer.Set(ui.Point{X: x, Y: y})
			}
		})
	}
	pill.Children(func() {
		ui.Text(tab.Title).Style(
			s.FontSize(13), s.SingleLine(true), s.Ellipsis("…"),
			s.Grow(1), s.MinWidth(0), s.TextColor(ink),
		)
		if tab.Dirty {
			ui.Text("•").Style(s.FontSize(13), s.TextColor(ink))
		}
		close := ui.ButtonBase().Key("tabsview-close-"+tab.ID).Style(
			s.Width(20), s.Height(20), s.Padding(0), s.Radius(4),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		).Label("关闭 " + tab.Title).Tooltip("关闭 " + tab.Title)
		close.OnClick(func() { emit(m.Dispatch, Action{Kind: Close, TabID: tab.ID}) })
		close.Children(func() {
			ui.Text("×").Style(s.FontSize(14), s.TextColor(ink))
		})
	})
}

func emit(dispatch func(Action), action Action) {
	if dispatch != nil {
		dispatch(action)
	}
}

func navButton(glyph, label string, enabled bool, onClick func()) {
	b := ui.ButtonBase().Label(label).Tooltip(label).Style(
		s.Width(28), s.Height(pillH), s.Padding(0), s.Radius(6),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	if !enabled {
		b.Style(s.Opacity(0.4))
	}
	b.OnClick(func() {
		if enabled {
			onClick()
		}
	})
	b.Children(func() {
		ui.Text(glyph).Style(s.FontSize(16), s.TextColor(s.Palette.Text))
	})
}

// renderGhost draws the pill under the pointer. It sits outside the row, so
// the strip's own clip and gaps never cut it.
func renderGhost(m Model) {
	st := m.State
	ui.Show(func() bool { return st.Dragging.Get() != "" }, func() {
		title := ""
		for _, tab := range m.Tabs {
			if tab.ID == st.Dragging.Get() {
				title = tab.Title
				break
			}
		}
		ui.Box().Key("tabstrip-ghost").Style(
			s.Position(s.Absolute), s.Width(pillW), s.Height(pillH),
			s.Radius(8), s.Background(theme.Paper(ui.Current().Theme().Dark)),
			s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Spread: -6, Color: s.RGBA(0, 0, 0, 0.35)}),
			s.Left(func() float32 {
				return st.Pointer.Get().X - pillW/2
			}),
			s.Top(func() float32 {
				return st.Pointer.Get().Y - pillH/2
			}),
			s.Padding(0, pillPad, 0, pillPad), s.Align(s.Center),
		).IgnoreInput(true).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.SingleLine(true), s.Ellipsis("…"),
				s.TextColor(theme.SidebarText(ui.Current().Theme().Dark)))
		})
	})
}

// gapShift opens the target gap by pushing later pills once the dragged pill
// leaves the flow. It is pure so the strip's tests do not need a drag.
func gapShift(i, from, target int) float32 {
	if from < 0 || target < 0 || from == target || i == from {
		return 0
	}
	if target > from {
		if i > target {
			return pillW + gap
		}
		return 0
	}
	if i >= target {
		return pillW + gap
	}
	return 0
}
