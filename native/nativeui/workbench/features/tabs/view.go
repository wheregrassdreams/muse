// Package tabs renders the document tab bar that the shell places above the
// editor canvas. It is a pure view: it draws a ViewModel and reports the
// user's intents as Actions, leaving navigation and document handling to the
// application shell.
package tabs

import (
	"github.com/egoist/mygo/ui"
	"muse/locales"
	icons "muse/nativeui/workbench/framework/components/icons"
	"muse/theme"
)

// Mode selects the layout the bar serves.
type Mode uint8

const (
	// Card is the floating-card layout: the bar sits on the canvas above the
	// editor card, with an optional Home button at the left.
	Card Mode = iota
	// Flat is the flush editor layout: back and forward move into the bar at
	// the left, information and more at the right.
	Flat
	// Strip is the browser-like chrome strip above a flush editor: tabs only,
	// history and document actions live in the editor's own header.
	Strip
)

// Style selects the tab surface treatment. The tabs package only paints the
// pills; the shell owns the surrounding paper or chrome.
type Style uint8

const (
	// Inline is a tab strip on the editor paper: the active tab is a quiet
	// grey pill.
	Inline Style = iota
	// Floating is a tab strip on the canvas: the active tab is paper.
	Floating
	// Chrome is a strip above a flush editor: tabs are flush with the paper
	// below, with rounded top corners only.
	Chrome
)

// Tab is one open document.
type Tab struct {
	ID     string
	Title  string
	Active bool
	Dirty  bool
}

// MenuItem is one entry of the flat bar's more menu.
type MenuItem struct {
	ID      string
	Label   string
	Enabled bool
}

// ViewModel is what the shell passes each frame. It holds presentation state
// only; hooks and document storage stay outside this package.
type ViewModel struct {
	Mode  Mode
	Style Style
	Tabs  []Tab
	// HomeActive marks the Home button as the current location, while a
	// collection home is shown instead of a tab.
	HomeActive bool
	// ShowHome draws the Home button in card mode.
	ShowHome bool
	// ShowHistory draws the flat bar's back and forward buttons.
	ShowHistory bool
	CanBack     bool
	CanForward  bool
	// ShowInfo and ShowMore draw the flat bar's trailing buttons.
	ShowInfo  bool
	ShowMore  bool
	MoreItems []MenuItem
	// Scroll keeps the horizontal strip's scrolling in the host's state.
	Scroll *ui.ScrollState
	// Surface is the colour behind the strip, which the overflow edges fade
	// into. Unset falls back to the theme background.
	Surface ui.Color
}

// ActionKind names a user intent.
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
)

// Action is one user intent. TabID is set for Activate and Close; ItemID for
// More.
type Action struct {
	Kind   ActionKind
	TabID  string
	ItemID string
}

const (
	barHeight  float32 = 44
	barPadding float32 = 8
	barGap     float32 = 4

	tabHeight   float32 = 28
	tabRadius   float32 = 7
	tabPadX     float32 = 7
	tabGap      float32 = 6
	tabInnerGap float32 = 5
	tabIcon     float32 = 14
	tabMinWidth float32 = 64
	tabMaxWidth float32 = 160
	tabClose    float32 = 12
	tabDot      float32 = 4

	controlSize float32 = 24
	navSize     float32 = 26

	// minDrag keeps a window-draggable strip after the plus in card mode;
	// minTrailing keeps the flat bar's trailing buttons off the plus.
	minDrag     float32 = 18
	minTrailing float32 = 8
)

// homeLabel names the Home button. The locale catalog has no key for it yet.
const homeLabel = "Home"

// Render draws the tab bar. The bar is transparent and exactly 44 high; the
// shell paints the canvas or strip behind it.
func Render(c *ui.Context, model ViewModel, dispatch func(Action)) {
	if c == nil {
		return
	}
	dark := c.Theme().Dark
	width, _ := c.Size()

	showTabs := len(model.Tabs) > 0
	leftWidth := float32(0)
	trailingWidth := float32(0)
	children := 1 // the plus
	if model.Mode == Flat {
		if model.ShowHistory {
			children += 2 // back and forward
			leftWidth += 2 * navSize
		}
		children++ // the trailing spacer
		trailingWidth += minTrailing
		if model.ShowInfo {
			children++
			trailingWidth += controlSize
		}
		if model.ShowMore {
			children++
			trailingWidth += controlSize
		}
	} else if model.ShowHome {
		children++
		leftWidth += navSize
	}
	if showTabs {
		children++
	}
	if model.Mode != Flat {
		children++ // the draggable spacer
		trailingWidth += minDrag
	}
	gaps := float32(children-1) * barGap

	available := width - 2*barPadding - leftWidth - controlSize - trailingWidth - gaps
	if available < 0 {
		available = 0
	}
	widths := allocateTabs(c, model.Tabs, available)
	stripWidth := float32(0)
	if len(widths) > 0 {
		for _, w := range widths {
			stripWidth += w
		}
		stripWidth += float32(len(widths)-1) * tabGap
	}

	bar := ui.Row(c).Height(barHeight).FillWidth().Shrink(0).
		Padding(0, barPadding, 0, barPadding).Gap(barGap).AlignItems(ui.Center)
	// Empty parts of the tab strip (above/below tabs and after the plus) drag
	// the window. The tab and button children keep their own hit targets.
	bar.DragWindow()
	bar.Children(func() {
		if model.Mode == Flat {
			if model.ShowHistory {
				navButton(c, icons.ChevronLeft(), locales.ToolbarBack(), model.CanBack, dispatch, Back)
				navButton(c, icons.Chevron(), locales.ToolbarForward(), model.CanForward, dispatch, Forward)
			}
		} else if model.ShowHome {
			homeButton(c, model.HomeActive, dark, dispatch)
		}
		if showTabs {
			if stripWidth > available {
				viewport := ui.Box(c).Width(available).Height(tabHeight).Shrink(0)
				viewport.Children(func() {
					scroll := ui.ScrollHorizontal(c).FillWidth().Height(tabHeight)
					if model.Scroll != nil {
						scroll = scroll.TrackScroll(model.Scroll)
						// The strip fades out at the edge it can still
						// scroll toward: by its own alpha, so nothing is
						// painted over the tabs' surface.
						scroll = scroll.MaskLinearGradient(tabEdgeMask(available, model.Scroll))
					}
					scroll.Children(func() {
						strip := ui.Row(c).Height(tabHeight).Width(stripWidth).Shrink(0).
							Gap(tabGap).AlignItems(ui.Center)
						strip.Children(func() {
							for i, tab := range model.Tabs {
								tabView(c, tab, widths[i], dark, model.Style, dispatch)
							}
						})
					})
				})
			} else {
				strip := ui.Row(c).Height(tabHeight).Width(stripWidth).Shrink(0).Clip().
					Gap(tabGap).AlignItems(ui.Center)
				strip.Children(func() {
					for i, tab := range model.Tabs {
						tabView(c, tab, widths[i], dark, model.Style, dispatch)
					}
				})
			}
		}
		plusButton(c, dispatch)
		if model.Mode == Flat {
			ui.Spacer(c)
			if model.ShowInfo {
				iconButton(c, icons.Info(), locales.DocumentInfo(), dispatch, Info)
			}
			if model.ShowMore {
				moreButton(c, model.MoreItems, dispatch)
			}
			return
		}
		ui.Spacer(c).DragWindow()
	})
}

// allocateTabs gives every tab its natural width. The strip scrolls when the
// sum exceeds the viewport instead of shrinking or clipping titles away.
func allocateTabs(c *ui.Context, tabs []Tab, available float32) []float32 {
	widths := make([]float32, len(tabs))
	for i, tab := range tabs {
		w := measureText(c, tab.Title) + 2*tabPadX + tabIcon + 2*tabInnerGap + tabClose
		if tab.Dirty {
			w += tabInnerGap + tabDot
		}
		widths[i] = min(max(w, tabMinWidth), tabMaxWidth)
	}
	return widths
}

// tabEdgeMask fades the strip where it overflows into the bar's background:
// 26 DIPs on the side it can still scroll toward, none on the other.
func tabEdgeMask(available float32, scroll *ui.ScrollState) ui.LinearGradient {
	black, clear := ui.RGB(0, 0, 0), ui.Transparent
	edge := min(26/max(available, 1), 0.5)
	var stops []ui.GradientStop
	if scroll.X > 0.5 {
		stops = append(stops, ui.GradientStop{Color: clear, At: 0}, ui.GradientStop{Color: black, At: edge})
	} else {
		stops = append(stops, ui.GradientStop{Color: black, At: 0})
	}
	if scroll.MaxX-scroll.X > 0.5 {
		stops = append(stops, ui.GradientStop{Color: black, At: 1 - edge}, ui.GradientStop{Color: clear, At: 1})
	} else {
		stops = append(stops, ui.GradientStop{Color: black, At: 1})
	}
	return ui.LinearGradient{Angle: 90, Stops: stops}
}

func measureText(c *ui.Context, text string) float32 {
	if text == "" {
		return 0
	}
	w, _ := c.MeasureText(0, ui.Span{Text: text, Size: 12.5, Weight: 500})
	return w
}

func tabView(c *ui.Context, tab Tab, width float32, dark bool, style Style, dispatch func(Action)) {
	height := float32(tabHeight)
	radius := []float32{tabRadius}
	switch style {
	case Chrome:
		height = 34
		radius = []float32{8, 8, 0, 0}
	}
	b := ui.ButtonBase(c).Width(width).Height(height).Shrink(0).Padding(0).
		Radius(radius...).Label(tab.Title).Tooltip(tab.Title)
	_, _, over := b.PointerPosition()
	hovered := over || b.Hovered()
	switch {
	case tab.Active && style == Inline:
		b.Background(theme.SidebarSelected(dark).Over(theme.Paper(dark)))
	case tab.Active:
		b.Background(theme.Paper(dark))
	case style == Chrome:
		b.Background(theme.SidebarSelected(dark).Over(theme.Chrome(dark)))
	case hovered:
		b.Background(c.Theme().SurfaceHover)
	}
	b.OnClick(func() { emit(dispatch, Action{Kind: Activate, TabID: tab.ID}) })
	b.Children(func() {
		ui.Row(c).Fill().Padding(0, tabPadX, 0, tabPadX).Gap(tabInnerGap).AlignItems(ui.Center).Children(func() {
			iconTint := theme.SidebarIcon(dark)
			if tab.Active {
				iconTint = theme.SidebarText(dark)
			}
			ui.Icon(c, icons.Note()).Size(tabIcon, tabIcon).Shrink(0).TextColor(iconTint)
			title := ui.Text(c, tab.Title).FontSize(12.5).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			switch {
			case tab.Active:
				title.FontWeight(500).TextColor(theme.SidebarText(dark))
			case hovered:
				title.TextColor(theme.SidebarText(dark))
			default:
				title.TextColor(theme.SidebarIcon(dark))
			}
			if tab.Dirty {
				ui.Box(c).Size(tabDot, tabDot).Radius(2.5).Shrink(0).Background(theme.SidebarIcon(dark))
			}
			closeButton(c, tab, dark, tab.Active || hovered, dispatch)
		})
	})
}

func closeButton(c *ui.Context, tab Tab, dark bool, visible bool, dispatch func(Action)) {
	b := ui.ButtonBase(c).Size(tabClose, tabClose).Shrink(0).Padding(0).Radius(4).
		Label(closeLabel(tab.Title)).Tooltip(locales.CommonClose())
	if !visible {
		b.Opacity(0).IgnoreInput(true)
	}
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.OnClick(func() { emit(dispatch, Action{Kind: Close, TabID: tab.ID}) })
	b.Children(func() {
		tint := theme.SidebarIcon(dark)
		if visible {
			tint = theme.SidebarText(dark)
		}
		ui.Icon(c, icons.Close()).Size(10, 10).TextColor(tint)
	})
}

// closeLabel keeps each close button addressable by its tab's title.
func closeLabel(title string) string {
	if title == "" {
		return locales.CommonClose()
	}
	return locales.CommonClose() + " " + title
}

func homeButton(c *ui.Context, active, dark bool, dispatch func(Action)) {
	b := ui.ButtonBase(c).Size(navSize, navSize).Shrink(0).Padding(0).Radius(6).
		Label(homeLabel).Tooltip(homeLabel)
	tint := theme.SidebarIcon(dark)
	if active {
		b.Background(theme.Paper(dark))
		b.Border(1, theme.PaperBorder(dark))
		tint = theme.SidebarText(dark)
	} else if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.OnClick(func() { emit(dispatch, Action{Kind: Home}) })
	b.Children(func() { ui.Icon(c, icons.Home()).Size(14, 14).TextColor(tint) })
}

func navButton(c *ui.Context, icon *ui.SVG, label string, enabled bool, dispatch func(Action), kind ActionKind) {
	tint := theme.SidebarIcon(c.Theme().Dark)
	if !enabled {
		tint = tint.Alpha(0.35)
	}
	b := ui.ButtonBase(c).Size(navSize, navSize).Shrink(0).Padding(0).Radius(6).
		Label(label).Tooltip(label)
	if enabled {
		if b.Hovered() {
			b.Background(c.Theme().SurfaceHover)
		}
		b.OnClick(func() { emit(dispatch, Action{Kind: kind}) })
	}
	b.Children(func() { ui.Icon(c, icon).Size(14, 14).TextColor(tint) })
}

func plusButton(c *ui.Context, dispatch func(Action)) {
	label := locales.DocumentNew()
	b := ui.ButtonBase(c).Size(controlSize, controlSize).Shrink(0).Padding(0).Radius(6).
		Label(label).Tooltip(label)
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.OnClick(func() { emit(dispatch, Action{Kind: New}) })
	b.Children(func() {
		ui.Icon(c, icons.Plus()).Size(14, 14).TextColor(theme.SidebarIcon(c.Theme().Dark))
	})
}

func iconButton(c *ui.Context, icon *ui.SVG, label string, dispatch func(Action), kind ActionKind) {
	b := ui.ButtonBase(c).Size(controlSize, controlSize).Shrink(0).Padding(0).Radius(6).
		Label(label).Tooltip(label)
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.OnClick(func() { emit(dispatch, Action{Kind: kind}) })
	b.Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(theme.SidebarIcon(c.Theme().Dark))
	})
}

func moreButton(c *ui.Context, items []MenuItem, dispatch func(Action)) {
	label := locales.DocumentMore()
	b := ui.ButtonBase(c).Size(controlSize, controlSize).Shrink(0).Padding(0).Radius(6).
		Label(label).Tooltip(label)
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, icons.More()).Size(14, 14).TextColor(theme.SidebarIcon(c.Theme().Dark))
	})
	b.Menu(func(menu *ui.Menu) {
		for _, item := range items {
			it := menu.Item(item.Label).ID(item.ID)
			if !item.Enabled {
				it.Disabled(true)
			}
			if it.Chosen() {
				emit(dispatch, Action{Kind: More, ItemID: item.ID})
			}
		}
	})
}

func emit(dispatch func(Action), action Action) {
	if dispatch != nil {
		dispatch(action)
	}
}
