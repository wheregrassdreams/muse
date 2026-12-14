package editor

import (
	"reflect"

	"github.com/egoist/mygo/ui"
)

// View builds the editor as a MyGo element. The options are explicit at the
// call site: they are mapped to the core options and applied before the frame
// is built, so a host can change theme/host configuration through the same
// entry point it uses to mount the editor.
//
// A zero Options value keeps the options New was given (or the last non-zero
// options View applied), so a caller can configure the editor once at New and
// render subsequent frames with editor.View(ed, editor.Options{}).
func View(e *Editor, opts Options) ui.Element {
	if e == nil || e.core == nil {
		return ui.Element{}
	}
	if reflect.ValueOf(opts).IsZero() {
		opts = e.opts
	}
	if !reflect.ValueOf(opts).IsZero() {
		e.opts = opts
		e.core.SetOptions(coreOptions(opts))
	}
	return e.core.View()
}
