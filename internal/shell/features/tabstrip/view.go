// Package tabstrip is a clean-room tab strip. It receives a Model, paints
// pills and reports Activate/Close/Move/New/Back/Forward. It does not own
// documents, sessions or the page surface.
package tabstrip

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// Mode is the host layout the strip serves.
type Mode uint8

const (
	Card Mode = iota
	Flat
	Strip
)

// Style picks the surface relationship.
type Style uint8

const (
	Inline Style = iota
	Floating
	Chrome
)

// Tab is one open document.
type Tab struct {
	ID        string
	Title     string
	Path      string
	Active    bool
	Dirty     bool
	Image     bool
	Type      string
	Thumbnail *ui.Bitmap
}

// Model is one strip frame.
type Model struct {
	Mode        Mode
	Style       Style
	Tabs        []Tab
	ShowHome    bool
	HomeActive  bool
	ShowHistory bool
	CanBack     bool
	CanForward  bool
	ShowInfo    bool
	ShowMore    bool
	Surface     s.Color
	RightInset  float32
	HideTooltip bool
	State       *State
	Dispatch    func(Action)
}

// State is the drag in flight.
type State struct {
	Dragging *ui.Signal[string]
	Pointer  *ui.Signal[ui.Point]
}

// NewState makes an idle drag state.
func NewState() *State {
	return &State{Dragging: ui.NewSignal(""), Pointer: ui.NewSignal(ui.Point{})}
}

// ActionKind names an intent.
type ActionKind uint8

const (
	Activate ActionKind = iota + 1
	Close
	New
	Home
	Back
	Forward
	Info
	More
	MoveTab
)

// Action is one intent.
type Action struct {
	Kind  ActionKind
	TabID string
	Index int
}

const (
	barHeight float32 = theme.ChromeBand
	tabHeight float32 = 36
	tabRadius float32 = 16
	tabPadX   float32 = 12
	tabGap    float32 = 4
	barGap    float32 = 4
	tabClose  float32 = 16
	barPad    float32 = 8
)

// Render paints the strip.
func Render(m Model) {
	c := ui.Current()
	if c == nil {
		return
	}
	dark := c.Theme().Dark
	surface := m.Surface
	if surface == (s.Color{}) {
		surface = theme.Canvas(dark)
	}
	bar := ui.Row().Style(
		s.Height(barHeight), s.Width(s.Fill), s.NoShrink(true),
		s.Gap(barGap), s.Align(s.Center), s.Padding(0, barPad, 0, barPad),
	)
	if m.RightInset > 0 {
		bar.Style(s.Padding(0, 0, 0, barPad))
	}
	bar.Children(func() {
		if m.ShowHistory {
			nav("‹", i18n.ToolbarBack(), m.CanBack, func() { emit(m.Dispatch, Action{Kind: Back}) }, dark)
			nav("›", i18n.ToolbarForward(), m.CanForward, func() { emit(m.Dispatch, Action{Kind: Forward}) }, dark)
		}
		if m.ShowHome {
			home(m.HomeActive, dark, func() { emit(m.Dispatch, Action{Kind: Home}) })
		}
		scroll := ui.ScrollView().Style(
			s.Direction(s.Horizontal), s.Overflow(s.ScrollX),
			s.Grow(1), s.MinWidth(0), s.Height(tabHeight),
		).Scrollbars(false)
		scroll.Children(func() {
			row := ui.Row().Style(
				s.Height(tabHeight), s.NoShrink(true), s.Gap(tabGap), s.Align(s.Center),
			)
			row.Children(func() {
				for i, tab := range m.Tabs {
					pill(m, tab, i, dark)
				}
			})
		})
		plus(m.Dispatch, dark)
		if m.ShowInfo {
			iconButton("信息", "ⓘ", func() { emit(m.Dispatch, Action{Kind: Info}) }, dark)
		}
		if m.ShowMore {
			iconButton("更多", "⋯", func() { emit(m.Dispatch, Action{Kind: More}) }, dark)
		}
	})
}

func pill(m Model, tab Tab, index int, dark bool) {
	title := ui.Text(tab.Title).Style(
		s.FontSize(13), s.SingleLine(true), s.Ellipsis("…"),
		s.MinWidth(0),
	)
	title = dnd.Carries(title, dnd.Item{Kind: dnd.Note, ID: tab.Path, Tab: tab.ID, Label: tab.Title}, dnd.FromTabs)
	// Width is the old strip's arithmetic: text, leading icon slot, close,
	// and the two end paddings. It is measured once per pill, not per frame.
	text := ui.Current().ShapeText(tab.Title, s.Of(s.FontSize(13), s.FontWeight(400)), 0).Width
	w := tabPadX + 14 + 8 + text + 8 + tabClose + tabPadX
	if w > 240 {
		w = 240
	}

	bg := s.Color{}
	if tab.Active {
		switch m.Style {
		case Chrome:
			bg = theme.Paper(dark)
		case Inline:
			bg = theme.SidebarSelected(dark).Over(theme.Paper(dark))
		default:
			bg = theme.Paper(dark)
		}
	}
	b := ui.ButtonBase().Key("tabstrip-pill-"+tab.ID).Style(
		s.Width(w), s.Height(tabHeight), s.NoShrink(true),
		s.Padding(0, tabPadX, 0, tabPadX), s.Gap(8), s.Align(s.Center),
		s.Radius(tabRadius), s.Cursor(s.CursorPointer),
	)
	if bg != (s.Color{}) {
		b.Style(s.Background(bg))
	} else {
		b.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
	}
	b.OnClick(func() { emit(m.Dispatch, Action{Kind: Activate, TabID: tab.ID}) })
	b.OnDrop(func(carried dnd.Carried, _ ui.Point) {
		if carried.From == dnd.FromTabs && carried.Tab != "" {
			emit(m.Dispatch, Action{Kind: MoveTab, TabID: carried.Tab, Index: index})
		}
	})
	b = dnd.Carries(b, dnd.Item{Kind: dnd.Note, ID: tab.Path, Tab: tab.ID, Label: tab.Title}, dnd.FromTabs)
	b.Children(func() {
		ui.Text(tab.Title).Style(
			s.FontSize(13), s.SingleLine(true), s.Ellipsis("…"),
			s.Grow(1), s.MinWidth(0), s.TextColor(ink(dark, tab.Active)),
		)
		if tab.Dirty {
			ui.Text("•").Style(s.FontSize(13), s.TextColor(ink(dark, true)))
		}
		close := ui.ButtonBase().Key("tabstrip-close-"+tab.ID).Style(
			s.Width(tabClose), s.Height(tabClose), s.Padding(0), s.Radius(4),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		).Label("关闭 " + tab.Title).Tooltip("关闭 " + tab.Title)
		close.OnClick(func() { emit(m.Dispatch, Action{Kind: Close, TabID: tab.ID}) })
		close.Children(func() {
			ui.Text("×").Style(s.FontSize(14), s.TextColor(ink(dark, tab.Active)))
		})
	})
	_ = time.Millisecond
}

func ink(dark, active bool) s.Color {
	if active {
		return theme.SidebarText(dark)
	}
	return theme.SidebarIcon(dark)
}

func nav(glyph, label string, enabled bool, onClick func(), dark bool) {
	b := ui.ButtonBase().Label(label).Tooltip(label).Style(
		s.Width(28), s.Height(barHeight-8), s.Padding(0), s.Radius(6),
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
	b.Children(func() { ui.Text(glyph).Style(s.FontSize(16), s.TextColor(theme.SidebarIcon(dark))) })
}

func home(active bool, dark bool, onClick func()) {
	b := ui.ButtonBase().Label("主页").Tooltip("主页").Style(
		s.Width(tabHeight), s.Height(tabHeight), s.Padding(0), s.Radius(tabRadius),
	)
	if active {
		b.Style(s.Background(theme.Paper(dark)))
	}
	b.OnClick(onClick)
	b.Children(func() { ui.Text("⌂").Style(s.FontSize(16), s.TextColor(ink(dark, active))) })
}

func iconButton(label, glyph string, onClick func(), dark bool) {
	b := ui.ButtonBase().Label(label).Tooltip(label).Style(
		s.Width(28), s.Height(barHeight-8), s.Padding(0), s.Radius(6),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	b.OnClick(onClick)
	b.Children(func() { ui.Text(glyph).Style(s.FontSize(16), s.TextColor(theme.SidebarIcon(dark))) })
}

func plus(dispatch func(Action), dark bool) {
	b := ui.ButtonBase().Label("新建文档").Tooltip("新建文档").Style(
		s.Width(28), s.Height(barHeight-8), s.Padding(0), s.Radius(6),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	b.OnClick(func() { emit(dispatch, Action{Kind: New}) })
	b.Children(func() { ui.Text("+").Style(s.FontSize(16), s.TextColor(theme.SidebarIcon(dark))) })
}

func emit(dispatch func(Action), action Action) {
	if dispatch != nil {
		dispatch(action)
	}
}
