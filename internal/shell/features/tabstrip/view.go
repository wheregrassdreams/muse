// Package tabsview is the thin tab strip. It draws a row of pills, routes
// activate/close/reorder intents and nothing else: no reorder springs, no
// join/clip geometry, no strip-owned animation state.
package tabstrip

import (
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
	Dispatch    func(Action)
}

const (
	pillH   float32 = 36
	pillW   float32 = 168
	pillPad float32 = 10
	gap     float32 = 6
)

// Render draws the strip. The caller owns the rect; the row fills it.
func Render(m Model) {
	row := ui.Row().Style(
		s.Height(pillH), s.Width(s.Fill), s.NoShrink(true),
		s.Gap(gap), s.Align(s.Center), s.Padding(0, 0, 0, 0),
	)
	row.Children(func() {
		if m.ShowHistory {
			navButton("‹", "后退", m.CanBack, func() { emit(m.Dispatch, Action{Kind: Back}) })
			navButton("›", "前进", m.CanForward, func() { emit(m.Dispatch, Action{Kind: Forward}) })
		}
		for i, tab := range m.Tabs {
			renderPill(m, tab, i)
		}
		plus := ui.ButtonBase().Key("tabstrip-new").Label("新建文档").Tooltip("新建文档").
			Style(s.Width(32), s.Height(pillH), s.Padding(0), s.Radius(6),
				s.Hover(s.Background(s.Palette.SurfaceHover)))
		plus.OnClick(func() { emit(m.Dispatch, Action{Kind: New}) })
		plus.Children(func() {
			ui.Text("+").Style(s.FontSize(16), s.TextColor(s.Palette.Text))
		})
	})
}

func renderPill(m Model, tab Tab, index int) {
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
		s.Width(pillW), s.Height(pillH), s.NoShrink(true),
		s.Padding(0, pillPad, 0, pillPad), s.Gap(8),
		s.Align(s.Center), s.Radius(6), s.Cursor(s.CursorPointer),
	)
	if bg != (s.Color{}) {
		pill.Style(s.Background(bg))
	} else {
		pill.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
	}
	pill.OnClick(func() { emit(m.Dispatch, Action{Kind: Activate, TabID: tab.ID}) })
	pill.OnDrop(func(carried dnd.Carried, _ ui.Point) {
		if carried.From == dnd.FromTabs && carried.Tab != "" {
			emit(m.Dispatch, Action{Kind: Move, TabID: carried.Tab, Index: index})
		}
	})
	pill = dnd.Carries(pill, dnd.Item{Tab: tab.ID}, dnd.FromTabs)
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
