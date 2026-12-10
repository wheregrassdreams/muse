package shell

// TestRightToggleShots renders the inspector toggle's four states
// (closed/open × away/over) for both placements (title band, page header)
// in both appearances. Like TestShots it is inert without TARN_SHOT_DIR; the
// frames land at 2×.

import (
	"image"
	"image/draw"
	"os"
	"testing"
	"time"

	shellui "github.com/wheregrassdreams/tarn/internal/shell/workbench"
)

func TestRightToggleShots(t *testing.T) {
	dir := os.Getenv("TARN_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_SHOT_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	for _, placement := range []struct {
		name    string
		kind    shellui.InspectorTogglePlacement
		hoverX  float32 // DIP coordinates of the toggle's centre at 1400 wide
		hoverY  float32
		cropMin image.Point
		cropMax image.Point
	}{
		{"a", shellui.InspectorToggleTitleBand, 1400 - 26, 24, image.Point{1280, 0}, image.Point{1400, 100}},
		{"b", shellui.InspectorTogglePageHeader, 1400 - 90, 71, image.Point{1260, 40}, image.Point{1400, 110}},
	} {
		for _, appearance := range []struct {
			name string
			dark bool
		}{{"dark", true}, {"light", false}} {
			t.Run(placement.name+"-"+appearance.name, func(t *testing.T) {
				a, tt, _, _ := newMediaShotApp(t)
				t.Cleanup(func() {
					inspectorTogglePlacementOverride = nil
				})
				kind := placement.kind
				inspectorTogglePlacementOverride = &kind
				if appearance.dark {
					a.setThemeMode(themeDark)
				} else {
					a.setThemeMode(themeLight)
				}
				tt.SetDark(appearance.dark)
				tt.Frame()
				tt.Frame()

				// The note tab must be up for placement B: the header only
				// exists in card mode with a document open.
				tt.Advance(300 * time.Millisecond)
				tt.Frame()
				tt.Frame()

				crop := func(name string) {
					t.Helper()
					img := tt.Image()
					if img == nil {
						t.Fatalf("%s: the tester drew no image", name)
					}
					rect := image.Rect(placement.cropMin.X*shotScale, placement.cropMin.Y*shotScale,
						placement.cropMax.X*shotScale, placement.cropMax.Y*shotScale)
					region := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
					draw.Draw(region, region.Bounds(), shotBackground(img), rect.Min, draw.Src)
					writeShot(t, dir, name, region)
				}
				shot := func(name string) {
					t.Helper()
					img := tt.Image()
					if img == nil {
						t.Fatalf("%s: the tester drew no image", name)
					}
					writeShot(t, dir, name, shotBackground(img))
				}

				for _, open := range []struct {
					name   string
					toggle func()
				}{{"closed", a.features.properties.Close}, {"open", a.features.properties.Open}} {
					open.toggle()
					for i := 0; i < 3; i++ {
						tt.Frame()
					}
					tt.Move(4, 4)
					tt.Frame()
					shot("right-toggle-" + placement.name + "-" + appearance.name + "-" + open.name + "-away")
					crop("right-toggle-" + placement.name + "-" + appearance.name + "-" + open.name + "-away-band")
					tt.Move(placement.hoverX, placement.hoverY)
					tt.Frame()
					tt.Frame()
					shot("right-toggle-" + placement.name + "-" + appearance.name + "-" + open.name + "-over")
					crop("right-toggle-" + placement.name + "-" + appearance.name + "-" + open.name + "-over-band")
				}
				a.features.properties.Close()
			})
		}
	}
}
