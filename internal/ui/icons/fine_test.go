package icons

import (
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	iconlibrary "github.com/wheregrassdreams/tarn/internal/ui/iconlibrary"
)

// strokeWeight draws icon at four times its natural size and measures the
// coverage down the middle of a horizontal bar, in pixels: a 24-unit asset at
// 96 pixels makes one unit four, so the stroke's width is plain to see.
func strokeWeight(icon *ui.SVG) float64 {
	img := icon.Image(96, 96, color.Black)
	var covered int
	for y := 0; y < 96; y++ {
		covered += int(img.RGBAAt(48, y).A)
	}
	return float64(covered) / 255
}

func TestFineDrawsANarrowerStroke(t *testing.T) {
	regular, ok := Lookup("minus")
	if !ok {
		t.Fatal("minus is not in the catalog")
	}
	thick := strokeWeight(regular)
	thin := strokeWeight(Fine("minus"))
	if thin >= thick {
		t.Fatalf("Fine stroke = %.1f DIP, Lookup = %.1f DIP: want the fine one narrower", thin, thick)
	}
	// Lucide's 2 against Fine's 1.5: the bar loses a quarter of its weight.
	if ratio := thin / thick; math.Abs(ratio-0.75) > 0.05 {
		t.Fatalf("Fine stroke = %.1f DIP, %.0f%% of Lookup's %.1f DIP; want 75%%", thin, ratio*100, thick)
	}
}

func TestFineParsesEachIconOnce(t *testing.T) {
	first := Fine("x")
	if second := Fine("x"); second != first {
		t.Fatal("Fine parsed x twice; a frame must reuse the cached SVG")
	}
	if regular, _ := Lookup("x"); regular == first {
		t.Fatal("Fine returned Lookup's SVG; it must carry its own parsed stroke")
	}
}

// TestEveryCatalogAssetHasTheStrokeFineRewrites guards the string rewrite
// Fine relies on: a catalog update that changed the attribute would leave
// Fine silently as heavy as Lookup.
func TestEveryCatalogAssetHasTheStrokeFineRewrites(t *testing.T) {
	for _, icon := range iconlibrary.Catalog() {
		asset, ok := iconlibrary.Lookup(icon.ID)
		if !ok {
			continue // TestEveryBundledIconParses reports unreadable assets.
		}
		if !strings.Contains(asset.SVG, `stroke-width="2"`) {
			t.Errorf("icon %q has no stroke-width=\"2\" for Fine to rewrite", icon.ID)
		}
	}
}
