package markdown

import (
	"image"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/nativeui/internal/scrollcheck"
)

// TestViewDrawsNoBarOfItsOwn: a markdown page still scrolls with the wheel,
// but the shared view draws no bar. The card that shows it as a page owns the
// one indicator, so a preview never paints two.
func TestViewDrawsNoBarOfItsOwn(t *testing.T) {
	source := "# Long note\n\n" + strings.Repeat(
		"A paragraph long enough to fill a line of the page at this width.\n\n", 80)
	doc := Parse(source)
	tt := ui.NewTester(func(c *ui.Context) {
		View(c, doc, Options{}).Height(400)
	}, 600, 420)

	// The list's trailing 12 DIP is where the toolkit's hover bar would sit.
	scrollcheck.Quiet(t, tt, ui.Point{X: 300, Y: 200}, image.Rect(588, 60, 598, 360), nil)
}
