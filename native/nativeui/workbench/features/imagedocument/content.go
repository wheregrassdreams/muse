package imagedocument

import (
	"github.com/egoist/mygo/ui"
	"muse/markdown/images"
	hosting "muse/nativeui/workbench/framework/hosting"
)

type SurfaceOptions struct {
	LocalFiles    images.LocalFiles
	Header        func(*ui.Context)
	HeaderHeight  func(*ui.Context) float32
	HeaderFloats  func() bool
	PageTopInset  func(*ui.Context) float32
	BacklinkCount func() int
	OnBacklinks   func()
	OnFullscreen  func(string)
	OnCopy        func(string)
	OnClose       func()
}

// Content owns the active image document's zoom/pan state and rendering.
type Content struct {
	state    state
	options  SurfaceOptions
	controls hosting.Controls
	closed   bool
	cache    images.CacheStore
	files    images.LocalFiles
}

func NewContent(path string, cache images.CacheStore, options SurfaceOptions) (*Content, bool) {
	content := &Content{options: options, cache: cache, files: options.LocalFiles}
	content.state.Open(path, cache, options.LocalFiles)
	return content, content.state.HasImage()
}

// Relocate reopens the picture at a moved path and keeps the viewer's own
// state. A rename or a folder move changes where the file lives, not what the
// reader was looking at, so the zoom and pan survive the reload.
func (s *Content) Relocate(path string) {
	if s == nil || s.closed || path == "" || s.state.Path() == path {
		return
	}
	transform := s.state.transform
	s.state.Open(path, s.cache, s.files)
	s.state.transform = transform
}

func (s *Content) Bind(controls hosting.Controls) { s.controls = controls }

func (s *Content) Render(c *ui.Context) {
	if s == nil || s.closed {
		return
	}
	count := 0
	if s.options.BacklinkCount != nil {
		count = s.options.BacklinkCount()
	}
	headerHeight := float32(0)
	if s.options.HeaderHeight != nil {
		headerHeight = s.options.HeaderHeight(c)
	}
	headerFloats := s.options.HeaderFloats != nil && s.options.HeaderFloats()
	pageTop := float32(0)
	if s.options.PageTopInset != nil {
		pageTop = s.options.PageTopInset(c)
	}
	Render(c, s.state.ViewModel(count), Options{
		Header: func() {
			if s.options.Header != nil {
				s.options.Header(c)
			}
		},
		HeaderHeight: headerHeight,
		HeaderFloats: headerFloats,
		PageTopInset: pageTop,
		OnBacklinks:  s.options.OnBacklinks,
		OnFullscreen: func() {
			if s.options.OnFullscreen != nil {
				s.options.OnFullscreen(s.state.Path())
			}
		},
		OnCopy: func() {
			if s.options.OnCopy != nil {
				s.options.OnCopy(s.state.Path())
			}
		},
	}, func(action Action) {
		s.state.Apply(action)
	})
}

func (s *Content) Close() {
	if s == nil || s.closed {
		return
	}
	s.closed = true
	s.state.Close()
	if s.options.OnClose != nil {
		s.options.OnClose()
	}
}

func (s *Content) Focused() {}
func (s *Content) Blurred() {}

func (s *Content) IsClosed() bool { return s == nil || s.closed }

var _ hosting.Content = (*Content)(nil)
var _ hosting.Bindable = (*Content)(nil)
var _ hosting.FocusLifecycle = (*Content)(nil)
