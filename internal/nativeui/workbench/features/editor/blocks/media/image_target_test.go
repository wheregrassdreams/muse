package media

import (
	"testing"

	"github.com/wheregrassdreams/tarn/internal/markdown/images"
)

// recordingHost records the display width a picture was requested for and
// returns no asset, so NewImageObject stops at its placeholder. decodeWidth is
// the page's display width; zero leaves the decision to the picture's box.
type recordingHost struct {
	decodeWidth int
	targets     []int
}

func (h *recordingHost) ResolveImage(destination string) string { return destination }

func (h *recordingHost) DecodeWidth() int { return h.decodeWidth }

func (h *recordingHost) LoadImage(_ string, _ bool, targetWidth int) *images.Asset {
	h.targets = append(h.targets, targetWidth)
	return nil
}

// TestImageTargetWidthFollowsTheDisplayBox: the decoder is asked for the box's
// own device pixels rounded up to the canonical ladder bucket, not the source's
// 4096 and never below the box. There is no 720-DIP cap any more: the page's
// widest column is 820 DIP, so a picture in it decodes the 1728 bucket at 2x
// (1640 drawn), where the old cap decoded 1440 and drew them stretched over
// 1640, about 11% soft. A page that knows its own column still passes it (see
// TestNewImageObjectDecodesForThePagesDisplayWidth).
func TestImageTargetWidthFollowsTheDisplayBox(t *testing.T) {
	cases := []struct {
		width float32
		want  int
	}{
		{0, 0},
		{200, 480},   // 400 device pixels -> the next bucket, never below it
		{700, 1440},  // 1400 -> 1440
		{820, 1792},  // 1640 -> 1792
		{2000, 4096}, // 4000 -> 4096
	}
	for _, tc := range cases {
		if got := ImageTargetWidth(tc.width); got != tc.want {
			t.Errorf("ImageTargetWidth(%v) = %d, want %d", tc.width, got, tc.want)
		}
	}
}

// TestNewImageObjectDecodesForThePagesDisplayWidth: the decode target is a
// property of the page, not of this frame's column. A column that narrows with
// the pane (690 -> 660 DIP, a different 64-pixel cache bucket at the old
// contract) asks for the same pixels, which is what stops the picture blinking
// through its skeleton on resize. A different page maximum is a different
// target, so the contract still follows the page.
func TestNewImageObjectDecodesForThePagesDisplayWidth(t *testing.T) {
	const pageTarget = 1440 // ImageTargetWidth(696), the production page column
	host := &recordingHost{decodeWidth: pageTarget}
	NewImageObject(host, "photo.jpg", "", 690, 16, true)
	NewImageObject(host, "photo.jpg", "", 660, 16, true)
	if len(host.targets) != 2 || host.targets[0] != pageTarget || host.targets[1] != host.targets[0] {
		t.Fatalf("loads=%v, want the page's %d device pixels both times", host.targets, pageTarget)
	}

	// A data URL is registered by target width, so passing the page's constant
	// also stops one registry entry per column width.
	host = &recordingHost{decodeWidth: pageTarget}
	NewImageObject(host, "data:image/png;base64,AAAA", "", 300, 16, false)
	NewImageObject(host, "data:image/png;base64,AAAA", "", 690, 16, true)
	if len(host.targets) != 2 || host.targets[0] != pageTarget || host.targets[1] != host.targets[0] {
		t.Fatalf("data URL loads=%v, want the page's %d both times", host.targets, pageTarget)
	}

	host = &recordingHost{decodeWidth: ImageTargetWidth(600)}
	NewImageObject(host, "photo.jpg", "", 600, 16, true)
	if len(host.targets) != 1 || host.targets[0] != 1280 {
		t.Fatalf("narrow page loads=%v, want one request at the 1280 bucket", host.targets)
	}

	// The default 820-DIP page asks for the bucket above its 1640 device
	// pixels (1792), never below it. The old 720-DIP cap would have asked for
	// 1440 and drawn them stretched over 1640, which is the softness this
	// contract removes.
	host = &recordingHost{decodeWidth: ImageTargetWidth(820)}
	NewImageObject(host, "photo.jpg", "", 820, 16, true)
	if len(host.targets) != 1 || host.targets[0] != 1792 {
		t.Fatalf("820-DIP page loads=%v, want one request at the 1792 bucket", host.targets)
	}
}

// TestNewImageObjectFallsBackToTheColumnsDisplayWidth: a host with no
// page-wide width (zero) keeps the picture's own box as the target, so
// surfaces that do not lay out a page are unchanged.
func TestNewImageObjectFallsBackToTheColumnsDisplayWidth(t *testing.T) {
	host := &recordingHost{}
	NewImageObject(host, "photo.jpg", "", 700, 16, true)
	if len(host.targets) != 1 || host.targets[0] != 1440 {
		t.Fatalf("loads=%v, want one request at the 1440 bucket", host.targets)
	}
}
