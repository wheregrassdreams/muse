//go:build stylelab

package stylelab

import (
	"github.com/egoist/mygo/ui"

	"muse/nativeui/workbench/framework/wheelscope"
	"muse/theme"
)

// The window's own frame is fixed: the header and the two groups are all it
// shows, so extra height would only be empty paper. The measurements below are
// the card's: 14 DIP of padding on every side, a 24 DIP header, then a group
// per switch.
const (
	// The window is the card: no margin, no second chrome around it. Its
	// height grows with the sections other harnesses register, so one panel
	// holds every switch a lab build carries.
	WindowWidth = 336

	cardPadding  = 14
	headerSize   = 24
	groupGap     = 12
	labelGap     = 5
	segmentSize  = 28
	segmentInset = 2
)

// WindowHeight is the card's own height: the padding, the header and the two
// groups. RegisterSection adds a section's height to it before any window
// opens, so a panel with the font rows in it is taller.
var WindowHeight int = 300

// opt is one choice in a segmented group.
type opt struct {
	label string
	value string
}

var (
	iconOptions = []opt{
		{label: "Lucide", value: Lucide},
		{label: "Solar", value: Solar},
	}
	tabCloseOptions = []opt{
		{label: "Always", value: Resident},
		{label: "On hover", value: Hover},
	}
	guidesOptions = []opt{
		{label: "Off", value: GuideOff},
		{label: "On", value: GuideOn},
	}
	// The overlay's layers, each with its own colour so a stack of boxes is
	// read by hue rather than by counting. Chrome and page are on by default:
	// they are the two an edge audit starts from.
	groupRows = []struct {
		group string
		label string
	}{
		{GroupChrome, "Chrome"},
		{GroupPage, "Page"},
		{GroupTabs, "Tabs"},
		{GroupSidebar, "Sidebar"},
		{GroupContent, "Content"},
	}

	tabStyleOptions = []opt{
		{label: "Solid", value: Solid},
		{label: "Glass", value: Glass},
		{label: "Joined", value: Joined},
		{label: "Tint", value: Tinted},
	}

	// The fine mesh is a second, denser layer: useful when hunting a number
	// that is off the grid, too loud to judge an edge by.
	gridOptions = []opt{
		{label: "Off", value: GuideOff},
		{label: "On", value: GuideOn},
	}
)

// RenderPanel draws the panel for a host that supplies its own frame. The
// hosted window uses RenderWindow instead, which adds the close control.
func RenderPanel(c *ui.Context, changed func()) {
	renderCard(c, changed, nil)
}

// RenderWindow draws the lab's own window: a paper card on the window material,
// with a header that closes it. changed runs after a click so every window
// repaints with the new style; onClose closes this window without touching the
// app or the choices.
func RenderWindow(c *ui.Context, changed func(), onClose func()) {
	renderCard(c, changed, onClose)
}

// renderCard draws the panel with an optional close control in its header.
func renderCard(c *ui.Context, changed func(), onClose func()) {
	if c == nil || !Enabled() {
		return
	}
	dark := c.Theme().Dark
	// The card is the whole window, rounded corners included; what falls
	// outside its radius is the window material, not a second frame.
	c.Root().Background(ui.Transparent)
	card := ui.Column(c).Fill().Padding(cardPadding).Gap(groupGap).
		Background(theme.Paper(dark)).Radius(10).
		Border(1, theme.PaperBorder(dark))
	var scroller ui.Element
	card.Children(func() {
		renderHeader(c, dark, onClose)
		// The groups scroll: a lab build can carry more harnesses than the
		// window is tall, and the panel is a tool, not a tuned layout.
		scroller = ui.Scroll(c).Grow(1).TrackScroll(scrollState(c)).Children(func() {
			body := ui.Column(c).FillWidth().Gap(groupGap)
			body.Children(func() { renderGroups(c, dark, changed) })
		})
	})
	wheelscope.Claim(card, scroller, scrollState(c))
}

var scrolls = map[*ui.Context]*ui.ScrollState{}

func scrollState(c *ui.Context) *ui.ScrollState {
	if st, ok := scrolls[c]; ok {
		return st
	}
	st := &ui.ScrollState{}
	scrolls[c] = st
	return st
}

// renderGroups draws the switches, in the order a pass uses them.
func renderGroups(c *ui.Context, dark bool, changed func()) {
	{
		iconSet, tabClose := IconSet(), TabClose()
		renderGroup(c, "Icons", iconOptions, iconSet, func(value string) {
			SetIconSet(value)
			notify(changed)
		})
		renderGroup(c, "Tab close", tabCloseOptions, tabClose, func(value string) {
			SetTabClose(value)
			notify(changed)
		})
		renderGroup(c, "Tab style", tabStyleOptions, TabStyle(), func(value string) {
			SetTabStyle(value)
			notify(changed)
		})
		guides := GuideOff
		if Guides() {
			guides = GuideOn
		}
		renderGroup(c, "Guides", guidesOptions, guides, func(value string) {
			SetGuides(value == GuideOn)
			notify(changed)
		})
		for _, row := range groupRows {
			state := GuideOff
			if GroupOn(row.group) {
				state = GuideOn
			}
			group := row.group
			renderGroup(c, row.label, gridOptions, state, func(value string) {
				SetGroup(group, value == GuideOn)
				notify(changed)
			})
		}
		grid := GuideOff
		if Grid() {
			grid = GuideOn
		}
		renderGroup(c, "Fine grid", gridOptions, grid, func(value string) {
			SetGrid(value == GuideOn)
			notify(changed)
		})
		// Two moves, two sliders: the window's own base behind everything, and
		// the page the editor draws on. They are separate surfaces, so a pass
		// can lift the page off the window without washing the window out.
		sliderRow(c, "Window", CanvasMove(), func(percent int) {
			SetCanvasMove(percent)
			theme.SetCanvasShift(float32(percent) / 100)
			notify(changed)
		})
		sliderRow(c, "Editor page", PaperMove(), func(percent int) {
			SetPaperMove(percent)
			theme.SetPaperShift(float32(percent) / 100)
			notify(changed)
		})
		// The sections other development harnesses registered: the font lab
		// contributes its four target rows here, so one window tunes the type
		// and the style together.
		for _, section := range sections {
			renderSection(c, section, changed)
		}
	}
}

// renderHeader keeps the title and the close button on one line. The header is
// the drag handle, so its labels stay out of the pointer's way.
func renderHeader(c *ui.Context, dark bool, onClose func()) {
	row := ui.Row(c).FillWidth().Height(headerSize).AlignItems(ui.Center).Gap(8).DragWindow()
	row.Children(func() {
		ui.Text(c, "Style Lab").FontSize(13).Bold().TextColor(theme.SidebarText(dark)).IgnoreInput(true)
		ui.Spacer(c)
		if onClose != nil {
			closeButton(c, dark, onClose)
		}
	})
}

// closeButton follows the tab strip's close: a quiet mark at rest, the full
// text color over a soft hover fill.
func closeButton(c *ui.Context, dark bool, onClose func()) {
	b := ui.ButtonBase(c).Size(24, 24).Shrink(0).Padding(0).Radius(6).
		Label("Close Style Lab").Tooltip("Close Style Lab")
	hovered := b.Hovered()
	if hovered {
		b.Background(c.Theme().SurfaceHover)
	}
	b.OnClick(func() {
		if onClose != nil {
			onClose()
		}
	})
	b.Children(func() {
		tint := theme.SidebarIcon(dark)
		if hovered {
			tint = theme.SidebarText(dark)
		}
		ui.Text(c, "×").FontSize(14).TextColor(tint).IgnoreInput(true)
	})
}

// renderGroup draws one labelled switch: the caption, then the segmented row.
// It reads the selected value once, at the top of the frame, so a click cannot
// change the rows halfway through a draw.
func renderGroup(c *ui.Context, label string, options []opt, selected string, choose func(string)) {
	dark := c.Theme().Dark
	group := ui.Column(c).FillWidth().Gap(labelGap)
	group.Children(func() {
		ui.Text(c, label).FontSize(10.5).TextColor(theme.SidebarIconQuiet(dark)).IgnoreInput(true)
		row := ui.Row(c).FillWidth().Height(segmentSize).Padding(segmentInset).Gap(segmentInset).
			Radius(7).Background(c.Theme().SurfaceHover)
		row.Children(func() {
			for _, option := range options {
				segment(c, option, option.value == selected, choose)
			}
		})
	})
}

// segment is one half of a segmented control: a full-width click target whose
// selected state is a raised paper pill, so the row reads as a radio group
// rather than as two unrelated buttons.
func segment(c *ui.Context, option opt, selected bool, choose func(string)) {
	dark := c.Theme().Dark
	b := ui.ButtonBase(c).Grow(1).Height(segmentSize - 2*segmentInset).
		Padding(0).Radius(5).Label(option.label).Tooltip(option.label)
	if selected {
		b.Background(theme.Paper(dark)).Border(1, theme.PaperBorder(dark))
	}
	b.OnClick(func() { choose(option.value) })
	b.Children(func() {
		tint := theme.SidebarIcon(dark)
		if selected {
			tint = theme.SidebarText(dark)
		}
		ui.Text(c, option.label).FontSize(11).TextColor(tint).IgnoreInput(true)
	})
}

// sliderRow is one labelled continuous switch. The slider writes through its
// pointer while it is dragged, so the change is applied on the frame it
// happens; the panel's host repaints the window from the same callback.
func sliderRow(c *ui.Context, label string, percent int, set func(int)) {
	dark := c.Theme().Dark
	group := ui.Column(c).FillWidth().Gap(labelGap)
	group.Children(func() {
		ui.Text(c, label).FontSize(10.5).TextColor(theme.SidebarIconQuiet(dark)).IgnoreInput(true)
		next := float64(percent)
		ui.Slider(c, &next, -20, 20).Width(WindowWidth - 2*cardPadding).Label(label)
		if got := int(round(next)); got != percent {
			set(got)
		}
	})
}

// round is the slider's step: the lab shows whole percents.
func round(v float64) float64 {
	if v < 0 {
		return float64(int(v - 0.5))
	}
	return float64(int(v + 0.5))
}

// renderSection draws one registered group: the same caption as the built-in
// groups, then whatever the harness draws under it.
func renderSection(c *ui.Context, section Section, changed func()) {
	dark := c.Theme().Dark
	group := ui.Column(c).FillWidth().Gap(labelGap)
	group.Children(func() {
		ui.Text(c, section.Label).FontSize(10.5).TextColor(theme.SidebarIconQuiet(dark)).IgnoreInput(true)
		section.Render(c, changed)
	})
}

func notify(changed func()) {
	if changed != nil {
		changed()
	}
}
