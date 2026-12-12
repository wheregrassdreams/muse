package render

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Package render paints detached snapshots of the editor's visible document.
// It knows presentation data and resource capabilities, but not the editor's
// source model, parser, selection owner, or mutable UI component.

// Frame is a short-lived, immutable projection of the visible viewport. The
// host supplies only visible blocks plus overscan; strings in the frame are
// display text, never slices of the document source.
type Frame struct {
	Revision uint64
	Viewport ui.Rect
	Style    Style
	Behind   []Overlay
	Blocks   []Block
	InFront  []Overlay
}

// Style contains resolved values needed to paint one frame. It deliberately
// has no theme or editor pointer so a frame cannot observe later mutations.
type Style struct {
	Dark                                                 bool
	Text, Muted, Accent, Panel, Border                   s.Color
	Selection, Caret, QuoteBar                           s.Color
	Heading, Marker, Link, LinkHover                     s.Color
	InlineCodeText, InlineCodeBackground, MarkBackground s.Color
	Font, Mono                                           string
	// HeadingFont is the face headings use when it is set; empty keeps Font,
	// which is what the scale used before the font lab offered a choice.
	HeadingFont string
	// BodyWeight and MonoWeight are the weights text and code are drawn at;
	// zero keeps each face's own regular weight, as before the font lab.
	BodyWeight, MonoWeight int
	FontSize, LineHeight   float32
}

// BlockKind identifies the presentation shape of a visible block.
type BlockKind uint8

const (
	TextBlock BlockKind = iota
	CodeBlock
	CalloutBlock
	ImageBlock
	MathBlock
	DiagramBlock
	EmbedBlock
)

// Block contains only visible presentation values. Frame and its referenced
// layout data are borrowed read-only for the synchronous Paint call; render
// never retains them after returning.
type Block struct {
	Kind       BlockKind
	Bounds     ui.Rect
	Clip       ui.Rect
	ClipRadius float32
	// Layout is an immutable layout of already-projected visible display text.
	// It contains no leaf/source reference and is scoped to this paint call.
	Layout           TextLayout
	TextX, TextY     float32
	Runs             []Run
	Children         []Block
	Resource         ResourceID
	Title            string
	Alt              string
	Alert            AlertKind
	Panel            bool
	Label            string
	HorizontalOffset float32
	// Fade marks an image block that is replacing pixels already on screen:
	// Opacity is the new picture's share of the pixel, from 0 (the old
	// picture alone) to 1 (the new one alone), and the host draws the old
	// picture underneath it. A block without Fade is drawn opaque and
	// Opacity is ignored, so the zero Block keeps its old meaning.
	Fade    bool
	Opacity float32
}

// CalloutLine is the immutable geometry and presentation metadata for one
// visible line inside a callout. The editor host supplies source-derived IDs,
// indentation and title-edit state; render composes those lines into cards.
type CalloutLine struct {
	ID                   int
	X, Y, Height, Right  float32
	FontSize             float32
	Title                string
	Alert                AlertKind
	HeaderSourceRevealed bool
}

// OverlayKind identifies a backend-neutral visual primitive whose geometry is
// already resolved by the host. Overlays contain no source or editor state.
type OverlayKind uint8

const (
	FillOverlay OverlayKind = iota
	StrokeOverlay
	TextOverlay
	PolylineOverlay
	LayoutOverlay
	// IconOverlay draws a parsed SVG as a mask in Color, fitted to Bounds.
	IconOverlay
)

// Overlay is a small immutable drawing instruction. Behind overlays are
// painted before Blocks; InFront overlays are painted after them.
type Overlay struct {
	Kind       OverlayKind
	Bounds     ui.Rect
	Clip       ui.Rect
	Color      s.Color
	Radius     float32
	Width      float32
	ClipRadius float32
	Text       ui.Span
	MaxW       float32
	Layout     TextLayout
	Icon       *ui.SVG
	X, Y       float32
	Points     [][2]float32
}

// TextLayout exposes only the read-only painter operation needed by this
// package. The host owns the layout and keeps it alive only through Paint.
type TextLayout interface {
	Draw(*ui.Painter, float32, float32, s.Color)
}

// Run is one styled display-text run from the editor's already-built display
// projection, not source text. The host must not pass source-backed strings.
type Run struct {
	Text  string
	Style ui.Span
	X, Y  float32
}

// AlertKind is the alert presentation, independent of parser block types.
type AlertKind uint8

const (
	AlertNote AlertKind = iota
	AlertTip
	AlertImportant
	AlertWarning
	AlertCaution
)

// ResourceID is an opaque host-owned key. It carries no path, source bytes,
// or decoded pixels into the frame.
type ResourceID uint64

// ImageResources resolves only image assets requested by visible blocks.
type ImageResources interface {
	Image(ResourceID) (*ui.Bitmap, bool)
}

// MathResources resolves only math rasters requested by visible blocks.
type MathResources interface {
	Math(ResourceID, bool, string) (MathVisual, bool)
	// DrawMath is an optional host-owned painter for a cached math visual.
	// Return true once it painted the requested visual.
	DrawMath(*ui.Painter, ui.Rect, ResourceID, bool, string) bool
}

// MathVisual is a cached UI-ready math visual. The resource owner controls
// its cache lifetime; render only reads the bitmap and paints its fallback
// glyphs at the supplied origin and scale without copying them.
type MathVisual interface {
	Bitmap() *ui.Bitmap
	// NaturalScale is the number of raster pixels per MyGo DIP.
	NaturalScale() float32
	DrawFallback(p *ui.Painter, x, y, naturalScale float32)
}

// DiagramResources resolves a cached, read-only painter for one visible
// diagram. Parser models and editor scroll/drag state stay with the host.
type DiagramResources interface {
	Diagram(ResourceID) (DiagramVisual, bool)
}

// DiagramVisual is the narrowly scoped painter capability implemented by the
// native Markdown diagram component.
type DiagramVisual interface {
	Width() float32
	Draw(*ui.Painter, ui.Rect, *ui.Theme)
}

// Resources groups narrow resource capabilities; implementations may provide
// any subset. It does not expose editor state or arbitrary callbacks.
type Resources struct {
	Images   ImageResources
	Math     MathResources
	Diagrams DiagramResources
}

// Paint draws a detached visible frame. It does not retain the frame, painter,
// resource values, or any editor-owned objects after returning.
func Paint(p *ui.Painter, frame Frame, resources Resources) {
	if p == nil {
		return
	}
	paint := func() {
		for _, overlay := range frame.Behind {
			PaintOverlay(p, overlay)
		}
		for _, block := range frame.Blocks {
			PaintBlock(p, frame.Style, block, resources)
		}
		for _, overlay := range frame.InFront {
			PaintOverlay(p, overlay)
		}
	}
	if frame.Viewport.W > 0 && frame.Viewport.H > 0 {
		p.Clip(frame.Viewport, 0, paint)
	} else {
		paint()
	}
}

// PaintOverlay synchronously paints one resolved visual primitive.
func PaintOverlay(p *ui.Painter, overlay Overlay) {
	if p == nil {
		return
	}
	draw := func() {
		switch overlay.Kind {
		case FillOverlay:
			p.Fill(overlay.Bounds, overlay.Color, overlay.Radius)
		case StrokeOverlay:
			p.Border(overlay.Bounds, overlay.Color, overlay.Width, overlay.Radius)
		case TextOverlay:
			p.RichText(overlay.Bounds.X, overlay.Bounds.Y, overlay.MaxW, overlay.Text)
		case PolylineOverlay:
			if len(overlay.Points) >= 2 {
				p.StrokePolyline(overlay.Points, overlay.Width, overlay.Color)
			}
		case LayoutOverlay:
			if overlay.Layout != nil {
				overlay.Layout.Draw(p, overlay.X, overlay.Y, overlay.Color)
			}
		case IconOverlay:
			if overlay.Icon != nil {
				p.Icon(overlay.Icon, overlay.Bounds, overlay.Color)
			}
		}
	}
	if overlay.Clip.W > 0 && overlay.Clip.H > 0 {
		p.Clip(overlay.Clip, overlay.ClipRadius, draw)
	} else {
		draw()
	}
}

// PaintBlock synchronously paints one detached visible block without creating
// a frame slice. It is useful when a host is already iterating its cached
// viewport blocks and must keep per-frame allocations bounded.
func PaintBlock(p *ui.Painter, style Style, block Block, resources Resources) {
	if p == nil {
		return
	}
	draw := func() { paintBlock(p, style, block, resources) }
	if block.Clip.W > 0 && block.Clip.H > 0 {
		p.Clip(block.Clip, block.ClipRadius, draw)
	} else {
		draw()
	}
}

func paintBlock(p *ui.Painter, style Style, block Block, resources Resources) {
	if block.Bounds.W <= 0 || block.Bounds.H <= 0 {
		return
	}
	if block.Panel {
		p.Fill(block.Bounds, style.Panel, 6)
	}
	switch block.Kind {
	case CalloutBlock:
		paintCallout(p, style, block)
	case ImageBlock:
		paintImage(p, style, block, resources.Images)
	case MathBlock:
		paintMath(p, style, block, resources.Math)
	case DiagramBlock:
		paintDiagram(p, style, block, resources.Diagrams)
	case EmbedBlock:
		p.Fill(block.Bounds, style.Panel, 7)
		p.Border(block.Bounds, style.Border.Alpha(.7), 1, 7)
		pad := style.FontSize * .55
		inner := ui.Rect{X: block.Bounds.X + pad, Y: block.Bounds.Y + pad, W: max(block.Bounds.W-2*pad, 1), H: max(block.Bounds.H-2*pad, 1)}
		p.Clip(inner, 4, func() {
			if block.Label != "" {
				p.RichText(inner.X, inner.Y, inner.W, ui.Span{Text: block.Label, Style: s.Of(s.FontSize(style.FontSize*.82), s.TextColor(style.Muted))})
				return
			}
			for _, child := range block.Children {
				child.Bounds.X += inner.X
				child.Bounds.Y += inner.Y
				child.TextX += inner.X
				child.TextY += inner.Y
				paintBlock(p, style, child, resources)
			}
		})
	default:
		if block.Layout != nil {
			block.Layout.Draw(p, block.TextX, block.TextY, style.Text)
		}
		for _, run := range block.Runs {
			sp := run.Style
			sp.Text = run.Text
			p.RichText(block.TextX+run.X, block.TextY+run.Y, max(block.Bounds.W-run.X, 1), sp)
		}
	}
}

func paintCallout(p *ui.Painter, style Style, block Block) {
	accent := calloutAccent(block.Alert, style.Accent)
	alpha := float32(.1)
	if style.Dark {
		alpha = .18
		switch block.Alert {
		case AlertWarning:
			accent = s.RGB(240, 185, 75)
		case AlertCaution:
			accent = s.RGB(255, 115, 120)
		case AlertTip:
			accent = s.RGB(80, 205, 155)
		case AlertImportant:
			accent = s.RGB(185, 145, 255)
		}
	}
	p.Fill(block.Bounds, accent.Alpha(alpha), 8)
	if block.Title == "" {
		return
	}
	size := max(style.FontSize, 12)
	paintCalloutIcon(p, block.Bounds.X+size*1.4, block.Bounds.Y+size*.5, size, accent, block.Alert == AlertWarning || block.Alert == AlertCaution)
	p.RichText(block.Bounds.X+size*2.8, block.Bounds.Y+size*.45, max(block.Bounds.W-size*4.2, 1), ui.Span{Text: block.Title, Style: s.Of(s.TextColor(accent), s.FontSize(size), s.FontWeight(600))})
}

func calloutAccent(alert AlertKind, accent s.Color) s.Color {
	switch alert {
	case AlertWarning:
		return s.RGB(202, 135, 12)
	case AlertCaution:
		return s.RGB(218, 65, 70)
	case AlertTip:
		return s.RGB(36, 155, 113)
	case AlertImportant:
		return s.RGB(139, 93, 211)
	default:
		return accent
	}
}

func paintCalloutIcon(p *ui.Painter, x, y, size float32, color s.Color, warning bool) {
	line := func(a, b, c, d float32) {
		p.StrokePolyline([][2]float32{{x + a*size, y + b*size}, {x + c*size, y + d*size}}, 1.6, color)
	}
	if warning {
		line(.5, .08, .94, .88)
		line(.94, .88, .06, .88)
		line(.06, .88, .5, .08)
		line(.5, .36, .5, .59)
		line(.5, .72, .5, .74)
		return
	}
	line(.18, .68, .66, .2)
	line(.66, .2, .82, .36)
	line(.82, .36, .34, .84)
	line(.34, .84, .12, .9)
	line(.12, .9, .18, .68)
	line(.58, .28, .74, .44)
}

// imageCornerRadius is the small radius that keeps pictures from ending in
// hard right angles against the page.
const imageCornerRadius float32 = 4

func paintImage(p *ui.Painter, style Style, block Block, images ImageResources) {
	if images != nil {
		if bitmap, ok := images.Image(block.Resource); ok && bitmap != nil {
			p.Clip(block.Bounds, imageCornerRadius, func() {
				if block.Fade {
					paintFadingImage(p, bitmap, block.Bounds, block.Opacity)
					return
				}
				p.Image(bitmap, block.Bounds, ui.Contain)
			})
			return
		}
	}
	p.Fill(block.Bounds, style.Panel, 6)
	label := block.Alt
	if label == "" {
		label = "Image unavailable"
	}
	p.Clip(block.Bounds, 6, func() {
		p.RichText(block.Bounds.X+style.FontSize*.8, block.Bounds.Y+style.FontSize*.8, max(block.Bounds.W-style.FontSize*1.6, 1), ui.Span{Text: label, Style: s.Of(s.TextColor(style.Muted), s.FontSize(style.FontSize*.8))})
	})
}

// paintFadingImage draws a bitmap as Image's Contain fit at opacity, over the
// pixels the host drew beneath it. A white tint multiplies the bitmap's own
// colors and its alpha, which is the painter's only per-draw alpha: the image
// itself is not an element here, so there is no Element.Opacity to use. The
// box is computed the way ui.Contain places it, because ImageRegion stretches
// into the rectangle it is given.
func paintFadingImage(p *ui.Painter, bitmap *ui.Bitmap, box ui.Rect, opacity float32) {
	bw, bh := bitmap.Size()
	if bw <= 0 || bh <= 0 || box.W <= 0 || box.H <= 0 {
		return
	}
	scale := min(box.W/float32(bw), box.H/float32(bh))
	if scale <= 0 {
		return
	}
	w, h := float32(bw)*scale, float32(bh)*scale
	dst := ui.Rect{X: box.X + (box.W-w)/2, Y: box.Y + (box.H-h)/2, W: w, H: h}
	p.ImageRegion(bitmap, ui.Rect{}, dst, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, opacity)})
}

func paintMath(p *ui.Painter, style Style, block Block, resources MathResources) {
	if resources == nil {
		return
	}
	if resources.DrawMath(p, block.Bounds, block.Resource, style.Dark, style.Font) {
		return
	}
	visual, ok := resources.Math(block.Resource, style.Dark, style.Font)
	if !ok || visual == nil || visual.Bitmap() == nil {
		return
	}
	bitmap := visual.Bitmap()
	bw, bh := bitmap.Size()
	if bw <= 0 || bh <= 0 || block.Bounds.W <= 0 || block.Bounds.H <= 0 {
		return
	}
	scale := min(block.Bounds.W/float32(bw), block.Bounds.H/float32(bh))
	if scale <= 0 {
		return
	}
	w, h := float32(bw)*scale, float32(bh)*scale
	x, y := block.Bounds.X+(block.Bounds.W-w)/2, block.Bounds.Y+(block.Bounds.H-h)/2
	natural := visual.NaturalScale()
	if natural <= 0 {
		return
	}
	extra := scale / natural
	p.Transform(ui.Scaling(extra, extra).Around(x, y), func() {
		p.Image(bitmap, ui.Rect{X: x, Y: y, W: float32(bw) * natural, H: float32(bh) * natural}, ui.Contain)
		visual.DrawFallback(p, x, y, natural)
	})
}

func paintDiagram(p *ui.Painter, style Style, block Block, resources DiagramResources) {
	if resources != nil {
		if visual, ok := resources.Diagram(block.Resource); ok && visual != nil {
			visual.Draw(p, block.Bounds, p.Theme())
			return
		}
	}
	p.Fill(block.Bounds, style.Panel, 6)
	p.Border(block.Bounds, style.Border.Alpha(.7), 1, 6)
	p.RichText(block.Bounds.X+8, block.Bounds.Y+8, max(block.Bounds.W-16, 1), ui.Span{Text: "Diagram unavailable", Style: s.Of(s.TextColor(style.Muted), s.FontSize(style.FontSize*.8))})
}
