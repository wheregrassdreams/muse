package editor

import (
	"errors"

	"github.com/egoist/mygo/ui"
	core "github.com/wheregrassdreams/tarn/internal/editor"
)

// errHostSaveImageUnavailable is returned by HostFuncs.SaveImage when the
// host did not configure SaveImageFunc. coreOptions leaves the core callback
// nil in that case, so pasted images stay unsaved rather than calling it.
var errHostSaveImageUnavailable = errors.New("editor: host SaveImage is not configured")

// Editor is a Markdown editor instance. The implementation is the source-first
// editor core in internal/editor; this type owns no second document state and
// keeps the core value private so no internal type leaks into the public API.
type Editor struct {
	core *core.Editor
	opts Options
}

// New returns an editor of src configured by opts. The zero Options value is
// valid.
func New(src string, opts Options) *Editor {
	return &Editor{
		core: core.New(src, coreOptions(opts)),
		opts: opts,
	}
}

// Source returns the Markdown being edited.
func (e *Editor) Source() string {
	if e == nil || e.core == nil {
		return ""
	}
	return e.core.Source()
}

// SetSource replaces the document, as opening another file does: the caret
// goes to its start and the undo history is cleared.
func (e *Editor) SetSource(src string) {
	if e == nil || e.core == nil {
		return
	}
	e.core.SetSource(src)
}

// Replace replaces the source bytes [from, to) with text as one step of undo.
// Offsets outside the source are clamped to it.
func (e *Editor) Replace(from, to int, text string) {
	if e == nil || e.core == nil {
		return
	}
	e.core.Replace(from, to, text)
}

// Close releases the editor's UI resources. It is safe to call more than once
// and safe on a nil Editor.
func (e *Editor) Close() {
	if e == nil || e.core == nil {
		return
	}
	e.core.Dispose()
}

// View returns the editor as a MyGo element using the options most recently
// applied to e (those from New, View with explicit options, or the core's
// stored options). It is a compatibility shim beside the package-level
// View(e, opts) entry point.
func (e *Editor) View() ui.Element {
	if e == nil || e.core == nil {
		return ui.Element{}
	}
	return e.core.View()
}
