package imagedocument

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/markdown/images"
	hosting "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/hosting"
)

type SurfaceOptions struct {
	LocalFiles    images.LocalFiles
	Header        func(*ui.Context)
	HeaderHeight  func(*ui.Context) float32
	HeaderFloats  func() bool
	PageTopInset  func(*ui.Context) float32
	Metadata      func(*ui.Context)
	DocumentType  func() string
	BacklinkCount func(path string) int
	OnBacklinks   func()
	OnOpenPreview func(string)
	OnCopy        func(string)
	OnClose       func()
	// OnImageLoad requests a frame after the asynchronous load finishes or
	// fails, so the page can leave its loading state.
	OnImageLoad func()
}

// Content owns the active media document's picture state and rendering.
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
	content.state.Open(path, cache, options.LocalFiles, options.OnImageLoad)
	return content, content.state.HasImage()
}

// Relocate reopens the picture at a moved path. A rename or a folder move
// changes where the file lives, not what the document is; the page has no
// zoom or pan state to carry.
func (s *Content) Relocate(path string) {
	if s == nil || s.closed || path == "" || s.state.Path() == path {
		return
	}
	s.state.Open(path, s.cache, s.files, s.options.OnImageLoad)
}

func (s *Content) Bind(controls hosting.Controls) { s.controls = controls }

func (s *Content) Render(c *ui.Context) {
	if s == nil || s.closed {
		return
	}
	count := 0
	if s.options.BacklinkCount != nil {
		count = s.options.BacklinkCount(s.state.Path())
	}
	documentType := ""
	if s.options.DocumentType != nil {
		documentType = s.options.DocumentType()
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
	Render(c, s.state.ViewModel(documentType, count), Options{
		Header: func() {
			if s.options.Header != nil {
				s.options.Header(c)
			}
		},
		HeaderHeight: headerHeight,
		HeaderFloats: headerFloats,
		PageTopInset: pageTop,
		Metadata:     s.options.Metadata,
		DocumentType: documentType,
		OnBacklinks:  s.options.OnBacklinks,
		OnOpenPreview: func() {
			if s.options.OnOpenPreview != nil {
				s.options.OnOpenPreview(s.state.Path())
			}
		},
		OnCopy: func() {
			if s.options.OnCopy != nil {
				s.options.OnCopy(s.state.Path())
			}
		},
	}, func(action Action) {
		if action.Kind == OpenPreview && s.options.OnOpenPreview != nil {
			s.options.OnOpenPreview(s.state.Path())
		}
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
