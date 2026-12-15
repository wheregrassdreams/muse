package inline

import "testing"

// TestIsImageNameClassifiesEveryDrawableFormat pins the one extension list the
// parser and the hosts share, including the spellings a vault actually holds.
func TestIsImageNameClassifiesEveryDrawableFormat(t *testing.T) {
	cases := []struct {
		target string
		want   bool
	}{
		{"a.png", true}, {"a.PNG", true}, {"a.jpg", true}, {"a.jpeg", true},
		{"a.gif", true}, {"a.webp", true}, {"a.bmp", true},
		{"a.tif", true}, {"a.tiff", true}, {"a.ico", true},
		{"a.avif", true}, {"a.heic", true}, {"a.HEIF", true},
		{"diagram.svg", true},
		{"photo", false}, {"a.tiff2", false}, {"a.png#anchor", false},
		{"note.md", false}, {"board.canvas", false}, {"", false},
	}
	for _, tc := range cases {
		if got := IsImageName(tc.target); got != tc.want {
			t.Errorf("IsImageName(%q) = %v, want %v", tc.target, got, tc.want)
		}
	}
}

// TestImageExtensionsKeepTheFormatsTheAppAlreadyDrew guards against the union
// narrowing: each format either predicate drew before must still draw, and the
// two TIFF spellings must not disagree.
func TestImageExtensionsKeepTheFormatsTheAppAlreadyDrew(t *testing.T) {
	// The app viewer's old list plus the engine's old list, before they were
	// reconciled.
	legacy := []string{
		".png", ".jpg", ".jpeg", ".gif", ".bmp", ".webp", ".svg", ".avif", ".ico", ".tiff",
		".heic", ".heif",
	}
	for _, ext := range legacy {
		if !IsImageName("image" + ext) {
			t.Errorf("image%s stopped being an image", ext)
		}
	}
	if !IsImageName("image.tif") {
		t.Error("image.tif does not classify like image.tiff")
	}
	if len(ImageExtensions()) != len(imageExtensions) {
		t.Errorf("ImageExtensions = %v, want %d entries", ImageExtensions(), len(imageExtensions))
	}
}
