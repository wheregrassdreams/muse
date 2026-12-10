package shell

// TestFrameInsetShots renders the scenes the frame-inset refactor is judged on:
// the tab strip outside the card, the home canvas, the sidebar/card seam, and
// the inspector, in both appearances and at 2x. It is inert without
// TARN_FRAME_INSET_DIR, like the other shot tests.
//
// The file deliberately uses only state and helpers that exist at the base
// commit, so copying it into a base checkout produces the "before" images from
// the same code that made the "after" ones.

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

const frameInsetShotRoot = "/tmp/muse-frame-inset-shots"

// frameInsetBody is long enough that the page and the inspector both have
// something to draw.
const frameInsetBody = "## The frame\n\n" +
	"The window's correction is one value, and every surface reads it.\n\n" +
	"- the band starts on the rim\n- the card starts on the band's floor\n" +
	"- the sidebar's identity row meets the document header\n"

func TestFrameInsetShots(t *testing.T) {
	dir := os.Getenv("TARN_FRAME_INSET_DIR")
	if dir == "" {
		t.Skip("TARN_FRAME_INSET_DIR is unset; frame-inset shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{true, false} {
		appearance := "light"
		if dark {
			appearance = "dark"
		}
		for _, scene := range []string{"editor-tabs-outside", "home-tabs-outside", "seam", "inspector-tabs-outside", "editor-tabs-inside", "flat-tabs-outside"} {
			scene, dark, appearance := scene, dark, appearance
			t.Run(scene+"-"+appearance, func(t *testing.T) {
				a, root := frameInsetApp(t, scene)
				captureFrameInset(t, dir, scene+"-"+appearance, a, dark, scene)
				_ = root
			})
		}
	}
}

func frameInsetApp(t *testing.T, scene string) (*App, string) {
	t.Helper()
	a, root := pageSurfaceVault(t, "frame-inset-"+scene, map[string]string{
		"Alpha.md": "# Alpha\n\n" + frameInsetBody,
		"Beta.md":  "# Beta\n\nA second note.\n",
	})
	a.panelState.tabsInside = false
	a.panelState.tabsForced = true
	switch scene {
	case "editor-tabs-outside", "seam", "inspector-tabs-outside", "flat-tabs-outside":
		a.openNoteInTab(filepath.Join(root, "Alpha.md"))
	}
	switch scene {
	case "editor-tabs-inside":
		a.panelState.tabsInside = true
	case "flat-tabs-outside":
		a.panelState.flat = true
		a.panelState.flatForced = true
	}
	if scene == "inspector-tabs-outside" {
		a.features.properties.Open()
	}
	return a, root
}

func captureFrameInset(t *testing.T, dir, name string, a *App, dark bool, scene string) {
	t.Helper()
	if dark {
		a.setThemeMode(themeDark)
	} else {
		a.setThemeMode(themeLight)
	}
	tt := ui.NewTesterWith(a.View, 1400, 900, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.SetScale(2)
	tt.SetFocused(false)
	tt.SetDark(dark)
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	img := tt.Image()
	if img == nil {
		t.Fatal("the tester drew no image")
	}
	composed := shotBackground(img)
	writeShot(t, dir, name, composed)
	if scene == "seam" {
		// The sidebar's rows, the seam and the card's left edge, at 2x.
		crop := image.Rect(200*2, 40*2, 340*2, 500*2).Intersect(composed.Bounds())
		region := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
		for y := 0; y < crop.Dy(); y++ {
			copy(region.Pix[y*region.Stride:y*region.Stride+crop.Dx()*4],
				composed.Pix[(crop.Min.Y+y)*composed.Stride+crop.Min.X*4:])
		}
		writeShot(t, dir, name+"-crop", region)
	}
}
