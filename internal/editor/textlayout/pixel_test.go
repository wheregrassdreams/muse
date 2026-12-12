package textlayout

import (
	"image"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func renderLayout(t *testing.T, l *Layout, w, h int) *image.RGBA {
	t.Helper()
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			l.Draw(p, 8, 8, s.RGB(24, 24, 24))
		})
	}, float32(w), float32(h))
	return tt.Image()
}

func imageDelta(a, b *image.RGBA) (pixels, max int) {
	if a.Bounds() != b.Bounds() {
		return a.Bounds().Dx() * a.Bounds().Dy(), 255
	}
	for y := a.Bounds().Min.Y; y < a.Bounds().Max.Y; y++ {
		for x := a.Bounds().Min.X; x < a.Bounds().Max.X; x++ {
			r1, g1, b1, _ := a.At(x, y).RGBA()
			r2, g2, b2, _ := b.At(x, y).RGBA()
			d := 0
			for _, pair := range [][2]uint32{{r1, r2}, {g1, g2}, {b1, b2}} {
				v := int(pair[0]>>8) - int(pair[1]>>8)
				if v < 0 {
					v = -v
				}
				if v > d {
					d = v
				}
			}
			if d > 0 {
				pixels++
			}
			if d > max {
				max = d
			}
		}
	}
	return pixels, max
}

// TestFastLanePaintsIdentically draws the fast lane's layout and the smart
// path's layout of the same paragraph and compares the pixels. The geometry
// tests compare caret positions; this one covers what the user sees.
func TestFastLanePaintsIdentically(t *testing.T) {
	font := Font{Family: "sans-serif", Size: 16, LineHeight: 1.7}
	cases := []struct {
		name string
		text string
		// width at which the paragraph is laid out
		width float32
		// wantFast marks the cases the fast lane must take; the others are
		// compared too, to prove the smart path still paints the same.
		wantFast bool
	}{
		{
			name:     "latin-justified",
			text:     "Paragraph 00000: A large Markdown document should keep layout work bounded while scrolling through many independent blocks. The quick brown fox jumps over the lazy dog.",
			width:    820,
			wantFast: true,
		},
		{
			name:  "latin-long",
			text:  "The editor keeps Markdown editable while drawing the result directly in the document. A small change should update only the affected view, so long notes remain comfortable to work with and the caret stays where the writer left it even after a scroll through the page.",
			width: 820,
		},
		{
			name:     "latin-source-lines",
			text:     "This note records the rendering choices for Atlas. The architecture overview's\narchitecture section describes the larger\nsystem; this page focuses on how a note becomes a readable preview.",
			width:    820,
			wantFast: true,
		},
		{
			name:  "cjk-smart",
			text:  "中文排版应当保留原始内容，智能选择断行位置，并使中英文 spacing 保持自然。这是一段足够长的中文正文，用来验证智能排版在中文段落上的换行与标点间距是否保持原样。",
			width: 620,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spans := []ui.Span{{Text: tc.text}}
			shape := ui.TextShape{Width: tc.width}
			fast := Shape(spans, font, shape, true)
			disableFastLane = true
			smart := Shape(spans, font, shape, true)
			disableFastLane = false
			if tc.wantFast && len(fast.segments) != 0 {
				t.Fatalf("fast lane did not take %s", tc.name)
			}
			a := renderLayout(t, fast, 900, 260)
			b := renderLayout(t, smart, 900, 260)
			if pixels, max := imageDelta(a, b); pixels != 0 {
				t.Fatalf("%s differs from the smart path in %d pixels (max channel delta %d)", tc.name, pixels, max)
			}
		})
	}
}
