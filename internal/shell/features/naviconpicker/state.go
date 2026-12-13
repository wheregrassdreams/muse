package naviconpicker

import (
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

// state owns the picker lifecycle, query, scroll, and asynchronous result
// snapshot. The host starts icon-library searches and supplies their results.
type state struct {
	mu         sync.Mutex
	open       bool
	path       string
	title      string
	query      string
	scroll     *ui.ScrollState
	openSignal *ui.Signal[bool]
	indicator  scrollbar.Indicator
	results    []Option
	loading    bool
	request    uint64
}

// ensureLocked makes a zero state usable while mu is held. Signals are made
// outside a window too: the host may open the picker before the view that
// shows it is first built.
func (s *state) ensureLocked() {
	if s.scroll == nil {
		s.scroll = ui.NewScrollState()
	}
	if s.openSignal == nil {
		s.openSignal = ui.NewSignal(s.open)
	}
}

// openHandle returns the signal the popover follows.
func (s *state) openHandle() *ui.Signal[bool] {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLocked()
	return s.openSignal
}

func (s *state) Open(path, title string) uint64 {
	s.mu.Lock()
	s.open = true
	s.path = path
	s.title = title
	s.query = ""
	s.scroll = ui.NewScrollState()
	s.ensureLocked()
	open := s.openSignal
	request := s.beginSearchLocked()
	s.mu.Unlock()
	open.Set(true)
	return request
}

func (s *state) IsOpen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.open
}

func (s *state) BeginSearch() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.beginSearchLocked()
}

func (s *state) beginSearchLocked() uint64 {
	s.request++
	s.loading = true
	s.results = nil
	return s.request
}

func (s *state) CompleteSearch(request uint64, results []Option) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if request != s.request {
		return false
	}
	s.results = append(s.results[:0], results...)
	s.loading = false
	return true
}

func (s *state) CancelSearch() {
	s.mu.Lock()
	s.request++
	s.loading = false
	s.mu.Unlock()
}

func (s *state) Close() {
	s.mu.Lock()
	s.open = false
	s.request++
	s.loading = false
	s.ensureLocked()
	open := s.openSignal
	s.mu.Unlock()
	open.Set(false)
}

func (s *state) Apply(action Action) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch action.Kind {
	case QueryChanged:
		s.query = action.Query
		s.ensureLocked()
		s.scroll.ScrollTo(0, 0)
		return strings.TrimSpace(action.Query)
	case ScrollChanged:
		if action.Scroll != nil {
			s.scroll = action.Scroll
		}
	case Close:
		s.open = false
		s.request++
		s.loading = false
		s.ensureLocked()
		s.openSignal.Set(false)
	}
	return ""
}

func (s *state) Snapshot() ViewModel {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLocked()
	return ViewModel{
		Path: s.path, Title: s.title, Query: s.query, Scroll: s.scroll,
		ScrollIndicator: &s.indicator,
		Results:         append([]Option(nil), s.results...), Loading: s.loading,
	}
}
