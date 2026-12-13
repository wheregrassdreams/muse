package noteeditor

import (
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	hosting "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/markdown/images"
)

// PageOptions is the page chrome a document body is mounted in. The note
// editor and the media body read the same values, so a picture sits on the
// page a note sits on: the same top inset, the same metadata row on the same
// column. The app supplies them, which keeps this package independent of the
// properties feature that draws the row.
type PageOptions struct {
	// TopInset is where the page's first line starts under the chrome.
	TopInset func() float32
	// HeaderHeight is the band an in-flow header spends.
	HeaderHeight func() float32
	// HeaderFloats says Header draws itself out of flow, so the page reserves
	// its band as part of the page top.
	HeaderFloats func() bool
	// MetadataHeight is the metadata row's height, or zero for a page with no
	// row. It is the properties feature's MetadataRowHeight; the frame takes
	// it as a value so this package does not import a feature.
	MetadataHeight func() float32
	// Metadata draws the shared metadata line. The app owns the closure, so
	// this package never learns what the line is made of.
	Metadata func()
}

// MediaCallbacks are the app ports a media body needs. The page owns no
// document state beyond the picture itself: opening the lightbox, copying an
// embed and reporting a finished load all belong to the shell.
type MediaCallbacks struct {
	// OnOpenPreview opens the image preview overlay on path.
	OnOpenPreview func(path string)
	// OnCopy copies path as an internal embed.
	OnCopy func(path string)
	// OnClose releases the app's record of this pane's picture.
	OnClose func()
	// OnImageLoad requests a frame after the asynchronous load finishes or
	// fails, so the page can leave its loading state and paint the result.
	OnImageLoad func()
}

// MediaState is one picture body's load state: the path, the shared image
// asset, and whether the body is open. It is the media sibling of the note
// session's presentation state.
type MediaState struct {
	path  string
	asset *markdownui.ImageAsset
	open  bool
}

// Open starts the picture's load. The document page draws it inside the page
// column less its air, and decodes for the column itself: the column is the
// page tier every page surface shares, so a picture shown here and in the
// editor decodes once, and a 24/48 MP photo is decoded for the box it can show
// rather than for its source plane. The load is asynchronous and the page
// reports its progress until the pixels land.
func (s *MediaState) Open(path string, cache images.CacheStore, files images.LocalFiles, onLoad func()) {
	if s == nil || path == "" {
		return
	}
	width := imagebitmap.TargetWidth(theme.PageColumn)
	asset := markdownui.LoadImageAssetForDisplay(path, "", width, files, cache, nil, onLoad)
	*s = MediaState{path: path, asset: asset, open: true}
}

func (s *MediaState) Close() {
	if s == nil {
		return
	}
	*s = MediaState{}
}

func (s MediaState) IsOpen() bool { return s.open }

func (s MediaState) Path() string { return s.path }

// HasImage reports whether the document has a picture to show or to wait for.
// A source that could not even be stat'ed is not one: the page shows its
// failure label instead.
func (s MediaState) HasImage() bool { return s.asset != nil && !s.asset.Failed() }

// Bitmap is the still frame the page can draw now, nil until it lands.
func (s MediaState) Bitmap() *ui.Bitmap {
	if s.asset == nil {
		return nil
	}
	return s.asset.BitmapStill()
}

func (s MediaState) Loaded() bool { return s.asset != nil && s.asset.Loaded() }

func (s MediaState) TooLarge() bool { return s.asset != nil && s.asset.TooLarge() }

// View is the picture's presentation for one page frame.
func (s MediaState) View() MediaView {
	return MediaView{
		Path: s.path, Bitmap: s.Bitmap(),
		Loading: s.asset != nil && !s.Loaded(), TooLarge: s.TooLarge(),
	}
}

// MediaContent owns a media document's picture state and rendering. It is the
// media sibling of Content: the same page frame, metadata row and hosting
// lifecycle, with a fitted picture where a note has text. It has no caret, no
// scroll, no dirty state and no save; the picture is read-only.
type MediaContent struct {
	state     MediaState
	options   PageOptions
	callbacks MediaCallbacks
	controls  hosting.Controls
	closed    bool
	cache     images.CacheStore
	files     images.LocalFiles
}

// NewMediaContent opens path and reports whether it resolved to a picture. A
// source that could not even be stat'ed is not one: the page shows its failure
// label instead, and the app reports the decode error.
func NewMediaContent(
	path string,
	cache images.CacheStore,
	files images.LocalFiles,
	options PageOptions,
	callbacks MediaCallbacks,
) (*MediaContent, bool) {
	content := &MediaContent{options: options, callbacks: callbacks, cache: cache, files: files}
	content.state.Open(path, cache, files, content.imageLoaded)
	return content, content.state.HasImage()
}

// State returns the picture state, so the app can read the resolved path and
// decide whether a finished load was a failure the toast should report.
func (c *MediaContent) State() MediaState {
	if c == nil {
		return MediaState{}
	}
	return c.state
}

// Path is the picture the body shows. A relocate updates it.
func (c *MediaContent) Path() string {
	return c.State().Path()
}

// HasImage reports whether the document has a picture to show or to wait for.
func (c *MediaContent) HasImage() bool { return c.State().HasImage() }

// Relocate reopens the picture at a moved path. A rename or a folder move
// changes where the file lives, not what the document is; the page has no
// zoom or pan state to carry.
func (c *MediaContent) Relocate(path string) {
	if c == nil || c.closed || path == "" || c.state.Path() == path {
		return
	}
	c.state.Open(path, c.cache, c.files, c.imageLoaded)
}

func (c *MediaContent) Bind(controls hosting.Controls) { c.controls = controls }

func (c *MediaContent) Render() {
	if c == nil || c.closed {
		return
	}
	renderMedia(c.state.View(), c.options, c.callbacks)
}

func (c *MediaContent) Close() {
	if c == nil || c.closed {
		return
	}
	c.closed = true
	c.state.Close()
	if c.callbacks.OnClose != nil {
		c.callbacks.OnClose()
	}
}

func (c *MediaContent) Focused() {}
func (c *MediaContent) Blurred() {}

func (c *MediaContent) IsClosed() bool { return c == nil || c.closed }

// imageLoaded forwards the decode completion the picture reports. It runs on
// the loading worker, so the app's callback is the one that marshals to the
// UI thread.
func (c *MediaContent) imageLoaded() {
	if c == nil || c.callbacks.OnImageLoad == nil {
		return
	}
	c.callbacks.OnImageLoad()
}

var _ hosting.Content = (*MediaContent)(nil)
var _ hosting.Bindable = (*MediaContent)(nil)
var _ hosting.FocusLifecycle = (*MediaContent)(nil)
