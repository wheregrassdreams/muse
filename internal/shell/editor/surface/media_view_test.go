package noteeditor

import (
	"testing"
)

// The media body has no document state to save and no caret to keep: closing
// it clears the picture, and closing twice reaches the app once. The picture
// state is the same type the page draws, so a zero value is a closed body.

func TestCloseClearsTheMediaDocument(t *testing.T) {
	state := MediaState{path: "diagram.png", open: true}
	state.Close()
	if state.IsOpen() || state.Path() != "" || state.HasImage() || state.View().Path != "" {
		t.Fatalf("close left media state: %+v", state)
	}
}

func TestMediaContentCloseIsIdempotent(t *testing.T) {
	closed := 0
	content := &MediaContent{
		state:     MediaState{path: "image.png", open: true},
		callbacks: MediaCallbacks{OnClose: func() { closed++ }},
	}
	content.Close()
	content.Close()
	if closed != 1 || !content.closed || content.state.IsOpen() || content.state.Path() != "" {
		t.Fatalf("content close count=%d closed=%v state=%+v", closed, content.closed, content.state)
	}
}

func TestMediaContentIgnoresAnEmptyPath(t *testing.T) {
	content, hasImage := NewMediaContent("", nil, nil, PageOptions{}, MediaCallbacks{})
	if hasImage || content.HasImage() || content.Path() != "" {
		t.Fatalf("an empty path opened a picture: hasImage=%v path=%q", hasImage, content.Path())
	}
	content.Close()
}
