package shell

import (
	"testing"

	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
)

// The image pane's decode runs off the frame. The media body it is built with
// must carry the callback that asks for the frame which leaves Loading; a body
// without it (the image tab before this) stayed on the loading label.
func TestImagePaneRequestsAFrameWhenThePictureLoads(t *testing.T) {
	a := New()
	callbacks := a.imageMediaCallbacks("editor-1", func() *noteeditor.MediaContent { return nil })
	if callbacks.OnImageLoad == nil {
		t.Fatal("the media page surface has no OnImageLoad callback")
	}
	// Calling it must be safe and must request a frame without a live window.
	before := a.workspaceRev.Peek()
	callbacks.OnImageLoad()
	if got := a.workspaceRev.Peek(); got == before {
		t.Fatal("the load callback did not request a frame, so the page would stay on Loading")
	}
}
