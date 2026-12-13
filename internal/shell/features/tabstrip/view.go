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
	icons "github.com/wheregrassdreams/tarn/internal/ui/icons"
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
	CloseOthers
	CopyPath
	CopyLink
	Reveal
	OpenInNewWindow
)

// Action is one intent.
type Action struct {
	Kind  ActionKind
	TabID string
	Index int
	Path  string
	Label string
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
		if m.State != nil && m.State.Scroll != nil {
			scroll = scroll.TrackScroll(m.State.Scroll)
		}
		scroll.Children(func() {
			row := ui.Row().Style(
				s.Height(tabHeight), s.NoShrink(true), s.Gap(tabGap), s.Align(s.Center),
			)
			row.Children(func() {
				for i, tab := range m.Tabs {
					pill(m, tab, i, dark, row)
				}
				plus(m.Dispatch, dark)
			})
		})
		if m.ShowInfo {
			iconButton("信息", "ⓘ", func() { emit(m.Dispatch, Action{Kind: Info}) }, dark)
		}
		if m.ShowMore {
			iconButton("更多", "⋯", func() { emit(m.Dispatch, Action{Kind: More}) }, dark)
		}
	})
	if m.State != nil {
		ghost(m)
	}
}

func ghost(m Model) {
	st := m.State
	ui.Overlay(func() {
		title := ""
		for _, tab := range m.Tabs {
			if tab.ID == st.Dragging.Get() {
				title = tab.Title
				break
			}
		}
		dark := ui.Current().Theme().Dark
		ui.Box().Key("tabstrip-ghost").Style(
			s.Position(s.Absolute), s.Width(180), s.Height(tabHeight),
			s.Radius(tabRadius), s.Background(theme.Paper(dark)),
			s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Spread: -6, Color: s.RGBA(0, 0, 0, 0.35)}),
			s.Left(func() float32 { return st.Pointer.Get().X - 90 }),
			s.Top(func() float32 { return st.Pointer.Get().Y - tabHeight/2 }),
			s.Padding(0, tabPadX, 0, tabPadX), s.Align(s.Center),
			s.Opacity(func() float32 {
				if st.Dragging.Get() == "" {
					return 0
				}
				return 1
			}),
		).IgnoreInput(true).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.SingleLine(true), s.Ellipsis("…"),
				s.TextColor(theme.SidebarText(dark)))
		})
	})
}

func tabWidth(tabs []Tab, index int) float32 {
	if index < 0 || index >= len(tabs) {
		return 160
	}
	text := ui.Current().ShapeText(tabs[index].Title, s.Of(s.FontSize(13), s.FontWeight(400)), 0).Width
	w := tabPadX + 14 + 8 + text + 8 + tabClose + tabPadX
	if w > 240 {
		w = 240
	}
	return w
}

func gapShift(i, from, target int) float32 {
	if from < 0 || target < 0 || from == target || i == from {
		return 0
	}
	if target > from {
		if i > target {
			return 180
		}
		return 0
	}
	if i >= target {
		return 180
	}
	return 0
}

func pill(m Model, tab Tab, index int, dark bool, row ui.Element) {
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
	b.ContextMenu(func(menu *ui.Menu) {
		menu.Item(i18n.CommonClose()).OnClick(func() { emit(m.Dispatch, Action{Kind: Close, TabID: tab.ID}) })
		menu.Item(i18n.TabsCloseOthers()).Disabled(len(m.Tabs) <= 1).OnClick(func() {
			emit(m.Dispatch, Action{Kind: CloseOthers, TabID: tab.ID})
		})
		menu.Item(i18n.CommonRevealInSidebar()).Disabled(tab.Path == "").OnClick(func() {
			emit(m.Dispatch, Action{Kind: Reveal, TabID: tab.ID, Path: tab.Path})
		})
		menu.Item(i18n.CommonCopyLink()).Disabled(tab.Path == "").OnClick(func() {
			emit(m.Dispatch, Action{Kind: CopyLink, TabID: tab.ID, Path: tab.Path, Label: tab.Title})
		})
		menu.Item(i18n.DocumentCopyPathMenu()).Disabled(tab.Path == "").OnClick(func() {
			emit(m.Dispatch, Action{Kind: CopyPath, TabID: tab.ID, Path: tab.Path})
		})
	})
	b.OnDrop(func(carried dnd.Carried, _ ui.Point) {
		if carried.From == dnd.FromTabs && carried.Tab != "" {
			emit(m.Dispatch, Action{Kind: MoveTab, TabID: carried.Tab, Index: index})
		}
	})
	b = dnd.Carries(b, dnd.Item{Kind: dnd.Note, ID: tab.Path, Tab: tab.ID, Label: tab.Title}, dnd.FromTabs)
	if m.State != nil {
		b.Style(
			s.Opacity(func() float32 {
				if m.State.Dragging.Get() == tab.ID {
					return 0.35
				}
				return 1
			}),
			s.MarginLeft(func() float32 {
				return gapShift(index, m.State.From.Get(), m.State.Target.Get())
			}),
			ui.Animate(&ui.Transition{Position: true, Opacity: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}),
		)
		b.OnDragging(func(on bool) {
			if !on {
				m.State.Dragging.Set("")
			}
		})
		b.OnDragMove(func(carried dnd.Carried, at ui.Point) {
			if carried.From != dnd.FromTabs {
				return
			}
			if x, y, ok := row.WindowToLocal(at.X, at.Y); ok {
				m.State.Dragging.Set(tab.ID)
				m.State.Pointer.Set(ui.Point{X: x, Y: y})
				target := int((x + 1) / (tabWidth(m.Tabs, index) + tabGap))
				if target < 0 {
					target = 0
				}
				if target > len(m.Tabs)-1 {
					target = len(m.Tabs) - 1
				}
				m.State.Target.Set(target)
			}
		})
	}
	b.Children(func() {
		icon := ui.Icon(icons.Note()).Style(
			s.Width(14), s.Height(14), s.NoShrink(true),
			s.TextColor(ink(dark, tab.Active)),
		)
		_ = icon
		title := ui.Text(tab.Title).Style(
			s.FontSize(13), s.SingleLine(true), s.Ellipsis("…"),
			s.Grow(1), s.MinWidth(0), s.TextColor(ink(dark, tab.Active)),
		)
		title = dnd.Carries(title, dnd.Item{Kind: dnd.Note, ID: tab.Path, Tab: tab.ID, Label: tab.Title}, dnd.FromTabs)
		if tab.Dirty {
			ui.Text("•").Style(s.FontSize(13), s.TextColor(ink(dark, true)))
		}
		if !tab.Active {
			return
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
