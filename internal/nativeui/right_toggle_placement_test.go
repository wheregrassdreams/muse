package nativeui

import (
	"testing"

	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/shell"
)

// TestInspectorTogglePlacementFlip: the one constant in view.go really moves
// the control. Placement A draws it in the title band (top 6); flipping to B
// removes it from the band and draws it in the document header's right
// cluster instead.
func TestInspectorTogglePlacementFlip(t *testing.T) {
	_, tt, _ := runtimeFixture(t)
	t.Cleanup(func() {
		inspectorTogglePlacementOverride = nil
	})

	kind := shell.InspectorTogglePageHeader
	inspectorTogglePlacementOverride = &kind
	if got := activeInspectorTogglePlacement(); got != shell.InspectorTogglePageHeader {
		t.Fatalf("override not read: placement = %v", got)
	}

	for i := 0; i < 6; i++ {
		tt.Frame()
	}
	if toggle, ok := tt.Find(i18n.PropertyPanelLabel()); !ok {
		t.Fatal("placement B: the header toggle is missing")
	} else if toggle.Y < 40 {
		t.Fatalf("placement B: toggle top = %.0f, want it in the document header below the band", toggle.Y)
	}

	kind = shell.InspectorToggleTitleBand
	inspectorTogglePlacementOverride = &kind
	tt.Frame()
	tt.Frame()
	toggle, ok := tt.Find(i18n.PropertyPanelLabel())
	if !ok {
		t.Fatal("placement A: the title-band toggle is missing")
	}
	if toggle.Y != 6 {
		t.Fatalf("placement A: toggle top = %.0f, want 6", toggle.Y)
	}
}
