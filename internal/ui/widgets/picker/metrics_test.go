package picker

import (
	"testing"
	"time"

	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

func TestGeometryIsTheDesignsWidthsAndThreshold(t *testing.T) {
	cases := []struct {
		name    string
		window  float32
		wants   bool
		width   float32
		preview bool
	}{
		{"wide with preview", 900, true, 760, true},
		{"exactly 720 keeps it", 720, true, 708, true},
		{"719 drops it", 719, true, 686, false},
		{"no preview asked", 900, false, 686, false},
		{"very narrow clamps", 660, true, 648, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Geometry(tc.window, tc.wants)
			if got.Width != tc.width {
				t.Fatalf("width = %v, want %v", got.Width, tc.width)
			}
			if got.Preview != tc.preview {
				t.Fatalf("preview = %v, want %v", got.Preview, tc.preview)
			}
			if got.Preview && got.PreviewWidth != 320 {
				t.Fatalf("preview width = %v, want 320", got.PreviewWidth)
			}
			if !got.Preview && got.PreviewWidth != 0 {
				t.Fatalf("dropped preview kept width %v", got.PreviewWidth)
			}
		})
	}
}

func TestShellMetricsAreTheFamilyNumbers(t *testing.T) {
	if PanelRadius != theme.CardRadius || PanelBorder != theme.CardBorderWidth {
		t.Fatalf("card = %v/%v, want the theme's %v/%v", PanelRadius, PanelBorder, theme.CardRadius, theme.CardBorderWidth)
	}
	if RowHeight != 40 || IndicatorSize != 24 || IndicatorRadius != 6 || IndicatorGap != 8 {
		t.Fatalf("row/tile = %v/%v/%v/%v, want 40/24/6/8", RowHeight, IndicatorSize, IndicatorRadius, IndicatorGap)
	}
	if RowRadius != PanelRadius-PanelPadding {
		t.Fatalf("row radius %v is not panel %v minus padding %v", RowRadius, PanelRadius, PanelPadding)
	}
	if TitleSize != 13 || TitleWeight != 500 || CaptionSize != 11 {
		t.Fatalf("type = %v/%v/%v, want 13/500/11", TitleSize, TitleWeight, CaptionSize)
	}
	if Debounce != 60*time.Millisecond {
		t.Fatalf("debounce = %v, want 60 ms", Debounce)
	}
	if PreviewContentWidth() != PreviewWidth-2*PreviewPadding {
		t.Fatalf("preview content %v", PreviewContentWidth())
	}
}
