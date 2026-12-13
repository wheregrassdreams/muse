package linkpreview

import (
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"github.com/wheregrassdreams/tarn/internal/ui/popup"
	"github.com/wheregrassdreams/tarn/internal/ui/preview/peek"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	"github.com/wheregrassdreams/tarn/markdown/render"
)

const (
	DwellDelay = 450 * time.Millisecond
	LeaveDelay = 220 * time.Millisecond
)

// handle is the private state reference owned by Controller. tick is the
// signal the rendered card follows: the dwell and leave timers are plain
// clocks, so each one that comes due asks for one more build by bumping it.
type handle struct {
	state *state
	tick  *ui.Signal[int]
	// timer cancels the lifecycle timer of the current build, so a rebuild
	// re-arms one wait instead of stacking another.
	timer func()
	// now is the clock the dwell and the leave grace read. Nil is the system
	// clock, which is what a window's own clock tells in production; a test
	// gives the same clock to the controller and advances both together.
	now func() time.Time
}

func newHandle() *handle { return &handle{state: newState(), tick: ui.NewSignal(0)} }

// bump asks the card to build again, as c.After(d) asked for a frame before
// 1.0.
func (h *handle) bump() {
	if h != nil && h.tick != nil {
		h.tick.Update(func(n int) int { return n + 1 })
	}
}

// clock tells the time the dwell and the leave grace follow.
func (h *handle) clock() time.Time {
	if h != nil && h.now != nil {
		return h.now()
	}
	return time.Now()
}

// PreviewSnapshot is a detached read-only view for UI integration and diagnostics.
type PreviewSnapshot struct {
	Target string
	// Anchor is the document place the preview is attached to; the rect it
	// covers changes with the page, so only the anchor is kept.
	Anchor         popup.Anchor
	Entered        time.Time
	LeaveAt        time.Time
	OverlayHovered bool
	ImagePath      string
	ImageBitmap    *ui.Bitmap
	HasImageAsset  bool
}

func (h *handle) Snapshot() PreviewSnapshot {
	if h.state == nil {
		return PreviewSnapshot{}
	}
	s := h.state
	return PreviewSnapshot{
		Target: s.Target, Anchor: s.Anchor,
		Entered: s.Entered, LeaveAt: s.LeaveAt, OverlayHovered: s.OverlayHovered,
		ImagePath: s.ImagePath(), ImageBitmap: s.ImageBitmap(), HasImageAsset: s.HasImageAsset(),
	}
}

func (h *handle) Hover(target string, anchor popup.Anchor) {
	if h.state == nil {
		return
	}
	prevTarget, prevAnchor := h.state.Target, h.state.Anchor
	prevEntered, prevLeave := h.state.Entered, h.state.LeaveAt
	h.state.Hover(target, anchor, h.clock(), LeaveDelay)
	// A new link, a moved anchor or a leave that began changes what the card
	// draws: ask for the build the next frame used to give it. The pointer
	// moving within the same link changes nothing and asks for nothing.
	if h.state.Target != prevTarget || h.state.Anchor != prevAnchor ||
		h.state.Entered != prevEntered || h.state.LeaveAt != prevLeave {
		h.bump()
	}
}

// clear ends the session without asking for a build: the card's own build is
// already running when it dismisses itself.
func (h *handle) clear() {
	if h.state != nil {
		h.state.Clear()
	}
}

func (h *handle) Clear() {
	if h.state == nil {
		return
	}
	wasActive := h.state.Target != ""
	h.state.Clear()
	if wasActive {
		h.bump()
	}
}

func (h *handle) SetOverlayHovered(hovered bool, now time.Time) {
	h.setOverlayHoveredAt(hovered, now)
}

func (h *handle) StillImage() *ui.Bitmap {
	if h.state == nil {
		return nil
	}
	return h.state.StillImage()
}

// Tick advances the dwell and leave-grace lifecycle. It returns whether the
// preview remains active, whether it should be drawn, and the delay until the
// next lifecycle check. The card stays drawn through the leave grace: that is
// the room the pointer has to cross from the trigger to it.
func (h *handle) Tick(now time.Time) (active, drawn bool, wait time.Duration) {
	if h.state == nil || h.state.Target == "" {
		return false, false, 0
	}
	s := h.state
	if !s.LeaveAt.IsZero() && !s.OverlayHovered {
		// The grace keeps a preview that was really shown alive while the
		// pointer crosses to it. A link that was only swept past never met the
		// dwell, so there is nothing to keep: drawing it in the grace is what
		// made a fast pass flash the card.
		if now.Before(s.Entered.Add(DwellDelay)) {
			s.Clear()
			return false, false, 0
		}
		if remaining := s.LeaveAt.Sub(now); remaining > 0 {
			return true, true, min(remaining, 80*time.Millisecond)
		}
		s.Clear()
		return false, false, 0
	}
	if remaining := s.Entered.Add(DwellDelay).Sub(now); remaining > 0 {
		return true, false, remaining
	}
	return true, true, 0
}

type NoteTarget struct {
	Title  string
	Path   string // vault-relative path
	Source string
	Offset int
	Root   string // absolute vault root
}

// Ports are native capabilities required to resolve and present a preview.
// The component owns state, dwell/dismiss timing, section projection, and UI.
type Ports struct {
	Suppressed   func() bool
	ResolveImage func(target string) (string, bool)
	ResolveNote  func(target string) (NoteTarget, bool)
	LoadImage    func(path string) *markdownui.ImageAsset
	// ResolveAnchor turns the preview's document anchor into the rect it
	// covers this frame. False means it is not on screen, and the preview
	// dismisses: there is no rect from an earlier frame to fall back to.
	ResolveAnchor popup.Resolver
	// ContentPane is the rect the floating preview must stay inside: the
	// window's content pane, after the sidebar and the panel. A preview has
	// no window fallback — it may never cover the sidebar — so a host that
	// does not supply one draws no preview.
	ContentPane     func() ui.Rect
	MarkdownOptions func(NoteTarget) markdownui.Options
	// OpenNote opens a note in its own pane when the preview's expand
	// affordance is used; nil leaves the intent unhandled.
	OpenNote func(path string)
}

// RenderActive renders one hover preview using application-provided vault,
// image, viewport, and navigation capabilities.
func (h *handle) RenderActive(ports Ports) {
	c := ui.Current()
	if c == nil || h.state == nil {
		return
	}
	// The card is rebuilt when its lifecycle asks for it: the view runs once
	// in 1.0, so the tick the timers bump is what a later frame used to be.
	ui.Dynamic(func() {
		h.drawActive(c, ports)
	})
}

// drawActive is one build of the active preview: it reads the tick, advances
// the lifecycle at the controller's clock, and draws the card it says to draw.
func (h *handle) drawActive(c *ui.Context, ports Ports) {
	if h.tick != nil {
		h.tick.Get()
	}
	s := h.state
	if s.Target == "" || ports.Suppressed != nil && ports.Suppressed() {
		return
	}
	active, drawn, wait := h.Tick(h.clock())
	if !active {
		return
	}
	if wait > 0 {
		// The dwell and the leave grace are plain clocks: when one comes due
		// the card builds again, which advances Tick to its next state. The
		// previous build's timer is cancelled first, so a rebuild re-arms one
		// wait rather than stacking another.
		if h.timer != nil {
			h.timer()
		}
		h.timer = c.After(wait, func() {
			h.timer = nil
			h.bump()
		})
	} else if h.timer != nil {
		h.timer()
		h.timer = nil
	}
	if !drawn {
		return
	}

	anchor, ok := s.Anchor.Rect(ports.ResolveAnchor)
	if !ok {
		// Nothing on screen holds the preview: dismiss it rather than leave
		// it where the page used to be. The next hover opens a new anchor.
		h.clear()
		return
	}
	viewport := ui.Rect{}
	// The clamp is the content pane, never the window: a preview anchored
	// near the sidebar or the panel must stay in the canvas, and the pane's
	// height is the only room the above/below rule may count.
	if ports.ContentPane != nil {
		viewport = ports.ContentPane()
	}
	if viewport.W <= 0 || viewport.H <= 0 {
		return
	}

	if ports.ResolveImage != nil {
		if imagePath, ok := ports.ResolveImage(s.Target); ok && imagePath != "" {
			s.EnsureImage(imagePath, ports.LoadImage)
			// A hover card is a still picture: its first frame is enough, and
			// its clock would repaint the popover for a frame the reader never
			// asked to see.
			bitmap := s.StillImage()
			if bitmap == nil && s.HasImageAsset() && h.timer == nil {
				// The picture decodes off the frame's thread: keep asking for
				// the build that shows its first frame, as a later frame used
				// to. A still that never decodes keeps showing the card's
				// unavailable label, as it did.
				h.timer = c.After(16*time.Millisecond, func() {
					h.timer = nil
					h.bump()
				})
			}
			linkpreviewRenderImage(imagePath, bitmap, anchor, viewport, s.OverlayHovered, func(hovered bool) {
				h.setOverlayHovered(hovered)
			})
			return
		}
	}
	if ports.ResolveNote == nil {
		return
	}
	note, ok := ports.ResolveNote(s.Target)
	if !ok || note.Path == "" {
		return
	}
	title := note.Title
	if title == "" {
		title = filepath.Base(note.Path)
		title = title[:len(title)-len(filepath.Ext(title))]
	}
	options := markdownui.Options{}
	if ports.MarkdownOptions != nil {
		options = ports.MarkdownOptions(note)
	}
	previewDoc := markdown.Parse(PreviewSource(note.Source, note.Offset))
	options.BaseDir = filepath.Join(note.Root, filepath.Dir(note.Path))
	options.AssetRoot = note.Root
	linkpreviewRenderMarkdown(note, title, previewDoc, options, anchor, viewport, s.OverlayHovered, s.scroll, &s.indicator, &s.geometry, func(action Action) {
		switch action.Kind {
		case HoverChanged:
			h.setOverlayHovered(action.Hovered)
		case Dismiss:
			h.clear()
		case Expand:
			if ports.OpenNote != nil {
				ports.OpenNote(note.Path)
			}
			h.clear()
		}
	})
}

func (h *handle) setOverlayHovered(hovered bool) {
	h.setOverlayHoveredAt(hovered, h.clock())
}

func (h *handle) setOverlayHoveredAt(hovered bool, now time.Time) {
	if h.state == nil {
		return
	}
	if h.state.OverlayHovered != hovered {
		h.state.SetOverlayHovered(hovered, now, LeaveDelay)
		// Entering or leaving the card changes when the leave grace ends: the
		// card builds again to arm (or drop) that timer.
		h.bump()
	}
}

func linkpreviewRenderImage(imagePath string, bitmap *ui.Bitmap, anchor, viewport ui.Rect, overlayHovered bool, hover func(bool)) {
	Render(ViewModel{
		Kind: Image, Title: filepath.Base(imagePath), Path: imagePath,
		Anchor: anchor, Viewport: viewport, Width: 280, Height: 220, OverlayHovered: overlayHovered,
		Bitmap: bitmap,
	}, func(action Action) {
		if action.Kind == HoverChanged && hover != nil {
			hover(action.Hovered)
		}
	})
}

func linkpreviewRenderMarkdown(note NoteTarget, title string, doc *markdown.Doc, options markdownui.Options, anchor, viewport ui.Rect, overlayHovered bool, scroll *ui.ScrollState, indicator *scrollbar.Indicator, geometry *peek.Geometry, dispatch func(Action)) {
	Render(ViewModel{
		Kind: Markdown, Title: title, Path: note.Path,
		Anchor: anchor, Viewport: viewport, Width: popoverWidth, Height: popoverHeight, OverlayHovered: overlayHovered,
		Document: doc, MarkdownOptions: options, Scroll: scroll, Indicator: indicator, Geometry: geometry,
	}, dispatch)
}
