package quickopen

import (
	"github.com/egoist/mygo/ui"
	hosting "muse/nativeui/workbench/framework/hosting"
)

type SurfaceOptions struct {
	Candidates CandidateSource
	FileIcon   *ui.SVG
	IconTint   func(*ui.Theme) ui.Color
	OnOpen     func(path string)
	OnClose    func()
}

// Content keeps query and selection private to the transient Quick Open
// surface. Candidate construction and ranking remain with the caller.
type Content struct {
	state    state
	options  SurfaceOptions
	controls hosting.Controls
	closed   bool
	rows     Rows
	rowsKey  Revision
	rowsFor  string
	hasRows  bool
}

func NewContent(options SurfaceOptions) *Content {
	return &Content{state: state{Open: true}, options: options}
}

func (s *Content) Bind(controls hosting.Controls) { s.controls = controls }

func (s *Content) Render(c *ui.Context) {
	if s == nil || s.closed {
		return
	}
	rowsKey := Revision{}
	if s.options.Candidates != nil {
		rowsKey = s.options.Candidates.Revision()
	}
	if !s.hasRows || s.rowsFor != s.state.Query || s.rowsKey != rowsKey {
		s.rowsFor, s.rowsKey, s.hasRows = s.state.Query, rowsKey, true
		s.rows = nil
		if s.options.Candidates != nil {
			s.rows = s.options.Candidates.Rows(s.state.Query)
		}
	}
	rows := s.rows
	tint := ui.Color{}
	if s.options.IconTint != nil {
		tint = s.options.IconTint(c.Theme())
	}
	Render(c, ViewModel{State: s.state, Rows: rows, FileIcon: s.options.FileIcon, IconTint: tint}, func(action Action) {
		switch action.Kind {
		case QueryChanged:
			s.state.Query = action.Query
			s.state.Selected = 0
		case MoveSelection:
			s.state.Selected = action.Index
		case OpenSelection:
			if rows != nil && action.Index >= 0 && action.Index < rows.Len() && s.options.OnOpen != nil {
				if s.controls != nil {
					s.controls.CloseSelf()
				}
				s.options.OnOpen(rows.At(action.Index).Path)
			}
		case Dismiss:
			if s.controls != nil {
				s.controls.CloseSelf()
			}
		}
	})
}

// MoveSelection moves the highlight by delta rows, clamped to the list. The
// arrow keys and the Ctrl+N/P aliases route here through the keys registry, so
// one action has one implementation.
func (s *Content) MoveSelection(delta int) {
	if s == nil || s.closed || delta == 0 || s.rows == nil || s.rows.Len() == 0 {
		return
	}
	s.state.Selected = max(0, min(s.state.Selected+delta, s.rows.Len()-1))
}

// Selection returns the highlighted row.
func (s *Content) Selection() int {
	if s == nil {
		return 0
	}
	return s.state.Selected
}

// Rows returns the row count the last render projected.
func (s *Content) Rows() int {
	if s == nil || s.rows == nil {
		return 0
	}
	return s.rows.Len()
}

func (s *Content) Close() {
	if s == nil || s.closed {
		return
	}
	s.closed = true
	s.state = state{}
	s.rows = nil
	s.hasRows = false
	if s.options.OnClose != nil {
		s.options.OnClose()
	}
}

func (s *Content) Focused() {}
func (s *Content) Blurred() {}

var _ hosting.Content = (*Content)(nil)
var _ hosting.Bindable = (*Content)(nil)
var _ hosting.FocusLifecycle = (*Content)(nil)
