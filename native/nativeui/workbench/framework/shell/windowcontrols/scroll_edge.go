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
	// Bleed extends the edge beyond its parent on both sides, for surfaces
	// whose content is inset (the sidebar's note list).
	Bleed float32
	// Scrollable suppresses the edge unless the content can actually scroll.
	Scrollable bool
	// Veil adds the tint veil over the blur. Off for transparent headers.
	Veil bool
	// Mask fades the backdrop's alpha instead of drawing a tint or blur.
	Mask bool
}

// RenderScrollEdge paints the requested edge. The simple edge is a single
// low-alpha gradient; the blurred edge reuses the existing multi-layer header
// fade shader (8/3/1 DIP blur + veil) so content stays readable underneath.
func RenderScrollEdge(c *ui.Context, cache *FadeCache, opts ScrollEdgeOptions) {
	if !opts.Enabled || !opts.Scrollable {
		return
	}
	paint := func() {
		if opts.Mask {
			RenderHeaderMask(c, cache, opts.Height, opts.ScrollY)
			return
		}
		if opts.Blur {
			renderHeaderFade(c, cache, true, opts.Height, opts.ScrollY, opts.Tint, opts.Veil)
			return
		}
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(46).IgnoreInput(true).
			LinearGradient(ui.LinearGradient{Angle: 180, From: opts.Background.Alpha(0.6), To: opts.Background.Alpha(0)})
	}
	if opts.Bleed > 0 {
		height := float32(46)
		if opts.Blur || opts.Mask {
			height = opts.Height + FadeReach
		}
		host := ui.Box(c).Absolute().Top(0).Left(-opts.Bleed).Right(-opts.Bleed).
			Height(height).PassThrough()
		host.Children(paint)
		return
	}
	paint()
}
