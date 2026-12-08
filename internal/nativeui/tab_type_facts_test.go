package nativeui

import (
	"testing"

	doctypes "github.com/wheregrassdreams/tarn/document/types"
)

// TestTabTypeFactsFollowsTheTypesMediaAnswer pins the strip's type/image
// decision to Type.IsMedia. If the surface comparison came back — or an image
// path were special-cased again — a registered media type would still draw a
// text tab even though the composition root opens its media surface.
func TestTabTypeFactsFollowsTheTypesMediaAnswer(t *testing.T) {
	for _, ext := range doctypes.ImageExtensions() {
		typeID, isImage := tabTypeFacts("picture" + ext)
		if typeID != "media" || !isImage {
			t.Errorf("tabTypeFacts(picture%s) = (%q, %t), want (\"media\", true)", ext, typeID, isImage)
		}
	}
	if typeID, isImage := tabTypeFacts("note.md"); typeID != "markdown" || isImage {
		t.Errorf("tabTypeFacts(note.md) = (%q, %t), want (\"markdown\", false)", typeID, isImage)
	}
	if typeID, isImage := tabTypeFacts("archive.zip"); typeID != "" || isImage {
		t.Errorf("tabTypeFacts(archive.zip) = (%q, %t), want (\"\", false)", typeID, isImage)
	}
	if typeID, isImage := tabTypeFacts(""); typeID != "" || isImage {
		t.Errorf("tabTypeFacts(\"\") = (%q, %t), want (\"\", false)", typeID, isImage)
	}
}
