package tablepreview

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/i18n"
	hosting "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/hosting"
)

func controllerOptions(manager *hosting.Manager) ControllerOptions {
	return ControllerOptions{
		Windows: manager,
		Placement: hosting.Placement{
			Host: "main", Layer: hosting.ModalOverlay,
		},
		Font: func() Font { return testFont() },
	}
}

func hostedContent(t *testing.T, manager *hosting.Manager, handle hosting.Handle) *Content {
	t.Helper()
	var content *Content
	if err := manager.WithContent(handle, func(c hosting.Content) error {
		var ok bool
		content, ok = c.(*Content)
		if !ok {
			t.Fatalf("hosted content type = %T, want *Content", c)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return content
}

func TestControllerHostsReplacesAndClosesPreview(t *testing.T) {
	manager := hosting.NewManager(nil)
	invalidations := 0
	options := controllerOptions(manager)
	options.Invalidate = func() { invalidations++ }
	controller := NewController(options)

	if err := controller.Open(gridSnapshot()); err != nil {
		t.Fatal(err)
	}
	first := controller.Handle()
	if first.IsZero() || !controller.IsOpen() || !manager.HasModal() {
		t.Fatalf("first preview state handle=%v open=%v modal=%v", first, controller.IsOpen(), manager.HasModal())
	}
	firstContent := hostedContent(t, manager, first)

	if err := controller.Open(testSnapshot()); err != nil {
		t.Fatal(err)
	}
	if !firstContent.IsClosed() || !controller.IsOpen() || controller.Handle() == first {
		t.Fatalf("replacement lifecycle closed=%v open=%v handle=%v", firstContent.IsClosed(), controller.IsOpen(), controller.Handle())
	}
	controller.Close()
	controller.Close()
	if controller.IsOpen() || manager.HasModal() || !controller.Handle().IsZero() {
		t.Fatal("Close did not clear the hosted preview")
	}
	if invalidations < 3 {
		t.Fatalf("invalidate count = %d, want open/replacement/close notifications", invalidations)
	}
}

func TestControllerCopiesTheSnapshotAndEscClosesTheHostedPreview(t *testing.T) {
	manager := hosting.NewManager(nil)
	controller := NewController(controllerOptions(manager))
	snapshot := gridSnapshot()
	if err := controller.Open(snapshot); err != nil {
		t.Fatal(err)
	}
	content := hostedContent(t, manager, controller.Handle())
	// Editing the caller's snapshot after Open must not reach the preview.
	snapshot.Cells[0][0] = "changed"
	if got := content.Selectable().Runs[0].Text; got != "A" {
		t.Fatalf("preview cell = %q, want the snapshot taken at Open", got)
	}

	tester := ui.NewTester(func(c *ui.Context) {
		manager.Render(c, hosting.HostID("main"), hosting.ModalOverlay)
	}, tableWindowW, tableWindowH)
	tester.Frame()
	if !tester.HasText(i18n.TablePreviewTitle()) {
		t.Fatalf("hosted preview texts = %q", tester.Texts())
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if controller.IsOpen() || manager.HasModal() {
		t.Fatal("Escape left the hosted preview open")
	}
}

func TestControllerReportsHostOpenFailure(t *testing.T) {
	manager := hosting.NewManager(nil)
	if _, err := manager.Open(hostedStub{}, hosting.Placement{Host: "main", Layer: hosting.ModalOverlay}); err != nil {
		t.Fatal(err)
	}
	var reported error
	options := controllerOptions(manager)
	options.OnError = func(err error) { reported = err }
	controller := NewController(options)
	if err := controller.Open(gridSnapshot()); !errors.Is(err, hosting.ErrModalAlreadyOpen) {
		t.Fatalf("Open error = %v, want modal conflict", err)
	}
	if !errors.Is(reported, hosting.ErrModalAlreadyOpen) || controller.IsOpen() {
		t.Fatalf("reported error=%v controller open=%v", reported, controller.IsOpen())
	}
}

func TestControllerIgnoresAnEmptySnapshot(t *testing.T) {
	controller := NewController(controllerOptions(hosting.NewManager(nil)))
	if err := controller.Open(Snapshot{}); err != nil || controller.IsOpen() {
		t.Fatalf("Open empty snapshot error=%v open=%v; want no-op", err, controller.IsOpen())
	}
}

type hostedStub struct{}

func (hostedStub) Render(*ui.Context) {}
func (hostedStub) Close()             {}
