package nativeui

import "testing"

// TestTabPreviewImageTargetWidthFollowsTheMiniatureScale: the card draws the
// page at k, so the picture is decoded for the pixels the card can show, not
// for the page's full size.
func TestTabPreviewImageTargetWidthFollowsTheMiniatureScale(t *testing.T) {
	cases := []struct {
		scale float32
		want  int
	}{
		{1, 1400},
		{0.5, 700},
		{0, 0},
	}
	for _, tc := range cases {
		if got := tabPreviewImageTargetWidth(tc.scale); got != tc.want {
			t.Errorf("tabPreviewImageTargetWidth(%v) = %d, want %d", tc.scale, got, tc.want)
		}
	}
}
