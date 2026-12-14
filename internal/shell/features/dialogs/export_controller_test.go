package dialogs

import (
	"testing"
)

func TestExportControllerDispatchesSelectedFormat(t *testing.T) {
	var got ExportAction
	called := false
	controller := NewExportController(func(action ExportAction) {
		got = action
		called = true
	})

	controller.Select(ExportPDF)

	if !called || got.Format != ExportPDF {
		t.Fatalf("dispatched action = %+v, called = %v", got, called)
	}
}

func TestExportControllerWithoutHandlerIsSafe(t *testing.T) {
	var controller *ExportController
	controller.AddMenu(nil)
	controller.Select(ExportMarkdown)

	NewExportController(nil).Select(ExportHTML)
}
