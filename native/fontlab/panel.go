//go:build fontlab

package fontlab

import (
	"strconv"

	"github.com/egoist/mygo/ui"

	icons "muse/nativeui/workbench/framework/components/icons"
	"muse/stylelab"
	"muse/theme"
)

// The window's own frame is fixed: the card's four rows are all it shows, so
// extra height would only be empty paper. The measurements below are the
// card's: 14 DIP of padding on every side, a 24 DIP header, then the rows.
const (
	// The window is the card: no margin, no second chrome around it. Its size
	// is the card's own padding plus the header and the four rows.
	WindowWidth  = 336
	WindowHeight = 212

	cardPadding = 14
	rowHeight   = 30
)

// panelRow is a copy of one target for the frame being built. The window reads
// the state once per frame instead of holding the lock while it draws, so a
// click can change the state after the frame without racing the builder.
type panelRow struct {
	label  string
	family string
	weight int
}

// RenderWindow draws the lab's own window: a paper card on the window material,
// with the four targets under a header that closes it. changed runs after a
// click so the main window repaints with the new face; onClose closes this
// window without touching the app or the choices.
func RenderWindow(c *ui.Context, changed func(), onClose func()) {
	if c == nil || !Enabled() {
		return
	}
	_, families := panelSnapshot()
	dark := c.Theme().Dark
	// The card is the whole window, rounded corners included; what falls
	// outside its radius is the window material, not a second frame.
	c.Root().Background(ui.Transparent)
	card := ui.Column(c).Fill().Padding(cardPadding).Gap(12).
		Background(theme.Paper(dark)).Radius(10).
		Border(1, theme.PaperBorder(dark))
	card.Children(func() {
		renderHeader(c, len(families), dark, onClose)
		RenderSection(c, changed)
	})
}

// sectionHeight is the room the four targets take inside a host's card: the
// caption, its gap, the rows and the gaps between them. The Style Lab adds it
// to its own window when this harness registers below.
const sectionHeight = 14 + 5 + int(targetCount)*int(rowHeight) + (int(targetCount)-1)*6

func init() {
	// The Style Lab draws one panel for every switch a lab build carries, so
	// this harness hands it the rows rather than opening a second window.
	stylelab.RegisterSection(stylelab.Section{Label: "Fonts", Height: sectionHeight, Render: RenderSection})
}

// RenderSection draws the four target rows for a host that supplies the card,
// as the Style Lab does. RenderWindow is the same rows under this package's
// own header and close control.
func RenderSection(c *ui.Context, changed func()) {
	if c == nil || !Enabled() {
		return
	}
	rows, _ := panelSnapshot()
	body := ui.Column(c).FillWidth().Gap(6)
	body.Children(func() {
		for i := range rows {
			renderRow(c, target(i), rows[i], changed)
		}
	})
}

func panelSnapshot() ([targetCount]panelRow, []string) {
	lab.mu.RLock()
	defer lab.mu.RUnlock()
	var rows [targetCount]panelRow
	for i := range rows {
		rows[i] = panelRow{
			label:  targetLabels[i],
			family: lab.choices[i].Family,
			weight: lab.choices[i].Weight,
		}
	}
	families := append([]string(nil), lab.families...)
	return rows, families
}

// renderHeader keeps the title and the close button on one line, with the
// button 14 DIP from the card's right and top edge (12 minimum by design) and
// vertically centred against the title.
func renderHeader(c *ui.Context, families int, dark bool, onClose func()) {
	row := ui.Row(c).FillWidth().Height(24).AlignItems(ui.Center).Gap(8).DragWindow()
	row.Children(func() {
		// The labels step out of the pointer's way: the row is the drag
		// handle, so a press on the title must reach it, while the close
		// button beside them keeps its own press.
		ui.Text(c, "Font Lab").FontSize(13).Bold().TextColor(theme.SidebarText(dark)).IgnoreInput(true)
		ui.Spacer(c)
		ui.Textf(c, "%d families", families).FontSize(10).TextColor(theme.SidebarIconQuiet(dark)).IgnoreInput(true)
		closeButton(c, dark, onClose)
	})
}

// closeButton follows the tab strip's close: a quiet × at rest, the full text
// color over a soft hover fill. It is a ButtonBase because this is its own
// window and taking the keyboard focus here cannot pull it from the note.
func closeButton(c *ui.Context, dark bool, onClose func()) {
	b := ui.ButtonBase(c).Size(24, 24).Shrink(0).Padding(0).Radius(6).
		Label("Close Font Lab").Tooltip("Close Font Lab")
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
		ui.Icon(c, icons.Close()).Size(13, 13).TextColor(tint)
	})
}

func renderRow(c *ui.Context, t target, row panelRow, changed func()) {
	theme := c.Theme()
	line := ui.Row(c).FillWidth().Height(rowHeight).AlignItems(ui.Center).Gap(6)
	line.Children(func() {
		ui.Text(c, row.label).FontSize(11).TextColor(theme.Text).Width(40)
		chip(c, familyLabel(row.family), row.family, true, func() {
			cycleFamily(t)
			notify(changed)
		})
		if t == chrome {
			// ui.Theme carries one family string, not a weight: a chip that
			// cycled a value nothing reads would look live and do nothing.
			dash := ui.Row(c).Width(48).Justify(ui.Center).AlignItems(ui.Center)
			dash.Children(func() {
				ui.Text(c, "—").FontSize(11).TextColor(theme.TextMuted)
			})
			return
		}
		chip(c, strconv.Itoa(row.weight), "", false, func() {
			cycleWeight(t)
			notify(changed)
		})
	})
}

// chip is a clickable pill: the family name is drawn in the family itself, so a
// row shows the face it would set and not just its name.
func chip(c *ui.Context, label, family string, grow bool, onClick func()) {
	theme := c.Theme()
	body := ui.Row(c).Height(24).Padding(0, 8).Radius(6).
		Justify(ui.Center).AlignItems(ui.Center).
		Background(theme.SurfaceHover).Cursor(ui.CursorPointer)
	if grow {
		body.Grow(1)
	} else {
		body.Width(48)
	}
	body.OnClick(onClick)
	body.Children(func() {
		text := ui.Text(c, label).FontSize(10.5).TextColor(theme.Text)
		if family != "" {
			text.Font(family)
		}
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

func notify(changed func()) {
	if changed != nil {
		changed()
	}
}
