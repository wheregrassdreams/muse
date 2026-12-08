package markdown

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/wheregrassdreams/tarn/platform"
	vaultfiles "github.com/wheregrassdreams/tarn/vault/files"
)

func fixtureImageCatalog(t *testing.T, root string) *vaultfiles.Catalog {
	t.Helper()
	source, err := platform.NewVaultIndexSource(root)
	if err != nil {
		t.Fatal(err)
	}
	catalog := vaultfiles.New(source)
	if err := catalog.Rebuild(); err != nil {
		t.Fatal(err)
	}
	return catalog
}

func markdownVaultFixtureRoot(t *testing.T) string {
	t.Helper()
	_, sourceFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve test source path")
	}
	for dir := filepath.Dir(sourceFile); ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return filepath.Join(dir, "testdata", "vault-fixture")
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not locate native module root")
		}
	}
}

func TestVaultFixtureImagesResolveAndDecode(t *testing.T) {
	root := markdownVaultFixtureRoot(t)
	base := filepath.Join(root, "Projects", "Atlas")
	localFiles := platform.NewLocalImageFiles()
	catalog := fixtureImageCatalog(t, root)
	cases := []struct {
		name, src, wantPath string
		minWidth, minHeight int
	}{
		{"WebP", "../../Attachments/landscape.webp", filepath.Join(root, "Attachments", "landscape.webp"), 640, 459},
		{"PNG relative", "../../Attachments/diagram.png", filepath.Join(root, "Attachments", "diagram.png"), 685, 510},
		{"JPEG vault-root", "Attachments/photo.jpg", filepath.Join(root, "Attachments", "photo.jpg"), 4096, 2304},
		{"GIF bare attachment", "animation.gif", filepath.Join(root, "Attachments", "animation.gif"), 82, 82},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resolved := ResolveImageSourceWithLocalFilesAndLookup(tc.src, base, root, localFiles, catalog.FindImage)
			if resolved != tc.wantPath {
				t.Fatalf("ResolveImageSource(%q) = %q, want %q", tc.src, resolved, tc.wantPath)
			}
			bmp := LoadImageWithLocalFiles(resolved, "", localFiles, nil, nil)
			if bmp == nil {
				t.Fatalf("image did not decode: %s", resolved)
			}
			w, h := bmp.Size()
			if int(w) < tc.minWidth || int(h) < tc.minHeight {
				t.Fatalf("decoded size = %dx%d, want at least %dx%d", w, h, tc.minWidth, tc.minHeight)
			}
		})
	}
}

func TestResolveImageSourceWithSharedLookup(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "Notes")
	assets := filepath.Join(root, "Attachments")
	for _, dir := range []string{base, assets} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	image := filepath.Join(assets, "shared.png")
	if err := os.WriteFile(image, []byte("catalog metadata only"), 0o600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	lookup := func(name string) string {
		calls++
		if name == "shared.png" {
			return image
		}
		return ""
	}
	if got := ResolveImageSourceWithLocalFilesAndLookup("shared.png", base, root, platform.NewLocalImageFiles(), lookup); got != image {
		t.Fatalf("resolved = %q, want %q", got, image)
	}
	if calls != 1 {
		t.Fatalf("lookup calls = %d, want 1", calls)
	}
	remote := "https://example.test/image.png"
	if got := ResolveImageSourceWithLocalFilesAndLookup(remote, base, root, platform.NewLocalImageFiles(), lookup); got != remote {
		t.Fatalf("remote = %q", got)
	}
	if calls != 1 {
		t.Fatalf("remote invoked lookup: calls=%d", calls)
	}
	outside := filepath.Join(t.TempDir(), "outside.png")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := ResolveImageSourceWithLocalFilesAndLookup("outside.png", base, root, platform.NewLocalImageFiles(), func(string) string { return outside }); got == outside {
		t.Fatalf("outside resolver escaped root: %q", got)
	}
}

func TestVaultFixtureBareDuplicateAttachmentHasStableResolution(t *testing.T) {
	root := markdownVaultFixtureRoot(t)
	base := filepath.Join(root, "Journal")
	want := filepath.Join(root, "Assets", "diagram.png")
	localFiles := platform.NewLocalImageFiles()
	catalog := fixtureImageCatalog(t, root)
	for attempt := 0; attempt < 3; attempt++ {
		if got := ResolveImageSourceWithLocalFilesAndLookup("diagram.png", base, root, localFiles, catalog.FindImage); got != want {
			t.Fatalf("duplicate bare attachment resolution = %q, want deterministic %q", got, want)
		}
	}
}

func TestImageResolutionCannotEscapeVaultRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "vault")
	base := filepath.Join(root, "Notes")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(parent, "outside.png")
	if err := os.WriteFile(outside, []byte("not an image"), 0o600); err != nil {
		t.Fatal(err)
	}
	localFiles := platform.NewLocalImageFiles()
	if got := ResolveImageSourceWithLocalFilesAndLookup("../../outside.png", base, root, localFiles, nil); got != "" {
		t.Fatalf("outside relative path resolved to %q", got)
	}
	link := filepath.Join(root, "linked-outside.png")
	if err := os.Symlink(outside, link); err == nil {
		if got := ResolveImageSourceWithLocalFilesAndLookup("linked-outside.png", root, root, localFiles, nil); got != "" {
			t.Fatalf("symlink to outside file resolved to %q", got)
		}
	}
}

func TestImageResolutionKeepsMissingFallbackUnderTmpSymlinkRoot(t *testing.T) {
	root, err := os.MkdirTemp("/tmp", "muse-image-root-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	base := filepath.Join(root, "Notes")
	attachments := filepath.Join(root, "Attachments")
	for _, dir := range []string{base, attachments} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	fixtureRoot := markdownVaultFixtureRoot(t)
	image, err := os.ReadFile(filepath.Join(fixtureRoot, "Attachments", "photo.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(attachments, "fallback.jpg"), image, 0o600); err != nil {
		t.Fatal(err)
	}

	localFiles := platform.NewLocalImageFiles()
	catalog := fixtureImageCatalog(t, root)
	got := ResolveImageSourceWithLocalFilesAndLookup("fallback.jpg", base, root, localFiles, catalog.FindImage)
	want := filepath.Join(attachments, "fallback.jpg")
	if got != want {
		t.Fatalf("missing local image did not fall back to vault attachment: got %q, want %q", got, want)
	}
	if LoadImageWithLocalFiles(got, "", localFiles, nil, nil) == nil {
		t.Fatal("resolved JPEG fallback did not decode")
	}
}

func TestVaultFixtureGalleryRendersKnownAndMissingAssets(t *testing.T) {
	root := markdownVaultFixtureRoot(t)
	source, err := os.ReadFile(filepath.Join(root, "Home.md"))
	if err != nil {
		t.Fatal(err)
	}
	doc := Parse(string(source))
	localFiles := platform.NewLocalImageFiles()
	catalog := fixtureImageCatalog(t, root)
	images := 0
	for _, block := range doc.Blocks {
		if block.Kind != Image {
			continue
		}
		images++
		resolved := ResolveImageSourceWithLocalFilesAndLookup(block.Src, root, root, localFiles, catalog.FindImage)
		if strings.Contains(block.Src, "not-present") {
			if LoadImageWithLocalFiles(resolved, "", localFiles, nil, nil) != nil {
				t.Errorf("missing fixture image unexpectedly loaded: %s", block.Src)
			}
			if got := MissingImageMessage(block.Src); !strings.Contains(got, block.Src) {
				t.Errorf("missing image status %q does not name source %q", got, block.Src)
			}
			continue
		}
		if LoadImageWithLocalFiles(resolved, "", localFiles, nil, nil) == nil {
			t.Errorf("gallery image %q failed to render from %q", block.Src, resolved)
		}
	}
	if images != 7 {
		t.Fatalf("parsed Home gallery has %d images, want 7", images)
	}
}
