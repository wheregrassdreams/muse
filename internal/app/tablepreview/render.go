package tablepreview

import (
	"image/color"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// draw paints the laid-out table into rect, which is the content box in
// window DIPs. Geometry and glyphs both scale by scale, and each wrapped line
// is shaped at its drawn size so zoomed text stays crisp instead of being
// resampled from a page-sized raster.
//
// Every cell draws inside its own text rectangle: the wrap already keeps a
// line within the column, and the clip makes a metric difference between
// measuring and painting unable to bleed one cell's glyphs into its
// neighbour. The table itself carries no background: the viewer draws the
// paper plate from Plate behind it, so the grid and text land on an opaque
// sheet.
func (l *tableLayout) draw(p *ui.Painter, rect ui.Rect, scale float32, pal *ui.Theme) {
	if l == nil || p == nil || scale <= 0 || rect.W <= 0 || rect.H <= 0 {
		return
	}
	dark := pal != nil && pal.Dark
	body, rule := tableInk(dark)
	border := max(cellBorder*scale, 0.75)
	p.Clip(rect, tableRadius*scale, func() {
		for i := 1; i < len(l.rowY)-1; i++ {
			y := rect.Y + l.rowY[i]*scale
			p.Fill(ui.Rect{X: rect.X, Y: y - border/2, W: rect.W, H: border}, rule, 0)
		}
		for c := 1; c < len(l.colX)-1; c++ {
			x := rect.X + l.colX[c]*scale
			p.Fill(ui.Rect{X: x - border/2, Y: rect.Y, W: border, H: rect.H}, rule, 0)
		}
		for _, cell := range l.cells {
			box := ui.Rect{
				X: rect.X + cell.textRect.X*scale,
				Y: rect.Y + cell.textRect.Y*scale,
				W: cell.textRect.W * scale,
				H: cell.textRect.H * scale,
			}
			p.Clip(box, 0, func() {
				for _, line := range cell.lines {
					painted := ui.Rect{
						X: rect.X + line.rect.X*scale,
						Y: rect.Y + line.rect.Y*scale,
						W: line.rect.W * scale,
						H: line.rect.H * scale,
					}
					if l.paintLine != nil {
						l.paintLine(cell, line, painted)
					}
					if line.draw == "" {
						continue
					}
					font := ui.Font{
						Family: l.font.Family, Size: l.font.Size * scale,
						Weight: cell.weight, LineHeight: l.font.LineHeight,
					}
					spans := l.lineSpans(cell, line, scale, pal, dark)
					if len(spans) == 0 {
						continue
					}
					shaped := ui.ShapeRichText(spans, font, 0)
					p.TextLayout(shaped,
						painted.X,
						painted.Y,
						body)
				}
			})
		}
		p.Stroke(rect, rule, tableRadius*scale, border)
	})
}

func tableInk(dark bool) (body, rule ui.Color) {
	palette := theme.MarkdownColors(dark)
	return uiColor(palette.Body), uiColor(palette.TableRule)
}

// lineSpans converts one laid-out line's styled spans into the rich-text
// spans the painter shapes. The layout owns wrapping and measurement; the
// renderer owns color, so the same spans can be measured without a theme and
// painted for the current one. Inline code keeps the editor's mono face and
// quiet wash but drops its padding: a table cell is too small for a code
// plate, so the background hugs the glyphs with only a small radius.
func (l *tableLayout) lineSpans(cell tableCell, line cellLine, scale float32, pal *ui.Theme, dark bool) []ui.Span {
	palette := theme.MarkdownColors(dark)
	body := uiColor(palette.Body)
	codeBackground := uiColor(palette.InlineCodeBackground)
	codeInk := uiColor(palette.InlineCodeText)
	radius := max(2*scale, 1)
	var linkInk ui.Color
	linkResolved := false

	spans := make([]ui.Span, 0, len(line.spans))
	for _, part := range line.spans {
		style := part.style
		span := ui.Span{Text: part.text, Color: body, Size: l.font.Size * scale}
		weight := cell.weight
		if style.bold {
			weight = max(weight, boldWeight)
		}
		span.Weight = weight
		span.Italic = style.italic || style.math
		span.Strikethrough = style.strike
		switch {
		case style.code:
			span.Font = monoFamily
			span.Size = l.font.Size * codeScale * scale
			span.Background = codeBackground
			span.Color = codeInk
			span.Radius = radius
		case style.math:
			span.Font = mathFamily
		default:
			span.Font = l.font.Family
		}
		if style.link != "" {
			if !linkResolved {
				accent := ui.Color{}
				if pal != nil {
					accent = pal.Accent
				}
				linkInk = theme.From(accent, dark).Link
				linkResolved = true
			}
			span.Color = linkInk
			span.Underline = true
		}
		spans = append(spans, span)
	}
	return spans
}

func uiColor(c color.RGBA) ui.Color {
	return ui.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}
