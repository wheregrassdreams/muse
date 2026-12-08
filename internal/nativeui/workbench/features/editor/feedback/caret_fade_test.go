package feedback

import (
	"math"
	"testing"
	"time"
)

func TestCaretOpacityIsSolidForTheFirstPeriod(t *testing.T) {
	for _, fade := range []bool{false, true} {
		for _, rest := range []time.Duration{0, CaretBlinkPeriod / 2, CaretBlinkPeriod - time.Nanosecond} {
			alpha, drawn := CaretOpacity(rest, fade)
			if !drawn || alpha != 1 {
				t.Fatalf("CaretOpacity(%s, fade=%v) = (%v, %v), want solid", rest, fade, alpha, drawn)
			}
		}
		alpha, drawn := CaretOpacity(CaretBlinkPeriod+CaretFadeDuration+50*time.Millisecond, fade)
		if drawn || alpha != 0 {
			t.Fatalf("CaretOpacity(steady hidden, fade=%v) = (%v, %v), want hidden", fade, alpha, drawn)
		}
	}
}

func TestCaretNextRedrawFollowsTheRestClock(t *testing.T) {
	tests := []struct {
		name string
		rest time.Duration
		fade bool
		want time.Duration
	}{
		{name: "solid phase", rest: 200 * time.Millisecond, want: CaretBlinkPeriod - 200*time.Millisecond},
		{name: "solid phase with fade", rest: 200 * time.Millisecond, fade: true, want: CaretBlinkPeriod - 200*time.Millisecond},
		{name: "fade out without fade", rest: CaretBlinkPeriod, want: CaretBlinkPeriod},
		{name: "fade out step", rest: CaretBlinkPeriod, fade: true, want: 16 * time.Millisecond},
		{name: "steady hidden", rest: CaretBlinkPeriod + CaretFadeDuration + 50*time.Millisecond, want: CaretBlinkPeriod - CaretFadeDuration - 50*time.Millisecond},
		{name: "fade in step", rest: 2 * CaretBlinkPeriod, fade: true, want: 16 * time.Millisecond},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CaretNextRedraw(tt.rest, tt.fade); got != tt.want {
				t.Fatalf("CaretNextRedraw(%s, fade=%v) = %s, want %s", tt.rest, tt.fade, got, tt.want)
			}
		})
	}
}

func TestCaretFadeOpacity(t *testing.T) {
	tests := []struct {
		name  string
		phase time.Duration
		alpha float32
		fades bool
	}{
		{name: "initial caret remains visible", phase: 0, alpha: 1},
		{name: "caret remains visible after navigation reset", phase: 60 * time.Millisecond, alpha: 1},
		{name: "initial phase ends without a fade restart", phase: 120 * time.Millisecond, alpha: 1},
		{name: "steady visible", phase: 200 * time.Millisecond, alpha: 1},
		{name: "fade out start", phase: CaretBlinkPeriod, alpha: 1, fades: true},
		{name: "fade out midpoint", phase: CaretBlinkPeriod + 60*time.Millisecond, alpha: 0.5, fades: true},
		{name: "steady hidden", phase: CaretBlinkPeriod + 200*time.Millisecond, alpha: 0},
		{name: "next cycle fade in", phase: 2 * CaretBlinkPeriod, alpha: 0, fades: true},
		{name: "subsequent fade in midpoint", phase: 2*CaretBlinkPeriod + 60*time.Millisecond, alpha: 0.5, fades: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			alpha, fading := CaretFadeOpacity(tt.phase)
			if math.Abs(float64(alpha-tt.alpha)) > 0.001 || fading != tt.fades {
				t.Fatalf("CaretFadeOpacity(%s) = (%v, %v), want (%v, %v)", tt.phase, alpha, fading, tt.alpha, tt.fades)
			}
		})
	}
}
