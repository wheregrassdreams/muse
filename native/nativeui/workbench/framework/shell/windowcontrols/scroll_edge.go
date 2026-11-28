package windowcontrols

import "github.com/egoist/mygo/ui"

// ScrollEdgeOptions configures a scroll edge. Most surfaces want the simple
// fade; surfaces that layer controls over the edge (the floating card header)
// ask for the multi-layer blur from header_fade.go.
type ScrollEdgeOptions struct {
	Enabled    bool
	Blur       bool
	Height     float32
	ScrollY    float32
	Tint       ui.Color
	Background ui.Color
}

// RenderScrollEdge paints the requested edge. The simple edge is a single
// low-alpha gradient; the blurred edge reuses the existing multi-layer header
// fade shader (8/3/1 DIP blur + veil) so content stays readable underneath.
func RenderScrollEdge(c *ui.Context, cache *FadeCache, opts ScrollEdgeOptions) {
	if !opts.Enabled {
		return
	}
	if opts.Blur {
		RenderHeaderFade(c, cache, true, opts.Height, opts.ScrollY, opts.Tint)
		return
	}
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(46).IgnoreInput(true).
		LinearGradient(ui.LinearGradient{Angle: 180, From: opts.Background.Alpha(0.6), To: opts.Background.Alpha(0)})
}
