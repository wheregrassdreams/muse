package edgefade

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// FadeReach is how far the Blur treatment reaches below the header, in DIPs.
// Craft's shallow edge is the ruler: its band is gone about 52 DIP below the
// page's top, and 44 + 8 puts ours there.
const FadeReach float32 = 8

// FadeRamp is how far the page scrolls before the blurred edge has fully
// arrived, in DIPs: the first DIP of scroll must not pop a band onto the
// header's edge. It follows the band's depth, not its old 48 DIPs.
const FadeRamp float32 = 32

// FadeCache holds reusable shader values for one window's blurred edge.
// Callers retain only this opaque cache; the treatment owns its contents.
type FadeCache struct {
	blurValues *shader.Values
	veilValues *shader.Values
}

const (
	blurVeil  = 0.2
	blurSolid = 0.5
	blurDecay = 4
)

const (
	blurVeilHold = 0.0
	blurVeilGone = 0.85
)

// blurLayers is the eye-tuned cascade: a wide blur low in the band, a tighter
// one over it, and a single DIP at the header's foot. The widest radius is
// Craft's: its edge footprint is 16 DIP across, which is this cascade's 6.4
// DIP of standard deviation.
var blurLayers = []struct{ blur, hold, end float32 }{
	{6, 0.10, 0.50},
	{2, 0.35, 0.78},
	{1, 0.65, 1},
}

// blurShader keeps the backdrop's colour and blurs it, so the page under the
// header loses its focus and not its pixels.
//
// Guard is how far inside the strip's own rect the backdrop sample is kept,
// in DIPs: the strip may only sample within its own rect, and the backdrop's
// blur kernel reaches 3σ, so a 2σ inset keeps the page card's stroke and the
// material outside it out of the average. The top and the sides are clamped;
// the bottom is not, so the band's foot keeps reading the sharp content below
// it and no seam appears there. The clamp keeps at most a quarter of the
// rect, so a degenerate strip cannot collapse its own sample.
var blurShader = shader.MustCompile(`package main

var Band float
var Solid float
var Hold float
var End float
var Cover float
var Decay float
var Guard float

func Fragment(dst vec4, pos vec2) vec4 {
	t := clamp((pos.y-Solid)/max(Band-Solid, 1.0), 0.0, 1.0)
	x := clamp((t-Hold)/max(End-Hold, 0.001), 0.0, 1.0)
	k := (exp(-Decay*x) - exp(-Decay)) / (1.0 - exp(-Decay)) * Cover
	r := rectSize()
	g := min(Guard, min(r.x, r.y)/4.0)
	q := vec2(clamp(pos.x, g, max(r.x-g, g)), max(pos.y, g))
	c := backdropSample(q)
	return vec4(c.rgb*k, c.a*k)
}
`)

// blurVeilShader is the light the strip adds over the blur: enough to take
// the edge off the copy, little enough that a callout keeps its colour.
var blurVeilShader = shader.MustCompile(`package main

var Band float
var Solid float
var Tint vec3
var Hold float
var From float
var Gone float
var Cover float

func Fragment(dst vec4, pos vec2) vec4 {
	t := clamp((pos.y-Solid)/max(Band-Solid, 1.0), 0.0, 1.0)
	a := Hold * (1.0 - smoothstep(From, Gone, t)) * Cover
	return vec4(Tint*a, a)
}
`)

var (
	blurBandU  = blurShader.Uniform("Band")
	blurSolidU = blurShader.Uniform("Solid")
	blurHoldU  = blurShader.Uniform("Hold")
	blurEndU   = blurShader.Uniform("End")
	blurCoverU = blurShader.Uniform("Cover")
	blurDecayU = blurShader.Uniform("Decay")
	blurGuardU = blurShader.Uniform("Guard")
	veilBandU  = blurVeilShader.Uniform("Band")
	veilSolidU = blurVeilShader.Uniform("Solid")
	veilTintU  = blurVeilShader.Uniform("Tint")
	veilHoldU  = blurVeilShader.Uniform("Hold")
	veilFromU  = blurVeilShader.Uniform("From")
	veilGoneU  = blurVeilShader.Uniform("Gone")
	veilCoverU = blurVeilShader.Uniform("Cover")
)

// blurEdge paints the Blur treatment over the top of el. It is a strip, not a
// layer: el keeps its own pixels, and the strip reads them as its backdrop.
// Painting on el itself is what lets a scroll container own its bar and its
// drawing; a wrapper would have to restate the container's layout.
func blurEdge(el ui.Element, e ScrollEdge) ui.Element {
	if !e.Edges.Top {
		return el
	}
	reach := e.Reach
	if reach <= 0 {
		reach = FadeReach
	}
	keep := e.KeepOut
	if keep <= 0 {
		keep = BarKeepOut
	}
	band := e.Header + reach
	return el.DrawOver(func(p *ui.Painter, bounds ui.Rect) {
		r := ui.Rect{X: bounds.X, Y: bounds.Y, W: max(bounds.W-keep, 0), H: band}
		paintBlur(p, e.Cache, r, e.Header, e.ScrollY)
	})
}

func paintBlur(p *ui.Painter, cache *FadeCache, r ui.Rect, header, scrollY float32) {
	cover := Cover(scrollY, FadeRamp)
	if cover <= 0 {
		return
	}
	band := r.H
	tint := p.Theme().Background
	if p.Preferences().ReduceTransparency {
		// Nothing behind the page to blur: the band is the header's own colour,
		// as opaque as the setting asks.
		p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: veilStops(tint, cover, 1, header, band)}, 0)
		return
	}
	if cache == nil {
		cache = &FadeCache{}
	}
	if cache.blurValues == nil {
		cache.blurValues, cache.veilValues = blurShader.NewValues(), blurVeilShader.NewValues()
	}
	for _, layer := range blurLayers {
		cache.blurValues.
			Float(blurBandU, band).
			Float(blurSolidU, header*blurSolid).
			Float(blurHoldU, layer.hold).
			Float(blurEndU, layer.end).
			Float(blurCoverU, cover).
			Float(blurDecayU, blurDecay).
			// The kernel reaches 3σ: keep the sample 2σ inside the strip's
			// own rect so the page card's stroke, just outside it, stays out
			// of the average.
			Float(blurGuardU, layer.blur*2)
		blurShader.Draw(p, r, shader.Options{Values: cache.blurValues, BackdropBlur: layer.blur})
	}
	if blurVeil <= 0 {
		return
	}
	cache.veilValues.
		Float(veilBandU, band).
		Float(veilSolidU, header*blurSolid).
		Vec3(veilTintU, float32(tint.R)/255, float32(tint.G)/255, float32(tint.B)/255).
		Float(veilHoldU, blurVeil).
		Float(veilFromU, blurVeilHold).
		Float(veilGoneU, blurVeilGone).
		Float(veilCoverU, cover)
	blurVeilShader.Draw(p, r, shader.Options{Values: cache.veilValues})
}

func veilStops(tint s.Color, cover, strength, solid, band float32) []ui.GradientStop {
	const n = 12
	stops := make([]ui.GradientStop, 0, n+1)
	for i := 0; i <= n; i++ {
		t := float32(i) / n
		e := 1 - t*t*(3-2*t)
		stops = append(stops, ui.GradientStop{
			Color: tint.Alpha(e * strength * cover),
			At:    min((solid+(band-solid)*t)/band, 1),
		})
	}
	return stops
}
