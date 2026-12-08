package nativeui

import (
	"testing"

	linkpreview "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/linkpreview"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/imagebitmap"
)

// TestAssistantAndHoverCardDecodeImagesAtTheirDrawWidth pins the two surfaces
// that used to pass no ImageTargetWidth: the assistant's chat body and the
// hover card's body both decoded at source resolution while drawing in a
// much narrower box.
func TestAssistantAndHoverCardDecodeImagesAtTheirDrawWidth(t *testing.T) {
	app := &App{}
	for _, width := range []float32{320, 500, 700} {
		opts := assistantMarkdownOptions(app, width)
		if opts.ContentWidth != width {
			t.Fatalf("assistant content width is %v, want %v", opts.ContentWidth, width)
		}
		if want := imagebitmap.TargetWidth(width); opts.ImageTargetWidth != want {
			t.Fatalf("assistant %v-DIP body decodes at %d, want %d", width, opts.ImageTargetWidth, want)
		}
	}

	opts := app.linkPreviewPorts().MarkdownOptions(linkpreview.NoteTarget{})
	if opts.ContentWidth != 346 {
		t.Fatalf("hover card content width is %v, want 346", opts.ContentWidth)
	}
	if want := imagebitmap.TargetWidth(opts.ContentWidth); opts.ImageTargetWidth != want {
		t.Fatalf("hover card body decodes at %d, want its %v-DIP box's %d", opts.ImageTargetWidth, opts.ContentWidth, want)
	}
}
