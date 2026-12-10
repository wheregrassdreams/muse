package properties

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/i18n"
)

// TestMetadataLineKeepsTheNotesOrder: the line's facts are drawn in the order a
// note reads them — the type, its separator, then the backlink count. The image
// page mounts the same line, so it inherits the order with the ink and the type
// size.
func TestMetadataLineKeepsTheNotesOrder(t *testing.T) {
	model := ViewModel{DocumentType: "Project", BacklinkCount: 2}
	tester := ui.NewTester(func(c *ui.Context) {
		RenderMetadataLine(c, model, func(Action) {})
	}, 420, 60)
	tester.Frame()
	texts := tester.Texts()
	want := []string{"Project", "·", i18n.PropertyBacklinkCount(2)}
	at := 0
	for _, text := range texts {
		if at < len(want) && text == want[at] {
			at++
		}
	}
	if at != len(want) {
		t.Fatalf("the line reads %v, want %v in that order", texts, want)
	}
}
