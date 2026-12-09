package preview

import (
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/controlrow"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/viewport"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

const (
	// toolbarTitleGap separates the title from the command row.
	toolbarTitleGap float32 = 8
	// controlTop centres the chrome row on the viewer's 44 DIP band.
	controlTop float32 = (theme.ChromeBand - controlrow.Size) / 2
)

// InitialScale is the scale that shows w×h at no more than its own size
// inside vw×vh, keeping the aspect.
func InitialScale(w, h, vw, vh float32) float32 {
	if w <= 0 || h <= 0 || vw <= 0 || vh <= 0 {
		return 1
	}
	return min(float32(1), min(vw/w, vh/h))
}

// FitScale is the viewer's 100 % scale: the content fitted inside the canvas
// with the viewer's breathing room. The image preview has always measured the
// room as 80 DIP across and 100 DIP down.
func FitScale(w, h, canvasW, canvasH float32) float32 {
	return InitialScale(w, h, canvasW-80, canvasH-100)
}

// FittedRect is where content lands: its intrinsic size at base and zoom,
// centred in canvas and moved by the pan. Painting, the plate, the backdrop
// test and the text layer all read it, so they cannot drift.
func FittedRect(sizeW, sizeH, zoom, base, x, y float32, canvas ui.Rect) ui.Rect {
	if sizeW <= 0 || sizeH <= 0 || base <= 0 {
		return ui.Rect{}
	}
	w, h := sizeW*base*zoom, sizeH*base*zoom
	return ui.Rect{
		X: canvas.X + (canvas.W-w)/2 + x,
		Y: canvas.Y + (canvas.H-h)/2 + y,
		W: w,
		H: h,
	}
}

// CanvasRect is the box content is framed in, in window DIPs.
func (m Model) CanvasRect(windowW, windowH float32) ui.Rect {
	if m.Viewport.W > 0 && m.Viewport.H > 0 {
		return m.Viewport
	}
	return ui.Rect{W: windowW, H: windowH}
}

// BaseScale is the content's 100 % scale this frame. Content that is fitted
// gets the fit scale; NoFit content keeps the adapter's BaseZoom.
func (m Model) BaseScale(windowW, windowH float32) float32 {
	if m.Content == nil {
		return 0
	}
	w, h := m.Content.Size()
	if w <= 0 || h <= 0 {
		return 0
	}
	if m.Policy.NoFit {
		if m.BaseZoom > 0 {
			return m.BaseZoom
		}
		return 1
	}
	canvas := m.CanvasRect(windowW, windowH)
	return FitScale(w, h, canvas.W, canvas.H)
}

// Frame reports where the content landed this frame.
func (m Model) Frame(windowW, windowH float32) Frame {
	canvas := m.CanvasRect(windowW, windowH)
	scale := m.BaseScale(windowW, windowH)
	frame := Frame{Canvas: canvas, Scale: scale}
	if m.Content == nil {
		return frame
	}
	w, h := m.Content.Size()
	frame.Rect = FittedRect(w, h, m.Zoom, scale, m.X, m.Y, canvas)
	if w > 0 && h > 0 && frame.Rect.W > 0 {
		frame.Scale = frame.Rect.W / w
	}
	return frame
}

// PlateRect is the content's opaque sheet this frame, grown by the content's
// padding. ok is false when the content paints its own background.
func (m Model) PlateRect(windowW, windowH float32) (rect ui.Rect, plate Plate, ok bool) {
	if m.Content == nil {
		return ui.Rect{}, Plate{}, false
	}
	frame := m.Frame(windowW, windowH)
	if frame.Rect.W <= 0 || frame.Rect.H <= 0 {
		return ui.Rect{}, Plate{}, false
	}
	plate, ok = m.Content.Plate(frame.Rect)
	if !ok {
		return ui.Rect{}, Plate{}, false
	}
	scale := frame.Scale
	if scale <= 0 {
		scale = 1
	}
	padX, padY := plate.PadX*scale, plate.PadY*scale
	return ui.Rect{
		X: frame.Rect.X - padX,
		Y: frame.Rect.Y - padY,
		W: frame.Rect.W + 2*padX,
		H: frame.Rect.H + 2*padY,
	}, plate, true
}

// HitRect is the box a press counts as on the content: the plate when there is
// one, the content box otherwise.
func (m Model) HitRect(windowW, windowH float32) ui.Rect {
	if rect, _, ok := m.PlateRect(windowW, windowH); ok {
		return rect
	}
	return m.Frame(windowW, windowH).Rect
}

// ControlWidth is the room the command cluster needs.
func (m Model) ControlWidth() float32 {
	w := controlrow.Width(true)
	if m.Secondary != nil {
		w += controlrow.Gap + controlrow.Size
	}
	return w
}

// ControlRect is the command cluster's box at the top-right.
func (m Model) ControlRect(windowW float32) ui.Rect {
	w := m.ControlWidth()
	return ui.Rect{X: windowW - theme.ChromeInset - w, Y: controlTop, W: w, H: controlrow.Size}
}

// TitleWidth is the room the title has beside the command cluster.
func (m Model) TitleWidth(windowW float32) float32 {
	return max(0, windowW-2*theme.ChromeInset-m.ControlWidth()-toolbarTitleGap)
}

// ChromeHit reports whether a press belongs to the chrome: the top band, or
// the command cluster wherever a surface puts it.
func (m Model) ChromeHit(x, y, windowW float32) bool {
	if y <= m.policy().Band {
		return true
	}
	return m.ControlRect(windowW).Contains(x, y)
}

// DismissesOnClick reports whether the release at ev ends a primary click on
// the dimmed backdrop. A press that began on the content, in the chrome band,
// moved past the slop, or was taken by the system is a gesture of its own.
func DismissesOnClick(ev ui.InputEvent, pressX, pressY float32, pressOnContent bool, band, slop float32) bool {
	if ev.Canceled || pressOnContent {
		return false
	}
	if band <= 0 {
		band = DefaultBand
	}
	if ev.Y <= band {
		return false
	}
	if slop <= 0 {
		slop = DefaultSlop
	}
	dx, dy := ev.X-pressX, ev.Y-pressY
	return dx*dx+dy*dy <= slop*slop
}

// ClampZoom keeps a zoom inside the model's range, which falls back to the
// viewport package's limits.
func (m Model) ClampZoom(zoom float32) float32 {
	minZoom, maxZoom := m.Policy.MinZoom, m.Policy.MaxZoom
	if minZoom <= 0 {
		minZoom = viewport.MinZoom
	}
	if maxZoom <= 0 {
		maxZoom = viewport.MaxZoom
	}
	return min(max(zoom, minZoom), maxZoom)
}
