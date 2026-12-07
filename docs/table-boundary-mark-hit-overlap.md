# Table boundary marks: hit-area overlap on short edges

## Problem

The boundary insert marks (dots, and the corner's two-circle pill) each own a
24×24 hit box centred on their crossing. Three overlaps follow when an edge
is short:

1. **A pair's two marks.** The boxes sit one span (column width / row height)
   apart, so a span under `2 × buttonSize` (48 DIP) makes them overlap. Rows
   have no minimum-span guard at all — a short row's pair overlaps today.
2. **A mark vs. its strip.** The strip's hit band reaches ±15 from the edge
   centre, a mark's box ±12 from a boundary: spans under 54 DIP let a press
   meant for the strip land on an insert instead.
3. **The corner pill vs. its neighbour.** A narrow first column puts the
   pill's right half and column 1's leading mark one column-width apart —
   under 24 they overlap.

## Options

**A. Merge short edges into one pill (recommended).** Generalize the corner
pill: when a span is under `2 × buttonSize`, the pair collapses into one
pill anchored on the leading crossing, stretching along the edge toward the
second crossing; each half takes its own boundary's insert. The corner is
the span-zero special case, so both share one `boundaryPill` implementation.
Rows get the same threshold guard. The pill lifts ~12–16 DIP off the edge so
the strip's hit band stays clear and short edges keep their drag handle.
Structurally removes overlaps 1 and 2.

**B. Shrink hit boxes dynamically.** `min(24, span/2)` per mark. Smallest
change, but short-edge targets become hard to hit, and overlap 2 remains.

**C. Arbitrate overlaps.** Only the topmost built mark responds. Smallest
change, but aiming at one mark and hitting its neighbour stays possible.

## Status

Proposed (2026-12-07). Not implemented. Recommendation: A, with the row
minimum-span guard folded in.
