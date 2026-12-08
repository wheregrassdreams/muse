package markdown

import (
	"github.com/egoist/mygo/ui"
	texmath "github.com/wheregrassdreams/tarn/internal/markdown/math"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/mathvisual"
)

// MathVisual is a shared cached formula bitmap and its system-font fallback.
type MathVisual = mathvisual.Visual

func mathBitmap(expr string, size float64, dark bool, display bool) *ui.Bitmap {
	visual := mathvisual.Typeset(expr, size, dark, display, "")
	if visual == nil {
		return nil
	}
	return visual.Bitmap()
}

func mathRendered(expr string, size float64, dark bool, display bool, fontFamily string) *MathVisual {
	return mathvisual.Typeset(expr, size, dark, display, fontFamily)
}

func drawMathBlock(c *ui.Context, visual *MathVisual, s rstyle) {
	if visual == nil || visual.Bitmap() == nil {
		return
	}
	// A card typesets its formula at its own size and paints it at that size;
	// a page keeps the 1.4x the editor's display formulas have always had.
	draw := float32(1.4)
	if p := s.o.Preview; p != nil && p.MathDraw > 0 {
		draw = p.MathDraw
	}
	w, h := visual.Bitmap().Size()
	fw := float32(w) * 72 / texmath.MathDPI * draw
	fh := float32(h) * 72 / texmath.MathDPI * draw
	maxW := s.contentWidth()
	if fw > maxW {
		fh = fh * maxW / fw
		fw = maxW
	}
	// A preview gives display math a band derived from its type scale, so
	// the formula shrinks with the card and never runs past its edge. An
	// editor draws the formula at its natural size in a centered row.
	band := float32(0)
	if s.o.Preview != nil {
		band = s.o.Preview.MathBand()
		fit, ok := s.fitMedia(band)
		if !ok {
			return
		}
		band = fit
		if fh > band {
			fw = fw * band / fh
			fh = band
		}
	}
	row := ui.Row(c).FillWidth().Justify(ui.Center).AlignItems(ui.Center)
	if band > 0 {
		row = row.Height(band)
	} else {
		row = row.Padding(8, 0)
	}
	row.Children(func() {
		ui.Box(c).Size(fw, fh).Draw(func(p *ui.Painter, r ui.Rect) { visual.Draw(p, r) })
	})
}

// RenderMath exposes the math-font bitmap portion of a formula.
func RenderMath(expr string, size float64, dark bool) *ui.Bitmap {
	return mathBitmap(expr, size, dark, true)
}

// RenderMathVisual typesets a formula with the host text renderer's CJK font.
func RenderMathVisual(expr string, size float64, dark bool, display bool, fontFamily string) *MathVisual {
	return mathRendered(expr, size, dark, display, fontFamily)
}

// RenderMathBaseline returns the formula bitmap and its baseline in pixels.
func RenderMathBaseline(expr string, size float64, dark bool) (*ui.Bitmap, float32) {
	visual := mathRendered(expr, size, dark, false, "")
	if visual == nil {
		return nil, 0
	}
	return visual.Bitmap(), visual.Baseline()
}
