package imagepreview

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/viewport"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/imagebitmap"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/preview"
	"github.com/wheregrassdreams/tarn/platform"
)

func TestTypedActionsUpdatePreviewState(t *testing.T) {
	state := state{open: true, transform: viewport.NewTransform(), baseZoom: 0.5}
	state.Apply(Action{Kind: SetBaseZoom, Scale: 0.75})
	state.Apply(Action{Kind: ResetView})
	if vm := state.ViewModel(); vm.Zoom != 1 || vm.X != 0 || vm.Y != 0 || vm.BaseZoom != 0.75 {
		t.Fatalf("reset state = %+v", vm)
	}
}

func TestCloseClearsImageReferences(t *testing.T) {
	state := state{source: "image.png", open: true, loading: true, transform: viewport.NewTransform()}
	state.Close()
	vm := state.ViewModel()
	if vm.Open || vm.Loading || vm.Source != "image.png" || state.asset != nil || state.bmp != nil {
		t.Fatalf("closed preview state = %+v", vm)
	}
}

func TestContentCloseIsIdempotent(t *testing.T) {
	closed := 0
	content := NewContent("image.png", "image.png", nil, nil, nil, nil, func() { closed++ })
	content.state = state{source: "image.png", open: true, transform: viewport.NewTransform()}
	content.Close()
	content.Close()
	if closed != 1 || !content.closed || content.state.open || content.state.bmp != nil {
		t.Fatalf("content close count=%d closed=%v state=%+v", closed, content.closed, content.state.ViewModel())
	}
}

func TestOpenMissingLocalImageStopsLoading(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.png")
	var state state
	state.Open(path, "missing.png", nil, platform.NewLocalImageFiles(), nil, nil, 0)
	if state.asset == nil || !state.asset.Failed() {
		t.Fatal("missing local image was not reported as failed by the asset")
	}
	if state.ViewModel().Loading {
		t.Fatal("missing local image remained in loading state")
	}
}

func TestOpenDecodeFailureStopsLoading(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invalid.png")
	if err := os.WriteFile(path, []byte("not an image"), 0o600); err != nil {
		t.Fatal(err)
	}

	mainQueue := make(chan func(), 1)
	var state state
	state.Open(path, "invalid.png", nil, platform.NewLocalImageFiles(), func(complete func()) { mainQueue <- complete }, nil, 0)

	select {
	case complete := <-mainQueue:
		complete()
	case <-time.After(5 * time.Second):
		t.Fatal("decode failure did not complete image loading")
	}
	if !state.asset.Loaded() || !state.asset.Failed() {
		t.Fatalf("invalid image asset loaded=%v failed=%v, want completed failure", state.asset.Loaded(), state.asset.Failed())
	}
	if state.ViewModel().Loading {
		t.Fatal("decode failure left preview in loading state")
	}
}

// TestZoomTargetWidthUpgradesPastOneToOne: at fit the decoded width is
// already the box's device width, so no request; a zoom past 100 % asks for
// the drawn width, capped by the source's own pixels.
func TestZoomTargetWidthUpgradesPastOneToOne(t *testing.T) {
	defer imagebitmap.SetDeviceScale(imagebitmap.DefaultDeviceScale)
	imagebitmap.SetDeviceScale(2)

	const bw, bh, winW, winH = 2240, 1493, 1200, 800
	if got := zoomTargetWidth(bw, bh, winW, winH, 1, 6000); got != 0 {
		t.Fatalf("fit zoom requested width %d, want no upgrade", got)
	}
	base := preview.FitScale(bw, bh, winW, winH)
	want := imagebitmap.TargetWidth(bw * base * 2)
	if got := zoomTargetWidth(bw, bh, winW, winH, 2, 6000); got != want {
		t.Fatalf("2x zoom width = %d, want %d", got, want)
	}
	if got := zoomTargetWidth(bw, bh, winW, winH, 2, 3000); got != 3000 {
		t.Fatalf("2x zoom width = %d, want the 3000-pixel source cap", got)
	}
}
