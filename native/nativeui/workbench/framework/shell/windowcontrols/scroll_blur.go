package windowcontrols

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// ScrollBlurOptions softens the top of a scroll container the way Craft and
// Bear do: the content that scrolls under a fixed header blurs and dissolves
// into the page instead of being cut off by a painted band.
//
// It acts on the container's own pixels, never on what lies behind the
// window. A translucent window composited over a dark desktop therefore keeps
// its background exactly as it is: only the content fades, and where it fades
// away the page's real background shows through. No overlay is painted at all,
// so there is no bright rectangle to see.
type ScrollBlurOptions struct {
	// Header is how many DIPs the fixed header covers, where the content is
	// fully faded. Content above it is hidden by the header anyway.
	Header float32
	// Reach is how far below Header the content takes to become sharp and
	// opaque again.
	Reach float32
	// Blur is the most blur, in DIPs, at the top of the band.
	Blur float32
	// Cover is how much of the alpha the top of the band removes, 0 to 1.
	// At 1 the content under the header is gone entirely.
	Cover float32
	// Progress eases the effect in as the container starts to scroll, 0 for
	// none and 1 for full strength.
	Progress float32
}

var scrollBlurShader = shader.MustCompile(`package main

var Header float
var Reach float
var Blur float
var Cover float
var Progress float

// blurAt samples the content once blurred by r, with a small disc kernel: a
// center tap, four on the axes and four on the diagonals. The content is
// premultiplied, so averaging the taps blends color and alpha together.
func blurAt(pos vec2, r float) vec4 {
	q := r * 0.7
	c := layerSample(pos)
	c += layerSample(pos+vec2(r, 0)) * 0.55
	c += layerSample(pos+vec2(-r, 0)) * 0.55
	c += layerSample(pos+vec2(0, r)) * 0.55
	c += layerSample(pos+vec2(0, -r)) * 0.55
	c += layerSample(pos+vec2(q, q)) * 0.35
	c += layerSample(pos+vec2(-q, q)) * 0.35
	c += layerSample(pos+vec2(q, -q)) * 0.35
	c += layerSample(pos+vec2(-q, -q)) * 0.35
	return c * (1.0 / 4.6)
}

func LayerEffect(pos vec2) vec4 {
	c := layerAt(pos)
	if Progress <= 0.0 {
		return c
	}
	t := clamp((pos.y-Header)/max(Reach, 1.0), 0.0, 1.0)
	if t >= 1.0 {
		return c
	}
	edge := 1.0 - smoothstep(0.0, 1.0, t)
	fade := 1.0 - edge*Cover*Progress
	r := Blur * edge * Progress
	if r < 0.35 {
		return c * fade
	}
	return blurAt(pos, r) * fade
}
`)

// ScrollBlur returns the layer effect ScrollBlurOptions describes, for the
// scroll container's own element (not for an overlay).
func ScrollBlur(o ScrollBlurOptions) shader.Effect {
	margin := max(o.Blur, 0) + 2
	return scrollBlurShader.Effect(shader.Options{
		Uniforms: map[string]any{
			"Header":   o.Header,
			"Reach":    o.Reach,
			"Blur":     o.Blur,
			"Cover":    o.Cover,
			"Progress": o.Progress,
		},
		MaxSampleOffset: ui.Point{X: margin, Y: margin},
	})
}
