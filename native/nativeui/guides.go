//go:build stylelab

package nativeui

import (
	"math"

	"github.com/egoist/mygo/ui"

	"muse/nativeui/workbench/framework/shell"
	"muse/stylelab"
)

// The style lab draws two overlays, and they answer different questions.
//
//   - Guides are structural: the edges the window actually has — the chrome
//     band's top and bottom, the editor card, the reading column, the sidebar's
//     edge — each labelled with its DIP value. One look says which edge sits
//     off the grid.
//   - The fine grid is a four-DIP mesh with a stronger line every sixteen. It
//     is off by default: at 2x it is dense enough to hide the edges it is meant
//     to judge, so it is for hunting a stray number, not for auditing a layout.
const (
	guideStep  float32 = 4
	guideMajor float32 = 16
)

// renderGuides draws the overlays over the window, above the content so an
// edge can be compared with the line it should sit on. Both are thin and
// cheap; neither takes input, so the window underneath still works.
func (a *App) renderGuides(c *ui.Context) {
	if c == nil {
		return
	}
	showGuides, showGrid := stylelab.Guides(), stylelab.Grid()
	if !showGuides && !showGrid {
		return
	}
	w, h := c.Size()
	if w <= 0 || h <= 0 {
		return
	}
	dark := c.Theme().Dark
	ink := ui.RGBA(0, 0, 0, 0.55)
	if dark {
		ink = ui.RGBA(255, 255, 255, 0.6)
	}
	layer := ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).ZIndex(70).IgnoreInput(true)
	layer.Children(func() {
		if showGrid {
			renderFineGrid(c, w, h, dark)
		}
		if showGuides {
			a.renderStructure(c, w, h, ink)
			renderBoxes(c, ink)
		}
	})
}

// renderFineGrid is the mesh: every four DIP a faint line, every sixteen a
// stronger one.
func renderFineGrid(c *ui.Context, w, h float32, dark bool) {
	minor, major := ui.RGBA(0, 0, 0, 0.045), ui.RGBA(0, 0, 0, 0.10)
	if dark {
		minor, major = ui.RGBA(255, 255, 255, 0.05), ui.RGBA(255, 255, 255, 0.11)
	}
	for x := float32(0); x <= w; x += guideStep {
		line := minor
		if math.Mod(float64(x), float64(guideMajor)) == 0 {
			line = major
		}
		ui.Box(c).Absolute().Left(x).Top(0).Width(1).Height(h).Background(line).IgnoreInput(true)
	}
	for y := float32(0); y <= h; y += guideStep {
		line := minor
		if math.Mod(float64(y), float64(guideMajor)) == 0 {
			line = major
		}
		ui.Box(c).Absolute().Left(0).Top(y).Width(w).Height(1).Background(line).IgnoreInput(true)
	}
}

// renderStructure draws the edges the window really has, each labelled with
// its DIP offset. A line here is the claim "this edge is at this number", so an
// audit reads the labels instead of counting cells.
func (a *App) renderStructure(c *ui.Context, w, h float32, ink ui.Color) {
	band := shell.TabsHeight
	inset := shell.CanvasInset
	// The chrome band: its two edges are the strip's ceiling and floor.
	hLine(c, 0, w, ink)
	hLine(c, band, w, ink)
	vLine(c, 0, h, ink)
	vLine(c, w-1, h, ink)
	label(c, "0", 4, 2, ink)
	label(c, "band "+dip(band), 4, band-14, ink)

	// The editor card the reader sees: the content pane, inset by the canvas
	// margin. Its top edge is where the band leaves off.
	pane := a.paneRect
	if pane.W > 0 {
		hLine(c, pane.Y, pane.W, ink)
		// The two verticals run the whole window: they mark the card's column,
		// not the card's own height, so they line up with the floor too.
		vLine(c, pane.X, h, ink)
		vLine(c, pane.X+pane.W-1, h, ink)
		label(c, "pane x="+dip(pane.X)+" y="+dip(pane.Y), pane.X+4, pane.Y+2, ink)
		// The reading column: the pane's own width, centred, which is what a
		// text block's edges should line up with.
		if col := float32(700); col > 0 && col < pane.W {
			left := pane.X + (pane.W-col)/2
			vLine(c, left, h, ink)
			vLine(c, left+col-1, h, ink)
			label(c, "column "+dip(col), left+3, pane.Y+18, ink)
		}
	}
	_ = inset
}

// Group colours: one hue per layer, so a stack of boxes reads by colour. The
// values are picked to hold against both appearances; the fine grid is what
// carries the neutral ink.
var groupInk = map[string]ui.Color{
	"chrome":  ui.RGBA(255, 255, 255, 0.55),
	"page":    ui.RGBA(76, 141, 255, 0.75),
	"tabs":    ui.RGBA(60, 200, 130, 0.75),
	"sidebar": ui.RGBA(255, 165, 70, 0.75),
	"content": ui.RGBA(190, 130, 255, 0.75),
}

// renderBoxes draws what the layout registered this frame: a full rectangle for
// a content box, four corner ticks for a container, deduplicated so a shared
// edge is drawn once by the group that owns it.
func renderBoxes(c *ui.Context, ink ui.Color) {
	boxes := stylelab.Boxes()
	if len(boxes) == 0 {
		return
	}
	on := stylelab.EnabledGroups()
	seen := map[[3]int]bool{} // quantised edge key: kind, axis, coordinate
	key := func(kind, axis int, v float32) [3]int {
		return [3]int{kind, axis, int(v + 0.5)}
	}
	for _, box := range boxes {
		if !on[box.Group] {
			continue
		}
		colour, ok := groupInk[box.Group]
		if !ok {
			colour = ink
		}
		r := box.Rect
		if r.W <= 0 || r.H <= 0 {
			continue
		}
		if box.Container {
			tick := float32(8)
			for _, p := range [][2]float32{{0, 0}, {r.W - tick, 0}, {0, r.H - 1}, {r.W - tick, r.H - 1}} {
				if seen[key(0, 0, r.X+p[0])] {
					continue
				}
				seen[key(0, 0, r.X+p[0])] = true
				ui.Box(c).Absolute().Left(r.X + p[0]).Top(r.Y + p[1]).Width(tick).Height(1).Background(colour).IgnoreInput(true)
			}
			for _, p := range [][2]float32{{0, 0}, {r.W - 1, 0}, {0, r.H - tick}, {r.W - 1, r.H - tick}} {
				if seen[key(0, 1, r.Y+p[1])] {
					continue
				}
				seen[key(0, 1, r.Y+p[1])] = true
				ui.Box(c).Absolute().Left(r.X + p[0]).Top(r.Y + p[1]).Width(1).Height(tick).Background(colour).IgnoreInput(true)
			}
			continue
		}
		hLine(c, r.Y, r.W, colour, r.X)
		hLine(c, r.Y+r.H-1, r.W, colour, r.X)
		vLine(c, r.X, r.H, colour, r.Y)
		vLine(c, r.X+r.W-1, r.H, colour, r.Y)
	}
}

func hLine(c *ui.Context, y, w float32, ink ui.Color, x ...float32) {
	left := float32(0)
	if len(x) > 0 {
		left = x[0]
	}
	ui.Box(c).Absolute().Left(left).Top(y).Width(w).Height(1).Background(ink).IgnoreInput(true)
}

func vLine(c *ui.Context, x, h float32, ink ui.Color, y ...float32) {
	top := float32(0)
	if len(y) > 0 {
		top = y[0]
	}
	ui.Box(c).Absolute().Left(x).Top(top).Width(1).Height(h).Background(ink).IgnoreInput(true)
}

// label puts a DIP value beside its line, so the number is read rather than
// counted.
func label(c *ui.Context, text string, x, y float32, ink ui.Color) {
	ui.Box(c).Absolute().Left(x).Top(y).Padding(1, 3, 1, 3).Radius(3).
		Background(ui.RGBA(0, 0, 0, 0.55)).IgnoreInput(true).Children(func() {
		ui.Text(c, text).FontSize(9).TextColor(ink).IgnoreInput(true)
	})
}

func dip(v float32) string {
	whole := int(v)
	frac := int((v - float32(whole)) * 10)
	if frac < 0 {
		frac = -frac
	}
	if frac == 0 {
		return itoa(whole)
	}
	return itoa(whole) + "." + itoa(frac)
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [8]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
