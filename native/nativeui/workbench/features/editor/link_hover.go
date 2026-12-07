package editor

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// The link lift is short enough to read as a response, not an animation. The
// frame step is the editor's own clock while it moves.
const (
	linkHoverDuration = 150 * time.Millisecond
	linkHoverFrame    = 16 * time.Millisecond
	// externalMarkInkAlpha keeps the external mark subordinate to the label
	// while the 2.0 stroke still carries at 0.75 em.
	externalMarkInkAlpha = 0.85
)

// advanceLinkGlow steps every tracked link toward its target: the link under
// the pointer or the one holding the caret is lifted, everything else falls
// back. It reports whether a style changed and whether another frame is
// needed. The clock is the frame's, so a test that advances time sees the
// same transition the desktop does.
func (e *Editor) advanceLinkGlow(now time.Time) (changed, animating bool) {
	if e.linkGlow == nil {
		e.linkGlow = make(map[Range]float32, 2)
		e.linkGlowClock = now
		return false, false
	}
	dt := now.Sub(e.linkGlowClock)
	if dt < 0 {
		dt = 0
	}
	e.linkGlowClock = now
	step := float32(dt) / float32(linkHoverDuration)
	step = max(0, min(step, 1))

	targets := e.linkTargets()
	isTarget := func(r Range) bool {
		for _, t := range targets {
			if t == r {
				return true
			}
		}
		return false
	}
	for r, value := range e.linkGlow {
		want := float32(0)
		if isTarget(r) {
			want = 1
		}
		next := value
		switch {
		case value < want:
			next = min(want, value+step)
		case value > want:
			next = max(want, value-step)
		}
		if next != value {
			e.linkGlow[r] = next
			changed = true
		}
		if next == 0 && want == 0 {
			delete(e.linkGlow, r)
			continue
		}
		if next != want {
			animating = true
		}
	}
	for _, r := range targets {
		if _, ok := e.linkGlow[r]; ok {
			continue
		}
		e.linkGlow[r] = 0
		animating = true
	}
	return changed, animating
}

// linkGlowAnimating reports whether any tracked link is between its rest and
// target ink.
func (e *Editor) linkGlowAnimating() bool {
	for _, value := range e.linkGlow {
		if value != 0 && value != 1 {
			return true
		}
	}
	return false
}

// linkTargets returns the links that should be lit: the pointer's link and,
// when the caret is a point, the link around it. A selection has no single
// link to light.
func (e *Editor) linkTargets() []Range {
	var targets []Range
	if e.hoverLink.End > e.hoverLink.Start {
		targets = append(targets, e.hoverLink)
	}
	if r, ok := e.caretLinkRange(); ok {
		duplicate := false
		for _, t := range targets {
			if t == r {
				duplicate = true
				break
			}
		}
		if !duplicate {
			targets = append(targets, r)
		}
	}
	return targets
}

// caretLinkRange reports the link the caret is inside. Ends count: the caret
// at the boundary is where the source of the link is edited.
func (e *Editor) caretLinkRange() (Range, bool) {
	if e == nil || e.Session == nil {
		return Range{}, false
	}
	selection := e.Session.Selection()
	if selection.Anchor != selection.Head {
		return Range{}, false
	}
	return e.linkRangeAt(selection.Head)
}

// linkGlowAt is how lifted r is this frame, 0..1.
func (e *Editor) linkGlowAt(r Range) float32 {
	if e == nil {
		return 0
	}
	return e.linkGlow[r]
}

// linkInkAt is the resting ink lifted toward the hover ink by the link's
// current glow. Painting and text use the same mix.
func (e *Editor) linkInkAt(r Range) ui.Color {
	return e.lk.link.Mix(e.lk.linkHover, e.linkGlowAt(r))
}

// linkGlowKey fingerprints the glows that touch l. A leaf with no link in
// transition keeps its key, so only the text that changes is shaped again.
func (e *Editor) linkGlowKey(l *leaf) uint64 {
	if l == nil || len(e.linkGlow) == 0 {
		return 0
	}
	var key uint64
	for r, value := range e.linkGlow {
		if r.End <= l.lineStart || r.Start >= l.end {
			continue
		}
		h := uint64(uint32(r.Start))<<32 | uint64(uint32(r.End))
		h ^= uint64(math.Float32bits(value)) * 0x9e3779b97f4a7c15
		key ^= h
	}
	return key
}
