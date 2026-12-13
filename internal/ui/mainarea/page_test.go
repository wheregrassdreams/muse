package mainarea

import (
	"math"
	"testing"
)

// TestContentTopIsTheNoteRhythm pins the arithmetic both bodies share: the
// main-area top, then the metadata row and its gap. An in-flow header has already spent
// its band, so only the remainder is reserved; a floating one spends nothing.
func TestContentTopIsTheNoteRhythm(t *testing.T) {
	cases := []struct {
		name  string
		frame MainFrame
		want  float32
	}{
		{
			name:  "floating header, metadata row",
			frame: MainFrame{TopInset: 40, HeaderHeight: 44, HeaderFloats: true, MetadataHeight: 24},
			want:  40 + 24 + MetadataGap,
		},
		{
			name:  "in-flow header, metadata row",
			frame: MainFrame{TopInset: 40, HeaderHeight: 44, MetadataHeight: 24},
			want:  40 + 24 + MetadataGap - 44,
		},
		{
			name:  "no metadata row",
			frame: MainFrame{TopInset: 40, HeaderFloats: true},
			want:  40,
		},
		{
			name:  "no inset falls back to the header band",
			frame: MainFrame{HeaderHeight: 44, HeaderFloats: true, MetadataHeight: 24},
			want:  44 + 24 + MetadataGap,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.frame.ContentTop(); math.Abs(float64(got-tc.want)) > 0.01 {
				t.Fatalf("ContentTop = %.2f, want %.2f", got, tc.want)
			}
			if got := tc.frame.MainTop(); got < 0 {
				t.Fatalf("MainTop = %.2f, want a non-negative line", got)
			}
		})
	}
}
