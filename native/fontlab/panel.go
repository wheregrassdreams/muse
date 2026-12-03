package fontlab

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

const (
	panelWidth = 320
	// The window's own caption buttons sit in the top 44 DIPs. Starting the
	// panel below them keeps a dev tool from painting over the controls that
	// close the window, while the corner stays the panel's.
	panelTop = 52
)

// panelRow is a copy of one target for the frame being built. The panel reads
// the state once per frame instead of holding the lock while it draws, so a
// click can change the state after the frame without racing the builder.
type panelRow struct {
	label  string
	family string
	weight int
}

// RenderPanel draws the switchboard in the window's overlay, in the top-right
// corner over everything the window draws. changed runs after a click, when the
// frame is done: the caller saves nothing here, because a repaint that reads the
// new state is what makes the comparison immediate.
func RenderPanel(c *ui.Context, changed func()) {
	if c == nil || !Enabled() {
		return
	}
	rows, families := panelSnapshot()
	ui.Overlay(c, func() {
		theme := c.Theme()
		panel := ui.Column(c).Absolute().Top(panelTop).Right(12).Width(panelWidth).
			Padding(10, 10, 8, 10).Gap(2).Radius(10).
			Background(theme.Surface).Border(1, theme.Border).
			Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.18))
		panel.Children(func() {
			ui.Row(c).FillWidth().Height(22).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Font Lab").FontSize(11).Bold().TextColor(theme.TextMuted)
				ui.Spacer(c)
				ui.Textf(c, "%d families", len(families)).FontSize(10).TextColor(theme.TextMuted)
			})
			for i := range rows {
				renderRow(c, target(i), rows[i], changed)
			}
		})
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

func renderRow(c *ui.Context, t target, row panelRow, changed func()) {
	theme := c.Theme()
	line := ui.Row(c).FillWidth().Height(28).AlignItems(ui.Center).Gap(6)
	line.Children(func() {
		ui.Text(c, row.label).FontSize(11).TextColor(theme.Text).Width(36)
		chip(c, familyLabel(row.family), row.family, true, func() {
			cycleFamily(t)
			notify(changed)
		})
		chip(c, strconv.Itoa(row.weight), "", false, func() {
			cycleWeight(t)
			notify(changed)
		})
	})
}

// chip is a clickable pill, not a ButtonBase: a dev panel must never take the
// keyboard focus away from the note behind it. It only covers its own box, so
// the editor keeps every press outside the panel.
func chip(c *ui.Context, label, family string, grow bool, onClick func()) {
	theme := c.Theme()
	body := ui.Row(c).Height(22).Padding(0, 7).Radius(5).
		Justify(ui.Center).AlignItems(ui.Center).
		Background(theme.SurfaceHover).Cursor(ui.CursorPointer)
	if grow {
		body.Grow(1)
	} else {
		body.Width(46)
	}
	body.OnClick(onClick)
	body.Children(func() {
		text := ui.Text(c, label).FontSize(10.5).TextColor(theme.Text)
		// Draw the face's own name in the face itself: the row then shows
		// what it would set, not just what it is called.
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
