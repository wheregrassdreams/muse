package shell

import (
	"image"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/grip"
)

// paintedAlpha recovers how opaque a capsule painted in ink is over the
// drawer's flat backdrop: the centre pixel is the ink mixed into the canvas by
// its alpha, and a sample beside the capsule is that canvas untouched.
func paintedAlpha(img *image.RGBA, capsule ui.Rect, ink ui.Color) float32 {
	x, y := int(math.Round(float64(capsule.X+capsule.W/2))), int(math.Round(float64(capsule.Y+capsule.H/2)))
	mixed, base := img.RGBAAt(x, y), img.RGBAAt(x-5, y)
	// The red channel moves furthest between the light canvas and either ink.
	return float32(float64(int(base.R)-int(mixed.R)) / float64(int(base.R)-int(ink.R)))
}

func TestDrawerHandleReadsTheSharedGripRamp(t *testing.T) {
	var muted, text ui.Color
	layout := NewLayout(LayoutPorts{
		Frame: func() Frame { return Frame{PanelOpen: true, PanelWidth: 248} },
		RenderPanel: func(c *ui.Context, _ Surface) {
			muted, text = c.Theme().TextMuted, c.Theme().Text
		},
	})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.Frame()
	edge, ok := tester.Find("调整面板宽度")
	if !ok {
		t.Fatal("panel resize edge is missing")
	}
	x, y := edge.X+edge.W/2, edge.Y+edge.H/2
	tester.Move(x, y)
	tester.Frame()
	capsule, ok := tester.Find("侧栏把手")
	if !ok || capsule.H < 39 {
		t.Fatalf("hovered drawer handle = %+v, want the expanded capsule", capsule)
	}
	if got := paintedAlpha(tester.Image(), capsule, muted); math.Abs(float64(got-grip.Alpha(grip.Hover))) > 0.02 {
		t.Fatalf("hovered drawer handle opacity = %.3f, want grip.Alpha(grip.Hover) = %.3f", got, grip.Alpha(grip.Hover))
	}
	// A press alone is the folded panel's louder pull; a drag is the held
	// ramp this handle shares with the grip, so drag before sampling.
	tester.Press(x, y)
	tester.Frame()
	tester.Move(x+4, y)
	tester.Frame()
	tester.Advance(250 * time.Millisecond)
	capsule, ok = tester.Find("侧栏把手")
	if !ok || capsule.H < 55 {
		t.Fatalf("held drawer handle = %+v, want the expanded capsule", capsule)
	}
	if got := paintedAlpha(tester.Image(), capsule, text); math.Abs(float64(got-grip.Alpha(grip.Held))) > 0.02 {
		t.Fatalf("held drawer handle opacity = %.3f, want grip.Alpha(grip.Held) = %.3f", got, grip.Alpha(grip.Held))
	}
}
