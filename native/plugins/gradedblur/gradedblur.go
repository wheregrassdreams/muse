// Package gradedblur blurs an element's own pixels by a sigma that follows a
// linear-gradient mask, with one shader pass over the element's layer.
//
// It is the plugin-side replacement for the mygo fork's Element.GradedBlur: the
// toolkit keeps the public ui/shader API, and this package composes an effect
// from it, so the fork need not carry the blur.
//
// The kernel is a 9×9 approximation of the Gaussian in one pass, which is
// cheap on the GPU but does not prefilter text at large sigmas, and ui.Effect
// lays out the whole element where the core path limits itself to the band:
// see README.md for the measured fidelity and cost before using it on a
// full-window surface.
package gradedblur

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// Stop is one alpha of the mask's gradient, at its place along the line: 0 at
// the start of the gradient's line and 1 at its end, as ui.LinearGradient's
// stops place colors.
type Stop struct {
	// Alpha is the mask's alpha at At, from 0 to 1.
	Alpha float32
	// At is where along the gradient's line the stop lies, from 0 to 1.
	At float32
}

// Tint blurs an element, with its children, by Sigma DIPs where its mask is
// opaque, less where it is translucent and not at all where it is transparent:
// the element's own pixels, as they render into its layer, blurred with a sigma
// that follows the mask. A bar over a scrolling list blurs the rows as they
// slide under it without painting a surface over them, so a translucent window
// keeps blending with what is behind it.
//
//	body.Effect(gradedblur.Tint{Angle: 180, Sigma: 10, Stops: []gradedblur.Stop{
//		{Alpha: 1, At: 0}, {Alpha: 0, At: 0.2},
//	}})
//
// The mask's line runs across the element's box as ui.LinearGradient's does,
// Angle degrees clockwise from upwards, and Stops give its alpha along that
// line. The blur reads the element's layer through ui/shader's effect, moving
// pixels at most three sigma away: the plugin is one fragment shader pass, not
// a stack of canvases, so the element's alpha (and a translucent window's)
// stays its own.
type Tint struct {
	// Angle is the direction of the mask's line, in degrees clockwise from
	// upwards: 180 goes from top to bottom, 90 from left to right.
	Angle float32
	// Stops are the mask's alphas along the line, in order. None reads as
	// opaque everywhere; the first shows before the first stop and the last
	// after the last.
	Stops []Stop
	// Sigma is the standard deviation of the blur where the mask is opaque,
	// in DIPs.
	Sigma float32
}

// Apply sets the element's effect to t, the succinct form of Element.Effect:
//
//	gradedblur.Apply(body, gradedblur.Tint{...})
func Apply(el ui.Element, t Tint) ui.Element { return el.Effect(t) }

// EffectMargin returns how far beyond the element's box the blur reads, its
// kernel's reach: three sigma.
func (t Tint) EffectMargin() ui.Point {
	reach := max(3*t.Sigma, 0)
	return ui.Point{X: reach, Y: reach}
}

// PaintEffect draws the element's layer blurred by t, alpha and all.
func (t Tint) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	at, alpha := stopUniforms(t.Stops)
	blur.Effect(shader.Options{
		MaxSampleOffset: t.EffectMargin(),
		Uniforms: map[string]any{
			"Sigma":     max(t.Sigma, 0),
			"Angle":     t.Angle,
			"Stops":     at,
			"Alphas":    alpha,
			"StopCount": len(at),
		},
	}).PaintEffect(p, box, content, inset)
}

// stopUniforms packs a mask's stops into the shader's fixed arrays: their
// places along the line and their alphas. A mask with no stops is opaque
// everywhere.
func stopUniforms(stops []Stop) (at, alpha []float32) {
	n := min(len(stops), maxStops)
	at, alpha = make([]float32, n), make([]float32, n)
	for i, s := range stops[:n] {
		at[i], alpha[i] = s.At, clamp01(s.Alpha)
	}
	return at, alpha
}

func clamp01(v float32) float32 {
	return min(max(v, 0), 1)
}

// maxStops is how many stops the shader's uniform arrays hold.
const maxStops = 8

// blur is the effect's shader: a Gaussian of the element's layer whose sigma
// the mask's alpha sets at each pixel. The taps sit at multiples of three
// quarters of a sigma, out to three sigma, so the kernel is fixed in units of
// sigma: the weights never depend on the pixel, and a zero sigma collapses the
// kernel onto the pixel itself.
var blur = shader.MustCompile(`package main

var Sigma float
var Angle float
var StopCount int
var Stops [8]float
var Alphas [8]float

// maskAlpha returns the mask's alpha at p, in DIPs from the element's box
// corner, along the gradient's line across the box: the line ui.LinearGradient
// draws, from the middle of the edge the angle comes from to the opposite.
func maskAlpha(p vec2) float {
	a := Angle * 3.14159265 / 180.0
	d := vec2(sin(a), -cos(a))
	s := rectSize()
	half := (abs(s.x*d.x) + abs(s.y*d.y)) / 2.0
	from := s/2.0 - d*half
	u := clamp(dot(p-from, d)/max(2.0*half, 0.001), 0.0, 1.0)
	if StopCount <= 0 {
		return 1.0
	}
	alpha := Alphas[0]
	for i := 1; i < StopCount; i++ {
		if u >= Stops[i] {
			alpha = Alphas[i]
		} else if u > Stops[i-1] {
			alpha = mix(Alphas[i-1], Alphas[i], (u-Stops[i-1])/max(Stops[i]-Stops[i-1], 0.0001))
		}
	}
	return alpha
}

// tap is how far apart the kernel's taps lie, in sigmas: four of them reach
// three sigma, where a Gaussian has all but 0.3% of its weight.
const tap = 0.75

func LayerEffect(pos vec2) vec4 {
	s := Sigma * maskAlpha(pos)
	if s < 0.35 {
		// Sharper than a pixel: the layer as it is. The mask is transparent
		// here, so nothing shows the seam where the blur starts.
		return layerAt(pos)
	}
	w := [9]float{}
	total := 0.0
	for i := range 9 {
		k := float(i-4) * tap
		w[i] = exp(-k*k/2.0)
		total += w[i]
	}
	c := vec4(0.0)
	for i := range 9 {
		for j := range 9 {
			o := vec2(float(i-4), float(j-4)) * (tap * s)
			c += layerSample(pos + o) * (w[i] * w[j])
		}
	}
	// Premultiplied in and out: dividing every channel by the weights sums
	// keeps a translucent element's own alpha rather than an opaque grey.
	return c / (total * total)
}
`)
