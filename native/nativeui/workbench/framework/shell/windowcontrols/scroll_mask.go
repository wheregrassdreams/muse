package windowcontrols

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// ScrollMaskOptions fades an element's own content, rather than painting a
// tint over it. Top is the content-space y where the fade is strongest, Reach
// how far it takes to become opaque, and Cover how much to fade at most.
type ScrollMaskOptions struct {
	Top   float32
	Reach float32
	Cover float32
}

var scrollMaskShader = shader.MustCompile(`package main

var Top float
var Reach float
var Cover float

func LayerEffect(pos vec2) vec4 {
	c := layerAt(pos)
	t := clamp((pos.y-Top)/max(Reach, 1.0), 0.0, 1.0)
	k := smoothstep(0.0, 1.0, t) * Cover
	return vec4(c.rgb, c.a*k)
}
`)

// ScrollMask returns a layer effect that fades the content's alpha, so a
// transparent window material shows through instead of a solid band.
func ScrollMask(o ScrollMaskOptions) shader.Effect {
	return scrollMaskShader.Effect(shader.Options{Uniforms: map[string]any{
		"Top":   o.Top,
		"Reach": o.Reach,
		"Cover": o.Cover,
	}})
}

// Keep ui imported for callers that build the element next to the effect.
var _ = ui.Transparent
