// Package linkpreview renders reusable hover previews for linked notes and
// images. Target resolution, preview timing, and navigation remain with the
// caller.
package linkpreview

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"muse/locales"
	"muse/markdown"
	markdownui "muse/nativeui/workbench/framework/markdown"
	"muse/nativeui/workbench/framework/previewcard"
	"muse/theme"
)

type Kind uint8

const (
	Markdown Kind = iota + 1
	Image
)

// state owns transient hover and dismissal behavior for one preview.
type state struct {
	Target         string
	X, Y           float32
	LinkBounds     ui.Rect
	Entered        time.Time
	LeaveAt        time.Time
	OverlayHovered bool
	imagePath      string
	imageAsset     *markdownui.ImageAsset
	imageBitmap    *ui.Bitmap
	// scroll and geometry belong to the markdown card the popover shows,
	// so its reading position and measured blocks survive between frames.
	scroll   ui.ScrollState
	geometry previewcard.Geometry
}

// Hover updates the active link and preserves its dwell timer while the same
// link remains under the pointer.
func (s *state) Hover(target string, x, y float32, bounds ui.Rect, now time.Time, leaveDelay time.Duration) {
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
	s.X, s.Y, s.LinkBounds = x, y, bounds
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

// AdvanceImage advances an animated preview and returns its next frame
// deadline together with the currently available renderer bitmap.
func (s *state) AdvanceImage(now time.Time) (time.Duration, *ui.Bitmap) {
	if s.imageAsset == nil {
		s.imageBitmap = nil
		return 0, nil
	}
	next, _ := s.imageAsset.Advance(now)
	s.imageBitmap = s.imageAsset.Bitmap()
	return next, s.imageBitmap
}

// ImagePath reports the source associated with the active preview.
func (s *state) ImagePath() string { return s.imagePath }

// ImageBitmap returns the currently available image preview bitmap.
func (s *state) ImageBitmap() *ui.Bitmap { return s.imageBitmap }

// HasImageAsset reports whether an image resource is attached to this state.
func (s *state) HasImageAsset() bool { return s.imageAsset != nil }

// Clear ends the transient hover session and releases its image resources.
func (s *state) Clear() { *s = state{} }

// The popover keeps the document's body size but caps the card's own chrome:
// at the editor's body the scaled title would land at 35.2 DIP, a headline
// over a card that has to read as a small sheet. The title stops at an H2's
// size and the eyebrow at the quiet meta size; neither is pushed up, so a
// small document keeps its own proportions.
const (
	popoverTitleMax = 26
	popoverMetaMax  = 15
)

type ViewModel struct {
	Kind            Kind
	Title           string
	Path            string
	Anchor          ui.Rect
	Viewport        ui.Rect
	Width, Height   float32
	OverlayHovered  bool
	Bitmap          *ui.Bitmap
	Document        *markdown.Doc
	MarkdownOptions markdownui.Options
	// Scroll and Geometry keep the shared card's viewport between frames;
	// the popover owns them so a note can be read in place.
	Scroll   *ui.ScrollState
	Geometry *previewcard.Geometry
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

func Render(c *ui.Context, model ViewModel, dispatch func(Action)) {
	width, height := model.Width, model.Height
	if width <= 0 {
		width = 380
	}
	if height <= 0 {
		height = 300
	}
	boxRect := Place(model.Viewport, model.Anchor, width, height)
	t := c.Theme()
	key, label := "wiki-link-preview", locales.LinkPreviewTitle()
	if model.Kind == Image {
		key, label = "wiki-image-link-preview", locales.ImageLinkPreviewTitle()
	}
	box := ui.Box(c).Key(key).Label(label).Absolute().Left(boxRect.X).Top(boxRect.Y).
		Width(boxRect.W).Height(boxRect.H).Radius(14).Background(theme.Paper(t.Dark)).
		Border(1, theme.PaperBorder(t.Dark)).
		Shadow(0, 12, 30, -6, ui.RGBA(0, 0, 0, 0.22)).Clip()
	hovered := box.Hovered()
	if hovered != model.OverlayHovered && dispatch != nil {
		dispatch(Action{Kind: HoverChanged, Hovered: hovered})
	}
	box.Children(func() {
		if model.Kind == Image {
			renderImage(c, model, t)
			return
		}
		renderMarkdown(c, model, t, boxRect, dispatch)
	})
}

func renderImage(c *ui.Context, model ViewModel, t *ui.Theme) {
	ui.Column(c).Fill().Padding(10).Gap(7).Children(func() {
		title := model.Title
		if title == "" {
			title = filepath.Base(model.Path)
		}
		ui.Text(c, title).FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
		ui.Box(c).FillWidth().Height(1).Background(t.Border)
		if model.Bitmap == nil {
			ui.Text(c, locales.ImagePreviewUnavailable()).Fill().Center().TextColor(t.TextMuted)
			return
		}
		bw, bh := ui.ImageSize(model.Bitmap)
		if bw <= 0 || bh <= 0 {
			ui.Text(c, locales.ImagePreviewUnavailable()).Fill().Center().TextColor(t.TextMuted)
			return
		}
		fit := min(254/bw, 178/bh)
		if fit <= 0 {
			fit = 1
		}
		ui.Box(c).Fill().Center().Children(func() {
			ui.Image(c, model.Bitmap).Key("wiki-image-hover-thumbnail").Size(bw*fit, bh*fit)
		})
	})
}

// renderMarkdown draws the same card the overview grid draws, inside the
// popover's own paper. The note keeps the document's own type size, so the
// preview reads as a continuation of the page rather than a miniature, and
// it may scroll in place.
func renderMarkdown(c *ui.Context, model ViewModel, t *ui.Theme, box ui.Rect, dispatch func(Action)) {
	previewcard.Render(c, markdownPreviewModel(model, box, t.Dark, dispatch))
}

// markdownPreviewModel is the shared card as the popover configures it. It
// is separate so a test can hold the card's body size against the editor's.
func markdownPreviewModel(model ViewModel, box ui.Rect, dark bool, dispatch func(Action)) previewcard.ViewModel {
	// The popover's border is its own hairline; the card starts inside it,
	// so the note's content box is the grid's at the same width.
	width := max(box.W-2, 0)
	height := max(box.H-2, 0)
	return previewcard.ViewModel{
		Eyebrow: noteFolder(model.Path), Title: model.Title, Body: model.Document,
		Markdown: model.MarkdownOptions, Dark: dark,
		// The host carries the page's body size in its Markdown options;
		// the card draws at it, as the editor does. Only the card's chrome
		// is capped, so the note reads like the page and the title still
		// reads as a card's.
		FontSize: model.MarkdownOptions.BodyFontSize,
		TitleMax: popoverTitleMax, MetaMax: popoverMetaMax,
		Width: width, Height: height,
		MaxHeight: max(height-2*previewcard.DefaultCardPadding, 0),
		Density:   previewcard.CardDensity, Images: previewcard.CardImages,
		// The popover's box is the paper; the card is its content, from the
		// small card padding inwards.
		CardPadding:    previewcard.DefaultCardPadding,
		ContentPadding: previewcard.DefaultContentPadding,
		Scroll: previewcard.Scroll{
			Enabled: true, Scrollbar: true, EdgeFade: 22,
			State: model.Scroll,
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
		ExpandLabel: locales.CommonExpand(),
		OnDismiss: func() {
			if dispatch != nil {
				dispatch(Action{Kind: Dismiss})
			}
		},
	}
}

func noteFolder(path string) string {
	path = filepath.ToSlash(path)
	if i := strings.IndexByte(path, '/'); i > 0 {
		return path[:i]
	}
	return ""
}

// Place positions the preview beside its trigger without ever covering the
// trigger line. The line splits the window; the card goes to the roomier
// side, downwards on a tie, leaving a gap from the line's near edge. Its
// height stays as asked unless neither side can hold it, when it takes the
// roomier side's room (down to minPlaceHeight) so a short window still gets
// a readable card rather than an overlap.
func Place(viewport, anchor ui.Rect, width, height float32) ui.Rect {
	const (
		edge = float32(8)
		gap  = float32(12)
		// minPlaceHeight is the least a compressed card keeps: below it a
		// preview of a note would show too little to read.
		minPlaceHeight = float32(120)
	)
	width = min(width, max(viewport.W-2*edge, 1))
	x := max(viewport.X+edge, min(anchor.X, viewport.X+viewport.W-width-edge))
	topEdge := viewport.Y + edge
	bottomEdge := viewport.Y + viewport.H - edge
	// The trigger line's own room above and below, to the window's inner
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
	y := anchor.Y - h - gap
	if down {
		y = anchor.Y + anchor.H + gap
	}
	return ui.Rect{X: x, Y: y, W: width, H: h}
}
