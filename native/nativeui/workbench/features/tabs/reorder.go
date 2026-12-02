package tabs

// The reorder trigger is edge-biased and hysteretic. Both numbers are
// eye-tuned against the browser strips this bar is compared with, not derived:
// a quarter of a pill is enough of a nudge to take its place, and the hand has
// to come back a further tenth before the pill takes it back, so a pointer
// resting on the boundary cannot flutter between two places.
const (
	// reorderEdgeBias is how far into a pill the pointer must reach for the
	// gap to move past it.
	reorderEdgeBias float32 = 0.25
	// reorderHysteresis is the dead band between the two directions, as a
	// fraction of a pill: the return boundary sits at edgeBias - hysteresis,
	// fifteen per cent in.
	reorderHysteresis float32 = 0.10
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

// dropIndex is where the dragged pill would land: the number of the strip's
// other pills the pointer has passed. held is the index the last frame picked,
// and tells the two directions apart: the pill at that boundary is the next
// one the pointer may pass at the edge bias, and the pill just behind it is
// what the return must cross, a hysteresis wider. Without it every boundary
// would answer to the same threshold, and a pointer parked on one would flip
// the gap every frame.
func dropIndex(local float32, widths, rest []float32, dragged, held int) int {
	index := 0
	for i, w := range widths {
		if i == dragged {
			continue
		}
		bias := reorderEdgeBias
		if index < held {
			bias -= reorderHysteresis
		}
		if local < rest[i]+bias*w {
			break
		}
		index++
	}
	return index
}
