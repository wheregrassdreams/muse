// Package backlinks owns the transient incoming and outgoing links surface.
package backlinks

import (
	"github.com/egoist/mygo/ui"
	hosting "muse/nativeui/workbench/framework/hosting"
	markdownui "muse/nativeui/workbench/framework/markdown"
	"muse/ui/scrollbar"
	"muse/vault/links"
)

// Model is the immutable data needed to render one backlinks frame.
type Model struct {
	Ready    bool
	Busy     bool
	Incoming []links.BacklinkSource
	Outgoing []links.Link
	// Selected is the incoming row whose context the preview shows.
	Selected int
	// Context reads the note at path around offset: the lines it shows and
	// which of them holds the link. Nil, or no lines, leaves the preview
	// empty rather than guessing at the note's text.
	Context func(path string, offset int) (lines []string, focus int)
	// Preview is the Markdown environment the excerpt renders in: the same
	// images and links a card or a hover preview uses.
	Preview markdownui.Options
}

// Ports are the narrow application capabilities used by the surface.
type Ports struct {
	Data       func() Model
	Context    func(path string, offset int) (lines []string, focus int)
	OpenSource func(path string, offset int)
	OpenTarget func(target string)
	OnClose    func()
}

// state belongs to the surface and survives frames while the overlay is open.
type state struct {
	Scroll    ui.ScrollState
	Indicator scrollbar.Indicator
	// selection is the incoming row the preview follows. The list owns it;
	// the host keeps it so it survives the frames the overlay is open.
	selection int
}

// Host owns the overlay's scroll presentation and delegates domain actions
// through the small Ports contract.
type Host struct {
	ports    Ports
	controls hosting.Controls
	state    state
	closed   bool
}

// Content is kept as a feature-local name for callers that compose the host
// directly with the generic window manager.
type Content = Host

func NewHost(ports Ports) *Host { return &Host{ports: ports} }

func NewContent(ports Ports) *Host { return NewHost(ports) }

func (s *Host) Bind(controls hosting.Controls) { s.controls = controls }

func (s *Host) Render(c *ui.Context) {
	if s == nil || s.closed {
		return
	}
	model := Model{}
	if s.ports.Data != nil {
		model = s.ports.Data()
	}
	model.Context = s.ports.Context
	model.Selected = clampIndex(s.state.selection, len(model.Incoming))
	Render(c, model, &s.state.Scroll, &s.state.Indicator, func(action Action) {
		switch action.Kind {
		case Select:
			s.state.selection = clampIndex(action.Index, len(model.Incoming))
		case Dismiss:
			if s.controls != nil {
				s.controls.CloseSelf()
			}
		case OpenSource:
			if s.controls != nil {
				s.controls.CloseSelf()
			}
			if s.ports.OpenSource != nil {
				s.ports.OpenSource(action.Path, action.Offset)
			}
		case OpenTarget:
			if s.controls != nil {
				s.controls.CloseSelf()
			}
			if s.ports.OpenTarget != nil {
				s.ports.OpenTarget(action.Target)
			}
		}
	})
}

// clampIndex keeps a row index inside a list, at zero for an empty one.
func clampIndex(index, count int) int {
	if count <= 0 {
		return 0
	}
	return max(0, min(index, count-1))
}

func (s *Host) Close() {
	if s == nil || s.closed {
		return
	}
	s.closed = true
	s.state = state{}
	if s.ports.OnClose != nil {
		s.ports.OnClose()
	}
}

func (s *Host) Focused() {}
func (s *Host) Blurred() {}

var _ hosting.Content = (*Host)(nil)
var _ hosting.Bindable = (*Host)(nil)
var _ hosting.FocusLifecycle = (*Host)(nil)
