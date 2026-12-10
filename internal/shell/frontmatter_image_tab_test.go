package shell

import (
	"encoding/base64"
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestFM002 pins bug fm-002: the note editor's HideFrontmatter is recomputed
// from "is an image document open anywhere", so while an image is on screen
// the note behind it is configured as if it had no frontmatter, and closing
// the image does not configure the note again.
func TestFM002ImageDocumentClearsTheNotesHiddenFrontmatter(t *testing.T) {
	const src = "---\naliases:\n  - Atlas Overview\n---\n# Atlas Overview\n\nBody.\n"
	a, tt, path := runtimeFixtureWithNotes(t, map[string]string{"second.md": src})
	second := filepath.Join(filepath.Dir(path), "second.md")
	a.openPathNow(second)
	tt.Frame()
	tt.Frame()

	hideFrontmatter := func() bool {
		commands := a.noteEditor()
		if commands == nil || commands.PresentationCommands() == nil {
			t.Fatal("no live note editor")
		}
		return commands.PresentationCommands().Settings().HideFrontmatter
	}
	if !hideFrontmatter() {
		t.Fatal("fixture: the frontmatter note did not start hidden")
	}

	image := filepath.Join(filepath.Dir(path), "picture.png")
	if err := os.WriteFile(image, []byte("\x89PNG\r\n\x1a\nnot really an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.openImageDocument(image, false)
	tt.Frame()
	// The vault index refresh does this on every snapshot (nativeui/view.go:374,
	// app.go:2442); the note behind the image is the one configured.
	a.configureActiveNote(0)
	tt.Frame()
	a.surfaces.imageDocument.Close()
	tt.Frame()
	tt.Frame()

	if !hideFrontmatter() {
		t.Fatalf("bug fm-002: after an image document was opened and closed, the note's HideFrontmatter is false, so its YAML is painted as body text")
	}
}

// The note keeps its frontmatter hidden whichever way the picture is opened —
// the shipped image tab (openNoteInTab routes a picture there) and the
// assistant's focused-pane viewer — and whichever order the two are opened in.
func TestFM002HideSurvivesTheImageInBothOrders(t *testing.T) {
	const src = "---\naliases:\n  - Atlas Overview\n---\n# Atlas Overview\n\nBody.\n"
	imageBytes, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatal(err)
	}
	closeImageTab := func(t *testing.T, a *App, tt *ui.Tester, image string) {
		t.Helper()
		tabID, _, ok := a.tabForPath(image)
		if !ok {
			t.Fatalf("no image tab for %s", image)
		}
		a.closeTab(tabID)
		tt.Frame()
		tt.Frame()
	}
	for _, scenario := range []struct {
		name  string
		setup func(t *testing.T, a *App, tt *ui.Tester, note, image string)
	}{
		{
			name: "note then image tab",
			setup: func(t *testing.T, a *App, tt *ui.Tester, note, image string) {
				a.openPathNow(note)
				tt.Frame()
				a.openNoteInTab(image)
				tt.Frame()
				closeImageTab(t, a, tt, image)
			},
		},
		{
			name: "image tab between two notes",
			setup: func(t *testing.T, a *App, tt *ui.Tester, note, image string) {
				// A note first, so the scratch pane is not promoted; the image
				// then gets its own tab, and another note is opened beside it.
				a.openPathNow(note)
				tt.Frame()
				a.openNoteInTab(image)
				tt.Frame()
				a.openNoteInTab(note)
				tt.Frame()
				closeImageTab(t, a, tt, image)
			},
		},
		{
			name: "image tab then the note that already had a tab",
			setup: func(t *testing.T, a *App, tt *ui.Tester, note, image string) {
				a.openPathNow(note)
				tt.Frame()
				a.openNoteInTab(image)
				tt.Frame()
				// The note is clicked while the image tab is active: its tab
				// already exists, so this is the activation early return.
				a.openNoteInTab(note)
				tt.Frame()
				closeImageTab(t, a, tt, image)
			},
		},
		{
			name: "note then the focused-pane viewer",
			setup: func(t *testing.T, a *App, tt *ui.Tester, note, image string) {
				a.openPathNow(note)
				tt.Frame()
				a.openImageDocument(image, true)
				tt.Frame()
				a.configureActiveNote(0)
				a.surfaces.imageDocument.Close()
				tt.Frame()
			},
		},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			a, tt, path := runtimeFixtureWithNotes(t, map[string]string{"second.md": src})
			note := filepath.Join(filepath.Dir(path), "second.md")
			image := filepath.Join(filepath.Dir(path), "pixel.png")
			if err := os.WriteFile(image, imageBytes, 0o644); err != nil {
				t.Fatal(err)
			}
			scenario.setup(t, a, tt, note, image)
			tt.Frame()
			commands := a.noteEditor()
			if commands == nil || commands.PresentationCommands() == nil {
				t.Fatal("no live note editor")
			}
			if !commands.PresentationCommands().Settings().HideFrontmatter {
				t.Fatalf("the note's frontmatter became visible after the image sequence")
			}
		})
	}
}

// The reported leak, as a page: the same note before and after an image tab is
// opened and closed renders pixel for pixel the same page.
func TestFM002PageIsIdenticalBeforeAndAfterAnImageTab(t *testing.T) {
	const src = "---\naliases:\n  - Atlas Overview\n---\n# Atlas Overview\n\nBody.\n"
	imageBytes, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatal(err)
	}
	a, tt, path := runtimeFixtureWithNotes(t, map[string]string{"second.md": src})
	note := filepath.Join(filepath.Dir(path), "second.md")
	image := filepath.Join(filepath.Dir(path), "pixel.png")
	if err := os.WriteFile(image, imageBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	a.openPathNow(note)
	tt.Frame()
	tt.Frame()
	before := copyPixels(tt.Image())

	a.openNoteInTab(image)
	tt.Frame()
	tt.Frame()
	tabID, _, ok := a.tabForPath(image)
	if !ok {
		t.Fatal("no image tab")
	}
	a.closeTab(tabID)
	a.openNoteInTab(note)
	for range 4 {
		tt.Frame()
	}
	// The tab strip above the page (y < 60) is window chrome: closing a tab
	// animates it there and that is not the note. Everything the document
	// paints is compared.
	const pageTop = 60
	if x0, y0, x1, y1, n, ok := pixelDifference(before, tt.Image(), pageTop); ok {
		t.Fatalf("the note's page changed after an image tab was opened and closed: %d pixels in %d,%d..%d,%d", n, x0, y0, x1, y1)
	}
}

// copyPixels snapshots a frame so a later frame can be compared with it.
func copyPixels(img *image.RGBA) *image.RGBA {
	return &image.RGBA{Pix: append([]byte(nil), img.Pix...), Stride: img.Stride, Rect: img.Rect}
}

// pixelDifference reports the bounding box and count of the pixels two frames
// disagree on.
func pixelDifference(a *image.RGBA, b image.Image, minY int) (x0, y0, x1, y1, n int, differ bool) {
	if a.Bounds() != b.Bounds() {
		return 0, 0, 0, 0, -1, true
	}
	bb := b.Bounds()
	x1, y1 = -1, -1
	for y := max(bb.Min.Y, minY); y < bb.Max.Y; y++ {
		for x := bb.Min.X; x < bb.Max.X; x++ {
			cr, cg, cb, ca := b.At(x, y).RGBA()
			i := a.PixOffset(x, y)
			if a.Pix[i] != uint8(cr>>8) || a.Pix[i+1] != uint8(cg>>8) || a.Pix[i+2] != uint8(cb>>8) || a.Pix[i+3] != uint8(ca>>8) {
				n++
				if x1 < 0 || x < x0 {
					x0 = x
				}
				if y1 < 0 || y < y0 {
					y0 = y
				}
				if x > x1 {
					x1 = x
				}
				if y > y1 {
					y1 = y
				}
			}
		}
	}
	return x0, y0, x1, y1, n, n > 0
}
