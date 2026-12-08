package noteeditor

import (
	editormodel "github.com/wheregrassdreams/muse-editor/text/session"
	"github.com/wheregrassdreams/tarn/document"
	editorui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor"
	hosting "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/hosting"
	"github.com/wheregrassdreams/tarn/internal/workspace"
)

// NativeEditorOptions is the MyGo renderer configuration needed to construct
// a note pane. The surface feature owns the adaptation from the neutral editor
// session to its backend-neutral command ports.
type NativeEditorOptions struct {
	Editor   editorui.Options
	OnChange func()
	OnClose  func()
}

// NewNativeContent constructs a note document session and adapts the MyGo
// editor to the feature's generic content contract.
func NewNativeContent(
	paneID workspace.PaneID,
	note document.Record,
	cursorOffset int,
	dependencies Dependencies,
	options NativeEditorOptions,
	onAction func(Action),
) (*Content, error) {
	return NewContent(paneID, note, cursorOffset, dependencies, func(session *editormodel.Session, surface SurfaceOptions) hosting.Content {
		editorOptions := options.Editor
		editorOptions.OnChange = surface.OnChange
		editorOptions.OnClose = surface.OnClose
		editor := editorui.NewFromSession(session, editorOptions)
		// The surface is the shell's side of the pane boundary: it registers
		// the editor's block lookup as the port its chrome asks through, so
		// the context menu resolves a block by range. A surface that registers
		// none keeps the editor's default menu, with no block items.
		editorOptions.Capabilities = editor.CapabilitiesProvider()
		editor.SetOptions(editorOptions)
		return NewEditorSurface(editor)
	}, onAction)
}
