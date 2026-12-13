package tabstriplegacy

// The reorder trigger sits on the seam between two places, not in a pill's
// middle: it fires a little past the seam going right and a little short of it
// coming back, so the hand travels as far to take a place as it does to give it
// back, and the dead band between the two is twice the bias. The number is
// eye-tuned against the browser strips this bar is compared with, not derived.
const (
	// reorderEdgeBias is how far inside a pill's near edge the hand takes its
	// place: the pill it enters from the left going right, or from the right
	// going back. Both directions therefore fire as soon as the pointer is
	// over the neighbour, and the dead band between them is the pill's body
	// less the two biases.
	reorderEdgeBias float32 = 0.12
)

// restPlaces is the x each pill rests at, one tabGap apart, ignoring the gap a
// drag opens. The pointer is judged against these and not against the pills
// the gap pushed aside: the gap moves when the index does, so judging on it
// would move the boundary the hand just crossed and stretch the way back to a
// whole pill. A boundary that stays put, plus the hysteresis above, is the
// small dead band the trigger is meant to have.
func restPlaces(widths []float32) []float32 {
	xs := make([]float32, len(widths))
	x := float32(0)
	for i, w := range widths {
		xs[i] = x
		x += w + tabGap
	}
	return xs
}

// dropIndex is where the dragged pill would land: which of the strip's other
// pills the pointer has entered. A pill is entered through a different edge
// each way — its left edge going right, its right edge coming back — and the
// trigger sits a bias inside that edge, so the place changes as soon as the
// pointer is over the neighbour rather than a whole pill later. forward says
// which way the hand is going; it cannot be read from the position alone,
// because the same spot means "entering this pill" or "about to leave it"
// depending on the way the pointer came.
func dropIndex(local float32, widths, rest []float32, dragged int, forward bool) int {
	index := 0
	for i, w := range widths {
		if i == dragged {
			continue
		}
		at := rest[i] + reorderEdgeBias*w
		if !forward {
			at = rest[i] + w - reorderEdgeBias*w
		}
		if local < at {
			break
		}
		index++
	}
	return index
}
