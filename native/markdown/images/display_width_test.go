package images

import (
	"math"
	"slices"
	"testing"
)

// TestDisplayWidthLadderIsCanonical pins the contract every surface relies on:
// the ladder is sorted, every bucket maps to itself, a request always rounds
// UP (never narrower than the box drawing it), the mapping is monotonic, and
// the steps stay inside the documented padding budget.
func TestDisplayWidthLadderIsCanonical(t *testing.T) {
	ladder := DisplayWidthLadder()
	if len(ladder) < 8 {
		t.Fatalf("ladder has %d entries, too coarse to be a ladder", len(ladder))
	}
	if ladder[0] != 16 {
		t.Fatalf("ladder starts at %d, want 16 (the smallest thumbnail bucket)", ladder[0])
	}
	for i, width := range ladder {
		if width <= 0 {
			t.Fatalf("ladder[%d]=%d, want a positive width", i, width)
		}
		if i > 0 && ladder[i-1] >= width {
			t.Fatalf("ladder is not increasing at %d: %d then %d", i, ladder[i-1], width)
		}
		if got := DisplayWidthBucket(width); got != width {
			t.Fatalf("bucket(%d)=%d, want the bucket itself", width, got)
		}
		if i > 0 {
			ratio := float64(width) / float64(ladder[i-1])
			// Below 1024 the steps may be as wide as 1.25 (small pixel
			// counts); above it the ladder keeps the worst-case area padding
			// near a quarter, so a page or overlay decode adds no more.
			limit := 1.25
			if ladder[i-1] >= 1024 {
				limit = 1.15
			}
			if ratio > limit+1e-9 {
				t.Fatalf("step %d -> %d is x%.3f, want at most x%.2f", ladder[i-1], width, ratio, limit)
			}
		}
	}

	// Rounding up, monotonic, idempotent: the three properties a decode cache
	// key needs. One below a bucket lands on it; the bucket itself stays.
	for i := 1; i < len(ladder); i++ {
		if got := DisplayWidthBucket(ladder[i] - 1); got != ladder[i] {
			t.Fatalf("bucket(%d)=%d, want the next bucket %d", ladder[i]-1, got, ladder[i])
		}
	}
	previous := 0
	for width := 1; width <= 4200; width++ {
		got := DisplayWidthBucket(width)
		if got < width {
			t.Fatalf("bucket(%d)=%d downscales the drawn box", width, got)
		}
		if got < previous {
			t.Fatalf("bucket(%d)=%d is below the previous %d: not monotonic", width, got, previous)
		}
		if next := DisplayWidthBucket(got); next != got {
			t.Fatalf("bucket is not idempotent: bucket(%d)=%d then %d", got, got, next)
		}
		previous = got
	}

	// Above the table a very wide viewport keeps rounding up, never down.
	if got := DisplayWidthBucket(4097); got != 4608 {
		t.Fatalf("bucket(4097)=%d, want the next 512 step 4608", got)
	}
	if got := DisplayWidthBucket(0); got != 0 {
		t.Fatalf("bucket(0)=%d, want 0 (source size)", got)
	}
	if got := DisplayWidthBucket(-5); got != 0 {
		t.Fatalf("bucket(-5)=%d, want 0", got)
	}
}

// TestDisplayWidthLadderWorstCaseAreaPadding documents the pixel budget: a box
// drawn just above a bucket decodes at the next one. The thumbnail ladder is
// fine where the app draws icons; the loose steps are the content-card band,
// and at the page/overlay sizes the extra pixels stay near a quarter.
func TestDisplayWidthLadderWorstCaseAreaPadding(t *testing.T) {
	ladder := DisplayWidthLadder()
	type step struct {
		from, to int
		area     float64
	}
	var worstSmall, worstLarge step
	for i := 1; i < len(ladder); i++ {
		from, to := ladder[i-1], ladder[i]
		// The worst request in a bucket is one pixel above the previous one.
		area := (float64(to)/float64(from+1))*(float64(to)/float64(from+1)) - 1
		s := step{from: from, to: to, area: area}
		if from < 1024 {
			if area > worstSmall.area {
				worstSmall = s
			}
			continue
		}
		if area > worstLarge.area {
			worstLarge = s
		}
	}
	t.Logf("worst area padding below 1024: %d -> %d = +%.1f%% pixels", worstSmall.from, worstSmall.to, worstSmall.area*100)
	t.Logf("worst area padding at 1024+: %d -> %d = +%.1f%% pixels", worstLarge.from, worstLarge.to, worstLarge.area*100)
	if worstSmall.area > 0.6 {
		t.Fatalf("card-band padding +%.1f%% pixels, want at most 60%%", worstSmall.area*100)
	}
	if worstLarge.area > 0.35 {
		t.Fatalf("page-band padding +%.1f%% pixels, want at most 35%%", worstLarge.area*100)
	}
}

// TestDisplayWidthLadderKeepsTheTinyThumbnailExact: the 14 DIP slot at 2x is
// the thumbnail store's 28 px square. If the ladder moved it up to 32 the
// store would decode and persist 30% more pixels for an icon that is drawn at
// 28; keeping 28 as its own bucket is the tiny-thumbnail win.
func TestDisplayWidthLadderKeepsTheTinyThumbnailExact(t *testing.T) {
	if got := DisplayWidthBucket(28); got != 28 {
		t.Fatalf("bucket(28)=%d, want the 28 px thumbnail bucket", got)
	}
	if got := DisplayWidthBucket(14); got != 16 {
		t.Fatalf("bucket(14)=%d, want 16 (the 1x floor)", got)
	}
	if got := DisplayWidthBucket(48); got != 48 {
		t.Fatalf("bucket(48)=%d, want the 24 DIP picker's 48", got)
	}
	if got := DisplayWidthBucket(80); got != 80 {
		t.Fatalf("bucket(80)=%d, want the 40 DIP search row's 80", got)
	}
	if !slices.Contains(DisplayWidthLadder(), 28) {
		t.Fatal("28 is not on the ladder; the thumbnail decode edge would move")
	}
	// The copy the accessor returns must not let a caller mutate the policy.
	ladder := DisplayWidthLadder()
	ladder[0] = 999
	if DisplayWidthLadder()[0] != 16 {
		t.Fatal("DisplayWidthLadder returned the policy's own slice")
	}
}

// TestDisplayWidthLadderCoversEveryDisplayDensity: the page column (696 DIP)
// is the tier the editor page and the image document both request, so the same
// picture shown on either page is one decode at every shipped scale.
func TestDisplayWidthLadderCoversEveryDisplayDensity(t *testing.T) {
	const pageColumn = 696
	for _, scale := range []float64{1, 1.25, 1.5, 2, 2.5, 3, 4} {
		width := DisplayWidthBucket(int(math.Ceil(pageColumn * scale)))
		if width < int(math.Ceil(pageColumn*scale)) {
			t.Fatalf("at %gx the page decodes %d, narrower than its drawn column", scale, width)
		}
		if next := DisplayWidthBucket(width); next != width {
			t.Fatalf("at %gx the page width %d is not canonical", scale, width)
		}
		t.Logf("page column %d DIP at %gx -> %d px", pageColumn, scale, width)
	}
}
