// Package imagepreview hosts the image feature's full-screen preview. The
// feature owns the picture's view state and implements hosting.Content; the
// generic shell — scrim, chrome, gestures, fades and clipping — is
// internal/ui/preview/viewer.
package imagepreview

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	hosting "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	"github.com/wheregrassdreams/tarn/markdown/images"
)

// Content owns the full-screen image preview's private view state and joins it
// to the generic logical window host.
type Content struct {
	state      state
	cache      images.CacheStore
	localFiles images.LocalFiles
	source     string
	label      string
	onMain     func(func())
	invalidate func()
	onCopy     func(string)
	onClose    func()
	controls   hosting.Controls
	closed     bool

	// version drives a ui.Dynamic rebuild when the adapter changes plain Go
	// view state, as the removed c.Invalidate did. advance is the pending
	// Animated GIF frame timer.
	version       *ui.Signal[int]
	advanceCancel func()
}

func NewContent(source, label string, cache images.CacheStore, onMain func(func()), invalidate func(), onCopy func(string), onClose func()) *Content {
	return &Content{
		source: source, label: label, cache: cache, onMain: onMain, invalidate: invalidate,
		onCopy: onCopy, onClose: onClose, version: ui.NewSignal(0),
	}
}

// touch asks the view to build again after the adapter's state changed.
func (s *Content) touch() {
	if s != nil && s.version != nil {
		s.version.Update(func(n int) int { return n + 1 })
	}
}

// scheduleAdvance arms one timer for the next frame of an animated image. A
// pending timer already covers the frame, so a rebuild does not stack timers.
func (s *Content) scheduleAdvance(c *ui.Context, d time.Duration) {
	if s == nil || s.advanceCancel != nil || c == nil {
		return
	}
	if d <= 0 {
		d = time.Millisecond
	}
	s.advanceCancel = c.After(d, func() {
		s.advanceCancel = nil
		s.touch()
	})
}

// cancelAdvance stops a frame timer that no longer has an animation to show.
func (s *Content) cancelAdvance() {
	if s != nil && s.advanceCancel != nil {
		s.advanceCancel()
		s.advanceCancel = nil
	}
}

func (s *Content) Bind(controls hosting.Controls) { s.controls = controls }

// SetLocalFiles injects the platform file adapter before the first render.
func (s *Content) SetLocalFiles(files images.LocalFiles) {
	if s != nil && !s.state.open {
		s.localFiles = files
	}
}

func (s *Content) Render() {
	c := ui.Current()
	if s == nil || s.closed {
		return
	}
	// The window size and the adapter's version are readers in v1: the
	// viewer is rebuilt when the window resizes or a frame of an animated
	// picture is due.
	size := c.Size()
	ui.Dynamic(func() {
		s.version.Get()
		if s.closed {
			return
		}
		winW, winH := size.Get().Width, size.Get().Height
		if winW <= 0 || winH <= 0 {
			winW, winH = 1200, 800
		}
		if s.state.asset == nil && !s.state.open {
			// The overlay is a full-window viewer: decode for the width the fitted
			// picture can occupy, never for the source plane. The viewport's 80 DIP
			// breathing room matches preview.FitScale's own fit.
			width := imagebitmap.TargetWidth(max(winW-80, 1))
			s.state.Open(s.source, s.label, s.cache, s.localFiles, s.onMain, s.invalidate, width)
		}
		if next := s.state.Advance(c.Now()); next > 0 {
			s.scheduleAdvance(c, next)
		} else {
			s.cancelAdvance()
		}
		// Past 100 %, ask for the pixels the zoom is actually showing. The loader
		// settles the widening, so a gesture costs one decode rather than one per
		// frame.
		s.state.ensureZoomWidth(winW, winH)
		Render(s.state.ViewModel(), func(action Action) {
			switch action.Kind {
			case Close:
				if s.controls != nil {
					s.controls.CloseSelf()
				}
			case Copy:
				if s.onCopy != nil {
					s.onCopy(action.Source)
				}
			default:
				s.state.Apply(action)
				// Rebuilding mid-drag would drop the press's pointer capture;
				// the release rebuilds with the pan already applied.
				if s.state.transform.Dragging {
					return
				}
				s.touch()
				if s.invalidate != nil {
					s.invalidate()
				}
			}
		})
	})
}

func (s *Content) Close() {
	if s == nil || s.closed {
		return
	}
	s.closed = true
	s.touch()
	s.cancelAdvance()
	s.state.Close()
	if s.onClose != nil {
		s.onClose()
	}
}

func (s *Content) Focused()       {}
func (s *Content) Blurred()       {}
func (s *Content) IsClosed() bool { return s == nil || s.closed }

var _ hosting.Content = (*Content)(nil)
var _ hosting.Bindable = (*Content)(nil)
var _ hosting.FocusLifecycle = (*Content)(nil)
