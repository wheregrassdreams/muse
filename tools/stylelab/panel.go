package main

import (
	"strconv"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/config"
	icons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// The window's own frame is fixed: the card's four rows are all it shows, so
// extra height would only be empty paper. The measurements below are the
// card's: 14 DIP of padding on every side, a 24 DIP header, then the rows.
const (
	windowWidth  = 336
	windowHeight = 212

	cardPadding = 14
	rowHeight   = 30
)

// slot is one row of the panel. The order is also the order the panel draws.
type slot struct {
	label string
	// get points at the preference the row edits. weighted is false for the
	// chrome row: ui.Theme carries one family string, not a weight, so a chip
	// that cycled a value nothing reads would look live and do nothing.
	get      func(f config.Font) *config.FontChoice
	weighted bool
}

var slots = []slot{
	{label: "正文", weighted: true, get: func(f config.Font) *config.FontChoice { return &f.Document }},
	{label: "标题", weighted: true, get: func(f config.Font) *config.FontChoice { return &f.Heading }},
	{label: "代码", weighted: true, get: func(f config.Font) *config.FontChoice { return &f.Code }},
	{label: "界面", weighted: false, get: func(f config.Font) *config.FontChoice { return &f.Chrome }},
}

// openLab shows the panel in its own window: the card is the whole window —
// no margin, no second chrome around it — with the header and its close
// control drawn by the panel, the way the app used to host it.
func openLab() {
	window := mygo.NewWindow(mygo.WindowOptions{
		Title: "Style Lab", Width: windowWidth, MinWidth: windowWidth,
		Height: windowHeight, MinHeight: windowHeight,
		HideWindowButtons: true, TitleBarHeight: 0,
		Content: ui.View(render),
	})
	if window.IsDestroyed() {
		return
	}
	lab.mu.Lock()
	lab.window = window
	lab.mu.Unlock()
}

func invalidate() {
	lab.mu.Lock()
	window := lab.window
	lab.mu.Unlock()
	if window != nil && !window.IsDestroyed() {
		// The view reads the font preference through a signal, so a repaint is
		// enough: the chips follow fontSignal without rebuilding the card.
		window.Invalidate()
	}
}

// render draws the panel: a paper card on the window material, the four
// targets under a header that closes it.
func render() {
	c := ui.Current()
	// The card is the whole window, rounded corners included; what falls
	// outside its radius is the window material, not a second frame.
	c.Root().Style(style.Background(style.Transparent))
	// The lab is a development window whose paper follows the app's theme as
	// it launches: the theme is read once on purpose, not followed.
	dark := ui.Untrack(func() bool { return ui.Current().Theme().Dark })
	card := ui.Column().Style(
		style.Width(style.Fill), style.Height(style.Fill), style.Padding(cardPadding), style.Gap(12),
		style.Background(theme.Paper(dark)), style.Radius(10),
		style.BorderWidth(1), style.BorderColor(theme.PaperBorder(dark)),
	)
	card.Children(func() {
		renderHeader(dark)
		renderRows()
	})
}

// renderHeader keeps the title and the close button on one line, with the
// button 14 DIP from the card's right and top edge (12 minimum by design) and
// vertically centred against the title.
func renderHeader(dark bool) {
	row := ui.Row().Style(style.Width(style.Fill), style.Height(24), style.Align(style.Center), style.Gap(8)).DragWindow()
	row.Children(func() {
		// The labels step out of the pointer's way: the row is the drag
		// handle, so a press on the title must reach it, while the close
		// button beside them keeps its own press.
		ui.Text("Style Lab").Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(theme.SidebarText(dark))).IgnoreInput(true)
		ui.Spacer()
		ui.Textf("%d families", len(lab.families)).Style(style.FontSize(10), style.TextColor(theme.SidebarIconQuiet(dark))).IgnoreInput(true)
		closeButton(dark)
	})
}

// closeButton follows the tab strip's close: a quiet × at rest, the full text
// color over a soft hover fill. It is a ButtonBase because this is its own
// window and taking the keyboard focus here cannot pull it from anything.
func closeButton(dark bool) {
	b := ui.ButtonBase().Style(
		style.Width(24), style.Height(24), style.NoShrink(true), style.Padding(0), style.Radius(6),
		style.Hover(style.Background(style.Palette.SurfaceHover)),
	).Label("Close Style Lab").Tooltip("Close Style Lab").Group()
	b.OnClick(func() {
		lab.mu.Lock()
		window := lab.window
		lab.mu.Unlock()
		if window != nil && !window.IsDestroyed() {
			window.Close()
		}
	})
	b.Children(func() {
		ui.Icon(icons.Close()).Style(
			style.Width(13), style.Height(13),
			style.TextColor(theme.SidebarIcon(dark)),
			style.GroupHover(style.TextColor(theme.SidebarText(dark))),
		)
	})
}

func renderRows() {
	body := ui.Column().Style(style.Width(style.Fill), style.Gap(6))
	body.Children(func() {
		for _, slot := range slots {
			renderRow(slot)
		}
	})
}

func renderRow(s slot) {
	choice := func() config.FontChoice { return *s.get(lab.fontSignal.Get()) }
	line := ui.Row().Style(style.Width(style.Fill), style.Height(rowHeight), style.Align(style.Center), style.Gap(6))
	line.Children(func() {
		ui.Text(s.label).Style(style.FontSize(11), style.TextColor(style.Palette.Text), style.Width(40))
		chip(
			func() string { return familyLabel(choice().Family) },
			func() string { return choice().Family },
			true,
			func() {
				saveFont(func(f *config.Font) { cycleFamily(s.get(*f)) })
				invalidate()
			},
		)
		if !s.weighted {
			// ui.Theme carries one family string, not a weight: a chip that
			// cycled a value nothing reads would look live and do nothing.
			dash := ui.Row().Style(style.Width(48), style.Justify(style.Center), style.Align(style.Center))
			dash.Children(func() {
				ui.Text("—").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			})
			return
		}
		chip(
			func() string { return strconv.Itoa(choice().Weight) },
			nil,
			false,
			func() {
				saveFont(func(f *config.Font) { cycleWeight(s.get(*f)) })
				invalidate()
			},
		)
	})
}

// chip is a clickable pill: the family name is drawn in the family itself, so
// a row shows the face it would set and not just its name.
func chip(label func() string, family func() string, grow bool, onClick func()) {
	body := ui.Row().Style(
		style.Height(24), style.Padding(0, 8), style.Radius(6),
		style.Justify(style.Center), style.Align(style.Center),
		style.Background(style.Palette.SurfaceHover), style.Cursor(style.CursorPointer),
	)
	if grow {
		body.Style(style.Grow(1))
	} else {
		body.Style(style.Width(48))
	}
	body.OnClick(onClick)
	body.Children(func() {
		attrs := []style.Attr{style.FontSize(10.5), style.TextColor(style.Palette.Text)}
		if family != nil {
			attrs = append(attrs, style.Font(family))
		}
		ui.Text(label).Style(attrs...)
	})
}

func familyLabel(family string) string {
	if family == "" {
		return "System"
	}
	runes := []rune(family)
	if len(runes) > 20 {
		return string(runes[:19]) + "…"
	}
	return family
}
