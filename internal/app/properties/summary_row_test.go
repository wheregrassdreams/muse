package properties

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

// summaryRow runs the metadata row inset from the window's own edge, as it
// sits under the chrome, and returns its box.
func summaryRow(t *testing.T, model ViewModel, dispatch func(Action)) (*ui.Tester, ui.Handle, *ui.Rect) {
	t.Helper()
	var row ui.Handle
	var rect ui.Rect
	tester := ui.NewTester(func(c *ui.Context) {
		rect = row.Bounds(c)
		ui.Column(c).Fill().Padding(20, 0).Children(func() {
			ui.Column(c).Bind(&row).Children(func() {
				renderMetadataHeader(c, &state{}, model, dispatch)
			})
		})
	}, 760, 120)
	tester.Frame()
	tester.Frame()
	return tester, row, &rect
}

// TestMetadataRowIsCompactWithClickableControls: the row is 24 DIP of quiet
// 13 DIP text, while its controls keep a 30 DIP hit area so they stay easy
// to click.
func TestMetadataRowIsCompactWithClickableControls(t *testing.T) {
	model := ViewModel{
		DocumentType:  "Project",
		BacklinkCount: 2,
		Summary:       []Field{{Key: "status", Label: "Status", DisplayValue: "Active", Editable: true}},
	}
	tester, _, rect := summaryRow(t, model, func(Action) {})
	if rect.H != MetadataRowHeight {
		t.Fatalf("metadata row is %.1f high, want %v", rect.H, MetadataRowHeight)
	}
	for _, label := range []string{i18n.PropertyViewBacklinks(), i18n.PropertyEditLabel("status")} {
		box, ok := tester.Find(label)
		if !ok {
			t.Fatalf("%q is missing; texts=%v", label, tester.Texts())
		}
		if box.H < metadataHitHeight {
			t.Fatalf("%q hit area is %.1f high, want at least %v", label, box.H, metadataHitHeight)
		}
	}
}

// TestMetadataRowHitAreaGrowsPastTheRow: clicking just above or below the
// 24 DIP row still reaches the backlink button, because the hit area, not the
// row's whitespace, is what grew.
func TestMetadataRowHitAreaGrowsPastTheRow(t *testing.T) {
	var actions []Action
	model := ViewModel{DocumentType: "Project", BacklinkCount: 2}
	tester, _, rect := summaryRow(t, model, func(action Action) { actions = append(actions, action) })
	back, ok := tester.Find(i18n.PropertyViewBacklinks())
	if !ok {
		t.Fatalf("the backlink button is missing; texts=%v", tester.Texts())
	}
	x := back.X + back.W/2
	center := rect.Y + rect.H/2
	for _, y := range []float32{center - 14, center, center + 14} {
		actions = nil
		tester.ClickAt(x, y)
		if len(actions) != 1 || actions[0].Kind != OpenBacklinks {
			t.Fatalf("click at %.1f (row %.1f..%.1f) = %+v, want OpenBacklinks", y, rect.Y, rect.Y+rect.H, actions)
		}
	}
}

// TestNoMetadataDrawsNoRow: a note with no type, backlinks or summary has no
// row, so the page rises to its inset rather than reserving an empty line.
func TestNoMetadataDrawsNoRow(t *testing.T) {
	host := NewHost(Ports{
		Project: func(map[string]FieldPreference) Projection {
			return Projection{Markdown: true}
		},
	})
	var row ui.Handle
	var rect ui.Rect
	tester := ui.NewTester(func(c *ui.Context) {
		rect = row.Bounds(c)
		ui.Column(c).Fill().Padding(20, 0).Children(func() {
			ui.Column(c).Bind(&row).Children(func() { host.RenderSummary(c) })
		})
	}, 760, 120)
	tester.Frame()
	tester.Frame()
	if rect.H != 0 {
		t.Fatalf("an empty projection drew a %.1f high row", rect.H)
	}
	if len(tester.Texts()) != 0 {
		t.Fatalf("an empty projection drew text: %v", tester.Texts())
	}
}
