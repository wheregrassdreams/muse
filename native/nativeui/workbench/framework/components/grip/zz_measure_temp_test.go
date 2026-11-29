package grip

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	"muse/nativeui/workbench/framework/components/icons"
)

func TestZZMeasureIcon(t *testing.T) {
	for _, side := range []float32{17, 17.5, 18, 18.5, 19, 20} {
		box := ui.Rect{X: 2, Y: 2, W: side, H: side}
		img := render(t, 60, 60, func(p *ui.Painter) {
			p.Icon(icons.Fine("grip-vertical"), box, Ink(nil, false))
		})
		cs := clusters(img)
		if len(cs) == 0 {
			t.Fatalf("side %v: no ink", side)
		}
		e := extent(cs)
		dot := cs[0]
		fmt.Printf("side %v: clusters=%d extent=%dx%d (%d..%d, %d..%d) dot0=%dx%d\n",
			side, len(cs), e.width(), e.height(), e.minX, e.maxX, e.minY, e.maxY, dot.width(), dot.height())
	}
}
