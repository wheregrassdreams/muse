// Package linkpreview renders reusable hover previews for linked notes and
// images. Target resolution, preview timing, and navigation remain with the
// caller.
package linkpreview

import (
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"github.com/wheregrassdreams/tarn/internal/ui/popup"
	"github.com/wheregrassdreams/tarn/internal/ui/preview/peek"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/markdown/render"
)

type Kind uint8

const (
	Markdown Kind = iota + 1
	Image
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// state owns transient hover and dismissal behavior for one preview.
type state struct {
	Target string
	// Anchor is the document place the preview was opened on. The rect is
	// derived from it again every frame: a popover that kept the rect it
	// opened with would hang where the page used to be.
	Anchor         popup.Anchor
	Entered        time.Time
	LeaveAt        time.Time
	OverlayHovered bool
	imagePath      string
	imageAsset     *markdownui.ImageAsset
	imageBitmap    *ui.Bitmap
	// scroll and geometry belong to the markdown card the popover shows,
	// so its reading position and measured blocks survive between frames.
	scroll    ui.ScrollState
	indicator scrollbar.Indicator
	geometry  peek.Geometry
}

// Hover updates the active link and preserves its dwell timer while the same
// link remains under the pointer. A re-hover after the page scrolled carries
// the range the link is at now, never the rect it had when it was last seen.
func (s *state) Hover(target string, anchor popup.Anchor, now time.Time, leaveDelay time.Duration) {
	target = strings.TrimSpace(target)
	if target == "" {
		if s.Target != "" && s.LeaveAt.IsZero() {
			s.LeaveAt = now.Add(leaveDelay)
		}
		return
	}
	if s.Target != target {
		*s = state{Target: target, Entered: now}
	}
	s.Anchor = anchor
	s.LeaveAt = time.Time{}
}

// SetOverlayHovered starts or cancels the grace period as the pointer enters
// or leaves the rendered preview card.
func (s *state) SetOverlayHovered(hovered bool, now time.Time, leaveDelay time.Duration) {
	s.OverlayHovered = hovered
	if hovered {
		s.LeaveAt = time.Time{}
	} else if !s.LeaveAt.IsZero() || s.Target != "" {
		s.LeaveAt = now.Add(leaveDelay)
	}
}

// EnsureImage keeps the image resource associated with the active preview.
// The loader is invoked only when the path changes; replacing or clearing the
// path drops the previous asset and bitmap references.
func (s *state) EnsureImage(path string, load func(string) *markdownui.ImageAsset) {
	if s.imagePath == path {
		return
	}
	s.imagePath = path
	s.imageAsset = nil
	s.imageBitmap = nil
	if path != "" && load != nil {
		s.imageAsset = load(path)
	}
}

// StillImage shows one frame of the image resource, without scheduling an
// animation: the hover card is a photograph of the picture, not a player. A
// picture re-decoding at a new width keeps the hover card's last pixels
// stretched instead of showing its unavailable label for a frame.
func (s *state) StillImage() *ui.Bitmap {
	if s.imageAsset == nil {
		s.imageBitmap = nil
		return nil
	}
	bmp := s.imageAsset.BitmapStill()
	if bmp != nil {
		imagebitmap.RememberFallback(s.imagePath, bmp)
	} else {
		bmp = imagebitmap.Fallback(s.imagePath)
	}
	s.imageBitmap = bmp
	return s.imageBitmap
}

// ImagePath reports the source associated with the active preview.
func (s *state) ImagePath() string { return s.imagePath }

// ImageBitmap returns the currently available image preview bitmap.
func (s *state) ImageBitmap() *ui.Bitmap { return s.imageBitmap }

// HasImageAsset reports whether an image resource is attached to this state.
func (s *state) HasImageAsset() bool { return s.imageAsset != nil }

// Clear ends the transient hover session and releases its image resources.
func (s *state) Clear() { *s = state{} }

// The popover's own type rule. A preview reads slightly smaller than the page
// it previews, never larger, and its chrome follows from the body rather than
// from one factor multiplied into everything: the title stops at an H2's size,
// and the eyebrow keeps the card's quiet proportion of the body.
const (
	popoverWidth      = 420
	popoverHeight     = 460
	popoverBodyRatio  = 0.9
	popoverTitleRatio = 1.4
	popoverMetaRatio  = 0.72
	// popoverReadPadX and popoverReadPadY are the popover's reading padding:
	// the sides take more than the card's 18 DIP page margin because a 420
	// DIP column reads cramped against the edge, while the vertical rhythm
	// stays the shared one. They do not move the scrollbar: it follows the
	// card padding, not the reading padding.
	popoverReadPadX = 24
	popoverReadPadY = 18
	// corridorPad inflates the band between the trigger and the card, so a
	// pointer that wanders a few DIPs off the straight path still counts as
	// on its way to the preview.
	corridorPad = 6
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
type ViewModel struct {
	Kind   Kind
	Title  string
	Path   string
	Anchor ui.Rect
	// Viewport is the content pane the popover must stay inside: the window
	// less the sidebar and the panel, as the shell hands it to the overlay
	// pass. It is never the whole window, which would let the card cover the
	// sidebar and count the panel's room as its own.
	Viewport        ui.Rect
	Width, Height   float32
	OverlayHovered  bool
	Bitmap          *ui.Bitmap
	Document        *markdown.Doc
	MarkdownOptions markdownui.Options
	// Scroll and Geometry keep the shared card's viewport between frames;
	// the popover owns them so a note can be read in place. Indicator is the
	// scroll-only bar state the card draws from, never a hover bar.
	Scroll    *ui.ScrollState
	Indicator *scrollbar.Indicator
	Geometry  *peek.Geometry
}

type ActionKind uint8

const (
	HoverChanged ActionKind = iota + 1
	Dismiss
	// Expand asks the host to open the previewed note in its own pane.
	Expand
)

type Action struct {
	Kind    ActionKind
	Hovered bool
}

func Render(model ViewModel, dispatch func(Action)) {
	c := ui.Current()
	width, height := model.Width, model.Height
	if width <= 0 {
		width = popoverWidth
	}
	if height <= 0 {
		height = popoverHeight
	}
	boxRect := Place(model.Viewport, model.Anchor, width, height)
	t := c.Theme()
	key, label := "wiki-link-preview", i18n.LinkPreviewTitle()
	if model.Kind == Image {
		key, label = "wiki-image-link-preview", i18n.ImageLinkPreviewTitle()
	}
	// The card and the trigger are both hover targets, but the room between
	// them is neither: the corridor owns it, so the pointer can cross from
	// one to the other without the preview closing under it.
	span := hoverCorridor(model.Anchor, boxRect)
	// TODO(mygo 1.0): .Left(boxRect.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(boxRect.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(boxRect.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(boxRect.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Box().Key(key).Label(label).Style(style.Position(style.Absolute), style.Left(boxRect.X), style.Top(boxRect.Y), style.Width(boxRect.W), style.Height(boxRect.H), style.Radius(14), style.Background(theme.Paper(t.Dark)), style.BorderWidth(1), style.BorderColor(theme.PaperBorder(t.Dark)), style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 30, Spread: -6, Color: style.RGBA(0, 0, 0, 0.22)}), style.Overflow(style.Clip))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := box.Hovered() || span.Hovered()
	if hovered != model.OverlayHovered && dispatch != nil {
		dispatch(Action{Kind: HoverChanged, Hovered: hovered})
	}
	box.Children(func() {
		if model.Kind == Image {
			renderImage(model, t)
			return
		}
		renderMarkdown(model, t, boxRect, dispatch)
	})
}

func renderImage(model ViewModel, t *ui.Theme) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10), style.Gap(7)).Children(func() {
		title := model.Title
		if title == "" {
			title = filepath.Base(model.Path)
		}
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(title).Style(style.FontSize(11), style.TextColor(t.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
		// TODO(mygo 1.0): .Background(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(t.Border))
		if model.Bitmap == nil {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.ImagePreviewUnavailable()).Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.TextColor(t.TextMuted))
			return
		}
		bw, bh := ui.ImageSize(model.Bitmap)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if bw <= 0 || bh <= 0 {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.ImagePreviewUnavailable()).Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.TextColor(t.TextMuted))
			return
		}
		fit := min(254/bw, 178/bh)
		if fit <= 0 {
			fit = 1
		}
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			// TODO(mygo 1.0): .Size(bw * fit) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Image(model.Bitmap).Key("wiki-image-hover-thumbnail").Style(style.Width(bw*fit), style.Height(bh*fit))
		})
	})
}

// renderMarkdown draws the same card the overview grid draws, inside the
// popover's own paper. The note keeps the document's own type size, so the
// preview reads as a continuation of the page rather than a miniature, and
// it may scroll in place.
func renderMarkdown(model ViewModel, t *ui.Theme, box ui.Rect, dispatch func(Action)) {
	peek.Render(markdownPreviewModel(model, box, t.Dark, dispatch))
}

// markdownPreviewModel is the shared card as the popover configures it. It
// is separate so a test can hold the card's body size against the editor's.
func markdownPreviewModel(model ViewModel, box ui.Rect, dark bool, dispatch func(Action)) peek.ViewModel {
	// The popover's border is its own hairline; the card starts inside it,
	// so the note's content box is the grid's at the same width.
	width := max(box.W-2, 0)
	height := max(box.H-2, 0)
	return peek.ViewModel{
		// The card opens on the note itself: no eyebrow line above the title,
		// so the title takes the reading pad's top edge and a note with a
		// leading H1 is not introduced by a folder label.
		Title: model.Title, Body: model.Document,
		// A note that is not parsed yet shows the card's text skeleton; the
		// document replaces it without moving the chrome above it.
		Preparing: model.Document == nil,
		Markdown:  model.MarkdownOptions, Dark: dark,
		// A preview reads slightly smaller than the page, and its chrome is
		// named once from the body rather than multiplied from a scale.
		TypeRamp: popoverRamp(model.MarkdownOptions.BodyFontSize),
		Width:    width, Height: height,
		MaxHeight: max(height-2*peek.DefaultCardPadding, 0),
		Density:   peek.CardDensity, Images: peek.CardImages,
		// The popover's box is the paper; the card is its content, from the
		// small card padding inwards.
		CardPadding:     peek.DefaultCardPadding,
		ContentPaddingX: popoverReadPadX,
		ContentPaddingY: popoverReadPadY,
		Scroll: peek.Scroll{
			Enabled: true, Scrollbar: true, EdgeFade: 22,
			State: model.Scroll, Indicator: model.Indicator,
			// The popover floats over the page: a wheel anywhere on it is
			// the card's, and a card at either end swallows it rather than
			// scrolling the page behind.
			Floating: true,
		},
		Geometry: model.Geometry,
		// Pictures open their own preview, as a click on a link's picture
		// always did.
		OnImagePreview: model.MarkdownOptions.OnImagePreview,
		OnExpand: func() {
			if dispatch != nil {
				dispatch(Action{Kind: Expand})
			}
		},
		ExpandLabel: i18n.CommonExpand(),
		OnDismiss: func() {
			if dispatch != nil {
				dispatch(Action{Kind: Dismiss})
			}
		},
	}
}

// popoverRamp is the preview's own type scale from the document's body size.
// Without a known body size — a host that only says a width — it is zero, and
// the card keeps its width-derived miniature, as the grid does.
func popoverRamp(editorBody float32) peek.TypeRamp {
	if editorBody <= 0 {
		return peek.TypeRamp{}
	}
	body := editorBody * popoverBodyRatio
	meta := body * popoverMetaRatio
	return peek.TypeRamp{
		Body:  body,
		Title: body * popoverTitleRatio,
		Meta:  meta, Footer: meta,
	}
}

// hoverCorridor builds the band the pointer crosses between the trigger and
// the card. It takes the pointer so the host's own link hover and the card
// keep their presses: only the room between the two rects belongs to it.
func hoverCorridor(anchor, card ui.Rect) ui.Element {
	if anchor.W <= 0 || anchor.H <= 0 {
		return ui.Element{}
	}
	bounds := corridorBounds(anchor, card)
	// TODO(mygo 1.0): .Left(bounds.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(bounds.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(bounds.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(bounds.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Box().Style(style.Position(style.Absolute), style.Left(bounds.X), style.Top(bounds.Y), style.Width(bounds.W), style.Height(bounds.H)).
		HitTest(func(x, y float32, _ ui.Rect) bool {
			// The overlay is root-level, so the pointer reaches it in the
			// window's coordinates, as its own rect is.
			if anchor.Contains(x, y) || card.Contains(x, y) {
				return false
			}
			return inCorridor(x, y, anchor, card, corridorPad)
		})
}

// corridorBounds is the box the corridor is built in: both rects and the
// band between them, inflated by pad.
func corridorBounds(anchor, card ui.Rect) ui.Rect {
	return union(inflate(anchor, corridorPad), inflate(card, corridorPad))
}

// inCorridor reports whether a pointer at (x, y) is on its way from the
// trigger to the card: inside either rect's inflated box, or within pad of
// the straight line between their nearest corners.
func inCorridor(x, y float32, anchor, card ui.Rect, pad float32) bool {
	if inflate(anchor, pad).Contains(x, y) || inflate(card, pad).Contains(x, y) {
		return true
	}
	ax, ay := nearestCorner(anchor, card)
	bx, by := nearestCorner(card, anchor)
	return segmentDistance(x, y, ax, ay, bx, by) <= pad
}

func inflate(r ui.Rect, pad float32) ui.Rect {
	return ui.Rect{X: r.X - pad, Y: r.Y - pad, W: r.W + 2*pad, H: r.H + 2*pad}
}

func union(a, b ui.Rect) ui.Rect {
	x, y := min(a.X, b.X), min(a.Y, b.Y)
	return ui.Rect{X: x, Y: y, W: max(a.X+a.W, b.X+b.W) - x, H: max(a.Y+a.H, b.Y+b.H) - y}
}

// nearestCorner is the corner of r closest to the other rect: the pointer
// leaves the trigger at the corner facing the card.
func nearestCorner(r, to ui.Rect) (float32, float32) {
	corners := [4][2]float32{{r.X, r.Y}, {r.X + r.W, r.Y}, {r.X, r.Y + r.H}, {r.X + r.W, r.Y + r.H}}
	best, bx, by := float32(-1), float32(0), float32(0)
	for _, p := range corners {
		if d := rectDistance(p[0], p[1], to); best < 0 || d < best {
			best, bx, by = d, p[0], p[1]
		}
	}
	return bx, by
}

// rectDistance is how far a point is from a rect, zero inside it.
func rectDistance(x, y float32, r ui.Rect) float32 {
	dx := max(max(r.X-x, x-(r.X+r.W)), 0)
	dy := max(max(r.Y-y, y-(r.Y+r.H)), 0)
	return float32(math.Sqrt(float64(dx*dx + dy*dy)))
}

// segmentDistance is how far a point is from a segment.
func segmentDistance(px, py, ax, ay, bx, by float32) float32 {
	dx, dy := bx-ax, by-ay
	length := dx*dx + dy*dy
	if length <= 0 {
		return float32(math.Sqrt(float64((px-ax)*(px-ax) + (py-ay)*(py-ay))))
	}
	t := ((px-ax)*dx + (py-ay)*dy) / length
	t = min(max(t, 0), 1)
	cx, cy := ax+t*dx, ay+t*dy
	return float32(math.Sqrt(float64((px-cx)*(px-cx) + (py-cy)*(py-cy))))
}

// Place positions the preview inside the content pane, beside its trigger and
// without ever covering the trigger line. The line splits the pane; the card
// goes to the roomier side, downwards on a tie, leaving a gap from the line's
// near edge. Its height stays as asked unless neither side can hold it, when
// it takes the roomier side's room (down to minPlaceHeight) so a short pane
// still gets a readable card rather than an overlap. The pane is a hard
// bound: a split pane narrower than the card narrows it to paneW - 2*edge,
// and a short pane caps its height at paneH - 2*edge.
func Place(pane, anchor ui.Rect, width, height float32) ui.Rect {
	const (
		edge = float32(8)
		// gap is the space from the trigger line's near edge to the card:
		// adjacent enough that the pointer reaches the card.
		gap = float32(8)
		// minPlaceHeight is the least a compressed card keeps: below it a
		// preview of a note would show too little to read.
		minPlaceHeight = float32(120)
	)
	width = min(width, max(pane.W-2*edge, 1))
	x := max(pane.X+edge, min(anchor.X, pane.X+pane.W-width-edge))
	topEdge := pane.Y + edge
	bottomEdge := pane.Y + pane.H - edge
	// The trigger line's own room above and below, to the pane's inner
	// edges. A tie goes downwards.
	above := anchor.Y - topEdge
	below := bottomEdge - (anchor.Y + anchor.H)
	down := below >= above
	room := above
	if down {
		room = below
	}
	room = max(room-gap, 0)
	h := height
	if h > room {
		h = min(height, max(room, minPlaceHeight))
	}
	// The pane wins over minPlaceHeight: a preview that crossed the sidebar
	// or the window's edge would be worse than a short one.
	h = min(h, max(pane.H-2*edge, 1))
	y := anchor.Y - h - gap
	if down {
		y = anchor.Y + anchor.H + gap
	}
	y = min(max(y, pane.Y+edge), max(pane.Y+pane.H-edge-h, pane.Y+edge))
	return ui.Rect{X: x, Y: y, W: width, H: h}
}
