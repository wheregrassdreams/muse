package shell

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/layout"
)

func TestRenderChromeSlotsReceivesBandGeometry(t *testing.T) {
	open := true
	var got layout.Output
	called := false
	host := NewWorkbenchHost(Composition{
		Frame: func() Frame {
			return Frame{
				Page:       PageSurface{Kind: PageEditor},
				PanelOpen:  open,
				PanelWidth: 268,
				Surface:    SurfaceFiles,
			}
		},
		RenderChromeSlots: func(g layout.Output) { called = true; got = g },
	})
	tt := ui.NewTester(host.Render, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	if !called {
		t.Fatal("RenderChromeSlots was not called")
	}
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

}
