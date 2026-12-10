package shell

// TestThumbnailShots renders the sidebar and the tab strip with picture
// thumbnails in the icon slots, and again with the loader held so the fallback
// icons show, so the two states can be looked at side by side. Inert without
// TARN_SHOT_DIR, like TestShots.

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/image/thumbnail"
)

func thumbnailShotImage(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// sunset is a wide, warm picture: a blue-to-orange field with a pale sun, so
// the 14 DIP crop still has two readable colours and one bright spot.
func sunset() image.Image {
	w, h := 360, 240
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			k := float64(y) / float64(h-1)
			r := uint8(40 + 200*k)
			g := uint8(70 + 80*k)
			b := uint8(150 - 110*k)
			img.SetRGBA(x, y, color.RGBA{r, g, b, 255})
		}
	}
	cx, cy, radius := 250, 165, 52
	for y := cy - radius; y <= cy+radius; y++ {
		for x := cx - radius; x <= cx+radius; x++ {
			dx, dy := x-cx, y-cy
			if dx*dx+dy*dy <= radius*radius {
				img.SetRGBA(x, y, color.RGBA{255, 236, 170, 255})
			}
		}
	}
	return img
}

// portrait is a tall picture of three vertical bands, with a dark green frame
// around a cream centre: a crop of the centre reads as an inset picture.
func portrait() image.Image {
	w, h := 160, 400
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{30, 92, 62, 255}
			switch {
			case x > 38 && x < w-38 && y > 40 && y < h-40:
				c = color.RGBA{236, 214, 160, 255}
			case x >= 60 && x < 100:
				c = color.RGBA{190, 80, 40, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// target is a square picture of concentric rings: the shape a thumbnail has to
// keep legible when it is only 28 device pixels across.
func target() image.Image {
	const w, h = 300, 300
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			dx, dy := x-w/2, y-h/2
			d := dx*dx + dy*dy
			c := color.RGBA{214, 48, 42, 255}
			switch {
			case d < 120*120 && d >= 90*90:
				c = color.RGBA{248, 242, 232, 255}
			case d < 60*60 && d >= 30*30:
				c = color.RGBA{248, 242, 232, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func cropShot(t *testing.T, dir, name string, img *image.RGBA, x, y, w, h int) {
	t.Helper()
	b := img.Bounds()
	r := image.Rect(x, y, x+w, y+h).Intersect(b)
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Bounds(), img, r.Min, draw.Src)
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, out); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestThumbnailShots(t *testing.T) {
	dir := os.Getenv("TARN_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_SHOT_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	root := filepath.Join(t.TempDir(), "vault")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	thumbnailShotImage(t, filepath.Join(root, "Sunset.png"), sunset())
	thumbnailShotImage(t, filepath.Join(root, "Portrait.png"), portrait())
	thumbnailShotImage(t, filepath.Join(root, "Target.png"), target())
	if err := os.WriteFile(filepath.Join(root, "Notes.md"), []byte("# Notes\n\nAn ordinary note beside the pictures.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	t.Setenv("TARN_CACHE_DIR", t.TempDir())
	a := New()
	configureVaultPorts(t, a)
	withDocumentPorts(t, a)
	a.setWorkspace(root)
	a.requestOpen(filepath.Join(root, "Notes.md"))
	t.Cleanup(func() {
		if a.workspace.vault != nil {
			_ = a.workspace.vault.Close()
		}
	})

	tt := ui.NewTesterWith(a.View, shotWidth, shotHeight, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.SetScale(shotScale)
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
	notesPath := filepath.Join(root, "Notes.md")
	a.openNoteInTab(notesPath)
	// Pictures now open the way notes do: each one is a real tab whose pane
	// body is the image document, so the strip's thumbnail comes from the same
	// user path the sidebar rows use.
	imagePaths := make([]string, 0, 3)
	for _, name := range []string{"Sunset.png", "Portrait.png", "Target.png"} {
		path := filepath.Join(root, name)
		imagePaths = append(imagePaths, path)
		a.openNoteInTab(path)
	}
	notesTab, _, _ := a.tabForPath(notesPath)
	targetTab, _, _ := a.tabForPath(imagePaths[2])
	tt.SetFocused(false)

	// hold replaces the store with one whose decoder always fails, so the
	// next frames show exactly the icons the app drew before thumbnails. A
	// decode that cannot finish would hold the shared decode queue instead.
	hold := func() {
		a.storage.thumbnails = thumbnail.NewStore(thumbnail.Options{
			Files: a.storage.imageFiles,
			Decode: func(string, int) (image.Image, error) {
				return nil, errors.New("held")
			},
		})
	}

	shot := func(name string) *image.RGBA {
		t.Helper()
		img := tt.Image()
		if img == nil {
			t.Fatalf("%s: the tester drew no image", name)
		}
		img = shotBackground(img)
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		return img
	}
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
	// waitThumbs pumps frames until every picture has been decoded.
	waitThumbs := func() {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for {
			tt.Frame()
			if store := a.thumbnailStore(); store != nil && store.Stats().Ready >= 3 {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("thumbnails did not become ready: %+v", a.thumbnailStore().Stats())
			}
			time.Sleep(5 * time.Millisecond)
		}
	}

	setTheme(true)
	hold()
	tt.Frame()
	tt.Frame()
	fallbackDark := shot("thumbs-sidebar-dark-fallback")
	shot("thumbs-tabs-dark-fallback")

	a.storage.thumbnails = nil
	waitThumbs()
	tt.Frame()
	shot("thumbs-sidebar-dark")
	thumbsDark := shot("thumbs-tabs-dark")

	setTheme(false)
	hold()
	tt.Frame()
	tt.Frame()
	shot("thumbs-sidebar-light-fallback")

	a.storage.thumbnails = nil
	waitThumbs()
	tt.Frame()
	shot("thumbs-sidebar-light")
	thumbsLight := shot("thumbs-tabs-light")

	// The three states of an image pill: active, inactive, and still waiting
	// for its thumbnail. Each appearance is rendered at the shot's 2x, so the
	// leading icon and the pill's own treatment can be read side by side.
	var activeDark, inactiveDark, loadingDark, activeLight, inactiveLight, loadingLight *image.RGBA
	imageTabStates := func(dark bool, appearance string) {
		setTheme(dark)
		a.activateTab(notesTab)
		tt.Frame()
		tt.Frame()
		inactive := shot("image-tabs-inactive-" + appearance)
		a.activateTab(targetTab)
		tt.Frame()
		tt.Frame()
		active := shot("image-tabs-active-" + appearance)
		hold()
		tt.Frame()
		tt.Frame()
		loading := shot("image-tabs-loading-" + appearance)
		a.storage.thumbnails = nil
		waitThumbs()
		tt.Frame()
		switch appearance {
		case "dark":
			activeDark, inactiveDark, loadingDark = active, inactive, loading
		default:
			activeLight, inactiveLight, loadingLight = active, inactive, loading
		}
	}
	imageTabStates(true, "dark")
	imageTabStates(false, "light")

	// Crops at the shot's own 2x pixels: the sidebar rows and the tab pills,
	// where the question "does 14 DIP read as a picture?" is actually answered.
	cropShot(t, dir, "thumbs-crop-sidebar-dark", thumbsDark, 0, 560, 640, 520)
	cropShot(t, dir, "thumbs-crop-sidebar-light", thumbsLight, 0, 560, 640, 520)
	cropShot(t, dir, "thumbs-crop-tabs-dark", thumbsDark, 360, 40, 1500, 120)
	cropShot(t, dir, "thumbs-crop-tabs-light", thumbsLight, 360, 40, 1500, 120)
	cropShot(t, dir, "thumbs-crop-sidebar-dark-fallback", fallbackDark, 0, 560, 640, 520)
	imageTabCrops := []struct {
		name string
		img  *image.RGBA
	}{
		{"image-tabs-crop-active-dark", activeDark},
		{"image-tabs-crop-inactive-dark", inactiveDark},
		{"image-tabs-crop-loading-dark", loadingDark},
		{"image-tabs-crop-active-light", activeLight},
		{"image-tabs-crop-inactive-light", inactiveLight},
		{"image-tabs-crop-loading-light", loadingLight},
	}
	for _, crop := range imageTabCrops {
		cropShot(t, dir, crop.name, crop.img, 300, 20, 2500, 120)
	}
}
