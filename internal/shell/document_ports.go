package shell

import (
	"github.com/wheregrassdreams/tarn/document"
	applicationdocuments "github.com/wheregrassdreams/tarn/internal/application/documents"
	"github.com/wheregrassdreams/tarn/internal/events"
	"github.com/wheregrassdreams/tarn/internal/exporter"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
)

// documentPorts owns the document capability seam: the repositories a pane
// persists through, the application service the shell drives, and the
// dispatcher and save actions its lifecycle rebuilds. Grouping it keeps the
// ports one workflow depends on together.
type documentPorts struct {
	repository   document.Repository
	recovery     document.RecoveryRepository
	history      document.HistoryRepository
	service      *applicationdocuments.Service
	exportWriter exporter.Writer
	metadata     document.MetadataReader
	events       *events.Dispatcher[document.DocumentSaved]
	save         *noteeditor.SaveActions
}
