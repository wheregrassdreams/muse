package theme

import (
	"fmt"
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestInkFloors pins the floors the quiet ranks promise, measured per pixel:
// the eyebrow and the quiet glyphs carry words and clear 4.5:1, the marker is
// furniture and clears the 3:1 non-text floor on every surface it is drawn on,
// and the muted body ink stays under the primary icon instead of beside it.
func TestInkFloors(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%v", dark), func(t *testing.T) {
			canvas, paper, slot := Canvas(dark), Paper(dark), Slot(dark)

			// Text: the eyebrow names a group and the quiet ink names a count.
			for _, ground := range []struct {
				name string
				bg   style.Color
			}{{"canvas", canvas}, {"paper", paper}} {
				if got := contrast(composite(SectionLabel(dark), ground.bg), ground.bg); got < 4.5 {
					t.Errorf("eyebrow on %s = %.2f:1, want at least 4.5:1", ground.name, got)
				}
			}
			if got := contrast(composite(SidebarIconQuiet(dark), canvas), canvas); got < 4.5 {
				t.Errorf("quiet glyph ink = %.2f:1, want at least 4.5:1", got)
			}

			// Furniture: the marker is dimmer than text on purpose, but it has
			// to be locatable on the page and on a picture's slot.
			marker := MarkdownColors(dark).Marker
			for _, ground := range []struct {
				name string
				bg   style.Color
			}{{"paper", paper}, {"slot", slot}} {
				if got := contrast(uiColor(marker), ground.bg); got < 3 {
					t.Errorf("marker on %s = %.2f:1, want at least 3:1", ground.name, got)
				}
			}

			// Body: muted text clears the text floor on the window's base, and
			// the primary icon still outranks it.
			muted, primary := TextMuted(dark), composite(SidebarIcon(dark), canvas)
			mutedRatio, primaryRatio := contrast(muted, canvas), contrast(primary, canvas)
			if mutedRatio < 4.5 {
				t.Errorf("muted body ink = %.2f:1 on the base, want at least 4.5:1", mutedRatio)
			}
			if mutedRatio >= primaryRatio {
				t.Errorf("muted body ink %.2f:1 is not under the primary icon's %.2f:1", mutedRatio, primaryRatio)
			}
		})
	}
}

// composite lays an alpha colour over an opaque one, as the surfaces do.
func composite(fg, bg style.Color) style.Color {
	a := float32(fg.A) / 255
	channel := func(f, b uint8) uint8 {
		return uint8(float32(f)*a + float32(b)*(1-a) + .5)
	}
	return style.RGB(channel(fg.R, bg.R), channel(fg.G, bg.G), channel(fg.B, bg.B))
}

func uiColor(c color.RGBA) style.Color {
	return style.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}
