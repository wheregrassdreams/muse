package nativeui

// TestImageChromeShots renders the picture page for the visual-consistency
// case study: both appearances at rest, one control hovered, both zoom limits
// with their spent controls, and the picture page beside a note page so the
// two metadata lines can be compared in one frame.
//
// Like TestShots it is inert without MUSE_SHOT_DIR, which keeps an ordinary
// suite from writing files; the pictures land at 2× so a 16 DIP glyph is
// readable in the sheet.

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"muse/locales"
)

func TestImageChromeShots(t *testing.T) {
	dir := os.Getenv("MUSE_SHOT_DIR")
	if dir == "" {
		t.Skip("MUSE_SHOT_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "vault")
	if err := os.MkdirAll(filepath.Join(root, "Attachments"), 0o755); err != nil {
		t.Fatal(err)
	}
	picture, err := os.ReadFile("../testdata/vault-fixture/Attachments/landscape.webp")
	if err != nil {
		t.Fatal(err)
	}
	picturePath := filepath.Join(root, "Attachments/landscape.webp")
	if err := os.WriteFile(picturePath, picture, 0o644); err != nil {
		t.Fatal(err)
	}
	notePath := filepath.Join(root, "Home.md")
	if err := os.WriteFile(notePath, []byte("---\ntype: project\n---\n# Home\n\nA note beside the picture.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Two notes refer to both documents, so the note page and the picture page
	// each show two backlinks — one count, one component, two pages.
	for _, name := range []string{"Ref one.md", "Ref two.md"} {
		body := "![[Attachments/landscape.webp]]\n\n[[Home]]\n"
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("MUSE_CONFIG_DIR", t.TempDir())
	t.Setenv("MUSE_CACHE_DIR", t.TempDir())
	a := New()
	configureVaultPorts(t, a)
	withDocumentPorts(t, a)
	a.setWorkspace(root)
	a.requestOpen(notePath)
	t.Cleanup(func() {
		if a.vault != nil {
			_ = a.vault.Close()
		}
	})

	tt := ui.NewTesterWith(a.View, 1400, 900, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.SetScale(2)
	deadline := time.Now().Add(30 * time.Second)
	for {
		tt.Frame()
		if a.vault != nil && a.vaultSnapshot.Ready &&
			(a.vaultSnapshot.SearchAvailable || a.vaultSnapshot.Search.Error != "") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("vault did not become ready: %+v", a.vaultSnapshot)
		}
		time.Sleep(10 * time.Millisecond)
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
	shot := func(name string) {
		t.Helper()
		img := tt.Image()
		if img == nil {
			t.Fatalf("%s: the tester drew no image", name)
		}
		writeShot(t, dir, name, shotBackground(img))
	}
	// shotBand crops the page's chrome band at 2×, where a 16 DIP glyph and a
	// 2 DIP gap are large enough to judge.
	shotBand := func(name string) {
		t.Helper()
		img := tt.Image()
		if img == nil {
			t.Fatalf("%s: the tester drew no image", name)
		}
		crop := image.Rect(240*shotScale, 70*shotScale, 1400*shotScale, 125*shotScale).Intersect(img.Bounds())
		band := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
		copyBand(band, img, crop.Min)
		writeShot(t, dir, name, band)
	}
	settle := func(n int) {
		for range n {
			tt.Frame()
		}
	}
	resetView := func() {
		if err := tt.Click(locales.ImageFitWindow()); err != nil {
			t.Fatalf("fit: %v", err)
		}
		settle(2)
		// The click leaves the pointer on the fit control; a rest shot is only
		// at rest with the pointer off the row.
		tt.Move(4, 4)
		tt.Frame()
	}
	zoomTo := func(label string, presses int) {
		for range presses {
			_ = tt.Click(label)
			tt.Frame()
		}
		settle(2)
	}

	a.openNoteInTab(notePath)
	settle(3)
	a.openImageInTab(picturePath)
	settle(3)
	tt.SetFocused(false)

	// At rest, then with one control under the pointer: the fill appears and
	// the glyph steps up, with no border and no resting fill.
	for _, appearance := range []struct {
		name string
		dark bool
	}{{"dark", true}, {"light", false}} {
		setTheme(appearance.dark)
		resetView()
		shot("image-rest-" + appearance.name)
		if appearance.name == "dark" {
			shotBand("image-rest-dark-band")
		}
		zoomIn, ok := tt.Find(locales.ImageZoomIn())
		if !ok {
			t.Fatalf("no zoom-in control")
		}
		tt.Move(zoomIn.X+zoomIn.W/2, zoomIn.Y+zoomIn.H/2)
		tt.Frame()
		shot("image-hover-" + appearance.name)
		tt.Move(4, 4)
		tt.Frame()
	}

	// The zoom limits: the control that cannot move further keeps its shape
	// and loses its ink.
	for _, appearance := range []struct {
		name string
		dark bool
	}{{"dark", true}, {"light", false}} {
		setTheme(appearance.dark)
		resetView()
		zoomTo(locales.ImageZoomOut(), 20)
		tt.Move(4, 4)
		tt.Frame()
		shot("image-zoom-min-" + appearance.name)
		resetView()
		zoomTo(locales.ImageZoomIn(), 20)
		tt.Move(4, 4)
		tt.Frame()
		shot("image-zoom-max-" + appearance.name)
	}

	// The two page chromes in one frame: the note on the left, the picture on
	// the right, each with its own metadata line and its own controls.
	for _, appearance := range []struct {
		name string
		dark bool
	}{{"dark", true}, {"light", false}} {
		setTheme(appearance.dark)
		a.openNoteInTab(notePath)
		settle(2)
		openSplitPane(t, a, tt, picturePath)
		settle(4)
		tt.Move(4, 4)
		tt.Frame()
		shot("image-beside-note-" + appearance.name)
	}
}

// copyPixels copies src's crop into dst at its origin, row by row, without
// resampling: a band shot is the window's own pixels.
func copyBand(dst *image.RGBA, src *image.RGBA, at image.Point) {
	b := dst.Bounds()
	for y := 0; y < b.Dy(); y++ {
		copy(dst.Pix[y*dst.Stride:(y+1)*dst.Stride], src.Pix[(at.Y+y)*src.Stride+at.X*4:(at.Y+y)*src.Stride+(at.X+b.Dx())*4])
	}
}
