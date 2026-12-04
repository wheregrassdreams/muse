package media

import (
	"testing"

	"muse/markdown/images"
)

// recordingHost records the display width a picture was requested for and
// returns no asset, so NewImageObject stops at its placeholder.
type recordingHost struct {
	targets []int
}

func (h *recordingHost) ResolveImage(destination string) string { return destination }

func (h *recordingHost) LoadImage(_ string, _ bool, targetWidth int) *images.Asset {
	h.targets = append(h.targets, targetWidth)
	return nil
}

// TestImageTargetWidthFollowsTheDisplayBox: the page draws a picture at no more
// than 720 DIPs, two device pixels per DIP, so the decoder is asked for the box
// it can actually show, not the source's 4096 pixels.
func TestImageTargetWidthFollowsTheDisplayBox(t *testing.T) {
	cases := []struct {
		width float32
		want  int
	}{
		{0, 0},
		{200, 400},
		{700, 1400},
		{720, 1440},
		{2000, 1440},
	}
	for _, tc := range cases {
		if got := ImageTargetWidth(tc.width); got != tc.want {
			t.Errorf("ImageTargetWidth(%v) = %d, want %d", tc.width, got, tc.want)
		}
	}
}

func TestNewImageObjectAsksForTheColumnsDisplayWidth(t *testing.T) {
	host := &recordingHost{}
	NewImageObject(host, "photo.jpg", "", 700, 16, true)
	if len(host.targets) != 1 || host.targets[0] != 1400 {
		t.Fatalf("loads=%v, want one request at 1400 device pixels", host.targets)
	}
	host = &recordingHost{}
	NewImageObject(host, "data:image/png;base64,AAAA", "", 300, 16, false)
	if len(host.targets) != 1 || host.targets[0] != 600 {
		t.Fatalf("data URL loads=%v, want one request at 600 device pixels", host.targets)
	}
}
