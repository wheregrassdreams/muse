// Package backlinks owns the transient incoming and outgoing links surface.
package backlinks

import (
	"github.com/egoist/mygo/ui"
	pickerui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/picker"
	hosting "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/hosting"
	"github.com/wheregrassdreams/tarn/vault/links"
)

// ActionKind is one typed request from the surface to the host.
type ActionKind uint8

const (
	Dismiss ActionKind = iota + 1
	OpenSource
	OpenTarget
	Select
)

// Action is a typed request. The preview's 打开 and a row's click both ask
// for OpenSource, because they are the same act on the same note; Select is
// the shared keyboard/pointer selection.
type Action struct {
	Kind   ActionKind
	Path   string
	Offset int
	Target string
	// Index is the incoming row a Select moves the preview to.
	Index int
}

// Model is the immutable data needed to render one backlinks frame.
type Model struct {
	Ready    bool
	Busy     bool
	Incoming []links.BacklinkSource
	Outgoing []links.Link
	// Selected is the incoming row whose preview the shell shows.
	Selected int
	// Context reads the note at path around offset: the lines it shows, which
	// of them holds the link, and the matched range inside that line. A zero
	// Quote leaves the preview's quote empty rather than guessing at the
	// note's text.
	Context func(path string, offset int) Quote
}

// Ports are the narrow application capabilities used by the surface.
type Ports struct {
	Data       func() Model
	Context    func(path string, offset int) Quote
	OpenSource func(path string, offset int)
	OpenTarget func(target string)
	OnClose    func()
}

// state belongs to the surface and survives frames while the overlay is open.
type state struct {
	// Picker is the shell's own state: the two scroll positions and the
	// settle that keeps the preview from flickering under a held arrow.
	Picker pickerui.State
	// selection is the incoming row the preview follows. The list owns it;
	// the host keeps it so it survives the frames the overlay is open.
	selection int
}

// Host owns the overlay's presentation and delegates domain actions through
// the small Ports contract.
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
	Render(c, model, &s.state.Picker, func(action Action) {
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
