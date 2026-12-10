package shell

// TestMediaPageShots renders the media page's pass for the visual log: a note
// and a picture side by side (one chrome, one column, one metadata line), the
// properties sheet over each, and the preview overlay open on the picture.
// Each appearance gets a fresh app, so an earlier split pane cannot leave a
// stale surface under the next frame. Like TestShots it is inert without
// TARN_SHOT_DIR; the frames land at 2×.

import (
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/platform"
)

func TestMediaPageShots(t *testing.T) {
	dir := os.Getenv("TARN_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_SHOT_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	shot := func(t *testing.T, tt *ui.Tester, name string) {
		t.Helper()
		img := tt.Image()
		if img == nil {
			t.Fatalf("%s: the tester drew no image", name)
		}
		writeShot(t, dir, name, shotBackground(img))
	}
	shotCrop := func(t *testing.T, tt *ui.Tester, name string, rect image.Rectangle) {
		t.Helper()
		img := tt.Image()
		if img == nil {
			t.Fatalf("%s: the tester drew no image", name)
		}
		crop := rect.Intersect(img.Bounds())
		region := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
		draw.Draw(region, region.Bounds(), shotBackground(img), crop.Min, draw.Src)
		writeShot(t, dir, name, region)
	}

	for _, appearance := range []struct {
		name string
		dark bool
	}{{"dark", true}, {"light", false}} {
		t.Run(appearance.name, func(t *testing.T) {
			a, tt, notePath, picturePath := newMediaShotApp(t)
			setTheme := func(dark bool) {
				if dark {
					a.setThemeMode(themeDark)
				} else {
					a.setThemeMode(themeLight)
				}
				tt.SetDark(dark)
				tt.Frame()
				tt.Frame()
			}
			settle := func(n int) {
				for range n {
					tt.Frame()
				}
			}
			setTheme(appearance.dark)

			// The properties sheet over the note.
			a.features.properties.Open()
			settle(3)
			tt.Move(4, 4)
			tt.Frame()
			shot(t, tt, "media-note-properties-"+appearance.name)
			a.features.properties.Close()
			settle(2)

			// The properties sheet over the picture.
			a.openImageInTab(picturePath)
			settle(2)
			tt.Advance(time.Second)
			settle(4)
			a.features.properties.Open()
			settle(3)
			tt.Move(4, 4)
			tt.Frame()
			shot(t, tt, "media-picture-properties-"+appearance.name)
			shotCrop(t, tt, "media-picture-properties-"+appearance.name+"-pane",
				image.Rect(1030*shotScale, 28*shotScale, 1400*shotScale, 900*shotScale))
			a.features.properties.Close()
			settle(2)

			// The overlay, over the single media page: all the view controls
			// live here and nowhere else.
			a.openImagePreview(picturePath)
			settle(4)
			tt.Move(4, 4)
			tt.Frame()
			shot(t, tt, "media-overlay-"+appearance.name)
			a.closeImagePreview()
			settle(3)

			// The two pages side by side, note focused. The note tab is the one
			// that owns the split; the picture pane shows its own media line.
			a.openNoteInTab(notePath)
			settle(2)
			tt.Advance(time.Second)
			settle(3)
			openSplitPane(t, a, tt, picturePath)
			settle(2)
			tt.Advance(time.Second)
			settle(4)
			tt.Move(4, 4)
			tt.Frame()
			shot(t, tt, "media-beside-note-"+appearance.name)
			shotCrop(t, tt, "media-beside-note-"+appearance.name+"-pages",
				image.Rect(268*shotScale, 28*shotScale, 1400*shotScale, 760*shotScale))
		})
	}
}

// newMediaShotApp builds one vault and one window for an appearance. It hands
// the image capabilities to NewWithDependencies rather than setDependencies:
// the preview overlay is built with the app and would otherwise be unable to
// decode the picture.
func newMediaShotApp(t *testing.T) (*App, *ui.Tester, string, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "vault")
	if err := os.MkdirAll(filepath.Join(root, "Attachments"), 0o755); err != nil {
		t.Fatal(err)
	}
	picture, err := os.ReadFile("../../testdata/vault-fixture/Attachments/landscape.webp")
	if err != nil {
		t.Fatal(err)
	}
	picturePath := filepath.Join(root, "Attachments/landscape.webp")
	if err := os.WriteFile(picturePath, picture, 0o644); err != nil {
		t.Fatal(err)
	}
	notePath := filepath.Join(root, "Home.md")
	if err := os.WriteFile(notePath, []byte("---\ntype: project\ntags: [design]\n---\n# Home\n\nA note beside the picture.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Ref one.md", "Ref two.md"} {
		body := "![[Attachments/landscape.webp]]\n\n[[Home]]\n"
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	t.Setenv("TARN_CACHE_DIR", t.TempDir())
	cache, err := platform.NewImageCacheStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := NewWithDependencies(Dependencies{
		Configuration:    platform.NewConfigStore(),
		DocumentMetadata: platform.NewFileMetadataReader(),
		ImageCacheStore:  cache,
		ImageLocalFiles:  platform.NewLocalImageFiles(),
	})
	configureVaultPorts(t, a)
	withDocumentPorts(t, a)
	a.setWorkspace(root)
	a.requestOpen(notePath)
	t.Cleanup(func() {
		if a.workspace.vault != nil {
			_ = a.workspace.vault.Close()
		}
	})

	tt := ui.NewTesterWith(a.View, 1400, 900, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.SetScale(2)
	deadline := time.Now().Add(30 * time.Second)
	for {
		tt.Frame()
		if a.workspace.vault != nil && a.workspace.vaultSnapshot.Ready &&
			(a.workspace.vaultSnapshot.SearchAvailable || a.workspace.vaultSnapshot.Search.Error != "") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("vault did not become ready: %+v", a.workspace.vaultSnapshot)
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	return a, tt, notePath, picturePath
}
