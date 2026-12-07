// Package controlrow draws the row of view controls a picture surface carries:
// zoom out, the zoom readout, zoom in, fit, and one trailing action. It is the
// chrome rank — a 28 DIP square, a 7 DIP corner, a 16 DIP registered glyph at
// 2.0 stroke, a 2 DIP gap, and a quiet ink ladder — and it is the one row the
// image page, the full-window preview and the diagram preview all wear, so the
// three cannot drift into three measurements.
package controlrow

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
	"muse/locales"
	"muse/nativeui/workbench/framework/components/icons"
	"muse/nativeui/workbench/framework/components/viewport"
	"muse/theme"
)

const (
	// Size is the control's square, the chrome's 28 DIP rank.
	Size float32 = 28
	// Glyph is the registered mark inside it, at its own 2.0 stroke.
	Glyph float32 = 16
	// Radius is the control's corner; the page, the header and the sidebar
	// cluster all read 7.
	Radius float32 = 7
	// Gap is the room between two controls: 2 DIP, the chrome grid's step.
	Gap float32 = 2
	// DisabledFade is how much of the quiet ink a control keeps when the action
	// cannot change anything (the zoom limits). Disabled ink is exempt from the
	// 4.5:1 floor; the shape has to stay readable, so it fades rather than
	// disappears.
	DisabledFade float32 = 0.35
	// ReadoutWidth is the fixed slot of the percentage. "100%" measures 36.29
	// DIP at 13 DIP tabular figures, the widest string the scale can show
	// ("768%" is the same width), so the next 4 DIP grid step, 40, holds it.
	ReadoutWidth float32 = 40
	// ReadoutSize is the readout's text rank: the metadata line's 13 DIP.
	ReadoutSize float32 = 13
	// ZoomStep is what one press changes the scale by.
	ZoomStep float32 = 1.25
)

// Trailing is the one action that differs between surfaces: Fullscreen on the
// image page, Close in the full-window preview. Everything else in the row is
// the same control.
type Trailing struct {
	Key   string
	Label string
	Icon  *ui.SVG
	Run   func()
	// Tooltip overrides the label as the hover text when a surface knows the
	// key that runs the action; the label stays the accessible name.
	Tooltip string
}

// Model is one control row. Zoom is the surface's raw zoom factor and Base the
// fit scale it was opened at, so the readout shows their product as a
// percentage. MinZoom and MaxZoom default to the viewport's limits when zero.
type Model struct {
	Key              string
	Zoom, Base       float32
	MinZoom, MaxZoom float32
	Trailing         *Trailing
	OnZoom           func(scale float32)
	OnReset          func()
}

// Width is the room a row needs: zoom out, zoom in and fit, the readout, and
// the trailing action when a surface has one.
func Width(trailing bool) float32 {
	marks := float32(3)
	if trailing {
		marks = 4
	}
	return marks*Size + ReadoutWidth + marks*Gap
}

// Render draws the row. The caller positions the returned element (Absolute,
// Top, Right) and owns the theme it is built under: the full-window surfaces
// build theirs under Dark: true even when the window is light, because their
// scrim is dark in both appearances.
func Render(c *ui.Context, m Model) ui.Element {
	minZoom, maxZoom := m.MinZoom, m.MaxZoom
	if minZoom <= 0 {
		minZoom = viewport.MinZoom
	}
	if maxZoom <= 0 {
		maxZoom = viewport.MaxZoom
	}
	row := ui.Row(c).Key(m.Key).Height(Size).Gap(Gap).AlignItems(ui.Center)
	row.Children(func() {
		Button(c, ButtonModel{
			Key: m.Key + "-zoom-out", Icon: icons.Minus(), Label: locales.ImageZoomOut(),
			Enabled: m.Zoom > minZoom,
			Run:     func() { m.OnZoom(1 / ZoomStep) },
		})
		readout(c, m)
		Button(c, ButtonModel{
			Key: m.Key + "-zoom-in", Icon: icons.PlusMark(), Label: locales.ImageZoomIn(),
			Enabled: m.Zoom < maxZoom,
			Run:     func() { m.OnZoom(ZoomStep) },
		})
		Button(c, ButtonModel{
			Key: m.Key + "-fit", Icon: icons.FitWindow(), Label: locales.ImageFitWindow(),
			Enabled: true, Run: m.OnReset,
		})
		if t := m.Trailing; t != nil {
			Button(c, ButtonModel{
				Key: t.Key, Icon: t.Icon, Label: t.Label, Enabled: true, Run: t.Run,
				Tooltip: t.Tooltip,
			})
		}
	})
	return row
}

// ButtonModel is one mark of the row.
type ButtonModel struct {
	Key     string
	Icon    *ui.SVG
	Label   string
	Enabled bool
	Run     func()
	// Tooltip overrides the label as the hover text.
	Tooltip string
}

// Button draws one chrome mark: no resting fill, the quiet ink ladder, and a
// spent state at the limits. Its label is the accessible name and the tooltip.
func Button(c *ui.Context, m ButtonModel) ui.Element {
	tooltip := m.Tooltip
	if tooltip == "" {
		tooltip = m.Label
	}
	b := ui.ButtonBase(c).Key(m.Key).Size(Size, Size).Shrink(0).Padding(0).
		Radius(Radius).Justify(ui.Center).AlignItems(ui.Center).
		Label(m.Label).Tooltip(tooltip)
	hovered := false
	if m.Enabled {
		hovered = b.Hovered()
		if hovered {
			b.Background(c.Theme().SurfaceHover)
		}
		b.OnClick(m.Run)
	} else {
		b.Disabled(true)
	}
	ink := inkFor(c.Theme().Dark, hovered, m.Enabled)
	b.Children(func() {
		ui.Icon(c, m.Icon).Size(Glyph, Glyph).TextColor(ink)
	})
	return b
}

// readout shows the effective zoom and takes a click back to 100%. Its slot is
// fixed, so the row keeps its shape as the number changes.
func readout(c *ui.Context, m Model) {
	label := locales.ImageResetZoom()
	slot := ui.ButtonBase(c).Key(m.Key + "-zoom").Width(ReadoutWidth).Height(Size).Shrink(0).
		Padding(0).Radius(Radius).Justify(ui.End).AlignItems(ui.Center).
		Label(label).Tooltip(label)
	slot.OnClick(func() {
		if current := m.Base * m.Zoom; current > 0 {
			m.OnZoom(1 / current)
			return
		}
		m.OnZoom(1)
	})
	slot.Children(func() {
		ui.Text(c, percent(m.Base, m.Zoom)).FontSize(ReadoutSize).FontFeatures("tnum").
			TextColor(theme.SidebarIconQuiet(c.Theme().Dark)).SingleLine()
	})
}

// percent is the effective zoom as the readout shows it: the fit scale times
// the user's zoom, rounded.
func percent(base, zoom float32) string {
	p := float64(base) * float64(zoom) * 100
	if p < 0 || math.IsNaN(p) || math.IsInf(p, 0) {
		p = 0
	}
	return fmt.Sprintf("%.0f%%", math.Round(p))
}

// inkFor is the quiet ladder: quiet at rest, a step brighter under the
// pointer, and a faded quiet when the action is spent.
func inkFor(dark, hovered, enabled bool) ui.Color {
	switch {
	case !enabled:
		return theme.SidebarIconQuiet(dark).Alpha(DisabledFade)
	case hovered:
		return theme.SidebarIcon(dark)
	default:
		return theme.SidebarIconQuiet(dark)
	}
}
