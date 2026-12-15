package media

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/editor/core/markdown/diagrams"
	"github.com/wheregrassdreams/tarn/internal/editor/provider"
	"github.com/wheregrassdreams/tarn/internal/ui/mathvisual"
	"github.com/wheregrassdreams/tarn/internal/ui/zlayers"
	texmath "github.com/wheregrassdreams/tarn/markdown/render/math"
	"image/color"
	"strings"
)

type MathVisual = mathvisual.Visual

func DrawMathRaster(p *ui.Painter, dst ui.Rect, raster *texmath.Raster, dark bool, font string) {
	mathvisual.ForRaster(raster, dark, font).Draw(p, dst)
}

func MathVisualFor(raster *texmath.Raster, dark bool, font string) *MathVisual {
	return mathvisual.ForRaster(raster, dark, font)
}

const mathScale = texmath.MathScale

// MathObject is the immutable layout projection of one typeset formula.
type MathObject struct {
	Raster        *texmath.Raster
	Width, Height float32
	Descent       float32
	Block         bool
}

// TypesetInline creates a cached inline formula and its baseline metrics.
func TypesetInline(tex string, fontSize float32, display bool) (MathObject, bool) {
	tex = strings.TrimSpace(tex)
	if tex == "" {
		return MathObject{}, false
	}
	if display {
		fontSize *= 1.15
	}
	raster, ok := texmath.TypesetCached(tex, float64(fontSize), false)
	if !ok || raster == nil || raster.Image == nil {
		return MathObject{}, false
	}
	bounds := raster.Image.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	width, height := float32(w)*mathScale, float32(h)*mathScale
	ascent := min(raster.Baseline*mathScale, height)
	return MathObject{Raster: raster, Width: width + 2, Height: ascent, Descent: height - ascent}, true
}

// TypesetBlock creates a cached display formula constrained to the available
// width. A zero width leaves the intrinsic raster size unchanged.
func TypesetBlock(tex string, fontSize, width float32) (MathObject, bool) {
	tex = strings.TrimSpace(tex)
	if tex == "" {
		return MathObject{}, false
	}
	raster, ok := texmath.TypesetCached(tex, float64(fontSize*1.2), true)
	if !ok || raster == nil || raster.Image == nil {
		return MathObject{}, false
	}
	bounds := raster.Image.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	fw, fh := float32(w)*mathScale, float32(h)*mathScale
	if width > 0 && fw > width {
		fh = fh * width / fw
		fw = width
	}
	return MathObject{Raster: raster, Width: fw, Height: fh, Block: true}, true
}

// InlineMathHost exposes the small set of live editor facts needed to build a
// detached inline-math preview. It does not expose parser or selection state.
type InlineMathHost interface {
	PreviewAllowed() bool
	ActiveFormula() (sourceOffset int, tex string, ok bool)
	CaretOffset() int
	CaretRect(sourceOffset int) (ui.Rect, bool)
	Viewport() (Viewport, float32)
	TextStyle() (fontSize float32, font string, dark bool)
	Typeset(tex string, fontSize float32) (raster *texmath.Raster, width, height, descent float32, ok bool)
}

// InlineMathPreview builds the preview frame from a short-lived host view.
// It owns anchor fallback and failure presentation policy; the host retains
// parser, caret, theme, and typesetting ownership.
func InlineMathPreview(host InlineMathHost) (MathPreviewFrame, bool) {
	if host == nil {
		return MathPreviewFrame{}, false
	}
	// The formula first: PreviewAllowed reads the session that ActiveFormula
	// begins on the frame the caret lands in it.
	start, tex, ok := host.ActiveFormula()
	if !ok || !host.PreviewAllowed() {
		return MathPreviewFrame{}, false
	}
	viewport, scrollY := host.Viewport()
	anchor, ok := previewAnchor(host, viewport, scrollY, start)
	if !ok {
		return MathPreviewFrame{}, false
	}
	fontSize, font, dark := host.TextStyle()
	frame := MathPreviewFrame{Viewport: viewport, Anchor: anchor, FontSize: fontSize, Font: font, Dark: dark}
	raster, width, height, descent, rendered := host.Typeset(tex, fontSize)
	if !rendered || raster == nil {
		frame.Width, frame.Height, frame.Failed = 240, 48, true
		return frame, true
	}
	frame.Raster = raster
	frame.Width, frame.Height = width, height+descent
	return frame, true
}

func previewAnchor(host InlineMathHost, viewport Viewport, scrollY float32, sourceOffset int) (Viewport, bool) {
	anchor, ok := host.CaretRect(sourceOffset)
	if !ok {
		return Viewport{}, false
	}
	anchor.X += viewport.X
	anchor.Y += viewport.Y - scrollY
	if anchor.Y+anchor.H <= viewport.Y || anchor.Y >= viewport.Y+viewport.H {
		caret := host.CaretOffset()
		anchor, ok = host.CaretRect(caret)
		if !ok {
			return Viewport{}, false
		}
		anchor.X += viewport.X
		anchor.Y += viewport.Y - scrollY
	}
	return Viewport{X: anchor.X, Y: anchor.Y, W: anchor.W, H: anchor.H}, true
}

// Viewport is an editor-local rectangle in logical pixels.
type Viewport struct {
	X, Y, W, H float32
}

// MathPreviewFrame is a detached view of an active formula preview.
type MathPreviewFrame struct {
	Viewport Viewport
	Anchor   Viewport
	Raster   *texmath.Raster
	Width    float32
	Height   float32
	FontSize float32
	Font     string
	Dark     bool
	Failed   bool
}

func DrawInlineMathPreview(frame MathPreviewFrame) {
	DrawInlineMathPreviewWith(frame, provider.Text{})
}

// DrawInlineMathPreviewWith draws the preview using the host's Text provider.
func DrawInlineMathPreviewWith(frame MathPreviewFrame, tx provider.Text) {
	viewport := ui.Rect{X: frame.Viewport.X, Y: frame.Viewport.Y, W: frame.Viewport.W, H: frame.Viewport.H}
	anchor := ui.Rect{X: frame.Anchor.X, Y: frame.Anchor.Y, W: frame.Anchor.W, H: frame.Anchor.H}
	w, h := frame.Width+24, frame.Height+24
	card, ok := MathPreviewBounds(viewport, anchor, w, h)
	if !ok {
		return
	}
	zlayers.Build(zlayers.BlockToolbar, func() {
		// TODO(mygo 1.0): .Left(card.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(card.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Width(card.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(card.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Position(s.Absolute), s.Left(card.X), s.Top(card.Y), s.Width(card.W), s.Height(card.H)).
			Draw(func(p *ui.Painter, r ui.Rect) {
				// The floating card needs an opaque surface so underlying text cannot
				// bleed through the math preview.
				p.Fill(r, p.Theme().Background, 8)
				p.Border(r, p.Theme().Border, 1, 8)
				p.Clip(r, 8, func() {
					if frame.Failed || frame.Raster == nil {
						p.RichText(r.X+12, r.Y+12, max(r.W-24, 1), ui.Span{Text: tx.EditorMathRenderError(), Style: s.Of(s.FontSize(frame.FontSize*0.8), s.TextColor(p.Theme().TextMuted))})
						return
					}
					dst := ui.Rect{X: r.X + 12, Y: r.Y + 12, W: max(r.W-24, 1), H: max(r.H-24, 1)}
					DrawMathRaster(p, dst, frame.Raster, frame.Dark, frame.Font)
				})
			})
	})
}

func MathPreviewBounds(view, anchor ui.Rect, w, h float32) (ui.Rect, bool) {
	const gap = float32(8)
	if view.W <= 2*gap || view.H <= 2*gap || anchor.Y+anchor.H <= view.Y || anchor.Y >= view.Y+view.H {
		return ui.Rect{}, false
	}
	w = min(w, view.W-2*gap)
	h = min(h, view.H-2*gap)
	y := anchor.Y + anchor.H + gap
	if y+h > view.Y+view.H-gap {
		y = anchor.Y - gap - h
	}
	y = max(view.Y+gap, min(y, view.Y+view.H-gap-h))
	x := max(view.X+gap, min(anchor.X, view.X+view.W-gap-w))
	return ui.Rect{X: x, Y: y, W: w, H: h}, true
}

// DiagramTheme projects resolved editor colors into the renderer-neutral
// diagram theme model.
func DiagramTheme(panel, text, muted, border, surfaceAlt, accent s.Color) *diagrams.Theme {
	colorOf := func(value s.Color) color.RGBA {
		return color.RGBA{R: value.R, G: value.G, B: value.B, A: value.A}
	}
	return &diagrams.Theme{
		Bg: colorOf(panel), Fg: colorOf(text), Muted: colorOf(muted), Line: colorOf(border),
		Surface: colorOf(panel), SurfaceAlt: colorOf(surfaceAlt), Border: colorOf(border),
		Accent: colorOf(accent), Radius: 4,
	}
}

// PreviewDiagram parses a detached preview model and copies its mutable label
// slice before handing the result to another UI surface.
func PreviewDiagram(source string, theme *diagrams.Theme) (diagrams.Result, bool) {
	result, ok := diagrams.Parse(source, diagrams.Options{Theme: theme})
	if !ok {
		return diagrams.Result{}, false
	}
	result.Labels = append([]diagrams.Label(nil), result.Labels...)
	return result, true
}

// DiagramBarPressOffset positions the document offset under a pointer press
// on a horizontal scroll track. Presses on the thumb keep the current offset.
func DiagramBarPressOffset(offset, pointerX, trackX, trackWidth, thumbX, thumbWidth, maxOffset float32, onThumb bool) float32 {
	if onThumb {
		return clampDiagramOffset(offset, maxOffset)
	}
	travel := trackWidth - thumbWidth
	if travel <= 0 {
		return 0
	}
	position := clampDiagramOffset((pointerX-trackX-thumbWidth/2)/travel, 1)
	return position * maxOffset
}

// DiagramBarDragOffset maps a thumb drag to the corresponding content offset.
func DiagramBarDragOffset(startOffset, startX, pointerX, maxOffset, trackWidth, thumbWidth float32) float32 {
	travel := trackWidth - thumbWidth
	if travel <= 0 || maxOffset <= 0 {
		return 0
	}
	return clampDiagramOffset(startOffset+(pointerX-startX)*maxOffset/travel, maxOffset)
}

// DiagramPanOffset maps a body drag to a horizontal content offset.
func DiagramPanOffset(startOffset, startX, pointerX, maxOffset float32) float32 {
	return clampDiagramOffset(startOffset-(pointerX-startX), maxOffset)
}

// DiagramScrollOffset applies a wheel or trackpad delta to a horizontal
// content offset.
func DiagramScrollOffset(offset, delta, maxOffset float32) float32 {
	return clampDiagramOffset(offset+delta, maxOffset)
}

func clampDiagramOffset(offset, maxOffset float32) float32 {
	if maxOffset <= 0 {
		return 0
	}
	return min(max(offset, 0), maxOffset)
}
