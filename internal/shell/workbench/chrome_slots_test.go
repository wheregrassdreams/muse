package shell

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestChromeHostIsTheBandGeometry pins the hand-off: the window's band is the
// retained host's, and the host's numbers are layout.Output's — one geometry
// for the toggles, the strip and the drag regions, read from the window's own
// readers.
func TestChromeHostIsTheBandGeometry(t *testing.T) {
	host := NewWorkbenchHost(Composition{
		Sidebar: testSidebar(true, 268),
		Frame: func() Frame {
			return Frame{
				Page:        PageSurface{Kind: PageEditor},
				TabsOutside: true,
				Surface:     SurfaceFiles,
			}
		},
	})
	tt := ui.NewTester(host.Render, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	chromeHost := host.Chrome()
	if chromeHost == nil {
		t.Fatal("the composition has no chrome host")
	}
	got := chromeHost.Geometry()
	if got.WindowW != 1200 {
		t.Fatalf("window width = %v, want 1200", got.WindowW)
	}
	if got.BandHeight <= 0 {
		t.Fatalf("band height = %v", got.BandHeight)
	}
	if got.MainArea.X < 200 {
		t.Fatalf("main area x = %v, want the open panel width", got.MainArea.X)
	}
	if got.MainArea.Y != got.BandHeight {
		t.Fatalf("main area y = %v, band = %v", got.MainArea.Y, got.BandHeight)
	}
	// The tab strip's box is the layout's, and the dock decides whether there
	// is one at all.
	if chromeHost.TabsRect() != got.Tabs {
		t.Fatalf("TabsRect = %+v, layout Tabs = %+v", chromeHost.TabsRect(), got.Tabs)
	}
	if !got.TabsVisible {
		t.Fatal("the editor's strip is docked in the band but TabsVisible is false")
	}
}
