package markdown

import (
	"testing"
)

// unwrappedFenceMetrics is the metrics model of the fence layout tests' page:
// the 480 DIP column drawFence draws at the 14 DIP body, so an estimate and a
// frame can be held against each other without a second set of numbers.
func unwrappedFenceMetrics(noWrap bool) PreviewMetrics {
	m := PreviewMetricsFor(480, 0, 0)
	m.Scale = float32(fenceBody) / PreviewBodySize
	m.CodeNoWrap = noWrap
	return m
}

// TestUnwrappedFenceEstimateMatchesItsRows: a no-wrap fence is one row per
// source line, so its estimate is those rows at the panel's line pitch plus
// the panel's padding, and that is what the frame draws.
func TestUnwrappedFenceEstimateMatchesItsRows(t *testing.T) {
	doc := Parse(numberedFence(30, 0))
	drawn := drawFence(t, numberedFence(30, 0), 480, 900, true)
	font := float32(fenceBody) * 0.875
	want := 30*font*1.6 + 2*font
	est := EstimateBlocks(doc, unwrappedFenceMetrics(true), 0)
	if absf(est-want) > 0.5 {
		t.Fatalf("estimate %.2f, want 30 rows of %.2f plus %.2f of panel = %.2f",
			est, font*1.6, 2*font, want)
	}
	if absf(est-drawn.block.H) > 2 {
		t.Fatalf("estimate %.2f, the fence is %.2f tall", est, drawn.block.H)
	}
	if drawn.state.MaxX != 0 {
		t.Fatalf("30 short lines asked for %v DIPs of horizontal scroll", drawn.state.MaxX)
	}
}

// TestUnwrappedFenceEstimateIgnoresLongLines: a 400-character line never
// wraps, so the fence holding it is exactly as tall as thirty short lines and
// the estimate follows it instead of the rows the line would wrap into.
func TestUnwrappedFenceEstimateIgnoresLongLines(t *testing.T) {
	short := Parse(numberedFence(30, 0))
	long := Parse(numberedFence(30, 15))
	m := unwrappedFenceMetrics(true)
	drawnShort := drawFence(t, numberedFence(30, 0), 480, 900, true)
	drawnLong := drawFence(t, numberedFence(30, 15), 480, 900, true)

	if drawnLong.state.MaxX <= 0 {
		t.Fatal("the 400-character line did not scroll sideways")
	}
	if absf(drawnLong.block.H-drawnShort.block.H) > 0.5 {
		t.Fatalf("the long line made the fence %.2f tall, the short one is %.2f", drawnLong.block.H, drawnShort.block.H)
	}
	estShort := EstimateBlocks(short, m, 0)
	estLong := EstimateBlocks(long, m, 0)
	if absf(estLong-estShort) > 0.5 {
		t.Fatalf("estimate %.2f with the long line, %.2f without: a 400-character line added rows", estLong, estShort)
	}
	if absf(estLong-drawnLong.block.H) > 2 {
		t.Fatalf("estimate %.2f, the fence is %.2f tall", estLong, drawnLong.block.H)
	}
	// The rows this fix removes: the long line alone wraps into seven, so
	// the wrapped estimate counts 36 rows where the fence draws 30.
	font := float32(fenceBody) * 0.875
	wantWrapped := 36*font*1.6 + 2*font*0.875
	if wrapped := EstimateBlocks(long, unwrappedFenceMetrics(false), 0); absf(wrapped-wantWrapped) > 0.5 {
		t.Fatalf("the wrapped estimate %.2f, want 36 rows at %.2f", wrapped, wantWrapped)
	}
}

// TestWrappedFenceEstimateIsPinned: with CodeNoWrap off the estimate is the
// value the estimator returned before the unwrapped path existed, row for row.
// The pinned numbers are 609.4375 for 30 rows and 727.0375 once the long line
// wraps into six more.
func TestWrappedFenceEstimateIsPinned(t *testing.T) {
	m := unwrappedFenceMetrics(false)
	if est := EstimateBlocks(Parse(numberedFence(30, 0)), m, 0); absf(est-609.4375) > 0.01 {
		t.Fatalf("a wrapped 30-line fence estimates %.4f, pinned at 609.4375", est)
	}
	if est := EstimateBlocks(Parse(numberedFence(30, 15)), m, 0); absf(est-727.0375) > 0.01 {
		t.Fatalf("a wrapped 30-line fence with a 400-character line estimates %.4f, pinned at 727.0375", est)
	}
}
