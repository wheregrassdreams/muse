package dialogs

import (
	"context"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"path/filepath"
	"time"
)

// Export dialogs coordinate actions that cross into application use cases.
// They own the action contract, while the composition root supplies the
// handler that performs the export.

// ExportAction is the user's request to export the current document. The
// application composition root decides how to execute it.
type ExportAction struct {
	Format ExportFormat
}

// ExportController translates the document dialog's menu choice into an
// application-facing action without depending on App or export use cases.
type ExportController struct {
	dispatch func(ExportAction)
}

func NewExportController(dispatch func(ExportAction)) *ExportController {
	return &ExportController{dispatch: dispatch}
}

// AddMenu adds the document export choices and forwards selections through
// the controller's narrow action callback.
func (c *ExportController) AddMenu(menu *ui.Menu) {
	if c == nil {
		return
	}
	AddExportMenu(menu, func(format ExportFormat) {
		c.Select(format)
	})
}

// Select dispatches an export choice. It is also useful to action sources
// other than the menu, such as commands and keyboard shortcuts.
func (c *ExportController) Select(format ExportFormat) {
	if c != nil && c.dispatch != nil {
		c.dispatch(ExportAction{Format: format})
	}
}

// ExportDocument is the detached editor snapshot needed to prepare an export.
// It contains no editor or App-owned state.
type ExportDocument struct {
	Title, SourcePath, Source string
}

// ExportSpec is the application-owned policy for presenting an export choice
// in a native save dialog.
type ExportSpec struct {
	Label, Extension, DefaultName string
}

// ExportRequest is passed to the application document export use case.
type ExportRequest struct {
	Format                    ExportFormat
	Title, SourcePath, Source string
}

// ExportPorts are the narrow platform and application capabilities required
// to execute an export. Format policy and document conversion remain behind
// the application callbacks; this package owns only dialog orchestration.
type ExportPorts struct {
	Busy              func() bool
	ImageDocumentOpen func() bool
	Document          func() ExportDocument
	Spec              func(ExportFormat, ExportDocument) ExportSpec
	ChoosePath        func(context.Context, ExportSpec) (string, error)
	Prepare           func(context.Context, ExportRequest) ([]byte, error)
	Write             func(context.Context, string, []byte) error
	StartBusy         func()
	Finish            func(func())
	Go                func(func())
	Notify            func(string)
	SavedMessage      func() string
	SaveErrorMessage  func(error) string
}

// ExportHost routes the presentation choice through injected native and
// application capabilities. It never retains a document snapshot.
type ExportHost struct{ ports ExportPorts }

func NewExportHost(ports ExportPorts) *ExportHost { return &ExportHost{ports: ports} }

func (h *ExportHost) Select(format ExportFormat) {
	if h == nil || h.ports.Document == nil || h.ports.Spec == nil || h.ports.ChoosePath == nil ||
		h.ports.Prepare == nil || h.ports.Write == nil || h.ports.Finish == nil {
		return
	}
	if h.ports.Busy != nil && h.ports.Busy() || h.ports.ImageDocumentOpen != nil && h.ports.ImageDocumentOpen() {
		return
	}
	document := h.ports.Document()
	spec := h.ports.Spec(format, document)
	if h.ports.StartBusy != nil {
		h.ports.StartBusy()
	}
	work := func() {
		ctx := context.Background()
		path, err := h.ports.ChoosePath(ctx, spec)
		pickerFailed := err != nil
		if err == nil && path != "" {
			if filepath.Ext(path) == "" && spec.Extension != "" {
				path += "." + spec.Extension
			}
			var data []byte
			data, err = h.ports.Prepare(ctx, ExportRequest{
				Format: format, Title: document.Title, SourcePath: document.SourcePath,
				Source: document.Source,
			})
			if err == nil {
				err = h.ports.Write(ctx, path, data)
			}
		}
		h.ports.Finish(func() {
			if err != nil {
				if !pickerFailed && h.ports.Notify != nil && h.ports.SaveErrorMessage != nil {
					h.ports.Notify(h.ports.SaveErrorMessage(err))
				}
				return
			}
			// An empty path is a user cancellation, not an export failure.
			if path == "" {
				return
			}
			if h.ports.Notify != nil && h.ports.SavedMessage != nil {
				h.ports.Notify(h.ports.SavedMessage())
			}
		})
	}
	if h.ports.Go != nil {
		h.ports.Go(work)
	} else {
		go work()
	}
}

// MyGoPDFRenderer renders an application-prepared HTML document in a hidden
// platform window and returns its printed PDF bytes.
type MyGoPDFRenderer struct{}

func (MyGoPDFRenderer) RenderPDF(ctx context.Context, document, baseURL string) ([]byte, error) {
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:  "Tarn export",
		URL:    "about:blank",
		Width:  900,
		Height: 1200,
		Hidden: true,
	})
	defer win.Destroy()
	page := win.Page()
	if page == nil {
		return nil, fmt.Errorf("PDF export page is unavailable")
	}
	ready := make(chan struct{})
	off := page.OnDOMReady(func() { close(ready) })
	defer off()
	page.LoadHTML(document, baseURL)
	select {
	case <-ready:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(30 * time.Second):
		return nil, context.DeadlineExceeded
	}
	resourcesCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, _ = page.EvalContext(resourcesCtx, `await Promise.race([
		Promise.all(Array.from(document.images, image => image.decode().catch(() => {}))),
		new Promise(resolve => setTimeout(resolve, 8000))
	]); return true`)
	return page.PrintToPDF(mygo.PDFOptions{PageSize: mygo.PageA4})
}
