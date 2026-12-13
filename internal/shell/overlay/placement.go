package overlay

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/contract"
)

// AnchorRect resolves an overlay anchor to its window rectangle. It reports
// false once the element has left its window, which is the AnchorLost dismiss
// reason. A nil anchor has no rectangle.
func AnchorRect(el *ui.Element) (ui.Rect, bool) {
	if el == nil || !el.Valid() {
		return ui.Rect{}, false
	}
	return el.Bounds(), true
}

// Place returns the rectangle an overlay of the given size occupies.
//
// anchor is the resolved anchor rectangle (see AnchorRect); p.Anchor is
// deliberately not read here so placement stays a pure function of geometry.
// window is the rectangle the host allows overlays to use. Pass the content
// rect when the chrome occupies a band, so a centered dialog centers in the
// content area rather than in the full window. avoid lists areas the panel
// must not cover (system hit areas, the title band), and size is the panel's
// desired size.
//
// The host never paints outside window: margins are clamped to non-negative,
// oversized panels are pinned to the window origin and every result is
// clamped to the window. Panels that fit clear the avoid rectangles when the
// window has room; when no position can clear them, the clamped position is
// returned instead.
func Place(p contract.Placement, anchor ui.Rect, window ui.Rect, size ui.Size, avoid []ui.Rect) ui.Rect {
	size = normalizeSize(size)
	margin := normalizeMargin(p.Margin)
	window = normalizeWindow(window)
	content := inset(window, margin)

	var r ui.Rect
	switch p.Kind {
	case contract.PlacementAnchored:
		r = placeAnchored(p, anchor, window, content, size, margin)
	case contract.PlacementAtPoint:
		r = ui.Rect{
			X: anchor.X + p.Offset.X,
			Y: anchor.Y + p.Offset.Y,
			W: size.Width,
			H: size.Height,
		}
		r = clampRect(r, content)
	case contract.PlacementWindowEdge:
		r = placeEdge(p.Side, content, size)
		r.X += p.Offset.X
		r.Y += p.Offset.Y
		r = clampRect(r, content)
	default:
		// Centered is the default for dialogs and for a zero or unknown
		// placement kind.
		r = ui.Rect{
			X: window.X + (window.W-size.Width)/2 + p.Offset.X,
			Y: window.Y + (window.H-size.Height)/2 + p.Offset.Y,
			W: size.Width,
			H: size.Height,
		}
		r = clampRect(r, content)
	}

	r = dodge(r, content, avoid)
	r = clampRect(r, content)
	// A panel larger than the content area cannot honour the margin. Keep it
	// inside the window itself rather than letting it hang off an edge.
	return clampRect(r, window)
}

// PlaceShift is Place for an anchored panel that keeps the side it asked for:
// where that side has no room it slides along the axis to stay whole instead
// of flipping to the other side. A picker next to a row near the window's
// bottom is the case: flipping it above would leave its list far from the row,
// while shifting up keeps the two together. Every other placement kind is
// Place's.
func PlaceShift(p contract.Placement, anchor ui.Rect, window ui.Rect, size ui.Size, avoid []ui.Rect) ui.Rect {
	if p.Kind != contract.PlacementAnchored {
		return Place(p, anchor, window, size, avoid)
	}
	size = normalizeSize(size)
	margin := normalizeMargin(p.Margin)
	window = normalizeWindow(window)
	content := inset(window, margin)

	side := p.Side
	if !validSide(side) {
		side = contract.SideBelow
	}
	align := p.Align
	if !validAlign(align) {
		align = contract.AlignStart
	}
	r := anchoredRect(anchor, side, align, size, margin, p.Offset)
	r = clampRect(r, content)
	r = dodge(r, content, avoid)
	r = clampRect(r, content)
	return clampRect(r, window)
}

// placeAnchored prefers the requested side, flips to the opposite side when
// the preferred one has no room, aligns on the cross axis and then shifts and
// clamps into the content rect.
func placeAnchored(p contract.Placement, anchor, window, content ui.Rect, size ui.Size, margin float32) ui.Rect {
	side := p.Side
	if !validSide(side) {
		side = contract.SideBelow
	}
	align := p.Align
	if !validAlign(align) {
		align = contract.AlignStart
	}

	r := anchoredRect(anchor, side, align, size, margin, p.Offset)
	if fits(r, content) {
		return r
	}

	// Flip only when the preferred side lacks room along the main axis. A
	// panel that is merely too wide is shifted into the window instead of
	// jumping to the other side of its anchor.
	flipped := opposite(side)
	alt := anchoredRect(anchor, flipped, align, size, margin, p.Offset)
	if !mainFits(side, anchor, window, size, margin, p.Offset) &&
		(mainFits(flipped, anchor, window, size, margin, p.Offset) ||
			roomFor(flipped, anchor, window, margin) > roomFor(side, anchor, window, margin)) {
		r = alt
	}
	return clampRect(r, content)
}

// mainFits reports whether the panel has room on the chosen side along the
// axis it grows on, offset included.
func mainFits(side contract.Side, anchor, window ui.Rect, size ui.Size, margin float32, off ui.Point) bool {
	switch side {
	case contract.SideAbove:
		return roomFor(side, anchor, window, margin)+off.Y >= size.Height
	case contract.SideBelow:
		return roomFor(side, anchor, window, margin)-off.Y >= size.Height
	case contract.SideLeft:
		return roomFor(side, anchor, window, margin)+off.X >= size.Width
	default: // SideRight
		return roomFor(side, anchor, window, margin)-off.X >= size.Width
	}
}

// anchoredRect places size on side of anchor and aligns it on the cross axis.
func anchoredRect(anchor ui.Rect, side contract.Side, align contract.Align, size ui.Size, margin float32, off ui.Point) ui.Rect {
	var x, y float32
	switch side {
	case contract.SideAbove:
		y = anchor.Y - margin - size.Height
	case contract.SideRight:
		x = anchor.X + anchor.W + margin
	case contract.SideLeft:
		x = anchor.X - margin - size.Width
	default: // SideBelow
		y = anchor.Y + anchor.H + margin
	}

	if side == contract.SideBelow || side == contract.SideAbove {
		switch align {
		case contract.AlignCenter:
			x = anchor.X + (anchor.W-size.Width)/2
		case contract.AlignEnd:
			x = anchor.X + anchor.W - size.Width
		default:
			x = anchor.X
		}
	} else {
		switch align {
		case contract.AlignCenter:
			y = anchor.Y + (anchor.H-size.Height)/2
		case contract.AlignEnd:
			y = anchor.Y + anchor.H - size.Height
		default:
			y = anchor.Y
		}
	}

	return ui.Rect{X: x + off.X, Y: y + off.Y, W: size.Width, H: size.Height}
}

// placeEdge makes a sheet that spans the requested window edge. The sheet
// takes the full extent along the edge and the requested size across it.
func placeEdge(side contract.Side, content ui.Rect, size ui.Size) ui.Rect {
	switch side {
	case contract.SideLeft:
		w := min(size.Width, content.W)
		return ui.Rect{X: content.X, Y: content.Y, W: w, H: content.H}
	case contract.SideAbove:
		h := min(size.Height, content.H)
		return ui.Rect{X: content.X, Y: content.Y, W: content.W, H: h}
	case contract.SideBelow:
		h := min(size.Height, content.H)
		return ui.Rect{X: content.X, Y: content.Y + content.H - h, W: content.W, H: h}
	default: // SideRight, and an unknown side, take the right edge.
		w := min(size.Width, content.W)
		return ui.Rect{X: content.X + content.W - w, Y: content.Y, W: w, H: content.H}
	}
}

// dodge moves r off the avoid rectangles while keeping it inside content. It
// searches the positions that line up with an avoid edge or the content edge,
// since any free slot has such an edge as one of its boundaries, and keeps
// the one with the least remaining overlap, preferring the smallest move on a
// tie. When no candidate clears every rectangle it keeps the least covered
// one; the caller's clamp to the window is the final fallback.
func dodge(r ui.Rect, content ui.Rect, avoid []ui.Rect) ui.Rect {
	if len(avoid) == 0 {
		return r
	}

	best := r
	bestOverlap := overlapArea(r, avoid)
	if bestOverlap <= 0 {
		return r
	}
	bestMove := float32(0)

	xs := []float32{r.X, content.X, content.X + content.W - r.W}
	ys := []float32{r.Y, content.Y, content.Y + content.H - r.H}
	for _, a := range avoid {
		if a.Empty() {
			continue
		}
		xs = append(xs, a.X-r.W, a.X+a.W)
		ys = append(ys, a.Y-r.H, a.Y+a.H)
	}

	for _, x := range xs {
		for _, y := range ys {
			c := ui.Rect{X: x, Y: y, W: r.W, H: r.H}
			if !fits(c, content) {
				continue
			}
			overlap := overlapArea(c, avoid)
			move := abs(c.X-r.X) + abs(c.Y-r.Y)
			if overlap < bestOverlap || (overlap == bestOverlap && move < bestMove) {
				best, bestOverlap, bestMove = c, overlap, move
			}
		}
	}
	return best
}

func overlapArea(r ui.Rect, avoid []ui.Rect) float32 {
	var total float32
	for _, a := range avoid {
		if hit := r.Intersect(a); !hit.Empty() {
			total += hit.W * hit.H
		}
	}
	return total
}

// roomFor is the free distance between the anchor and the window edge on the
// given side, margin included. It decides a flip when neither side fully fits.
func roomFor(side contract.Side, anchor, window ui.Rect, margin float32) float32 {
	switch side {
	case contract.SideAbove:
		return anchor.Y - margin - window.Y
	case contract.SideRight:
		return window.X + window.W - (anchor.X + anchor.W + margin)
	case contract.SideLeft:
		return anchor.X - margin - window.X
	default: // SideBelow
		return window.Y + window.H - (anchor.Y + anchor.H + margin)
	}
}

func opposite(side contract.Side) contract.Side {
	switch side {
	case contract.SideAbove:
		return contract.SideBelow
	case contract.SideBelow:
		return contract.SideAbove
	case contract.SideLeft:
		return contract.SideRight
	default:
		return contract.SideLeft
	}
}

func validSide(side contract.Side) bool {
	return side >= contract.SideBelow && side <= contract.SideLeft
}

func validAlign(align contract.Align) bool {
	return align >= contract.AlignStart && align <= contract.AlignEnd
}

func normalizeSize(size ui.Size) ui.Size {
	if size.Width < 0 {
		size.Width = 0
	}
	if size.Height < 0 {
		size.Height = 0
	}
	return size
}

func normalizeMargin(margin float32) float32 {
	if !(margin > 0) {
		// Negative and NaN margins behave like no margin.
		return 0
	}
	return margin
}

func normalizeWindow(window ui.Rect) ui.Rect {
	if window.W < 0 {
		window.W = 0
	}
	if window.H < 0 {
		window.H = 0
	}
	return window
}

// inset shrinks window by margin, capping the margin at half the window so a
// tiny window still yields a non-negative content rect.
func inset(window ui.Rect, margin float32) ui.Rect {
	m := min(margin, window.W/2)
	m = min(m, window.H/2)
	return ui.Rect{X: window.X + m, Y: window.Y + m, W: window.W - 2*m, H: window.H - 2*m}
}

func clampRect(r, bounds ui.Rect) ui.Rect {
	r.X = clampf(r.X, bounds.X, bounds.X+bounds.W-r.W)
	r.Y = clampf(r.Y, bounds.Y, bounds.Y+bounds.H-r.H)
	return r
}

func clampf(v, lo, hi float32) float32 {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

const epsilon float32 = 0.01

func fits(r, bounds ui.Rect) bool {
	return r.X >= bounds.X-epsilon &&
		r.Y >= bounds.Y-epsilon &&
		r.X+r.W <= bounds.X+bounds.W+epsilon &&
		r.Y+r.H <= bounds.Y+bounds.H+epsilon
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
