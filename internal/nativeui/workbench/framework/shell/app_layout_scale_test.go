package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/imagebitmap"
)

// TestWindowScaleFeedsTheDecodePolicy: the shell is the one place a frame
// knows the window's real device scale, so it must hand it to the shared
// decode policy. A scale change is what makes the next layout ask for pixels at
// the new density; the unchanged case is covered by the policy's own test.
func TestWindowScaleFeedsTheDecodePolicy(t *testing.T) {
	defer imagebitmap.SetDeviceScale(imagebitmap.DefaultDeviceScale)
	layout := NewLayout(LayoutPorts{Frame: func() Frame { return Frame{} }})
	tester := ui.NewTester(layout.Render, 1000, 700)
	tester.SetScale(2)
	tester.Frame()
	if got := imagebitmap.DeviceScale(); got != 2 {
		t.Fatalf("a 2x window left the decode scale at %v", got)
	}
	tester.SetScale(3)
	tester.Frame()
	if got := imagebitmap.DeviceScale(); got != 3 {
		t.Fatalf("a 3x window left the decode scale at %v", got)
	}
}
